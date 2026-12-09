package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("report", "[--format html,svg,md,csv,json,pptx] [--out DIR] [--period weekly|monthly] [--compare] [--since D] [--until D] [--member who] [--ms M] [--summary T | --summary-file F] [--all] [--open] [--commit]", cmdReport)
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
	since, until, err := reportWindow(a)
	if err != nil {
		return err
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
	f := report.Filter{Since: since, Until: until, Member: a.Str("member"), Milestone: a.Str("ms")}
	d, err := report.Compute(s, f)
	if err != nil {
		return err
	}
	if a.Bool("compare") {
		d.Compare = report.CompareWindow(s, since, until)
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
	if c := d.Compare; c != nil {
		e.printf("%s %s → %s · %s %s · %s %s · %s %s\n", e.t("vs", "对比"),
			c.Previous.Since, c.Previous.Until,
			e.t("done", "完成"), report.Delta(c.Previous.Done, c.Current.Done),
			e.t("tasks added", "新增任务"), report.Delta(c.Previous.Added, c.Current.Added),
			e.t("sessions", "会话"), report.Delta(c.Previous.Sessions, c.Current.Sessions))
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
	since, until, err := reportWindow(e.Args)
	if err != nil {
		return err
	}
	var all []*report.Data
	for _, r := range store.Registry() {
		s, err := store.OpenRoot(r.Root, store.DetectIdentity(r.Root, e.Args.Str("agent")))
		if err != nil {
			continue
		}
		d, err := report.Compute(s, report.Filter{Since: since, Until: until, Member: e.Args.Str("member")})
		if err != nil {
			continue
		}
		if e.Args.Bool("compare") {
			d.Compare = report.CompareWindow(s, since, until)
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

// reportWindow resolves --period (last complete week or month) into --since
// and --until, so a cron job can ask for "last week" without doing dates.
func reportWindow(a Args) (since, until string, err error) {
	since, until = a.Str("since"), a.Str("until")
	p := a.Str("period")
	if p == "" {
		return since, until, nil
	}
	if since != "" || until != "" {
		return "", "", badUsage("--period picks the window itself: use --period without --since/--until")
	}
	ref := store.Now()
	switch p {
	case "weekly", "week":
		end := ref.AddDate(0, 0, -1)
		for end.Weekday() != time.Sunday {
			end = end.AddDate(0, 0, -1)
		}
		return end.AddDate(0, 0, -6).Format("2006-01-02"), end.Format("2006-01-02"), nil
	case "monthly", "month":
		first := time.Date(ref.Year(), ref.Month(), 1, 0, 0, 0, 0, ref.Location()).AddDate(0, -1, 0)
		return first.Format("2006-01-02"), first.AddDate(0, 1, -1).Format("2006-01-02"), nil
	}
	return "", "", badUsage("--period wants weekly or monthly")
}
