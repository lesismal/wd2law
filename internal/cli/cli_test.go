package cli

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
)

type harness struct {
	t    *testing.T
	root string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := t.TempDir()
	t.Setenv("WD2LAW_HOME", filepath.Join(root, ".home"))
	t.Setenv("WD2LAW_AGENT", "human")
	t.Setenv("HOME", filepath.Join(root, ".home"))
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Alice"}, {"config", "user.email", "a@example.com"}, {"config", "commit.gpgsign", "false"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	return &harness{t: t, root: root}
}

// run executes wd2law at a fixed time and returns stdout.
func (h *harness) run(at string, args ...string) string {
	h.t.Helper()
	h.t.Setenv("WD2LAW_NOW", at+":00+08:00")
	var out, errb bytes.Buffer
	if code := Main(append(args, "-C", h.root), &out, &errb); code != 0 {
		h.t.Fatalf("wd2law %v: exit %d: %s%s", args, code, out.String(), errb.String())
	}
	return out.String()
}

func (h *harness) fail(at string, args ...string) string {
	h.t.Helper()
	h.t.Setenv("WD2LAW_NOW", at+":00+08:00")
	var out, errb bytes.Buffer
	if code := Main(append(args, "-C", h.root), &out, &errb); code == 0 {
		h.t.Fatalf("wd2law %v: expected failure, got: %s", args, out.String())
	}
	return errb.String()
}

func (h *harness) store() *store.Store {
	s, err := store.Open(h.root, store.Identity{Name: "Alice", Device: "test"})
	if err != nil {
		h.t.Fatal(err)
	}
	return s
}

const outline = `# Foundations | due 2026-12-03 | owner alice
- Write spec | due 2026-12-02
  - spec reviewed
- Build skeleton | deps M0-T01 | est 4h
# Features | start 2026-12-04 | due 2026-12-20
- [x] Already done thing
- Storage | owner bob | due 2026-12-10 | deps M0-T02
`

func TestLifecycle(t *testing.T) {
	h := newHarness(t)
	out := h.run("2026-12-01T09:00", "init", "--lang", "en", "--type", "library", "--agents", "claude,codex", "--conv", "test=go test ./...")
	if !strings.Contains(out, "CLAUDE.md, AGENTS.md") {
		t.Fatalf("init output: %s", out)
	}
	// idempotent
	h.run("2026-12-01T09:01", "init")

	if err := os.WriteFile(filepath.Join(h.root, "plan.md"), []byte(outline), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := h.run("2026-12-01T09:05", "plan", "import", filepath.Join(h.root, "plan.md")); !strings.Contains(out, "2 milestones, 4 tasks") {
		t.Fatalf("import: %s", out)
	}
	s := h.store()
	m1, _ := s.Milestone("M1")
	if m1.Status != store.MsActive {
		t.Fatalf("M1 with a done task should be active, got %s", m1.Status)
	}
	t1, _ := s.Task("M0-T01")
	if !strings.Contains(t1.Body, "spec reviewed") || t1.Due != "2026-12-02" {
		t.Fatalf("task M0-T01 = %+v body %q", t1, t1.Body)
	}
	if next := h.run("2026-12-01T09:06", "task", "next"); !strings.HasPrefix(next, "M0-T01") {
		t.Fatalf("next: %s", next)
	}

	// session on the next task
	out = h.run("2026-12-01T10:00", "session", "start")
	if !strings.Contains(out, "M0-T01") || !strings.Contains(out, "spec reviewed") {
		t.Fatalf("start: %s", out)
	}
	h.fail("2026-12-01T10:01", "session", "start", "M0-T02") // one open session per device
	h.run("2026-12-01T11:00", "session", "checkpoint", "-m", "draft done", "--next", "review;polish")
	ctx := h.run("2026-12-01T11:05", "context")
	for _, want := range []string{"draft done", "review; polish", "task M0-T01 [doing]", "accept: - spec reviewed"} {
		if !strings.Contains(ctx, want) {
			t.Fatalf("context missing %q:\n%s", want, ctx)
		}
	}
	out = h.run("2026-12-01T12:30", "done", "-m", "spec merged")
	if !strings.Contains(out, "closed and archived") || !strings.Contains(out, "next todo: M0-T02") {
		t.Fatalf("done: %s", out)
	}
	s = h.store()
	t1, _ = s.Task("M0-T01")
	if t1.Status != store.TaskDone || t1.ActualMin != 150 || t1.Actual != "2h30m" {
		t.Fatalf("done task = %s %d %q", t1.Status, t1.ActualMin, t1.Actual)
	}
	if xs, _ := s.Sessions(false); len(xs) != 0 {
		t.Fatalf("active sessions left: %d", len(xs))
	}
	if xs, _ := s.Sessions(true); len(xs) != 1 || !xs[0].Archived {
		t.Fatalf("archived sessions: %+v", xs)
	}

	// finishing the rest of M0 closes the milestone
	h.run("2026-12-02T09:00", "task", "set", "M0-T02", "--status", "doing")
	h.run("2026-12-04T09:00", "task", "set", "M0-T02", "--status", "done")
	m0, _ := h.store().Milestone("M0")
	if m0.Status != store.MsDone || m0.FinishedAt == "" {
		t.Fatalf("M0 = %s %s", m0.Status, m0.FinishedAt)
	}

	// blocked + overdue show up in status and the report
	h.run("2026-12-05T09:00", "task", "set", "M1-T02", "--status", "blocked", "--note", "waiting for DB access")
	st := h.run("2026-12-12T09:00", "status")
	if !strings.Contains(st, "blocked M1-T02") || !strings.Contains(st, "⚠+2d") {
		t.Fatalf("status:\n%s", st)
	}

	h.run("2026-12-12T09:00", "decide", "Use bbolt", "--context", "need embedded KV", "--decision", "bbolt")
	if out := h.run("2026-12-12T09:00", "decide", "list"); !strings.Contains(out, "D001 [accepted] Use bbolt") {
		t.Fatalf("decide list: %s", out)
	}

	// save commits only .wd2law + rules files
	if err := os.WriteFile(filepath.Join(h.root, "code.go"), []byte("package x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-12T18:00", "save", "-m", "end of day")
	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = h.root
	porcelain, _ := cmd.Output()
	if !strings.Contains(string(porcelain), "code.go") || strings.Contains(string(porcelain), ".wd2law") {
		t.Fatalf("after save, git status = %s", porcelain)
	}
	if ctx := h.run("2026-12-13T09:00", "context"); !strings.Contains(ctx, "handoff: 12-12 18:00 by alice") || !strings.Contains(ctx, "end of day") {
		t.Fatalf("context after save: %s", ctx)
	}

	// events record who/when/where
	var evs []store.Event
	if err := json.Unmarshal([]byte(h.run("2026-12-13T09:00", "log", "-n", "200", "--json")), &evs); err != nil {
		t.Fatal(err)
	}
	if len(evs) < 15 || evs[0].Kind != "project.init" || evs[0].By != "alice" || evs[0].Actor != "human" {
		t.Fatalf("events: %d first=%+v", len(evs), evs[0])
	}

	// manual token usage for an agent without local logs
	if out := h.run("2026-12-13T08:00", "tokens", "add", "--in", "1000", "--out", "500", "--task", "M1-T02", "--agent", "cursor", "--model", "m"); !strings.Contains(out, "+1.5K tokens · cursor · M1-T02") {
		t.Fatalf("tokens add: %s", out)
	}
	if out := h.run("2026-12-13T08:00", "tokens", "--by", "agent,task", "--no-sync"); !strings.Contains(out, "cursor 1.5K (100%)") || !strings.Contains(out, "M1-T02 1.5K") {
		t.Fatalf("tokens: %s", out)
	}

	// report: all formats, valid SVG, deck pages
	out = h.run("2026-12-13T09:00", "report", "--format", "html,svg,md,csv,json", "--summary", "On track")
	dir := filepath.Join(h.root, ".wd2law", "reports", "2026-12-13")
	for _, f := range []string{"report.html", "flow.svg", "gantt.svg", "burndown.svg", "status.svg", "people.svg", "tokens.svg", "report.md", "tasks.csv", "tokens.csv", "report.json"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatalf("missing %s (%s)", f, out)
		}
		if strings.HasSuffix(f, ".svg") {
			if err := xml.Unmarshal(b, new(struct{})); err != nil {
				t.Fatalf("%s is not valid XML: %v", f, err)
			}
		}
	}
	html, _ := os.ReadFile(filepath.Join(dir, "report.html"))
	if n := strings.Count(string(html), `<section class="slide">`); n < 8 {
		t.Fatalf("deck has %d slides", n)
	}
	if !strings.Contains(string(html), "<h2 class=\"rise\">Token usage</h2>") {
		t.Fatal("deck lacks the token slide")
	}
	if !strings.Contains(string(html), "waiting for DB access") || !strings.Contains(string(html), "On track") {
		t.Fatal("deck lacks blocker note or summary")
	}
	md, _ := os.ReadFile(filepath.Join(dir, "report.md"))
	if !strings.Contains(string(md), "```mermaid") || !strings.Contains(string(md), "| M1-T02 |") {
		t.Fatalf("markdown report:\n%s", md)
	}
	if out := h.run("2026-12-13T09:00", "doctor"); !strings.Contains(out, "all good") {
		t.Fatalf("doctor: %s", out)
	}
}

func TestReportMath(t *testing.T) {
	h := newHarness(t)
	h.run("2026-11-01T09:00", "init", "--lang", "zh")
	h.run("2026-11-01T09:00", "ms", "add", "第一阶段", "--due", "2026-11-10")
	h.run("2026-11-01T09:00", "task", "add", "M0", "甲", "--due", "2026-11-03")
	h.run("2026-11-01T09:00", "task", "add", "M0", "乙", "--due", "2026-11-05")
	h.run("2026-11-01T09:00", "task", "add", "M0", "丙")
	h.run("2026-11-02T09:00", "task", "set", "M0-T01", "--status", "done") // 1 day early
	h.run("2026-11-07T09:00", "task", "set", "M0-T02", "--status", "done") // 2 days late
	h.run("2026-11-07T09:00", "task", "set", "M0-T03", "--status", "dropped")
	t.Setenv("WD2LAW_NOW", "2026-11-08T09:00:00+08:00")
	d, err := report.Compute(h.store(), report.Filter{Since: "2026-11-03"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Totals.Done != 2 || d.Totals.Dropped != 1 || d.Totals.Percent != 100 || d.Totals.PeriodDn != 1 {
		t.Fatalf("totals %+v", d.Totals)
	}
	slip := map[string]int{}
	for _, r := range d.Tasks {
		slip[r.ID] = r.SlipDays
	}
	if slip["M0-T01"] != -1 || slip["M0-T02"] != 2 {
		t.Fatalf("slip %v", slip)
	}
	if d.Milestones[0].Status != store.MsDone || d.Milestones[0].SlipDays != -3 {
		t.Fatalf("milestone %+v", d.Milestones[0])
	}
	last := d.Burn[len(d.Burn)-1]
	if last.Scope != 2 || last.Remaining != 0 {
		t.Fatalf("burn %+v", last)
	}
}

func TestParse(t *testing.T) {
	if a := Parse([]string{"doctor", "--fix", "-C", "/x"}); !a.Bool("fix") || a.Str("dir") != "/x" {
		t.Fatalf("--fix must not swallow -C: %+v", a)
	}
	a := Parse([]string{"add", "M1", "--due", "2026-01-02", "title", "--json", "--accept", "a", "--accept=b", "-m", "msg"})
	if strings.Join(a.Pos, ",") != "add,M1,title" || a.Str("due") != "2026-01-02" || !a.Bool("json") || len(a.Raw("accept")) != 2 || a.Str("msg") != "msg" {
		t.Fatalf("%+v", a)
	}
}

func TestSaveIgnoredDir(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--type", "library", "--agents", "claude")
	if err := os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte("/.wd2law/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = h.root
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	out := h.run("2026-12-01T18:00", "save", "-m", "x")
	if !strings.Contains(out, "git-ignored") {
		t.Fatalf("save: %s", out)
	}
	if files := git("ls-files"); strings.Contains(files, ".wd2law") || !strings.Contains(files, "CLAUDE.md") {
		t.Fatalf("tracked after save: %s", files)
	}
	// once force-added, .wd2law is tracked and save commits it again
	git("add", "-f", ".wd2law/project.yaml")
	git("commit", "-qm", "track")
	h.run("2026-12-02T18:00", "save", "-m", "y")
	if st := git("status", "--porcelain"); strings.Contains(st, ".wd2law") {
		t.Fatalf("tracked .wd2law not committed: %s", st)
	}
	if files := git("ls-files", ".wd2law"); !strings.Contains(files, "handoff.md") || strings.Contains(files, "local/") {
		t.Fatalf("forced add: %s", files)
	}
}

func TestHelpZh(t *testing.T) {
	t.Setenv("WD2LAW_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "en_US.UTF-8")
	dir := t.TempDir()
	help := func(args ...string) string {
		var out, errb bytes.Buffer
		if code := Main(append(args, "-C", dir), &out, &errb); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errb.String())
		}
		return out.String()
	}
	if out := help("-h"); !strings.Contains(out, "Usage:") {
		t.Fatalf("default help not English: %s", out)
	}
	if out := help("-h", "--lang", "zh"); !strings.Contains(out, "用法") || !strings.Contains(out, "进度概览") {
		t.Fatalf("--lang zh: %s", out)
	}
	if out := help("done", "--help", "--lang", "zh-CN"); !strings.Contains(out, "完成任务") {
		t.Fatalf("command help zh: %s", out)
	}
	t.Setenv("LANG", "zh_CN.UTF-8")
	if out := help("help"); !strings.Contains(out, "用法") {
		t.Fatalf("LANG zh: %s", out)
	}
	t.Setenv("WD2LAW_LANG", "en")
	if out := help("help"); !strings.Contains(out, "Usage:") {
		t.Fatalf("WD2LAW_LANG overrides LANG: %s", out)
	}
	for _, c := range commands {
		if _, ok := usageZh[c.name]; !ok {
			t.Errorf("command %q has no Chinese help", c.name)
		}
	}
	for v, want := range map[string]bool{"zh": true, "zh_CN.UTF-8": true, "zh-Hans": true, "zh_TW.UTF-8": false, "zh-Hant": false, "en_US": false} {
		if isZh(v) != want {
			t.Errorf("isZh(%q) = %v", v, !want)
		}
	}
}

func TestProjects(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--type", "cli", "--agents", "claude")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "First")
	out := h.run("2026-12-01T10:00", "projects")
	if !strings.Contains(out, "PROJECT") || !strings.Contains(out, "0% 0/1") || !strings.Contains(out, "M0 Core") {
		t.Fatalf("list: %s", out)
	}
	// a clone that never ran init registers itself on first use
	other := filepath.Join(h.root, "nested", "other")
	os.MkdirAll(filepath.Join(other, ".wd2law"), 0o755)
	os.WriteFile(filepath.Join(other, ".wd2law", "project.yaml"), []byte("schema_version: 1\nname: other\ntype: cli\nlanguage: zh\n"), 0o644)
	var buf, errb bytes.Buffer
	if Main([]string{"status", "-C", other}, &buf, &errb) != 0 {
		t.Fatalf("status other: %s", errb.String())
	}
	var rows []projectInfo
	json.Unmarshal([]byte(h.run("2026-12-01T10:01", "projects", "--json")), &rows)
	byName := map[string]projectInfo{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	if len(rows) != 2 || byName["other"].Language != "zh" || byName[filepath.Base(h.root)].Tasks != 1 {
		t.Fatalf("json: %+v", rows)
	}
	// remove, scan back, then a vanished project is listed as missing and pruned
	h.run("2026-12-01T10:02", "projects", "remove", "other")
	if out := h.run("2026-12-01T10:03", "projects", "scan", h.root); !strings.Contains(out, "2 found") {
		t.Fatalf("scan: %s", out)
	}
	os.RemoveAll(other)
	if out := h.run("2026-12-01T10:04", "projects"); !strings.Contains(out, "missing") {
		t.Fatalf("missing: %s", out)
	}
	if out := h.run("2026-12-01T10:05", "projects", "prune"); !strings.Contains(out, "1 pruned") {
		t.Fatalf("prune: %s", out)
	}
	h.fail("2026-12-01T10:06", "projects", "remove", "nope")
	if dispWidth("ab中文") != 6 {
		t.Fatal("display width")
	}
}

func TestPortablePaths(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--type", "cli", "--agents", "claude")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "First")
	h.run("2026-12-01T09:03", "session", "start", "M0-T01")
	abs := filepath.Join(h.root, "internal", "a.go")
	h.run("2026-12-01T10:00", "session", "checkpoint", "-m", "edited "+abs, "--next", "test "+h.root+"/cmd")
	h.run("2026-12-01T10:01", "task", "set", "M0-T01", "--note", "see /Users/bob/work/x.go")
	h.run("2026-12-01T10:02", "save", "-m", "handoff at "+abs, "--no-commit")
	leak := func() []string {
		var bad []string
		filepath.WalkDir(filepath.Join(h.root, ".wd2law"), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.Contains(p, string(filepath.Separator)+"local"+string(filepath.Separator)) {
				return nil
			}
			b, _ := os.ReadFile(p)
			if strings.Contains(string(b), h.root) || strings.Contains(string(b), "/Users/bob") {
				bad = append(bad, p)
			}
			return nil
		})
		return bad
	}
	if bad := leak(); len(bad) != 0 {
		t.Fatalf("absolute paths stored in %v", bad)
	}
	if ctx := h.run("2026-12-01T10:03", "context"); !strings.Contains(ctx, "edited internal/a.go") || !strings.Contains(ctx, "test cmd") {
		t.Fatalf("context: %s", ctx)
	}
	// data written by an older version or by hand is reported and fixed by doctor
	old := filepath.Join(h.root, ".wd2law", "decisions", "D999-x.md")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, []byte("---\nid: D999\ntitle: x\nstatus: accepted\n---\nsee "+abs+"\n"), 0o644)
	if errs := h.fail("2026-12-01T10:04", "doctor"); !strings.Contains(errs, "problem") {
		t.Fatalf("doctor: %s", errs)
	}
	var out, errb bytes.Buffer
	Main([]string{"doctor", "--fix", "-C", h.root}, &out, &errb)
	if !strings.Contains(out.String(), "decisions/D999-x.md contains absolute paths") || len(leak()) != 0 {
		t.Fatalf("doctor --fix: %s %s %v", out.String(), errb.String(), leak())
	}
	if b, _ := os.ReadFile(old); !strings.Contains(string(b), "see internal/a.go") {
		t.Fatalf("fixed file: %s", b)
	}
}
