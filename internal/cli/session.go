package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("session", "start [<task>...] [-m intent] [--steal] | checkpoint -m \"progress\" [--next a;b] [--blocker T] | resume <id> | pause | close [-m summary] | list [--archived] | show [<id>]", cmdSession)
	reg("done", "[<task>] [\"summary\"] [--check 1,2|all] [--no-verify --reason T] [--keep]   verify, finish task, close + archive session, save the handoff (wd2law save), print cleanup list", cmdDone)
	reg("save", "[\"note\"] [--all] [--proj] [--proj-all] [--push] [--no-commit]   write handoff.md and commit .wd2law/; --all: commit every change in the repo too; --proj: add the whole project's progress; --proj-all: --proj in every project registered on this machine", cmdSave)
	reg("clean", "[--days 14] [--dry-run]   archive stale sessions, prune local state", cmdClean)
}

func splitNext(vs []string) []string {
	var out []string
	for _, v := range vs {
		for _, p := range strings.Split(v, ";") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func (e *Env) currentSession(s *store.Store, id string) (*store.Session, error) {
	if id == "" {
		id = s.CurrentSession()
	}
	if id == "" {
		return nil, fmt.Errorf("%s", e.t("no current session in this checkout (see `wd2law context`)", "当前工作目录没有进行中的 session（见 `wd2law context`）"))
	}
	return s.Session(id)
}

func logLine(s *store.Store, kind, msg string) string {
	return fmt.Sprintf("- %s %s %s/%s: %s", store.Now().Format("01-02 15:04"), kind, s.MemberID(), s.Who.Actor(), strings.TrimSpace(msg))
}

func cmdSession(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	switch e.pos(0) {
	case "start":
		if s.Member {
			return fmt.Errorf("%s", e.t("this checkout is a team member: `wd2law team next` takes your next task", "这个工作目录是团队成员：用 `wd2law team next` 领取下一个任务"))
		}
		if cur := s.CurrentSession(); cur != "" && !a.Bool("force") {
			return fmt.Errorf("%s %s", e.t("current session still open:", "当前 session 仍未结束："), cur+e.t(" (close it, or --force)", "（先 close，或加 --force）"))
		}
		// checking the claims and claiming must not interleave with another worktree's start
		lk, err := lockShared(s)
		if err != nil {
			return err
		}
		unlock := sync.OnceFunc(lk)
		defer unlock()
		var tasks []*store.Task
		shared := loadSharedClaims(s)
		var stolen []*store.Claim
		for _, id := range e.Args.Pos[1:] {
			t, err := s.Task(id)
			if err != nil {
				return err
			}
			if c := othersClaim(s, t, shared); c != nil {
				if !a.Bool("steal") {
					return fmt.Errorf("%s %s %s %s", t.ID, e.t("is claimed by", "已被认领："), claimDesc(c),
						e.t("(pick another task, or --steal to take it over)", "（换一个任务，或加 --steal 接手）"))
				}
				cc := *c
				cc.Task = t.ID
				stolen = append(stolen, &cc)
			}
			tasks = append(tasks, t)
		}
		if len(tasks) == 0 && !a.Has("msg") {
			if t := nextTask(s); t != nil {
				tasks = append(tasks, t)
			}
		}
		intent := a.Str("msg")
		x := &store.Session{Meta: s.NewMeta(newSessionID(s), "", store.SessOpen),
			Actor: s.Who.Actor(), Branch: s.Who.Branch}
		x.Owner = s.MemberID()
		s.AgentID()
		x.StartedAt = x.CreatedAt
		x.StartCommit = headShort(s.Root)
		var warn []string
		for _, t := range tasks {
			x.Tasks = append(x.Tasks, t.ID)
			if intent == "" {
				intent = t.Title
			}
			st := map[string]string{}
			for _, d := range t.Deps {
				if dt, err := s.Task(d); err == nil {
					st[d] = dt.Status
				}
				if st[d] != store.TaskDone && st[d] != store.TaskDropped {
					warn = append(warn, fmt.Sprintf("%s waits on %s [%s]", t.ID, d, st[d]))
				}
			}
			if t.Status == store.TaskTodo || t.Status == store.TaskBlocked {
				if err := setTaskStatus(s, t, store.TaskDoing, "session "+x.ID); err != nil {
					return err
				}
			}
		}
		x.Intent, x.Title = intent, intent
		x.Body = "## Log\n" + logLine(s, "start", intent)
		if err := s.SaveSession(x); err != nil {
			return err
		}
		s.SetCurrentSession(x.ID)
		claimTasks(s, x, x.Tasks)
		unlock()
		for _, c := range stolen {
			_ = s.EmitMeta("task.claim", c.Task, c.By, s.MemberID(), "taken over from "+claimDesc(c), map[string]string{"from_session": c.Session, "session": x.ID})
			e.printf("⚠ %s %s %s\n", c.Task, e.t("taken over from", "已从此处接手："), claimDesc(c))
		}
		_ = s.Emit("session.start", x.ID, "", store.SessOpen, strings.Join(x.Tasks, ","))
		writeOverview(s)
		e.printf("session %s · %s · %s\n", x.ID, strings.Join(x.Tasks, ","), intent)
		for _, t := range tasks {
			printTaskBrief(e, t)
		}
		for _, w := range warn {
			e.printf("⚠ %s\n", w)
		}
		if out := gitStatusShort(s.Root); out != "" {
			e.printf("⚠ %s %d\n", e.t("uncommitted changes in working tree:", "工作区有未提交改动："), strings.Count(out, "\n")+1)
		}
	case "checkpoint", "cp":
		x, err := e.currentSession(s, a.Str("id"))
		if err != nil {
			return err
		}
		autoSync(s)
		msg := a.Str("msg")
		if msg == "" {
			return badUsage("checkpoint needs -m \"progress\"")
		}
		x.Last = msg
		if a.Has("next") {
			x.Next = splitNext(a.Raw("next"))
		}
		if a.Has("blocker") {
			x.Blockers = splitNext(a.Raw("blocker"))
		}
		x.Status = store.SessOpen
		syncSessionCommits(s, x)
		claimTasks(s, x, x.Tasks) // keeps the claims fresh
		x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "checkpoint", msg)
		if err := s.SaveSession(x); err != nil {
			return err
		}
		_ = s.Emit("session.checkpoint", x.ID, "", "", msg)
		e.printf("checkpoint %s · %s\n", x.ID, oneLine(msg, 80))
		budgetNotes(e, s, x.Tasks)
	case "resume":
		x, err := s.Session(e.pos(1))
		if err != nil {
			return err
		}
		if x.Archived {
			return fmt.Errorf("session %s is archived", x.ID)
		}
		from := x.Status
		x.Status = store.SessOpen
		x.Branch = s.Who.Branch
		x.Actor = s.Who.Actor()
		if x.StartCommit == "" {
			x.StartCommit = headShort(s.Root)
		}
		x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "resume", strings.TrimSpace(onBranch(s.Who.Branch)))
		if err := s.SaveSession(x); err != nil {
			return err
		}
		s.SetCurrentSession(x.ID)
		shared := loadSharedClaims(s)
		for _, id := range x.Tasks {
			if t, err := s.Task(id); err == nil {
				if c := othersClaim(s, t, shared); c != nil && c.Session != x.ID {
					e.printf("⚠ %s %s %s\n", t.ID, e.t("is now claimed by", "现已被认领："), claimDesc(c))
				}
			}
		}
		claimTasks(s, x, x.Tasks)
		_ = s.Emit("session.resume", x.ID, from, store.SessOpen, "")
		e.printf("session %s resumed · %s\n", x.ID, x.Intent)
		if x.Last != "" {
			e.printf("last: %s\n", x.Last)
		}
		if len(x.Next) > 0 {
			e.printf("next: %s\n", strings.Join(x.Next, "; "))
		}
	case "pause":
		x, err := e.currentSession(s, a.Str("id"))
		if err != nil {
			return err
		}
		x.Status = store.SessPaused
		if m := a.Str("msg"); m != "" {
			x.Last = m
			x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "pause", m)
		}
		if err := s.SaveSession(x); err != nil {
			return err
		}
		s.SetCurrentSession("")
		_ = s.Emit("session.status", x.ID, store.SessOpen, store.SessPaused, a.Str("msg"))
		e.printf("session %s paused\n", x.ID)
	case "close":
		x, err := e.currentSession(s, e.pos(1))
		if err != nil {
			return err
		}
		if err := closeSession(s, x, a.Str("msg"), !a.Bool("keep")); err != nil {
			return err
		}
		writeOverview(s)
		e.printf("session %s closed · %s\n", x.ID, store.FmtMinutes(store.Minutes(x.StartedAt, x.FinishedAt)))
	case "list", "":
		xs, err := s.Sessions(a.Bool("archived"))
		if err != nil {
			return err
		}
		if a.Bool("json") {
			return e.jsonOut(xs)
		}
		cur := s.CurrentSession()
		for _, x := range xs {
			mark := " "
			if x.ID == cur {
				mark = "*"
			}
			e.printf("%s%s [%s] @%s %s%s · %s · %s\n", mark, x.ID, x.Status, x.Owner, x.Actor, onBranch(x.Branch), strings.Join(x.Tasks, ","), oneLine(x.Intent, 60))
		}
	case "show":
		x, err := e.currentSession(s, e.pos(1))
		if err != nil {
			return err
		}
		if a.Bool("json") {
			return e.jsonOut(x)
		}
		e.printf("%s [%s] @%s %s%s · since %s\nintent: %s\ntasks: %s\n", x.ID, x.Status, x.Owner, x.Actor, onBranch(x.Branch),
			short(x.StartedAt), x.Intent, strings.Join(x.Tasks, ","))
		if len(x.Commits) > 0 {
			e.printf("commits: %s\n", strings.Join(x.Commits, ","))
		}
		if x.Last != "" {
			e.printf("last: %s\n", x.Last)
		}
		if len(x.Next) > 0 {
			e.printf("next: %s\n", strings.Join(x.Next, "; "))
		}
		if len(x.Blockers) > 0 {
			e.printf("blockers: %s\n", strings.Join(x.Blockers, "; "))
		}
		if a.Bool("all") {
			e.printf("%s\n", x.Body)
		}
	default:
		return badUsage("unknown session action %q", e.pos(0))
	}
	return nil
}

func closeSession(s *store.Store, x *store.Session, summary string, archive bool) error {
	autoSync(s) // count usage while the session is still open
	syncSessionCommits(s, x)
	from := x.Status
	x.Status = store.SessClosed
	x.FinishedAt = store.NowStr()
	x.Actual = store.FmtMinutes(store.Minutes(x.StartedAt, x.FinishedAt))
	if summary != "" {
		x.Last = summary
	}
	x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "close", summary)
	if summary != "" {
		x.Body += "\n\n## Summary\n" + summary
	}
	if err := s.SaveSession(x); err != nil {
		return err
	}
	releaseClaims(s, x.ID, x.Tasks)
	_ = s.Emit("session.close", x.ID, from, store.SessClosed, summary)
	if s.CurrentSession() == x.ID {
		s.SetCurrentSession("")
	}
	if archive {
		return s.ArchiveSession(x)
	}
	return nil
}

func cmdDone(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	if _, me := teamOf(s); me == "lead" {
		_, text := splitText(e.Args.Pos)
		if v := e.Args.Str("msg"); v != "" {
			text = v
		}
		return teamClose(e, s, text)
	} else if me != "" {
		return memberSubmit(e, s)
	}
	posIDs, text := splitText(e.Args.Pos)
	if text != "" {
		e.Args.set("msg", text)
	}
	a := e.Args
	x, _ := e.currentSession(s, "")
	var ids []string
	if len(posIDs) > 0 {
		ids = upper(posIDs)
	} else if x != nil {
		ids = x.Tasks
	}
	if len(ids) == 0 && x == nil {
		return fmt.Errorf("%s", e.t("nothing to finish: give a task id or start a session", "没有可完成的对象：请指定任务或先开始 session"))
	}
	summary := a.Str("msg")
	skip := a.Bool("no-verify")
	reason := strings.TrimSpace(a.Str("reason"))
	if skip && reason == "" {
		return badUsage("--no-verify needs --reason \"why\"")
	}
	var open []*store.Task
	for _, id := range ids {
		t, err := s.Task(id)
		if err != nil {
			return err
		}
		if t.Status == store.TaskDone {
			e.printf("%s %s\n", t.ID, e.t("already done", "已是完成状态"))
			continue
		}
		open = append(open, t)
	}
	gate := verifyOn(s) && !skip && len(open) > 0
	if gate && len(open) > 1 && a.Has("check") && !strings.EqualFold(strings.Join(a.List("check"), ","), "all") {
		return badUsage("several tasks: --check takes only \"all\"; finish them one by one to check single items")
	}
	meta := map[string]string{}
	if gate {
		r := runVerify(s)
		for k, v := range r.meta() {
			meta[k] = v
		}
		var openIDs []string
		for _, t := range open {
			openIDs = append(openIDs, t.ID)
		}
		if r.Failed != "" {
			_ = s.EmitMeta("verify", strings.Join(openIDs, ","), "", "fail", r.Command, meta)
			fmt.Fprintf(e.Err, "%s\n", r.Output)
			return fmt.Errorf("verify failed: %s (`%s`); %s", r.Failed, r.Command,
				e.t("tasks stay open: fix it, or `wd2law done --no-verify --reason \"...\"`", "任务保持未完成：修复后重试，或 `wd2law done --no-verify --reason \"...\"`"))
		}
		if len(r.Steps) > 0 {
			e.printf("verify: %s (%s)\n", strings.Join(r.Steps, " · "), r.Duration.Round(100*time.Millisecond))
		} else {
			e.printf("verify: %s\n", e.t("no build/test conventions set", "未设置 build/test 约定"))
		}
	} else if skip {
		meta["verify"], meta["verify_reason"] = "skipped", reason
		e.printf("%s %s\n", e.t("verify skipped:", "已跳过验证："), reason)
	}
	for _, t := range open {
		to := store.TaskDone
		m := map[string]string{}
		for k, v := range meta {
			m[k] = v
		}
		if items := acceptItems(t); gate && len(items) > 0 {
			got, err := parseCheck(a.List("check"), len(items))
			if err != nil {
				return err
			}
			var checked []string
			var miss []int
			for i := range items {
				if got[i+1] {
					checked = append(checked, strconv.Itoa(i+1))
				} else {
					miss = append(miss, i+1)
				}
			}
			m["checked"] = strings.Join(checked, ",")
			if len(miss) > 0 {
				to = store.TaskReview
				e.printf("%s %s:\n", t.ID, e.t("acceptance not confirmed (give --check N,... or all once met)", "验收标准未确认（满足后用 --check N,... 或 all）"))
				for _, k := range miss {
					e.printf("  %d. %s\n", k, items[k-1])
				}
			}
		}
		if summary != "" {
			t.Body = strings.TrimSpace(t.Body) + fmt.Sprintf("\n\n- %s %s: %s", store.Now().Format("2006-01-02 15:04"), s.MemberID(), summary)
		}
		note := summary
		if skip {
			note = strings.TrimSpace(summary + " (verify skipped: " + reason + ")")
		}
		if len(m) == 0 {
			m = nil
		}
		if err := setTaskStatusMeta(s, t, to, note, m); err != nil {
			return err
		}
		if to == store.TaskDone {
			e.printf("✓ %s %s · %s\n", t.ID, t.Title, t.Actual)
		} else {
			e.printf("→ %s [%s] %s\n", t.ID, to, t.Title)
		}
	}
	// close the session when all its tasks are finished
	if x != nil {
		open := 0
		for _, id := range x.Tasks {
			if t, err := s.Task(id); err == nil && t.Status != store.TaskDone && t.Status != store.TaskDropped {
				open++
			}
		}
		if open == 0 {
			if err := closeSession(s, x, summary, !a.Bool("keep")); err != nil {
				return err
			}
			e.printf("session %s %s\n", x.ID, e.t("closed and archived", "已关闭并归档"))
		} else {
			e.printf("session %s %s (%d %s)\n", x.ID, e.t("stays open", "保持打开"), open, e.t("tasks left", "个任务未完成"))
		}
	}
	writeOverview(s)
	// save the handoff right away, so the finished work is shared without a separate `wd2law save`
	flags := map[string][]string{}
	if summary != "" {
		flags["msg"] = []string{summary}
	}
	if v := a.Raw("agent"); len(v) > 0 {
		flags["agent"] = v
	}
	if err := cmdSave(&Env{Out: e.Out, Err: e.Err, Dir: e.Dir, Args: Args{flags: flags}}); err != nil {
		return fmt.Errorf("%s: %w", e.t("task finished, but save failed (run `wd2law save` again)", "任务已完成，但 save 失败（请重新运行 `wd2law save`）"), err)
	}
	// cleanup checklist for the agent: things only it can judge
	e.printf("%s\n", e.t("cleanup (do what applies; commit what is left, or `wd2law save --all`):", "收尾清理（按需执行；剩下的改动自行提交，或 `wd2law save --all`）："))
	if out := gitStatusShort(s.Root); out != "" {
		e.printf("- %s\n", e.t("uncommitted changes: review and commit them", "有未提交改动：检查并提交"))
	}
	if br := s.Who.Branch; br != "" && br != s.Project.Conventions["branch"] && s.Project.Conventions["branch"] != "" {
		e.printf("- %s %s\n", e.t("feature branch: merge/PR, then delete it:", "功能分支：合并或提 PR 后删除："), br)
	}
	if out := git(s.Root, "worktree", "list"); strings.Count(out, "\n") > 0 {
		e.printf("- %s\n", e.t("extra git worktrees exist: remove ones for finished work (`git worktree list`)", "存在额外 git worktree：移除已完成工作的（`git worktree list`）"))
	}
	if out := git(s.Root, "stash", "list"); out != "" {
		e.printf("- %s\n", e.t("git stash not empty: drop stale stashes", "git stash 非空：清理过期 stash"))
	}
	e.printf("- %s\n", e.t("remove temp/scratch files, debug logs and test artifacts you created", "删除你创建的临时文件、调试日志、测试产物"))
	if t := nextTask(s); t != nil {
		e.printf("next todo: %s %s\n", t.ID, t.Title)
	}
	return nil
}

func gitStatusShort(root string) string {
	out := git(root, "status", "--porcelain", "--", ".", ":(exclude).wd2law")
	return out
}

type handoff struct {
	CreatedAt string   `yaml:"created_at"`
	CreatedBy string   `yaml:"created_by"`
	Actor     string   `yaml:"actor"`
	Branch    string   `yaml:"branch,omitempty"`
	Commit    string   `yaml:"commit,omitempty"`
	Note      string   `yaml:"note,omitempty"`
	Sessions  []string `yaml:"sessions,omitempty"`
}

func cmdSave(e *Env) error {
	if e.Args.Bool("proj-all") {
		return saveAllProjects(e)
	}
	s, err := e.open()
	if err != nil {
		return err
	}
	if s.Member {
		autoSync(s)
		e.printf("%s\n", e.t("team member: nothing to save here; the lead records your work (commit your code on the task branch)",
			"团队成员：这里不需要 save，你的工作由主管记录（代码提交在任务分支上即可）"))
		return nil
	}
	a := e.Args
	autoSync(s)
	h := handoff{CreatedAt: store.NowStr(), CreatedBy: s.MemberID(), Actor: s.Who.Actor(),
		Branch: s.Who.Branch, Commit: git(s.Root, "rev-parse", "--short", "HEAD"), Note: a.Str("msg")}
	if h.Note == "" {
		h.Note = strings.TrimSpace(strings.Join(a.Pos, " "))
	}
	var b strings.Builder
	xs, _ := s.Sessions(false)
	for _, x := range xs {
		h.Sessions = append(h.Sessions, x.ID)
		fmt.Fprintf(&b, "## %s [%s] %s\n", x.ID, x.Status, x.Intent)
		fmt.Fprintf(&b, "- by %s (%s)%s, since %s, tasks %s\n", x.Owner, x.Actor, onBranch(x.Branch), short(x.StartedAt), strings.Join(x.Tasks, ","))
		if x.Last != "" {
			fmt.Fprintf(&b, "- last: %s\n", x.Last)
		}
		for _, n := range x.Next {
			fmt.Fprintf(&b, "- next: %s\n", n)
		}
		for _, bl := range x.Blockers {
			fmt.Fprintf(&b, "- blocker: %s\n", bl)
		}
		b.WriteString("\n")
	}
	for _, l := range teamLines(e, s) {
		fmt.Fprintf(&b, "%s\n", l)
	}
	if t := nextTask(s); t != nil {
		fmt.Fprintf(&b, "Next todo: %s %s\n", t.ID, t.Title)
	}
	if a.Bool("proj") {
		d, err := report.Compute(s, report.Filter{})
		if err != nil {
			return err
		}
		var p strings.Builder
		printStatus(&Env{Out: &p, Err: e.Err, Dir: e.Dir, Args: e.Args, zh: e.zh}, d)
		fmt.Fprintf(&b, "\n## Progress\n\n```\n%s```\n", p.String())
	}
	if err := store.WriteDoc(s.Path("handoff.md"), h, b.String()); err != nil {
		return err
	}
	_ = s.Emit("save", "", "", "", h.Note)
	writeOverview(s)
	e.printf("handoff.md %s\n", e.t("written", "已写入"))
	if a.Bool("no-commit") {
		return nil
	}
	if git(s.Root, "rev-parse", "--is-inside-work-tree") != "true" {
		e.printf("%s\n", e.t("not a git repository: nothing committed", "不是 git 仓库：未提交"))
		return nil
	}
	// --all (formerly --code) commits every change in the repo
	everything := a.Bool("all") || a.Bool("code")
	var paths []string
	forced := false // .wd2law already staged with -f
	if ignored(s.Root, filepath.Join(store.DirName, "project.yaml")) {
		// .wd2law/ is kept out of git on purpose: never force it in
		e.printf("%s\n", e.t(".wd2law/ is git-ignored: state not committed, nobody else will see this handoff",
			".wd2law/ 已被 git 忽略：状态未提交，其他人看不到这次交接"))
	} else {
		paths = append(paths, store.DirName)
		if ignored(s.Root, filepath.Join(store.DirName, "x.md")) {
			// tracked although an outer .gitignore matches it: add new records too, still skipping local state
			if out, err := runGit(s.Root, "add", "-f", "--", store.DirName,
				":!"+store.DirName+"/local", ":!"+store.DirName+"/reports", ":!*.tmp"); err != nil {
				return fmt.Errorf("git add: %s", out)
			}
			forced = true
		}
	}
	for _, f := range rulesFiles(s.Project.Agents) {
		if _, err := os.Stat(filepath.Join(s.Root, f)); err == nil {
			paths = append(paths, f)
		}
	}
	if everything {
		paths = []string{"-A"}
	}
	if len(paths) == 0 {
		return nil
	}
	add := paths
	if forced && !everything {
		add = paths[1:]
	}
	if len(add) > 0 {
		if out, err := runGit(s.Root, append([]string{"add"}, add...)...); err != nil {
			return fmt.Errorf("git add: %s", out)
		}
	}
	if git(s.Root, "diff", "--cached", "--name-only") == "" {
		e.printf("%s\n", e.t("nothing new to commit", "没有新的内容需要提交"))
	} else {
		msg := "wd2law: save"
		if h.Note != "" {
			msg += " — " + oneLine(h.Note, 60)
		}
		msg += fmt.Sprintf("\n\nby %s (%s)%s", h.CreatedBy, h.Actor, onBranch(h.Branch))
		commitArgs := []string{"commit", "-m", msg}
		if !everything {
			commitArgs = append(commitArgs, "--")
			commitArgs = append(commitArgs, paths...)
		}
		if out, err := runGit(s.Root, commitArgs...); err != nil {
			return fmt.Errorf("git commit: %s", out)
		}
		e.printf("committed %s\n", git(s.Root, "rev-parse", "--short", "HEAD"))
	}
	if a.Bool("push") {
		if out, err := runGit(s.Root, "push"); err != nil {
			return fmt.Errorf("git push: %s", out)
		}
		e.printf("pushed\n")
	} else if out := git(s.Root, "status", "-sb"); strings.Contains(out, "ahead") {
		e.printf("%s\n", e.t("not pushed (use --push to share it)", "未推送（加 --push 才能共享给他人）"))
	}
	return nil
}

// ignored reports whether file (relative to root) is git-ignored and not tracked.
func ignored(root, file string) bool {
	_, err := runGit(root, "check-ignore", "-q", file)
	return err == nil
}

func runGit(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	b, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

// saveAllProjects runs `save --proj` (--proj-all) in every project registered on this
// machine. It goes on past a failing project and reports the failures at the end.
func saveAllProjects(e *Env) error {
	reg := store.Registry()
	if len(reg) == 0 {
		e.printf("%s\n", e.t("no registered projects", "没有已注册的项目"))
		return nil
	}
	var failed []string
	for _, r := range reg {
		flags := map[string][]string{}
		for k, v := range e.Args.flags {
			if k != "proj-all" && k != "dir" {
				flags[k] = v
			}
		}
		flags["proj"] = []string{}
		e.printf("== %s (%s)\n", r.Name, r.Root)
		sub := &Env{Out: e.Out, Err: e.Err, Dir: r.Root, Args: Args{Pos: e.Args.Pos, flags: flags}}
		if err := cmdSave(sub); err != nil {
			fmt.Fprintf(e.Err, "wd2law: %s: %v\n", r.Name, err)
			failed = append(failed, r.Name)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("save failed in %d of %d projects: %s", len(failed), len(reg), strings.Join(failed, ", "))
	}
	return nil
}

func cmdClean(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	daysN := 14
	if v := e.Args.Str("days"); v != "" {
		fmt.Sscan(v, &daysN)
	}
	dry := e.Args.Bool("dry-run")
	n, err := cleanStale(e, s, daysN, dry)
	if err != nil {
		return err
	}
	if !dry {
		writeOverview(s)
	}
	e.printf("%d %s\n", n, e.t("item(s) cleaned", "项已清理"))
	return nil
}

// cleanStale archives closed sessions and ones idle for more than days, and
// removes leftover .tmp files. It returns how many items it handled.
func cleanStale(e *Env, s *store.Store, days int, dry bool) (int, error) {
	xs, err := s.Sessions(false)
	if err != nil {
		return 0, err
	}
	cut := store.Now().Add(-time.Duration(days) * 24 * time.Hour)
	n := 0
	for _, x := range xs {
		t, ok := store.ParseTime(x.UpdatedAt)
		stale := x.Status == store.SessClosed || (ok && t.Before(cut))
		if !stale {
			continue
		}
		n++
		e.printf("archive %s [%s] %s · %s\n", x.ID, x.Status, short(x.UpdatedAt), oneLine(x.Intent, 50))
		if dry {
			continue
		}
		if x.Status != store.SessClosed {
			if err := closeSession(s, x, "auto-archived by wd2law clean (stale)", true); err != nil {
				return n, err
			}
		} else if err := s.ArchiveSession(x); err != nil {
			return n, err
		}
	}
	n += cleanTeams(e, s, dry)
	tmps, _ := filepath.Glob(s.Path("*", "*.tmp"))
	for _, f := range tmps {
		if !dry {
			os.Remove(f)
		}
		n++
	}
	return n, nil
}
