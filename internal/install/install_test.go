package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAll(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	t.Setenv("WD2LAW_HOME", filepath.Join(home, ".wd2law"))
	for _, a := range Adapters {
		res, err := Install(a, "", false)
		if err != nil {
			t.Fatalf("%s: %v", a.Name, err)
		}
		if len(res.Written)+len(res.Unchanged) == 0 {
			t.Fatalf("%s installed nothing", a.Name)
		}
		again, _ := Install(a, "", false)
		if len(again.Written) != 0 {
			t.Fatalf("%s: reinstall rewrote %v", a.Name, again.Written)
		}
	}
	toml, err := os.ReadFile(filepath.Join(home, ".gemini/commands/wd2law-status.toml"))
	if err != nil || !strings.Contains(string(toml), "{{args}}") || !strings.HasPrefix(string(toml), "description = ") {
		t.Fatalf("gemini toml: %s %v", toml, err)
	}
	cur, _ := os.ReadFile(filepath.Join(home, ".cursor/commands/wd2law-plan.md"))
	if strings.HasPrefix(string(cur), "---") || strings.Contains(string(cur), "$ARGUMENTS") || !strings.Contains(string(cur), ".wd2law/skills/wd2law/references/planning.md") {
		t.Fatalf("cursor md: %s", cur)
	}
	if _, err := os.Stat(filepath.Join(home, ".hermes/skills/wd2law/wd2law/commands/done.md")); err != nil {
		t.Fatal("hermes: commands should live inside the skill")
	}
	// T3 Code's Antigravity threads load global skills from ~/.gemini/config/skills;
	// its commands stay readable inside the skill, like Hermes.
	if a, ok := Find("t3code"); !ok || a.Name != "t3" {
		t.Fatal("t3 alias")
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini/config/skills/wd2law/SKILL.md")); err != nil {
		t.Fatal("t3: skills should land in the Antigravity global dir T3 loads")
	}
	if b, err := os.ReadFile(filepath.Join(home, ".gemini/config/skills/wd2law/commands/done.md")); err != nil ||
		strings.HasPrefix(string(b), "---") || strings.Contains(string(b), "$ARGUMENTS") {
		t.Fatalf("t3: commands must stay readable inside the skill: %s %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini/config/skills/wd2law-report/SKILL.md")); err != nil {
		t.Fatal("t3: the report skill should be installed too")
	}
	// T3 suggests skills, not commands: every command becomes a skill entry.
	for _, c := range []string{"start", "done", "plan"} {
		b, err := os.ReadFile(filepath.Join(home, ".gemini/config/skills/wd2law-"+c+"/SKILL.md"))
		if err != nil || !strings.HasPrefix(string(b), "---\nname: wd2law-"+c+"\ndescription: ") ||
			strings.Contains(string(b), "$ARGUMENTS") {
			t.Fatalf("t3 command skill %s: %s %v", c, b, err)
		}
	}
	// DeepSeek Harness: the / menu lists the main skill and the daily commands
	// only; every other command ships as a doc inside the skill bundle.
	dsh, err := os.ReadFile(filepath.Join(home, ".dsh/skills/wd2law-done.md"))
	if err != nil || !strings.HasPrefix(string(dsh), "---\nname: wd2law-done\ndescription: ") ||
		!strings.Contains(string(dsh), "disable-model-invocation: true") ||
		strings.Contains(string(dsh), "user-invocable") || strings.Contains(string(dsh), "$ARGUMENTS") {
		t.Fatalf("dsh menu command: %s %v", dsh, err)
	}
	dshMain, err := os.ReadFile(filepath.Join(home, ".dsh/skills/wd2law/SKILL.md"))
	if err != nil || strings.Contains(string(dshMain), "user-invocable") || strings.Contains(string(dshMain), "argument-hint") {
		t.Fatalf("dsh: the main entry must stay in the menu: %s %v", dshMain, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, ".dsh/skills/wd2law-report/SKILL.md")); err != nil ||
		!strings.HasPrefix(string(b), "---\nuser-invocable: false\n") {
		t.Fatalf("dsh: other skills stay off the menu: %s %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".dsh/skills/wd2law-report.md")); err == nil {
		t.Fatal("dsh: wd2law-report command would shadow the wd2law-report skill")
	}
	if _, err := os.Stat(filepath.Join(home, ".dsh/skills/wd2law-decide.md")); err == nil {
		t.Fatal("dsh: a command outside the daily set became a menu skill again")
	}
	if b, err := os.ReadFile(filepath.Join(home, ".dsh/skills/wd2law/commands/decide.md")); err != nil ||
		strings.HasPrefix(string(b), "---") || strings.Contains(string(b), "$ARGUMENTS") {
		t.Fatalf("dsh: a command off the menu must stay readable: %s %v", b, err)
	}
	for _, c := range MenuCommands {
		if _, err := os.Stat(filepath.Join(home, ".dsh/skills/wd2law-"+c+".md")); err != nil {
			t.Fatalf("dsh: menu command %s is not shipped", c)
		}
	}
	// Claude's / menu: the main entry /wd2law and the daily commands; other commands and skills are Claude-only
	for name, hidden := range map[string]bool{
		".claude/commands/wd2law-continue.md": false, ".claude/commands/wd2law-start.md": false,
		".claude/commands/wd2law-decide.md": true, ".claude/commands/wd2law-report.md": true,
		".claude/skills/wd2law/SKILL.md": false, ".claude/skills/wd2law-report/SKILL.md": true,
	} {
		b, err := os.ReadFile(filepath.Join(home, name))
		if err != nil || !strings.HasPrefix(string(b), "---\n") || strings.Contains(string(b), "user-invocable: false") != hidden {
			t.Fatalf("%s: hidden should be %v: %s %v", name, hidden, b, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".claude/skills/wd2law/SKILL.md")); !strings.HasPrefix(string(b), "---\nargument-hint: ") {
		t.Fatalf("claude: /wd2law has no argument hint: %.80s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".codex/skills/wd2law/SKILL.md")); strings.Contains(string(b), "argument-hint") {
		t.Fatal("codex: the /wd2law argument hint is Claude-only")
	}
	for _, c := range MenuCommands {
		if _, err := os.Stat(filepath.Join(home, ".claude/commands/wd2law-"+c+".md")); err != nil {
			t.Fatalf("menu command %s is not shipped", c)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".codex/prompts/wd2law-decide.md")); strings.Contains(string(b), "user-invocable") {
		t.Fatal("codex: menu hiding is Claude-only")
	}
	if a, ok := Find("deepseek-harness-desktop"); !ok || a.Name != "dsh" {
		t.Fatal("dsh alias")
	}
	if p := Check(); len(p) != 0 {
		t.Fatalf("check: %v", p)
	}
	// a user's own file is never overwritten
	own := filepath.Join(home, ".claude/commands/wd2law-status.md")
	Uninstall(Adapters[0], "")
	os.WriteFile(own, []byte("mine"), 0o644)
	res, _ := Install(Adapters[0], "", false)
	if len(res.Skipped) != 1 {
		t.Fatalf("skipped = %v", res.Skipped)
	}
	for _, a := range Adapters {
		Uninstall(a, "")
	}
	left := 0
	filepath.Walk(home, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() && !strings.HasSuffix(p, "installed.json") && p != own {
			left++
			t.Log(p)
		}
		return nil
	})
	if left != 0 {
		t.Fatalf("%d files left after uninstall", left)
	}
}

func TestClaudeHooks(t *testing.T) {
	root := t.TempDir()
	path := ClaudeSettings(root)
	orig := `{
  "model": "opus",
  "hooks": {
    "Stop": [{"hooks": [{"type": "command", "command": "say done"}]}]
  },
  "permissions": {"allow": ["Bash(go test:*)"]}
}
`
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // idempotent
		if _, err := InstallClaudeHooks(root); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(path)
	s := string(b)
	if strings.Count(s, "wd2law hook stop") != 1 || !strings.Contains(s, "say done") || !strings.Contains(s, "wd2law hook session-start") {
		t.Fatalf("after install:\n%s", s)
	}
	if strings.Index(s, `"model"`) > strings.Index(s, `"hooks"`) || strings.Index(s, `"hooks"`) > strings.Index(s, `"permissions"`) {
		t.Fatalf("key order changed:\n%s", s)
	}
	if !ClaudeHooksInstalled(root) {
		t.Fatal("hooks not detected")
	}
	n, err := UninstallClaudeHooks(root)
	if err != nil || n != 3 {
		t.Fatalf("uninstall: %d %v", n, err)
	}
	b, _ = os.ReadFile(path)
	if strings.Contains(string(b), "wd2law") || !strings.Contains(string(b), "say done") || !strings.Contains(string(b), "Bash(go test:*)") {
		t.Fatalf("after uninstall:\n%s", b)
	}
	// a settings file with only our hooks loses the hooks key entirely
	empty := t.TempDir()
	if _, err := InstallClaudeHooks(empty); err != nil {
		t.Fatal(err)
	}
	if _, err := UninstallClaudeHooks(empty); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ClaudeSettings(empty)); strings.Contains(string(b), "hooks") {
		t.Fatalf("empty hooks left: %s", b)
	}
}
