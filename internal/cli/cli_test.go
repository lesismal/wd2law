package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	t.Setenv("USERPROFILE", filepath.Join(root, ".home")) // os.UserHomeDir on Windows
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Alice"}, {"config", "user.email", "a@example.com"}, {"config", "commit.gpgsign", "false"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	return &harness{t: t, root: root}
}

// shellLine picks the form of a convention command for the shell wd2law runs
// it in: sh -c on Unix, cmd /C on Windows.
func shellLine(unix, windows string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return unix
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

func (h *harness) git(args ...string) string {
	h.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = h.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func (h *harness) store() *store.Store {
	s, err := store.Open(h.root, store.Identity{Name: "Alice"})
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
	out := h.run("2026-12-01T09:00", "init", "--lang", "en", "--type", "library", "--agents", "claude,codex", "--conv", "test=go test ./...", "--conv", "verify=false")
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
	if n := strings.Count(string(html), `<section class="slide`); n < 6 {
		t.Fatalf("deck has %d slides", n)
	}
	if !strings.Contains(string(html), "Token mix") && !strings.Contains(string(html), "Token 结构") {
		t.Fatal("deck lacks the token page")
	}
	if !strings.Contains(string(html), "Executive summary") {
		t.Fatal("deck lacks the executive summary")
	}
	if !strings.Contains(string(html), "waiting for DB access") || !strings.Contains(string(html), "On track") {
		t.Fatal("deck lacks blocker note or summary")
	}
	md, _ := os.ReadFile(filepath.Join(dir, "report.md"))
	if !strings.Contains(string(md), "```mermaid") || !strings.Contains(string(md), "| M1-T02 |") ||
		!strings.Contains(string(md), "项目进度报告 / Progress Report") {
		t.Fatalf("markdown report:\n%s", md)
	}
	if out := h.run("2026-12-13T09:00", "doctor"); !strings.Contains(out, "✓ no problems") || !strings.Contains(out, "L03") {
		t.Fatalf("doctor: %s", out)
	}
	h.fail("2026-12-13T09:00", "doctor", "--strict")
}

func TestLint(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en")
	// decide refuses non-titles; set --title renames the record and its file
	for _, bad := range []string{"accepted", "D003", "x", "M1-T02"} {
		if msg := h.fail("2026-12-01T09:00", "decide", bad); !strings.Contains(msg, "title") {
			t.Fatalf("decide %q: %s", bad, msg)
		}
	}
	h.run("2026-12-01T09:00", "decide", "Use bbolt", "--context", "c", "--decision", "d")
	h.run("2026-12-01T09:00", "decide", "set", "D001", "--title", "Use SQLite")
	files, _ := filepath.Glob(filepath.Join(h.root, ".wd2law", "decisions", "D001-*.md"))
	if len(files) != 1 || !strings.HasSuffix(files[0], "D001-use-sqlite.md") {
		t.Fatalf("decision files: %v", files)
	}
	// a mistaken record can be removed by id; an unknown id fails
	h.run("2026-12-01T09:00", "decide", "Remove me", "--context", "c", "--decision", "d", "--consequences", "x")
	if _, err := os.Stat(filepath.Join(h.root, ".wd2law", "decisions", "D002-remove-me.md")); err != nil {
		t.Fatalf("decision not created: %v", err)
	}
	h.run("2026-12-01T09:00", "decide", "rm", "D002")
	if files, _ := filepath.Glob(filepath.Join(h.root, ".wd2law", "decisions", "D002-*.md")); len(files) != 0 {
		t.Fatalf("decide rm left %v", files)
	}
	if msg := h.fail("2026-12-01T09:00", "decide", "rm", "D099"); !strings.Contains(msg, "not found") {
		t.Fatalf("decide rm unknown: %s", msg)
	}
	h.run("2026-12-01T09:00", "ms", "add", "Core", "--due", "2026-12-01")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Spec", "--start", "2026-12-05", "--due", "2026-12-03")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Build", "--accept", "builds")
	h.run("2026-12-01T09:00", "task", "set", "M0-T02", "--status", "done")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Stale", "--accept", "x")
	h.run("2026-12-01T09:00", "task", "set", "M0-T03", "--status", "doing")

	var res struct {
		Problems []string  `json:"problems"`
		Lint     []Finding `json:"lint"`
	}
	if err := json.Unmarshal([]byte(h.run("2026-12-20T09:00", "doctor", "--json")), &res); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range res.Lint {
		got[f.ID+" "+f.Target] = true
	}
	for _, want := range []string{"L02 M0", "L02 M0-T01", "L04 M0-T01", "L03 M0-T02", "L05 D001", "L07 M0-T03"} {
		if !got[want] {
			t.Errorf("missing %s in %+v", want, res.Lint)
		}
	}
	if got["L04 M0-T02"] {
		t.Error("L04 should skip finished tasks")
	}
	// lint.ignore turns rules off
	s := h.store()
	s.Project.Lint = &store.LintConfig{Ignore: []string{"L02", "L03", "L04", "L05", "L07"}}
	if err := s.SaveProject(); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-20T09:00", "doctor", "--strict")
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
	// a zh project still gets a bilingual report
	var md strings.Builder
	report.Markdown(&md, d)
	if !strings.Contains(md.String(), "项目进度报告 / Progress Report") || !strings.Contains(md.String(), "已完成 / done") {
		t.Fatalf("report is not bilingual:\n%s", md.String())
	}
	if h := report.HTML(d); !strings.Contains(h, "整体完成") || !strings.Contains(h, "complete (") {
		t.Fatal("auto summary is not bilingual")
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
	if out := help("-h"); !strings.Contains(out, "Daily commands") || !strings.Contains(out, "wd2law help all for every command") || strings.Contains(out, "tokens") {
		t.Fatalf("default help not the short English one: %s", out)
	}
	if out := help("help", "all"); !strings.Contains(out, "Usage:") || !strings.Contains(out, "tokens") {
		t.Fatalf("help all: %s", out)
	}
	if out := help(); !strings.Contains(out, "Daily commands") {
		t.Fatalf("bare wd2law outside a project shows help: %s", out)
	}
	// one dash or two, as for every flag
	for _, h := range []string{"-help", "--help", "-h", "--h"} {
		if out := help(h, "all", "-lang", "zh"); !strings.Contains(out, "用法") || !strings.Contains(out, "tokens") {
			t.Fatalf("%s all -lang zh: %s", h, out)
		}
	}
	for _, v := range []string{"version", "-version", "--version", "-v", "--v"} {
		if out := help(v); out != "wd2law "+Version+"\n" {
			t.Fatalf("%s: %q", v, out)
		}
	}
	if out := help("-h", "--lang", "zh"); !strings.Contains(out, "日常命令") || !strings.Contains(out, "进度概览") {
		t.Fatalf("--lang zh: %s", out)
	}
	if out := help("done", "--help", "--lang", "zh-CN"); !strings.Contains(out, "完成任务") {
		t.Fatalf("command help zh: %s", out)
	}
	t.Setenv("LANG", "zh_CN.UTF-8")
	if out := help("help", "all"); !strings.Contains(out, "用法") {
		t.Fatalf("LANG zh: %s", out)
	}
	t.Setenv("WD2LAW_LANG", "en")
	if out := help("help", "all"); !strings.Contains(out, "Usage:") {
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

func TestDailyCommands(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	if err := os.WriteFile(filepath.Join(h.root, "plan.md"), []byte(outline), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-01T09:05", "plan", "import", filepath.Join(h.root, "plan.md"))

	// an old session left open on another task goes stale
	h.run("2026-12-01T09:10", "start", "M0-T02", "old try")
	h.run("2026-12-01T09:11", "session", "pause")

	if out := h.run("2026-12-20T10:00", "start"); !strings.Contains(out, "M0-T01") {
		t.Fatalf("start picks the next ready task: %s", out)
	}
	h.fail("2026-12-20T10:01", "note")
	h.run("2026-12-20T10:30", "note", "draft", "written")
	if out := h.run("2026-12-20T10:31"); !strings.Contains(out, "draft written") {
		t.Fatalf("bare wd2law shows the context: %s", out)
	}
	out := h.run("2026-12-20T11:00", "done", "spec merged", "--check", "all")
	if !strings.Contains(out, "✓ M0-T01") || strings.Contains(out, "cleaned") {
		t.Fatalf("done finishes the task and leaves cleaning to clean: %s", out)
	}
	s := h.store()
	if t1, _ := s.Task("M0-T01"); !strings.Contains(t1.Body, "spec merged") {
		t.Fatalf("done summary not recorded: %q", t1.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(h.root, ".wd2law", "handoff.md")); !strings.Contains(string(b), "spec merged") {
		t.Fatalf("done did not save the handoff: %s", b)
	}
	if msg := h.git("log", "-1", "--format=%s"); !strings.Contains(msg, "wd2law: save — spec merged") {
		t.Fatalf("done did not commit the handoff: %s", msg)
	}
	if xs, _ := s.Sessions(false); len(xs) != 1 {
		t.Fatalf("done should leave the stale session for clean, got %d", len(xs))
	}
	if out := h.run("2026-12-20T11:01", "clean"); !strings.Contains(out, "1 item(s) cleaned") {
		t.Fatalf("clean: %s", out)
	}
	h.run("2026-12-20T11:05", "save", "handing", "over", "--no-commit")
	handoff := func() string {
		b, _ := os.ReadFile(filepath.Join(h.root, ".wd2law", "handoff.md"))
		return string(b)
	}
	if hb := handoff(); !strings.Contains(hb, "handing over") || strings.Contains(hb, "## Progress") {
		t.Fatalf("plain save: %s", hb)
	}

	// --all commits every change, not only .wd2law/
	if err := os.WriteFile(filepath.Join(h.root, "notes.md"), []byte("doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-20T11:10", "save", "docs")
	if st := h.git("status", "--porcelain", "notes.md"); st == "" {
		t.Fatal("save without --all committed notes.md")
	}
	h.run("2026-12-20T11:11", "save", "docs", "--all")
	if st := h.git("status", "--porcelain", "notes.md"); st != "" {
		t.Fatalf("save --all left notes.md: %s", st)
	}

	// --proj adds the project's progress
	h.run("2026-12-20T11:15", "save", "--proj", "--no-commit")
	if hb := handoff(); !strings.Contains(hb, "## Progress") || !strings.Contains(hb, "M0-T02") {
		t.Fatalf("save --proj: %s", hb)
	}

	// --proj-all saves every registered project
	h2 := t.TempDir()
	if code := Main([]string{"init", "--lang", "en", "--name", "other", "-C", h2}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatal("init other project failed")
	}
	out = h.run("2026-12-20T11:21", "save", "--proj-all", "--no-commit")
	if !strings.Contains(out, "== other") || strings.Count(out, "handoff.md written") != 2 {
		t.Fatalf("save --proj-all: %s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(h2, ".wd2law", "handoff.md")); !strings.Contains(string(b), "## Progress") {
		t.Fatalf("other project handoff: %s", b)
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
	if ctx := h.run("2026-12-01T10:03", "context"); !strings.Contains(ctx, "edited "+filepath.Join("internal", "a.go")) || !strings.Contains(ctx, "test cmd") {
		t.Fatalf("context: %s", ctx)
	}
}

func TestProjectTimezone(t *testing.T) {
	defer store.SetZone(time.Local)
	h := newHarness(t)
	h.fail("2026-12-01T09:00", "init", "--tz", "Mars/Base")
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--tz", "Asia/Shanghai", "--agents", "claude")
	if p := h.store().Project; p.Timezone != "Asia/Shanghai" {
		t.Fatalf("timezone %q", p.Timezone)
	}
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "Ship", "--due", "2026-12-02")
	// 2026-12-02 20:00 in Los Angeles is already Dec 3 in Shanghai: overdue for everyone
	at := func(ts string, args ...string) string {
		t.Setenv("WD2LAW_NOW", ts)
		var out, errb bytes.Buffer
		if Main(append(args, "-C", h.root), &out, &errb) != 0 {
			t.Fatalf("%v: %s", args, errb.String())
		}
		return out.String()
	}
	la := at("2026-12-02T20:00:00-08:00", "status")
	sh := at("2026-12-03T12:00:00+08:00", "status")
	if !strings.Contains(la, "⚠+1d") || !strings.Contains(sh, "⚠+1d") {
		t.Fatalf("LA:\n%s\nShanghai:\n%s", la, sh)
	}
	at("2026-12-02T20:00:00-08:00", "task", "set", "M0-T01", "--status", "doing")
	tk, _ := h.store().Task("M0-T01")
	if !strings.HasSuffix(tk.StartedAt, "+08:00") || !strings.HasPrefix(tk.StartedAt, "2026-12-03T12:00") {
		t.Fatalf("stamped %s", tk.StartedAt)
	}
}

func TestDoneVerify(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "build="+shellLine("true", "exit /b 0"), "--conv", "test="+shellLine("echo boom; false", "echo boom& exit /b 1"))
	if b, _ := os.ReadFile(filepath.Join(h.root, "CLAUDE.md")); strings.Contains(string(b), "verify") {
		t.Fatal("verify switch leaked into the rules block")
	}
	h.run("2026-12-01T09:00", "ms", "add", "Core")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Spec", "--accept", "written", "--accept", "reviewed")
	h.run("2026-12-01T09:00", "session", "start", "M0-T01")

	// a failing test keeps the task open and exits non-zero
	if msg := h.fail("2026-12-01T10:00", "done"); !strings.Contains(msg, "boom") || !strings.Contains(msg, "verify failed: test") {
		t.Fatalf("done with failing test: %s", msg)
	}
	if tk, _ := h.store().Task("M0-T01"); tk.Status != store.TaskDoing {
		t.Fatalf("status after failed verify: %s", tk.Status)
	}
	// --no-verify needs a reason
	h.fail("2026-12-01T10:00", "done", "--no-verify")

	s := h.store()
	s.Project.Conventions["test"] = shellLine("true", "exit /b 0")
	if err := s.SaveProject(); err != nil {
		t.Fatal(err)
	}
	// unchecked criteria → review, session stays open
	out := h.run("2026-12-01T10:05", "done", "--check", "1")
	if !strings.Contains(out, "verify: build ok · test ok") || !strings.Contains(out, "2. reviewed") || !strings.Contains(out, "[review]") {
		t.Fatalf("done --check 1: %s", out)
	}
	h.fail("2026-12-01T10:05", "done", "--check", "3")
	out = h.run("2026-12-01T10:10", "done", "--check", "all", "-m", "ok")
	if !strings.Contains(out, "✓ M0-T01") || !strings.Contains(out, "closed") {
		t.Fatalf("done --check all: %s", out)
	}
	var evs []store.Event
	if err := json.Unmarshal([]byte(h.run("2026-12-01T10:10", "log", "--kind", "task.status", "--json")), &evs); err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.To != store.TaskDone || last.Meta["checked"] != "1,2" || last.Meta["verify"] != "build ok,test ok" {
		t.Fatalf("done event: %+v", last)
	}

	// skipping is recorded with its reason
	h.run("2026-12-01T11:00", "task", "add", "M0", "Docs")
	h.run("2026-12-01T11:00", "session", "start", "M0-T02")
	if out := h.run("2026-12-01T11:30", "done", "--no-verify", "--reason", "docs only"); !strings.Contains(out, "verify skipped: docs only") {
		t.Fatalf("done --no-verify: %s", out)
	}
	if out := h.run("2026-12-01T11:30", "log", "--id", "M0-T02", "--kind", "task.status"); !strings.Contains(out, "verify skipped: docs only") {
		t.Fatalf("log: %s", out)
	}
}

func TestHooks(t *testing.T) {
	h := newHarness(t)
	hook := func(at, event, input string) string {
		stdin = strings.NewReader(input)
		defer func() { stdin = os.Stdin }()
		return h.run(at, "hook", event)
	}
	// outside a project: silent, exit 0
	if out := hook("2026-12-01T09:00", "session-start", "{}"); out != "" {
		t.Fatalf("outside project: %q", out)
	}
	h.run("2026-12-01T09:00", "init", "--lang", "en")
	h.run("2026-12-01T09:00", "ms", "add", "Core")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Spec")
	if err := os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte(".home/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.git("add", "-A")
	h.git("commit", "-qm", "init")
	out := hook("2026-12-01T09:00", "session-start", `{"source":"startup"}`)
	if !strings.Contains(out, "next todo: M0-T01 Spec") || !strings.Contains(out, "no open session") {
		t.Fatalf("session-start: %s", out)
	}
	// stop: nothing changed → silent; changes without a session → one block, then quiet
	if out := hook("2026-12-01T09:05", "stop", `{}`); out != "" {
		t.Fatalf("stop clean: %q", out)
	}
	if err := os.WriteFile(filepath.Join(h.root, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out = hook("2026-12-01T09:06", "stop", `{"stop_hook_active":false}`)
	var res map[string]string
	if err := json.Unmarshal([]byte(out), &res); err != nil || res["decision"] != "block" || !strings.Contains(res["reason"], "1 changed file") {
		t.Fatalf("stop with changes: %q", out)
	}
	if out := hook("2026-12-01T09:07", "stop", `{}`); out != "" {
		t.Fatalf("stop repeated: %q", out)
	}
	if out := hook("2026-12-01T09:07", "stop", `{"stop_hook_active":true}`); out != "" {
		t.Fatalf("stop active: %q", out)
	}
	// inside a session: stop stays quiet, compaction is logged, start shows the session
	h.run("2026-12-01T09:10", "session", "start", "M0-T01")
	h.run("2026-12-01T09:20", "session", "checkpoint", "-m", "draft written", "--next", "review")
	if err := os.WriteFile(filepath.Join(h.root, "b.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := hook("2026-12-01T09:21", "stop", `{}`); out != "" {
		t.Fatalf("stop in session: %q", out)
	}
	hook("2026-12-01T09:22", "pre-compact", `{}`)
	if out := h.run("2026-12-01T09:22", "session", "show", "--all"); !strings.Contains(out, "compact") {
		t.Fatalf("compaction not logged: %s", out)
	}
	out = hook("2026-12-01T09:23", "session-start", `{"source":"compact"}`)
	if !strings.Contains(out, "compacted") || !strings.Contains(out, "last: draft written") || !strings.Contains(out, "next: review") || len([]rune(out)) > hookMax {
		t.Fatalf("session-start after compact: %s", out)
	}
}

func TestCommits(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	if err := os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte(".home/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commit := func(at, file, msg string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(h.root, file), []byte(msg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		h.git("add", "-A")
		cmd := exec.Command("git", "commit", "-qm", msg)
		cmd.Dir = h.root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at+":00+08:00", "GIT_COMMITTER_DATE="+at+":00+08:00")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("commit: %s", out)
		}
	}
	commit("2026-12-01T09:01", "base.txt", "base")
	h.run("2026-12-01T09:02", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "Storage")

	// work outside any session shows up as untracked
	commit("2026-12-01T09:30", "x.go", "quick fix")
	if out := h.run("2026-12-01T09:31", "context"); !strings.Contains(out, "commit(s) belong to no task") || !strings.Contains(out, "quick fix") {
		t.Fatalf("context: %s", out)
	}
	out := h.run("2026-12-01T09:32", "task", "adopt", "--untracked", "--ms", "M0", "Quick fixes")
	if !strings.Contains(out, "M0-T02 Quick fixes · 2 commit(s) adopted") {
		t.Fatalf("adopt: %s", out)
	}
	adopted, _ := h.store().Task("M0-T02")
	if adopted.Status != store.TaskDone || len(adopted.Commits) != 2 || !strings.HasPrefix(adopted.StartedAt, "2026-12-01T09:01") {
		t.Fatalf("adopted task: %+v", adopted)
	}
	if out := h.run("2026-12-01T09:33", "context"); strings.Contains(out, "belong to no task") {
		t.Fatalf("still untracked after adopt: %s", out)
	}

	// commits in a session are linked to it and its task; save commits are not work
	h.run("2026-12-01T10:00", "session", "start", "M0-T01")
	commit("2026-12-01T10:10", "store.go", "storage: add bbolt")
	h.run("2026-12-01T10:15", "save", "-m", "wip")
	h.run("2026-12-01T10:20", "session", "checkpoint", "-m", "bbolt in")
	tk, _ := h.store().Task("M0-T01")
	if len(tk.Commits) != 1 {
		t.Fatalf("task commits: %v", tk.Commits)
	}
	if out := h.run("2026-12-01T10:21", "task", "show", "M0-T01"); !strings.Contains(out, "commits (1):") || !strings.Contains(out, "storage: add bbolt") {
		t.Fatalf("task show: %s", out)
	}

	// git hooks: trailer names the task, post-commit links without a checkpoint
	h.run("2026-12-01T10:30", "install", "--git-hooks")
	hooks := filepath.Join(h.root, ".git", "hooks")
	if b, _ := os.ReadFile(filepath.Join(hooks, "post-commit")); !strings.Contains(string(b), gitHookMarker) {
		t.Fatalf("post-commit hook: %s", b)
	}
	msg := filepath.Join(h.root, ".git", "COMMIT_EDITMSG")
	if err := os.WriteFile(msg, []byte("storage: compaction\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-01T10:31", "hook", "prepare-commit-msg", msg, "message")
	if b, _ := os.ReadFile(msg); !strings.Contains(string(b), "Wd2law-Task: M0-T01") {
		t.Fatalf("trailer: %s", b)
	}
	commit("2026-12-01T10:40", "compact.go", "storage: compaction")
	h.run("2026-12-01T10:41", "hook", "post-commit")
	if tk, _ := h.store().Task("M0-T01"); len(tk.Commits) != 2 {
		t.Fatalf("post-commit: %v", tk.Commits)
	}
	h.run("2026-12-01T10:50", "uninstall", "--git-hooks")
	if _, err := os.Stat(filepath.Join(hooks, "post-commit")); err == nil {
		t.Fatal("post-commit hook not removed")
	}
}

func (h *harness) runIn(dir, at string, args ...string) (string, error) {
	h.t.Helper()
	h.t.Setenv("WD2LAW_NOW", at+":00+08:00")
	var out, errb bytes.Buffer
	if code := Main(append(args, "-C", dir), &out, &errb); code != 0 {
		return out.String(), fmt.Errorf("%s", errb.String())
	}
	return out.String(), nil
}

func TestClaims(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	if err := os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte(".home/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-01T09:00", "ms", "add", "Core")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Storage")
	h.run("2026-12-01T09:00", "task", "add", "M0", "API")
	h.git("add", "-A")
	h.git("commit", "-qm", "plan")

	h.run("2026-12-01T09:10", "session", "start", "M0-T01")
	tk, _ := h.store().Task("M0-T01")
	if tk.Claim == nil || tk.Claim.Actor != "human" {
		t.Fatalf("claim: %+v", tk.Claim)
	}

	// another worktree has not seen the claim in .wd2law yet, but shares the git common dir
	wt := filepath.Join(t.TempDir(), "wt")
	h.git("worktree", "add", "-q", "-b", "wt", wt)
	out, err := h.runIn(wt, "2026-12-01T09:20", "task", "next", "--all", "--agent", "codex")
	if err != nil || !strings.Contains(out, "M0-T02 API") || !strings.Contains(out, "M0-T01 [todo] Storage · claimed by alice (human)") {
		t.Fatalf("next in worktree: %s %v", out, err)
	}
	if out, err := h.runIn(wt, "2026-12-01T09:20", "context", "--agent", "codex"); err != nil || !strings.Contains(out, "elsewhere: M0-T01 · alice (human)") {
		t.Fatalf("context in worktree: %s %v", out, err)
	}
	if _, err := h.runIn(wt, "2026-12-01T09:21", "session", "start", "M0-T01", "--agent", "codex"); err == nil || !strings.Contains(err.Error(), "is claimed by alice") {
		t.Fatalf("start claimed: %v", err)
	}
	if out, err := h.runIn(wt, "2026-12-01T09:22", "session", "start", "M0-T01", "--steal", "--agent", "codex"); err != nil || !strings.Contains(out, "taken over from alice") {
		t.Fatalf("steal: %s %v", out, err)
	}
	if out := h.run("2026-12-01T09:23", "context"); !strings.Contains(out, "M0-T01 was taken over by alice (agent:codex)") {
		t.Fatalf("context after steal: %s", out)
	}

	// finishing releases the claim; a stale claim expires after claim_ttl
	if _, err := h.runIn(wt, "2026-12-01T09:30", "session", "close", "--agent", "codex"); err != nil {
		t.Fatal(err)
	}
	if out := h.run("2026-12-01T09:31", "task", "next", "--all"); strings.Contains(out, "claimed by") {
		t.Fatalf("claim not released: %s", out)
	}
	h.run("2026-12-01T09:40", "session", "close")
	h.run("2026-12-01T10:00", "session", "start", "M0-T02")
	if _, err := h.runIn(wt, "2026-12-01T10:05", "session", "start", "M0-T02", "--agent", "codex"); err == nil {
		t.Fatal("fresh claim not enforced")
	}
	if _, err := h.runIn(wt, "2026-12-02T11:00", "session", "start", "M0-T02", "--agent", "codex"); err != nil {
		t.Fatalf("stale claim should expire: %v", err)
	}
}

func TestBudget(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	h.run("2026-12-01T09:00", "ms", "add", "Core", "--budget", "1M")
	h.fail("2026-12-01T09:00", "task", "add", "M0", "Bad", "--budget", "lots")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Storage", "--budget", "10k")
	h.run("2026-12-01T09:00", "session", "start", "M0-T01")
	h.run("2026-12-01T09:10", "tokens", "add", "--in", "6000", "--out", "2500")
	out := h.run("2026-12-01T09:20", "session", "checkpoint", "-m", "half way")
	if !strings.Contains(out, "⚠ budget M0-T01: 8.5K / 10k (85%)") || !strings.Contains(out, "budget M0: 8.5K / 1M (1%)") {
		t.Fatalf("checkpoint: %s", out)
	}
	h.run("2026-12-01T09:30", "tokens", "add", "--in", "3000")
	if out := h.run("2026-12-01T09:31", "context"); !strings.Contains(out, "over budget: budget M0-T01: 11.5K / 10k (115%)") {
		t.Fatalf("context: %s", out)
	}
	if out := h.run("2026-12-01T09:31", "tokens", "--by", "task,ms", "--no-sync"); !strings.Contains(out, "M0-T01 11.5K (100%) [budget 10k 115%]") {
		t.Fatalf("tokens: %s", out)
	}
	h.run("2026-12-01T09:32", "report", "--format", "md")
	md, _ := os.ReadFile(filepath.Join(h.root, ".wd2law", "reports", "2026-12-01", "report.md"))
	if !strings.Contains(string(md), "超出 token 预算 / over token budget 115% (10k)") {
		t.Fatalf("report risks:\n%s", md)
	}
}

func TestNoMachineNames(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "First")
	h.run("2026-12-01T09:03", "session", "start", "M0-T01")
	h.run("2026-12-01T09:04", "save", "-m", "x")
	host, _ := os.Hostname()
	host = strings.SplitN(host, ".", 2)[0]
	scan := func() []string {
		var bad []string
		filepath.WalkDir(filepath.Join(h.root, ".wd2law"), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.Contains(p, string(filepath.Separator)+"local"+string(filepath.Separator)) {
				return nil
			}
			b, _ := os.ReadFile(p)
			if strings.Contains(string(b), "device") || (len(host) > 3 && strings.Contains(string(b), host)) {
				bad = append(bad, p)
			}
			return nil
		})
		return bad
	}
	if bad := scan(); len(bad) != 0 {
		t.Fatalf("machine names stored in %v", bad)
	}
}

// Two collaborators append to the same monthly log on separate branches: the
// union merge in .wd2law/.gitattributes keeps both lines without a conflict.
func TestLogsMergeWithoutConflict(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = h.root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return string(out)
	}
	os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte(".home/\n"), 0o644)
	git("add", "-A")
	git("commit", "-qm", "init")
	base := strings.TrimSpace(git("rev-parse", "--abbrev-ref", "HEAD"))
	git("checkout", "-qb", "bob")
	h.run("2026-12-01T10:00", "ms", "add", "Bob's milestone")
	git("add", "-A")
	git("commit", "-qm", "bob")
	git("checkout", "-q", base)
	h.run("2026-12-01T10:01", "decide", "Alice's decision", "--decision", "x")
	git("add", "-A")
	git("commit", "-qm", "alice")
	git("merge", "-q", "--no-edit", "bob")
	b, _ := os.ReadFile(filepath.Join(h.root, ".wd2law", "events", "2026-12.jsonl"))
	if strings.Contains(string(b), "<<<<<<<") || !strings.Contains(string(b), "ms.add") || !strings.Contains(string(b), "decision.add") {
		t.Fatalf("merged log:\n%s", b)
	}
}

func TestModuleVersion(t *testing.T) {
	for in, want := range map[string]string{
		"v1.0.0":                             "1.0.0",
		"v1.1.0-rc1":                         "1.1.0-rc1",
		"v0.0.0-20261207010203-abcdef123456": "0.0.0-20261207010203-abcdef123456",
		"(devel)":                            "0.1.0-dev",
		"":                                   "0.1.0-dev",
	} {
		if got := moduleVersion(in, "0.1.0-dev"); got != want {
			t.Errorf("moduleVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContinue(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	if err := os.WriteFile(filepath.Join(h.root, "plan.md"), []byte(outline), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-01T09:05", "plan", "import", filepath.Join(h.root, "plan.md"))

	// nothing open: start the next ready task
	out := h.run("2026-12-01T10:00", "continue")
	if !strings.Contains(out, "M0-T01") || strings.Contains(out, "resumed") {
		t.Fatalf("continue with no session starts the next task: %s", out)
	}
	id := h.store().CurrentSession()
	h.run("2026-12-01T10:30", "note", "draft", "written", "--next", "review")

	// a current session: carry on with it
	out = h.run("2026-12-01T10:31", "continue")
	for _, want := range []string{id + " continues", "last: draft written", "next: review", "M0-T01"} {
		if !strings.Contains(out, want) {
			t.Fatalf("continue missing %q:\n%s", want, out)
		}
	}
	h.fail("2026-12-01T10:32", "continue", "M0-T02") // the current session is on another task

	// paused: resume it rather than start another
	h.run("2026-12-01T10:40", "session", "pause")
	if out := h.run("2026-12-01T11:00", "continue"); !strings.Contains(out, id+" resumed") || !strings.Contains(out, "last: draft written") {
		t.Fatalf("continue resumes the paused session: %s", out)
	}
	if cur := h.store().CurrentSession(); cur != id {
		t.Fatalf("current session = %q, want %q", cur, id)
	}

	// a task no session covers: a new session on it
	h.run("2026-12-01T11:10", "session", "pause")
	out = h.run("2026-12-01T11:20", "continue", "M0-T02")
	if strings.Contains(out, "resumed") || !strings.Contains(out, "M0-T02") {
		t.Fatalf("continue on an uncovered task starts it: %s", out)
	}
	if cur := h.store().CurrentSession(); cur == id || cur == "" {
		t.Fatalf("continue M0-T02 should open a new session, current = %q", cur)
	}
}

// Independent next items are work for the agent's own native subagents, started
// in the same turn; one item, or dependent steps, get no fan-out hint.
func TestContinueFanoutHint(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	if err := os.WriteFile(filepath.Join(h.root, "plan.md"), []byte(outline), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-01T09:05", "plan", "import", filepath.Join(h.root, "plan.md"))
	h.run("2026-12-01T10:00", "continue")
	h.run("2026-12-01T10:10", "note", "split", "--next", "tests;docs")
	out := h.run("2026-12-01T10:11", "continue")
	if !strings.Contains(out, "native sub-agent") || !strings.Contains(out, "same turn") {
		t.Fatalf("continue should fan independent next items out to native subagents:\n%s", out)
	}
	h.run("2026-12-01T10:12", "note", "one", "--next", "review")
	if out := h.run("2026-12-01T10:13", "continue"); strings.Contains(out, "native sub-agent") {
		t.Fatalf("one next item should not fan out:\n%s", out)
	}
}

func TestSessionIDsUniqueAcrossWorktrees(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	if err := os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte(".home/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-01T09:00", "ms", "add", "Core")
	h.run("2026-12-01T09:00", "task", "add", "M0", "Storage")
	h.run("2026-12-01T09:00", "task", "add", "M0", "API")
	h.git("add", "-A")
	h.git("commit", "-qm", "plan")
	wt := filepath.Join(t.TempDir(), "wt")
	h.git("worktree", "add", "-q", "-b", "wt", wt)

	// both checkouts start a session in the same second
	h.run("2026-12-01T09:10", "session", "start", "M0-T01")
	if _, err := h.runIn(wt, "2026-12-01T09:10", "session", "start", "M0-T02", "--agent", "codex"); err != nil {
		t.Fatal(err)
	}
	a := h.store().CurrentSession()
	ws, err := store.Open(wt, store.Identity{})
	if err != nil {
		t.Fatal(err)
	}
	b := ws.CurrentSession()
	if a == "" || b == "" || a == b {
		t.Fatalf("session ids: %q %q", a, b)
	}
	// the worktree's claim must still read as another checkout's, not this one's
	if _, err := h.runIn(h.root, "2026-12-01T09:11", "session", "start", "M0-T02", "--force"); err == nil || !strings.Contains(err.Error(), "is claimed by") {
		t.Fatalf("claim of the other worktree: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(h.root, ".git", "wd2law", "*.lock")); len(left) > 0 {
		t.Fatalf("lock left: %v", left)
	}
}

// report --format pptx writes a native deck next to the other formats.
func TestReportPPTX(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "Do it")
	out := h.run("2026-12-01T09:03", "report", "--format", "pptx", "--out", filepath.Join(h.root, "out"))
	if !strings.Contains(out, "report.pptx") {
		t.Fatalf("report: %s", out)
	}
	b, err := os.ReadFile(filepath.Join(h.root, "out", "report.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("pptx is not a zip: %v", err)
	}
	found := false
	for _, f := range zr.File {
		found = found || f.Name == "ppt/presentation.xml"
	}
	if !found {
		t.Fatal("pptx has no presentation.xml")
	}
}
