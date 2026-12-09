package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestBoolFlagsDeclared guards a whole class of bug: Bool called on a flag that
// is not in boolFlags makes the parser take the next word as that flag's value,
// so `--some-switch -C dir` would silently lose the directory.
func TestBoolFlagsDeclared(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`Bool\("([a-z-]+)"\)`)
	seen := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			seen[m[1]] = true
		}
	}
	if len(seen) == 0 {
		t.Fatal("no Args.Bool calls found; the test itself is broken")
	}
	for k := range seen {
		if !boolFlags[k] {
			t.Errorf("Args.Bool(%q) is not in boolFlags: it would swallow the next argument", k)
		}
	}
}
