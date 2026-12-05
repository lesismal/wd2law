package store

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Emit appends an event stamped with the current identity.
func (s *Store) Emit(kind, id, from, to, note string) error {
	return s.EmitMeta(kind, id, from, to, note, nil)
}

// EmitMeta appends an event with structured details (verify results, commits…).
func (s *Store) EmitMeta(kind, id, from, to, note string, meta map[string]string) error {
	e := Event{
		Meta:   meta,
		TS:     NowStr(),
		By:     s.MemberID(),
		Actor:  s.Who.Actor(),
		Device: s.Who.Device,
		Branch: s.Who.Branch,
		Kind:   kind,
		ID:     id,
		From:   from,
		To:     to,
		Note:   note,
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	b = Portable(s.Root, b)
	path := s.Path("events", Now().Format("2006-01")+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// Events returns all events sorted by time.
func (s *Store) Events() ([]Event, error) {
	files, _ := filepath.Glob(s.Path("events", "*.jsonl"))
	sort.Strings(files)
	var out []Event
	for _, fn := range files {
		f, err := os.Open(fn)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "<<<<<<<") || strings.HasPrefix(line, "=======") || strings.HasPrefix(line, ">>>>>>>") {
				continue // tolerate merge-conflict markers in an append-only log
			}
			var e Event
			if json.Unmarshal([]byte(line), &e) == nil {
				out = append(out, e)
			}
		}
		f.Close()
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, _ := ParseTime(out[i].TS)
		tj, _ := ParseTime(out[j].TS)
		return ti.Before(tj)
	})
	return out, nil
}
