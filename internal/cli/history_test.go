package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
)

// gitAt runs git with author and committer set to who at a fixed time.
func (h *harness) gitAt(at, who string, args ...string) string {
	h.t.Helper()
	name, email, _ := strings.Cut(who, " <")
	email = strings.TrimSuffix(email, ">")
	cmd := exec.Command("git", args...)
	cmd.Dir = h.root
	ts := at + ":00+08:00"
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+ts, "GIT_COMMITTER_DATE="+ts,
		"GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email, "GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func (h *harness) commitAs(at, who, file, msg string) string {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.root, file), []byte(msg+"\n"), 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.git("add", file)
	h.gitAt(at, who, "commit", "-qm", msg)
	return h.git("rev-parse", "--short", "HEAD")
}

const (
	bob   = "Bob <bob@example.com>"
	alice = "Alice <a@example.com>"
)

// TestMidProjectAdoption joins a repository with history: detect → draft →
// agent edits the draft → dry run → import, and checks that the records and
// the report follow the git history.
func TestMidProjectAdoption(t *testing.T) {
	h := newHarness(t)
	if err := os.WriteFile(filepath.Join(h.root, ".gitignore"), []byte(".home/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.root, "ROADMAP.md"), []byte("# Roadmap\n- v0.3: report deck, PDF export\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.git("add", ".gitignore", "ROADMAP.md")
	b1 := h.commitAs("2026-09-01T10:00", bob, "a.txt", "init repo")
	b2 := h.commitAs("2026-09-02T10:00", bob, "b.txt", "add parser")
	h.gitAt("2026-09-02T12:00", bob, "tag", "v0.1") // lightweight: dated by its commit (09-02 10:00)
	main := h.git("rev-parse", "--abbrev-ref", "HEAD")
	h.git("checkout", "-q", "-b", "storage")
	h.commitAs("2026-09-10T10:00", alice, "s.txt", "add storage")
	h.commitAs("2026-09-11T10:00", alice, "t.txt", "storage tests\n\nCo-Authored-By: Claude Opus <noreply@anthropic.com>")
	h.git("checkout", "-q", main)
	h.gitAt("2026-09-12T10:00", alice, "merge", "-q", "--no-ff", "storage", "-m", "Merge pull request #3 from alice/storage\n\nStorage layer")
	merge := h.git("rev-parse", "--short", "HEAD")
	h.commitAs("2026-09-20T10:00", alice, "c.txt", "cli: add flags")
	h.gitAt("2026-09-21T10:00", alice, "tag", "-a", "v0.2", "-m", "v0.2")
	rep := h.commitAs("2026-10-05T10:00", bob, "r.txt", "report: draft html")

	det := h.run("2026-12-01T09:00", "init", "--detect")
	for _, want := range []string{"tags: 2 (latest v0.2 2026-09-21)", "authors: 2 (Alice 3, Bob 3)", "plan_docs: ROADMAP.md"} {
		if !strings.Contains(det, want) {
			t.Fatalf("detect missing %q:\n%s", want, det)
		}
	}
	if out := h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false"); !strings.Contains(out, "plan draft") {
		t.Fatalf("init should point at plan draft: %s", out)
	}

	draft := h.run("2026-12-01T09:05", "plan", "draft")
	for _, want := range []string{
		"> docs: ROADMAP.md",
		"# v0.1 | tag v0.1\n- [x] init repo (+1) | commits " + b1 + "," + b2 + "\n",
		"# v0.2 | tag v0.2\n- [x] Storage layer | commits " + merge + "^1.." + merge + " | refs #3\n- [x] cli: add flags | commits ",
		"# Unreleased\n- [x] report: draft html | commits " + rep + "\n",
	} {
		if !strings.Contains(draft, want) {
			t.Fatalf("draft missing %q:\n%s", want, draft)
		}
	}

	// the agent edits the draft: the report work is still going, and the roadmap adds PDF export
	edited := strings.Replace(draft, "# Unreleased\n- [x] report: draft html", "# v0.3 Report deck | due 2026-12-20\n- Build the report deck", 1) +
		"- Export PDF | due 2026-12-20\n  - deck exports to PDF\n"
	plan := filepath.Join(h.root, "plan.md")
	if err := os.WriteFile(plan, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	dry := h.run("2026-12-01T09:10", "plan", "import", "--dry-run", plan)
	if !strings.Contains(dry, "dry run: would import 3 milestones, 5 tasks") || !strings.Contains(dry, "+ M0-T01 [done] init repo (+1) · 2026-09-01 → 2026-09-02 @bob") {
		t.Fatalf("dry run: %s", dry)
	}
	if ms, _ := h.store().Milestones(); len(ms) != 0 {
		t.Fatalf("dry run wrote %d milestones", len(ms))
	}
	if strings.Contains(h.run("2026-12-01T09:10", "log", "-n", "50"), "M0-T01") {
		t.Fatal("dry run wrote events")
	}

	out := h.run("2026-12-01T09:11", "plan", "import", plan)
	if !strings.Contains(out, "imported 3 milestones, 5 tasks") {
		t.Fatalf("import: %s", out)
	}
	s := h.store()
	m0, _ := s.Milestone("M0")
	m1, _ := s.Milestone("M1")
	m2, _ := s.Milestone("M2")
	if m0.Status != store.MsDone || !strings.HasPrefix(m0.StartedAt, "2026-09-01T10:00") || !strings.HasPrefix(m0.FinishedAt, "2026-09-02T10:00") || m0.Owner != "bob" {
		t.Fatalf("M0 = %+v", m0.Meta)
	}
	if m1.Status != store.MsDone || !strings.HasPrefix(m1.FinishedAt, "2026-09-21T10:00") || m1.Owner != "alice" || !store.Contains(m1.Refs, "tag:v0.2") {
		t.Fatalf("M1 = %+v", m1.Meta)
	}
	if m2.Status != store.MsActive || !strings.HasPrefix(m2.StartedAt, "2026-10-05") || m2.Due != "2026-12-20" {
		t.Fatalf("M2 = %+v", m2.Meta)
	}
	st, _ := s.Task("M1-T01")
	if st.Title != "Storage layer" || st.Status != store.TaskDone || st.Owner != "alice" || len(st.Commits) != 2 ||
		!strings.HasPrefix(st.StartedAt, "2026-09-10T10:00") || !strings.HasPrefix(st.FinishedAt, "2026-09-11T10:00") || !store.Contains(st.Refs, "#3") {
		t.Fatalf("storage task = %+v", st)
	}
	deck, _ := s.Task("M2-T01")
	if deck.Status != store.TaskDoing || deck.Owner != "bob" || !strings.HasPrefix(deck.StartedAt, "2026-10-05") || deck.FinishedAt != "" {
		t.Fatalf("deck task = %+v", deck)
	}
	if pdf, _ := s.Task("M2-T02"); pdf.Status != store.TaskTodo || pdf.StartedAt != "" || !strings.Contains(pdf.Body, "deck exports to PDF") {
		t.Fatalf("pdf task = %+v", pdf)
	}
	if _, err := os.Stat(s.Path("events", "2026-09.jsonl")); err != nil {
		t.Fatalf("history events not in their month: %v", err)
	}

	d, err := report.Compute(s, report.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if d.Totals.Done != 3 || d.Totals.Doing != 1 || d.Totals.Todo != 1 {
		t.Fatalf("totals %+v", d.Totals)
	}
	if d.Burn[0].Date != "2026-09-01" {
		t.Fatalf("burndown starts %s", d.Burn[0].Date)
	}
	for _, p := range d.Burn {
		if p.Date == "2026-09-15" && (p.Scope != 2 || p.Done != 2) {
			t.Fatalf("burn on 09-15: %+v", p)
		}
	}
	done := map[string]int{}
	for _, c := range d.People {
		done[c.ID] = c.TasksDone
	}
	if done["bob"] != 1 || done["alice"] != 2 || done["agent:claude-code"] != 1 {
		t.Fatalf("contributions %v", done)
	}
	// work in a past period is counted in that period
	if d, _ := report.Compute(s, report.Filter{Since: "2026-09-01", Until: "2026-09-30"}); d.Totals.PeriodDn != 3 {
		t.Fatalf("done in September: %d", d.Totals.PeriodDn)
	}

	// running it again adds nothing
	out = h.run("2026-12-01T09:20", "plan", "import", plan)
	if !strings.Contains(out, "imported 0 milestones, 0 tasks, skipped 5") {
		t.Fatalf("re-import: %s", out)
	}
	if ts, _ := h.store().Tasks(""); len(ts) != 5 {
		t.Fatalf("tasks after re-import: %d", len(ts))
	}
	if again := h.run("2026-12-01T09:21", "plan", "draft"); strings.Contains(again, "- [x]") {
		t.Fatalf("draft repeats recorded work:\n%s", again)
	}
	var js []draftMs
	if err := json.Unmarshal([]byte(h.run("2026-12-01T09:21", "plan", "draft", "--by", "month", "--json")), &js); err != nil || len(js) != 0 {
		t.Fatalf("draft --json: %v %v", js, err)
	}

	// a bad commit stops the import before anything is written
	bad := filepath.Join(h.root, "bad.md")
	_ = os.WriteFile(bad, []byte("# Later\n- Thing | commits nosuchrev\n"), 0o644)
	if msg := h.fail("2026-12-01T09:30", "plan", "import", bad); !strings.Contains(msg, "nosuchrev") {
		t.Fatalf("bad commit: %s", msg)
	}
	if ms, _ := h.store().Milestones(); len(ms) != 3 {
		t.Fatalf("failed import wrote milestones: %d", len(ms))
	}

	// adopted commits are credited to their author at the time they were made
	fix := h.commitAs("2026-12-02T10:00", bob, "fix.txt", "hotfix")
	h.run("2026-12-02T11:00", "task", "adopt", fix, "--ms", "M2", "Hotfix")
	ad, _ := h.store().Task("M2-T03")
	if ad.Owner != "bob" || !strings.HasPrefix(ad.FinishedAt, "2026-12-02T10:00") {
		t.Fatalf("adopted = %+v", ad)
	}
	t.Setenv("WD2LAW_NOW", "2026-12-02T12:00:00+08:00")
	d, _ = report.Compute(h.store(), report.Filter{})
	for _, c := range d.People {
		if c.ID == "bob" && c.TasksDone != 2 {
			t.Fatalf("adopt not credited: %+v", c)
		}
	}
}
