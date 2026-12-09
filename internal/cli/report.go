package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("report", "[--format html,svg,md,csv,json,pptx] [--out DIR] [--since D] [--until D] [--member who] [--ms M] [--summary T | --summary-file F] [--all] [--open] [--commit]", cmdReport)
}

func cmdReport(e *Env) error {
	a := e.Args
	formats := a.List("format")
	if len(formats) == 0 {
		formats = []string{"html", "svg"}
	}
	for _, f := range formats {
		if !store.Contains([]string{"html", "svg", "md", "csv", "json", "mermaid", "pptx"}, f) {
			return badUsage("unknown format %q", f)
		}
	}
	for _, k := range []string{"since", "until"} {
		if err := checkDate(a.Str(k)); err != nil {
			return err
		}
	}
	if a.Bool("all") {
		return reportAll(e)
	}
	if root, w, err := e.workspaceScope(); err == nil {
		return wsReport(e, root, w)
	}
	s, err := e.open()
	if err != nil {
		return err
	}
	if !a.Bool("no-sync") {
		autoSync(s)
	}
	f := report.Filter{Since: a.Str("since"), Until: a.Str("until"), Member: a.Str("member"), Milestone: a.Str("ms")}
	d, err := report.Compute(s, f)
	if err != nil {
		return err
	}
	d.Summary = a.Str("summary")
	if fn := a.Str("summary-file"); fn != "" {
		b, err := os.ReadFile(fn)
		if err != nil {
			return err
		}
		d.Summary = string(b)
	}
	out := a.Str("out")
	if out == "" {
		out = s.Path("reports", store.Today())
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	var written []string
	write := func(name string, b []byte) error {
		p := filepath.Join(out, name)
		if err := store.WriteFile(p, b); err != nil {
			return err
		}
		rel, err := filepath.Rel(s.Root, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			rel = p
		}
		written = append(written, rel)
		return nil
	}
	for _, fm := range formats {
		var err error
		switch fm {
		case "html":
			err = write("report.html", []byte(report.HTML(d)))
		case "svg":
			for name, svg := range map[string]string{
				"flow.svg": report.FlowSVG(d), "gantt.svg": report.GanttSVG(d, 0, len(d.Tasks)),
				"burndown.svg": report.BurnSVG(d), "status.svg": report.DonutSVG(d), "people.svg": report.PeopleSVG(d),
				"tokens.svg": report.TokensSVG(d),
			} {
				if err = write(name, []byte(report.Standalone(svg))); err != nil {
					break
				}
			}
		case "pptx":
			err = write("report.pptx", report.PPTX(d))
		case "md", "mermaid":
			var buf bytes.Buffer
			report.Markdown(&buf, d)
			err = write("report.md", buf.Bytes())
		case "csv":
			var buf bytes.Buffer
			if err = report.CSV(&buf, d); err == nil {
				err = write("tasks.csv", buf.Bytes())
			}
			if err == nil && d.Tokens != nil {
				var tb bytes.Buffer
				if err = report.TokensCSV(&tb, d); err == nil {
					err = write("tokens.csv", tb.Bytes())
				}
			}
			if err == nil && len(d.Teams) > 0 {
				var tb bytes.Buffer
				if err = report.TeamsCSV(&tb, d); err == nil {
					err = write("teams.csv", tb.Bytes())
				}
			}
		case "json":
			var buf bytes.Buffer
			sub := &Env{Out: &buf}
			if err = sub.jsonOut(d); err == nil {
				err = write("report.json", buf.Bytes())
			}
		}
		if err != nil {
			return err
		}
	}
	_ = s.Emit("report", "", "", "", strings.Join(formats, ","))
	t := d.Totals
	e.printf("%s %.0f%% (%d/%d) · %s %d · %s %d\n", d.Project, t.Percent, t.Done, t.Tasks-t.Dropped,
		e.t("overdue", "延期"), t.Overdue, e.t("blocked", "阻塞"), t.Blocked)
	for _, w := range written {
		e.printf("%s\n", w)
	}
	if a.Bool("commit") {
		if out, err := runGit(s.Root, "add", "-f", out); err != nil {
			return fmt.Errorf("git add: %s", out)
		}
		if out, err := runGit(s.Root, "commit", "-m", "wd2law: report "+store.Today(), "--", out); err != nil {
			return fmt.Errorf("git commit: %s", out)
		}
		e.printf("committed\n")
	}
	if a.Bool("open") {
		for _, w := range written {
			if strings.HasSuffix(w, ".html") {
				p := w
				if !filepath.IsAbs(p) {
					p = filepath.Join(s.Root, p)
				}
				openFile(p)
			}
		}
	}
	return nil
}

func reportAll(e *Env) error {
	var all []*report.Data
	for _, r := range store.Registry() {
		s, err := store.OpenRoot(r.Root, store.DetectIdentity(r.Root, e.Args.Str("agent")))
		if err != nil {
			continue
		}
		d, err := report.Compute(s, report.Filter{Since: e.Args.Str("since"), Until: e.Args.Str("until"), Member: e.Args.Str("member")})
		if err != nil {
			continue
		}
		all = append(all, d)
	}
	if len(all) == 0 {
		return fmt.Errorf("no registered projects")
	}
	out := e.Args.Str("out")
	if out == "" {
		out = filepath.Join(store.Home(), "reports", store.Today())
	}
	p := filepath.Join(out, "portfolio.html")
	if err := store.WriteFile(p, []byte(report.PortfolioHTML(all))); err != nil {
		return err
	}
	if e.Args.Bool("json") {
		return e.jsonOut(all)
	}
	e.printf("%d projects\n%s\n", len(all), p)
	if e.Args.Bool("open") {
		openFile(p)
	}
	return nil
}

func openFile(p string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", p)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	_ = cmd.Start()
}
