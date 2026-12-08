package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// teamMerge merges the tasks that passed every stage into the integration
// branch, in dependency order, with --no-ff. A conflict, or a build or test
// failure after the merge, undoes that merge and sends the task back.
func teamMerge(e *Env, s *store.Store, lt *liveTeam, ids []string) error {
	dry := e.Args.Bool("dry-run")
	skip := e.Args.Bool("no-verify")
	if skip && strings.TrimSpace(e.Args.Str("reason")) == "" {
		return badUsage("--no-verify needs --reason \"why\"")
	}
	if br := currentBranch(s.Root); br != lt.Branch {
		return fmt.Errorf("%s %s (%s %s)", e.t("check out the integration branch first:", "请先检出集成分支："), lt.Branch, e.t("now on", "当前在"), br)
	}
	if !dry && gitStatusShort(s.Root) != "" {
		return fmt.Errorf("%s", e.t("uncommitted changes in the lead's checkout: commit or stash them before merging", "主管工作目录有未提交改动：合并前请先提交或 stash"))
	}
	var cands []*liveTask
	for _, t := range lt.Tasks {
		if t.Stage == stageMerge && (len(ids) == 0 || hasString(ids, t.ID)) {
			cands = append(cands, t)
		}
	}
	for _, id := range ids {
		if t := lt.task(id); t == nil || t.Stage != stageMerge {
			st := "-"
			if t != nil {
				st = t.Stage
			}
			return fmt.Errorf("%s [%s]: %s", id, st, e.t("not ready to merge", "还不能合并"))
		}
	}
	if len(cands) == 0 {
		e.printf("%s\n", e.t("nothing to merge", "没有可合并的任务"))
		return nil
	}
	cands = mergeOrder(lt, cands)
	merged := 0
	for _, t := range cands {
		if !lt.depsDone(t) {
			e.printf("· %s %s %s\n", t.ID, e.t("waits on", "等待"), strings.Join(t.Deps, ","))
			continue
		}
		if dry {
			if out, err := runGit(s.Root, "merge-tree", "--write-tree", "--name-only", lt.Branch, t.Branch); err != nil {
				e.printf("✗ %s %s %s\n", t.ID, e.t("would conflict:", "会冲突："), oneLine(conflictFiles(out), 200))
			} else {
				e.printf("✓ %s %s\n", t.ID, e.t("merges cleanly", "可以干净合并"))
			}
			continue
		}
		pre := git(s.Root, "rev-parse", "HEAD")
		msg := fmt.Sprintf("Merge %s: %s (%s)", t.ID, t.Title, lt.ID)
		if out, err := runGit(s.Root, "merge", "--no-ff", "--no-edit", "-m", msg, t.Branch); err != nil {
			files := git(s.Root, "diff", "--name-only", "--diff-filter=U")
			_, _ = runGit(s.Root, "merge", "--abort")
			if files == "" {
				files = oneLine(out, 200)
			}
			why := fmt.Sprintf(e.t("merge conflict with %s in: %s. Rebase the task branch onto it (`git rebase %s`), resolve, commit, then `wd2law done`.",
				"与 %s 合并冲突：%s。请把任务分支 rebase 到它上面（`git rebase %s`），解决冲突并提交，再 `wd2law done`。"), lt.Branch, strings.ReplaceAll(files, "\n", ", "), lt.Branch)
			bounce(e, s, lt, t.ID, why)
			e.printf("✗ %s %s\n", t.ID, e.t("conflicts: sent back", "冲突：已退回"))
			continue
		}
		if verifyOn(s) && !skip {
			if r := runVerify(s); r.Failed != "" {
				if out, err := runGit(s.Root, "reset", "--keep", pre); err != nil {
					return fmt.Errorf("verify failed after merging %s, and undoing the merge failed (%s): reset to %s by hand", t.ID, out, pre)
				}
				why := fmt.Sprintf(e.t("after merging into %s, %s failed (`%s`):\n%s", "合并到 %s 后 %s 失败（`%s`）：\n%s"), lt.Branch, r.Failed, r.Command, tailLines(r.Output, 15))
				bounce(e, s, lt, t.ID, why)
				e.printf("✗ %s %s %s (%s %s)\n", t.ID, r.Failed, e.t("failed after the merge: merge undone, sent back", "在合并后失败：已撤销合并并退回"), e.t("HEAD back at", "HEAD 回到"), pre[:min(10, len(pre))])
				continue
			}
		}
		hash := headShort(s.Root)
		if err := recordMerged(e, s, lt, t, hash); err != nil {
			return err
		}
		merged++
		e.printf("✓ %s %s %s (%s)\n", t.ID, e.t("merged into", "已合并到"), lt.Branch, hash)
		if l, err := loadLive(s, lt.ID); err == nil {
			*lt = *l
		}
	}
	if dry {
		return nil
	}
	writeOverview(s)
	done := 0
	for _, t := range lt.Tasks {
		if t.Stage == stageDone {
			done++
		}
	}
	if done == len(lt.Tasks) && !lt.Open {
		e.printf("%s\n", e.t("every task is merged: `wd2law done \"summary\"` closes the team", "所有任务都已合并：`wd2law done \"总结\"` 结束团队"))
	} else if merged > 0 {
		e.printf("%d/%d %s\n", done, len(lt.Tasks), e.t("tasks merged", "个任务已合并"))
	}
	return nil
}

func conflictFiles(out string) string {
	var fs []string
	for i, l := range strings.Split(out, "\n") {
		if i == 0 || strings.TrimSpace(l) == "" || strings.HasPrefix(l, "Auto-merging") || strings.HasPrefix(l, "CONFLICT") {
			continue
		}
		fs = append(fs, strings.TrimSpace(l))
	}
	if len(fs) == 0 {
		return out
	}
	return strings.Join(fs, ", ")
}

// mergeOrder sorts tasks so deps come first, then by when they became ready.
func mergeOrder(lt *liveTeam, ts []*liveTask) []*liveTask {
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].Queued < ts[j].Queued })
	var out []*liveTask
	placed := map[string]bool{}
	for len(out) < len(ts) {
		progress := false
		for _, t := range ts {
			if placed[t.ID] {
				continue
			}
			ok := true
			for _, d := range t.Deps {
				for _, o := range ts {
					if o.ID == d && !placed[d] {
						ok = false
					}
				}
			}
			if ok {
				out = append(out, t)
				placed[t.ID] = true
				progress = true
			}
		}
		if !progress { // a cycle: keep the rest as they are
			for _, t := range ts {
				if !placed[t.ID] {
					out = append(out, t)
					placed[t.ID] = true
				}
			}
		}
	}
	return out
}

// bounce sends a task back to its first stage from the lead.
func bounce(e *Env, s *store.Store, lt *liveTeam, id, why string) {
	werr := ""
	l, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		t := l.task(id)
		sendBack(s, l, t, "lead", why)
		if o := t.Owners[l.first()]; o != "" {
			werr = wake(s, l, o)
		}
		return nil
	})
	if err != nil {
		return
	}
	*lt = *l
	if t, err := s.Task(id); err == nil {
		t.Stage = lt.first()
		t.Body = strings.TrimSpace(t.Body) + fmt.Sprintf("\n\n- %s %s/lead: (merge) %s", store.Now().Format("2006-01-02 15:04"), lt.ID, oneLine(why, 300))
		if t.Status != store.TaskDoing {
			_ = setTaskStatusMeta(s, t, store.TaskDoing, oneLine(why, 200), map[string]string{"team": lt.ID})
		} else {
			_ = s.SaveTask(t)
		}
	}
	_ = s.EmitMeta("team.changes", id, stageMerge, lt.first(), oneLine(why, 200), map[string]string{"team": lt.ID, "member": "lead"})
	if werr != "" {
		fmt.Fprintf(e.Err, "⚠ %s\n", werr)
	}
}

// recordMerged marks a merged task done in the records and the live state.
func recordMerged(e *Env, s *store.Store, lt *liveTeam, t *liveTask, hash string) error {
	impl := t.Owners[lt.first()]
	_, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		x := l.task(t.ID)
		x.Stage, x.Merged = stageDone, hash
		if impl != "" {
			_, _ = sendMail(s, l, "lead", impl, fmt.Sprintf(e.t("%s is merged into %s (%s).", "%s 已合并到 %s（%s）。"), t.ID, l.Branch, hash), 0)
		}
		// owners of tasks this one unblocked can start
		for _, o := range l.Tasks {
			if o.Stage == l.first() && hasString(o.Deps, t.ID) && l.depsDone(o) {
				if w := o.Owners[l.first()]; w != "" {
					_ = wake(s, l, w)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	_, _ = runGit(s.Root, "branch", "-d", t.Branch)
	tk, err := s.Task(t.ID)
	if err != nil {
		return nil // a task outside this checkout's records
	}
	for _, c := range append(append([]string{}, t.Commits...), hash) {
		if !hasString(tk.Commits, c) {
			tk.Commits = append(tk.Commits, c)
		}
	}
	tk.Stage = ""
	meta := map[string]string{"team": lt.ID, "merge": hash, "commits": strings.Join(t.Commits, ",")}
	_ = s.EmitMeta("team.merge", t.ID, stageMerge, stageDone, hash, meta)
	return setTaskStatusMeta(s, tk, store.TaskDone, fmt.Sprintf("merged into %s (%s)", lt.Branch, lt.ID), meta)
}

// teamStop ends a member: its agent, its records (imported into the lead's),
// its worktree and branch; its open assignments go back to the lead.
func teamStop(e *Env, s *store.Store, lt *liveTeam, id string, keep bool) error {
	m := lt.member(id)
	if m.running() {
		_ = procStop(m.PID)
	}
	n := importMember(s, m)
	removed := false
	if !keep && m.Worktree != "" {
		if _, err := os.Stat(m.Worktree); err == nil {
			dirty := false
			for _, l := range strings.Split(git(m.Worktree, "status", "--porcelain"), "\n") {
				if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, store.DirName+"/") {
					dirty = true
				}
			}
			if dirty {
				fmt.Fprintf(e.Err, "⚠ %s %s: %s\n", id, e.t("has uncommitted changes, worktree kept", "有未提交改动，保留 worktree"), m.Worktree)
			} else if out, err := runGit(s.Root, "worktree", "remove", "--force", m.Worktree); err != nil {
				fmt.Fprintf(e.Err, "⚠ git worktree remove: %s\n", out)
			} else {
				removed = true
			}
		}
		if removed {
			_, _ = runGit(s.Root, "branch", "-d", m.Branch)
		}
	}
	l, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		mm := l.member(id)
		mm.Status, mm.Task, mm.PID = "stopped", "", 0
		for _, t := range l.Tasks {
			for st, o := range t.Owners {
				if o == id && t.Stage != stageDone {
					delete(t.Owners, st)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	*lt = *l
	_ = s.EmitMeta("team.stop", lt.ID, "", id, fmt.Sprintf("%d records imported", n), map[string]string{"team": lt.ID, "member": id})
	writeTeamRecord(s, lt)
	return nil
}

// importMember copies a member checkout's sessions, events and usage (kept
// in its local/) into the lead's records. Safe to repeat.
func importMember(s *store.Store, m *liveMember) int {
	if m.Worktree == "" {
		return 0
	}
	src := filepath.Join(m.Worktree, store.DirName, "local")
	n := 0
	files, _ := filepath.Glob(filepath.Join(src, "sessions", "active", "*.md"))
	more, _ := filepath.Glob(filepath.Join(src, "sessions", "archive", "*", "*.md"))
	for _, f := range append(files, more...) {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		x := &store.Session{}
		body, err := store.ParseDoc(b, x)
		if err != nil {
			continue
		}
		x.Body = body
		if x.Status != store.SessClosed {
			x.Status = store.SessClosed
			x.FinishedAt = store.NowStr()
			x.Actual = store.FmtMinutes(store.Minutes(x.StartedAt, x.FinishedAt))
			x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "close", "member stopped")
		}
		x.Archived = true
		if old, err := s.Session(x.ID); err == nil && !old.Archived {
			_ = os.Remove(s.SessionPath(old))
		}
		if err := store.WriteDoc(s.SessionPath(x), x, x.Body); err == nil {
			n++
		}
	}
	for _, kind := range []string{"events", "usage"} {
		fs, _ := filepath.Glob(filepath.Join(src, kind, "*.jsonl"))
		dst := s.UsageDir()
		if kind == "events" {
			dst = s.EventsDir()
		}
		for _, f := range fs {
			n += appendNewLines(f, filepath.Join(dst, filepath.Base(f)))
		}
	}
	return n
}

// appendNewLines appends src's lines that dst does not have yet.
func appendNewLines(src, dst string) int {
	have := map[string]bool{}
	if f, err := os.Open(dst); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			have[sc.Text()] = true
		}
		f.Close()
	}
	f, err := os.Open(src)
	if err != nil {
		return 0
	}
	defer f.Close()
	var add []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if l := sc.Text(); strings.TrimSpace(l) != "" && !have[l] {
			have[l] = true
			add = append(add, l)
		}
	}
	if len(add) == 0 {
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return 0
	}
	defer out.Close()
	_, _ = out.WriteString(strings.Join(add, "\n") + "\n")
	return len(add)
}

// teamClose ends the team: members stopped, unmerged tasks back to todo
// (only with --force), the record closed with a summary and the messages, the
// lead's session closed, then a save.
func teamClose(e *Env, s *store.Store, summary string) error {
	lt, err := needLead(e, s)
	if err != nil {
		return err
	}
	leadSync(s)
	if l, err := loadLive(s, lt.ID); err == nil {
		lt = l
	}
	if L := lt.Loop; runnerAlive(L) || (L != nil && L.PID == os.Getpid()) {
		return fmt.Errorf("%s", e.t("the loop's driver is running: `wd2law loop stop` first", "loop 的驱动器正在运行：请先 `wd2law loop stop`"))
	}
	var open []string
	for _, t := range lt.Tasks {
		if t.Stage != stageDone {
			open = append(open, t.ID+" ["+t.Stage+"]")
		}
	}
	if len(open) > 0 && !e.Args.Bool("force") {
		return fmt.Errorf("%s %s; %s", e.t("not merged yet:", "尚未合并："), strings.Join(open, ", "),
			e.t("merge them (`wd2law team merge`), or `wd2law done --force` to close anyway (unmerged tasks go back to todo; their branches stay)",
				"先合并（`wd2law team merge`），或 `wd2law done --force` 强制结束（未合并的任务回到 todo，分支保留）"))
	}
	for _, m := range lt.Members {
		if m.Status != "stopped" {
			if err := teamStop(e, s, lt, m.ID, false); err != nil {
				return err
			}
		}
	}
	for _, t := range lt.Tasks {
		if t.Stage == stageDone {
			continue
		}
		if tk, err := s.Task(t.ID); err == nil {
			tk.Stage = ""
			note := fmt.Sprintf("team %s closed before merging", lt.ID)
			if t.Branch != "" && branchExists(s.Root, t.Branch) {
				note += "; work is on branch " + t.Branch
			}
			if tk.Status == store.TaskDoing || tk.Status == store.TaskReview {
				_ = setTaskStatus(s, tk, store.TaskTodo, note)
			} else {
				_ = s.SaveTask(tk)
			}
		}
	}
	rec, err := s.Team(lt.ID)
	if err != nil {
		return err
	}
	rec.Status = store.TeamClosed
	rec.FinishedAt = store.NowStr()
	rec.Actual = store.FmtMinutes(store.Minutes(rec.StartedAt, rec.FinishedAt))
	var b strings.Builder
	b.WriteString(strings.TrimSpace(rec.Body))
	b.WriteString("\n" + logLine(s, "close", summary))
	if summary != "" {
		b.WriteString("\n\n## Summary\n" + summary)
	}
	b.WriteString("\n\n## Tasks\n")
	for _, t := range lt.Tasks {
		fmt.Fprintf(&b, "- %s [%s] %s", t.ID, t.Stage, t.Title)
		if t.Merged != "" {
			fmt.Fprintf(&b, " · merge %s", t.Merged)
		}
		if t.Rounds > 0 {
			fmt.Fprintf(&b, " · %d rounds", t.Rounds+1)
		}
		b.WriteString("\n")
	}
	if msgs := readMail(s, lt.ID); len(msgs) > 0 {
		b.WriteString("\n## Messages\n")
		for _, m := range msgs {
			fmt.Fprintf(&b, "- %s\n", oneLine(mailLine(m), 300))
		}
	}
	rec.Body = b.String()
	var ms []store.TeamMember
	for _, m := range lt.Members {
		ms = append(ms, store.TeamMember{ID: m.ID, Role: m.Role, Agent: m.Agent, Model: m.Model, Launch: m.Launch,
			Branch: m.Branch, Worktree: m.Worktree, Sessions: m.Sessions, Status: "stopped"})
	}
	rec.Members = ms
	if err := s.SaveTeam(rec); err != nil {
		return err
	}
	_ = s.EmitMeta("team.close", lt.ID, store.TeamRunning, store.TeamClosed, summary, map[string]string{"team": lt.ID})
	if x, err := s.Session(lt.LeadSession); err == nil && !x.Archived {
		if err := closeSession(s, x, summary, true); err != nil {
			return err
		}
	}
	_ = os.RemoveAll(liveDir(s, lt.ID))
	_, _ = runGit(s.Root, "worktree", "prune")
	s.SetTeamCtx("", "")
	writeOverview(s)
	e.printf("team %s %s · %s\n", lt.ID, e.t("closed", "已结束"), rec.Actual)
	flags := map[string][]string{}
	if summary != "" {
		flags["msg"] = []string{summary}
	}
	if v := e.Args.Raw("agent"); len(v) > 0 {
		flags["agent"] = v
	}
	if err := cmdSave(&Env{Out: e.Out, Err: e.Err, Dir: e.Dir, Args: Args{flags: flags}}); err != nil {
		return fmt.Errorf("%s: %w", e.t("team closed, but save failed (run `wd2law save` again)", "团队已结束，但 save 失败（请重新运行 `wd2law save`）"), err)
	}
	return nil
}

// cleanTeams removes the live state of teams whose record is closed, and
// prunes worktrees git no longer has. It returns how many it handled.
func cleanTeams(e *Env, s *store.Store, dry bool) int {
	if s.Member {
		return 0
	}
	n := 0
	for _, id := range liveTeamIDs(s) {
		rec, err := s.Team(id)
		if err != nil || rec.Status != store.TeamClosed {
			continue
		}
		n++
		e.printf("remove live state of closed team %s\n", id)
		if !dry {
			_ = os.RemoveAll(liveDir(s, id))
		}
	}
	if !dry && sharedDir(s) != "" {
		_, _ = runGit(s.Root, "worktree", "prune")
	}
	return n
}

// teamProblems are doctor's team checks.
func teamProblems(e *Env, s *store.Store) (problems, notes []string) {
	for _, id := range liveTeamIDs(s) {
		lt, err := loadLive(s, id)
		if err != nil {
			problems = append(problems, fmt.Sprintf("team %s: %v", id, err))
			continue
		}
		if _, err := os.Stat(lt.LeadRoot); err != nil {
			problems = append(problems, fmt.Sprintf("team %s: lead checkout %s is gone (close it there, or remove %s)", id, lt.LeadRoot, liveDir(s, id)))
		}
		for _, m := range lt.Members {
			if m.Status == "stopped" {
				continue
			}
			if _, err := os.Stat(m.Worktree); err != nil {
				problems = append(problems, fmt.Sprintf("team %s: member %s's worktree %s is gone (`wd2law team stop %s`)", id, m.ID, m.Worktree, m.ID))
			} else if m.Launch == "self" && m.Task != "" && !m.running() {
				notes = append(notes, fmt.Sprintf("team %s: %s has task %s but its agent is not running (`wd2law team wake %s`)", id, m.ID, m.Task, m.ID))
			}
		}
		if lt.Applied < lastAct(lt) {
			notes = append(notes, fmt.Sprintf("team %s: %d member update(s) not yet recorded (run wd2law in the lead's checkout)", id, lastAct(lt)-lt.Applied))
		}
	}
	return problems, notes
}
