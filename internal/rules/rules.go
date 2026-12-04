// Package rules maintains wd2law's managed block inside agent rules files
// (CLAUDE.md, AGENTS.md, GEMINI.md, ...), leaving everything else untouched.
package rules

import (
	"os"
	"strings"
)

const (
	Begin = "<!-- wd2law:begin -->"
	End   = "<!-- wd2law:end -->"
)

// Upsert replaces the managed block in path (or appends it) and reports whether the file changed.
func Upsert(path, block string) (bool, error) {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	src := string(old)
	managed := Begin + "\n" + strings.TrimSpace(block) + "\n" + End
	var out string
	if i := strings.Index(src, Begin); i >= 0 {
		j := strings.Index(src[i:], End)
		if j < 0 {
			out = src[:i] + managed + "\n"
		} else {
			out = src[:i] + managed + src[i+j+len(End):]
		}
	} else if strings.TrimSpace(src) == "" {
		out = managed + "\n"
	} else {
		out = strings.TrimRight(src, "\n") + "\n\n" + managed + "\n"
	}
	if out == src {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// Remove deletes the managed block from path; it deletes the file if nothing else remains.
func Remove(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	src := string(b)
	i := strings.Index(src, Begin)
	if i < 0 {
		return false, nil
	}
	j := strings.Index(src[i:], End)
	if j < 0 {
		return false, nil
	}
	out := strings.TrimSpace(src[:i] + src[i+j+len(End):])
	if out == "" {
		return true, os.Remove(path)
	}
	return true, os.WriteFile(path, []byte(out+"\n"), 0o644)
}

// Has reports whether path contains a managed block.
func Has(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), Begin) && strings.Contains(string(b), End)
}
