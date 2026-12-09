package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesismal/wd2law/internal/store"
)

// wsLoopHarness is a workspace of two repos with clean trees: api has a ready
// task, web's task waits on api's.
func wsLoopHarness(t *testing.T) (h *harness, api, web, marker string) {
	t.Helper()
	h = newHarness(t)
	marker = filepath.Join(t.TempDir(), "launched")
	repo := func(name string) string {
		dir := filepath.Join(h.root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Alice"}, {"config", "user.email", "a@example.com"}, {"config", "commit.gpgsign", "false"}} {
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %s", args, out)
			}
		}
		h.runAt(dir, "2026-12-08T09:00", "init", "--lang", "en", "--conv", "verify=false",
			"--conv", "team_launch=echo {member} >> "+marker, "--conv", "team_worktrees=../wt-"+name)
		return dir
	}
	api, web = repo("api"), repo("web")
	h.run("2026-12-08T09:05", "workspace", "init", "--name", "acme", "--lang", "en")
	h.run("2026-12-08T09:06", "workspace", "add", "api", "web")
	h.runAt(api, "2026-12-08T09:01", "ms", "add", "Core")
	h.runAt(api, "2026-12-08T09:02", "task", "add", "M0", "API first")
	h.runAt(web, "2026-12-08T09:03", "ms", "add", "Core")
	h.runAt(web, "2026-12-08T09:04", "task", "add", "M0", "Web on API", "--deps", "api:M0-T01")
	for _, dir := range []string{api, web} {
		gitIn(t, dir, "add", "-A")
		gitIn(t, dir, "commit", "-q", "-m", "wd2law state")
	}
	return h, api, web, marker
}

// One tick starts a loop only where work is ready; the repo that waits on the
// other is left alone until that other repo is done.
func TestWorkspaceLoop(t *testing.T) {
	h, api, web, marker := wsLoopHarness(t)

	out := h.run("2026-12-08T10:00", "workspace", "loop", "--once")
	want(t, out, "api", "TM1 0/1", "started", "web", "nothing ready")
	waitFor(t, marker, "dev1")
	waitTurnsIn(t, api, "TM1")

	// api's task is done: the next tick starts a loop in web, which waited on it
	s, err := store.Open(api, store.Identity{Name: "Alice"})
	if err != nil {
		t.Fatal(err)
	}
	tk, err := s.Task("M0-T01")
	if err != nil {
		t.Fatal(err)
	}
	tk.Status = store.TaskDone
	if err := s.SaveTask(tk); err != nil {
		t.Fatal(err)
	}

	out = h.run("2026-12-08T10:10", "workspace", "loop", "--once")
	want(t, out, "api", "web", "TM1 0/1", "started")
	waitTurnsIn(t, web, "TM1")

	// status lists each repo's loop, next work and merged count
	out = h.run("2026-12-08T10:20", "workspace", "loop", "status")
	want(t, out, "acme · 2 repos", "api", "TM1", "web")

	// stop stops every loop in the workspace
	out = h.run("2026-12-08T10:30", "workspace", "loop", "stop")
	want(t, out, "api", "web")
	out = h.run("2026-12-08T10:31", "workspace", "loop", "status")
	want(t, out, "stopped")
}

// A repo led by hand (a team, not a loop) is left alone.
func TestWorkspaceLoopLeavesLeadTeams(t *testing.T) {
	h, api, _, _ := wsLoopHarness(t)
	h.runAt(api, "2026-12-08T10:00", "team", "M0")
	out := h.run("2026-12-08T10:01", "workspace", "loop", "--once")
	want(t, out, "api", "a team is led here", "web", "nothing ready")
	if strings.Contains(out, "started") {
		t.Fatalf("the supervisor started something over a hand-led team:\n%s", out)
	}
}
