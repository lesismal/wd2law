package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// wd2law loop drives a team without an agent in charge: each tick it applies
// what members did, records requirements, merges what passed every stage,
// keeps each role staffed and starts the agents that have work, one task stage
// per agent process. It is a plain loop: idle, it costs no tokens. All its state
// is the team's live state, so `loop --once` from cron or an agent's own loop
// does exactly what one tick of the long-running driver does.

func init() {
	reg("loop", `[<M>|<task>...] ["goal"] [--branch B] [--roles impl:2,review] [--agent A] [--model M] [--for 8h | --until 08:00] [--tick 30s] [--once] | status [--json] | stop [--now] | pause | resume | land [--into B]   run a team without a lead agent: merges, staffing and restarts are done by wd2law; agents only do task stages, one per process; integrates on loop/<TM> until you land it`, cmdLoop)
}

// loopState is the driver's part of a team's live state.
type loopState struct {
	PID     int               `json:"pid,omitempty"` // the running driver
	Host    string            `json:"host,omitempty"`
	Started string            `json:"started,omitempty"`
	Beat    string            `json:"beat,omitempty"` // last tick
	Ticks   int               `json:"ticks,omitempty"`
	Until   string            `json:"until,omitempty"`  // stop by then
	Agent   string            `json:"agent,omitempty"`  // agent of the members it adds
	Model   string            `json:"model,omitempty"`  // model of the members it adds
	Paused  bool              `json:"paused,omitempty"` // no new turns or merges
	Stop    string            `json:"stop,omitempty"`   // asked to stop: graceful | now
	Stopped bool              `json:"stopped,omitempty"`
	Halted  map[string]string `json:"halted,omitempty"` // role → why no member is added for it (crash limit)
	Told    map[string]string `json:"told,omitempty"`   // notices already sent, by key
	Merged  int               `json:"merged,omitempty"`
	Turns   int               `json:"turns,omitempty"`
}

// turnRec is one line of turns.jsonl: one agent process of a member.
type turnRec struct {
	Member   string `json:"member"`
	Role     string `json:"role"`
	Task     string `json:"task,omitempty"`
	Started  string `json:"started"`
	Ended    string `json:"ended"`
	Progress bool   `json:"progress"`
	End      string `json:"end"` // exit | timeout | stopped
}

// progressActs are member actions that move work on; a turn without any is a failed one.
var progressActs = []string{"submit", "approve", "changes", "note", "msg"}

var loopActions = []string{"status", "stop", "pause", "resume", "land"}

func cmdLoop(e *Env) error {
	act := e.pos(0)
	if !hasString(loopActions, act) {
		return loopRun(e)
	}
	e.Args.Pos = e.Args.Pos[1:]
	s, err := e.open()
	if err != nil {
		return err
	}
	if act == "status" {
		return loopStatus(e, s)
	}
	lt, err := needLead(e, s)
	if err != nil {
		return err
	}
	switch act {
	case "stop":
		now := e.Args.Bool("now")
		var killed []string
		lt, err = updateLive(s, lt.ID, func(l *liveTeam) error {
			L := loopOf(l)
			L.Stop = "graceful"
			if now {
				L.Stop = "now"
				killed = stopTurns(s, l)
			}
			if !runnerAlive(L) && (now || runningCount(l) == 0) {
				L.Stop, L.Stopped = "", true
			}
			return nil
		})
		if err != nil {
			return err
		}
		_ = s.EmitMeta("loop.stop", lt.ID, "", "", e.t("asked to stop", "请求停止"), map[string]string{"now": strconv.FormatBool(now)})
		if len(killed) > 0 {
			e.printf("%s %s\n", e.t("stopped the agents of", "已停止这些成员的 agent："), strings.Join(killed, ", "))
		}
		switch {
		case lt.Loop.Stopped:
			e.printf("%s %s %s\n", e.t("loop", "loop"), lt.ID, e.t("stopped; `wd2law loop` starts it again", "已停止；`wd2law loop` 重新开始"))
		default:
			e.printf("%s %s %s\n", e.t("loop", "loop"), lt.ID, e.t("stops once the running turns end (`wd2law loop stop --now` stops them too)", "会在进行中的轮次结束后停止（`wd2law loop stop --now` 会立即停止它们）"))
		}
		return nil
	case "pause", "resume":
		pause := act == "pause"
		_, err = updateLive(s, lt.ID, func(l *liveTeam) error {
			L := loopOf(l)
			L.Paused = pause
			if !pause {
				L.Stopped, L.Stop, L.Halted = false, "", nil
				for _, m := range l.Members {
					m.Fails, m.Retry = 0, ""
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		_ = s.EmitMeta("loop."+act, lt.ID, "", "", "", nil)
		if pause {
			e.printf("%s\n", e.t("paused: running turns finish, nothing new starts and nothing is merged until `wd2law loop resume`", "已暂停：进行中的轮次会做完，在 `wd2law loop resume` 之前不开始新轮次、不合并"))
		} else {
			e.printf("%s\n", e.t("resumed (crash counts cleared)", "已恢复（崩溃计数已清零）"))
		}
		return nil
	case "land":
		return loopLand(e, s, lt)
	}
	return nil
}

// loopOf returns the team's loop state, creating it.
func loopOf(lt *liveTeam) *loopState {
	if lt.Loop == nil {
		lt.Loop = &loopState{}
	}
	return lt.Loop
}

func hostName() string {
	h, _ := os.Hostname()
	return h
}

// runnerAlive reports whether another driver runs this team.
func runnerAlive(L *loopState) bool {
	if L == nil || L.PID == 0 {
		return false
	}
	if L.Host != hostName() {
		t, ok := store.ParseTime(L.Beat)
		return ok && time.Since(t) < 2*time.Minute
	}
	return L.PID != os.Getpid() && procAlive(L.PID)
}

func runningCount(lt *liveTeam) int {
	n := 0
	for _, m := range lt.Members {
		if m.running() {
			n++
		}
	}
	return n
}

// loopRun starts (or takes over) a loop's team and drives it.
func loopRun(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	once := a.Bool("once")
	lt, me := teamOf(s)
	if lt != nil && me != "lead" {
		return fmt.Errorf("%s %s/%s; %s", e.t("this checkout is member", "这个工作目录是成员"), lt.ID, me, e.t("run the loop from the lead's checkout", "请在主管的工作目录运行 loop"))
	}
	if lt == nil {
		if lt, err = loopCreate(e, s); err != nil {
			return err
		}
	} else if len(a.Pos) > 0 {
		added, err := addScope(e, s, lt, a.Pos)
		if err != nil {
			return err
		}
		if len(added) > 0 {
			e.printf("%s %s\n", e.t("added to the team:", "已加入团队："), strings.Join(added, ", "))
		}
	}
	until, err := loopUntil(a)
	if err != nil {
		return err
	}
	roles, err := parseRoles(a.Str("roles"))
	if err != nil {
		return err
	}
	var stopped bool
	lt, err = updateLive(s, lt.ID, func(l *liveTeam) error {
		L := loopOf(l)
		if runnerAlive(L) {
			return fmt.Errorf("%s %s (pid %d %s %s)", e.t("a driver already runs team", "已有驱动器在运行团队"), l.ID, L.PID, e.t("on", "于"), L.Host)
		}
		if once && L.Stopped {
			stopped = true
			return nil
		}
		l.Open = true
		if until != "" {
			L.Until = until
		}
		for r, n := range roles {
			if l.Roles == nil {
				l.Roles = map[string]int{}
			}
			l.Roles[r] = n
		}
		if v := store.CanonicalAgent(a.Str("agent")); v != "" {
			L.Agent = v
		}
		if v := a.Str("model"); v != "" {
			L.Model = v
		}
		if !once {
			L.Stopped, L.Stop = false, ""
		}
		L.PID, L.Host, L.Beat = os.Getpid(), hostName(), store.NowStr()
		if !once {
			L.Started = L.Beat
		}
		return nil
	})
	if err != nil {
		return err
	}
	if stopped {
		e.printf("%s %s %s\n", e.t("loop", "loop"), lt.ID, e.t("is stopped: `wd2law loop resume` (or a foreground `wd2law loop`) starts it again", "已停止：`wd2law loop resume`（或前台运行 `wd2law loop`）重新开始"))
		return nil
	}
	defer func() {
		_, _ = updateLive(s, lt.ID, func(l *liveTeam) error {
			if L := loopOf(l); L.PID == os.Getpid() {
				L.PID = 0
			}
			return nil
		})
	}()
	if !once {
		_ = s.EmitMeta("loop.start", lt.ID, "", "", lt.Goal, map[string]string{"branch": lt.Branch, "until": lt.Loop.Until})
		e.printf("loop %s · %s · %s %s · %s\n", lt.ID, lt.Goal, e.t("integration branch", "集成分支"), lt.Branch,
			e.t("Ctrl-C stops the driver; members finish their turn", "Ctrl-C 停止驱动器；成员会做完当前轮次"))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	tick := waitDuration(a.Str("tick"), 30*time.Second)
	for {
		exit, err := loopTick(e, s, lt.ID)
		if err != nil {
			return err
		}
		if exit || once {
			return nil
		}
		if !loopWait(ctx, s, lt.ID, tick) {
			e.printf("%s\n", e.t("driver stopped; members finish their turn; `wd2law loop` continues", "驱动器已停止；成员会做完当前轮次；`wd2law loop` 可继续"))
			return nil
		}
	}
}

// loopCreate starts an open team on a new integration branch loop/<TM>.
func loopCreate(e *Env, s *store.Store) (*liveTeam, error) {
	base := currentBranch(s.Root)
	if base == "" || base == "HEAD" {
		return nil, fmt.Errorf("%s", e.t("check out a branch first (HEAD is detached)", "请先检出一个分支（当前 HEAD 处于分离状态）"))
	}
	if len(e.Args.Pos) == 0 && nextTask(s) == nil {
		e.Args.Pos = []string{e.t("requirements queue", "需求队列")}
	}
	if e.Args.flags == nil {
		e.Args.flags = map[string][]string{}
	}
	if e.Args.Str("branch") == "" {
		e.Args.flags["branch"] = []string{"loop/" + nextTeamID(s)}
	}
	e.Args.flags["auto"] = []string{}
	var out bytes.Buffer
	sub := *e
	sub.Out = &out
	if err := teamLead(&sub); err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	e.printf("%s\n", lines[0])
	for _, l := range lines[1:] {
		if strings.HasPrefix(l, "⚠") {
			e.printf("%s\n", l)
		}
	}
	lt, _ := teamOf(s)
	if lt == nil {
		return nil, fmt.Errorf("team not created")
	}
	return updateLive(s, lt.ID, func(l *liveTeam) error {
		l.Open, l.Auto = true, true
		if base != l.Branch {
			l.Base = base
		}
		return nil
	})
}

func loopUntil(a Args) (string, error) {
	if v := a.Str("for"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return "", badUsage("--for wants a duration such as 8h")
		}
		return store.Now().Add(d).Format(time.RFC3339), nil
	}
	v := a.Str("until")
	if v == "" {
		return "", nil
	}
	if t, ok := store.ParseTime(v); ok {
		return t.Format(time.RFC3339), nil
	}
	c, err := time.Parse("15:04", v)
	if err != nil {
		return "", badUsage("--until wants HH:MM or a date-time")
	}
	now := store.Now()
	t := time.Date(now.Year(), now.Month(), now.Day(), c.Hour(), c.Minute(), 0, 0, now.Location())
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t.Format(time.RFC3339), nil
}

// parseRoles reads "impl:2,review" into role → count.
func parseRoles(v string) (map[string]int, error) {
	out := map[string]int{}
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		name, num, found := strings.Cut(p, ":")
		n := 1
		if found {
			k, err := strconv.Atoi(num)
			if err != nil || k < 0 {
				return nil, badUsage("--roles wants role:count, e.g. impl:2,review")
			}
			n = k
		}
		out[strings.ToLower(name)] = n
	}
	return out, nil
}

func loopConv(s *store.Store, k string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(s.Project.Conventions[k]); err == nil && d > 0 {
		return d
	}
	return def
}

func crashLimit(s *store.Store) int {
	if n, err := strconv.Atoi(s.Project.Conventions["team_crash_limit"]); err == nil && n > 0 {
		return n
	}
	return 3
}

// oneTurn reports whether a member's process does one task stage and exits:
// true in a loop's team unless conventions.team_turn_tasks says otherwise.
func oneTurn(s *store.Store, lt *liveTeam) bool {
	return lt.Open && s.Project.Conventions["team_turn_tasks"] != "0" && s.Project.Conventions["team_turn_tasks"] != "many"
}

// loopWait sleeps until the next tick or until something happens in the team.
func loopWait(ctx context.Context, s *store.Store, id string, tick time.Duration) bool {
	sig := func() string {
		lt, err := loadLive(s, id)
		if err != nil {
			return ""
		}
		return fmt.Sprintf("%d/%d/%d/%v", lt.Seq, runningCount(lt), len(lt.Intake), lt.Loop != nil && (lt.Loop.Stop != "" || lt.Loop.Paused))
	}
	was := sig()
	deadline := time.Now().Add(tick)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(pollEvery):
		}
		if sig() != was {
			return true
		}
	}
	return true
}

// loopTick does one round of the driver's work. It reports whether the loop ended.
func loopTick(e *Env, s *store.Store, id string) (bool, error) {
	leadSync(s)
	ended := loopTurns(e, s, id)
	lt, err := loadLive(s, id)
	if err != nil {
		return false, err
	}
	L := loopOf(lt)
	for _, t := range ended {
		e.printf("· %s\n", t)
	}
	if L.Stopped {
		return true, nil
	}
	// stopping
	if L.Stop == "" && L.Until != "" {
		if t, ok := store.ParseTime(L.Until); ok && !store.Now().Before(t) {
			lt, _ = updateLive(s, id, func(l *liveTeam) error { loopOf(l).Stop = "graceful"; return nil })
			L = lt.Loop
			e.printf("%s\n", e.t("time is up: no new turns; stopping once the running ones end", "时间到：不再开始新轮次；进行中的轮次结束后停止"))
		}
	}
	if L.Stop != "" {
		if L.Stop == "now" {
			lt, _ = updateLive(s, id, func(l *liveTeam) error { stopTurns(s, l); return nil })
		}
		if runningCount(lt) > 0 {
			return false, beat(s, id)
		}
		lt, err = updateLive(s, id, func(l *liveTeam) error {
			L := loopOf(l)
			L.Stop, L.Stopped = "", true
			return nil
		})
		if err != nil {
			return true, err
		}
		_ = s.EmitMeta("loop.stop", id, "", "stopped", "", nil)
		writeTeamRecord(s, lt)
		e.printf("%s %s %s · %s\n", e.t("loop", "loop"), id, e.t("stopped", "已停止"), loopSummary(e, lt))
		return true, nil
	}
	if L.Paused {
		return false, beat(s, id)
	}
	// requirements, and tasks added to the team's milestones since the last tick
	for _, l := range loopIntake(e, s, id) {
		e.printf("· %s\n", l)
	}
	if lt, err = loadLive(s, id); err == nil {
		for _, idTask := range refreshScope(s, lt) {
			e.printf("· %s %s\n", e.t("took in", "纳入"), idTask)
		}
	}
	if lt, err = loadLive(s, id); err != nil {
		return false, err
	}
	// merges
	if lt, err = loadLive(s, id); err != nil {
		return false, err
	}
	if hasStage(lt, stageMerge) {
		if br := currentBranch(s.Root); br != lt.Branch || gitStatusShort(s.Root) != "" {
			tellLead(e, s, id, "merge-blocked", e.t("tasks wait to merge, but the lead's checkout is not clean on "+lt.Branch+": the loop cannot merge until it is",
				"有任务等待合并，但主管的工作目录不在 "+lt.Branch+" 上或有未提交改动：清理之前 loop 无法合并"))
		} else {
			sub := *e
			sub.Args = Args{flags: map[string][]string{}}
			before := doneCount(lt)
			if err := teamMerge(&sub, s, lt, nil); err != nil {
				e.printf("⚠ merge: %v\n", err)
			}
			if lt, err = loadLive(s, id); err == nil {
				if n := doneCount(lt) - before; n > 0 {
					_, _ = updateLive(s, id, func(l *liveTeam) error { loopOf(l).Merged += n; return nil })
				}
			}
			for _, rid := range syncRequests(s) {
				e.printf("· %s\n", fmt.Sprintf(e.t("%s done: all its tasks are merged", "%s 已完成：它的任务都已合并"), rid))
			}
		}
	}
	// staffing and turns
	for _, l := range loopStaff(e, s, id) {
		e.printf("· %s\n", l)
	}
	var started []string
	lt, err = updateLive(s, id, func(l *liveTeam) error {
		now := store.Now()
		for _, m := range l.Members {
			if m.Launch != "self" || m.Status == "stopped" || m.running() {
				continue
			}
			if t, ok := store.ParseTime(m.Retry); ok && now.Before(t) {
				continue
			}
			t := firstAssignment(l, m, true)
			if t == nil {
				continue
			}
			writeBrief(e, s, l, m)
			m.TurnTask = t.ID
			if err := launchMember(s, l, m); err != nil {
				tellLeadIn(s, l, "launch-"+m.ID, fmt.Sprintf("%s: %v", m.ID, err))
				continue
			}
			if m.running() {
				started = append(started, fmt.Sprintf("%s (%s %s)", m.ID, m.Role, t.ID))
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if len(started) > 0 {
		e.printf("· %s %s\n", e.t("started", "已启动"), strings.Join(started, ", "))
	}
	writeTeamRecord(s, lt)
	return false, beat(s, id)
}

func beat(s *store.Store, id string) error {
	_, err := updateLive(s, id, func(l *liveTeam) error {
		L := loopOf(l)
		L.Ticks++
		L.Beat = store.NowStr()
		return nil
	})
	return err
}

func hasStage(lt *liveTeam, st string) bool {
	for _, t := range lt.Tasks {
		if t.Stage == st {
			return true
		}
	}
	return false
}

func doneCount(lt *liveTeam) int {
	n := 0
	for _, t := range lt.Tasks {
		if t.Stage == stageDone {
			n++
		}
	}
	return n
}

// tellLead sends the lead a message once per key (again only when the text changes).
func tellLead(e *Env, s *store.Store, id, key, text string) {
	_, _ = updateLive(s, id, func(l *liveTeam) error { tellLeadIn(s, l, key, text); return nil })
}

func tellLeadIn(s *store.Store, l *liveTeam, key, text string) {
	L := loopOf(l)
	if L.Told[key] == text {
		return
	}
	if L.Told == nil {
		L.Told = map[string]string{}
	}
	L.Told[key] = text
	_, _ = sendMail(s, l, "loop", "lead", text, 0)
}

// loopTurns closes the turns whose agent exited, stops the ones past
// team_turn_timeout, and backs off or halts members whose turns keep failing.
func loopTurns(e *Env, s *store.Store, id string) []string {
	var out []string
	var recs []turnRec
	timeout := loopConv(s, "team_turn_timeout", 45*time.Minute)
	backoff := loopConv(s, "team_retry", time.Minute)
	limit := crashLimit(s)
	_, err := updateLive(s, id, func(l *liveTeam) error {
		now := store.Now()
		for _, m := range l.Members {
			if m.Launch != "self" || m.PID == 0 {
				continue
			}
			if m.running() {
				if t, ok := store.ParseTime(m.Started); ok && now.Sub(t) > timeout && m.Kill == "" {
					_ = procStop(m.PID)
					m.Kill = "timeout"
					out = append(out, fmt.Sprintf(e.t("%s ran past %s: stopped", "%s 运行超过 %s：已停止"), m.ID, timeout))
				}
				continue
			}
			progress := m.Progress > m.TurnFrom
			end := "exit"
			if m.Kill != "" {
				end = m.Kill
			}
			if m.Status == "stopped" {
				end = "stopped"
			}
			task := m.Task
			if task == "" {
				task = m.TurnTask
			}
			recs = append(recs, turnRec{Member: m.ID, Role: m.Role, Task: task, Started: m.Started, Ended: store.NowStr(), Progress: progress, End: end})
			m.PID, m.Kill = 0, ""
			loopOf(l).Turns++
			if progress || end == "stopped" {
				m.Fails, m.Retry = 0, ""
				continue
			}
			m.Fails++
			if m.Fails >= limit {
				freed := strings.Join(haltMember(s, l, m, fmt.Sprintf(e.t("%s ended %d turns in a row without progress (last: %s): stopped it", "%s 连续 %d 个轮次没有进展（最后一次：%s）：已停止它"), m.ID, m.Fails, end)), ",")
				if freed == "" {
					freed = task
				}
				out = append(out, fmt.Sprintf(e.t("%s halted after %d failed turns; %s is free again", "%s 连续 %d 个轮次失败，已停止；%s 重新待分派"), m.ID, m.Fails, orDash(freed)))
				continue
			}
			wait := backoff << (m.Fails - 1)
			m.Retry = now.Add(wait).Format(time.RFC3339)
			out = append(out, fmt.Sprintf(e.t("%s: turn ended without progress (%s), retry after %s", "%s：轮次没有进展就结束了（%s），%s 后重试"), m.ID, end, wait))
		}
		return nil
	})
	if err != nil {
		return nil
	}
	if len(recs) > 0 {
		appendTurns(s, id, recs)
	}
	return out
}

func orDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

// haltMember stops a member whose turns keep failing, frees its task for
// another member of the role, keeps the loop from adding more of that role
// until `loop resume`, and tells the lead.
func haltMember(s *store.Store, l *liveTeam, m *liveMember, why string) []string {
	var freed []string
	for _, t := range l.Tasks {
		for st, o := range t.Owners {
			if o == m.ID && t.Stage != stageDone {
				t.Owners[st] = ""
				freed = append(freed, t.ID)
			}
		}
	}
	m.Status, m.Task = "stopped", ""
	L := loopOf(l)
	if L.Halted == nil {
		L.Halted = map[string]string{}
	}
	L.Halted[m.Role] = why
	_, _ = sendMail(s, l, "loop", "lead", why+" · `wd2law loop resume` lets the loop add "+m.Role+" members again", 0)
	_ = s.EmitMeta("loop.halt", l.ID, "", m.ID, why, map[string]string{"role": m.Role, "tasks": strings.Join(freed, ",")})
	return freed
}

// stopTurns stops every running agent of the team; it returns their members.
func stopTurns(s *store.Store, l *liveTeam) []string {
	var out []string
	for _, m := range l.Members {
		if m.running() {
			_ = procStop(m.PID)
			m.Kill = "stopped"
			out = append(out, m.ID)
		}
	}
	return out
}

func appendTurns(s *store.Store, id string, recs []turnRec) {
	p := filepath.Join(liveDir(s, id), "turns.jsonl")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for _, r := range recs {
		b, _ := json.Marshal(r)
		_, _ = f.Write(append(b, '\n'))
	}
}

func readTurns(s *store.Store, id string) []turnRec {
	b, err := os.ReadFile(filepath.Join(liveDir(s, id), "turns.jsonl"))
	if err != nil {
		return nil
	}
	var out []turnRec
	for _, l := range strings.Split(string(b), "\n") {
		var r turnRec
		if json.Unmarshal([]byte(l), &r) == nil && r.Member != "" {
			out = append(out, r)
		}
	}
	return out
}

// loopStaff adds a member for each role whose work has fewer members than the
// loop keeps for it (--roles; one by default), one per role per tick.
func loopStaff(e *Env, s *store.Store, id string) []string {
	lt, err := loadLive(s, id)
	if err != nil {
		return nil
	}
	L := loopOf(lt)
	var out []string
	for _, role := range lt.Pipeline {
		if L.Halted[role] != "" {
			continue
		}
		want, ok := lt.Roles[role]
		if !ok {
			want = 1
		}
		have := 0
		for _, m := range lt.Members {
			if m.Role == role && m.Status != "stopped" {
				have++
			}
		}
		work := 0
		for _, t := range lt.Tasks {
			if t.Stage == role && lt.depsDone(t) {
				work++
			}
		}
		if work == 0 || have >= want || have >= work {
			continue
		}
		sub := *e
		sub.Args = Args{flags: map[string][]string{}}
		if L.Agent != "" {
			sub.Args.flags["agent"] = []string{L.Agent}
		}
		if L.Model != "" {
			sub.Args.flags["model"] = []string{L.Model}
		}
		m, err := teamAdd(&sub, s, lt, role, false)
		if err != nil {
			tellLead(e, s, id, "staff-"+role, fmt.Sprintf("loop could not add a %s member: %v", role, err))
			continue
		}
		out = append(out, fmt.Sprintf(e.t("added %s (%s, %s)", "已添加 %s（%s，%s）"), m.ID, role, m.Agent))
		if lt, err = loadLive(s, id); err != nil {
			return out
		}
	}
	return out
}

func loopSummary(e *Env, lt *liveTeam) string {
	L := loopOf(lt)
	return fmt.Sprintf(e.t("%d/%d tasks merged · %d merged by the loop · %d turns", "%d/%d 个任务已合并 · loop 合并 %d 个 · %d 个轮次"),
		doneCount(lt), len(lt.Tasks), L.Merged, L.Turns)
}

func loopStatus(e *Env, s *store.Store) error {
	lt, _ := teamOf(s)
	if lt == nil {
		for _, id := range liveTeamIDs(s) {
			if l, err := loadLive(s, id); err == nil && l.Open {
				lt = l
			}
		}
	}
	if lt == nil || !lt.Open {
		if e.Args.Bool("json") {
			return e.jsonOut(map[string]any{"loop": nil})
		}
		e.printf("%s\n", e.t("no loop: `wd2law loop [M|tasks] [\"goal\"]` starts one", "没有 loop：`wd2law loop [M|任务] [\"目标\"]` 开始一个"))
		return nil
	}
	L := loopOf(lt)
	state := "idle"
	switch {
	case runnerAlive(L) || L.PID == os.Getpid():
		state = "running"
	case L.Stopped:
		state = "stopped"
	}
	if L.Paused {
		state += ", paused"
	}
	if L.Stop != "" {
		state += ", stopping"
	}
	reqs := requestCounts(s)
	turns := readTurns(s, lt.ID)
	if e.Args.Bool("json") {
		return e.jsonOut(map[string]any{"loop": map[string]any{"team": lt.ID, "state": state, "driver": L, "branch": lt.Branch, "base": lt.Base,
			"tasks": len(lt.Tasks), "merged": doneCount(lt), "requests": reqs, "turns": turns, "members": lt.Members, "todo": leadTodo(e, s, lt)}})
	}
	e.printf("loop %s [%s] · %s · %s %s", lt.ID, state, lt.Goal, e.t("integration branch", "集成分支"), lt.Branch)
	if lt.Base != "" {
		e.printf(" → %s", lt.Base)
	}
	e.printf("\n")
	if L.Beat != "" {
		e.printf("  %s %s · %d ticks", e.t("last tick", "上次 tick"), shortTime(L.Beat), L.Ticks)
		if L.PID > 0 {
			e.printf(" · pid %d %s", L.PID, L.Host)
		}
		if L.Until != "" {
			e.printf(" · %s %s", e.t("until", "截止"), shortTime(L.Until))
		}
		e.printf("\n")
	}
	e.printf("  %s\n", loopSummary(e, lt))
	if len(reqs) > 0 {
		var parts []string
		for _, st := range store.ReqStatuses {
			if reqs[st] > 0 {
				parts = append(parts, fmt.Sprintf("%s %d", st, reqs[st]))
			}
		}
		e.printf("  %s %s\n", e.t("requests:", "需求："), strings.Join(parts, " · "))
	}
	fails := map[string]int{}
	for _, t := range turns {
		if !t.Progress {
			fails[t.Member]++
		}
	}
	for _, m := range lt.Members {
		run := ""
		if m.running() {
			run = " ▶ " + m.Task
		}
		e.printf("  %-8s %-7s %-8s %s %d · %s %d%s\n", m.ID, m.Role, m.Status, e.t("turns", "轮次"), m.Launches, e.t("failed", "失败"), fails[m.ID], run)
	}
	for r, why := range L.Halted {
		e.printf("  ⚠ %s: %s\n", r, why)
	}
	for _, t := range leadTodo(e, s, lt) {
		e.printf("→ %s\n", t)
	}
	return nil
}

func shortTime(v string) string {
	if t, ok := store.ParseTime(v); ok {
		return t.Format("01-02 15:04")
	}
	return v
}

// loopLand merges the integration branch into the base branch, in a
// temporary worktree, then fast-forwards the integration branch to it. No push.
func loopLand(e *Env, s *store.Store, lt *liveTeam) error {
	into := e.Args.Str("into")
	if into == "" {
		into = lt.Base
	}
	if into == "" || into == lt.Branch {
		return badUsage("land needs the branch to merge into: --into main")
	}
	if L := loopOf(lt); runnerAlive(L) && !L.Paused {
		return fmt.Errorf("%s", e.t("the driver is running: `wd2law loop pause` (or stop) first", "驱动器正在运行：请先 `wd2law loop pause`（或 stop）"))
	}
	if !branchExists(s.Root, into) {
		return fmt.Errorf("%s %s", e.t("no branch", "没有分支"), into)
	}
	n, _ := strconv.Atoi(git(s.Root, "rev-list", "--count", into+".."+lt.Branch))
	if n == 0 {
		e.printf("%s %s %s\n", e.t("nothing to land:", "没有需要合入的内容："), into, e.t("already has every commit", "已包含所有提交"))
		return nil
	}
	for _, l := range strings.Split(git(s.Root, "worktree", "list", "--porcelain"), "\n") {
		if l == "branch refs/heads/"+into {
			return fmt.Errorf("%s %s %s: git merge --no-ff %s", into, e.t("is checked out in a worktree; merge there:", "已在某个 worktree 中检出；请在那里合并："), "", lt.Branch)
		}
	}
	tmp, err := os.MkdirTemp("", "wd2law-land-")
	if err != nil {
		return err
	}
	os.Remove(tmp)
	if out, err := runGit(s.Root, "worktree", "add", tmp, into); err != nil {
		return fmt.Errorf("git worktree add: %s", out)
	}
	defer func() { _, _ = runGit(s.Root, "worktree", "remove", "--force", tmp) }()
	msg := fmt.Sprintf("Land %s: %s (%s)", lt.ID, lt.Goal, lt.Branch)
	if out, err := runGit(tmp, "merge", "--no-ff", "--no-edit", "-m", msg, lt.Branch); err != nil {
		files := git(tmp, "diff", "--name-only", "--diff-filter=U")
		_, _ = runGit(tmp, "merge", "--abort")
		if files == "" {
			files = oneLine(out, 200)
		}
		return fmt.Errorf("%s %s: %s", e.t("landing conflicts with", "合入时冲突："), into, strings.ReplaceAll(files, "\n", ", "))
	}
	hash := headShort(tmp)
	if currentBranch(s.Root) == lt.Branch {
		if out, err := runGit(s.Root, "merge", "--ff-only", into); err != nil {
			e.printf("⚠ %s %s: %s\n", lt.Branch, e.t("not fast-forwarded", "未能快进"), oneLine(out, 200))
		}
	}
	_ = s.EmitMeta("loop.land", lt.ID, "", into, msg, map[string]string{"commit": hash, "commits": strconv.Itoa(n)})
	e.printf("%s %d %s %s %s %s (%s); %s\n", e.t("landed", "已合入"), n, e.t("commits of", "个提交，来自"), lt.Branch, e.t("into", "合入"), into, hash,
		e.t("not pushed", "未 push"))
	return nil
}

// requestCounts counts requests by status.
func requestCounts(s *store.Store) map[string]int {
	out := map[string]int{}
	rs, _ := s.Requests()
	for _, r := range rs {
		out[r.Status]++
	}
	return out
}

// sortRequests orders requests: open ones first, by priority, then id.
func sortRequests(rs []*store.Request) {
	rank := func(st string) int {
		for i, v := range store.ReqStatuses {
			if v == st {
				return i
			}
		}
		return len(store.ReqStatuses)
	}
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		if rank(a.Status) != rank(b.Status) {
			return rank(a.Status) < rank(b.Status)
		}
		if store.PrioRank(a.Prio) != store.PrioRank(b.Prio) {
			return store.PrioRank(a.Prio) < store.PrioRank(b.Prio)
		}
		return store.ReqNum(a.ID) < store.ReqNum(b.ID)
	})
}
