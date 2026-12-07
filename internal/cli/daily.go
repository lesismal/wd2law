package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// The daily commands: short forms of the full commands, taking text as plain
// positional words instead of -m. The full commands keep every flag.
var daily = []string{"start", "note", "save", "continue", "done", "status", "clean"}

func init() {
	reg("start", "[<task>...] [\"intent\"]   start working; no task = the next ready one (session start)", cmdStart)
	reg("note", "\"progress\"   record progress in the current session (session checkpoint)", cmdNote)
	reg("continue", "[<task>...]   pick work back up: the current session, else your latest open or paused one (session resume), else start the next ready task", cmdContinue)
}

// set gives flag k the value v unless it was already given.
func (a *Args) set(k, v string) {
	if _, ok := a.flags[k]; !ok {
		a.flags[k] = []string{v}
	}
}

// splitText separates task ids from free text among the positionals.
func splitText(pos []string) (ids []string, text string) {
	var words []string
	for _, p := range pos {
		if _, _, ok := store.SplitTaskID(p); ok {
			ids = append(ids, p)
		} else {
			words = append(words, p)
		}
	}
	return ids, strings.TrimSpace(strings.Join(words, " "))
}

func cmdStart(e *Env) error {
	ids, text := splitText(e.Args.Pos)
	if text != "" {
		e.Args.set("msg", text)
	}
	e.Args.Pos = append([]string{"start"}, ids...)
	return cmdSession(e)
}

func cmdNote(e *Env) error {
	if text := strings.TrimSpace(strings.Join(e.Args.Pos, " ")); text != "" {
		e.Args.set("msg", text)
	}
	if e.Args.Str("msg") == "" {
		return badUsage("note needs the progress text: wd2law note \"what changed\"")
	}
	e.Args.Pos = []string{"checkpoint"}
	return cmdSession(e)
}

// cmdContinue picks work back up: the current session if there is one, else
// your own most recent open or paused session (one on this branch first),
// else a new session on the tasks named or the next ready one.
func cmdContinue(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	ids, text := splitText(e.Args.Pos)
	if cur := s.CurrentSession(); cur != "" {
		x, err := s.Session(cur)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if !hasString(x.Tasks, id) {
				return fmt.Errorf("%s %s %s", e.t("current session", "当前 session"), x.ID,
					e.t("is on other tasks; pause or close it first", "在做其他任务；先 pause 或 close"))
			}
		}
		e.printf("session %s %s · %s\n", x.ID, e.t("continues", "继续"), x.Intent)
		if x.Last != "" {
			e.printf("last: %s\n", x.Last)
		}
		if len(x.Next) > 0 {
			e.printf("next: %s\n", strings.Join(x.Next, "; "))
		}
		for _, id := range x.Tasks {
			if t, err := s.Task(id); err == nil {
				printTaskBrief(e, t)
			}
		}
		return nil
	}
	if x := resumable(s, ids); x != nil {
		e.Args.Pos = []string{"resume", x.ID}
		return cmdSession(e)
	}
	if text != "" {
		e.Args.set("msg", text)
	}
	e.Args.Pos = append([]string{"start"}, ids...)
	return cmdSession(e)
}

// resumable is your latest open or paused session that covers every task in
// ids, preferring one on the current branch; nil if there is none.
func resumable(s *store.Store, ids []string) *store.Session {
	xs, err := s.Sessions(false)
	if err != nil {
		return nil
	}
	var cands []*store.Session
	for _, x := range xs {
		if x.Archived || x.Owner != s.MemberID() || (x.Status != store.SessOpen && x.Status != store.SessPaused) {
			continue
		}
		ok := true
		for _, id := range ids {
			ok = ok && hasString(x.Tasks, id)
		}
		if ok {
			cands = append(cands, x)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(i, j int) bool {
		bi, bj := cands[i].Branch == s.Who.Branch, cands[j].Branch == s.Who.Branch
		if bi != bj {
			return bi
		}
		return cands[i].UpdatedAt > cands[j].UpdatedAt
	})
	return cands[0]
}

func hasString(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
