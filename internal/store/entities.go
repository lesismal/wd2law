package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- milestones ----------

var msRe = regexp.MustCompile(`^M(\d+)$`)
var taskRe = regexp.MustCompile(`^(M\d+)-T(\d+)$`)
var decIDRe = regexp.MustCompile(`^D\d+$`)

// MsNum returns the number of a milestone id, -1 if invalid.
func MsNum(id string) int {
	m := msRe.FindStringSubmatch(id)
	if m == nil {
		return -1
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// SplitTaskID splits "M1-T03" into ("M1", "T03").
func SplitTaskID(id string) (string, string, bool) {
	m := taskRe.FindStringSubmatch(strings.ToUpper(id))
	if m == nil {
		return "", "", false
	}
	return m[1], "T" + m[2], true
}

// Milestones returns all milestones ordered by order then id number.
func (s *Store) Milestones() ([]*Milestone, error) {
	files, _ := filepath.Glob(s.Path("plans", "*", "_milestone.md"))
	var out []*Milestone
	for _, fn := range files {
		m := &Milestone{}
		body, err := readDoc(fn, m)
		if err != nil {
			return nil, err
		}
		m.Body = body
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return MsNum(out[i].ID) < MsNum(out[j].ID)
	})
	return out, nil
}

// Milestone loads one milestone.
func (s *Store) Milestone(id string) (*Milestone, error) {
	id = strings.ToUpper(id)
	m := &Milestone{}
	body, err := readDoc(s.Path("plans", id, "_milestone.md"), m)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("milestone %s not found", id)
		}
		return nil, err
	}
	m.Body = body
	return m, nil
}

// SaveMilestone writes a milestone, stamping updated_*.
func (s *Store) SaveMilestone(m *Milestone) error {
	if s.Member {
		return ErrMemberWrite
	}
	s.touch(&m.Meta)
	return writeDoc(s.Path("plans", m.ID, "_milestone.md"), m, m.Body)
}

// NextMilestoneID returns the next free M<n>.
func (s *Store) NextMilestoneID() string {
	ms, _ := s.Milestones()
	n := -1
	for _, m := range ms {
		if k := MsNum(m.ID); k > n {
			n = k
		}
	}
	return fmt.Sprintf("M%d", n+1)
}

// ---------- tasks ----------

// Tasks returns tasks; ms == "" means all milestones.
func (s *Store) Tasks(ms string) ([]*Task, error) {
	pat := s.Path("plans", "*", "T*.md")
	if ms != "" {
		pat = s.Path("plans", strings.ToUpper(ms), "T*.md")
	}
	files, _ := filepath.Glob(pat)
	var out []*Task
	for _, fn := range files {
		t := &Task{}
		body, err := readDoc(fn, t)
		if err != nil {
			return nil, err
		}
		t.Body = body
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return TaskLess(out[i].ID, out[j].ID) })
	return out, nil
}

// TaskLess orders task ids numerically.
func TaskLess(a, b string) bool {
	am, at, _ := SplitTaskID(a)
	bm, bt, _ := SplitTaskID(b)
	if am != bm {
		return MsNum(am) < MsNum(bm)
	}
	ai, _ := strconv.Atoi(at[1:])
	bi, _ := strconv.Atoi(bt[1:])
	return ai < bi
}

// Task loads one task by full id.
func (s *Store) Task(id string) (*Task, error) {
	ms, tn, ok := SplitTaskID(id)
	if !ok {
		return nil, fmt.Errorf("bad task id %q (want e.g. M1-T03)", id)
	}
	t := &Task{}
	body, err := readDoc(s.Path("plans", ms, tn+".md"), t)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("task %s not found", strings.ToUpper(id))
		}
		return nil, err
	}
	t.Body = body
	return t, nil
}

// SaveTask writes a task.
func (s *Store) SaveTask(t *Task) error {
	ms, tn, ok := SplitTaskID(t.ID)
	if !ok {
		return fmt.Errorf("bad task id %q", t.ID)
	}
	if s.Member {
		return ErrMemberWrite
	}
	s.touch(&t.Meta)
	return writeDoc(s.Path("plans", ms, tn+".md"), t, t.Body)
}

// NextTaskID returns the next free task id in a milestone.
func (s *Store) NextTaskID(ms string) string {
	ts, _ := s.Tasks(ms)
	n := 0
	for _, t := range ts {
		_, tn, _ := SplitTaskID(t.ID)
		if k, _ := strconv.Atoi(tn[1:]); k > n {
			n = k
		}
	}
	return fmt.Sprintf("%s-T%02d", strings.ToUpper(ms), n+1)
}

// ---------- sessions ----------

// Sessions returns active sessions, plus archived ones if archived is true.
func (s *Store) Sessions(archived bool) ([]*Session, error) {
	files, _ := filepath.Glob(filepath.Join(s.dataDir("sessions"), "active", "*.md"))
	n := len(files)
	if archived {
		more, _ := filepath.Glob(filepath.Join(s.dataDir("sessions"), "archive", "*", "*.md"))
		files = append(files, more...)
	}
	var out []*Session
	for i, fn := range files {
		x := &Session{}
		body, err := readDoc(fn, x)
		if err != nil {
			return nil, err
		}
		x.Body, x.Archived = body, i >= n
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Session loads an active or archived session.
func (s *Store) Session(id string) (*Session, error) {
	all, err := s.Sessions(true)
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if x.ID == id {
			return x, nil
		}
	}
	return nil, fmt.Errorf("session %s not found", id)
}

func (s *Store) sessionPath(x *Session) string {
	if x.Archived {
		t, ok := ParseTime(x.CreatedAt)
		if !ok {
			t = Now()
		}
		return filepath.Join(s.dataDir("sessions"), "archive", t.Format("2006-01"), x.ID+".md")
	}
	return filepath.Join(s.dataDir("sessions"), "active", x.ID+".md")
}

// SessionPath is where a session's file is in this checkout.
func (s *Store) SessionPath(x *Session) string { return s.sessionPath(x) }

// SaveSession writes a session.
func (s *Store) SaveSession(x *Session) error {
	s.touch(&x.Meta)
	return writeDoc(s.sessionPath(x), x, x.Body)
}

// ArchiveSession moves a session to the archive.
func (s *Store) ArchiveSession(x *Session) error {
	old := s.sessionPath(x)
	x.Archived = true
	if err := s.SaveSession(x); err != nil {
		return err
	}
	if err := os.Remove(old); err != nil && !os.IsNotExist(err) {
		return err
	}
	if s.CurrentSession() == x.ID {
		s.SetCurrentSession("")
	}
	return nil
}

// SessionIDLayout is the time layout of a session id, S<yyyymmdd-hhmmss>.
const SessionIDLayout = "20060102-150405"

// NewSessionID returns S<yyyymmdd-hhmmss> of now. Commands that start a
// session use the cli's newSessionID, which also avoids ids other worktrees took.
func NewSessionID() string { return "S" + Now().Format(SessionIDLayout) }

// ---------- decisions ----------

// Decisions returns all ADRs.
func (s *Store) Decisions() ([]*Decision, error) {
	files, _ := filepath.Glob(s.Path("decisions", "D*.md"))
	sort.Strings(files)
	var out []*Decision
	for _, fn := range files {
		d := &Decision{}
		body, err := readDoc(fn, d)
		if err != nil {
			return nil, err
		}
		d.Body = body
		out = append(out, d)
	}
	return out, nil
}

// SaveDecision writes an ADR.
func (s *Store) SaveDecision(d *Decision) error {
	if s.Member {
		return ErrMemberWrite
	}
	s.touch(&d.Meta)
	files, _ := filepath.Glob(s.Path("decisions", d.ID+"-*.md"))
	path := s.Path("decisions", d.ID+"-"+Slug(d.Title)+".md")
	if err := writeDoc(path, d, d.Body); err != nil {
		return err
	}
	for _, f := range files { // a renamed decision moves to its new slug
		if f != path {
			_ = os.Remove(f)
		}
	}
	return nil
}

// RemoveDecision deletes one ADR by id (D001) and reports whether it existed.
func (s *Store) RemoveDecision(id string) (bool, error) {
	if s.Member {
		return false, ErrMemberWrite
	}
	id = strings.ToUpper(strings.TrimSpace(id))
	if !decIDRe.MatchString(id) {
		return false, nil
	}
	files, _ := filepath.Glob(s.Path("decisions", id+"-*.md"))
	for _, f := range files {
		if err := os.Remove(f); err != nil {
			return false, err
		}
	}
	return len(files) > 0, nil
}

// NextDecisionID returns D001, D002, ...
func (s *Store) NextDecisionID() string {
	ds, _ := s.Decisions()
	n := 0
	for _, d := range ds {
		if k, _ := strconv.Atoi(strings.TrimPrefix(d.ID, "D")); k > n {
			n = k
		}
	}
	return fmt.Sprintf("D%03d", n+1)
}

// ---------- common ----------

// NewMeta returns a Meta stamped with creation info.
func (s *Store) NewMeta(id, title, status string) Meta {
	now, me := NowStr(), s.MemberID()
	return Meta{ID: id, Title: title, Status: status, CreatedAt: now, CreatedBy: me, UpdatedAt: now, UpdatedBy: me}
}

func (s *Store) touch(m *Meta) {
	m.UpdatedAt = NowStr()
	m.UpdatedBy = s.MemberID()
	if m.CreatedAt == "" {
		m.CreatedAt, m.CreatedBy = m.UpdatedAt, m.UpdatedBy
	}
}

// ---------- checkout-local state (local/, git-ignored) ----------

type localState struct {
	CurrentSession string `json:"current_session"`
	// Team and TeamMember say this checkout works in a team: as its lead ("lead") or as a member.
	Team       string `json:"team,omitempty"`
	TeamMember string `json:"team_member,omitempty"`
	// Sessions were started or resumed in this checkout: whose agent logs here belong to them.
	Sessions []string `json:"sessions,omitempty"`
}

func (s *Store) local() localState {
	var st localState
	if b, err := os.ReadFile(s.Path("local", "state.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

// CurrentSession is this checkout's current session id.
func (s *Store) CurrentSession() string {
	id := s.local().CurrentSession
	if id == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(s.dataDir("sessions"), "active", id+".md")); err != nil {
		return ""
	}
	return id
}

// SetCurrentSession records this checkout's current session.
func (s *Store) SetCurrentSession(id string) {
	st := s.local()
	st.CurrentSession = id
	if id != "" && !Contains(st.Sessions, id) {
		st.Sessions = append(st.Sessions, id)
	}
	s.saveLocal(st)
}

func (s *Store) saveLocal(st localState) {
	b, _ := json.MarshalIndent(st, "", "  ")
	_ = WriteFile(s.Path("local", "state.json"), b)
}

// TeamCtx is the team this checkout works in and its part: "lead" or a member id.
func (s *Store) TeamCtx() (team, member string) {
	st := s.local()
	return st.Team, st.TeamMember
}

// SetTeamCtx records (or with team "" clears) this checkout's part in a team.
func (s *Store) SetTeamCtx(team, member string) {
	st := s.local()
	st.Team, st.TeamMember = team, member
	if team == "" {
		st.TeamMember = ""
	}
	s.saveLocal(st)
	s.Member = team != "" && member != "" && member != "lead"
}

// Here reports whether session id was started or resumed in this checkout.
func (s *Store) Here(id string) bool {
	st := s.local()
	return id != "" && (st.CurrentSession == id || Contains(st.Sessions, id))
}

// Minutes between two timestamps (0 if unparsable).
func Minutes(from, to string) int {
	a, ok1 := ParseTime(from)
	b, ok2 := ParseTime(to)
	if !ok1 || !ok2 || b.Before(a) {
		return 0
	}
	return int(b.Sub(a) / time.Minute)
}

// FmtMinutes renders 95 as "1h35m".
func FmtMinutes(m int) string {
	if m <= 0 {
		return ""
	}
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh%dm", m/60, m%60)
}

// Contains reports whether v is in list.
func Contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
