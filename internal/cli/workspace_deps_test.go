package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestCrossRepoDeps exercises a task that depends on a task in another repo of
// the same workspace: repo:M1-T03.
func TestCrossRepoDeps(t *testing.T) {
	h, dirs := wsHarness(t)
	alpha, beta := dirs[0], dirs[1]
	h.run("2026-12-01T10:00", "workspace", "init", "--name", "acme", "--lang", "en")
	h.run("2026-12-01T10:01", "workspace", "add", "alpha", "beta")

	// beta waits on alpha's task; the member name is kept, the id is upper-cased
	out, err := h.runIn(beta, "2026-12-01T10:10", "task", "add", "M0", "Beta on top of alpha", "--deps", "alpha:m0-t01")
	if err != nil {
		t.Fatal(out, err)
	}
	if out, err := h.runIn(beta, "2026-12-01T10:11", "task", "show", "M0-T02"); err != nil || !strings.Contains(out, "alpha:M0-T01 (todo)") {
		t.Fatalf("task show deps: %v\n%s", err, out)
	}

	// not ready while alpha's task is open: the next ready task is the local one
	if out, err := h.runIn(beta, "2026-12-01T10:12", "task", "next"); err != nil || !strings.Contains(out, "M0-T01") {
		t.Fatalf("next before the dep is done: %v\n%s", err, out)
	}
	// starting it anyway warns about the cross-repo wait
	if out, err := h.runIn(beta, "2026-12-01T10:13", "start", "M0-T02"); err != nil || !strings.Contains(out, "waits on alpha:M0-T01 [todo]") {
		t.Fatalf("start warning: %v\n%s", err, out)
	}
	h.runIn(beta, "2026-12-01T10:14", "session", "close")
	if out, err := h.runIn(beta, "2026-12-01T10:15", "task", "set", "M0-T02", "--status", "todo"); err != nil {
		t.Fatalf("reset to todo: %v\n%s", err, out)
	}

	// alpha finishes its task: beta's dependency is met
	if out, err := h.runIn(alpha, "2026-12-01T10:20", "start", "M0-T01"); err != nil {
		t.Fatal(out, err)
	}
	if out, err := h.runIn(alpha, "2026-12-01T10:21", "done", "--check", "all"); err != nil {
		t.Fatal(out, err)
	}
	if out, err := h.runIn(beta, "2026-12-01T10:30", "task", "show", "M0-T02"); err != nil || !strings.Contains(out, "alpha:M0-T01 (done)") {
		t.Fatalf("task show after done: %v\n%s", err, out)
	}
	h.runIn(beta, "2026-12-01T10:31", "task", "set", "M0-T01", "--status", "done")
	if out, err := h.runIn(beta, "2026-12-01T10:32", "task", "next"); err != nil || !strings.Contains(out, "M0-T02") {
		t.Fatalf("next after the dep is done: %v\n%s", err, out)
	}

	// a member that does not exist, and a task that does not exist, are refused
	if out, err := h.runIn(beta, "2026-12-01T10:40", "task", "add", "M0", "Bad", "--deps", "nope:M0-T01"); err == nil || !strings.Contains(out+err.Error(), "no member") {
		t.Fatalf("unknown member: %v\n%s", err, out)
	}
	if out, err := h.runIn(beta, "2026-12-01T10:41", "task", "add", "M0", "Bad", "--deps", "alpha:M9-T99"); err == nil || !strings.Contains(out+err.Error(), "not found") {
		t.Fatalf("unknown task: %v\n%s", err, out)
	}
	// doctor reports a reference that no longer resolves
	if out, err := h.runIn(beta, "2026-12-01T10:42", "task", "add", "M0", "Waits on a removed member"); err != nil {
		t.Fatal(out, err)
	}
	h.run("2026-12-01T10:43", "workspace", "remove", "alpha")
	if out, _ := h.runIn(beta, "2026-12-01T10:44", "doctor", "--json"); !strings.Contains(out, "L08") {
		t.Fatalf("doctor should flag the dangling ref:\n%s", out)
	}
}

// A cross-repo dependency outside a workspace is an error with a way out.
func TestCrossRepoDepNeedsWorkspace(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "First")
	out, err := h.runIn(h.root, "2026-12-01T09:03", "task", "add", "M0", "Second", "--deps", "api:M0-T01")
	if err == nil || !strings.Contains(out+err.Error(), "needs a workspace") {
		t.Fatalf("cross-repo dep outside a workspace: %v\n%s", err, out)
	}
	// a local dependency still works
	if out, err := h.runIn(h.root, "2026-12-01T09:04", "task", "add", "M0", "Second", "--deps", "M0-T01"); err != nil {
		t.Fatalf("local dep: %v\n%s", err, out)
	}
}

// DepStatus resolves a workspace member by its stored relative path too.
func TestCrossRepoDepByPath(t *testing.T) {
	h, dirs := wsHarness(t)
	_ = dirs
	if out, err := h.runIn(filepath.Join(h.root, "beta"), "2026-12-01T10:00", "ms", "add", "Next"); err != nil {
		t.Fatal(out, err)
	}
	h.run("2026-12-01T10:01", "workspace", "init", "--name", "acme", "--lang", "en")
	h.run("2026-12-01T10:02", "workspace", "add", "alpha", "beta")
	out, err := h.runIn(filepath.Join(h.root, "beta"), "2026-12-01T10:03", "task", "add", "M0", "By path", "--deps", "./alpha:M0-T01")
	if err != nil {
		t.Fatalf("dep by path: %v\n%s", err, out)
	}
	if out, err := h.runIn(filepath.Join(h.root, "beta"), "2026-12-01T10:04", "task", "show", "M0-T02"); err != nil || !strings.Contains(out, "./alpha:M0-T01 (todo)") {
		t.Fatalf("dep by path show: %v\n%s", err, out)
	}
}
