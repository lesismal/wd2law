package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// crossTeamHarness is a workspace of two repos: web's M0-T01 waits on api's
// M0-T01. Members are "launched" by an echo, as in the other team tests.
func crossTeamHarness(t *testing.T) (h *harness, api, web, marker string) {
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
	// the workspace has to exist before a task may wait on another repo
	h.run("2026-12-08T09:05", "workspace", "init", "--name", "acme", "--lang", "en")
	h.run("2026-12-08T09:06", "workspace", "add", "api", "web")
	h.runAt(api, "2026-12-08T09:01", "ms", "add", "Core")
	h.runAt(api, "2026-12-08T09:02", "task", "add", "M0", "API first")
	h.runAt(web, "2026-12-08T09:03", "ms", "add", "Core")
	h.runAt(web, "2026-12-08T09:04", "task", "add", "M0", "Web on API", "--deps", "api:M0-T01")
	commitFile(t, web, "app.txt", "v1\n", "init")
	gitIn(t, web, "add", "-A")
	gitIn(t, web, "commit", "-q", "-m", "wd2law state")
	return h, api, web, marker
}

// waitTurnsIn waits until no agent the loop launched in dir still runs.
func waitTurnsIn(t *testing.T, dir, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s, err := store.Open(dir, store.Identity{Name: "Alice"})
		if err != nil {
			t.Fatal(err)
		}
		lt, err := loadLive(s, id)
		if err != nil {
			t.Fatal(err)
		}
		if runningCount(lt) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("launched agents never exited")
}

// The team lead sees a cross-repo wait, works the other repo with one command
// and the task becomes ready by itself once that repo is done.
func TestTeamCrossRepoWait(t *testing.T) {
	h, api, web, _ := crossTeamHarness(t)
	out := h.runAt(web, "2026-12-08T10:00", "team", "M0")
	want(t, out, "team TM1", "M0-T01")

	out = h.runAt(web, "2026-12-08T10:01", "team", "status")
	want(t, out, "waits on api:M0-T01 [todo]", "another repo: wd2law -C ../api start M0-T01")

	// api finishes it: nothing was added, reset or poked here
	h.runAt(api, "2026-12-08T10:05", "task", "set", "M0-T01", "--status", "done")
	out = h.runAt(web, "2026-12-08T10:06", "team", "status")
	want(t, out, "(no member)", "has no member")
	if strings.Contains(out, "waits on api:M0-T01") {
		t.Fatalf("still waiting after the dep is done:\n%s", out)
	}
}

// A loop with nothing ready for its role stays idle; once the other repo is
// done the next tick staffs and starts the work without anyone asking.
func TestLoopCrossRepoUnblocks(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	h, api, web, marker := crossTeamHarness(t)
	out := h.runAt(web, "2026-12-08T10:00", "loop", "M0", "--once")
	want(t, out, "team TM1")
	if strings.Contains(out, "added dev1") {
		t.Fatalf("staffed a member with nothing ready:\n%s", out)
	}

	h.runAt(api, "2026-12-08T10:05", "task", "set", "M0-T01", "--status", "done")
	out = h.runAt(web, "2026-12-08T10:06", "loop", "--once")
	want(t, out, "added dev1 (impl")
	waitFor(t, marker, "dev1")
	waitTurnsIn(t, web, "TM1")
}

// Tasks added to the team's milestone later are taken in by the next look,
// so a growing plan needs no `team add`.
func TestTeamScopeRefresh(t *testing.T) {
	h, _, web, _ := crossTeamHarness(t)
	h.runAt(web, "2026-12-08T10:00", "team", "M0")
	h.runAt(web, "2026-12-08T10:01", "task", "add", "M0", "Later task")
	out := h.runAt(web, "2026-12-08T10:02", "team", "status")
	want(t, out, "took in M0-T02", "M0-T02")
}
