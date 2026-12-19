package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("team", `[<M>|<task>...] ["goal"] [--mode team|router] [--pipeline impl,review,test] [--auto] [--branch B] [--roles impl:2,review] | staff [--roles impl:2,review] [--agent A] [--model M] | add <role> [--name N] [--task IDs] [--agent A] [--model M] [--host] | assign <task> <member> [--stage S] | status [--json] | msg <member|lead|@all> "text" [--re N] | inbox [--all] [--wait 10m] | next | review <task> --approve | --changes "why" | merge [<task>...] [--dry-run] [--no-verify --reason T] | brief <member> | wake <member> | join <TM> <member> | stop <member> [--keep-worktree] | close ["summary"] [--force]   lead a team of agent sessions: no action starts (or resumes) the lead session; members implement, review and test tasks in their own worktrees; the lead merges`, cmdTeam)
	reg("spawn", `<member|role> [--task IDs] [--name N] [--agent A] [--model M]   have your own agent's native subagent (or a new session in the member's worktree) start a team member instead of wd2law starting it in the background; prints the brief to give it`, cmdSpawn)
}

var teamActions = []string{"staff", "add", "assign", "status", "msg", "inbox", "next", "review", "merge", "brief", "wake", "join", "stop", "close"}

// built-in roles; any other role must be a pipeline stage or have conventions.team_role_<name>.
var builtinRoles = []string{"impl", "review", "test"}

func cmdTeam(e *Env) error {
	act := e.pos(0)
	if !hasString(teamActions, act) {
		return teamLead(e)
	}
	e.Args.Pos = e.Args.Pos[1:]
	s, err := e.open()
	if err != nil {
		return err
	}
	switch act {
	case "staff":
		return teamStaff(e, s)
	case "add":
		lt, err := needLead(e, s)
		if err != nil {
			return err
		}
		m, err := teamAdd(e, s, lt, e.pos(0), e.Args.Bool("host"))
		if err != nil {
			return err
		}
		return reportAdded(e, s, m.ID)
	case "assign":
		return teamAssign(e, s)
	case "status":
		lt, me := teamOf(s)
		if lt == nil {
			if ids := liveTeamIDs(s); len(ids) > 0 {
				lt, _ = loadLive(s, ids[len(ids)-1])
			}
		}
		if lt == nil {
			e.printf("%s\n", e.t("no team running", "没有运行中的团队"))
			return nil
		}
		if me == "lead" {
			for _, id := range refreshScope(s, lt) {
				e.printf("%s %s\n", e.t("took in", "纳入"), id)
			}
			if x, err := loadLive(s, lt.ID); err == nil {
				lt = x
			}
		}
		if e.Args.Bool("json") {
			return e.jsonOut(map[string]any{"team": lt, "me": me, "todo": leadTodo(e, s, lt)})
		}
		printBoard(e, s, lt)
		return nil
	case "msg":
		return teamMsg(e, s)
	case "inbox":
		return teamInbox(e, s)
	case "next":
		lt, m, err := needMember(e, s)
		if err != nil {
			return err
		}
		return memberNext(e, s, lt, m.ID, true)
	case "review":
		if e.Args.Bool("approve") == e.Args.Has("changes") {
			return badUsage("review needs --approve or --changes \"what to fix\"")
		}
		return reviewVerdict(e, s, strings.ToUpper(e.pos(0)), e.Args.Bool("approve"), e.Args.Str("changes"))
	case "merge":
		lt, err := needLead(e, s)
		if err != nil {
			return err
		}
		return teamMerge(e, s, lt, upper(e.Args.Pos))
	case "brief":
		lt, err := needLead(e, s)
		if err != nil {
			return err
		}
		m := lt.member(e.pos(0))
		if m == nil {
			return fmt.Errorf("%s %q", e.t("no such member", "没有这个成员"), e.pos(0))
		}
		e.printf("%s", writeBrief(e, s, lt, m))
		return nil
	case "wake":
		lt, err := needLead(e, s)
		if err != nil {
			return err
		}
		return teamWake(e, s, lt, e.pos(0))
	case "join":
		if e.pos(0) == "" || e.pos(1) == "" {
			return badUsage("join needs <team> <member>")
		}
		return teamJoin(e, s, strings.ToUpper(e.pos(0)), e.pos(1))
	case "stop":
		lt, err := needLead(e, s)
		if err != nil {
			return err
		}
		if lt.member(e.pos(0)) == nil {
			return fmt.Errorf("%s %q", e.t("no such member", "没有这个成员"), e.pos(0))
		}
		if err := teamStop(e, s, lt, e.pos(0), e.Args.Bool("keep-worktree")); err != nil {
			return err
		}
		e.printf("%s %s\n", e.pos(0), e.t("stopped", "已停止"))
		return nil
	case "close":
		return teamClose(e, s, strings.TrimSpace(strings.Join(e.Args.Pos, " ")))
	}
	return nil
}

// teamOf is the team this checkout works in and its part in it: "lead" or a member id.
func teamOf(s *store.Store) (*liveTeam, string) {
	team, me := s.TeamCtx()
	if team == "" {
		return nil, ""
	}
	lt, err := loadLive(s, team)
	if err != nil {
		return nil, ""
	}
	return lt, me
}

func needLead(e *Env, s *store.Store) (*liveTeam, error) {
	lt, me := teamOf(s)
	if lt == nil || me != "lead" {
		return nil, fmt.Errorf("%s", e.t("this checkout does not lead a team: start one with `wd2law team <M|task|\"goal\">`",
			"这个工作目录没有在带领团队：用 `wd2law team <M|任务|\"目标\">` 开始"))
	}
	return lt, nil
}

func needMember(e *Env, s *store.Store) (*liveTeam, *liveMember, error) {
	lt, me := teamOf(s)
	if lt == nil || me == "lead" || lt.member(me) == nil {
		return nil, nil, fmt.Errorf("%s", e.t("this checkout is not a team member (members run `wd2law team join <TM> <member>` in their worktree)",
			"这个工作目录不是团队成员（成员在自己的 worktree 中运行 `wd2law team join <TM> <成员>`）"))
	}
	return lt, lt.member(me), nil
}

var msID = regexp.MustCompile(`^[Mm]\d+$`)

// teamLead starts a team with this checkout's session as its lead, or resumes it.
func teamLead(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	if lt, me := teamOf(s); lt != nil {
		if me != "lead" {
			return fmt.Errorf("%s %s/%s; %s", e.t("this checkout is member", "这个工作目录是成员"), lt.ID, me,
				e.t("a team is led from the lead's checkout", "团队只能在主管的工作目录中带领"))
		}
		if len(a.Pos) > 0 {
			added, err := addScope(e, s, lt, a.Pos)
			if err != nil {
				return err
			}
			e.printf("%s %s\n", e.t("added to the team:", "已加入团队："), strings.Join(added, ", "))
		}
		if x, err := s.Session(lt.LeadSession); err == nil && s.CurrentSession() != x.ID && !x.Archived {
			x.Status = store.SessOpen
			_ = s.SaveSession(x)
			s.SetCurrentSession(x.ID)
		}
		printBoard(e, s, lt)
		return nil
	}
	if sharedDir(s) == "" {
		return fmt.Errorf("%s", e.t("a team needs a git repository (members work in git worktrees)", "团队需要 git 仓库（成员在 git worktree 中工作）"))
	}
	if s.Member {
		return fmt.Errorf("%s", e.t("this checkout is a team member", "这个工作目录是团队成员"))
	}
	if cur := s.CurrentSession(); cur != "" && !a.Bool("force") {
		return fmt.Errorf("%s %s %s", e.t("current session", "当前 session"), cur,
			e.t("is still open: `wd2law note` then `wd2law session pause` (or close) it first, or --force", "仍未结束：先 `wd2law note`，再 `wd2law session pause`（或 close），或加 --force"))
	}
	if len(a.Pos) == 0 {
		// bare `wd2law team`: lead the milestone of the next ready task
		if t := nextTask(s); t != nil {
			a.Pos = []string{t.Milestone}
		}
	}
	var scope, words []string
	var tasks []*store.Task
	seen := map[string]bool{}
	for _, p := range a.Pos {
		switch {
		case msID.MatchString(p):
			ms := strings.ToUpper(p)
			if _, err := s.Milestone(ms); err != nil {
				return err
			}
			scope = append(scope, ms)
			ts, _ := s.Tasks(ms)
			for _, t := range ts {
				if t.Status != store.TaskDone && t.Status != store.TaskDropped && !seen[t.ID] {
					seen[t.ID] = true
					tasks = append(tasks, t)
				}
			}
		default:
			if _, _, ok := store.SplitTaskID(p); ok {
				t, err := s.Task(strings.ToUpper(p))
				if err != nil {
					return err
				}
				if t.Status == store.TaskDone || t.Status == store.TaskDropped {
					return fmt.Errorf("%s [%s]", t.ID, t.Status)
				}
				if !seen[t.ID] {
					seen[t.ID] = true
					scope = append(scope, t.ID)
					tasks = append(tasks, t)
				}
				continue
			}
			words = append(words, p)
		}
	}
	goal := strings.TrimSpace(strings.Join(words, " "))
	if len(tasks) == 0 && goal == "" {
		return badUsage("no ready task to lead: give a milestone, tasks or a goal: wd2law team M3 \"goal\"")
	}
	if goal == "" {
		if len(scope) == 1 && msID.MatchString(scope[0]) {
			if m, err := s.Milestone(scope[0]); err == nil {
				goal = m.Title
			}
		}
		if goal == "" {
			goal = tasks[0].Title
		}
	}
	mode := a.Str("mode")
	if mode == "" {
		mode = "team"
	}
	if mode != "team" && mode != "router" {
		return badUsage("--mode must be team or router")
	}
	pipeline := a.List("pipeline")
	if len(pipeline) == 0 {
		pipeline = []string{"impl", "review"}
		if mode == "router" {
			pipeline = []string{"impl"}
		}
	}
	for _, p := range pipeline {
		if p == stageMerge || p == stageDone || p == "lead" || store.Slug(p) != p {
			return badUsage("bad pipeline stage %q", p)
		}
	}
	roles, err := parseRoles(a.Str("roles"))
	if err != nil {
		return err
	}
	for role := range roles {
		if !hasString(pipeline, role) {
			return badUsage("--roles %q is not a pipeline stage (%s)", role, strings.Join(pipeline, "→"))
		}
	}
	branch := currentBranch(s.Root)
	if branch == "" || branch == "HEAD" {
		return fmt.Errorf("%s", e.t("check out the integration branch first (HEAD is detached)", "请先检出集成分支（当前 HEAD 处于分离状态）"))
	}
	if b := a.Str("branch"); b != "" && b != branch {
		if gitStatusShort(s.Root) != "" {
			return fmt.Errorf("%s", e.t("uncommitted changes: commit them before switching to the integration branch", "有未提交改动：切换到集成分支前请先提交"))
		}
		args := []string{"checkout", b}
		if !branchExists(s.Root, b) {
			args = []string{"checkout", "-b", b}
		}
		if out, err := runGit(s.Root, args...); err != nil {
			return fmt.Errorf("git %s: %s", strings.Join(args, " "), out)
		}
		branch = b
		s.Who.Branch = b
	}

	unlock, err := lockShared(s)
	if err != nil {
		return err
	}
	id := nextTeamID(s)
	x := &store.Session{Meta: s.NewMeta(newSessionID(s), "", store.SessOpen), Actor: s.Who.Actor(), Branch: branch,
		Team: id, Role: "lead", Member: "lead"}
	x.Owner = s.MemberID()
	s.AgentID()
	x.StartedAt = x.CreatedAt
	x.StartCommit = headShort(s.Root)
	x.Intent = fmt.Sprintf("lead %s: %s", id, goal)
	x.Title = x.Intent
	x.Body = "## Log\n" + logLine(s, "start", x.Intent)
	lt := &liveTeam{ID: id, Goal: goal, Mode: mode, Pipeline: pipeline, Branch: branch, LeadRoot: s.Root, LeadSession: x.ID,
		Auto: a.Bool("auto"), Roles: roles, CC: s.Project.Conventions["team_cc"] != "false", Read: map[string]int{}, store: s}
	for _, sc := range scope {
		if msID.MatchString(sc) {
			lt.addScopeMS(sc)
		}
	}
	inScope := map[string]bool{}
	for _, t := range tasks {
		inScope[t.ID] = true
	}
	var warn []string
	for _, t := range tasks {
		lt.Tasks = append(lt.Tasks, snapshotTask(s, lt, t, inScope, &warn))
	}
	if err := os.MkdirAll(liveDir(s, id), 0o755); err != nil {
		unlock()
		return err
	}
	err = saveLive(s, lt)
	unlock()
	if err != nil {
		return err
	}
	if err := s.SaveSession(x); err != nil {
		return err
	}
	s.SetCurrentSession(x.ID)
	s.SetTeamCtx(id, "lead")
	rec := &store.Team{Meta: s.NewMeta(id, goal, store.TeamRunning), Lead: x.ID, Mode: mode, Pipeline: pipeline, Branch: branch,
		Scope: scope, Auto: lt.Auto}
	rec.Owner = x.Owner
	rec.StartedAt = x.StartedAt
	rec.Body = "## Log\n" + logLine(s, "start", goal)
	if err := s.SaveTeam(rec); err != nil {
		return err
	}
	_ = s.Emit("session.start", x.ID, "", store.SessOpen, x.Intent)
	_ = s.EmitMeta("team.start", id, "", store.TeamRunning, goal, map[string]string{"mode": mode, "pipeline": strings.Join(pipeline, ","), "branch": branch, "scope": strings.Join(scope, ",")})
	for _, t := range tasks {
		if t.Stage != lt.first() {
			t.Stage = lt.first()
			_ = s.SaveTask(t)
		}
	}
	writeOverview(s)
	e.printf("team %s · %s %s · %s · %s %s · %s %s\n", id, e.t("lead session", "主管 session"), x.ID, goal, mode,
		strings.Join(pipeline, "→"), e.t("integration branch", "集成分支"), branch)
	for _, w := range warn {
		e.printf("⚠ %s\n", w)
	}
	printTasks(e, lt)
	e.printf("%s\n", e.t("next: `wd2law team staff` builds the members the ready tasks need; start the briefs it prints with your own agent's native sub-agent tool, all in the same turn so they run concurrently:",
		"下一步：`wd2law team staff` 按就绪任务组建成员；用它打印的简报，在你自己 agent 的原生 subagent 里同一轮一起启动（并发运行）："))
	return nil
}

// snapshotTask copies what members need of a task into the live state (members may not have the task file).
func snapshotTask(s *store.Store, lt *liveTeam, t *store.Task, inScope map[string]bool, warn *[]string) *liveTask {
	lt0 := &liveTask{ID: t.ID, Title: t.Title, Accept: acceptItems(t), Stage: lt.first()}
	for _, d := range t.Deps {
		if _, _, cross := store.SplitRef(d); cross {
			// another repo in the workspace: resolved when the team looks at
			// readiness, so the task starts by itself once that repo is done
			lt0.Cross = append(lt0.Cross, d)
			continue
		}
		if inScope[d] {
			lt0.Deps = append(lt0.Deps, d)
			continue
		}
		if dt, err := s.Task(d); err == nil && dt.Status != store.TaskDone && dt.Status != store.TaskDropped && warn != nil {
			*warn = append(*warn, fmt.Sprintf("%s waits on %s [%s], outside the team", t.ID, d, dt.Status))
		}
	}
	return lt0
}

// addScope adds milestones or tasks to a running team.
func addScope(e *Env, s *store.Store, lt *liveTeam, pos []string) ([]string, error) {
	var tasks []*store.Task
	for _, p := range pos {
		if msID.MatchString(p) {
			ts, err := s.Tasks(strings.ToUpper(p))
			if err != nil {
				return nil, err
			}
			for _, t := range ts {
				if t.Status != store.TaskDone && t.Status != store.TaskDropped {
					tasks = append(tasks, t)
				}
			}
			continue
		}
		t, err := s.Task(strings.ToUpper(p))
		if err != nil {
			return nil, fmt.Errorf("%s: %w (%s)", p, err, e.t("a running team takes milestones and tasks", "运行中的团队只接受里程碑和任务"))
		}
		tasks = append(tasks, t)
	}
	var added []string
	_, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		for _, p := range pos {
			if msID.MatchString(p) {
				l.addScopeMS(strings.ToUpper(p))
			}
		}
		inScope := map[string]bool{}
		for _, t := range l.Tasks {
			inScope[t.ID] = true
		}
		for _, t := range tasks {
			inScope[t.ID] = true
		}
		for _, t := range tasks {
			if l.task(t.ID) != nil {
				continue
			}
			l.Tasks = append(l.Tasks, snapshotTask(s, l, t, inScope, nil))
			added = append(added, t.ID)
		}
		*lt = *l
		return nil
	})
	for _, id := range added {
		if t, err := s.Task(id); err == nil {
			t.Stage = lt.first()
			_ = s.SaveTask(t)
		}
	}
	return added, err
}

// addScopeMS remembers a milestone the team takes work from.
func (lt *liveTeam) addScopeMS(ms string) {
	for _, m := range lt.Scope {
		if m == ms {
			return
		}
	}
	lt.Scope = append(lt.Scope, ms)
}

// refreshScope takes in tasks added to the team's milestones after it started,
// so a plan that grows while the team runs needs no `team add` from anyone.
func refreshScope(s *store.Store, lt *liveTeam) []string {
	if lt == nil || len(lt.Scope) == 0 {
		return nil
	}
	var added []string
	_, _ = updateLive(s, lt.ID, func(l *liveTeam) error {
		inScope := map[string]bool{}
		for _, t := range l.Tasks {
			inScope[t.ID] = true
		}
		for _, ms := range l.Scope {
			ts, err := s.Tasks(ms)
			if err != nil {
				continue
			}
			for _, t := range ts {
				if inScope[t.ID] || t.Status == store.TaskDone || t.Status == store.TaskDropped {
					continue
				}
				l.Tasks = append(l.Tasks, snapshotTask(s, l, t, inScope, nil))
				inScope[t.ID] = true
				added = append(added, t.ID)
			}
		}
		return nil
	})
	for _, id := range added {
		if t, err := s.Task(id); err == nil && t.Stage == "" {
			t.Stage = lt.first()
			_ = s.SaveTask(t)
		}
	}
	return added
}

// crossRepoCmd is the one command that works a dependency in another repo from
// the team's checkout.
func crossRepoCmd(s *store.Store, dep string) string {
	root, task, err := s.RefTarget(dep)
	if err != nil {
		return fmt.Sprintf("%s (%v)", dep, err)
	}
	p := root
	if rel, err := filepath.Rel(s.Root, root); err == nil {
		// forward slashes: they work in every shell wd2law prints for, while a
		// backslash would have to be quoted in a way cmd.exe does not understand
		p = filepath.ToSlash(rel)
	}
	return fmt.Sprintf("wd2law -C %s start %s", shellQuote(p), task)
}

func nextTeamID(s *store.Store) string {
	n := 0
	if ts, err := s.Teams(); err == nil {
		for _, t := range ts {
			if k := store.TeamNum(t.ID); k > n {
				n = k
			}
		}
	}
	for _, id := range liveTeamIDs(s) {
		if k := store.TeamNum(id); k > n {
			n = k
		}
	}
	return fmt.Sprintf("TM%d", n+1)
}

// ---------- members ----------

func rolePrefix(role string) string {
	switch role {
	case "impl":
		return "dev"
	case "review":
		return "rev"
	case "test":
		return "qa"
	}
	return role
}

func roleKnown(s *store.Store, lt *liveTeam, role string) bool {
	return hasString(lt.Pipeline, role) || hasString(builtinRoles, role) || s.Project.Conventions["team_role_"+role] != ""
}

func worktreeBase(s *store.Store) string {
	repo := filepath.Base(s.Root)
	v := s.Project.Conventions["team_worktrees"]
	if v == "" {
		return filepath.Join(filepath.Dir(s.Root), repo+"-team")
	}
	v = strings.ReplaceAll(v, "{repo}", repo)
	if strings.HasPrefix(v, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			v = filepath.Join(h, v[2:])
		}
	}
	if !filepath.IsAbs(v) {
		v = filepath.Join(s.Root, v)
	}
	return filepath.Clean(v)
}

// teamAdd creates a member: its worktree and branch, its assignments and its
// brief, and (unless host) starts its agent.
func teamAdd(e *Env, s *store.Store, lt *liveTeam, role string, host bool) (*liveMember, error) {
	a := e.Args
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		return nil, badUsage("add needs a role: %s", strings.Join(append(append([]string{}, lt.Pipeline...), "…"), ", "))
	}
	if !roleKnown(s, lt, role) {
		return nil, fmt.Errorf("%s %q: %s %s", e.t("unknown role", "未知角色"), role, e.t("use a pipeline stage or", "请使用流水线阶段或"),
			e.t("define it with conventions.team_role_"+role, "用 conventions.team_role_"+role+" 定义它"))
	}
	if !hasString(lt.Pipeline, role) {
		fmt.Fprintf(e.Err, "⚠ %s %s %s\n", role, e.t("is not a stage of this team's pipeline", "不是本团队流水线的阶段"), strings.Join(lt.Pipeline, "→"))
	}
	name := a.Str("name")
	if name == "" {
		for n := 1; ; n++ {
			name = fmt.Sprintf("%s%d", rolePrefix(role), n)
			if lt.member(name) == nil {
				break
			}
		}
	} else if lt.member(name) != nil || name == "lead" || name == "@all" || store.Slug(name) != name {
		return nil, fmt.Errorf("%s %q", e.t("member name taken or invalid:", "成员名已被使用或无效："), name)
	}
	agent := store.CanonicalAgent(a.Str("agent"))
	if agent == "" {
		agent = s.Who.Agent
	}
	if agent == "" {
		agent = "claude-code"
	}
	ids := upper(a.List("task"))
	var missing []string
	for _, id := range ids {
		if lt.task(id) == nil {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		if _, err := addScope(e, s, lt, missing); err != nil {
			return nil, err
		}
	}
	wt := filepath.Join(worktreeBase(s), lt.ID+"-"+name)
	br := "team/" + lt.ID + "/" + name
	if _, err := os.Stat(wt); err == nil {
		return nil, fmt.Errorf("%s %s", wt, e.t("already exists", "已存在"))
	}
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		return nil, err
	}
	if out, err := runGit(s.Root, "worktree", "add", "-b", br, wt, lt.Branch); err != nil {
		return nil, fmt.Errorf("git worktree add: %s", out)
	}
	if err := ensureProject(s, wt); err != nil {
		return nil, err
	}
	s.Agent(agent)
	launch := "self"
	if host {
		launch = "host"
	}
	m := &liveMember{ID: name, Role: role, Agent: agent, Model: a.Str("model"), Launch: launch, Branch: br, Worktree: wt, Status: "new"}
	var launchErr error
	_, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		l.Members = append(l.Members, m)
		for _, id := range ids {
			if t := l.task(id); t != nil && t.Stage != stageDone {
				t.setOwner(role, name)
			}
		}
		writeBrief(e, s, l, m)
		if !host {
			launchErr = launchMember(s, l, m)
		}
		*lt = *l
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.EmitMeta("team.add", lt.ID, "", name, role, map[string]string{"agent": agent, "launch": launch, "tasks": strings.Join(ids, ",")})
	writeTeamRecord(s, lt)
	if launchErr != nil {
		fmt.Fprintf(e.Err, "⚠ %v\n", launchErr)
	}
	return lt.member(name), nil
}

// teamStaff builds the members the ready tasks need, one role at a time, as
// host members: wd2law creates worktree, branch, assignment and brief, and the
// lead starts each one with its own agent (the spawn route). It is idempotent:
// a stage that already has enough members gets none, and team_max_parallel caps
// the members waiting to start.
func teamStaff(e *Env, s *store.Store) error {
	lt, err := needLead(e, s)
	if err != nil {
		return err
	}
	for _, id := range refreshScope(s, lt) {
		e.printf("%s %s\n", e.t("took in", "纳入"), id)
	}
	if lt, err = loadLive(s, lt.ID); err != nil {
		return err
	}
	want, err := parseRoles(e.Args.Str("roles"))
	if err != nil {
		return err
	}
	if len(want) == 0 {
		want = lt.Roles
	}
	for role := range want {
		if !hasString(lt.Pipeline, role) {
			return fmt.Errorf("%s %q: %s", e.t("not a pipeline stage", "不是流水线阶段"), role, strings.Join(lt.Pipeline, "→"))
		}
	}
	active := 0
	for _, m := range lt.Members {
		if m.Status != "stopped" {
			active++
		}
	}
	var added []string
	capped := false
	for _, role := range lt.Pipeline {
		// ready work for this stage: its turn, dependencies done, no member yet
		var work []string
		for _, t := range lt.Tasks {
			if t.Stage == role && lt.depsDone(t) && t.Owners[role] == "" {
				work = append(work, t.ID)
			}
		}
		if len(work) == 0 {
			continue
		}
		n, set := want[role]
		if !set {
			n = len(work)
		}
		have := 0
		for _, m := range lt.Members {
			if m.Role == role && m.Status != "stopped" {
				have++
			}
		}
		need := n - have
		if need > len(work) {
			need = len(work)
		}
		for i := 0; i < need; i++ {
			if active >= maxParallel(s) {
				capped = true
				break
			}
			sub := *e
			sub.Args = Args{flags: map[string][]string{"task": {work[i]}}}
			for _, k := range []string{"agent", "model"} {
				if v := e.Args.Str(k); v != "" {
					sub.Args.flags[k] = []string{v}
				}
			}
			m, err := teamAdd(&sub, s, lt, role, true)
			if err != nil {
				return err
			}
			added = append(added, m.ID)
			active++
			if lt, err = loadLive(s, lt.ID); err != nil {
				return err
			}
		}
	}
	if len(added) == 0 {
		e.printf("%s\n", e.t("nothing to staff: every ready task has a member, or add tasks first",
			"没有要组建的成员：每个就绪任务都已有成员，或先加任务"))
		if capped {
			e.printf("%s (team_max_parallel %d)\n", e.t("team_max_parallel reached: stop a member to make room",
				"已达 team_max_parallel：停掉一个成员腾出位置"), maxParallel(s))
		}
		return nil
	}
	e.printf("%s %s\n", e.t("staffed:", "已组建："), strings.Join(added, ", "))
	if len(added) > 1 {
		e.printf("%s\n", e.t(fmt.Sprintf("start all %d staffed members in the same turn with your agent's native sub-agent tool: they run concurrently — don't wait for one to finish before starting the next", len(added)),
			fmt.Sprintf("用你 agent 的原生 subagent 在同一轮里启动这 %d 个成员：它们会并发运行，不要等一个做完再启动下一个", len(added))))
	}
	for _, id := range added {
		m := lt.member(id)
		e.printf("%s %s (%s, %s) · %s · %s %s\n", e.t("member", "成员"), m.ID, m.Role, m.Agent, m.Worktree, e.t("branch", "分支"), m.Branch)
		printHostSpawn(e, s, lt, m)
	}
	if capped {
		e.printf("%s (team_max_parallel %d)\n", e.t("team_max_parallel reached: the rest waits; stop a member or raise it",
			"已达 team_max_parallel：其余等待；停掉成员或调高它"), maxParallel(s))
	}
	return nil
}

func reportAdded(e *Env, s *store.Store, id string) error {
	lt, err := loadLive(s, mustTeam(s))
	if err != nil {
		return err
	}
	m := lt.member(id)
	e.printf("%s %s (%s, %s) · %s · %s %s\n", e.t("member", "成员"), m.ID, m.Role, m.Agent, m.Worktree, e.t("branch", "分支"), m.Branch)
	var mine []string
	for _, t := range lt.Tasks {
		if t.Owners[m.Role] == m.ID {
			mine = append(mine, t.ID)
		}
	}
	if len(mine) > 0 {
		e.printf("%s %s\n", e.t("assigned:", "已分派："), strings.Join(mine, ", "))
	}
	switch {
	case m.Launch == "host":
		printHostSpawn(e, s, lt, m)
	case m.running():
		e.printf("%s (pid %d) · log %s\n", e.t("agent started in the background", "agent 已在后台启动"), m.PID, filepath.Join(liveDir(s, lt.ID), "logs", m.ID+".log"))
	case m.Status == "queued":
		e.printf("%s (team_max_parallel %d)\n", e.t("queued: starts when a running member finishes", "排队中：有成员结束后自动启动"), maxParallel(s))
	default:
		e.printf("%s `wd2law team wake %s` / `wd2law spawn %s`\n", e.t("not started:", "未启动："), m.ID, m.ID)
	}
	return nil
}

func mustTeam(s *store.Store) string {
	t, _ := s.TeamCtx()
	return t
}

// cmdSpawn has the lead's own agent start a member: it prints the brief to hand to a sub-agent or new session.
func cmdSpawn(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	lt, err := needLead(e, s)
	if err != nil {
		return err
	}
	arg := e.pos(0)
	if arg == "" {
		return badUsage("spawn needs a member or a role")
	}
	m := lt.member(arg)
	if m == nil {
		if m, err = teamAdd(e, s, lt, arg, true); err != nil {
			return err
		}
		if err := reportAdded(e, s, m.ID); err != nil {
			return err
		}
		return nil
	}
	if m.Status == "stopped" {
		return fmt.Errorf("%s %s", m.ID, e.t("is stopped", "已停止"))
	}
	if m.running() {
		fmt.Fprintf(e.Err, "⚠ %s %s (pid %d)\n", m.ID, e.t("already runs in the background", "已在后台运行"), m.PID)
	}
	lt, err = updateLive(s, lt.ID, func(l *liveTeam) error {
		l.member(m.ID).Launch = "host"
		writeBrief(e, s, l, l.member(m.ID))
		return nil
	})
	if err != nil {
		return err
	}
	writeTeamRecord(s, lt)
	printHostSpawn(e, s, lt, lt.member(m.ID))
	return nil
}

func printHostSpawn(e *Env, s *store.Store, lt *liveTeam, m *liveMember) {
	path := filepath.Join(liveDir(s, lt.ID), "briefs", m.ID+".md")
	e.printf("%s\n", e.t(fmt.Sprintf("Start %s now with your own agent's native sub-agent tool: the brief below is its prompt (saved at %s), and its first command `cd`s into %s. DeepSeek Harness: `subagent`, `name` = the member id (no `cwd` argument). Claude Code: the Agent tool. Codex: subagents. Gemini CLI: subagents (`@generalist`). Hermes: `delegate_task`. Any other agent: its own subagent/task tool, else a new session in that worktree. Give it the full agent — same preset and tools, nothing trimmed — so it edits, runs tests and commits in its worktree. Start every staffed member that is waiting in the same turn, so they run concurrently — don't wait for one to finish before starting the next.", m.ID, path, m.Worktree),
		fmt.Sprintf("现在就用你自己 agent 的原生 subagent 工具启动 %s：下面的简报就是它的 prompt（已保存在 %s），第一条命令会 cd 到 %s。DeepSeek Harness：`subagent`，`name` 用成员 id（没有 `cwd` 参数）。Claude Code：Agent 工具。Codex：subagents。Gemini CLI：subagents（`@generalist`）。Hermes：`delegate_task`。其他 agent：它自己的 subagent/task 工具，否则在该 worktree 开新 session。给它完整的 agent —— 同样的 preset 和工具，不要裁剪 —— 让它能在自己的 worktree 里改代码、跑测试、提交。等待启动的成员要在同一轮里一起启动，让它们并发运行，不要等一个做完再启动下一个。", m.ID, path, m.Worktree)))
	b, _ := os.ReadFile(path)
	e.printf("-----\n%s-----\n", string(b))
}

func roleDesc(e *Env, s *store.Store, role string) string {
	if v := s.Project.Conventions["team_role_"+role]; v != "" {
		return v
	}
	switch role {
	case "impl":
		return e.t("implement the task on its branch with tests, so every acceptance criterion holds; commit as you go",
			"在任务分支上实现任务并写测试，使每条验收标准成立；边做边提交")
	case "review":
		return e.t("review the task branch (`git diff <integration>...HEAD`): correctness, tests, readability, scope. Do not rewrite it yourself: approve with `wd2law done \"summary\"`, or send it back with `wd2law team review <task> --changes \"what to fix\"`",
			"review 任务分支（`git diff <集成分支>...HEAD`）：正确性、测试、可读性、范围。不要自己改写：通过用 `wd2law done \"总结\"`，退回用 `wd2law team review <任务> --changes \"需要修改什么\"`")
	case "test":
		return e.t("test the task on its branch: add or extend tests for its acceptance criteria and edge cases, run them, commit them; pass with `wd2law done`, or send back with `wd2law team review <task> --changes \"failing case\"`",
			"在任务分支上测试：为验收标准和边界情况补充测试，运行并提交；通过用 `wd2law done`，退回用 `wd2law team review <任务> --changes \"失败的用例\"`")
	}
	return fmt.Sprintf(e.t("do the %s stage of each task", "完成每个任务的 %s 阶段"), role)
}

// writeBrief writes and returns a member's brief, the prompt that starts its agent.
func writeBrief(e *Env, s *store.Store, lt *liveTeam, m *liveMember) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w(e.t("You are member %s (role: %s) of wd2law team %s. Team goal: %s.\n", "你是 wd2law 团队 %[3]s 的成员 %[1]s（角色：%[2]s）。团队目标：%[4]s。\n"), m.ID, m.Role, lt.ID, lt.Goal)
	w(e.t("Work only in %s. Start with:\n", "只在 %s 中工作。首先运行：\n"), m.Worktree)
	w("  cd %s && wd2law team join %s %s\n", shellQuote(m.Worktree), lt.ID, m.ID)
	w("%s\n", e.t("It prints your current task (acceptance criteria, notes from teammates) and checks out its branch team/"+lt.ID+"/<task>.",
		"它会输出你当前的任务（验收标准、队友的备注），并检出任务分支 team/"+lt.ID+"/<任务>。"))
	w(e.t("Your role: %s.\n", "你的职责：%s。\n"), roleDesc(e, s, m.Role))
	var mine []string
	for _, t := range lt.Tasks {
		if t.Owners[m.Role] == m.ID && t.Stage != stageDone {
			mine = append(mine, t.ID+" "+t.Title)
		}
	}
	if len(mine) > 0 {
		w(e.t("Assigned: %s\n", "分派给你的任务：%s\n"), strings.Join(mine, "; "))
	}
	w("%s\n", e.t("Rules:", "规则："))
	w("- %s\n", fmt.Sprintf(e.t("Commit your work on the task branch. Never commit .wd2law/, never merge into %s, never push: the lead merges.",
		"在任务分支上提交你的工作。不要提交 .wd2law/，不要合并到 %s，不要 push：由主管合并。"), lt.Branch))
	w("- %s\n", e.t("Record progress after each meaningful step: wd2law note \"what is now true\".", "每完成一步有意义的工作就记录进展：wd2law note \"现在已经成立的事实\"。"))
	one := oneTurn(s, lt)
	if one {
		if st := gitStatusShort(m.Worktree); st != "" {
			w("- %s\n", e.t("Your worktree has uncommitted changes from your previous run: continue from them.", "你的 worktree 里有上次运行留下的未提交改动：从它们继续。"))
		}
	}
	if one {
		w("- %s\n", e.t("This run is for one task stage. When it is done: wd2law done \"summary\" (the first stage adds --check all; it runs build and tests and hands the task on); when a later stage does not pass: wd2law team review <task> --changes \"what to fix\". Then stop: wd2law starts you again when there is more.",
			"这次运行只做一个任务阶段。完成后：wd2law done \"总结\"（第一阶段加 --check all，会运行构建和测试并把任务交给下一阶段）；后续阶段不通过：wd2law team review <任务> --changes \"需要修改什么\"。然后结束：有新工作时 wd2law 会再次启动你。"))
	} else if m.Role == lt.first() {
		w("- %s\n", e.t("When your stage of the task is done: wd2law done \"summary\" --check all (runs build and tests, hands the task on, then gives you your next task).",
			"本阶段完成后：wd2law done \"总结\" --check all（运行构建和测试，把任务交给下一阶段，然后给你下一个任务）。"))
	} else {
		w("- %s\n", e.t("When your stage passes: wd2law done \"summary\"; when it does not: wd2law team review <task> --changes \"what to fix\". Either way you then get your next task.",
			"本阶段通过：wd2law done \"总结\"；不通过：wd2law team review <任务> --changes \"需要修改什么\"。之后会给你下一个任务。"))
	}
	w("- %s\n", e.t("Questions or blockers: wd2law team msg lead \"...\" (or a teammate by id). Read messages: wd2law team inbox.",
		"有问题或被阻塞：wd2law team msg lead \"...\"（或按 id 发给队友）。读消息：wd2law team inbox。"))
	if one {
		w("- %s\n", e.t("Stay inside your task's scope. When wd2law says you have no task, stop.", "不要超出任务范围。wd2law 提示你没有任务时就结束。"))
	} else {
		w("- %s\n", e.t("Stay inside your task's scope. When wd2law says you have no task, run `wd2law team inbox --wait 10m` once; if nothing comes, stop.",
			"不要超出任务范围。wd2law 提示你没有任务时，运行一次 `wd2law team inbox --wait 10m`；仍然没有就结束。"))
	}
	var team []string
	for _, o := range lt.Members {
		if o.Status != "stopped" {
			team = append(team, fmt.Sprintf("%s (%s)", o.ID, o.Role))
		}
	}
	w(e.t("Team: lead, %s.\n", "团队：lead、%s。\n"), strings.Join(team, ", "))
	out := b.String()
	_ = store.WriteFileRaw(filepath.Join(liveDir(s, lt.ID), "briefs", m.ID+".md"), []byte(out))
	return out
}

func teamWake(e *Env, s *store.Store, lt *liveTeam, id string) error {
	m := lt.member(id)
	if m == nil {
		return fmt.Errorf("%s %q", e.t("no such member", "没有这个成员"), id)
	}
	if m.Launch == "host" {
		printHostSpawn(e, s, lt, m)
		return nil
	}
	var lerr error
	_, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		mm := l.member(id)
		if mm.Status == "stopped" {
			return fmt.Errorf("%s %s", id, e.t("is stopped", "已停止"))
		}
		writeBrief(e, s, l, mm)
		lerr = launchMember(s, l, mm)
		return nil
	})
	if err != nil {
		return err
	}
	if lerr != nil {
		return lerr
	}
	return reportAdded(e, s, id)
}

// teamAssign gives a task's stage to a member, taking it from its previous owner.
func teamAssign(e *Env, s *store.Store) error {
	lt, err := needLead(e, s)
	if err != nil {
		return err
	}
	id, mid := strings.ToUpper(e.pos(0)), e.pos(1)
	if id == "" || mid == "" {
		return badUsage("assign needs <task> <member>")
	}
	m := lt.member(mid)
	if m == nil || m.Status == "stopped" {
		return fmt.Errorf("%s %q", e.t("no such active member", "没有这个活动成员"), mid)
	}
	if lt.task(id) == nil {
		if _, err := addScope(e, s, lt, []string{id}); err != nil {
			return err
		}
	}
	stage := e.Args.Str("stage")
	if stage == "" {
		stage = m.Role
	}
	if !hasString(lt.Pipeline, stage) {
		return fmt.Errorf("%s %q: %s", e.t("not a pipeline stage", "不是流水线阶段"), stage, strings.Join(lt.Pipeline, "→"))
	}
	var prev *liveMember
	var wakeErr string
	lt, err = updateLive(s, lt.ID, func(l *liveTeam) error {
		t := l.task(id)
		if t.Stage == stageDone {
			return fmt.Errorf("%s %s", id, e.t("is already merged", "已合并"))
		}
		old := t.Owners[stage]
		t.setOwner(stage, mid)
		if old != "" && old != mid {
			if o := l.member(old); o != nil {
				if o.Task == id {
					o.Task, o.Status = "", "idle"
					cp := *o
					prev = &cp
				}
				if o.Last != "" {
					t.note(old, e.t("handoff: ", "交接：")+o.Last)
				}
				_, _ = sendMail(s, l, "lead", old, fmt.Sprintf(e.t("%s (%s) is reassigned to %s.", "%s（%s）已改派给 %s。"), id, stage, mid), 0)
			}
		}
		if t.Stage == stage {
			_, _ = sendMail(s, l, "lead", mid, fmt.Sprintf(e.t("%s %s (%s) is yours: run `wd2law team next`.", "%s %s（%s）分派给你：运行 `wd2law team next`。"), id, t.Title, stage), 0)
			wakeErr = wake(s, l, mid)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if prev != nil && currentBranch(prev.Worktree) == lt.task(id).Branch {
		if gitStatusShort(prev.Worktree) == "" {
			_, _ = runGit(prev.Worktree, "checkout", prev.Branch)
		} else {
			fmt.Fprintf(e.Err, "⚠ %s %s %s\n", prev.ID, e.t("still has uncommitted changes on", "在以下分支上仍有未提交改动："), lt.task(id).Branch)
		}
	}
	_ = s.EmitMeta("team.assign", id, "", mid, stage, map[string]string{"team": lt.ID})
	writeTeamRecord(s, lt)
	e.printf("%s %s → %s\n", id, stage, mid)
	if wakeErr != "" {
		fmt.Fprintf(e.Err, "⚠ %s\n", wakeErr)
	}
	return nil
}

// ---------- messages ----------

func teamMsg(e *Env, s *store.Store) error {
	lt, me := teamOf(s)
	if lt == nil {
		return fmt.Errorf("%s", e.t("not in a team here", "这里不在团队中"))
	}
	to := e.pos(0)
	text := strings.TrimSpace(strings.Join(e.Args.Pos[min(1, len(e.Args.Pos)):], " "))
	if v := e.Args.Str("msg"); v != "" {
		text = v
	}
	if to == "" || text == "" {
		return badUsage("msg needs <member|lead|@all> \"text\"")
	}
	if to != "lead" && to != "@all" && lt.member(to) == nil {
		return fmt.Errorf("%s %q", e.t("no such member", "没有这个成员"), to)
	}
	re := 0
	fmt.Sscan(strings.TrimPrefix(e.Args.Str("re"), "m"), &re)
	var m mailMsg
	var werr []string
	_, err := updateLive(s, lt.ID, func(l *liveTeam) error {
		var err error
		if m, err = sendMail(s, l, me, to, text, re); err != nil {
			return err
		}
		if me != "lead" {
			l.act(l.member(me), "msg", "", me, to, text)
		}
		for _, o := range l.Members {
			if o.ID == to || (to == "@all" && o.ID != me) {
				if w := wake(s, l, o.ID); w != "" {
					werr = append(werr, w)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if me == "lead" {
		_ = s.EmitMeta("team.msg", lt.ID, "lead", to, oneLine(text, 80), map[string]string{"team": lt.ID})
	}
	e.printf("m%d → %s\n", m.ID, to)
	for _, w := range werr {
		fmt.Fprintf(e.Err, "⚠ %s\n", w)
	}
	return nil
}

func teamInbox(e *Env, s *store.Store) error {
	lt, me := teamOf(s)
	if lt == nil {
		return fmt.Errorf("%s", e.t("not in a team here", "这里不在团队中"))
	}
	wait := time.Duration(0)
	if e.Args.Has("wait") {
		wait = waitDuration(e.Args.Str("wait"), 10*time.Minute)
	}
	deadline := time.Now().Add(wait)
	var msgs, un []mailMsg
	var todo []string
	for {
		var err error
		if lt, err = loadLive(s, lt.ID); err != nil {
			return err
		}
		msgs = readMail(s, lt.ID)
		un = unread(lt, msgs, me)
		if me == "lead" {
			leadSync(s)
			todo = leadTodo(e, s, lt)
		} else if m := lt.member(me); m != nil && m.Task == "" {
			if t := firstAssignment(lt, m, false); t != nil {
				todo = []string{fmt.Sprintf(e.t("%s is ready for you: `wd2law team next`", "%s 已可开始：`wd2law team next`"), t.ID)}
			}
		}
		if len(un) > 0 || len(todo) > 0 || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(pollEvery)
	}
	show := un
	if e.Args.Bool("all") {
		show = mailFor(msgs, me)
	}
	if e.Args.Bool("json") {
		if show == nil {
			show = []mailMsg{}
		}
		if err := e.jsonOut(map[string]any{"messages": show, "todo": todo}); err != nil {
			return err
		}
	} else {
		for _, m := range show {
			e.printf("%s\n", mailLine(m))
		}
		for _, t := range todo {
			e.printf("→ %s\n", t)
		}
		if len(show) == 0 && len(todo) == 0 {
			e.printf("%s\n", e.t("no new messages", "没有新消息"))
		}
	}
	if len(un) > 0 {
		last := un[len(un)-1].ID
		_, err := updateLive(s, lt.ID, func(l *liveTeam) error {
			if l.Read[me] < last {
				l.Read[me] = last
			}
			if m := l.member(me); m != nil {
				m.Beat = store.NowStr()
			}
			return nil
		})
		return err
	}
	return nil
}

// pollEvery is how often waiting commands look for news (tests shorten it).
var pollEvery = 2 * time.Second

// ---------- board ----------

func printTasks(e *Env, lt *liveTeam) {
	for _, t := range lt.Tasks {
		owner := t.Owners[t.Stage]
		where := t.Stage
		switch t.Stage {
		case stageDone:
			where = "done " + t.Merged
		case stageMerge:
			where = e.t("ready to merge", "待合并")
		default:
			if owner != "" {
				where += "@" + owner
			} else if lt.depsDone(t) {
				where += e.t(" (no member)", "（无成员）")
			} else {
				wait := append(append([]string{}, t.Deps...), lt.crossWait(t)...)
				where += e.t(" (waits on ", "（等待 ") + strings.Join(wait, ",") + e.t(")", "）")
			}
		}
		if t.Rounds > 0 {
			where += fmt.Sprintf(e.t(" · round %d", " · 第 %d 轮"), t.Rounds+1)
		}
		e.printf("  %-8s %-24s %s\n", t.ID, where, oneLine(t.Title, 60))
	}
}

func printBoard(e *Env, s *store.Store, lt *liveTeam) {
	e.printf("team %s · %s · %s %s · %s %s\n", lt.ID, oneLine(lt.Goal, 60), lt.Mode, strings.Join(lt.Pipeline, "→"), e.t("branch", "分支"), lt.Branch)
	for _, m := range lt.Members {
		run := m.Launch
		if m.running() {
			run += fmt.Sprintf(" pid %d", m.PID)
		}
		line := fmt.Sprintf("  %-6s %-7s %-12s %-8s %s", m.ID, m.Role, m.Agent, m.Status, run)
		if m.Task != "" {
			line += " · " + m.Task
		}
		if m.Beat != "" {
			line += " · " + short(m.Beat)
		}
		if m.Last != "" {
			line += " · " + oneLine(m.Last, 60)
		}
		e.printf("%s\n", line)
	}
	if len(lt.Members) == 0 {
		e.printf("  %s\n", e.t("no members yet: `wd2law team staff` builds them from the ready tasks", "还没有成员：`wd2law team staff` 会按就绪任务组建"))
	}
	printTasks(e, lt)
	for _, t := range leadTodo(e, s, lt) {
		e.printf("→ %s\n", t)
	}
}

// firstAssignment is the task a member would pick next: its current one, else the
// first ready task whose current stage it owns (or, with free, no one owns).
func firstAssignment(lt *liveTeam, m *liveMember, free bool) *liveTask {
	if m.Task != "" {
		if t := lt.task(m.Task); t != nil && t.Stage == m.Role && t.Owners[m.Role] == m.ID {
			return t
		}
	}
	for _, t := range lt.Tasks {
		if t.Stage == m.Role && t.Owners[m.Role] == m.ID && lt.depsDone(t) {
			return t
		}
	}
	if !free {
		return nil
	}
	busy := map[string]bool{}
	for _, o := range lt.Members {
		if o.Task != "" {
			busy[o.Task] = true
		}
	}
	var pick *liveTask
	for _, t := range lt.Tasks {
		if t.Stage == m.Role && t.Owners[m.Role] == "" && lt.depsDone(t) && !busy[t.ID] &&
			(pick == nil || store.PrioRank(t.Prio) < store.PrioRank(pick.Prio)) {
			pick = t
		}
	}
	return pick
}

// leadTodo lists what waits on the lead.
func leadTodo(e *Env, s *store.Store, lt *liveTeam) []string {
	var out []string
	if n := len(unread(lt, readMail(s, lt.ID), "lead")); n > 0 {
		out = append(out, fmt.Sprintf(e.t("%d unread message(s): `wd2law team inbox`", "%d 条未读消息：`wd2law team inbox`"), n))
	}
	var merge []string
	done := 0
	waiting := map[string]bool{}
	for _, t := range lt.Tasks {
		switch {
		case t.Stage == stageDone:
			done++
		case t.Stage == stageMerge:
			merge = append(merge, t.ID)
		case !lt.depsDone(t):
			// a task held back by another repo: say where it waits and what
			// to run there, instead of leaving the lead to work it out
			for _, d := range t.Cross {
				st := "?"
				if lt.store != nil {
					st = lt.store.DepStatus(d)
				}
				if st == store.TaskDone || st == store.TaskDropped {
					continue
				}
				key := t.ID + "|" + d
				if waiting[key] {
					continue
				}
				waiting[key] = true
				out = append(out, fmt.Sprintf(e.t("%s waits on %s [%s], another repo: %s",
					"%s 在等另一个仓库的 %s [%s]：%s"), t.ID, d, st, crossRepoCmd(s, d)))
			}
		case t.Owners[t.Stage] == "" && !lt.Auto:
			out = append(out, fmt.Sprintf(e.t("%s (%s) has no member: `wd2law team staff` builds one from the ready tasks; start its brief with your own agent's native subagent tool — all waiting briefs in the same turn",
				"%s（%s）没有成员：`wd2law team staff` 会按就绪任务组建成员；用你自己 agent 的原生 subagent 同一轮启动所有等待的简报"), t.ID, t.Stage))
		}
	}
	if len(merge) > 0 {
		out = append(out, fmt.Sprintf(e.t("ready to merge: %s (`wd2law team merge`)", "待合并：%s（`wd2law team merge`）"), strings.Join(merge, ", ")))
	}
	for _, m := range lt.Members {
		if m.Status == "stopped" || m.running() || m.Status == "queued" {
			continue
		}
		t := firstAssignment(lt, m, lt.Auto)
		if t == nil {
			continue
		}
		if m.Launch == "self" {
			if lt.Open {
				continue // the loop starts it
			}
			if m.Status != "new" || m.Launches > 0 {
				out = append(out, fmt.Sprintf(e.t("%s has work (%s) but its agent is not running: `wd2law team wake %s`", "%s 有工作（%s）但它的 agent 没有在运行：`wd2law team wake %s`"), m.ID, t.ID, m.ID))
			}
		} else if m.Task == "" {
			out = append(out, fmt.Sprintf(e.t("%s (started by you) has work (%s): tell it to run `wd2law team next`, or `wd2law spawn %s` again",
				"%s（由你启动）有工作（%s）：让它运行 `wd2law team next`，或再次 `wd2law spawn %s`"), m.ID, t.ID, m.ID))
		}
	}
	if len(lt.Tasks) > 0 && done == len(lt.Tasks) && !lt.Open {
		out = append(out, e.t("every task is merged: `wd2law done \"summary\"` closes the team", "所有任务都已合并：`wd2law done \"总结\"` 结束团队"))
	}
	return out
}

// ---------- the lead's records ----------

// leadSync applies what members did to the lead's records (it is their only
// writer) and starts queued members. It runs whenever the lead's checkout runs wd2law.
func leadSync(s *store.Store) {
	team, me := s.TeamCtx()
	if team == "" || me != "lead" || s.Member {
		return
	}
	lt, err := loadLive(s, team)
	if err != nil {
		return
	}
	queued := false
	for _, m := range lt.Members {
		queued = queued || m.Status == "queued"
	}
	if lt.Applied < lastAct(lt) || queued {
		lt, err = updateLive(s, team, func(l *liveTeam) error {
			for _, a := range l.Log {
				if a.Seq > l.Applied {
					applyAct(s, l, a)
					l.Applied = a.Seq
				}
			}
			launchQueued(s, l)
			return nil
		})
		if err != nil {
			return
		}
	}
	writeTeamRecord(s, lt)
}

func lastAct(lt *liveTeam) int {
	if len(lt.Log) == 0 {
		return 0
	}
	return lt.Log[len(lt.Log)-1].Seq
}

// applyAct records one member activity: an event, and the task's stage, status and notes.
func applyAct(s *store.Store, lt *liveTeam, a teamAct) {
	meta := map[string]string{"team": lt.ID, "member": a.Member}
	note := a.Note
	if a.Kind == "msg" {
		note = oneLine(note, 80)
	}
	id := a.Task
	if id == "" {
		id = lt.ID
	}
	_ = s.EmitAt(a.TS, s.MemberID(), a.Actor, "team."+a.Kind, id, a.From, a.To, note, meta)
	if a.Task == "" || a.Kind == "msg" {
		return
	}
	t, err := s.Task(a.Task)
	if err != nil {
		return
	}
	who := lt.ID + "/" + a.Member
	if a.Note != "" && a.Kind != "pickup" {
		label := a.Kind
		if a.From != "" && a.To != "" {
			label += " " + a.From + "→" + a.To
		}
		t.Body = strings.TrimSpace(t.Body) + fmt.Sprintf("\n\n- %s %s: (%s) %s", short(a.TS), who, label, a.Note)
	}
	switch a.Kind {
	case "pickup", "submit", "approve", "changes":
		t.Stage = a.To
		to := store.TaskReview
		if a.To == lt.first() {
			to = store.TaskDoing
		}
		if lt0 := lt.task(a.Task); lt0 != nil && len(lt0.Commits) > 0 {
			for _, c := range lt0.Commits {
				if !hasString(t.Commits, c) {
					t.Commits = append(t.Commits, c)
				}
			}
		}
		if t.Status != to {
			_ = setTaskStatusMeta(s, t, to, oneLine(a.Kind+" "+who+" "+a.Note, 200), meta)
			return
		}
	}
	_ = s.SaveTask(t)
}

// writeTeamRecord keeps teams/<TM>.md's members in step with the live state.
func writeTeamRecord(s *store.Store, lt *liveTeam) {
	if s.Member {
		return
	}
	rec, err := s.Team(lt.ID)
	if err != nil {
		return
	}
	var ms []store.TeamMember
	for _, m := range lt.Members {
		ms = append(ms, store.TeamMember{ID: m.ID, Role: m.Role, Agent: m.Agent, Model: m.Model, Launch: m.Launch,
			Branch: m.Branch, Worktree: m.Worktree, Sessions: m.Sessions, Status: m.Status})
	}
	if string(store.MarshalYAML(ms)) == string(store.MarshalYAML(rec.Members)) {
		return
	}
	rec.Members = ms
	_ = s.SaveTeam(rec)
}

// teamLines is a short summary of the running teams, for status and handoffs.
func teamLines(e *Env, s *store.Store) []string {
	var out []string
	for _, id := range liveTeamIDs(s) {
		lt, err := loadLive(s, id)
		if err != nil {
			continue
		}
		st := map[string]int{}
		for _, t := range lt.Tasks {
			st[t.Stage]++
		}
		keys := make([]string, 0, len(st))
		for k := range st {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return stageOrder(lt, keys[i]) < stageOrder(lt, keys[j]) })
		var parts []string
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s %d", k, st[k]))
		}
		active := 0
		for _, m := range lt.Members {
			if m.Status != "stopped" {
				active++
			}
		}
		line := fmt.Sprintf("team %s · %s · %d %s · %s", lt.ID, oneLine(lt.Goal, 50), active, e.t("members", "名成员"), strings.Join(parts, " · "))
		if lt.Open {
			st := e.t("loop driver not running: `wd2law loop`", "loop 驱动器未运行：`wd2law loop`")
			switch L := loopOf(lt); {
			case L.Stopped:
				st = e.t("loop stopped", "loop 已停止")
			case L.Paused:
				st = e.t("loop paused", "loop 已暂停")
			case runnerAlive(L):
				st = e.t("loop running", "loop 运行中")
			}
			line += " · " + st
		}
		out = append(out, line)
	}
	return out
}

func stageOrder(lt *liveTeam, st string) int {
	for i, p := range lt.Pipeline {
		if p == st {
			return i
		}
	}
	if st == stageMerge {
		return 100
	}
	return 101
}
