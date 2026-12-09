package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// wsHarness sets up a workspace root with three member repos, each a wd2law
// project with one milestone and one task.
func wsHarness(t *testing.T) (*harness, []string) {
	t.Helper()
	h := newHarness(t)
	var dirs []string
	for _, name := range []string{"alpha", "beta", "gamma"} {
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
		if out, err := h.runIn(dir, "2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false"); err != nil {
			t.Fatalf("init %s: %v %s", name, err, out)
		}
		if out, err := h.runIn(dir, "2026-12-01T09:01", "ms", "add", "Core"); err != nil {
			t.Fatalf("ms add %s: %v %s", name, err, out)
		}
		if out, err := h.runIn(dir, "2026-12-01T09:02", "task", "add", "M0", name+" work"); err != nil {
			t.Fatalf("task add %s: %v %s", name, err, out)
		}
		dirs = append(dirs, dir)
	}
	return h, dirs
}

func TestWorkspace(t *testing.T) {
	h, dirs := wsHarness(t)
	alpha, beta, gamma := dirs[0], dirs[1], dirs[2]

	if out := h.run("2026-12-01T10:00", "workspace", "init", "--name", "acme", "--lang", "en"); !strings.Contains(out, "acme") {
		t.Fatalf("workspace init: %s", out)
	}
	// idempotent
	h.run("2026-12-01T10:01", "workspace", "init")
	if out := h.run("2026-12-01T10:02", "workspace", "add", "alpha", "beta"); !strings.Contains(out, "added alpha alpha") || !strings.Contains(out, "added beta beta") {
		t.Fatalf("workspace add: %s", out)
	}
	h.run("2026-12-01T10:03", "workspace", "add", gamma)
	// adding a project under another name is refused while it is already there
	if err := h.fail("2026-12-01T10:04", "workspace", "add", "alpha", "--name", "other"); !strings.Contains(err, "already a member") {
		t.Fatalf("duplicate add: %s", err)
	}

	// one repo gets ahead: it is what a workspace view is for
	if out, err := h.runIn(alpha, "2026-12-01T10:10", "start", "M0-T01"); err != nil {
		t.Fatal(out, err)
	}
	if out, err := h.runIn(alpha, "2026-12-01T10:11", "done", "--check", "all"); err != nil {
		t.Fatal(out, err)
	}

	out := h.run("2026-12-01T11:00", "workspace", "list")
	for _, want := range []string{"acme · 3 repos", "alpha", "beta", "gamma"} {
		if !strings.Contains(out, want) {
			t.Fatalf("workspace list misses %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "1/3") {
		t.Fatalf("workspace list totals:\n%s", out)
	}

	// status in the workspace root is the workspace view
	if out := h.run("2026-12-01T11:01", "status"); !strings.Contains(out, "acme · 3 repos") {
		t.Fatalf("workspace status:\n%s", out)
	}
	// show adds each member's milestones
	if out := h.run("2026-12-01T11:02", "workspace", "show"); !strings.Contains(out, "alpha") || !strings.Contains(out, "Core") {
		t.Fatalf("workspace show:\n%s", out)
	}

	// a project inside the workspace still wins
	if out, err := h.runIn(alpha, "2026-12-01T11:03", "status"); err != nil || strings.Contains(out, "acme") {
		t.Fatalf("member status should be its own: %v\n%s", err, out)
	}

	// context points at each member's next work and how to drive it
	out = h.run("2026-12-01T11:04", "context")
	// bare `wd2law` in the workspace root is that same context
	if bare := h.run("2026-12-01T11:04"); !strings.Contains(bare, "acme · 3 repos") {
		t.Fatalf("bare workspace context:\n%s", bare)
	}
	if !strings.Contains(out, "beta") || !strings.Contains(out, "M0-T01") || !strings.Contains(out, "wd2law start") {
		t.Fatalf("workspace context:\n%s", out)
	}

	// driving from the workspace root enters the member repo
	out = h.run("2026-12-01T11:10", "start", "beta")
	if !strings.Contains(out, "beta") || !strings.Contains(out, "M0-T01") {
		t.Fatalf("workspace start beta:\n%s", out)
	}
	if out, err := h.runIn(beta, "2026-12-01T11:11", "context"); err != nil || !strings.Contains(out, "S2026") {
		t.Fatalf("beta session was not opened: %v\n%s", err, out)
	}
	// the task may be named: <member>:<task>
	if out := h.run("2026-12-01T11:12", "start", "gamma:M0-T01"); !strings.Contains(out, "M0-T01") {
		t.Fatalf("workspace start gamma:M0-T01:\n%s", out)
	}

	// a name that is not a member, and a bare start in the root, are refused
	if err := h.fail("2026-12-01T11:13", "start", "nope"); !strings.Contains(err, "no member") {
		t.Fatalf("unknown member: %s", err)
	}
	if err := h.fail("2026-12-01T11:14", "start"); !strings.Contains(err, "workspace, not a project") {
		t.Fatalf("bare workspace start: %s", err)
	}
	// a project command in the workspace root says where to run it
	if err := h.fail("2026-12-01T11:15", "task", "list"); !strings.Contains(err, "workspace, not a project") {
		t.Fatalf("project command in workspace: %s", err)
	}

	// report makes the portfolio over the members
	out = h.run("2026-12-01T11:20", "report")
	p := filepath.Join(h.root, ".wd2law", "reports", "2026-12-01", "portfolio.html")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("portfolio: %v\n%s", err, out)
	}

	// a member whose directory is gone is shown, not fatal
	if err := os.RemoveAll(filepath.Join(gamma, ".wd2law")); err != nil {
		t.Fatal(err)
	}
	if out := h.run("2026-12-01T11:30", "workspace", "list"); !strings.Contains(out, "missing") {
		t.Fatalf("missing member:\n%s", out)
	}
	if out := h.run("2026-12-01T11:31", "workspace", "remove", "gamma"); !strings.Contains(out, "removed gamma") {
		t.Fatalf("workspace remove:\n%s", out)
	}
	if out := h.run("2026-12-01T11:32", "workspace", "list"); strings.Contains(out, "gamma") || !strings.Contains(out, "2 repos") {
		t.Fatalf("after remove:\n%s", out)
	}
}

func TestWorkspaceJson(t *testing.T) {
	h, _ := wsHarness(t)
	h.run("2026-12-01T10:00", "workspace", "init", "--name", "acme", "--lang", "en")
	h.run("2026-12-01T10:01", "workspace", "add", "alpha", "beta")
	out := h.run("2026-12-01T10:02", "workspace", "list", "--json")
	if !strings.Contains(out, `"name": "acme"`) || !strings.Contains(out, `"path": "alpha"`) || !strings.Contains(out, `"percent"`) {
		t.Fatalf("workspace list --json:\n%s", out)
	}
	out = h.run("2026-12-01T10:03", "context", "--json")
	if !strings.Contains(out, `"workspace": "acme"`) || !strings.Contains(out, `"next"`) {
		t.Fatalf("workspace context --json:\n%s", out)
	}
}

func TestWorkspaceInitInProject(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en")
	if err := h.fail("2026-12-01T09:01", "workspace", "init"); !strings.Contains(err, "is a project, not a workspace") {
		t.Fatalf("workspace init in a project: %s", err)
	}
	if err := h.fail("2026-12-01T09:02", "workspace", "add", "x"); !strings.Contains(err, "no workspace") {
		t.Fatalf("workspace add outside a workspace: %s", err)
	}
	if err := h.fail("2026-12-01T09:03", "workspace"); !strings.Contains(err, "needs an action") {
		t.Fatalf("workspace without an action: %s", err)
	}
}
