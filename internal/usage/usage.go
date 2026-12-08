// Package usage collects token usage from agents' local logs and attributes it
// to people, agents, models, wd2law sessions, tasks, milestones and code modules.
// Only counts and file paths are read, never conversation content.
package usage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// Record is one aggregated line of .wd2law/usage/YYYY-MM.jsonl.
type Record struct {
	TS      string   `json:"ts"` // start of the hour, RFC 3339
	Agent   string   `json:"agent"`
	Src     string   `json:"src,omitempty"` // the agent's own session id
	Model   string   `json:"model,omitempty"`
	By      string   `json:"by"`
	Branch  string   `json:"branch,omitempty"`
	Session string   `json:"session,omitempty"` // wd2law session
	Team    string   `json:"team,omitempty"`    // the session's team and role, in a team
	Role    string   `json:"role,omitempty"`
	Tasks   []string `json:"tasks,omitempty"`
	Ms      string   `json:"ms,omitempty"`
	Module  string   `json:"module"`
	In      int64    `json:"in"`               // uncached input
	Out     int64    `json:"out"`              // output (incl. reasoning)
	CR      int64    `json:"cr,omitempty"`     // cache read
	CW      int64    `json:"cw,omitempty"`     // cache write
	Reason  int64    `json:"reason,omitempty"` // reasoning part of Out, if known
	N       int64    `json:"n"`                // model calls
	Manual  bool     `json:"manual,omitempty"`
}

// Total is all tokens processed.
func (r Record) Total() int64 { return r.In + r.Out + r.CR + r.CW }

// Raw is one model call read from an agent log.
type Raw struct {
	Key                     string // unique within its source file
	TS                      time.Time
	Agent                   string
	Src                     string
	Model                   string
	Branch                  string
	Turn                    string   // calls in one user turn share module attribution
	Files                   []string // absolute paths the call touched
	In, Out, CR, CW, Reason int64
}

// Load reads all usage records of a project, from everyone.
func Load(s *store.Store) ([]Record, error) {
	files, _ := filepath.Glob(s.Path("usage", "*.jsonl"))
	legacy, _ := filepath.Glob(s.Path("usage", "*", "*.jsonl")) // older per-machine layout
	files = append(files, legacy...)
	if s.Member {
		own, _ := filepath.Glob(filepath.Join(s.UsageDir(), "*.jsonl"))
		files = append(files, own...)
	}
	sort.Strings(files)
	var out []Record
	for _, fn := range files {
		f, err := os.Open(fn)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var r Record
			if json.Unmarshal(sc.Bytes(), &r) == nil && r.TS != "" {
				out = append(out, r)
			}
		}
		f.Close()
	}
	return out, nil
}

// Append adds records to the monthly files, which every collaborator appends
// to; .wd2law/.gitattributes merges them with git's union driver.
func Append(s *store.Store, recs []Record) error {
	byFile := map[string][]Record{}
	for _, r := range recs {
		t, ok := store.ParseTime(r.TS)
		if !ok {
			t = store.Now()
		}
		fn := filepath.Join(s.UsageDir(), t.In(store.Zone()).Format("2006-01")+".jsonl")
		byFile[fn] = append(byFile[fn], r)
	}
	for fn, rs := range byFile {
		if err := os.MkdirAll(filepath.Dir(fn), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(fn, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		w := bufio.NewWriter(f)
		for _, r := range rs {
			b, _ := json.Marshal(r)
			w.Write(store.Portable(s.Root, b))
			w.WriteByte('\n')
		}
		if err := w.Flush(); err != nil {
			f.Close()
			return err
		}
		f.Close()
	}
	return nil
}

// Cursor remembers what this checkout has counted already (local/, git-ignored).
type Cursor struct {
	Files  map[string]*FileCursor `json:"files"`
	Hermes map[string][5]int64    `json:"hermes,omitempty"` // session id -> last totals in,out,cr,cw,reason
}

// FileCursor tracks one agent log file.
type FileCursor struct {
	MTime    int64           `json:"mtime"`
	Size     int64           `json:"size"`
	Relevant bool            `json:"relevant"`
	Done     map[string]bool `json:"done,omitempty"`
}

func cursorPath(s *store.Store) string { return s.Path("local", "usage-cursor.json") }

// LoadCursor reads the cursor.
func LoadCursor(s *store.Store) *Cursor {
	c := &Cursor{}
	if b, err := os.ReadFile(cursorPath(s)); err == nil {
		_ = json.Unmarshal(b, c)
	}
	if c.Files == nil {
		c.Files = map[string]*FileCursor{}
	}
	if c.Hermes == nil {
		c.Hermes = map[string][5]int64{}
	}
	return c
}

// Save writes the cursor.
func (c *Cursor) Save(s *store.Store) error {
	b, _ := json.Marshal(c)
	return store.WriteFile(cursorPath(s), b)
}

// changed reports whether a file needs reading, updating its stat.
func (c *Cursor) changed(path string, fi os.FileInfo) (*FileCursor, bool) {
	fc := c.Files[path]
	if fc == nil {
		fc = &FileCursor{Done: map[string]bool{}}
		c.Files[path] = fc
	}
	if fc.Done == nil {
		fc.Done = map[string]bool{}
	}
	if fc.MTime == fi.ModTime().UnixNano() && fc.Size == fi.Size() {
		return fc, false
	}
	fc.MTime, fc.Size = fi.ModTime().UnixNano(), fi.Size()
	return fc, true
}

// within reports whether p is root or inside it.
func within(root, p string) bool {
	if p == "" {
		return false
	}
	p = filepath.Clean(p)
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}
