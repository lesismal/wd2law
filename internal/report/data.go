// Package report computes progress data from wd2law records and renders it
// as text, Markdown, Mermaid, CSV, SVG and an HTML slide deck. All numbers
// come from here, never from a model.
package report

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

// Filter narrows a report.
type Filter struct {
	Since     string // YYYY-MM-DD, period start for "done in period"
	Until     string // YYYY-MM-DD, also the report's "today"
	Member    string // member id: only tasks owned/assigned
	Milestone string // milestone id
}

// Totals are task counts.
type Totals struct {
	Tasks    int     `json:"tasks"`
	Todo     int     `json:"todo"`
	Doing    int     `json:"doing"`
	Review   int     `json:"review"`
	Done     int     `json:"done"`
	Blocked  int     `json:"blocked"`
	Dropped  int     `json:"dropped"`
	Overdue  int     `json:"overdue"`
	Percent  float64 `json:"percent"`     // done / (tasks - dropped)
	PeriodDn int     `json:"period_done"` // done within [since, until]
}

// MsRow is one milestone line.
type MsRow struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	Owner        string  `json:"owner,omitempty"`
	PlannedStart string  `json:"planned_start,omitempty"`
	Due          string  `json:"due,omitempty"`
	StartedAt    string  `json:"started_at,omitempty"`
	FinishedAt   string  `json:"finished_at,omitempty"`
	Total        int     `json:"total"`
	Done         int     `json:"done"`
	Percent      float64 `json:"percent"`
	Overdue      bool    `json:"overdue"`
	SlipDays     int     `json:"slip_days"` // >0 late, <0 early
}

// TaskRow is one task line.
type TaskRow struct {
	ID           string   `json:"id"`
	Milestone    string   `json:"milestone"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Owner        string   `json:"owner,omitempty"`
	Assignees    []string `json:"assignees,omitempty"`
	PlannedStart string   `json:"planned_start,omitempty"`
	Due          string   `json:"due,omitempty"`
	StartedAt    string   `json:"started_at,omitempty"`
	FinishedAt   string   `json:"finished_at,omitempty"`
	Estimate     string   `json:"estimate,omitempty"`
	Actual       string   `json:"actual,omitempty"`
	Deps         []string `json:"deps,omitempty"`
	WaitingOn    []string `json:"waiting_on,omitempty"` // unfinished deps
	Note         string   `json:"note,omitempty"`       // latest note line
	Overdue      bool     `json:"overdue"`
	SlipDays     int      `json:"slip_days"`
	Tokens       int64    `json:"tokens,omitempty"`
	Commits      []string `json:"commits,omitempty"`
	Budget       string   `json:"budget,omitempty"`     // token or cost limit
	BudgetPct    float64  `json:"budget_pct,omitempty"` // usage as % of the budget
}

// Point is one burndown sample.
type Point struct {
	Date      string  `json:"date"`
	Scope     int     `json:"scope"`
	Done      int     `json:"done"`
	Remaining int     `json:"remaining"`
	Ideal     float64 `json:"ideal"`
}

// Contrib is one person's or agent's contribution.
type Contrib struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	TasksDone int    `json:"tasks_done"`
	Events    int    `json:"events"`
	Sessions  int    `json:"sessions"`
	Minutes   int    `json:"minutes"`
}

// SessionRow is an open session.
type SessionRow struct {
	ID     string   `json:"id"`
	Intent string   `json:"intent"`
	Tasks  []string `json:"tasks,omitempty"`
	Owner  string   `json:"owner"`
	Actor  string   `json:"actor"`
	Branch string   `json:"branch,omitempty"`
	Since  string   `json:"since"`
	Last   string   `json:"last,omitempty"`
	Next   []string `json:"next,omitempty"`
}

// Data is everything a report shows.
type Data struct {
	Project     string            `json:"project"`
	Type        string            `json:"type"`
	Language    string            `json:"language"`
	Brand       map[string]string `json:"brand,omitempty"`
	GeneratedAt string            `json:"generated_at"`
	GeneratedBy string            `json:"generated_by"`
	Today       string            `json:"today"`
	Filter      Filter            `json:"filter"`
	Totals      Totals            `json:"totals"`
	Milestones  []MsRow           `json:"milestones"`
	Tasks       []TaskRow         `json:"tasks"`
	Burn        []Point           `json:"burn"`
	People      []Contrib         `json:"people"`
	Sessions    []SessionRow      `json:"sessions"`
	Recent      []store.Event     `json:"recent"`
	Decisions   int               `json:"decisions"`
	Summary     string            `json:"summary,omitempty"` // agent-written narrative (optional)
	Tokens      *TokenStats       `json:"tokens,omitempty"`
	Teams       []TeamRow         `json:"teams,omitempty"`
	Compare     *Compare          `json:"compare,omitempty"`
}

// TokenStats is token usage along several dimensions.
type TokenStats struct {
	Total    usage.Row         `json:"total"`
	ByPerson []usage.Row       `json:"by_person"`
	ByAgent  []usage.Row       `json:"by_agent"`
	ByModel  []usage.Row       `json:"by_model"`
	ByModule []usage.Row       `json:"by_module"`
	ByMs     []usage.Row       `json:"by_milestone"`
	ByTask   []usage.Row       `json:"by_task"`
	Daily    []DayTokens       `json:"daily"`
	Records  []usage.Record    `json:"-"`
	Names    map[string]string `json:"-"`
}

// DayTokens is one day's usage split by agent.
type DayTokens struct {
	Date    string           `json:"date"`
	ByAgent map[string]int64 `json:"by_agent"`
	Total   int64            `json:"total"`
}

func dateOf(ts string) (time.Time, bool) {
	t, ok := store.ParseTime(ts)
	if !ok {
		return t, false
	}
	y, m, d := t.In(store.Zone()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, store.Zone()), true
}

func days(a, b time.Time) int { return int(math.Round(b.Sub(a).Hours() / 24)) }

func pct(a, b int) float64 {
	if b <= 0 {
		return 0
	}
	return math.Round(float64(a)*1000/float64(b)) / 10
}

// Compute builds report data for a store.
func Compute(s *store.Store, f Filter) (*Data, error) {
	ms, err := s.Milestones()
	if err != nil {
		return nil, err
	}
	tasks, err := s.Tasks("")
	if err != nil {
		return nil, err
	}
	sessions, err := s.Sessions(true)
	if err != nil {
		return nil, err
	}
	events, err := s.Events()
	if err != nil {
		return nil, err
	}
	decs, _ := s.Decisions()

	today, _ := dateOf(store.NowStr())
	if t, ok := dateOf(f.Until); ok {
		today = t
	}
	since, hasSince := dateOf(f.Since)
	f.Member = strings.TrimPrefix(f.Member, "@")
	if f.Member != "" && f.Member != "me" {
		for _, m := range s.Project.Members {
			if strings.EqualFold(m.Name, f.Member) {
				f.Member = m.ID
			}
		}
	} else if f.Member == "me" {
		f.Member = s.MemberID()
	}
	f.Milestone = strings.ToUpper(f.Milestone)

	d := &Data{
		Project:     s.Project.Name,
		Type:        s.Project.Type,
		Language:    s.Project.Language,
		Brand:       s.Project.Brand,
		GeneratedAt: store.NowStr(),
		GeneratedBy: s.Who.Name,
		Today:       today.Format("2006-01-02"),
		Filter:      f,
		Decisions:   len(decs),
	}

	status := map[string]string{}
	for _, t := range tasks {
		status[t.ID] = t.Status
	}
	keep := func(t *store.Task) bool {
		if f.Milestone != "" && t.Milestone != f.Milestone {
			return false
		}
		if f.Member != "" && t.Owner != f.Member && !store.Contains(t.Assignees, f.Member) {
			return false
		}
		return true
	}

	perMs := map[string]*MsRow{}
	for _, m := range ms {
		if f.Milestone != "" && m.ID != f.Milestone {
			continue
		}
		r := MsRow{ID: m.ID, Title: m.Title, Status: m.Status, Owner: m.Owner, PlannedStart: m.PlannedStart,
			Due: m.Due, StartedAt: m.StartedAt, FinishedAt: m.FinishedAt}
		d.Milestones = append(d.Milestones, r)
	}
	for i := range d.Milestones {
		perMs[d.Milestones[i].ID] = &d.Milestones[i]
	}

	var kept []*store.Task
	for _, t := range tasks {
		if !keep(t) {
			continue
		}
		kept = append(kept, t)
		row := TaskRow{ID: t.ID, Milestone: t.Milestone, Title: t.Title, Status: t.Status, Owner: t.Owner,
			Assignees: t.Assignees, PlannedStart: t.PlannedStart, Due: t.Due, StartedAt: t.StartedAt,
			FinishedAt: t.FinishedAt, Estimate: t.Estimate, Actual: t.Actual, Deps: t.Deps, Commits: t.Commits, Budget: t.Budget}
		row.Note = lastNote(t.Body)
		if row.Actual == "" {
			row.Actual = store.FmtMinutes(t.ActualMin)
		}
		for _, dep := range t.Deps {
			st := status[dep]
			if _, _, cross := store.SplitRef(dep); cross {
				st = s.DepStatus(dep) // a task in a workspace member
			}
			if st != store.TaskDone && st != store.TaskDropped {
				row.WaitingOn = append(row.WaitingOn, dep)
			}
		}
		due, hasDue := dateOf(t.Due)
		switch t.Status {
		case store.TaskDone:
			d.Totals.Done++
			if fin, ok := dateOf(t.FinishedAt); ok {
				if hasDue {
					row.SlipDays = days(due, fin)
				}
				if (!hasSince || !fin.Before(since)) && !fin.After(today) {
					d.Totals.PeriodDn++
				}
			}
		case store.TaskDropped:
			d.Totals.Dropped++
		default:
			switch t.Status {
			case store.TaskTodo:
				d.Totals.Todo++
			case store.TaskDoing:
				d.Totals.Doing++
			case store.TaskReview:
				d.Totals.Review++
			case store.TaskBlocked:
				d.Totals.Blocked++
			}
			if hasDue && due.Before(today) {
				row.Overdue = true
				row.SlipDays = days(due, today)
				d.Totals.Overdue++
			}
		}
		d.Totals.Tasks++
		if m := perMs[t.Milestone]; m != nil && t.Status != store.TaskDropped {
			m.Total++
			if t.Status == store.TaskDone {
				m.Done++
			}
		}
		d.Tasks = append(d.Tasks, row)
	}
	d.Totals.Percent = pct(d.Totals.Done, d.Totals.Tasks-d.Totals.Dropped)
	for i := range d.Milestones {
		m := &d.Milestones[i]
		m.Percent = pct(m.Done, m.Total)
		due, hasDue := dateOf(m.Due)
		if !hasDue {
			continue
		}
		if fin, ok := dateOf(m.FinishedAt); ok && m.Status == store.MsDone {
			m.SlipDays = days(due, fin)
		} else if m.Status != store.MsDone && m.Status != store.MsDropped && due.Before(today) {
			m.Overdue = true
			m.SlipDays = days(due, today)
		}
	}

	d.Burn = burndown(s, kept, ms, today, since, hasSince)
	d.People = contributions(s, kept, sessions, events, since, hasSince, today)

	for _, x := range sessions {
		if x.Archived || x.Status == store.SessClosed {
			continue
		}
		d.Sessions = append(d.Sessions, SessionRow{ID: x.ID, Intent: x.Intent, Tasks: x.Tasks, Owner: x.Owner,
			Actor: x.Actor, Branch: x.Branch, Since: x.StartedAt, Last: x.Last, Next: x.Next})
	}
	d.Tokens = tokenStats(s, f)
	if d.Tokens != nil {
		per := map[string]usage.Row{}
		for _, r := range d.Tokens.ByTask {
			per[r.Key] = r
		}
		for i := range d.Tasks {
			r := per[d.Tasks[i].ID]
			d.Tasks[i].Tokens = r.Total
			if b, err := store.ParseBudget(d.Tasks[i].Budget); err == nil {
				d.Tasks[i].BudgetPct, _ = b.Pct(r.Total, r.Cost, r.Priced)
			}
		}
	}
	var recs []usage.Record
	if d.Tokens != nil {
		recs = d.Tokens.Records
	}
	d.Teams = teamRows(s, f, tasks, sessions, events, recs)
	n := len(events)
	from := n - 12
	if from < 0 {
		from = 0
	}
	for i := n - 1; i >= from; i-- {
		d.Recent = append(d.Recent, events[i])
	}
	return d, nil
}

func burndown(s *store.Store, tasks []*store.Task, ms []*store.Milestone, today, since time.Time, hasSince bool) []Point {
	start, ok := dateOf(s.Project.CreatedAt)
	if !ok {
		start = today
	}
	for _, t := range tasks {
		if c, ok := inScope(t); ok && c.Before(start) {
			start = c
		}
	}
	if hasSince && since.After(start) {
		start = since
	}
	end := today
	target := today
	for _, m := range ms {
		if dd, ok := dateOf(m.Due); ok && dd.After(target) {
			target = dd
		}
	}
	for _, t := range tasks {
		if dd, ok := dateOf(t.Due); ok && dd.After(target) {
			target = dd
		}
	}
	total := days(start, end)
	if total < 0 {
		return nil
	}
	step := 1
	if total > 120 {
		step = 7
	}
	var pts []Point
	scope0 := 0
	for day := 0; ; day += step {
		if day > total {
			day = total
		}
		at := start.AddDate(0, 0, day)
		p := Point{Date: at.Format("2006-01-02")}
		for _, t := range tasks {
			if t.Status == store.TaskDropped {
				continue
			}
			c, ok := inScope(t)
			if ok && c.After(at) {
				continue
			}
			p.Scope++
			if fin, ok := dateOf(t.FinishedAt); ok && t.Status == store.TaskDone && !fin.After(at) {
				p.Done++
			}
		}
		p.Remaining = p.Scope - p.Done
		if day == 0 {
			scope0 = p.Scope
		}
		span := days(start, target)
		if span <= 0 {
			p.Ideal = 0
		} else {
			p.Ideal = math.Max(0, float64(scope0)*(1-float64(day)/float64(span)))
			p.Ideal = math.Round(p.Ideal*10) / 10
		}
		pts = append(pts, p)
		if day == total {
			break
		}
	}
	return pts
}

// inScope is the day a task entered the scope: when it was recorded, or
// earlier when work on it had already started (history imported from git).
func inScope(t *store.Task) (time.Time, bool) {
	c, ok := dateOf(t.CreatedAt)
	for _, v := range []string{t.StartedAt, t.FinishedAt} {
		if d, ok2 := dateOf(v); ok2 && (!ok || d.Before(c)) {
			c, ok = d, true
		}
	}
	return c, ok
}

func contributions(s *store.Store, tasks []*store.Task, sessions []*store.Session, events []store.Event, since time.Time, hasSince bool, today time.Time) []Contrib {
	by := map[string]*Contrib{}
	get := func(id string) *Contrib {
		if id == "" || id == "human" {
			return nil
		}
		c := by[id]
		if c == nil {
			kind := "human"
			if strings.HasPrefix(id, "agent:") {
				kind = "agent"
			}
			c = &Contrib{ID: id, Name: strings.TrimPrefix(s.MemberName(id), "agent:"), Kind: kind}
			by[id] = c
		}
		return c
	}
	inRange := func(ts string) bool {
		t, ok := dateOf(ts)
		if !ok {
			return false
		}
		return (!hasSince || !t.Before(since)) && !t.After(today)
	}
	kept := map[string]bool{}
	for _, t := range tasks {
		kept[t.ID] = true
	}
	for _, e := range events {
		if !inRange(e.TS) {
			continue
		}
		h := get(e.By)
		a := get(e.Actor)
		if h != nil {
			h.Events++
		}
		if a != nil {
			a.Events++
		}
		if e.Kind == "task.status" && e.To == store.TaskDone && kept[e.ID] {
			if h != nil {
				h.TasksDone++
			}
			if a != nil {
				a.TasksDone++
			}
		}
	}
	for _, x := range sessions {
		if !inRange(x.StartedAt) {
			continue
		}
		end := x.FinishedAt
		if end == "" {
			end = store.NowStr()
		}
		mins := store.Minutes(x.StartedAt, end)
		for _, id := range []string{x.Owner, x.Actor} {
			if c := get(id); c != nil {
				c.Sessions++
				c.Minutes += mins
			}
		}
	}
	var out []Contrib
	for _, c := range by {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == "human"
		}
		if out[i].TasksDone != out[j].TasksDone {
			return out[i].TasksDone > out[j].TasksDone
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// lastNote returns the text of the last "- <date> <time> <who>: note" line.
func lastNote(body string) string {
	lines := strings.Split(strings.TrimSpace(body), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(l, "- 20") {
			continue
		}
		if j := strings.Index(l, ": "); j > 0 {
			return strings.TrimSpace(l[j+2:])
		}
	}
	return ""
}

func tokenStats(s *store.Store, f Filter) *TokenStats {
	recs, err := usage.Load(s)
	if err != nil || len(recs) == 0 {
		return nil
	}
	recs = usage.Keep(recs, usage.Filter{Since: f.Since, Until: f.Until, Member: f.Member, Milestone: f.Milestone})
	if len(recs) == 0 {
		return nil
	}
	p := s.Project.Pricing
	t := &TokenStats{Records: recs, Names: map[string]string{}}
	if tot := usage.Group(recs, "", p); len(tot) > 0 {
		t.Total = tot[0]
	}
	t.ByPerson = usage.Group(recs, "person", p)
	t.ByAgent = usage.Group(recs, "agent", p)
	t.ByModel = usage.Group(recs, "model", p)
	t.ByModule = usage.Group(recs, "module", p)
	t.ByMs = usage.Group(recs, "ms", p)
	t.ByTask = usage.Group(recs, "task", p)
	for _, m := range s.Project.Members {
		t.Names[m.ID] = m.Name
	}
	days := map[string]*DayTokens{}
	for _, r := range recs {
		tt, ok := store.ParseTime(r.TS)
		if !ok {
			continue
		}
		k := tt.In(store.Zone()).Format("2006-01-02")
		dd := days[k]
		if dd == nil {
			dd = &DayTokens{Date: k, ByAgent: map[string]int64{}}
			days[k] = dd
		}
		dd.ByAgent[r.Agent] += r.Total()
		dd.Total += r.Total()
	}
	for _, dd := range days {
		t.Daily = append(t.Daily, *dd)
	}
	sort.Slice(t.Daily, func(i, j int) bool { return t.Daily[i].Date < t.Daily[j].Date })
	return t
}
