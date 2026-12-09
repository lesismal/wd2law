// Package cli implements the wd2law command line.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// Version is set at build time by release builds (-ldflags -X). Builds made
// with `go install github.com/lesismal/wd2law/cmd/wd2law@vX.Y.Z` (install.sh)
// do not set it; there it comes from the module version Go embeds.
var Version = "0.1.0-dev"

// versionFromLdflags tells release builds (version set at build time) from go install builds.
var versionFromLdflags = Version != "0.1.0-dev"

func init() {
	if Version == "0.1.0-dev" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			Version = moduleVersion(bi.Main.Version, Version)
		}
	}
}

// moduleVersion turns an embedded module version into wd2law's version
// format ("v1.0.0" → "1.0.0"); local builds report "(devel)" and keep def.
func moduleVersion(v, def string) string {
	if v == "" || v == "(devel)" {
		return def
	}
	return strings.TrimPrefix(v, "v")
}

// Args are parsed command-line arguments.
type Args struct {
	Pos   []string
	flags map[string][]string
}

// Str returns the last value of a flag.
func (a Args) Str(k string) string {
	v := a.flags[k]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// List returns all values of a repeatable flag, splitting on commas.
func (a Args) List(k string) []string {
	var out []string
	for _, v := range a.flags[k] {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// Raw returns all values of a flag without splitting.
func (a Args) Raw(k string) []string { return a.flags[k] }

// Has reports whether a flag was given.
func (a Args) Has(k string) bool { _, ok := a.flags[k]; return ok }

// Bool reports a boolean flag.
func (a Args) Bool(k string) bool {
	v, ok := a.flags[k]
	if !ok {
		return false
	}
	return len(v) == 0 || v[len(v)-1] != "false"
}

// boolFlags never take a value.
var boolFlags = map[string]bool{
	"json": true, "all": true, "yes": true, "force": true, "detect": true, "code": true,
	"push": true, "archived": true, "dry-run": true, "help": true, "h": true, "keep": true,
	"open": true, "fix": true, "global": true, "project": true, "no-commit": true, "commit": true, "quiet": true, "no-sync": true,
	"strict": true, "proj": true, "proj-all": true, "no-verify": true, "steal": true, "hooks": true, "git-hooks": true, "untracked": true,
	"self-only": true, "no-self": true, "approve": true, "host": true, "auto": true, "keep-worktree": true, "once": true, "now": true,
	"apply": true, "land": true, "no-deps": true, "no-secrets": true, "compare": true, "verbose": true,
}

// Parse splits argv into positionals and --flags (flags may appear anywhere).
func Parse(argv []string) Args {
	a := Args{flags: map[string][]string{}}
	for i := 0; i < len(argv); i++ {
		s := argv[i]
		if s == "--" {
			a.Pos = append(a.Pos, argv[i+1:]...)
			break
		}
		if !strings.HasPrefix(s, "-") || s == "-" {
			a.Pos = append(a.Pos, s)
			continue
		}
		k := strings.TrimLeft(s, "-")
		if eq := strings.IndexByte(k, '='); eq >= 0 {
			a.flags[k[:eq]] = append(a.flags[k[:eq]], k[eq+1:])
			continue
		}
		if k == "m" {
			k = "msg"
		}
		if k == "C" {
			k = "dir"
		}
		if boolFlags[k] {
			if _, ok := a.flags[k]; !ok {
				a.flags[k] = []string{}
			}
			continue
		}
		if i+1 < len(argv) {
			a.flags[k] = append(a.flags[k], argv[i+1])
			i++
		} else {
			a.flags[k] = append(a.flags[k], "")
		}
	}
	return a
}

// Env carries what every command needs.
type Env struct {
	Out  io.Writer
	Err  io.Writer
	Dir  string
	Args Args
	zh   bool
	cmd  string // the command being run
}

type command struct {
	name, usage string
	run         func(e *Env) error
}

var commands []command

// order is the help listing order (lifecycle order).
var order = []string{"start", "note", "continue", "team", "spawn", "init", "context", "status", "ms", "task", "plan", "session", "done", "save", "decide", "log", "tokens", "report", "rules", "clean", "retro", "install", "uninstall", "update", "doctor", "security", "projects", "workspace", "load", "hook"}

func reg(name, usage string, run func(e *Env) error) {
	commands = append(commands, command{name, usage, run})
}

// Main runs the CLI and returns an exit code.
func Main(argv []string, out, errw io.Writer) int {
	lead := ""
	if len(argv) > 0 {
		lead = argv[0]
		if strings.HasPrefix(lead, "-") {
			// flags take one dash or two: -help is --help, -version is --version
			switch strings.TrimLeft(lead, "-") {
			case "h", "help":
				lead = "help"
			case "v", "version":
				lead = "version"
			}
		}
	}
	if lead == "help" {
		rest := Parse(argv[1:])
		printUsage(out, helpZh(rest), len(rest.Pos) > 0 && rest.Pos[0] == "all" || rest.Bool("all"))
		return 0
	}
	if len(argv) == 0 || (strings.HasPrefix(argv[0], "-") && lead != "version") {
		// bare `wd2law`: the context inside a project, the help outside one
		args := Parse(argv)
		dir := args.Str("dir")
		if dir == "" {
			dir, _ = os.Getwd()
		}
		if _, err := store.Find(dir); err != nil {
			if _, werr := store.FindWorkspace(dir); werr != nil {
				printUsage(out, helpZh(args), false)
				return 0
			}
		}
		argv = append([]string{"context"}, argv...)
	}
	if lead == "version" {
		fmt.Fprintln(out, "wd2law", Version)
		return 0
	}
	name := argv[0]
	args := Parse(argv[1:])
	dir := args.Str("dir")
	if dir == "" {
		dir, _ = os.Getwd()
	}
	e := &Env{Out: out, Err: errw, Dir: dir, Args: args, cmd: name}
	for _, c := range commands {
		if c.name == name {
			if args.Bool("help") || args.Bool("h") {
				fmt.Fprintf(out, "wd2law %s %s\n", c.name, usageOf(c, helpZh(args)))
				return 0
			}
			if err := c.run(e); err != nil {
				fmt.Fprintln(errw, "wd2law:", err)
				var u usageErr
				if errors.As(err, &u) {
					fmt.Fprintf(errw, "usage: wd2law %s %s\n", c.name, c.usage)
				}
				return 1
			}
			return 0
		}
	}
	fmt.Fprintf(errw, "wd2law: unknown command %q\n", name)
	printUsage(errw, helpZh(args), false)
	return 2
}

type usageErr struct{ msg string }

func (u usageErr) Error() string { return u.msg }

func badUsage(format string, a ...any) error { return usageErr{fmt.Sprintf(format, a...)} }

// open opens the project for the current directory.
func (e *Env) open() (*store.Store, error) {
	root, err := store.Find(e.Dir)
	if err != nil {
		if ws, werr := store.FindWorkspace(e.Dir); werr == nil {
			name := ws
			if w, err := store.OpenWorkspace(ws); err == nil && w.Name != "" {
				name = w.Name
			}
			return nil, fmt.Errorf("%s is a workspace, not a project: run this in a member repo, or `wd2law start <member>`", name)
		}
		return nil, err
	}
	who := store.DetectIdentity(root, e.Args.Str("agent"))
	s, err := store.OpenRoot(root, who)
	if err != nil {
		return nil, err
	}
	e.zh = s.Project.Language == "zh"
	if s.Project.SchemaVersion < store.SchemaVersion && writes(e) {
		return nil, fmt.Errorf("the data in %s is schema v%d, older than this wd2law's v%d: run `wd2law update` to migrate it first (read-only commands still work)",
			store.DirName, s.Project.SchemaVersion, store.SchemaVersion)
	}
	if !store.Registered(s.Root) && !s.Member && os.Getenv("WD2LAW_MEMBER") == "" {
		// a clone that never ran init registers itself on first use (team members' worktrees do not)
		_ = store.Register(s.Project.Name, s.Root)
	}
	if writes(e) || e.cmd == "context" || e.cmd == "status" {
		leadSync(s) // a team lead's records take in what its members did
	}
	return s, nil
}

// t picks the Chinese or English string.
func (e *Env) t(en, zh string) string {
	if e.zh {
		return zh
	}
	return en
}

func (e *Env) printf(format string, a ...any) { fmt.Fprintf(e.Out, format, a...) }

func (e *Env) jsonOut(v any) error {
	enc := json.NewEncoder(e.Out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// pos returns the i-th positional or "".
func (e *Env) pos(i int) string {
	if i < len(e.Args.Pos) {
		return e.Args.Pos[i]
	}
	return ""
}

// short trims a timestamp to "MM-DD HH:MM" or a date to "MM-DD".
func short(ts string) string {
	t, ok := store.ParseTime(ts)
	if !ok {
		return ts
	}
	if len(ts) == 10 {
		return t.Format("01-02")
	}
	return t.In(store.Zone()).Format("01-02 15:04")
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
