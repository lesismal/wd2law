package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// wd2law workspace loop drives one loop per member repo of a workspace. It is
// a supervisor, not a second scheduler: each repo keeps its own loop, team,
// integration branch and members, and the supervisor only decides when a repo
// has work worth starting one for. Readiness goes through the workspace, so a
// repo starts when the repos it waits on are done.

// wsRepoState is one repo's line in the supervisor's report.
type wsRepoState struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Root    string `json:"root"`
	Missing bool   `json:"missing,omitempty"`
	Team    string `json:"team,omitempty"`
	Started bool   `json:"started,omitempty"`
	Driven  bool   `json:"driven_elsewhere,omitempty"`
	Merged  int    `json:"merged"`
	Total   int    `json:"total"`
	Next    string `json:"next,omitempty"`
	Note    string `json:"note,omitempty"`
}

func wsLoop(e *Env) error {
	wsRoot, w, err := e.openWorkspace()
	if err != nil {
		return err
	}
	switch e.pos(1) {
	case "status":
		return wsLoopStatus(e, wsRoot, w)
	case "stop":
		return wsLoopStop(e, wsRoot, w)
	}
	var scope, words []string
	for _, p := range e.Args.Pos[1:] {
		if wsAction(p) {
			continue
		}
		if msID.MatchString(p) {
			scope = append(scope, strings.ToUpper(p))
			continue
		}
		words = append(words, p)
	}
	goal := strings.TrimSpace(strings.Join(words, " "))
	until, err := loopUntil(e.Args)
	if err != nil {
		return err
	}
	var deadline time.Time
	if until != "" {
		deadline, _ = store.ParseTime(until)
	}
	tick := waitDuration(e.Args.Str("tick"), 30*time.Second)
	once := e.Args.Bool("once")
	land := e.Args.Bool("land")
	e.zh = w.Language == "zh"

	for {
		states, err := wsLoopTick(e, wsRoot, w, scope, goal, land)
		if err != nil {
			return err
		}
		wsLoopPrint(e, states)
		if once || wsLoopDone(states) {
			if !once && wsLoopDone(states) {
				e.printf("%s\n", e.t("every repo is done", "所有仓库都已完成"))
			}
			return nil
		}
		if !deadline.IsZero() && !store.Now().Before(deadline) {
			for _, st := range states {
				if st.Team != "" && !st.Driven {
					if out, err := wsLoopStopRepo(e, st.Root, false); err == nil {
						wsPrintPrefixed(e, st.Name, out)
					}
				}
			}
			e.printf("%s\n", e.t("time is up: the loops stop once their running turns end",
				"时间到：各 loop 在做完进行中的轮次后停止"))
			return nil
		}
		time.Sleep(tick)
	}
}

// wsAction reports whether p is an action word rather than scope or goal.
func wsAction(p string) bool {
	return p == "status" || p == "stop"
}

// wsLoopTick gives every member repo one turn: tick the loop it has, or start
// one when it has work that is ready now.
func wsLoopTick(e *Env, wsRoot string, w *store.Workspace, scope []string, goal string, land bool) ([]wsRepoState, error) {
	out := make([]wsRepoState, 0, len(w.Members))
	for _, m := range w.Members {
		out = append(out, wsLoopRepo(e, wsRoot, &m, scope, goal, land))
	}
	return out, nil
}

func wsLoopRepo(e *Env, wsRoot string, m *store.WorkspaceRepo, scope []string, goal string, land bool) wsRepoState {
	root := store.MemberRoot(wsRoot, m)
	st := wsRepoState{Name: m.Name, Path: m.Path, Root: root}
	if _, err := os.Stat(filepath.Join(root, store.DirName, "project.yaml")); err != nil {
		st.Missing, st.Note = true, "missing"
		return st
	}
	s, err := store.OpenRoot(root, store.DetectIdentity(root, e.Args.Str("agent")))
	if err != nil {
		st.Note = err.Error()
		return st
	}
	lt, me := teamOf(s)
	if lt != nil && me != "lead" {
		st.Team, st.Note = lt.ID, "this checkout is a team member"
		return st
	}
	if lt != nil && !lt.Open {
		// a team someone leads by hand: not the supervisor's to drive
		st.Team, st.Note = lt.ID, "a team is led here"
		return st
	}
	if lt != nil && lt.Open {
		if L := loopOf(lt); runnerAlive(L) {
			st.Team, st.Driven, st.Merged, st.Total = lt.ID, true, doneCount(lt), len(lt.Tasks)
			st.Note = "driven elsewhere"
			return st
		}
		if L := loopOf(lt); L.Stopped {
			if nextTask(s) == nil {
				st.Team, st.Note, st.Merged, st.Total = lt.ID, "loop stopped (wd2law loop resume)", doneCount(lt), len(lt.Tasks)
				return st
			}
			// work arrived after the loop stopped: wake it up and carry on
			if out, err := wsLoopAction(e, root, []string{"resume"}, nil); err == nil {
				wsPrintPrefixed(e, m.Name, out)
			}
		}
		out, err := wsRunLoop(e, root, nil, "", false)
		if err != nil {
			st.Team, st.Note = lt.ID, err.Error()
			return st
		}
		st.Team, st.Note = lt.ID, ""
		if x, err := loadLive(s, lt.ID); err == nil {
			st.Merged, st.Total = doneCount(x), len(x.Tasks)
			if st.Total > 0 && st.Merged == st.Total && runningCount(x) == 0 {
				// its work is merged: stop the driver, and land when asked to
				stopOut, serr := wsLoopStopRepo(e, root, land)
				wsPrintPrefixed(e, m.Name, stopOut)
				if serr != nil {
					st.Note = serr.Error()
				} else {
					st.Note = e.t("done", "完成")
				}
			}
		}
		wsPrintPrefixed(e, m.Name, out)
		return st
	}

	// no loop yet: start one only when a task is ready now, so a repo whose
	// work waits on another repo is left alone until that repo is done
	nt := nextTask(s)
	if nt == nil {
		st.Note = e.t("nothing ready", "没有就绪任务")
		return st
	}
	st.Next = nt.ID
	use := scope
	if len(use) == 0 {
		use = []string{nt.Milestone}
	}
	out, err := wsRunLoop(e, root, use, goal, true)
	if err != nil {
		st.Note = err.Error()
		return st
	}
	st.Started = true
	if x, me := teamOf(s); x != nil && me == "lead" {
		st.Team, st.Merged, st.Total = x.ID, doneCount(x), len(x.Tasks)
	}
	wsPrintPrefixed(e, m.Name, out)
	return st
}

// wsRunLoop runs one tick of `wd2law loop` in a repo: it creates the team when
// the repo has none (pos non-empty) and advances the one it has.
func wsRunLoop(e *Env, root string, pos []string, goal string, create bool) (string, error) {
	var buf bytes.Buffer
	sub := *e
	sub.Dir, sub.Out, sub.cmd = root, &buf, "loop"
	a := Args{flags: map[string][]string{"once": {}}}
	if create {
		a.Pos = append(append([]string{}, pos...), goalWords(goal)...)
	}
	// a supervisor's deadline is absolute, so every repo stops together
	if v := e.Args.Str("until"); v != "" {
		a.flags["until"] = []string{v}
	} else if v := e.Args.Str("for"); v != "" {
		if until, err := loopUntil(e.Args); err == nil {
			a.flags["until"] = []string{until}
		}
	}
	for _, k := range []string{"roles", "agent", "model"} {
		if v := e.Args.Str(k); v != "" {
			a.flags[k] = []string{v}
		}
	}
	sub.Args = a
	err := loopRun(&sub)
	return buf.String(), err
}

func goalWords(goal string) []string {
	if goal == "" {
		return nil
	}
	return []string{goal}
}

// wsLoopStopRepo stops a repo's loop and, when asked, lands it.
func wsLoopStopRepo(e *Env, root string, land bool) (string, error) {
	out, err := wsLoopAction(e, root, []string{"stop"}, map[string][]string{"now": {}})
	if err != nil {
		return out, err
	}
	if land {
		more, lerr := wsLoopAction(e, root, []string{"land"}, nil)
		out += more
		if lerr != nil {
			return out, lerr
		}
	}
	return out, nil
}

// wsLoopAction runs one `wd2law loop <action>` in a repo.
func wsLoopAction(e *Env, root string, pos []string, flags map[string][]string) (string, error) {
	var buf bytes.Buffer
	sub := *e
	sub.Dir, sub.Out, sub.cmd = root, &buf, "loop"
	if flags == nil {
		flags = map[string][]string{}
	}
	sub.Args = Args{Pos: pos, flags: flags}
	err := cmdLoop(&sub)
	return buf.String(), err
}

func wsLoopPrint(e *Env, states []wsRepoState) {
	for _, st := range states {
		line := fmt.Sprintf("%-12s", st.Name)
		switch {
		case st.Missing:
			line += " ! " + e.t("missing", "缺失")
		case st.Team != "":
			line += fmt.Sprintf(" %s %d/%d", st.Team, st.Merged, st.Total)
			if st.Started {
				line += " · " + e.t("started", "已开始")
			}
		default:
			line += " —"
		}
		if st.Next != "" && st.Team == "" {
			line += " · " + st.Next
		}
		if st.Note != "" {
			line += " · " + st.Note
		}
		e.printf("%s\n", line)
	}
}

// wsPrintPrefixed prints a repo's loop output under its name.
func wsPrintPrefixed(e *Env, name, out string) {
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		e.printf("  %-10s │ %s\n", name, l)
	}
}

// wsLoopDone is true when no repo has a loop with work left and none has a
// ready task: the whole workspace is done.
func wsLoopDone(states []wsRepoState) bool {
	for _, st := range states {
		if st.Missing || st.Driven {
			continue
		}
		if st.Team != "" {
			if st.Total == 0 || st.Merged < st.Total {
				return false
			}
			continue
		}
		if st.Next != "" {
			return false
		}
	}
	return true
}

func wsLoopStatus(e *Env, wsRoot string, w *store.Workspace) error {
	type row struct {
		Name, Team, State, Next string
		Merged, Total           int
	}
	var rows []row
	for _, m := range w.Members {
		root := store.MemberRoot(wsRoot, &m)
		r := row{Name: m.Name}
		s, err := store.OpenRoot(root, store.DetectIdentity(root, e.Args.Str("agent")))
		if err != nil {
			r.State = e.t("missing", "缺失")
			rows = append(rows, r)
			continue
		}
		if lt, me := teamOf(s); lt != nil && me == "lead" {
			r.Team, r.Merged, r.Total = lt.ID, doneCount(lt), len(lt.Tasks)
			L := loopOf(lt)
			switch {
			case !lt.Open:
				r.State = "team"
			case runnerAlive(L):
				r.State = "running"
			case L.Paused:
				r.State = "paused"
			case L.Stopped:
				r.State = "stopped"
			default:
				r.State = "open"
			}
		}
		if t := nextTask(s); t != nil {
			r.Next = t.ID
		}
		rows = append(rows, r)
	}
	if e.Args.Bool("json") {
		return e.jsonOut(map[string]any{"workspace": w.Name, "repos": rows})
	}
	e.printf("%s · %d %s\n", w.Name, len(rows), e.t("repos", "仓库"))
	for _, r := range rows {
		line := fmt.Sprintf("%-12s", r.Name)
		if r.Team == "" {
			line += " —"
		} else {
			line += fmt.Sprintf(" %s %s %d/%d", r.Team, r.State, r.Merged, r.Total)
		}
		if r.Next != "" {
			line += " · " + e.t("next", "下一个") + " " + r.Next
		}
		e.printf("%s\n", line)
	}
	return nil
}

func wsLoopStop(e *Env, wsRoot string, w *store.Workspace) error {
	n := 0
	for _, m := range w.Members {
		root := store.MemberRoot(wsRoot, &m)
		s, err := store.OpenRoot(root, store.DetectIdentity(root, e.Args.Str("agent")))
		if err != nil {
			continue
		}
		lt, me := teamOf(s)
		if lt == nil || me != "lead" || !lt.Open {
			continue
		}
		if out, err := wsLoopStopRepo(e, root, false); err == nil {
			wsPrintPrefixed(e, m.Name, out)
			n++
		} else {
			wsPrintPrefixed(e, m.Name, "⚠ "+err.Error())
		}
	}
	if n == 0 {
		e.printf("%s\n", e.t("no loop runs in this workspace", "这个工作区里没有运行中的 loop"))
	}
	return nil
}
