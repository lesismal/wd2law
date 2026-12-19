package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// runIn runs wd2law in another checkout (a member's worktree).
func (h *harness) runAt(dir, at string, args ...string) string {
	h.t.Helper()
	h.t.Setenv("WD2LAW_NOW", at+":00+08:00")
	var out, errb bytes.Buffer
	if code := Main(append(args, "-C", dir), &out, &errb); code != 0 {
		h.t.Fatalf("wd2law %v in %s: exit %d: %s%s", args, dir, code, out.String(), errb.String())
	}
	return out.String()
}

func (h *harness) failIn(dir, at string, args ...string) string {
	h.t.Helper()
	h.t.Setenv("WD2LAW_NOW", at+":00+08:00")
	var out, errb bytes.Buffer
	if code := Main(append(args, "-C", dir), &out, &errb); code == 0 {
		h.t.Fatalf("wd2law %v in %s: expected failure, got: %s", args, dir, out.String())
	}
	return errb.String()
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %s", args, dir, out)
	}
	return strings.TrimSpace(string(out))
}

func commitFile(t *testing.T, dir, name, body, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", name)
	gitIn(t, dir, "commit", "-q", "-m", msg)
}

// waitFor polls a file until it contains want (launched agents run in the background).
func waitFor(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, _ := os.ReadFile(path); strings.Contains(string(b), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	b, _ := os.ReadFile(path)
	t.Fatalf("%s never contained %q: %q", path, want, b)
}

const teamOutline = `# Export | due 2026-12-20
- Write CSV export
  - csv test passes
- Write JSON export
- Document export | deps M0-T01
`

// newTeamRepo is a project with three tasks, committed, whose members are
// "launched" by a command that only notes their name in a file.
func newTeamRepo(t *testing.T, conv ...string) (*harness, string, string) {
	h := newHarness(t)
	marker := filepath.Join(t.TempDir(), "launched")
	args := []string{"init", "--lang", "en", "--conv", "team_launch=echo {member} >> " + marker, "--conv", "team_worktrees=../wt"}
	for _, c := range conv {
		args = append(args, "--conv", c)
	}
	h.run("2026-12-08T09:00", args...)
	if err := os.WriteFile(filepath.Join(h.root, "plan.md"), []byte(teamOutline), 0o644); err != nil {
		t.Fatal(err)
	}
	h.run("2026-12-08T09:01", "plan", "import", filepath.Join(h.root, "plan.md"))
	os.Remove(filepath.Join(h.root, "plan.md"))
	commitFile(t, h.root, ".gitignore", ".home/\n", "ignore the test home")
	commitFile(t, h.root, "shared.txt", "v1\n", "init")
	h.git("add", "-A")
	h.git("commit", "-q", "-m", "wd2law state")
	return h, marker, h.git("rev-parse", "--abbrev-ref", "HEAD")
}

func TestTeamPipeline(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	h, marker, main := newTeamRepo(t, "verify=false")
	wt := filepath.Join(filepath.Dir(h.root), "wt")

	out := h.run("2026-12-08T10:00", "team", "M0", "export everything", "--pipeline", "impl,review")
	for _, want := range []string{"team TM1", "impl→review", "M0-T01", "M0-T03", "waits on M0-T01", "wd2law team staff"} {
		if !strings.Contains(out, want) {
			t.Fatalf("team start missing %q:\n%s", want, out)
		}
	}
	h.fail("2026-12-08T10:01", "start", "M0-T02") // the lead hands tasks out
	if tk, _ := h.store().Task("M0-T01"); tk.Stage != "impl" {
		t.Fatalf("stage = %q", tk.Stage)
	}

	out = h.run("2026-12-08T10:02", "team", "add", "impl", "--task", "M0-T01,M0-T02")
	if !strings.Contains(out, "member dev1 (impl, claude-code)") || !strings.Contains(out, "M0-T01, M0-T02") {
		t.Fatalf("add: %s", out)
	}
	waitFor(t, marker, "dev1")
	h.run("2026-12-08T10:03", "team", "add", "review")
	waitFor(t, marker, "rev1")
	dev, rev := filepath.Join(wt, "TM1-dev1"), filepath.Join(wt, "TM1-rev1")

	// spawn: the lead's own agent starts a member; wd2law only prints its brief
	out = h.run("2026-12-08T10:04", "spawn", "test", "--name", "qa1")
	if !strings.Contains(out, "wd2law team join TM1 qa1") || !strings.Contains(out, "sub-agent") {
		t.Fatalf("spawn: %s", out)
	}
	h.run("2026-12-08T10:04", "team", "stop", "qa1")
	if _, err := os.Stat(filepath.Join(wt, "TM1-qa1")); err == nil {
		t.Fatal("stopped member's worktree kept")
	}

	// dev1 joins and gets its first task on its branch
	out = h.runAt(dev, "2026-12-08T10:05", "team", "join", "TM1", "dev1")
	if !strings.Contains(out, "task M0-T01 [impl] Write CSV export") || !strings.Contains(out, "1. csv test passes") {
		t.Fatalf("join: %s", out)
	}
	if br := gitIn(t, dev, "rev-parse", "--abbrev-ref", "HEAD"); br != "team/TM1/M0-T01" {
		t.Fatalf("dev1 on %s", br)
	}
	h.failIn(dev, "2026-12-08T10:06", "done", "csv") // nothing committed yet
	commitFile(t, dev, "csv.txt", "csv\n", "csv export")
	h.runAt(dev, "2026-12-08T10:10", "note", "csv writer works")
	if e := h.failIn(dev, "2026-12-08T10:11", "done", "csv"); !strings.Contains(e, "--check all") {
		t.Fatalf("done without --check: %s", e)
	}
	out = h.runAt(dev, "2026-12-08T10:12", "done", "csv export", "--check", "all")
	if !strings.Contains(out, "M0-T01 impl → review (rev1)") || !strings.Contains(out, "task M0-T02 [impl]") {
		t.Fatalf("submit: %s", out)
	}
	if st := gitIn(t, dev, "status", "--porcelain"); st != "" {
		t.Fatalf("member checkout not clean (wd2law wrote tracked files?): %s", st)
	}
	h.runAt(dev, "2026-12-08T10:13", "team", "msg", "rev1", "csv is ready, mind the quoting")

	// the lead's records take in what members did
	ctx := h.run("2026-12-08T10:14", "context")
	if !strings.Contains(ctx, "review@rev1") || !strings.Contains(ctx, "dev1") {
		t.Fatalf("lead context:\n%s", ctx)
	}
	tk, _ := h.store().Task("M0-T01")
	if tk.Status != store.TaskReview || tk.Stage != "review" || !strings.Contains(tk.Body, "csv export") {
		t.Fatalf("lead record M0-T01 = %s %s %q", tk.Status, tk.Stage, tk.Body)
	}
	if out := h.run("2026-12-08T10:14", "team", "inbox"); !strings.Contains(out, "mind the quoting") {
		t.Fatalf("lead should get a copy: %s", out)
	}

	// rev1 reads its mail, sends M0-T01 back
	out = h.runAt(rev, "2026-12-08T10:20", "team", "join", "TM1", "rev1")
	if !strings.Contains(out, "mind the quoting") || !strings.Contains(out, "task M0-T01 [review]") {
		t.Fatalf("rev1 join: %s", out)
	}
	out = h.runAt(rev, "2026-12-08T10:25", "team", "review", "M0-T01", "--changes", "add a header row")
	if !strings.Contains(out, "M0-T01 review → impl (dev1)") {
		t.Fatalf("changes: %s", out)
	}

	// dev1 finishes M0-T02, then gets M0-T01 back with the review note
	commitFile(t, dev, "json.txt", "json\n", "json export")
	out = h.runAt(dev, "2026-12-08T10:30", "done", "json export")
	if !strings.Contains(out, "M0-T02 impl → review") || !strings.Contains(out, "task M0-T01 [impl]") || !strings.Contains(out, "add a header row") {
		t.Fatalf("dev1 second submit: %s", out)
	}
	commitFile(t, dev, "csv.txt", "header\ncsv\n", "csv header")
	h.runAt(dev, "2026-12-08T10:35", "done", "header added", "--check", "all")

	// rev1 approves both
	out = h.runAt(rev, "2026-12-08T10:40", "team", "next")
	if !strings.Contains(out, "[review]") {
		t.Fatalf("rev1 next: %s", out)
	}
	h.runAt(rev, "2026-12-08T10:41", "done", "lgtm")
	out = h.runAt(rev, "2026-12-08T10:42", "done", "lgtm")
	if !strings.Contains(out, "→ merge") || !strings.Contains(out, "no task for you") {
		t.Fatalf("rev1 approvals: %s", out)
	}

	// the lead merges with --no-ff, in dependency order
	commitFile(t, h.root, "shared.txt", "v2 lead\n", "lead edits shared")
	out = h.run("2026-12-08T10:50", "team", "merge")
	if strings.Count(out, "merged into "+main) != 2 {
		t.Fatalf("merge: %s", out)
	}
	if n := h.git("rev-list", "--count", "--merges", "HEAD"); n != "2" {
		t.Fatalf("merge commits = %s", n)
	}
	s := h.store()
	t1, _ := s.Task("M0-T01")
	if t1.Status != store.TaskDone || len(t1.Commits) < 3 || t1.Stage != "" {
		t.Fatalf("M0-T01 after merge = %s %v %q", t1.Status, t1.Commits, t1.Stage)
	}
	if out := h.run("2026-12-08T10:51", "team", "status"); !strings.Contains(out, "M0-T03 (impl) has no member") {
		t.Fatalf("status should ask for an owner of M0-T03:\n%s", out)
	}

	// a conflict sends the task back to its implementer
	h.run("2026-12-08T11:00", "team", "assign", "M0-T03", "dev1")
	out = h.runAt(dev, "2026-12-08T11:01", "team", "next")
	if !strings.Contains(out, "task M0-T03 [impl]") {
		t.Fatalf("dev1 next: %s", out)
	}
	commitFile(t, dev, "shared.txt", "v2 dev\n", "docs touch shared")
	h.runAt(dev, "2026-12-08T11:05", "done", "docs")
	h.runAt(rev, "2026-12-08T11:06", "team", "next")
	h.runAt(rev, "2026-12-08T11:07", "done", "ok")
	commitFile(t, h.root, "shared.txt", "v3 lead\n", "lead edits shared again")
	out = h.run("2026-12-08T11:10", "team", "merge")
	if !strings.Contains(out, "M0-T03 conflicts: sent back") {
		t.Fatalf("conflict merge: %s", out)
	}
	if st := h.git("status", "--porcelain", "--", ".", ":(exclude).wd2law"); st != "" {
		t.Fatalf("merge left the lead dirty: %s", st)
	}
	out = h.runAt(dev, "2026-12-08T11:12", "team", "inbox")
	if !strings.Contains(out, "merge conflict") || !strings.Contains(out, "shared.txt") {
		t.Fatalf("dev1 inbox: %s", out)
	}
	out = h.runAt(dev, "2026-12-08T11:13", "team", "next")
	if !strings.Contains(out, "round 2") {
		t.Fatalf("dev1 round 2: %s", out)
	}
	gitIn(t, dev, "reset", "-q", "--hard", main)
	commitFile(t, dev, "docs.txt", "docs\n", "docs only")
	h.runAt(dev, "2026-12-08T11:20", "done", "docs, rebased")
	h.runAt(rev, "2026-12-08T11:21", "team", "next")
	h.runAt(rev, "2026-12-08T11:22", "done", "ok")
	if out := h.run("2026-12-08T11:30", "team", "merge"); !strings.Contains(out, "every task is merged") {
		t.Fatalf("final merge: %s", out)
	}

	// close: members stopped, their records imported, worktrees removed
	out = h.run("2026-12-08T11:40", "done", "export shipped")
	if !strings.Contains(out, "team TM1 closed") {
		t.Fatalf("close: %s", out)
	}
	if _, err := os.Stat(dev); err == nil {
		t.Fatal("member worktree kept")
	}
	s = h.store()
	rec, err := s.Team("TM1")
	if err != nil || rec.Status != store.TeamClosed || !strings.Contains(rec.Body, "mind the quoting") || !strings.Contains(rec.Body, "export shipped") {
		t.Fatalf("team record = %+v %v", rec, err)
	}
	xs, _ := s.Sessions(true)
	roles := map[string]bool{}
	for _, x := range xs {
		roles[x.Role] = true
		if !x.Archived || x.Status != store.SessClosed {
			t.Fatalf("session %s left %s archived=%v", x.ID, x.Status, x.Archived)
		}
	}
	if !roles["lead"] || !roles["impl"] || !roles["review"] {
		t.Fatalf("sessions by role: %v", roles)
	}
	if _, me := s.TeamCtx(); me != "" || len(liveTeamIDs(s)) != 0 {
		t.Fatalf("team state left: %q %v", me, liveTeamIDs(s))
	}
	log := h.run("2026-12-08T11:41", "log", "-n", "200")
	for _, k := range []string{"team.start", "team.submit", "team.changes", "team.merge", "team.close"} {
		if !strings.Contains(log, k) {
			t.Fatalf("log missing %s:\n%s", k, log)
		}
	}

	// the report has a team page: tasks, rounds and what each member did
	h.run("2026-12-08T11:42", "report", "--format", "html,md,csv,json")
	dir := filepath.Join(h.root, ".wd2law", "reports", "2026-12-08")
	var rep struct {
		Teams []struct {
			ID, Status                      string
			Tasks, Merged, Changes, Minutes int
			Stages                          []struct {
				Stage string
				N     int
			}
			Members []struct {
				ID, Role                                     string
				Sessions, Submits, Approves, Changes, Merges int
			}
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil || json.Unmarshal(b, &rep) != nil || len(rep.Teams) != 1 {
		t.Fatalf("report.json teams: %v %s", err, b)
	}
	tm := rep.Teams[0]
	if tm.ID != "TM1" || tm.Status != store.TeamClosed || tm.Tasks != 3 || tm.Merged != 3 || tm.Changes != 2 || tm.Minutes != 100 {
		t.Fatalf("team row = %+v", tm)
	}
	if len(tm.Stages) != 1 || tm.Stages[0].Stage != "done" || tm.Stages[0].N != 3 {
		t.Fatalf("stages = %+v", tm.Stages)
	}
	got := map[string]string{}
	for _, m := range tm.Members {
		got[m.ID] = fmt.Sprintf("%s s%d sub%d ok%d ch%d m%d", m.Role, m.Sessions, m.Submits, m.Approves, m.Changes, m.Merges)
	}
	want := map[string]string{"lead": "lead s1 sub0 ok0 ch1 m3", "dev1": "impl s1 sub5 ok0 ch0 m0", "rev1": "review s1 sub0 ok4 ch1 m0"}
	for id, w := range want {
		if got[id] != w {
			t.Fatalf("member %s = %q, want %q (all: %v)", id, got[id], w, got)
		}
	}
	html, _ := os.ReadFile(filepath.Join(dir, "report.html"))
	md, _ := os.ReadFile(filepath.Join(dir, "report.md"))
	csv, _ := os.ReadFile(filepath.Join(dir, "teams.csv"))
	if !strings.Contains(string(html), "TM1 · export everything") || !strings.Contains(string(md), "### TM1 · export everything") ||
		!strings.Contains(string(csv), "TM1,export everything,closed,team,impl;review") {
		t.Fatalf("team page missing:\n%s\n%s", md, csv)
	}
}

func TestTeamMergeVerifyFails(t *testing.T) {
	// each branch passes alone; together they fail the test
	h, _, main := newTeamRepo(t, "verify=true", "test=test ! -f a.txt -o ! -f b.txt")
	wt := filepath.Join(filepath.Dir(h.root), "wt")
	h.run("2026-12-08T10:00", "team", "M0-T01", "M0-T02", "--mode", "router")
	h.run("2026-12-08T10:01", "team", "add", "impl", "--task", "M0-T01")
	h.run("2026-12-08T10:01", "team", "add", "impl", "--task", "M0-T02")
	for _, m := range []string{"dev1", "dev2"} {
		h.runAt(filepath.Join(wt, "TM1-"+m), "2026-12-08T10:02", "team", "join", "TM1", m)
		// once joined, continue picks the member back up
		if out := h.runAt(filepath.Join(wt, "TM1-"+m), "2026-12-08T10:03", "continue"); !strings.Contains(out, "continues in TM1/"+m) {
			t.Fatalf("continue: %s", out)
		}
	}
	commitFile(t, filepath.Join(wt, "TM1-dev1"), "a.txt", "a\n", "a")
	commitFile(t, filepath.Join(wt, "TM1-dev2"), "b.txt", "b\n", "b")
	h.runAt(filepath.Join(wt, "TM1-dev1"), "2026-12-08T10:10", "done", "a", "--check", "all")
	out := h.runAt(filepath.Join(wt, "TM1-dev2"), "2026-12-08T10:11", "done", "b")
	if !strings.Contains(out, "M0-T02 impl → merge") {
		t.Fatalf("router submit: %s", out)
	}
	before := h.git("rev-parse", "HEAD")
	out = h.run("2026-12-08T10:20", "team", "merge")
	if !strings.Contains(out, "M0-T01 merged") || !strings.Contains(out, "M0-T02 test failed after the merge") {
		t.Fatalf("merge: %s", out)
	}
	if n := h.git("rev-list", "--count", before+"..HEAD"); n != "2" { // M0-T01's commit and its merge
		t.Fatalf("HEAD moved by %s commits", n)
	}
	if _, err := os.Stat(filepath.Join(h.root, "b.txt")); err == nil {
		t.Fatal("failed merge not undone")
	}
	tk, _ := h.store().Task("M0-T02")
	if tk.Status != store.TaskDoing || tk.Stage != "impl" {
		t.Fatalf("M0-T02 = %s %s", tk.Status, tk.Stage)
	}
	h.fail("2026-12-08T10:30", "done") // not merged yet
	out = h.run("2026-12-08T10:31", "done", "partial", "--force")
	if !strings.Contains(out, "team TM1 closed") {
		t.Fatalf("forced close: %s", out)
	}
	tk, _ = h.store().Task("M0-T02")
	if tk.Status != store.TaskTodo || !branchExists(h.root, "team/TM1/M0-T02") {
		t.Fatalf("unmerged task after close = %s, branch kept %v", tk.Status, branchExists(h.root, "team/TM1/M0-T02"))
	}
	_ = main
}

func TestTeamMemberEnvAndHooks(t *testing.T) {
	h, _, _ := newTeamRepo(t, "verify=false")
	wt := filepath.Join(filepath.Dir(h.root), "wt")
	h.run("2026-12-08T10:00", "team", "M0-T02")
	h.run("2026-12-08T10:01", "team", "add", "impl", "--task", "M0-T02")
	dev := filepath.Join(wt, "TM1-dev1")

	// an agent wd2law launched starts with `wd2law start`: it joins as its member
	t.Setenv("WD2LAW_TEAM", "TM1")
	t.Setenv("WD2LAW_MEMBER", "dev1")
	if out := h.runAt(dev, "2026-12-08T10:02", "start"); !strings.Contains(out, "TM1/dev1 (impl)") || !strings.Contains(out, "task M0-T02") {
		t.Fatalf("env start: %s", out)
	}
	t.Setenv("WD2LAW_TEAM", "")
	t.Setenv("WD2LAW_MEMBER", "")
	h.failIn(dev, "2026-12-08T10:03", "task", "set", "M0-T02", "--status", "done") // members do not write plans
	if out := h.runAt(dev, "2026-12-08T10:03", "save"); !strings.Contains(out, "lead records your work") {
		t.Fatalf("member save: %s", out)
	}

	// stop hook: a member with an unread message is asked once to read it
	h.run("2026-12-08T10:04", "team", "msg", "dev1", "use the streaming writer")
	stdin = strings.NewReader(`{"cwd":"` + dev + `"}`)
	out := h.runAt(dev, "2026-12-08T10:05", "hook", "stop")
	if !strings.Contains(out, `"decision":"block"`) || !strings.Contains(out, "streaming writer") {
		t.Fatalf("stop hook: %s", out)
	}
	stdin = strings.NewReader(`{"cwd":"` + dev + `"}`)
	if out := h.runAt(dev, "2026-12-08T10:05", "hook", "stop"); out != "" {
		t.Fatalf("second stop hook should stay quiet: %s", out)
	}
	stdin = strings.NewReader(`{"cwd":"` + dev + `"}`)
	if out := h.runAt(dev, "2026-12-08T10:06", "hook", "session-start"); !strings.Contains(out, "TM1/dev1 (impl)") || !strings.Contains(out, "unread") {
		t.Fatalf("session-start hook: %s", out)
	}
	if out := h.run("2026-12-08T10:07", "status"); !strings.Contains(out, "team TM1") {
		t.Fatalf("status: %s", out)
	}
	if out := h.run("2026-12-08T10:07", "doctor"); strings.Contains(out, "✗ team") {
		t.Fatalf("doctor: %s", out)
	}
}

// team staff builds the members the ready tasks need and gives the lead one
// brief each; starting them stays with the lead's own agent.
func TestTeamStaff(t *testing.T) {
	h, marker, _ := newTeamRepo(t, "verify=false")
	out := h.run("2026-12-08T10:00", "team", "M0", "export everything")
	if !strings.Contains(out, "wd2law team staff") {
		t.Fatalf("team start should point at staff:\n%s", out)
	}
	if out := h.run("2026-12-08T10:01", "team", "status"); strings.Contains(out, "dev1") {
		t.Fatalf("a member exists before staff:\n%s", out)
	}
	if out := h.run("2026-12-08T10:01", "context"); !strings.Contains(out, "wd2law team staff") {
		t.Fatalf("unstaffed work should point at staff:\n%s", out)
	}

	out = h.run("2026-12-08T10:02", "team", "staff")
	for _, want := range []string{"staffed: dev1, dev2", "member dev1 (impl", "member dev2 (impl",
		"wd2law team join TM1 dev1", "wd2law team join TM1 dev2", "sub-agent",
		"same turn", "concurrently", "no `cwd` argument"} {
		if !strings.Contains(out, want) {
			t.Fatalf("staff missing %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("staff started an agent itself")
	}
	lt, err := loadLive(h.store(), "TM1")
	if err != nil {
		t.Fatal(err)
	}
	if len(lt.Members) != 2 || lt.Members[0].Launch != "host" || lt.Members[0].PID != 0 {
		t.Fatalf("staffed members = %+v", lt.Members)
	}
	if o := lt.task("M0-T01").Owners["impl"]; o != "dev1" {
		t.Fatalf("M0-T01 owned by %q", o)
	}
	if o := lt.task("M0-T02").Owners["impl"]; o != "dev2" {
		t.Fatalf("M0-T02 owned by %q", o)
	}

	// idempotent: every ready task has a member, so a second staff adds nothing
	if out := h.run("2026-12-08T10:03", "team", "staff"); !strings.Contains(out, "nothing to staff") {
		t.Fatalf("second staff:\n%s", out)
	}
	if lt, _ = loadLive(h.store(), "TM1"); len(lt.Members) != 2 {
		t.Fatalf("second staff added members: %d", len(lt.Members))
	}
}

// team --roles sets the default member counts; staff --roles overrides it.
func TestTeamStaffRoles(t *testing.T) {
	h, _, _ := newTeamRepo(t, "verify=false")
	h.run("2026-12-08T10:00", "team", "M0", "export everything", "--roles", "impl:1")
	if out := h.run("2026-12-08T10:01", "team", "staff"); !strings.Contains(out, "staffed: dev1") || strings.Contains(out, "dev2") {
		t.Fatalf("roles impl:1:\n%s", out)
	}
	if out := h.run("2026-12-08T10:02", "team", "staff", "--roles", "impl:2"); !strings.Contains(out, "staffed: dev2") {
		t.Fatalf("roles impl:2:\n%s", out)
	}
}

// team_max_parallel caps the members waiting to start.
func TestTeamStaffParallel(t *testing.T) {
	h, _, _ := newTeamRepo(t, "verify=false", "team_max_parallel=1")
	h.run("2026-12-08T10:00", "team", "M0", "export everything")
	if out := h.run("2026-12-08T10:01", "team", "staff"); !strings.Contains(out, "team_max_parallel") || !strings.Contains(out, "staffed: dev1") {
		t.Fatalf("cap:\n%s", out)
	}
}
