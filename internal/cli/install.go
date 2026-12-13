package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/install"
	"github.com/lesismal/wd2law/internal/rules"
	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("install", "[--agent claude,codex,gemini,cursor,opencode,pi,hermes,dsh,t3,generic] [--project] [--force] [--dry-run] [--verbose] [--hooks] [--git-hooks]   (default: agents found on this machine)", cmdInstall)
	reg("uninstall", "[--agent a,b] [--project] [--git-hooks]   remove only files and hooks wd2law installed", cmdUninstall)
	reg("doctor", "[--fix] [--strict] [--verbose] [--json]   check data, rules blocks, installs and record quality (L01–L08)", cmdDoctor)
}

func agentsArg(e *Env) ([]install.Adapter, error) {
	names := e.Args.List("agent")
	if len(names) == 0 {
		names = install.Detected()
		if len(names) == 0 {
			names = []string{"generic"}
		}
	}
	var out []install.Adapter
	for _, n := range names {
		a, ok := install.Find(strings.ToLower(n))
		if !ok {
			return nil, badUsage("unknown agent %q", n)
		}
		out = append(out, a)
	}
	return out, nil
}

func projectRoot(e *Env) (string, error) {
	if !e.Args.Bool("project") {
		return "", nil
	}
	if r, err := store.Find(e.Dir); err == nil {
		return r, nil
	}
	return filepath.Abs(e.Dir)
}

func cmdInstall(e *Env) error {
	if e.Args.Bool("git-hooks") {
		root, err := store.Find(e.Dir)
		if err != nil {
			if root, err = filepath.Abs(e.Dir); err != nil {
				return err
			}
		}
		if err := installGitHooks(e, root, e.Args.Bool("force")); err != nil {
			return err
		}
		if !e.Args.Has("agent") && !e.Args.Bool("hooks") {
			return nil // only the git hooks were asked for
		}
	}
	// --agent is also the identity flag; for install it names targets
	agents, err := agentsArg(e)
	if err != nil {
		return err
	}
	root, err := projectRoot(e)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if e.Args.Bool("dry-run") {
			files, err := install.Plan(a, root)
			if err != nil {
				e.printf("%s: %v\n", a.Name, err)
				continue
			}
			if e.Args.Bool("verbose") {
				e.printf("%s: %d files\n", a.Name, len(files))
				for _, f := range files {
					e.printf("  %s\n", f.Path)
				}
				continue
			}
			newN, changed, same := countChanges(files)
			e.printf("%s: %d files (%d new, %d changed, %d unchanged)\n", a.Name, len(files), newN, changed, same)
			continue
		}
		res, err := install.Install(a, root, e.Args.Bool("force"))
		if err != nil {
			e.printf("%s: %v\n", a.Name, err)
			continue
		}
		e.printf("%s: %d written, %d unchanged", a.Name, len(res.Written), len(res.Unchanged))
		if len(res.Skipped) > 0 {
			e.printf(", %d skipped (exist, not ours; --force to overwrite)", len(res.Skipped))
		}
		if a.Note != "" {
			e.printf(" · %s", a.Note)
		}
		e.printf("\n")
		if e.Args.Bool("hooks") {
			if a.Name != "claude" {
				e.printf("%s: hooks not supported yet (Claude Code only)\n", a.Name)
				continue
			}
			path, err := install.InstallClaudeHooks(root)
			if err != nil {
				return fmt.Errorf("claude hooks: %v", err)
			}
			e.printf("claude: hooks session-start, pre-compact, stop → %s\n", path)
		}
	}
	if _, err := exec.LookPath("wd2law"); err != nil {
		e.printf("note: `wd2law` is not on PATH; agents need it (go install github.com/lesismal/wd2law/cmd/wd2law@latest, or install.sh)\n")
	}
	return nil
}

func cmdUninstall(e *Env) error {
	if e.Args.Bool("git-hooks") {
		root, err := store.Find(e.Dir)
		if err != nil {
			if root, err = filepath.Abs(e.Dir); err != nil {
				return err
			}
		}
		if err := uninstallGitHooks(e, root); err != nil {
			return err
		}
		if !e.Args.Has("agent") {
			return nil
		}
	}
	agents, err := agentsArg(e)
	if err != nil {
		return err
	}
	if len(e.Args.List("agent")) == 0 {
		agents = nil
		for _, k := range install.Installed() {
			name, _, _ := strings.Cut(k, "@")
			if a, ok := install.Find(name); ok {
				agents = append(agents, a)
			}
		}
	}
	root, err := projectRoot(e)
	if err != nil {
		return err
	}
	for _, a := range agents {
		n, err := install.Uninstall(a, root)
		if err != nil {
			return err
		}
		e.printf("%s: %d files removed", a.Name, n)
		if a.Name == "claude" {
			if k, err := install.UninstallClaudeHooks(root); err != nil {
				e.printf(" · hooks: %v", err)
			} else if k > 0 {
				e.printf(", %d hooks removed", k)
			}
		}
		e.printf("\n")
	}
	return nil
}

func cmdDoctor(e *Env) error {
	fix := e.Args.Bool("fix")
	asJSON := e.Args.Bool("json")
	out := e.Out
	if asJSON {
		e.Out = io.Discard
		defer func() { e.Out = out }()
	}
	var problems []string
	var findings []Finding
	report := func(format string, a ...any) {
		problems = append(problems, fmt.Sprintf(format, a...))
		e.printf("✗ "+format+"\n", a...)
	}
	done := func() error {
		if asJSON {
			e.Out = out
			if problems == nil {
				problems = []string{}
			}
			if findings == nil {
				findings = []Finding{}
			}
			if err := e.jsonOut(map[string]any{"problems": problems, "lint": findings}); err != nil {
				return err
			}
			e.Out = io.Discard
		}
		return doctorDone(e, len(problems), len(findings))
	}
	if _, err := exec.LookPath("wd2law"); err != nil {
		e.printf("· wd2law is not on PATH: agents cannot run it until it is\n")
	}
	installProblems := install.Problems()
	if e.Args.Bool("verbose") {
		for _, p := range installProblems {
			report("%s", p)
		}
	} else {
		// group by install: an agent install drifts as a whole, and one line
		// per file is a lot of tokens to say "run wd2law install"; the JSON
		// list below still has every file
		for _, line := range groupProblems(installProblems) {
			e.printf("✗ %s\n", line)
		}
		for _, p := range installProblems {
			problems = append(problems, p.String())
		}
	}
	if fix && len(installProblems) > 0 {
		for _, k := range install.Installed() {
			name, scope, _ := strings.Cut(k, "@")
			a, ok := install.Find(name)
			if !ok {
				continue
			}
			root := ""
			if scope != "global" {
				root = scope
			}
			if _, err := install.Install(a, root, false); err == nil {
				e.printf("  fixed: reinstalled %s\n", k)
			}
		}
	}
	if len(install.Installed()) == 0 {
		e.printf("· no agent installs recorded (run `wd2law install`)\n")
	}

	s, err := e.open()
	if err != nil {
		if err == store.ErrNotFound {
			e.printf("· not inside a wd2law project\n")
		} else {
			report("project: %v", err)
		}
		return done()
	}
	if !verifyOn(s) {
		e.printf("· %s\n", e.t("conventions.verify is off: `done` does not run build/test (turn on: wd2law init --conv verify=true)",
			"conventions.verify 未开启：`done` 不执行 build/test（开启：wd2law init --conv verify=true）"))
	}
	if s.Project.SchemaVersion < store.SchemaVersion {
		report("data schema v%d is older than v%d: run `wd2law update`", s.Project.SchemaVersion, store.SchemaVersion)
	}
	if _, err := s.Milestones(); err != nil {
		report("milestones: %v", err)
	}
	tasks, err := s.Tasks("")
	if err != nil {
		report("tasks: %v", err)
	}
	ids := map[string]bool{}
	for _, t := range tasks {
		ids[t.ID] = true
	}
	for _, t := range tasks {
		if !store.Contains(store.TaskStatuses, t.Status) {
			report("%s: unknown status %q", t.ID, t.Status)
		}
		for _, d := range t.Deps {
			if _, _, cross := store.SplitRef(d); cross {
				continue // a workspace member's task; lint rule L08 checks it
			}
			if !ids[d] {
				report("%s: dependency %s does not exist", t.ID, d)
			}
		}
	}
	xs, err := s.Sessions(false)
	if err != nil {
		report("sessions: %v", err)
	}
	cut := store.Now().Add(-14 * 24 * time.Hour)
	for _, x := range xs {
		if t, ok := store.ParseTime(x.UpdatedAt); ok && t.Before(cut) {
			report("session %s idle since %s (run `wd2law clean`)", x.ID, short(x.UpdatedAt))
		}
	}
	if _, err := s.Decisions(); err != nil {
		report("decisions: %v", err)
	}
	if _, err := s.Teams(); err != nil {
		report("teams: %v", err)
	}
	tp, tn := teamProblems(e, s)
	for _, p := range tp {
		report("%s", p)
	}
	for _, n := range tn {
		e.printf("· %s\n", n)
	}
	staleFiles := staleRules(s)
	for _, f := range staleFiles {
		if rules.Has(filepath.Join(s.Root, f)) {
			report("%s: wd2law block is out of date", f)
		} else {
			report("%s has no wd2law block", f)
		}
	}
	if len(staleFiles) > 0 && fix {
		if _, err := syncRules(s); err == nil {
			e.printf("  fixed: rules synced\n")
		}
	}
	findings = lint(s)
	for _, f := range findings {
		e.printf("⚠ %s %s %s: %s\n", f.ID, f.Rule, f.Target, f.Message)
	}
	return done()
}

// doctorDone sets the exit status: problems fail; lint warnings fail only with --strict.
func doctorDone(e *Env, n, warnings int) error {
	strict := e.Args.Bool("strict")
	if n == 0 && (warnings == 0 || !strict) {
		if warnings > 0 {
			e.printf("✓ %s (%d %s)\n", e.t("no problems", "没有问题"), warnings, e.t("lint warning(s)", "条记录质量警告"))
		} else {
			e.printf("✓ all good\n")
		}
		return nil
	}
	if n == 0 {
		return fmt.Errorf("%d lint warning(s) (--strict)", warnings)
	}
	return fmt.Errorf("%d problem(s)%s", n, map[bool]string{true: "", false: "; `wd2law doctor --fix` repairs installs and rules blocks"}[e.Args.Bool("fix")])
}

// groupProblems turns one line per file into one line per agent install:
// "claude@global: 34 outdated, 3 missing".
func groupProblems(ps []install.Problem) []string {
	order := []string{}
	by := map[string]map[string]int{}
	for _, p := range ps {
		if by[p.Install] == nil {
			by[p.Install] = map[string]int{}
			order = append(order, p.Install)
		}
		by[p.Install][p.Kind]++
	}
	var out []string
	for _, k := range order {
		var parts []string
		for _, kind := range []string{"outdated", "missing"} {
			if n := by[k][kind]; n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", n, kind))
			}
		}
		out = append(out, fmt.Sprintf("%s: %s (`wd2law install`; `--verbose` lists the files)", k, strings.Join(parts, ", ")))
	}
	return out
}

// countChanges says how many of the planned files are new, changed or already
// right, so --dry-run can print one line per agent instead of every path.
func countChanges(files []install.File) (newN, changed, same int) {
	for _, f := range files {
		old, err := os.ReadFile(f.Path)
		switch {
		case err != nil:
			newN++
		case !bytes.Equal(old, f.Data):
			changed++
		default:
			same++
		}
	}
	return
}
