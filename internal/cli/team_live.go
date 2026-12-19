package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// A team's live state is in <git common dir>/wd2law/teams/<TM>/, which every
// worktree of the repository sees at once: team.json (members, tasks and their
// pipeline stages, the activity log the lead applies), mail.jsonl (messages),
// briefs/ and logs/. Every change happens under the shared lock.

// Member and task stages beyond the pipeline's own.
const (
	stageMerge = "merge" // passed every stage: waiting for the lead to merge
	stageDone  = "done"  // merged
)

type liveTeam struct {
	ID          string         `json:"id"`
	Goal        string         `json:"goal"`
	Mode        string         `json:"mode"`
	Pipeline    []string       `json:"pipeline"`
	Branch      string         `json:"branch"`    // integration branch, checked out in the lead's checkout
	LeadRoot    string         `json:"lead_root"` // the lead's checkout
	LeadSession string         `json:"lead_session"`
	Auto        bool           `json:"auto,omitempty"`
	CC          bool           `json:"cc"` // messages between members are copied to the lead
	Members     []*liveMember  `json:"members"`
	Tasks       []*liveTask    `json:"tasks"`
	Seq         int            `json:"seq"` // last id given to a message or an activity
	Log         []teamAct      `json:"log,omitempty"`
	Applied     int            `json:"applied"`        // last activity the lead applied to its records
	Read        map[string]int `json:"read,omitempty"` // reader → last message id read
	// A loop's team (wd2law loop): open stays running when its tasks are merged.
	Open   bool           `json:"open,omitempty"`
	Base   string         `json:"base,omitempty"`   // the branch `loop land` merges the integration branch into
	Roles  map[string]int `json:"roles,omitempty"`  // members the loop keeps per role
	Loop   *loopState     `json:"loop,omitempty"`   // the driver's state
	Intake []intakeReq    `json:"intake,omitempty"` // requirements members asked for, not yet recorded by the lead
	Scope  []string       `json:"scope,omitempty"`  // milestones whose tasks the team keeps taking in

	// store is the project the team is loaded from; not saved.
	store *store.Store `json:"-"`
}

type liveMember struct {
	ID       string   `json:"id"`
	Role     string   `json:"role"`
	Agent    string   `json:"agent,omitempty"`
	Model    string   `json:"model,omitempty"`
	Launch   string   `json:"launch"`   // self | host
	Branch   string   `json:"branch"`   // the member's own branch, where it waits between tasks
	Worktree string   `json:"worktree"` // absolute path
	Session  string   `json:"session,omitempty"`
	Sessions []string `json:"sessions,omitempty"`
	Status   string   `json:"status"` // new | active | idle | queued | stopped
	Task     string   `json:"task,omitempty"`
	Beat     string   `json:"beat,omitempty"` // last activity
	Last     string   `json:"last,omitempty"` // last note
	PID      int      `json:"pid,omitempty"`
	Started  string   `json:"started,omitempty"`
	Launches int      `json:"launches,omitempty"`
	// Turns (a loop's self-launched members run one task stage per process).
	Progress int    `json:"progress,omitempty"`  // things done that move work on (submit, verdicts, notes, messages)
	TurnFrom int    `json:"turn_from,omitempty"` // Progress when the running turn started
	Fails    int    `json:"fails,omitempty"`     // turns in a row that ended without progress
	Retry    string `json:"retry,omitempty"`     // not relaunched before this time
	Kill     string `json:"kill,omitempty"`      // why the running turn was stopped: timeout | stopped
	TurnTask string `json:"turn_task,omitempty"` // the task the loop started the running turn for
}

type liveTask struct {
	ID      string            `json:"id"`
	Title   string            `json:"title"`
	Accept  []string          `json:"accept,omitempty"`
	Deps    []string          `json:"deps,omitempty"`  // deps inside the team's scope
	Cross   []string          `json:"cross,omitempty"` // deps in another repo: member:M1-T03
	Stage   string            `json:"stage"`
	Owners  map[string]string `json:"owners,omitempty"` // stage → member
	Branch  string            `json:"branch,omitempty"`
	Commits []string          `json:"commits,omitempty"`
	Notes   []string          `json:"notes,omitempty"`
	Rounds  int               `json:"rounds,omitempty"` // times sent back
	Queued  string            `json:"queued,omitempty"` // entered the merge queue
	Merged  string            `json:"merged,omitempty"` // merge commit
	Prio    string            `json:"prio,omitempty"`   // its requirement's priority: free tasks are picked high first
}

// teamAct is one thing a member did, for the lead to record.
type teamAct struct {
	Seq    int    `json:"seq"`
	TS     string `json:"ts"`
	Member string `json:"member"`
	Actor  string `json:"actor,omitempty"`
	Kind   string `json:"kind"` // join pickup submit approve changes note msg stop
	Task   string `json:"task,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Note   string `json:"note,omitempty"`
}

type mailMsg struct {
	ID   int    `json:"id"`
	TS   string `json:"ts"`
	From string `json:"from"`
	To   string `json:"to"` // member id, "lead" or "@all"
	CC   bool   `json:"cc,omitempty"`
	Re   int    `json:"re,omitempty"`
	Text string `json:"text"`
}

func liveDir(s *store.Store, id string) string {
	d := sharedDir(s)
	if d == "" {
		return ""
	}
	return filepath.Join(d, "teams", id)
}

func loadLive(s *store.Store, id string) (*liveTeam, error) {
	d := liveDir(s, id)
	if d == "" {
		return nil, fmt.Errorf("teams need a git repository")
	}
	b, err := os.ReadFile(filepath.Join(d, "team.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("team %s is not running", id)
		}
		return nil, err
	}
	lt := &liveTeam{}
	if err := json.Unmarshal(b, lt); err != nil {
		return nil, fmt.Errorf("team %s: %w", id, err)
	}
	if lt.Read == nil {
		lt.Read = map[string]int{}
	}
	lt.store = s
	return lt, nil
}

func saveLive(s *store.Store, lt *liveTeam) error {
	if len(lt.Log) > 500 { // the lead applies them as it goes; keep the unapplied ones and some history
		cut := len(lt.Log) - 500
		for cut > 0 && lt.Log[cut-1].Seq > lt.Applied {
			cut--
		}
		lt.Log = lt.Log[cut:]
	}
	b, _ := json.MarshalIndent(lt, "", "  ")
	return store.WriteFileRaw(filepath.Join(liveDir(s, lt.ID), "team.json"), b)
}

// updateLive changes a team's live state under the shared lock. fn must be
// quick (no build, test or long git work): other worktrees wait for it.
func updateLive(s *store.Store, id string, fn func(lt *liveTeam) error) (*liveTeam, error) {
	unlock, err := lockShared(s)
	if err != nil {
		return nil, err
	}
	defer unlock()
	lt, err := loadLive(s, id)
	if err != nil {
		return nil, err
	}
	if err := fn(lt); err != nil {
		return lt, err
	}
	return lt, saveLive(s, lt)
}

// liveTeamIDs lists the teams running in this repository.
func liveTeamIDs(s *store.Store) []string {
	d := sharedDir(s)
	if d == "" {
		return nil
	}
	fs, _ := filepath.Glob(filepath.Join(d, "teams", "TM*", "team.json"))
	var out []string
	for _, f := range fs {
		out = append(out, filepath.Base(filepath.Dir(f)))
	}
	sort.Slice(out, func(i, j int) bool { return store.TeamNum(out[i]) < store.TeamNum(out[j]) })
	return out
}

func (lt *liveTeam) member(id string) *liveMember {
	for _, m := range lt.Members {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func (lt *liveTeam) task(id string) *liveTask {
	for _, t := range lt.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// act appends an activity for the lead to record.
func (lt *liveTeam) act(m *liveMember, kind, task, from, to, note string) {
	lt.Seq++
	a := teamAct{Seq: lt.Seq, TS: store.NowStr(), Kind: kind, Task: task, From: from, To: to, Note: note}
	if m != nil {
		a.Member = m.ID
		if m.Agent != "" {
			a.Actor = "agent:" + m.Agent
		}
		m.Beat = a.TS
		if hasString(progressActs, kind) {
			m.Progress++
		}
	} else {
		a.Member = "lead"
	}
	lt.Log = append(lt.Log, a)
}

// first is the pipeline's first stage, where tasks are implemented.
func (lt *liveTeam) first() string {
	if len(lt.Pipeline) == 0 {
		return "impl"
	}
	return lt.Pipeline[0]
}

// nextStage is the stage after st: the next pipeline stage, then merge.
func (lt *liveTeam) nextStage(st string) string {
	for i, p := range lt.Pipeline {
		if p == st && i+1 < len(lt.Pipeline) {
			return lt.Pipeline[i+1]
		}
	}
	return stageMerge
}

// depsDone reports whether a task's deps are met: the ones in the team merged,
// the ones in another repo of the workspace done or dropped. A cross-repo dep
// is read from that repo every time, so the task turns ready by itself when the
// other repo finishes it, and no one has to add it again.
func (lt *liveTeam) depsDone(t *liveTask) bool {
	for _, d := range t.Deps {
		if x := lt.task(d); x != nil && x.Stage != stageDone {
			return false
		}
	}
	for _, d := range t.Cross {
		if lt.store == nil {
			return false
		}
		if st := lt.store.DepStatus(d); st != store.TaskDone && st != store.TaskDropped {
			return false
		}
	}
	return true
}

// crossWait lists a task's cross-repo deps with their current status.
func (lt *liveTeam) crossWait(t *liveTask) []string {
	out := make([]string, 0, len(t.Cross))
	for _, d := range t.Cross {
		st := "?"
		if lt.store != nil {
			if x := lt.store.DepStatus(d); x != "" {
				st = x
			}
		}
		out = append(out, d+" ["+st+"]")
	}
	return out
}

// ownerFor picks the member for a task's stage: the one assigned, else the
// least loaded active member whose role is that stage ("" if none).
func (lt *liveTeam) ownerFor(t *liveTask, stage string) string {
	if o := t.Owners[stage]; o != "" {
		if m := lt.member(o); m != nil && m.Status != "stopped" {
			return o
		}
	}
	best, load := "", 1<<30
	for _, m := range lt.Members {
		if m.Role != stage || m.Status == "stopped" {
			continue
		}
		n := 0
		for _, x := range lt.Tasks {
			if x.Owners[stage] == m.ID && x.Stage != stageDone {
				n++
			}
		}
		if n < load {
			best, load = m.ID, n
		}
	}
	return best
}

func (t *liveTask) setOwner(stage, member string) {
	if t.Owners == nil {
		t.Owners = map[string]string{}
	}
	if member == "" {
		delete(t.Owners, stage)
	} else {
		t.Owners[stage] = member
	}
}

func (t *liveTask) note(who, text string) {
	if text = strings.TrimSpace(text); text == "" {
		return
	}
	t.Notes = append(t.Notes, fmt.Sprintf("%s %s: %s", store.Now().Format("01-02 15:04"), who, oneLine(text, 400)))
	if len(t.Notes) > 12 {
		t.Notes = t.Notes[len(t.Notes)-12:]
	}
}

// ---------- mail ----------

// sendMail appends a message; call it inside updateLive.
func sendMail(s *store.Store, lt *liveTeam, from, to, text string, re int) (mailMsg, error) {
	lt.Seq++
	m := mailMsg{ID: lt.Seq, TS: store.NowStr(), From: from, To: to, Re: re, Text: strings.TrimSpace(text)}
	m.CC = lt.CC && from != "lead" && to != "lead"
	b, _ := json.Marshal(m)
	path := filepath.Join(liveDir(s, lt.ID), "mail.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return m, err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return m, err
}

func readMail(s *store.Store, id string) []mailMsg {
	f, err := os.Open(filepath.Join(liveDir(s, id), "mail.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []mailMsg
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var m mailMsg
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.ID > 0 {
			out = append(out, m)
		}
	}
	return out
}

// mailFor is what reader sees: messages to it, to everyone, and (the lead) copies.
func mailFor(msgs []mailMsg, reader string) []mailMsg {
	var out []mailMsg
	for _, m := range msgs {
		if m.From == reader {
			continue
		}
		if m.To == reader || m.To == "@all" || (reader == "lead" && m.CC) {
			out = append(out, m)
		}
	}
	return out
}

func unread(lt *liveTeam, msgs []mailMsg, reader string) []mailMsg {
	var out []mailMsg
	for _, m := range mailFor(msgs, reader) {
		if m.ID > lt.Read[reader] {
			out = append(out, m)
		}
	}
	return out
}

func mailLine(m mailMsg) string {
	to := m.To
	if m.CC {
		to += " (cc lead)"
	}
	re := ""
	if m.Re > 0 {
		re = fmt.Sprintf(" re m%d", m.Re)
	}
	return fmt.Sprintf("m%d %s %s → %s%s: %s", m.ID, short(m.TS), m.From, to, re, m.Text)
}

// ---------- launching members ----------

// launchTemplate is the command that starts a member's agent without a person:
// conventions.team_launch_<agent>, else team_launch, else a built-in default.
// Placeholders: {brief} (the brief's file), {dir}, {team}, {member}, {agent},
// {model} (the model name). Built-in defaults pass the model as a flag.
func launchTemplate(s *store.Store, m *liveMember) (string, error) {
	c := s.Project.Conventions
	if v := c["team_launch_"+m.Agent]; v != "" {
		return v, nil
	}
	if v := c["team_launch"]; v != "" {
		return v, nil
	}
	switch m.Agent {
	case "claude-code":
		allow := []string{"Bash(wd2law:*)", "Bash(git:*)"}
		for _, k := range []string{"build", "test"} {
			if f := strings.Fields(c[k]); len(f) > 0 && f[0] != "git" && f[0] != "wd2law" {
				allow = append(allow, "Bash("+f[0]+":*)")
			}
		}
		var q []string
		for _, a := range allow {
			q = append(q, shellQuote(a))
		}
		model := ""
		if m.Model != "" {
			model = " --model " + shellQuote(m.Model)
		}
		return "claude -p --permission-mode acceptEdits --allowedTools " + strings.Join(q, " ") + model + " < {brief}", nil
	case "codex":
		model := ""
		if m.Model != "" {
			model = " -m " + shellQuote(m.Model)
		}
		return "codex exec --full-auto" + model + " - < {brief}", nil
	}
	return "", fmt.Errorf("no launch command for agent %q: set conventions.team_launch_%s (e.g. `wd2law init --conv team_launch_%s=\"<command> < {brief}\"`), or start the member with your own agent's native subagent through `wd2law spawn %s`",
		m.Agent, m.Agent, m.Agent, m.ID)
}

func expandLaunch(tpl string, lt *liveTeam, m *liveMember, brief string) string {
	r := strings.NewReplacer("{brief}", shellQuote(brief), "{dir}", shellQuote(m.Worktree), "{team}", lt.ID,
		"{member}", m.ID, "{agent}", m.Agent, "{model}", m.Model)
	return r.Replace(tpl)
}

func shellQuote(v string) string {
	if v != "" && strings.IndexFunc(v, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@,+", r))
	}) < 0 {
		return v
	}
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}

func maxParallel(s *store.Store) int {
	if n, err := strconv.Atoi(s.Project.Conventions["team_max_parallel"]); err == nil && n > 0 {
		return n
	}
	return 3
}

// running reports whether a member's agent, started by wd2law, still runs.
func (m *liveMember) running() bool { return m.Launch == "self" && m.PID > 0 && procAlive(m.PID) }

// launchMember starts a self-launched member's agent in the background unless
// it already runs; past team_max_parallel it waits as queued. Call it inside
// updateLive, with the brief already written.
func launchMember(s *store.Store, lt *liveTeam, m *liveMember) error {
	if m.Launch != "self" || m.Status == "stopped" || m.running() {
		return nil
	}
	if lt.Open && m.PID != 0 {
		return nil // its last turn ended and the loop has not counted it yet: the loop starts the next one
	}
	n := 0
	for _, o := range lt.Members {
		if o != m && o.running() {
			n++
		}
	}
	if n >= maxParallel(s) {
		m.Status = "queued"
		return nil
	}
	tpl, err := launchTemplate(s, m)
	if err != nil {
		return err
	}
	dir := liveDir(s, lt.ID)
	brief := filepath.Join(dir, "briefs", m.ID+".md")
	logf := filepath.Join(dir, "logs", m.ID+".log")
	if err := os.MkdirAll(filepath.Dir(logf), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(logf, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	line := expandLaunch(tpl, lt, m, brief)
	fmt.Fprintf(out, "\n== %s launch: %s\n", store.NowStr(), line)
	cmd := shellCmd(line)
	cmd.Dir = m.Worktree
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = append(os.Environ(), "WD2LAW_TEAM="+lt.ID, "WD2LAW_MEMBER="+m.ID)
	if m.Agent != "" {
		cmd.Env = append(cmd.Env, "WD2LAW_AGENT="+m.Agent)
	}
	procDetach(cmd)
	if err := cmd.Start(); err != nil {
		out.Close()
		return fmt.Errorf("launch %s: %w", m.ID, err)
	}
	go func() { _ = cmd.Wait(); out.Close() }() // reap it while this process lives
	m.PID, m.Started = cmd.Process.Pid, store.NowStr()
	m.Launches++
	m.TurnFrom, m.Kill = m.Progress, ""
	if m.Status != "active" {
		m.Status = "active"
	}
	return nil
}

// wake starts a self-launched member that has something to do and is not running.
func wake(s *store.Store, lt *liveTeam, id string) string {
	m := lt.member(id)
	if m == nil || m.Launch != "self" || m.running() || m.Status == "stopped" {
		return ""
	}
	if err := launchMember(s, lt, m); err != nil {
		return err.Error()
	}
	return ""
}

// launchQueued starts queued members while there is room.
func launchQueued(s *store.Store, lt *liveTeam) {
	for _, m := range lt.Members {
		if m.Status == "queued" {
			_ = launchMember(s, lt, m)
		}
	}
}

// ---------- git helpers ----------

func branchExists(root, br string) bool {
	_, err := runGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+br)
	return err == nil
}

func currentBranch(root string) string { return git(root, "rev-parse", "--abbrev-ref", "HEAD") }

// samePath compares two paths after resolving symlinks.
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// ensureProject gives a new worktree the project file when .wd2law/ is not in git.
func ensureProject(s *store.Store, wt string) error {
	dst := filepath.Join(wt, store.DirName)
	if _, err := os.Stat(filepath.Join(dst, "project.yaml")); err == nil {
		return nil
	}
	for _, f := range []string{"project.yaml", ".gitignore", ".gitattributes"} {
		b, err := os.ReadFile(s.Path(f))
		if err != nil {
			if f == "project.yaml" {
				return err
			}
			continue
		}
		if err := store.WriteFileRaw(filepath.Join(dst, f), b); err != nil {
			return err
		}
	}
	return nil
}

func waitDuration(v string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	return def
}
