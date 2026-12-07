package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// TrailerKey is the commit-message trailer naming the task a commit belongs to.
const TrailerKey = "Wd2law-Task"

// commitInfo is one commit as wd2law sees it.
type commitInfo struct {
	Hash    string
	Time    time.Time
	Subject string
	Tasks   []string // from the Wd2law-Task trailer
	Name    string   // author
	Email   string
	Agents  []string // agents named in Co-Authored-By trailers
}

func headShort(root string) string { return git(root, "rev-parse", "--short=10", "HEAD") }

// gitLog lists non-merge commits that touch files outside .wd2law/ (save commits are not work).
func gitLog(root string, args ...string) []commitInfo {
	base := []string{"log", "--no-merges", "--format=%h%x1f%aI%x1f%s%x1f%(trailers:key=" + TrailerKey + ",valueonly,separator=%x2C)%x1f%an%x1f%ae%x1f%(trailers:key=Co-authored-by,valueonly,separator=%x1d)%x1e"}
	base = append(base, args...)
	base = append(base, "--", ".", ":(exclude)"+store.DirName)
	out := git(root, base...)
	var cs []commitInfo
	for _, rec := range strings.Split(out, "\x1e") {
		f := strings.Split(strings.TrimSpace(rec), "\x1f")
		if len(f) < 3 || f[0] == "" {
			continue
		}
		c := commitInfo{Hash: f[0], Subject: f[2]}
		c.Time, _ = time.Parse(time.RFC3339, f[1])
		if len(f) > 3 {
			for _, t := range strings.Split(f[3], ",") {
				if t = strings.ToUpper(strings.TrimSpace(t)); t != "" {
					c.Tasks = append(c.Tasks, t)
				}
			}
		}
		if len(f) > 6 {
			c.Name, c.Email = f[4], f[5]
			for _, co := range strings.Split(f[6], "\x1d") {
				if a := coAuthorAgent(co); a != "" && !store.Contains(c.Agents, a) {
					c.Agents = append(c.Agents, a)
				}
			}
		}
		cs = append(cs, c)
	}
	return cs
}

func myEmail(root string) string { return git(root, "config", "user.email") }

// sessionCommits are the work commits made since the session started.
func sessionCommits(s *store.Store, x *store.Session) []string {
	if x.StartCommit == "" {
		return nil
	}
	args := []string{x.StartCommit + "..HEAD"}
	if em := myEmail(s.Root); em != "" {
		args = append(args, "--author="+em)
	}
	var out []string
	for _, c := range gitLog(s.Root, args...) {
		out = append(out, c.Hash)
	}
	return out
}

// addCommits merges hashes into list, keeping order and dropping duplicates.
func addCommits(list []string, hs ...string) ([]string, bool) {
	changed := false
	for _, h := range hs {
		if h != "" && !hasCommit(list, h) {
			list = append(list, h)
			changed = true
		}
	}
	return list, changed
}

// hasCommit matches abbreviated hashes of different lengths.
func hasCommit(list []string, h string) bool {
	for _, x := range list {
		if strings.HasPrefix(x, h) || strings.HasPrefix(h, x) {
			return true
		}
	}
	return false
}

// linkCommits records a session's commits on the session and its tasks.
func linkCommits(s *store.Store, x *store.Session, hs []string) {
	var changed bool
	if x.Commits, changed = addCommits(x.Commits, hs...); changed {
		_ = s.SaveSession(x)
	}
	for _, id := range x.Tasks {
		t, err := s.Task(id)
		if err != nil {
			continue
		}
		if t.Commits, changed = addCommits(t.Commits, hs...); changed {
			_ = s.SaveTask(t)
		}
	}
}

// syncSessionCommits picks up commits made since the session started (no git hook needed).
func syncSessionCommits(s *store.Store, x *store.Session) {
	if hs := sessionCommits(s, x); len(hs) > 0 {
		// oldest first reads naturally
		for i, j := 0, len(hs)-1; i < j; i, j = i+1, j-1 {
			hs[i], hs[j] = hs[j], hs[i]
		}
		linkCommits(s, x, hs)
	}
}

// recordCommit links HEAD to the current session (git post-commit hook).
func recordCommit(s *store.Store) {
	x, err := s.Session(s.CurrentSession())
	if err != nil || x.Archived {
		return
	}
	cs := gitLog(s.Root, "-n", "1", "HEAD")
	if len(cs) == 0 || !strings.HasPrefix(git(s.Root, "rev-parse", "HEAD"), cs[0].Hash) {
		return // HEAD only touched .wd2law/
	}
	linkCommits(s, x, []string{cs[0].Hash})
	for _, id := range x.Tasks {
		_ = s.EmitMeta("commit", id, "", "", oneLine(cs[0].Subject, 80), map[string]string{"commit": cs[0].Hash, "session": x.ID})
	}
}

// commitGrace counts a commit made shortly after a session closed (done → commit → save) as its work.
const commitGrace = time.Hour

// untrackedCommits are my work commits since the project began that no
// session, task or trailer accounts for.
func untrackedCommits(s *store.Store) []commitInfo {
	if git(s.Root, "rev-parse", "--is-inside-work-tree") != "true" {
		return nil
	}
	args := []string{"-n", "200"}
	if t, ok := store.ParseTime(s.Project.CreatedAt); ok {
		args = append(args, "--since="+t.Format(time.RFC3339))
	}
	if em := myEmail(s.Root); em != "" {
		args = append(args, "--author="+em)
	}
	cs := gitLog(s.Root, args...)
	if len(cs) == 0 {
		return nil
	}
	type window struct{ from, to time.Time }
	var known []string
	var wins []window
	xs, _ := s.Sessions(true)
	for _, x := range xs {
		known = append(known, x.Commits...)
		from, ok := store.ParseTime(x.StartedAt)
		if !ok {
			continue
		}
		to := store.Now()
		if t, ok := store.ParseTime(x.FinishedAt); ok {
			to = t
		}
		wins = append(wins, window{from, to.Add(commitGrace)})
	}
	ts, _ := s.Tasks("")
	for _, t := range ts {
		known = append(known, t.Commits...)
	}
	var out []commitInfo
next:
	for _, c := range cs {
		if len(c.Tasks) > 0 || hasCommit(known, c.Hash) {
			continue
		}
		for _, w := range wins {
			if !c.Time.Before(w.from) && c.Time.Before(w.to) {
				continue next
			}
		}
		out = append(out, c)
	}
	return out
}

// cmdTaskAdopt creates a finished task for commits made outside any session.
func cmdTaskAdopt(e *Env, s *store.Store) error {
	a := e.Args
	msID, title := strings.ToUpper(a.Str("ms")), a.Str("title")
	if title == "" {
		if a.Bool("untracked") {
			title = e.pos(1) // no range given
		} else {
			title = e.pos(2)
		}
	}
	if msID == "" || title == "" {
		return badUsage("task adopt <range|--untracked> --ms M \"title\"")
	}
	if _, err := s.Milestone(msID); err != nil {
		return err
	}
	var cs []commitInfo
	switch {
	case a.Bool("untracked"):
		cs = untrackedCommits(s)
	case e.pos(1) != "":
		rng := e.pos(1)
		if strings.Contains(rng, "..") {
			cs = gitLog(s.Root, rng)
		} else {
			cs = gitLog(s.Root, "-n", "1", rng)
		}
	default:
		return badUsage("task adopt needs a commit range (abc123, a..b) or --untracked")
	}
	if len(cs) == 0 {
		return fmt.Errorf("%s", e.t("no work commits in that range", "该范围内没有工作提交"))
	}
	t := &store.Task{Meta: s.NewMeta(s.NextTaskID(msID), title, store.TaskDone), Milestone: msID}
	if err := applyMeta(e, s, &t.Meta); err != nil {
		return err
	}
	t.Title = title
	t.Body = acceptBody(a.Raw("accept"))
	first, last := cs[len(cs)-1], cs[0]
	for i := len(cs) - 1; i >= 0; i-- {
		t.Commits = append(t.Commits, cs[i].Hash)
	}
	t.StartedAt, t.FinishedAt = stamp(first.Time), stamp(last.Time)
	// the people are the commits' authors, unless given
	at := attribute(s, cs)
	if !a.Has("owner") {
		t.Owner = firstOf(at.Owner, s.MemberID())
	}
	if !a.Has("assignee") {
		t.Assignees = at.Assignees
		if len(t.Assignees) == 0 {
			t.Assignees = []string{s.MemberID()}
		}
	}
	if err := s.SaveTask(t); err != nil {
		return err
	}
	_ = s.Emit("task.add", t.ID, "", store.TaskDone, title)
	_ = s.EmitMeta("task.adopt", t.ID, "", store.TaskDone, fmt.Sprintf("%d commit(s)", len(cs)), map[string]string{"commits": strings.Join(t.Commits, ",")})
	// credit the work to its authors at the time it was done
	emitHistory(s, "task.status", t.ID, store.TaskTodo, store.TaskDone, t.FinishedAt, t.Owner, at.Actor, "git", t.Commits)
	_ = reconcileMs(s, msID, store.TaskDone)
	writeOverview(s)
	e.printf("%s %s · %d %s\n", t.ID, title, len(cs), e.t("commit(s) adopted", "个提交已补录"))
	return nil
}

// printCommits lists a task's commits with their subjects.
func printCommits(e *Env, root string, hs []string) {
	if len(hs) == 0 {
		return
	}
	e.printf("commits (%d):\n", len(hs))
	for i, h := range hs {
		if i == 10 {
			e.printf("  … %d more\n", len(hs)-10)
			break
		}
		e.printf("  %s %s\n", h, oneLine(git(root, "log", "-1", "--format=%s", h), 70))
	}
}

// ---------- git hooks ----------

const gitHookMarker = "# wd2law hook"

var gitHooks = map[string]string{
	"prepare-commit-msg": "prepare-commit-msg \"$@\"",
	"post-commit":        "post-commit",
}

func gitHooksDir(root string) (string, error) {
	d := git(root, "rev-parse", "--git-path", "hooks")
	if d == "" {
		return "", fmt.Errorf("not a git repository")
	}
	if !filepath.IsAbs(d) {
		d = filepath.Join(root, d)
	}
	return d, nil
}

// installGitHooks writes wd2law's git hooks, never overwriting someone else's unless forced.
func installGitHooks(e *Env, root string, force bool) error {
	dir, err := gitHooksDir(root)
	if err != nil {
		return err
	}
	for _, name := range []string{"prepare-commit-msg", "post-commit"} {
		p := filepath.Join(dir, name)
		if b, err := os.ReadFile(p); err == nil && !strings.Contains(string(b), gitHookMarker) && !force {
			e.printf("git: %s exists and is not wd2law's: skipped (--force to replace)\n", name)
			continue
		}
		body := fmt.Sprintf("#!/bin/sh\n%s (installed by `wd2law install --git-hooks`)\ncommand -v wd2law >/dev/null 2>&1 && wd2law hook %s || true\n", gitHookMarker, gitHooks[name])
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			return err
		}
		e.printf("git: %s → %s\n", name, p)
	}
	return nil
}

func uninstallGitHooks(e *Env, root string) error {
	dir, err := gitHooksDir(root)
	if err != nil {
		return err
	}
	for name := range gitHooks {
		p := filepath.Join(dir, name)
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), gitHookMarker) {
			if os.Remove(p) == nil {
				e.printf("git: %s removed\n", name)
			}
		}
	}
	return nil
}

// addTrailer appends "Wd2law-Task: <ids>" to a commit message file (prepare-commit-msg).
func addTrailer(s *store.Store, msgFile, source string) {
	if msgFile == "" || source == "merge" || source == "squash" {
		return
	}
	if v := strings.ToLower(s.Project.Conventions["commit_trailer"]); v == "false" || v == "off" || v == "no" {
		return
	}
	x, err := s.Session(s.CurrentSession())
	if err != nil || len(x.Tasks) == 0 {
		return
	}
	b, err := os.ReadFile(msgFile)
	if err != nil || strings.Contains(string(b), TrailerKey+":") {
		return
	}
	_, _ = runGit(s.Root, "interpret-trailers", "--in-place", "--if-exists", "doNothing", "--trailer", TrailerKey+": "+strings.Join(x.Tasks, ","), msgFile)
}
