package store

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Shared files under .wd2law/ are committed and read by every collaborator,
// so they never keep one person's absolute paths:
//   - paths inside the project become relative to the project root ("." for the root);
//   - other paths under a home directory become "~/..." (this user's home, and the
//     usual /Users/<name>, /home/<name>, C:\Users\<name> forms from anyone's machine).
// local/ is this device's own state and keeps absolute paths.

var foreignHome = regexp.MustCompile(`(?:/Users/|/home/)[A-Za-z0-9._-]+/|[A-Za-z]:(?:\\\\|\\)Users(?:\\\\|\\)[A-Za-z0-9._ -]+(?:\\\\|\\)`)

// Portable rewrites absolute paths in b for the project at root.
func Portable(root string, b []byte) []byte {
	s := string(b)
	home, _ := os.UserHomeDir()
	s = replacePrefix(s, variants(root), ".", "")
	if home != "" && home != "/" {
		s = replacePrefix(s, variants(home), "~", "~/")
	}
	s = foreignHome.ReplaceAllString(s, "~/")
	return []byte(s)
}

// variants returns the spellings of an absolute directory that may appear in
// text: as given, symlink-resolved, with forward slashes and JSON-escaped.
func variants(dir string) []string {
	if dir == "" || !filepath.IsAbs(dir) {
		return nil
	}
	set := map[string]bool{filepath.Clean(dir): true}
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		set[r] = true
	}
	for v := range set {
		set[filepath.ToSlash(v)] = true
		if strings.Contains(v, `\`) {
			set[strings.ReplaceAll(v, `\`, `\\`)] = true
		}
	}
	var out []string
	for v := range set {
		if v != "/" && v != "." {
			out = append(out, v)
		}
	}
	// longest first so /private/var/x wins over /var/x
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// replacePrefix turns "<dir>/rest" into prefix+"rest" and a bare "<dir>" into bare.
func replacePrefix(s string, dirs []string, bare, prefix string) string {
	for _, d := range dirs {
		if !strings.Contains(s, d) {
			continue
		}
		// a path ends at a separator, a character that cannot be part of a name,
		// a sentence-ending '.' or the end of the text
		re := regexp.MustCompile(regexp.QuoteMeta(d) + `(\\\\|\\|/|\.(?:[^A-Za-z0-9_\-]|$)|[^A-Za-z0-9._\-/\\]|$)`)
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			sep := m[len(d):]
			if sep == "/" || sep == `\` || sep == `\\` {
				return prefix
			}
			return bare + sep
		})
	}
	return s
}

// sharedRoot reports the project root when path is a shared file inside a
// project's .wd2law/ directory (not local/, not the global ~/.wd2law).
func sharedRoot(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if filepath.Base(dir) == DirName {
			if filepath.Clean(dir) == filepath.Clean(Home()) {
				return "", false
			}
			rel, _ := filepath.Rel(dir, abs)
			if strings.HasPrefix(filepath.ToSlash(rel), "local/") {
				return "", false
			}
			return filepath.Dir(dir), true
		}
		if parent := filepath.Dir(dir); parent == dir {
			return "", false
		}
	}
}

// portableFor applies Portable when path is a shared .wd2law file.
func portableFor(path string, b []byte) []byte {
	if root, ok := sharedRoot(path); ok {
		return Portable(root, b)
	}
	return b
}
