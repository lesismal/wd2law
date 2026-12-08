package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// teamJoin makes this checkout a team member's: its session (new or resumed),
// its unread messages and its current task, checked out on the task branch.
func teamJoin(e *Env, s *store.Store, teamID, mid string) error {
	lt, err := loadLive(s, teamID)
	if err != nil {
		return err
	}
	m := lt.member(mid)
	if m == nil {
		return fmt.Errorf("%s %s %s", e.t("team", "团队"), teamID, e.t("has no member "+mid, "没有成员 "+mid))
	}
	if m.Status == "stopped" {
		return fmt.Errorf("%s/%s %s", teamID, mid, e.t("is stopped", "已停止"))
	}
	if !samePath(s.Root, m.Worktree) && !e.Args.Bool("force") {
		return fmt.Errorf("%s %s %s %s", mid, e.t("works in", "的工作目录是"), m.Worktree, e.t("(run this there, or --force)", "（请在那里运行，或加 --force）"))
	}
	if cur := s.CurrentSession(); cur != "" {
		if x, err := s.Session(cur); err == nil && x.Member != mid {
			return fmt.Errorf("%s %s %s", e.t("current session", "当前 session"), cur, e.t("is not this member's: pause or close it first", "不属于这个成员：先 pause 或 close"))
		}
	}
	s.SetTeamCtx(teamID, mid)
	x, fresh, err := memberSession(e, s, lt, m)
	if err != nil {
		return err
	}
	lt, err = updateLive(s, teamID, func(l *liveTeam) error {
		mm := l.member(mid)
		mm.Session = x.ID
		if !hasString(mm.Sessions, x.ID) {
			mm.Sessions = append(mm.Sessions, x.ID)
		}
		if mm.Status == "new" || mm.Status == "queued" || mm.Status == "idle" {
			mm.Status = "active"
		}
		if fresh {
			l.act(mm, "join", "", "", x.ID, "")
		} else {
			mm.Beat = store.NowStr()
		}
		return nil
	})
	if err != nil {
		return err
	}
	m = lt.member(mid)
	verb := e.t("joined", "已加入")
	if !fresh {
		verb = e.t("continues in", "继续")
	}
	e.printf("%s %s %s/%s (%s) · session %s · %s\n", e.t("member", "成员"), verb, teamID, mid, m.Role, x.ID, oneLine(lt.Goal, 60))
	printUnread(e, s, lt, mid)
	return memberNext(e, s, lt, mid, false)
}

// memberSession resumes the member's session in this checkout or starts one.
func memberSession(e *Env, s *store.Store, lt *liveTeam, m *liveMember) (*store.Session, bool, error) {
	if m.Session != "" {
		if x, err := s.Session(m.Session); err == nil && !x.Archived && x.Status != store.SessClosed {
			if x.Status != store.SessOpen {
				x.Status = store.SessOpen
				x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "resume", "")
				if err := s.SaveSession(x); err != nil {
					return nil, false, err
				}
				_ = s.Emit("session.resume", x.ID, store.SessPaused, store.SessOpen, "")
			}
			s.SetCurrentSession(x.ID)
			return x, false, nil
		}
	}
	unlock, err := lockShared(s)
	if err != nil {
		return nil, false, err
	}
	x := &store.Session{Meta: s.NewMeta(newSessionID(s), "", store.SessOpen), Actor: s.Who.Actor(), Branch: s.Who.Branch,
		Team: lt.ID, Role: m.Role, Member: m.ID}
	unlock()
	x.Owner = s.MemberID()
	x.StartedAt = x.CreatedAt
	x.StartCommit = headShort(s.Root)
	x.Intent = fmt.Sprintf("%s/%s (%s): %s", lt.ID, m.ID, m.Role, lt.Goal)
	x.Title = x.Intent
	x.Body = "## Log\n" + logLine(s, "start", x.Intent)
	if err := s.SaveSession(x); err != nil {
		return nil, false, err
	}
	s.SetCurrentSession(x.ID)
	_ = s.Emit("session.start", x.ID, "", store.SessOpen, x.Intent)
	return x, true, nil
}

func printUnread(e *Env, s *store.Store, lt *liveTeam, me string) {
	un := unread(lt, readMail(s, lt.ID), me)
	if len(un) == 0 {
		return
	}
	e.printf("%s (%d):\n", e.t("unread messages", "未读消息"), len(un))
	for i, m := range un {
		if i == 5 {
			e.printf("  … `wd2law team inbox`\n")
			return
		}
		e.printf("  %s\n", oneLine(mailLine(m), 300))
	}
	e.printf("  (%s)\n", e.t("`wd2law team inbox` marks them read", "`wd2law team inbox` 标记为已读"))
}

// memberNext gives the member its current task, or picks its next one, and
// checks out the task's branch. free also takes ready tasks no one owns.
func memberNext(e *Env, s *store.Store, lt *liveTeam, mid string, free bool) error {
	var chosen string
	fresh := false
	lt, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		m := l.member(mid)
		t := firstAssignment(l, m, free || l.Auto)
		if t == nil {
			m.Task, m.Status = "", "idle"
			return nil
		}
		chosen = t.ID
		fresh = m.Task != t.ID
		t.setOwner(m.Role, m.ID)
		m.Task, m.Status = t.ID, "active"
		if t.Branch == "" {
			t.Branch = "team/" + l.ID + "/" + t.ID
		}
		return nil
	})
	if err != nil {
		return err
	}
	if chosen == "" {
		if oneTurn(s, lt) {
			e.printf("%s\n", e.t("no task for you now: stop; the loop starts you again when there is one.", "现在没有分派给你的任务：结束即可；有任务时 loop 会再次启动你。"))
			return nil
		}
		e.printf("%s\n", e.t("no task for you now: wait for one with `wd2law team inbox --wait 10m`; if nothing comes, stop.",
			"现在没有分派给你的任务：用 `wd2law team inbox --wait 10m` 等待；仍然没有就结束。"))
		return nil
	}
	t, m := lt.task(chosen), lt.member(mid)
	if err := checkoutTask(e, s, lt, t); err != nil {
		return err
	}
	if fresh {
		_, err = updateLive(s, lt.ID, func(l *liveTeam) error {
			l.act(l.member(mid), "pickup", chosen, "", l.task(chosen).Stage, "")
			return nil
		})
		if err != nil {
			return err
		}
		if x, err := s.Session(s.CurrentSession()); err == nil {
			if !hasString(x.Tasks, chosen) {
				x.Tasks = append(x.Tasks, chosen)
			}
			x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "pickup", chosen+" ("+t.Stage+")")
			_ = s.SaveSession(x)
			claimShared(s, x, chosen)
		}
	}
	printAssignment(e, s, lt, m, t)
	return nil
}

// checkoutTask puts the task's branch in the member's worktree, creating it
// from the integration branch the first time.
func checkoutTask(e *Env, s *store.Store, lt *liveTeam, t *liveTask) error {
	if !branchExists(s.Root, t.Branch) {
		if out, err := runGit(s.Root, "branch", t.Branch, lt.Branch); err != nil {
			return fmt.Errorf("git branch %s: %s", t.Branch, out)
		}
	}
	if currentBranch(s.Root) == t.Branch {
		return nil
	}
	if gitStatusShort(s.Root) != "" {
		return fmt.Errorf("%s %s", e.t("uncommitted changes here: commit or stash them before switching to", "这里有未提交改动：切换前请先提交或 stash，目标分支："), t.Branch)
	}
	if out, err := runGit(s.Root, "checkout", t.Branch); err != nil {
		return fmt.Errorf("git checkout %s: %s", t.Branch, out)
	}
	return nil
}

func printAssignment(e *Env, s *store.Store, lt *liveTeam, m *liveMember, t *liveTask) {
	e.printf("task %s [%s] %s · %s %s", t.ID, t.Stage, t.Title, e.t("branch", "分支"), t.Branch)
	if t.Rounds > 0 {
		e.printf(e.t(" · round %d", " · 第 %d 轮"), t.Rounds+1)
	}
	e.printf("\n")
	for i, a := range t.Accept {
		e.printf("   %d. %s\n", i+1, a)
	}
	if len(t.Deps) > 0 {
		e.printf("   deps: %s\n", strings.Join(t.Deps, ","))
	}
	if len(t.Notes) > 0 {
		e.printf("   %s\n", e.t("notes:", "备注："))
		for _, n := range t.Notes {
			e.printf("   - %s\n", oneLine(n, 300))
		}
	}
	if t.Stage == lt.first() {
		e.printf("%s\n", e.t("when this stage is done: commit, then `wd2law done \"summary\" --check all`",
			"本阶段完成后：先提交，再 `wd2law done \"总结\" --check all`"))
	} else {
		e.printf(e.t("review the work: `git diff %s...HEAD`; pass: `wd2law done \"summary\"`; send back: `wd2law team review %s --changes \"what to fix\"`\n",
			"查看改动：`git diff %s...HEAD`；通过：`wd2law done \"总结\"`；退回：`wd2law team review %s --changes \"需要修改什么\"`\n"), lt.Branch, t.ID)
	}
}

// claimShared claims a task for a member session in the shared claims only
// (the member's checkout may not even have the task file).
func claimShared(s *store.Store, x *store.Session, id string) {
	if unlock, err := lockShared(s); err == nil {
		defer unlock()
	}
	shared := loadSharedClaims(s)
	shared[id] = store.Claim{By: s.MemberID(), Actor: s.Who.Actor(), Branch: s.Who.Branch, Session: x.ID, At: store.NowStr()}
	saveSharedClaims(s, shared)
}

// memberSubmit is `wd2law done` in a member's checkout: this stage of the
// current task is done. It verifies, hands the task to the next stage (the
// lead merges after the last) and moves on to the member's next task.
func memberSubmit(e *Env, s *store.Store) error {
	lt, m, err := needMember(e, s)
	if err != nil {
		return err
	}
	a := e.Args
	_, text := splitText(a.Pos)
	summary := a.Str("msg")
	if summary == "" {
		summary = text
	}
	if m.Task == "" {
		return fmt.Errorf("%s", e.t("no current task: `wd2law team next`", "没有当前任务：`wd2law team next`"))
	}
	t := lt.task(m.Task)
	if t == nil || t.Stage != m.Role {
		return fmt.Errorf("%s %s", m.Task, e.t("is no longer at your stage: `wd2law team next`", "已不在你的阶段：`wd2law team next`"))
	}
	if t.Stage != lt.first() && m.Role == "review" {
		return reviewVerdict(e, s, t.ID, true, summary)
	}
	if currentBranch(s.Root) != t.Branch {
		return fmt.Errorf("%s %s", e.t("switch back to the task branch first:", "请先切回任务分支："), t.Branch)
	}
	if gitStatusShort(s.Root) != "" {
		return fmt.Errorf("%s", e.t("uncommitted changes: commit your work on the task branch (or discard what does not belong), then retry",
			"有未提交改动：先在任务分支上提交工作（或丢弃无关改动），再重试"))
	}
	if out := git(s.Root, "diff", "--name-only", lt.Branch+"...HEAD", "--", store.DirName); out != "" {
		return fmt.Errorf("%s:\n%s\n%s", e.t("the task branch changes .wd2law/ (the lead writes it)", "任务分支改动了 .wd2law/（它由主管写入）"), out,
			e.t("undo those changes in a new commit, then retry", "请用一个新提交撤销这些改动，再重试"))
	}
	ahead, _ := strconv.Atoi(git(s.Root, "rev-list", "--count", lt.Branch+"..HEAD"))
	if t.Stage == lt.first() && ahead == 0 {
		return fmt.Errorf("%s %s", e.t("nothing committed on", "尚未提交任何内容："), t.Branch)
	}
	skip := a.Bool("no-verify")
	reason := strings.TrimSpace(a.Str("reason"))
	if skip && reason == "" {
		return badUsage("--no-verify needs --reason \"why\"")
	}
	if t.Stage == lt.first() && len(t.Accept) > 0 {
		got, err := parseCheck(a.List("check"), len(t.Accept))
		if err != nil {
			return err
		}
		var miss []string
		for i, it := range t.Accept {
			if !got[i+1] {
				miss = append(miss, fmt.Sprintf("  %d. %s", i+1, it))
			}
		}
		if len(miss) > 0 {
			return fmt.Errorf("%s\n%s", e.t("confirm the acceptance criteria with --check all (or their numbers) once they hold; not confirmed:",
				"验收标准成立后用 --check all（或编号）确认；未确认："), strings.Join(miss, "\n"))
		}
	}
	if verifyOn(s) && !skip {
		r := runVerify(s)
		if r.Failed != "" {
			fmt.Fprintf(e.Err, "%s\n", r.Output)
			return fmt.Errorf("verify failed: %s (`%s`); %s", r.Failed, r.Command, e.t("fix it and retry", "修复后重试"))
		}
		if len(r.Steps) > 0 {
			e.printf("verify: %s (%s)\n", strings.Join(r.Steps, " · "), r.Duration.Round(100*time.Millisecond))
		}
	} else if skip {
		summary = strings.TrimSpace(summary + " (verify skipped: " + reason + ")")
	}
	var commits []string
	for _, l := range strings.Split(git(s.Root, "rev-list", "--reverse", "--no-merges", "--abbrev-commit", "--abbrev=10", lt.Branch+"..HEAD"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			commits = append(commits, l)
		}
	}
	if out, err := runGit(s.Root, "checkout", "-B", m.Branch, lt.Branch); err != nil {
		return fmt.Errorf("git checkout %s: %s", m.Branch, out)
	}
	return handOn(e, s, lt, m.ID, t.ID, "submit", summary, commits)
}

// handOn moves a task to its next stage, tells whoever takes it, records it in
// the member's session and picks the member's next task.
func handOn(e *Env, s *store.Store, lt *liveTeam, mid, id, kind, note string, commits []string) error {
	var from, to, owner, werr string
	lt, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		t, m := l.task(id), l.member(mid)
		from = t.Stage
		to = l.nextStage(from)
		for _, c := range commits {
			if !hasString(t.Commits, c) {
				t.Commits = append(t.Commits, c)
			}
		}
		t.note(mid+" ("+from+")", note)
		t.Stage = to
		if m != nil && m.Task == id {
			m.Task, m.Status = "", "idle"
		}
		l.act(m, kind, id, from, to, note)
		who := mid
		if m == nil {
			who = "lead"
		}
		switch {
		case to == stageMerge:
			t.Queued = store.NowStr()
			if who != "lead" {
				_, _ = sendMail(s, l, who, "lead", fmt.Sprintf(e.t("%s %s passed every stage, ready to merge: `wd2law team merge`", "%s %s 已通过所有阶段，可以合并：`wd2law team merge`"), id, t.Title), 0)
			}
		default:
			owner = l.ownerFor(t, to)
			t.setOwner(to, owner)
			if owner == "" {
				_, _ = sendMail(s, l, who, "lead", fmt.Sprintf(e.t("%s is ready for %s, but no member has that role: `wd2law team add %s` or `wd2law team assign %s <member> --stage %s`",
					"%s 已可进入 %s，但没有这个角色的成员：`wd2law team add %s` 或 `wd2law team assign %s <成员> --stage %s`"), id, to, to, id, to), 0)
			} else {
				_, _ = sendMail(s, l, who, owner, fmt.Sprintf(e.t("%s %s is ready for %s (from %s): %s · run `wd2law team next`", "%s %s 已可进入 %s（来自 %s）：%s · 运行 `wd2law team next`"), id, t.Title, to, who, note), 0)
				werr = wake(s, l, owner)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	dest := to
	if owner != "" {
		dest += " (" + owner + ")"
	}
	e.printf("→ %s %s → %s\n", id, from, dest)
	if werr != "" {
		fmt.Fprintf(e.Err, "⚠ %s\n", werr)
	}
	if lt.member(mid) == nil {
		return nil // the lead approved it
	}
	if x, err := s.Session(s.CurrentSession()); err == nil {
		x.Last = fmt.Sprintf("%s %s→%s: %s", id, from, to, note)
		x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, kind, id+" "+from+"→"+to+" "+note)
		syncSessionCommits(s, x)
		_ = s.SaveSession(x)
		_ = s.Emit("session.checkpoint", x.ID, "", "", x.Last)
		releaseClaims(s, x.ID, []string{id})
	}
	return turnEnd(e, s, lt, mid)
}

// turnEnd follows a member's finished stage: its next task, or, in a loop's
// team, the end of this agent process (the loop starts the next one).
func turnEnd(e *Env, s *store.Store, lt *liveTeam, mid string) error {
	if oneTurn(s, lt) {
		e.printf("%s\n", e.t("this turn is done: stop now; the loop starts your next one", "本轮已完成：现在结束；loop 会启动你的下一轮"))
		return nil
	}
	return memberNext(e, s, lt, mid, false)
}

// reviewVerdict passes a task's current (later) stage or sends it back to the first.
func reviewVerdict(e *Env, s *store.Store, id string, approve bool, why string) error {
	lt, me := teamOf(s)
	if lt == nil {
		return fmt.Errorf("%s", e.t("not in a team here", "这里不在团队中"))
	}
	t := lt.task(id)
	if t == nil {
		return fmt.Errorf("%s %s", id, e.t("is not in the team", "不在团队中"))
	}
	if t.Stage == lt.first() || t.Stage == stageMerge || t.Stage == stageDone {
		return fmt.Errorf("%s [%s]: %s", id, t.Stage, e.t("only a later stage can pass or send back a task", "只有后续阶段才能通过或退回任务"))
	}
	if me != "lead" {
		m := lt.member(me)
		if m == nil || m.Role != t.Stage || t.Owners[t.Stage] != me {
			return fmt.Errorf("%s %s [%s]", id, e.t("is not at your stage:", "不在你的阶段："), t.Stage)
		}
		if currentBranch(s.Root) == t.Branch {
			if gitStatusShort(s.Root) != "" {
				return fmt.Errorf("%s", e.t("uncommitted changes: commit them (or discard them) first", "有未提交改动：请先提交（或丢弃）"))
			}
			if out, err := runGit(s.Root, "checkout", "-B", m.Branch, lt.Branch); err != nil {
				return fmt.Errorf("git checkout %s: %s", m.Branch, out)
			}
		}
	}
	mid := me
	if me == "lead" {
		mid = ""
	}
	var commits []string
	if br := t.Branch; br != "" && branchExists(s.Root, br) {
		for _, l := range strings.Split(git(s.Root, "rev-list", "--reverse", "--no-merges", "--abbrev-commit", "--abbrev=10", lt.Branch+".."+br), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				commits = append(commits, l)
			}
		}
	}
	if approve {
		if mid == "" {
			if err := handOn(e, s, lt, "lead", id, "approve", why, commits); err != nil {
				return err
			}
			leadSync(s)
			return nil
		}
		return handOn(e, s, lt, mid, id, "approve", why, commits)
	}
	if strings.TrimSpace(why) == "" {
		return badUsage("--changes needs the reason: what to fix")
	}
	who := me
	from := t.Stage
	owner, werr := "", ""
	lt, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		t := l.task(id)
		sendBack(s, l, t, who, why)
		owner = t.Owners[l.first()]
		if m := l.member(mid); m != nil && m.Task == id {
			m.Task, m.Status = "", "idle"
		}
		l.act(l.member(mid), "changes", id, from, l.first(), why)
		if owner != "" {
			werr = wake(s, l, owner)
		}
		return nil
	})
	if err != nil {
		return err
	}
	e.printf("← %s %s → %s (%s)\n", id, from, lt.first(), owner)
	if werr != "" {
		fmt.Fprintf(e.Err, "⚠ %s\n", werr)
	}
	if mid == "" {
		leadSync(s)
		return nil
	}
	if x, err := s.Session(s.CurrentSession()); err == nil {
		x.Last = fmt.Sprintf("%s %s: %s", id, e.t("sent back", "退回"), why)
		x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "changes", id+" "+why)
		_ = s.SaveSession(x)
		releaseClaims(s, x.ID, []string{id})
	}
	return turnEnd(e, s, lt, mid)
}

// sendBack returns a task to the first stage and tells its implementer; call inside updateLive.
func sendBack(s *store.Store, l *liveTeam, t *liveTask, who, why string) {
	from := t.Stage
	t.Stage = l.first()
	t.Rounds++
	t.Queued = ""
	t.note(who+" ("+from+")", why)
	owner := l.ownerFor(t, l.first())
	t.setOwner(l.first(), owner)
	to := owner
	if to == "" {
		to = "lead"
	}
	if to != who {
		_, _ = sendMail(s, l, who, to, fmt.Sprintf("%s %s ← %s: %s · `wd2law team next`", t.ID, t.Title, from, why), 0)
	}
}

// memberContext is `wd2law` in a member's checkout.
func memberContext(e *Env, s *store.Store) error {
	lt, m, err := needMember(e, s)
	if err != nil {
		return err
	}
	e.printf("%s/%s (%s) · %s · session %s · %s\n", lt.ID, m.ID, m.Role, oneLine(lt.Goal, 60), s.CurrentSession(), currentBranch(s.Root))
	if m.Status == "stopped" {
		e.printf("%s\n", e.t("this member is stopped by the lead: stop working here", "主管已停止这个成员：不要再在这里工作"))
		return nil
	}
	printUnread(e, s, lt, m.ID)
	if t := firstAssignment(lt, m, lt.Auto); t != nil {
		if m.Task == t.ID {
			printAssignment(e, s, lt, m, t)
		} else {
			e.printf("%s %s %s: `wd2law team next`\n", e.t("next:", "下一个："), t.ID, t.Title)
		}
	} else {
		e.printf("%s\n", e.t("no task for you now: `wd2law team inbox --wait 10m`", "现在没有你的任务：`wd2law team inbox --wait 10m`"))
	}
	if x, err := s.Session(s.CurrentSession()); err == nil && x.Last != "" {
		e.printf("last: %s\n", oneLine(x.Last, 160))
	}
	return nil
}

// memberNoted passes a member's note on to the team: its progress and, with --to, a message.
func memberNoted(e *Env, s *store.Store, msg, to string) {
	lt, me := teamOf(s)
	if lt == nil {
		return
	}
	if me == "lead" {
		if to != "" {
			_, _ = updateLive(s, lt.ID, func(l *liveTeam) error {
				_, err := sendMail(s, l, "lead", to, msg, 0)
				return err
			})
		}
		return
	}
	_, _ = updateLive(s, lt.ID, func(l *liveTeam) error {
		m := l.member(me)
		if m == nil {
			return nil
		}
		m.Last = msg
		l.act(m, "note", m.Task, "", "", msg)
		if to != "" {
			_, _ = sendMail(s, l, me, to, msg, 0)
			_ = wake(s, l, to)
		}
		return nil
	})
}

// envTeam is the team and member wd2law launched this agent as.
func envTeam() (string, string) {
	return strings.ToUpper(os.Getenv("WD2LAW_TEAM")), os.Getenv("WD2LAW_MEMBER")
}
