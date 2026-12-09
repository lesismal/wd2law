package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("workspace", "init [--name N] [--lang zh|en] | add <dir>... [--name N] | remove <name|dir>... | list [--json] | show [--json] | loop [M...] [\"goal\"] [--for 8h | --once] [--land] | loop status | loop stop   the optional layer above projects: several repos viewed and driven as one; `loop` drives one loop per repo, starting it when that repo has ready work (.wd2law/workspace.yaml)", cmdWorkspace)
}

func cmdWorkspace(e *Env) error {
	switch e.pos(0) {
	case "init":
		return wsInit(e)
	case "add":
		return wsAdd(e)
	case "remove", "rm":
		return wsRemove(e)
	case "list", "ls":
		return wsShow(e, false)
	case "show":
		return wsShow(e, true)
	case "loop":
		return wsLoop(e)
	case "":
		return badUsage("workspace needs an action: init, add, remove, list, show or loop")
	}
	return badUsage("unknown workspace action %q: use init, add, remove, list, show or loop", e.pos(0))
}

// wsInit creates <dir>/.wd2law/workspace.yaml, or updates its name.
func wsInit(e *Env) error {
	root, err := filepath.Abs(e.Dir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, store.DirName, "project.yaml")); err == nil {
		return fmt.Errorf("%s is a project, not a workspace: run `wd2law workspace init` in the directory above it", root)
	}
	w, err := store.OpenWorkspace(root)
	if err != nil {
		w = &store.Workspace{SchemaVersion: store.SchemaVersion, CreatedAt: store.NowStr(),
			CreatedBy: store.DetectIdentity(root, e.Args.Str("agent")).Name}
	}
	if v := e.Args.Str("lang"); v != "" {
		w.Language = v
	}
	if w.Language == "" {
		if helpZh(e.Args) {
			w.Language = "zh"
		} else {
			w.Language = "en"
		}
	}
	if v := e.Args.Str("name"); v != "" {
		w.Name = v
	}
	if w.Name == "" {
		w.Name = filepath.Base(root)
	}
	if err := os.MkdirAll(filepath.Join(root, store.DirName), 0o755); err != nil {
		return err
	}
	if err := ensureWorkspaceIgnore(root); err != nil {
		return err
	}
	if err := w.Save(root); err != nil {
		return err
	}
	e.zh = w.Language == "zh"
	e.printf("%s %s · %s\n", e.t("workspace", "工作区"), w.Name, root)
	if len(w.Members) == 0 {
		e.printf("%s\n", e.t("add the repos: wd2law workspace add <dir>...", "加入仓库：wd2law workspace add <目录>..."))
	}
	return nil
}

// ensureWorkspaceIgnore keeps a workspace's generated reports and this
// checkout's own state out of git.
func ensureWorkspaceIgnore(root string) error {
	p := filepath.Join(root, store.DirName, ".gitignore")
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	return store.WriteFile(p, []byte("reports/\nlocal/\n"))
}

func wsAdd(e *Env) error {
	root, w, err := e.openWorkspace()
	if err != nil {
		return err
	}
	dirs := e.Args.Pos[1:]
	if len(dirs) == 0 {
		return badUsage("workspace add needs at least one project directory")
	}
	if e.Args.Str("name") != "" && len(dirs) > 1 {
		return badUsage("--name names one member: add the others separately")
	}
	e.zh = w.Language == "zh"
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			d = filepath.Join(e.Dir, d)
		}
		abs, err := filepath.Abs(d)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(abs, store.DirName, "project.yaml")); err != nil {
			return fmt.Errorf("%s is not a wd2law project (no %s/project.yaml): run `wd2law init` there first", d, store.DirName)
		}
		p, err := store.OpenRoot(abs, store.Identity{})
		if err != nil {
			return err
		}
		name := e.Args.Str("name")
		if name == "" {
			name = p.Project.Name
		}
		if cur := w.Member(name); cur != nil && !sameRoot(w, root, cur, abs) {
			return fmt.Errorf("the workspace already has a member named %q at %s", name, cur.Path)
		}
		if cur := w.Find(root, abs); cur != nil && cur.Name != name {
			return fmt.Errorf("%s is already a member of the workspace as %q", name, cur.Name)
		}
		m := w.Add(root, name, abs)
		if err := store.Register(p.Project.Name, abs); err != nil {
			return err
		}
		e.printf("%s %s %s\n", e.t("added", "加入"), m.Name, m.Path)
	}
	return w.Save(root)
}

func sameRoot(w *store.Workspace, root string, m *store.WorkspaceRepo, abs string) bool {
	a, err := filepath.Abs(w.Root(root, m))
	if err != nil {
		return false
	}
	return a == abs
}

func wsRemove(e *Env) error {
	root, w, err := e.openWorkspace()
	if err != nil {
		return err
	}
	e.zh = w.Language == "zh"
	keys := e.Args.Pos[1:]
	if len(keys) == 0 {
		return badUsage("workspace remove needs a member name or path")
	}
	for _, k := range keys {
		m := w.Remove(root, k)
		if m == nil {
			return fmt.Errorf("no member %q in workspace %s", k, w.Name)
		}
		e.printf("%s %s\n", e.t("removed", "移除"), m.Name)
	}
	return w.Save(root)
}

// wsShow prints the members of the workspace: a line each, or with detail the
// milestones and the work in flight of every member.
func wsShow(e *Env, detail bool) error {
	root, w, err := e.openWorkspace()
	if err != nil {
		return err
	}
	return wsPrint(e, root, w, detail)
}

func wsPrint(e *Env, root string, w *store.Workspace, detail bool) error {
	ms := wsLoad(e, root, w)
	if e.Args.Bool("json") {
		return e.jsonOut(map[string]any{"name": w.Name, "root": root, "members": ms})
	}
	if len(ms) == 0 {
		e.printf("%s %s · %s\n", e.t("workspace", "工作区"), w.Name, e.t("no members yet: wd2law workspace add <dir>", "还没有成员：wd2law workspace add <目录>"))
		return nil
	}
	wsHeader(e, w, ms)
	for _, m := range ms {
		wsMemberLine(e, m)
	}
	if detail {
		for _, m := range ms {
			if m.Data == nil {
				continue
			}
			if m.Repo.Path == m.Repo.Name || m.Repo.Path == "" {
				e.printf("\n%s\n", m.Repo.Name)
			} else {
				e.printf("\n%s %s\n", m.Repo.Name, m.Repo.Path)
			}
			printProjectBoard(e, m.Data)
		}
	}
	return nil
}

// wsHeader is the workspace's own progress line: every member summed up.
func wsHeader(e *Env, w *store.Workspace, ms []wsMember) {
	l := report.L(e.lang())
	t := wsTotals(ms)
	e.printf("%s · %d %s · %s %d/%d (%.0f%%) · %s %d · %s %d · %s %d\n", w.Name, len(w.Members), e.t("repos", "仓库"),
		l["done"], t.Done, t.Tasks-t.Dropped, t.Percent, l["doing"], t.Doing+t.Review, l["blocked"], t.Blocked, l["overdue"], t.Overdue)
}

func wsMemberLine(e *Env, m wsMember) {
	l := report.L(e.lang())
	switch {
	case m.Missing:
		e.printf("%-14s ! %s %s\n", m.Repo.Name, e.t("missing", "缺失"), m.Repo.Path)
	case m.Data == nil:
		e.printf("%-14s ! %s\n", m.Repo.Name, oneLine(m.Error, 60))
	default:
		t := m.Data.Totals
		e.printf("%-14s %s %3.0f%% %d/%d · %s %d · %s %d · %s %d · %s\n", m.Repo.Name, report.Bar(t.Percent, 10), t.Percent,
			t.Done, t.Tasks-t.Dropped, l["doing"], t.Doing+t.Review, l["blocked"], t.Blocked, l["overdue"], t.Overdue, m.Repo.Path)
	}
}

// wsContext is `wd2law context` in a workspace root: where each member stands
// and what it would do next. Driving it is `wd2law start <member>`.
func wsContext(e *Env, root string, w *store.Workspace) error {
	ms := wsLoad(e, root, w)
	if e.Args.Bool("json") {
		next := map[string]any{}
		for _, m := range ms {
			var t *store.Task
			if m.Store != nil {
				t = nextTask(m.Store)
			}
			next[m.Repo.Name] = map[string]any{"path": m.Repo.Path, "missing": m.Missing, "next": t}
		}
		return e.jsonOut(map[string]any{"workspace": w.Name, "root": root, "members": next})
	}
	if len(ms) == 0 {
		e.printf("%s %s · %s\n", e.t("workspace", "工作区"), w.Name, e.t("no members yet: wd2law workspace add <dir>", "还没有成员：wd2law workspace add <目录>"))
		return nil
	}
	wsHeader(e, w, ms)
	for _, m := range ms {
		switch {
		case m.Missing:
			e.printf("%-14s ! %s %s\n", m.Repo.Name, e.t("missing", "缺失"), m.Repo.Path)
		case m.Store == nil:
			e.printf("%-14s ! %s\n", m.Repo.Name, oneLine(m.Error, 60))
		default:
			var line string
			if t := nextTask(m.Store); t != nil {
				line = t.ID + " " + oneLine(t.Title, 40)
				if t.Due != "" {
					line += " · " + e.t("due", "截止") + " " + short(t.Due)
				}
			} else {
				line = e.t("no ready task", "没有就绪任务")
			}
			if id := m.Store.CurrentSession(); id != "" {
				line = e.t("session", "会话") + " " + id
				if x, err := m.Store.Session(id); err == nil {
					line += " " + oneLine(x.Intent, 40)
				}
			}
			e.printf("%-14s %s\n", m.Repo.Name, line)
		}
	}
	e.printf("%s\n", e.t("start one: wd2law start <member>[:<task>]", "开始其中一个：wd2law start <成员>[:<任务>]"))
	return nil
}

// wsReport writes a portfolio deck over the members.
func wsReport(e *Env, root string, w *store.Workspace) error {
	ms := wsLoad(e, root, w)
	var all []*report.Data
	for _, m := range ms {
		if m.Data != nil {
			all = append(all, m.Data)
		}
	}
	if len(all) == 0 {
		return fmt.Errorf("workspace %s has no member project to report on", w.Name)
	}
	out := e.Args.Str("out")
	if out == "" {
		out = filepath.Join(root, store.DirName, "reports", store.Today())
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	p := filepath.Join(out, "portfolio.html")
	if err := store.WriteFile(p, []byte(report.PortfolioHTML(all))); err != nil {
		return err
	}
	if e.Args.Bool("json") {
		return e.jsonOut(all)
	}
	e.printf("%d %s\n%s\n", len(all), e.t("projects", "项目"), p)
	if e.Args.Bool("open") {
		openFile(p)
	}
	return nil
}

// wsEnter turns `wd2law start <member>[:<task>]` in a workspace root into the
// same command inside that member's repo, so a workspace is driven from one place.
func wsEnter(e *Env) error {
	root, w, err := e.workspaceScope()
	if err != nil {
		return nil // inside a project: nothing to route
	}
	names := make([]string, 0, len(w.Members))
	for _, m := range w.Members {
		names = append(names, m.Name)
	}
	if len(e.Args.Pos) == 0 {
		return fmt.Errorf("%s is a workspace, not a project: start a member with `wd2law start <member>[:<task>]` (members: %s)",
			w.Name, strings.Join(names, ", "))
	}
	key := e.Args.Pos[0]
	m, task, name := w.Find(root, key), "", key
	if m == nil {
		// <member>:<task>
		if i := strings.IndexByte(key, ':'); i > 0 {
			if mm := w.Find(root, key[:i]); mm != nil {
				m, task, name = mm, key[i+1:], key[:i]
			}
		}
	}
	if m == nil {
		return badUsage("no member %q in workspace %s (members: %s)", name, w.Name, strings.Join(names, ", "))
	}
	mroot := w.Root(root, m)
	if _, err := os.Stat(filepath.Join(mroot, store.DirName, "project.yaml")); err != nil {
		return fmt.Errorf("member %s is missing at %s: check it out, then `wd2law workspace add %s`", m.Name, m.Path, m.Path)
	}
	e.Dir = mroot
	rest := e.Args.Pos[1:]
	if task != "" {
		rest = append([]string{task}, rest...)
	}
	e.Args.Pos = rest
	return nil
}

// wsMember is one member of a workspace, loaded for display.
type wsMember struct {
	Repo    store.WorkspaceRepo `json:"repo"`
	Root    string              `json:"root"`
	Missing bool                `json:"missing,omitempty"`
	Error   string              `json:"error,omitempty"`
	Data    *report.Data        `json:"data,omitempty"`
	Store   *store.Store        `json:"-"`
}

func wsLoad(e *Env, root string, w *store.Workspace) []wsMember {
	out := make([]wsMember, 0, len(w.Members))
	for _, r := range w.Members {
		m := wsMember{Repo: r, Root: w.Root(root, &r)}
		if _, err := os.Stat(filepath.Join(m.Root, store.DirName, "project.yaml")); err != nil {
			m.Missing = true
			out = append(out, m)
			continue
		}
		s, err := store.OpenRoot(m.Root, store.DetectIdentity(m.Root, e.Args.Str("agent")))
		if err != nil {
			m.Error = err.Error()
			out = append(out, m)
			continue
		}
		d, err := report.Compute(s, report.Filter{})
		if err != nil {
			m.Error = err.Error()
			out = append(out, m)
			continue
		}
		m.Store, m.Data = s, d
		out = append(out, m)
	}
	return out
}

func wsTotals(ms []wsMember) report.Totals {
	var t report.Totals
	for _, m := range ms {
		if m.Data == nil {
			continue
		}
		x := m.Data.Totals
		t.Tasks += x.Tasks
		t.Todo += x.Todo
		t.Doing += x.Doing
		t.Review += x.Review
		t.Done += x.Done
		t.Blocked += x.Blocked
		t.Dropped += x.Dropped
		t.Overdue += x.Overdue
	}
	if n := t.Tasks - t.Dropped; n > 0 {
		t.Percent = float64(t.Done) / float64(n) * 100
	}
	return t
}

// openWorkspace opens the workspace at or above the current directory.
func (e *Env) openWorkspace() (string, *store.Workspace, error) {
	root, err := store.FindWorkspace(e.Dir)
	if err != nil {
		return "", nil, err
	}
	w, err := store.OpenWorkspace(root)
	if err != nil {
		return "", nil, err
	}
	e.zh = w.Language == "zh"
	return root, w, nil
}

// workspaceScope returns the workspace only when the current directory is in a
// workspace that is not also a project: a project always wins.
func (e *Env) workspaceScope() (string, *store.Workspace, error) {
	if _, err := store.Find(e.Dir); err == nil {
		return "", nil, store.ErrNoWorkspace
	}
	return e.openWorkspace()
}

// lang is the output language for the workspace labels.
func (e *Env) lang() string {
	if e.zh {
		return "zh"
	}
	return "en"
}
