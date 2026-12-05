package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

// gitattributes makes git merge the append-only logs line by line, so several
// collaborators appending to the same monthly file never conflict.
const gitattributes = "*.jsonl merge=union\n"

func ensureGitattributes(s *store.Store, fix bool) bool {
	b, _ := os.ReadFile(s.Path(".gitattributes"))
	if strings.Contains(string(b), "*.jsonl merge=union") {
		return true
	}
	if fix {
		_ = store.WriteFile(s.Path(".gitattributes"), append(b, []byte(gitattributes)...))
	}
	return false
}

var deviceLine = regexp.MustCompile(`(?m)^[ \t]*device:[^\n]*\n`)

// deviceData lists shared files that still carry machine names (written by older
// versions); with fix it removes them: frontmatter `device:` lines, the
// `device` field of events, and the per-machine usage folders.
func deviceData(s *store.Store, fix bool) []string {
	var found []string
	// records: frontmatter only
	_ = filepath.WalkDir(s.Dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(s.Dir, p)
		if d.IsDir() {
			if rel == "local" || rel == "reports" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".md") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || !bytes.HasPrefix(b, []byte("---\n")) {
			return nil
		}
		end := bytes.Index(b[4:], []byte("\n---"))
		if end < 0 {
			return nil
		}
		fm := b[:4+end+1]
		if !deviceLine.Match(fm) {
			return nil
		}
		found = append(found, filepath.ToSlash(rel))
		if fix {
			out := append(deviceLine.ReplaceAll(fm, nil), b[4+end+1:]...)
			_ = store.WriteFile(p, out)
		}
		return nil
	})
	// events
	evs, _ := filepath.Glob(s.Path("events", "*.jsonl"))
	for _, fn := range evs {
		b, err := os.ReadFile(fn)
		if err != nil || !bytes.Contains(b, []byte(`"device":`)) {
			continue
		}
		rel, _ := filepath.Rel(s.Dir, fn)
		found = append(found, filepath.ToSlash(rel))
		if !fix {
			continue
		}
		var out bytes.Buffer
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for sc.Scan() {
			line := sc.Bytes()
			var ev store.Event
			if bytes.Contains(line, []byte(`"device":`)) && json.Unmarshal(line, &ev) == nil {
				line, _ = json.Marshal(ev) // Event has no device field: it is dropped
			}
			out.Write(line)
			out.WriteByte('\n')
		}
		_ = store.WriteFile(fn, out.Bytes())
	}
	// usage: per-machine folders become one file per month
	legacy, _ := filepath.Glob(s.Path("usage", "*", "*.jsonl"))
	flat, _ := filepath.Glob(s.Path("usage", "*.jsonl"))
	stale := len(legacy) > 0
	for _, fn := range flat {
		if b, _ := os.ReadFile(fn); bytes.Contains(b, []byte(`"device":`)) {
			stale = true
		}
	}
	if stale {
		found = append(found, "usage/")
		if fix {
			if recs, err := usage.Load(s); err == nil {
				for _, fn := range append(flat, legacy...) {
					_ = os.Remove(fn)
				}
				dirs, _ := filepath.Glob(s.Path("usage", "*"))
				for _, d := range dirs {
					if fi, err := os.Stat(d); err == nil && fi.IsDir() {
						_ = os.Remove(d) // only if now empty
					}
				}
				_ = usage.Append(s, recs)
			}
		}
	}
	return found
}
