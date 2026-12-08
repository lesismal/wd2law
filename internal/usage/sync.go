package usage

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// Stats summarizes a sync.
type Stats struct {
	Calls   map[string]int // per agent
	Records int
	Errors  []string
}

// Sync reads new usage from the agent logs on this machine and appends it to .wd2law/usage/.
func Sync(s *store.Store, env Env) (*Stats, error) {
	if env.Home == "" {
		env.Home, _ = os.UserHomeDir()
	}
	st := &Stats{Calls: map[string]int{}}
	cur := LoadCursor(s)
	since := store.Now().AddDate(0, -1, 0)
	if t, ok := store.ParseTime(s.Project.CreatedAt); ok {
		since = t.Add(-24 * time.Hour)
	}
	root := s.Root
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	type done struct {
		fc   *FileCursor
		keys []string
	}
	var raws []Raw
	var marks []done

	for _, fn := range claudeFiles(env, root) {
		fi, err := os.Stat(fn)
		if err != nil || fi.ModTime().Before(since) {
			continue
		}
		fc, changed := cur.changed(fn, fi)
		if !changed {
			continue
		}
		rs, err := readClaude(fn, root, fc)
		if err != nil {
			st.Errors = append(st.Errors, err.Error())
			fc.MTime = 0
			continue
		}
		fc.Relevant = true
		raws = append(raws, rs...)
		marks = append(marks, done{fc, keysOf(rs)})
	}
	for _, fn := range codexFiles(env) {
		fi, err := os.Stat(fn)
		if err != nil || fi.ModTime().Before(since) {
			continue
		}
		fc, changed := cur.changed(fn, fi)
		if !changed {
			continue
		}
		rs, relevant, err := readCodex(fn, root, fc)
		if err != nil {
			st.Errors = append(st.Errors, err.Error())
			fc.MTime = 0
			continue
		}
		fc.Relevant = relevant
		raws = append(raws, rs...)
		marks = append(marks, done{fc, keysOf(rs)})
	}
	for _, fn := range dshFiles(env) {
		fi, err := os.Stat(fn)
		if err != nil || fi.ModTime().Before(since) {
			continue
		}
		fc, changed := cur.changed(fn, fi)
		if !changed {
			continue
		}
		rs, relevant, err := readDSH(fn, root, fc)
		if err != nil {
			st.Errors = append(st.Errors, err.Error())
			fc.MTime = 0
			continue
		}
		fc.Relevant = relevant
		raws = append(raws, rs...)
		marks = append(marks, done{fc, keysOf(rs)})
	}
	if rs, err := readHermes(env, root, cur, store.Now()); err != nil {
		st.Errors = append(st.Errors, err.Error())
	} else {
		raws = append(raws, rs...)
	}

	recs := Attribute(s, raws)
	if err := Append(s, recs); err != nil {
		return nil, err
	}
	for _, m := range marks {
		for _, k := range m.keys {
			m.fc.Done[k] = true
		}
	}
	// forget irrelevant files' detail but keep their stat so they are skipped next time
	for _, fc := range cur.Files {
		if !fc.Relevant {
			fc.Done = nil
		}
	}
	for _, r := range raws {
		st.Calls[r.Agent]++
	}
	st.Records = len(recs)
	return st, cur.Save(s)
}

func keysOf(rs []Raw) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Key
	}
	return out
}

// Attribute turns raw calls into aggregated records: who, which wd2law session,
// tasks, milestone and code module.
func Attribute(s *store.Store, raws []Raw) []Record {
	sessions, _ := s.Sessions(true)
	me := s.MemberID()
	// the agent logs read here belong to sessions run in this checkout; a checkout
	// without that history (older data) falls back to this person's sessions
	var mine []*store.Session
	for _, x := range sessions {
		if s.Here(x.ID) {
			mine = append(mine, x)
		}
	}
	if len(mine) == 0 {
		for _, x := range sessions {
			if x.Owner == me {
				mine = append(mine, x)
			}
		}
	}
	now := store.Now()
	find := func(t time.Time) *store.Session {
		var best *store.Session
		for _, x := range mine {
			st, ok := store.ParseTime(x.StartedAt)
			if !ok || t.Before(st) {
				continue
			}
			end := now
			if e, ok := store.ParseTime(x.FinishedAt); ok {
				end = e
			}
			if t.After(end) {
				continue
			}
			if best == nil || x.StartedAt > best.StartedAt {
				best = x
			}
		}
		return best
	}
	// modules touched per turn
	turnMods := map[string]map[string]bool{}
	for _, r := range raws {
		m := turnMods[r.Turn]
		if m == nil {
			m = map[string]bool{}
			turnMods[r.Turn] = m
		}
		for _, f := range r.Files {
			if mod := ModuleOf(s, f); mod != "" {
				m[mod] = true
			}
		}
	}
	type key struct{ ts, agent, src, model, by, session, module, branch string }
	agg := map[key]*Record{}
	var order []key
	for _, r := range raws {
		if r.TS.IsZero() {
			r.TS = now
		}
		lt := r.TS.In(store.Zone())
		t := time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour(), 0, 0, 0, store.Zone())
		rec := Record{TS: t.Format(time.RFC3339), Agent: r.Agent, Src: r.Src, Model: r.Model, By: me, Branch: r.Branch}
		if x := find(r.TS); x != nil {
			rec.Session, rec.Tasks, rec.By = x.ID, x.Tasks, x.Owner
			rec.Team, rec.Role = x.Team, x.Role
			if len(x.Tasks) > 0 {
				rec.Ms, _, _ = store.SplitTaskID(x.Tasks[0])
			}
		}
		var mods []string
		for m := range turnMods[r.Turn] {
			mods = append(mods, m)
		}
		sort.Strings(mods)
		if len(mods) == 0 {
			mods = []string{"-"}
		}
		n := int64(len(mods))
		for i, m := range mods {
			part := func(v int64) int64 {
				q := v / n
				if int64(i) < v%n {
					q++
				}
				return q
			}
			k := key{rec.TS, rec.Agent, rec.Src, rec.Model, rec.By, rec.Session, m, rec.Branch}
			a := agg[k]
			if a == nil {
				c := rec
				c.Module = m
				a = &c
				agg[k] = a
				order = append(order, k)
			}
			a.In += part(r.In)
			a.Out += part(r.Out)
			a.CR += part(r.CR)
			a.CW += part(r.CW)
			a.Reason += part(r.Reason)
			if i == 0 {
				a.N++
			}
		}
	}
	out := make([]Record, 0, len(order))
	for _, k := range order {
		out = append(out, *agg[k])
	}
	return out
}

// defaultDeep are top-level folders whose children are the real modules.
var defaultDeep = map[string]bool{"internal": true, "pkg": true, "cmd": true, "src": true, "lib": true,
	"app": true, "apps": true, "packages": true, "services": true, "modules": true, "crates": true}

// ModuleOf maps a file to a module: project.yaml `modules` globs first, else its folder.
// Files outside the project give "".
func ModuleOf(s *store.Store, file string) string {
	root := s.Root
	if r, err := filepath.EvalSymlinks(root); err == nil && !within(root, file) {
		root = r
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	if !within(root, file) {
		return ""
	}
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	names := make([]string, 0, len(s.Project.Modules))
	for n := range s.Project.Modules {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, g := range s.Project.Modules[n] {
			if match(g, rel) {
				return n
			}
		}
	}
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) == 1:
		if strings.HasPrefix(rel, ".") {
			return rel
		}
		return "(root)"
	case defaultDeep[parts[0]] && len(parts) > 2:
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// match supports "dir/**", "dir/", and path.Match globs.
func match(g, rel string) bool {
	g = strings.TrimPrefix(filepath.ToSlash(g), "./")
	if strings.HasSuffix(g, "/**") || strings.HasSuffix(g, "/") {
		p := strings.TrimSuffix(strings.TrimSuffix(g, "**"), "/")
		return rel == p || strings.HasPrefix(rel, p+"/")
	}
	if ok, _ := path.Match(g, rel); ok {
		return true
	}
	return rel == g
}
