package cli

import (
	"bytes"
	"fmt"
	"io/fs"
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
	reg("install", "[--agent claude,codex,gemini,cursor,opencode,pi,hermes,dsh,generic] [--project] [--force] [--dry-run]   (default: agents found on this machine)", cmdInstall)
	reg("uninstall", "[--agent a,b] [--project]   remove only files wd2law installed", cmdUninstall)
	reg("doctor", "[--fix]   check data, rules blocks and installs", cmdDoctor)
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
			e.printf("%s: %d files\n", a.Name, len(files))
			for _, f := range files {
				e.printf("  %s\n", f.Path)
			}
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
	}
	if _, err := exec.LookPath("wd2law"); err != nil {
		e.printf("note: `wd2law` is not on PATH; agents need it (go install github.com/lesismal/wd2law/cmd/wd2law@latest, or install.sh)\n")
	}
	return nil
}

func cmdUninstall(e *Env) error {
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
		e.printf("%s: %d files removed\n", a.Name, n)
	}
	return nil
}

func cmdDoctor(e *Env) error {
	fix := e.Args.Bool("fix")
	n := 0
	report := func(format string, a ...any) {
		n++
		e.printf("✗ "+format+"\n", a...)
	}
	if _, err := exec.LookPath("wd2law"); err != nil {
		e.printf("· wd2law is not on PATH: agents cannot run it until it is\n")
	}
	problems := install.Check()
	for _, p := range problems {
		report("%s", p)
	}
	if fix && len(problems) > 0 {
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
		return doctorDone(e, n)
	}
	if s.Project.SchemaVersion < store.SchemaVersion {
		report("data schema v%d is older than v%d", s.Project.SchemaVersion, store.SchemaVersion)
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
	block := rulesBlock(s)
	stale := false
	for _, f := range rulesFiles(s.Project.Agents) {
		p := filepath.Join(s.Root, f)
		if !rules.Has(p) {
			report("%s has no wd2law block", f)
			stale = true
			continue
		}
		b, _ := os.ReadFile(p)
		if !strings.Contains(string(b), rules.Begin+"\n"+strings.TrimSpace(block)+"\n"+rules.End) {
			report("%s: wd2law block is out of date", f)
			stale = true
		}
	}
	if stale && fix {
		if _, err := syncRules(s); err == nil {
			e.printf("  fixed: rules synced\n")
		}
	}
	// shared records must not carry anyone's absolute paths
	var abs []string
	_ = filepath.WalkDir(s.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(s.Dir, p)
		if d.IsDir() {
			if rel == "local" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".tmp") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		if out := store.Portable(s.Root, b); !bytes.Equal(out, b) {
			abs = append(abs, filepath.ToSlash(rel))
			if fix {
				_ = store.WriteFile(p, out)
			}
		}
		return nil
	})
	for _, f := range abs {
		report(".wd2law/%s contains absolute paths (use project-relative paths)", f)
	}
	if len(abs) > 0 && fix {
		e.printf("  fixed: %d file(s) now use project-relative paths\n", len(abs))
	}
	gi, _ := os.ReadFile(s.Path(".gitignore"))
	if !strings.Contains(string(gi), "local/") {
		report(".wd2law/.gitignore does not ignore local/")
		if fix {
			_ = store.WriteFile(s.Path(".gitignore"), []byte("local/\nreports/\n*.tmp\n"))
		}
	}
	return doctorDone(e, n)
}

func doctorDone(e *Env, n int) error {
	if n == 0 {
		e.printf("✓ all good\n")
		return nil
	}
	return fmt.Errorf("%d problem(s)%s", n, map[bool]string{true: "", false: "; `wd2law doctor --fix` repairs installs, rules, absolute paths and .gitignore"}[e.Args.Bool("fix")])
}
