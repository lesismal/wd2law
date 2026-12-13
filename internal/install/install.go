// Package install puts wd2law's skills and commands where each agent looks for them.
package install

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lesismal/wd2law/content"
	"github.com/lesismal/wd2law/internal/store"
)

// Adapter describes one agent.
type Adapter struct {
	Name     string
	Detect   string // home-relative dir whose presence means "installed"
	Skills   string // home-relative skills dir; "" = no native skills
	Commands string // home-relative commands dir; "" = none
	Format   string // md | md-plain | toml | dsh
	// project-scope dirs (relative to repo root); "" = unsupported
	PSkills, PCommands string
	Note               string
}

// Adapters lists supported agents.
var Adapters = []Adapter{
	{Name: "claude", Detect: ".claude", Skills: ".claude/skills", Commands: ".claude/commands", Format: "md",
		PSkills: ".claude/skills", PCommands: ".claude/commands"},
	{Name: "codex", Detect: ".codex", Skills: ".codex/skills", Commands: ".codex/prompts", Format: "md",
		Note: "commands appear as /prompts:wd2law-<name>"},
	{Name: "gemini", Detect: ".gemini", Commands: ".gemini/commands", Format: "toml", PCommands: ".gemini/commands"},
	{Name: "cursor", Detect: ".cursor", Commands: ".cursor/commands", Format: "md-plain", PCommands: ".cursor/commands"},
	{Name: "opencode", Detect: ".config/opencode", Commands: ".config/opencode/command", Format: "md", PCommands: ".opencode/command"},
	{Name: "pi", Detect: ".pi", Skills: ".pi/agent/skills", Commands: ".pi/agent/prompts", Format: "md"},
	{Name: "hermes", Detect: ".hermes", Skills: ".hermes/skills/wd2law", Note: "commands live inside the wd2law skill: say \"wd2law-<name>\""},
	// DeepSeek Harness (CLI and Desktop) reads ~/.dsh/skills; the daily commands
	// become user-only menu skills there and the rest ship as command docs.
	{Name: "dsh", Detect: ".dsh", Skills: ".dsh/skills", Commands: ".dsh/skills", Format: "dsh",
		PSkills: ".dsh/skills", PCommands: ".dsh/skills",
		Note: "the / menu shows /wd2law and the daily commands; any other command runs as /wd2law <command>"},
	// T3 Code is a control plane whose threads run Claude Code, Codex and other
	// agents. With the Antigravity provider its threads load global skills from
	// ~/.gemini/config/skills and the project's .gemini/skills, so the workflow
	// lands there; commands ship inside the wd2law skill like Hermes. Claude and
	// Codex providers read their own adapters.
	{Name: "t3", Detect: ".t3", Skills: ".gemini/config/skills", Format: "md",
		PSkills: ".gemini/skills",
		Note:    "skills land in ~/.gemini/config/skills, which T3 Code's Antigravity threads load; every command is a skill there (wd2law-<name>)"},
	{Name: "generic", Note: "skills and commands under ~/.wd2law/skills; point your agent's rules at them"},
}

// Find returns the adapter by name (aliases accepted).
func Find(name string) (Adapter, bool) {
	switch name {
	case "claude-code":
		name = "claude"
	case "gemini-cli":
		name = "gemini"
	case "deepseek", "deepseek-harness", "dsh-desktop", "deepseek-harness-desktop":
		name = "dsh"
	case "t3code", "t3-code":
		name = "t3"
	}
	for _, a := range Adapters {
		if a.Name == name {
			return a, true
		}
	}
	return Adapter{}, false
}

// Detected returns agents present on this machine.
func Detected() []string {
	home, _ := os.UserHomeDir()
	var out []string
	for _, a := range Adapters {
		if a.Detect == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(home, a.Detect)); err == nil && fi.IsDir() {
			out = append(out, a.Name)
		}
	}
	return out
}

// Manifest records the files wd2law installed, per agent and scope.
type Manifest map[string][]string // key "agent@scope" -> absolute paths

func manifestPath() string { return filepath.Join(store.Home(), "installed.json") }

// LoadManifest reads the manifest.
func LoadManifest() Manifest {
	m := Manifest{}
	if b, err := os.ReadFile(manifestPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (m Manifest) save() error {
	b, _ := json.MarshalIndent(m, "", "  ")
	return store.WriteFile(manifestPath(), b)
}

func (m Manifest) owns(p string) bool {
	for _, files := range m {
		for _, f := range files {
			if f == p {
				return true
			}
		}
	}
	return false
}

// File is one file to write.
type File struct {
	Path string
	Data []byte
}

// SharedDir is where skill-less agents find the skill files.
func SharedDir() string { return filepath.Join(store.Home(), "skills") }

// Plan computes the files for an agent. root is the repo root for project scope ("" = global).
func Plan(a Adapter, root string) ([]File, error) {
	home, _ := os.UserHomeDir()
	base := home
	skills, commands := a.Skills, a.Commands
	if root != "" {
		base = root
		skills, commands = a.PSkills, a.PCommands
		if skills == "" && commands == "" {
			return nil, fmt.Errorf("%s has no project-level install; use global", a.Name)
		}
	}
	var out []File
	// skills
	skillRoot := ""
	embedCmds := false
	switch {
	case skills != "":
		skillRoot = filepath.Join(base, skills)
		// DeepSeek Harness keeps the main skill as the only entry and reads
		// commands/<name>.md for everything the menu no longer lists.
		embedCmds = commands == "" || a.Format == "dsh"
	case root == "":
		skillRoot = SharedDir() // agents without native skills read them from here
		embedCmds = commands == ""
	}
	if skillRoot != "" {
		err := fs.WalkDir(content.FS, "skills", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
				return err
			}
			b, err := fs.ReadFile(content.FS, p)
			if err != nil {
				return err
			}
			if a.Name == "claude" && d.Name() == "SKILL.md" {
				if p == "skills/wd2law/SKILL.md" {
					b = mainMenuEntry(b) // /wd2law <command> [args] reaches every command, init and report included
				} else {
					b = hideFromMenu(b) // Claude still loads skills on its own; the / menu lists only the daily commands
				}
			}
			// DeepSeek Harness: the / menu lists the main entry and the daily
			// commands; every other skill stays model-invocable but out of it.
			if a.Format == "dsh" && d.Name() == "SKILL.md" && p != "skills/wd2law/SKILL.md" {
				b = hideFromMenu(b)
			}
			out = append(out, File{filepath.Join(skillRoot, filepath.FromSlash(strings.TrimPrefix(p, "skills/"))), b})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	cmds, err := fs.ReadDir(content.FS, "commands")
	if err != nil {
		return nil, err
	}
	for _, c := range cmds {
		if c.IsDir() || !strings.HasSuffix(c.Name(), ".md") {
			continue
		}
		b, _ := fs.ReadFile(content.FS, path.Join("commands", c.Name()))
		name := strings.TrimSuffix(c.Name(), ".md")
		// T3 Code lists skills in its slash menu and has no command dir of its
		// own, so every command also becomes a skill the composer suggests. A
		// real skill of the same name (wd2law-report) keeps its own directory.
		if a.Name == "t3" && skillRoot != "" {
			if _, err := fs.Stat(content.FS, path.Join("skills", name, "SKILL.md")); err != nil {
				out = append(out, File{filepath.Join(skillRoot, name, "SKILL.md"), t3CommandSkill(b, name)})
			}
		}
		if embedCmds && skillRoot != "" {
			out = append(out, File{filepath.Join(skillRoot, "wd2law", "commands", strings.TrimPrefix(name, "wd2law-")+".md"),
				Convert(b, "md-plain", "")})
		}
		if commands == "" {
			continue
		}
		hint := ""
		if skills == "" {
			hint = filepath.ToSlash(SharedDir()) + "/wd2law" // the agent reads it as text: one separator style
		}
		switch a.Format {
		case "dsh":
			// A skill bundle of the same name (wd2law-report) already covers
			// the command, and a command outside the daily set is not a menu
			// entry: the main skill reads the embedded commands/<name>.md.
			if _, err := fs.Stat(content.FS, path.Join("skills", name, "SKILL.md")); err == nil {
				continue
			}
			if !isMenuCommand(name) {
				continue
			}
			out = append(out, File{filepath.Join(base, commands, name+".md"), dshCommand(b, name)})
		case "toml":
			out = append(out, File{filepath.Join(base, commands, name+".toml"), Convert(b, "toml", hint)})
		default:
			b = Convert(b, a.Format, hint)
			if a.Name == "claude" && !isMenuCommand(name) {
				b = hideFromMenu(b)
			}
			out = append(out, File{filepath.Join(base, commands, name+".md"), b})
		}
	}
	return out, nil
}

// MenuCommands are the daily commands the / menu shows, beside the main entry
// /wd2law (the wd2law skill), which runs any other command by name. They are
// the only commands Claude and DeepSeek Harness list; everything else there
// gets user-invocable: false (Claude still runs it when asked in words, DSH
// reads its commands/<name>.md doc), so the menu stays short.
var MenuCommands = []string{"start", "note", "save", "continue", "done", "status", "clean", "team", "spawn", "loop", "want", "load"}

func isMenuCommand(name string) bool {
	for _, c := range MenuCommands {
		if name == "wd2law-"+c {
			return true
		}
	}
	return false
}

// hideFromMenu adds user-invocable: false to a file's front matter.
func hideFromMenu(b []byte) []byte {
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return b
	}
	return append([]byte("---\nuser-invocable: false\n"), b[4:]...)
}

// mainMenuEntry gives the wd2law skill an argument hint for Claude's / menu,
// where it is the main command: /wd2law [command] [args].
func mainMenuEntry(b []byte) []byte {
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return b
	}
	return append([]byte("---\nargument-hint: \"[command] [args] — e.g. init, report, decide, plan M2\"\n"), b[4:]...)
}

// Convert renders a canonical command for an agent format. skillHint, if set,
// tells skill-less agents where the wd2law skill files are.
func Convert(b []byte, format, skillHint string) []byte {
	front, desc, body := splitFront(b)
	if skillHint != "" {
		body = strings.ReplaceAll(body, "wd2law skill's references/", skillHint+"/references/")
		body = strings.ReplaceAll(body, "wd2law skill, references/", skillHint+"/references/")
		body = strings.ReplaceAll(body, "the wd2law-report skill", skillHint+"-report/SKILL.md")
	}
	switch format {
	case "toml":
		body = strings.ReplaceAll(body, "$ARGUMENTS", "{{args}}")
		return []byte(fmt.Sprintf("description = %q\nprompt = '''\n%s\n'''\n", desc, strings.TrimSpace(body)))
	case "md-plain":
		body = strings.ReplaceAll(body, " $ARGUMENTS", "")
		body = strings.ReplaceAll(body, "$ARGUMENTS", "")
		return []byte(strings.TrimSpace(body) + "\n")
	}
	if skillHint == "" {
		return b
	}
	return []byte(front + body)
}

// t3CommandSkill renders a command as a T3 Code skill entry. T3 suggests
// skills by name in the composer and has no command dir of its own.
func t3CommandSkill(b []byte, name string) []byte {
	_, desc, body := splitFront(b)
	body = strings.ReplaceAll(body, " $ARGUMENTS", "")
	body = strings.ReplaceAll(body, "$ARGUMENTS", "")
	return []byte(fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n%s\n", name, desc, strings.TrimSpace(body)))
}

// dshCommand renders a command as a DeepSeek Harness flat skill that only the
// user can invoke (/name), so it never enters the model's skill catalog.
func dshCommand(b []byte, name string) []byte {
	_, desc, body := splitFront(b)
	body = strings.ReplaceAll(body, " $ARGUMENTS", "")
	body = strings.ReplaceAll(body, "$ARGUMENTS", "")
	return []byte(fmt.Sprintf("---\nname: %s\ndescription: %q\ndisable-model-invocation: true\n---\n%s\n", name, desc, strings.TrimSpace(body)))
}

func splitFront(b []byte) (front, desc, body string) {
	s := string(b)
	if !strings.HasPrefix(s, "---\n") {
		return "", "", s
	}
	end := strings.Index(s[4:], "\n---\n")
	if end < 0 {
		return "", "", s
	}
	for _, line := range strings.Split(s[4:4+end], "\n") {
		if strings.HasPrefix(line, "description:") {
			desc = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "description:")), `"`)
		}
	}
	return s[:4+end+5], desc, s[4+end+5:]
}

// Result reports what an install did.
type Result struct {
	Written, Unchanged, Skipped []string
}

// Install writes an agent's files. force overwrites files wd2law did not create.
func Install(a Adapter, root string, force bool) (*Result, error) {
	files, err := Plan(a, root)
	if err != nil {
		return nil, err
	}
	m := LoadManifest()
	key := a.Name + "@" + scopeKey(root)
	res := &Result{}
	var mine []string
	for _, f := range files {
		old, err := os.ReadFile(f.Path)
		switch {
		case err == nil && bytes.Equal(old, f.Data):
			res.Unchanged = append(res.Unchanged, f.Path)
		case err == nil && !m.owns(f.Path) && !force:
			res.Skipped = append(res.Skipped, f.Path)
			continue
		default:
			if err := store.WriteFile(f.Path, f.Data); err != nil {
				return nil, err
			}
			res.Written = append(res.Written, f.Path)
		}
		mine = append(mine, f.Path)
	}
	// remove files from a previous install that are no longer shipped
	prev := m[key]
	delete(m, key)
	for _, old := range prev {
		if !contains(mine, old) && !m.owns(old) {
			os.Remove(old)
			pruneDirs(filepath.Dir(old))
		}
	}
	sort.Strings(mine)
	m[key] = mine
	return res, m.save()
}

// Uninstall removes the files wd2law installed for an agent.
func Uninstall(a Adapter, root string) (int, error) {
	m := LoadManifest()
	key := a.Name + "@" + scopeKey(root)
	n := 0
	files := m[key]
	delete(m, key)
	for _, f := range files {
		if m.owns(f) {
			continue // shared with another agent's install
		}
		if err := os.Remove(f); err == nil {
			n++
		}
		pruneDirs(filepath.Dir(f))
	}
	return n, m.save()
}

// Problem is one installed file that is missing or outdated.
type Problem struct {
	Install string // manifest key: "claude@global" or "claude@/path"
	Kind    string // missing | outdated
	Path    string
}

// String renders a problem the way `wd2law doctor` prints and reports it.
func (p Problem) String() string { return fmt.Sprintf("%s: %s %s", p.Install, p.Kind, p.Path) }

// Check reports installed files that are missing or outdated, one line each.
func Check() (problems []string) {
	for _, p := range Problems() {
		problems = append(problems, p.String())
	}
	return problems
}

// Problems reports installed files that are missing or outdated, structured,
// so a caller can group them instead of printing every file.
func Problems() (problems []Problem) {
	m := LoadManifest()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		name, scope, _ := strings.Cut(key, "@")
		a, ok := Find(name)
		if !ok {
			continue
		}
		root := ""
		if scope != "global" {
			root = scope
		}
		files, err := Plan(a, root)
		if err != nil {
			continue
		}
		for _, f := range files {
			old, err := os.ReadFile(f.Path)
			switch {
			case err != nil:
				problems = append(problems, Problem{Install: key, Kind: "missing", Path: f.Path})
			case !bytes.Equal(old, f.Data):
				problems = append(problems, Problem{Install: key, Kind: "outdated", Path: f.Path})
			}
		}
	}
	return problems
}

// Installed lists manifest keys.
func Installed() []string {
	var out []string
	for k := range LoadManifest() {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func scopeKey(root string) string {
	if root == "" {
		return "global"
	}
	return root
}

// pruneDirs removes empty directories that belong to wd2law (a wd2law
// directory or a direct child of one), never the agent's own folders.
func pruneDirs(dir string) {
	for i := 0; i < 3; i++ {
		owned := strings.Contains(filepath.Base(dir), "wd2law") || strings.Contains(filepath.Base(filepath.Dir(dir)), "wd2law")
		if !owned || os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}
