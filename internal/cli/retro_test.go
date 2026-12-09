package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetro(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude,codex", "--conv", "verify=false")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:02", "task", "add", "M0", "No acceptance here")
	// done by changing the status only: no session, no commits (L03)
	h.run("2026-12-01T09:03", "task", "set", "M0-T01", "--status", "done")
	// still open and without acceptance criteria (L04)
	h.run("2026-12-01T09:04", "task", "add", "M0", "Another one")

	out := h.run("2026-12-02T10:00", "retro")
	for _, want := range []string{"retro 2026-11-04 → 2026-12-02", "1 done", "S02", "S03", "wd2law retro --apply"} {
		if !strings.Contains(out, want) {
			t.Fatalf("retro misses %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "S09") {
		t.Fatalf("no sessions, so no note rule:\n%s", out)
	}

	var d map[string]any
	if err := json.Unmarshal([]byte(h.run("2026-12-02T10:01", "retro", "--json")), &d); err != nil {
		t.Fatal(err)
	}
	stats, _ := d["stats"].(map[string]any)
	if stats["tasks_done"].(float64) != 1 {
		t.Fatalf("stats: %v", stats)
	}
	if len(d["suggestions"].([]any)) == 0 {
		t.Fatalf("no suggestions: %v", d)
	}

	// --apply writes the rules into the project rules and syncs the block
	out = h.run("2026-12-02T10:02", "retro", "--apply")
	if !strings.Contains(out, "rules written and synced") {
		t.Fatalf("apply: %s", out)
	}
	rules := readFile(t, h.root, ".wd2law/rules/project.md")
	if !strings.Contains(rules, "## Retro") || !strings.Contains(rules, "acceptance criteria") {
		t.Fatalf("rules: %s", rules)
	}
	agents := readFile(t, h.root, "AGENTS.md")
	if !strings.Contains(agents, "acceptance criteria") || !strings.Contains(agents, "### Project rules") {
		t.Fatalf("AGENTS.md: %s", agents)
	}
	// applying twice replaces the proposal, it does not pile up
	h.run("2026-12-02T10:03", "retro", "--apply")
	if n := strings.Count(readFile(t, h.root, ".wd2law/rules/project.md"), "## Retro"); n != 1 {
		t.Fatalf("the proposal is added %d times", n)
	}
}

// A task finished outside the window is not counted.
func TestRetroPeriod(t *testing.T) {
	h := newHarness(t)
	h.run("2026-10-01T09:00", "init", "--lang", "en", "--conv", "verify=false")
	h.run("2026-10-01T09:01", "ms", "add", "Core")
	h.run("2026-10-01T09:02", "task", "add", "M0", "Old work")
	h.run("2026-10-02T09:03", "task", "set", "M0-T01", "--status", "done")
	out := h.run("2026-12-02T10:00", "retro")
	if !strings.Contains(out, "0 done") {
		t.Fatalf("old task counted:\n%s", out)
	}
	out = h.run("2026-12-02T10:01", "retro", "--since", "2026-09-01")
	if !strings.Contains(out, "1 done") {
		t.Fatalf("--since did not widen the window:\n%s", out)
	}
}

func readFile(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
