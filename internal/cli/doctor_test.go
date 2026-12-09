package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A drifted install is one line per agent by default, every file with
// --verbose, and every file in --json: the detail is available without paying
// for it on every run.
func TestDoctorGroupsInstallProblems(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	h.run("2026-12-01T09:01", "install", "--agent", "claude")

	// the files the install wrote, from --dry-run --verbose
	list := h.run("2026-12-01T09:02", "install", "--agent", "claude", "--dry-run", "--verbose")
	var installed []string
	for _, line := range strings.Split(list, "\n") {
		if strings.HasPrefix(line, "  ") {
			installed = append(installed, strings.TrimSpace(line))
		}
	}
	if len(installed) == 0 {
		t.Fatalf("no installed files listed:\n%s", list)
	}
	broken := installed[0]
	if err := os.WriteFile(broken, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _ := h.runIn(h.root, "2026-12-01T09:03", "doctor")
	if !strings.Contains(out, "claude@global: 1 outdated") || !strings.Contains(out, "--verbose") {
		t.Fatalf("grouped doctor:\n%s", out)
	}
	if strings.Contains(out, broken) {
		t.Fatalf("doctor printed the file by default:\n%s", out)
	}
	if verbose, _ := h.runIn(h.root, "2026-12-01T09:04", "doctor", "--verbose"); !strings.Contains(verbose, broken) {
		t.Fatalf("--verbose should name the file:\n%s", verbose)
	}
	var res struct {
		Problems []string `json:"problems"`
	}
	if out, _ := h.runIn(h.root, "2026-12-01T09:05", "doctor", "--json"); json.Unmarshal([]byte(out), &res) != nil || len(res.Problems) != 1 || !strings.Contains(res.Problems[0], broken) {
		t.Fatalf("--json keeps every file:\n%s", out)
	}

	// a clean install has no problems again
	h.run("2026-12-01T09:06", "install", "--agent", "claude", "--force")
	if out := h.run("2026-12-01T09:07", "doctor"); !strings.Contains(out, "✓ all good") && !strings.Contains(out, "✓ no problems") {
		t.Fatalf("after reinstall: %s", out)
	}
}

// --dry-run prints one line per agent and counts what would change; --verbose
// lists the paths.
func TestInstallDryRunSummary(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	out := h.run("2026-12-01T09:01", "install", "--agent", "claude", "--dry-run")
	if !strings.Contains(out, "files (") || !strings.Contains(out, "new, ") {
		t.Fatalf("summary: %s", out)
	}
	if strings.Contains(out, ".claude/skills") {
		t.Fatalf("dry run listed every path by default: %s", out)
	}
	long := h.run("2026-12-01T09:02", "install", "--agent", "claude", "--dry-run", "--verbose")
	if !strings.Contains(long, filepath.Join("skills", "wd2law", "SKILL.md")) {
		t.Fatalf("--verbose should list paths: %s", long)
	}
}
