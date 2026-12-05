package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

func init() {
	reg("projects", "[list] | add [DIR...] | scan DIR [--depth N] | remove NAME|PATH... | prune   projects registered on this machine (~/.wd2law/projects.json)", cmdProjects)
}

// projectInfo is one row of `wd2law projects`.
type projectInfo struct {
	Name      string  `json:"name"`
	Root      string  `json:"root"`
	Missing   bool    `json:"missing,omitempty"`
	Seen      string  `json:"seen"`
	Type      string  `json:"type,omitempty"`
	Language  string  `json:"language,omitempty"`
	Percent   float64 `json:"percent"`
	Done      int     `json:"done"`
	Tasks     int     `json:"tasks"`
	Doing     int     `json:"doing"`
	Blocked   int     `json:"blocked"`
	Overdue   int     `json:"overdue"`
	Milestone string  `json:"milestone,omitempty"`
	Sessions  int     `json:"open_sessions"`
	Tokens    int64   `json:"tokens"`
	Last      string  `json:"last_activity,omitempty"`
	Remote    string  `json:"remote,omitempty"`
}

func cmdProjects(e *Env) error {
	switch sub := e.pos(0); sub {
	case "", "list", "ls":
		return projectsList(e)
	case "add":
		dirs := e.Args.Pos[1:]
		if len(dirs) == 0 {
			dirs = []string{e.Dir}
		}
		for _, d := range dirs {
			root, err := store.Find(d)
			if err != nil {
				return fmt.Errorf("%s: %w", d, err)
			}
			if err := registerRoot(e, root); err != nil {
				return err
			}
		}
		return nil
	case "scan":
		dir := e.pos(1)
		if dir == "" {
			return badUsage("usage: wd2law projects scan DIR [--depth N]")
		}
		depth := 4
		if v := e.Args.Str("depth"); v != "" {
			if _, err := fmt.Sscan(v, &depth); err != nil || depth < 1 {
				return badUsage("--depth must be a positive number")
			}
		}
		roots, err := scanProjects(dir, depth)
		if err != nil {
			return err
		}
		for _, r := range roots {
			if err := registerRoot(e, r); err != nil {
				return err
			}
		}
		e.printf("%d found\n", len(roots))
		return nil
	case "remove", "rm":
		if len(e.Args.Pos) < 2 {
			return badUsage("usage: wd2law projects remove NAME|PATH...")
		}
		keys := map[string]bool{}
		for _, k := range e.Args.Pos[1:] {
			keys[k] = true
			if abs, err := filepath.Abs(k); err == nil {
				keys[abs] = true
			}
		}
		gone, err := store.Unregister(func(r store.RegEntry) bool { return keys[r.Name] || keys[r.Root] })
		if err != nil {
			return err
		}
		if len(gone) == 0 {
			return fmt.Errorf("no registered project matches %s", strings.Join(e.Args.Pos[1:], ", "))
		}
		for _, r := range gone {
			e.printf("removed %s %s\n", r.Name, r.Root)
		}
		return nil
	case "prune":
		gone, err := store.Unregister(func(r store.RegEntry) bool { return r.Missing })
		if err != nil {
			return err
		}
		for _, r := range gone {
			e.printf("removed %s %s\n", r.Name, r.Root)
		}
		e.printf("%d pruned\n", len(gone))
		return nil
	default:
		return badUsage("unknown projects subcommand %q (list|add|scan|remove|prune)", sub)
	}
}

func registerRoot(e *Env, root string) error {
	s, err := store.OpenRoot(root, store.Identity{})
	if err != nil {
		return fmt.Errorf("%s: %w", root, err)
	}
	if err := store.Register(s.Project.Name, s.Root); err != nil {
		return err
	}
	e.printf("registered %s %s\n", s.Project.Name, s.Root)
	return nil
}

// scanProjects finds wd2law projects under dir, at most depth levels deep.
func scanProjects(dir string, depth int) ([]string, error) {
	base, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	var roots []string
	err = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		level := 0
		if rel != "." {
			level = strings.Count(rel, string(filepath.Separator)) + 1
		}
		name := d.Name()
		if p != base && (name == store.DirName || name == "node_modules" || name == "vendor" || name == ".git" ||
			(strings.HasPrefix(name, ".") && level > 0)) {
			return filepath.SkipDir
		}
		if _, err := os.Stat(filepath.Join(p, store.DirName, "project.yaml")); err == nil {
			roots = append(roots, p)
		}
		if level >= depth {
			return filepath.SkipDir
		}
		return nil
	})
	return roots, err
}

func projectsList(e *Env) error {
	var rows []projectInfo
	for _, r := range store.RegistryAll() {
		pi := projectInfo{Name: r.Name, Root: r.Root, Missing: r.Missing, Seen: r.Seen}
		if !r.Missing {
			fillProject(&pi, e)
		}
		rows = append(rows, pi)
	}
	if e.Args.Bool("json") {
		if rows == nil {
			rows = []projectInfo{}
		}
		return e.jsonOut(rows)
	}
	if len(rows) == 0 {
		e.printf("%s\n", e.t("no registered projects (run `wd2law init`, or `wd2law projects add|scan` for existing ones)",
			"没有已注册的项目（运行 `wd2law init`，已有项目用 `wd2law projects add|scan`）"))
		return nil
	}
	table := [][]string{strings.Split(e.t("PROJECT|PROGRESS|MILESTONE|SESSIONS|TOKENS|LAST|PATH",
		"项目|进度|里程碑|会话|TOKEN|最近活动|路径"), "|")}
	missing := 0
	home, _ := os.UserHomeDir()
	for _, p := range rows {
		path := p.Root
		if home != "" && strings.HasPrefix(path, home+string(filepath.Separator)) {
			path = "~" + path[len(home):]
		}
		if p.Missing {
			missing++
			table = append(table, []string{oneLine(p.Name, 24), e.t("missing", "已不存在"), "", "", "", short(p.Seen), path})
			continue
		}
		prog := fmt.Sprintf("%s %3.0f%% %d/%d", report.Bar(p.Percent, 8), p.Percent, p.Done, p.Tasks)
		if p.Blocked+p.Overdue > 0 {
			prog += fmt.Sprintf(" ⚠%d", p.Blocked+p.Overdue)
		}
		sess, tok := "-", "-"
		if p.Sessions > 0 {
			sess = fmt.Sprint(p.Sessions)
		}
		if p.Tokens > 0 {
			tok = usage.Human(p.Tokens)
		}
		last := p.Last
		if last == "" {
			last = p.Seen
		}
		table = append(table, []string{oneLine(p.Name, 24), prog, oneLine(p.Milestone, 28), sess, tok, short(last), path})
	}
	printTable(e, table)
	if missing > 0 {
		e.printf("%s\n", e.t(fmt.Sprintf("%d missing: `wd2law projects prune` removes them from the list", missing),
			fmt.Sprintf("%d 个已不存在：`wd2law projects prune` 可从列表移除", missing)))
	}
	return nil
}

// fillProject adds progress, milestone, sessions, tokens and activity from the project's own data.
func fillProject(pi *projectInfo, e *Env) {
	s, err := store.OpenRoot(pi.Root, store.Identity{})
	if err != nil {
		pi.Missing = true
		return
	}
	pi.Type, pi.Language = s.Project.Type, s.Project.Language
	if s.Project.Language == "zh" {
		e.zh = true // any Chinese project switches the table labels
	}
	pi.Remote = git(s.Root, "remote", "get-url", "origin")
	d, err := report.Compute(s, report.Filter{})
	if err != nil {
		return
	}
	t := d.Totals
	pi.Percent, pi.Done, pi.Tasks = t.Percent, t.Done, t.Tasks-t.Dropped
	pi.Doing, pi.Blocked, pi.Overdue = t.Doing+t.Review, t.Blocked, t.Overdue
	pi.Sessions = len(d.Sessions)
	if d.Tokens != nil {
		pi.Tokens = d.Tokens.Total.Total
	}
	if len(d.Recent) > 0 {
		pi.Last = d.Recent[0].TS
	}
	// current milestone: the first active one, else the next planned one, else the last
	for _, want := range []string{store.MsActive, store.MsPlanned} {
		for _, m := range d.Milestones {
			if m.Status == want {
				pi.Milestone = m.ID + " " + m.Title
				return
			}
		}
	}
	if n := len(d.Milestones); n > 0 {
		pi.Milestone = d.Milestones[n-1].ID + " " + d.Milestones[n-1].Title
	}
}

// printTable aligns columns by terminal display width (CJK characters take two cells).
func printTable(e *Env, rows [][]string) {
	var w []int
	for _, r := range rows {
		for i, c := range r {
			if i >= len(w) {
				w = append(w, 0)
			}
			if n := dispWidth(c); n > w[i] {
				w[i] = n
			}
		}
	}
	for _, r := range rows {
		var b strings.Builder
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", w[i]-dispWidth(c)+2))
			}
		}
		e.printf("%s\n", strings.TrimRight(b.String(), " "))
	}
}

func dispWidth(s string) int {
	n := 0
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		switch {
		case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
			r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE4F, r >= 0xFF00 && r <= 0xFF60,
			r >= 0xFFE0 && r <= 0xFFE6, r >= 0x1F300 && r <= 0x1FAFF, r >= 0x20000 && r <= 0x3FFFD:
			n += 2
		default:
			n++
		}
	}
	return n
}
