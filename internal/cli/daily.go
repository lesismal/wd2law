package cli

import (
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// The daily commands: short forms of the full commands, taking text as plain
// positional words instead of -m. The full commands keep every flag.
var daily = []string{"start", "note", "save", "done", "status", "clean"}

func init() {
	reg("start", "[<task>...] [\"intent\"]   start working; no task = the next ready one (session start)", cmdStart)
	reg("note", "\"progress\"   record progress in the current session (session checkpoint)", cmdNote)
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
