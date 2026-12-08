package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	if r, err := filepath.EvalSymlinks(home); err == nil {
		home = r
	}
	root := filepath.Join(home, "src", "app")
	for in, want := range map[string]string{
		root + "/internal/a.go":                 "internal/a.go",
		"see " + root + ".":                     "see ..",
		`"refs": ["` + root + `"]`:              `"refs": ["."]`,
		root + "2/x.go":                         "~/" + filepath.Join("src", "app2") + "/x.go", // a sibling repo is not this project
		home + "/notes/todo.md":                 "~/notes/todo.md",
		"/Users/bob/work/app/main.go":           "~/work/app/main.go",
		"/home/carol/app/x and /usr/bin/go":     "~/app/x and /usr/bin/go",
		`C:\Users\dave\app\x.go`:                `~/app\x.go`,
		`{"note":"C:\\Users\\dave\\app\\x.go"}`: `{"note":"~/app\\x.go"}`,
		"internal/a.go stays":                   "internal/a.go stays",
	} {
		if got := string(Portable(root, []byte(in))); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestSharedRoot(t *testing.T) {
	t.Setenv("WD2LAW_HOME", filepath.Join(t.TempDir(), ".wd2law"))
	root := t.TempDir()
	for p, want := range map[string]bool{
		filepath.Join(root, DirName, "plans", "M0", "T01.md"):   true,
		filepath.Join(root, DirName, "handoff.md"):              true,
		filepath.Join(root, DirName, "local", "state.json"):     false,
		filepath.Join(Home(), "projects.json"):                  false,
		filepath.Join(root, "CLAUDE.md"):                        false,
		filepath.Join(os.TempDir(), "unrelated", "x", "y.json"): false,
	} {
		if _, got := sharedRoot(p); got != want {
			t.Errorf("%s: %v want %v", p, got, want)
		}
	}
}
