package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAll(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WD2LAW_HOME", filepath.Join(home, ".wd2law"))
	for _, a := range Adapters {
		res, err := Install(a, "", false)
		if err != nil {
			t.Fatalf("%s: %v", a.Name, err)
		}
		if len(res.Written)+len(res.Unchanged) == 0 {
			t.Fatalf("%s installed nothing", a.Name)
		}
		again, _ := Install(a, "", false)
		if len(again.Written) != 0 {
			t.Fatalf("%s: reinstall rewrote %v", a.Name, again.Written)
		}
	}
	toml, err := os.ReadFile(filepath.Join(home, ".gemini/commands/wd2law-status.toml"))
	if err != nil || !strings.Contains(string(toml), "{{args}}") || !strings.HasPrefix(string(toml), "description = ") {
		t.Fatalf("gemini toml: %s %v", toml, err)
	}
	cur, _ := os.ReadFile(filepath.Join(home, ".cursor/commands/wd2law-plan.md"))
	if strings.HasPrefix(string(cur), "---") || strings.Contains(string(cur), "$ARGUMENTS") || !strings.Contains(string(cur), ".wd2law/skills/wd2law/references/planning.md") {
		t.Fatalf("cursor md: %s", cur)
	}
	if _, err := os.Stat(filepath.Join(home, ".hermes/skills/wd2law/wd2law/commands/done.md")); err != nil {
		t.Fatal("hermes: commands should live inside the skill")
	}
	if p := Check(); len(p) != 0 {
		t.Fatalf("check: %v", p)
	}
	// a user's own file is never overwritten
	own := filepath.Join(home, ".claude/commands/wd2law-status.md")
	Uninstall(Adapters[0], "")
	os.WriteFile(own, []byte("mine"), 0o644)
	res, _ := Install(Adapters[0], "", false)
	if len(res.Skipped) != 1 {
		t.Fatalf("skipped = %v", res.Skipped)
	}
	for _, a := range Adapters {
		Uninstall(a, "")
	}
	left := 0
	filepath.Walk(home, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() && !strings.HasSuffix(p, "installed.json") && p != own {
			left++
			t.Log(p)
		}
		return nil
	})
	if left != 0 {
		t.Fatalf("%d files left after uninstall", left)
	}
}
