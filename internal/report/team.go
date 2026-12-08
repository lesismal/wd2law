package report

import (
	"strings"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

// TeamRow is one team (wd2law team): its pipeline, tasks and members.
type TeamRow struct {
	ID         string          `json:"id"`
	Goal       string          `json:"goal"`
	Status     string          `json:"status"`
	Mode       string          `json:"mode"`
	Pipeline   []string        `json:"pipeline"`
	Branch     string          `json:"branch"`
	StartedAt  string          `json:"started_at,omitempty"`
	FinishedAt string          `json:"finished_at,omitempty"`
	Minutes    int             `json:"minutes"`
	Tasks      int             `json:"tasks"`
	Merged     int             `json:"merged"`
	Changes    int             `json:"changes"` // reviews and failed merges that sent a task back
	Stages     []StageCount    `json:"stages"`  // tasks per stage, in pipeline order
	Tokens     int64           `json:"tokens,omitempty"`
	Members    []TeamMemberRow `json:"members"`
}

// StageCount is how many of a team's tasks are at one stage.
type StageCount struct {
	Stage string `json:"stage"`
	N     int    `json:"n"`
}

// TeamMemberRow is one member of a team; the lead is the first row.
type TeamMemberRow struct {
	ID       string `json:"id"`
	Role     string `json:"role"`
	Agent    string `json:"agent,omitempty"`
	Model    string `json:"model,omitempty"`
	Status   string `json:"status,omitempty"`
	Sessions int    `json:"sessions"`
	Minutes  int    `json:"minutes"`
	Submits  int    `json:"submits"`  // work handed to the next stage
	Approves int    `json:"approves"` // reviews that passed
	Changes  int    `json:"changes"`  // reviews that sent a task back
	Merges   int    `json:"merges,omitempty"`
	Tokens   int64  `json:"tokens,omitempty"`
}

const (
	stageMerge = "merge"
	stageDone  = "done"
)

// teamRows builds the team rows from team records, team.* events, sessions and usage.
// A milestone filter keeps the teams that worked on that milestone.
func teamRows(s *store.Store, f Filter, tasks []*store.Task, sessions []*store.Session, events []store.Event, recs []usage.Record) []TeamRow {
	teams, err := s.Teams()
	if err != nil || len(teams) == 0 {
		return nil
	}
	byID := map[string]*store.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	var out []TeamRow
	for _, tm := range teams {
		r := TeamRow{ID: tm.ID, Goal: tm.Title, Status: tm.Status, Mode: tm.Mode, Pipeline: tm.Pipeline,
			Branch: tm.Branch, StartedAt: tm.StartedAt, FinishedAt: tm.FinishedAt}
		if r.StartedAt == "" {
			r.StartedAt = tm.CreatedAt
		}
		end := r.FinishedAt
		if end == "" {
			end = store.NowStr()
		}
		r.Minutes = store.Minutes(r.StartedAt, end)

		// The team's tasks: its scope, and every task its events name.
		stage := map[string]string{}
		var order []string
		add := func(id string) {
			if t := byID[id]; t == nil || t.Status == store.TaskDropped {
				return
			}
			if _, ok := stage[id]; !ok {
				stage[id] = ""
				order = append(order, id)
			}
		}
		for _, sc := range tm.Scope {
			if byID[sc] != nil {
				add(sc)
				continue
			}
			for _, t := range tasks {
				if t.Milestone == sc {
					add(t.ID)
				}
			}
		}
		count := map[string]*TeamMemberRow{}
		lead := &TeamMemberRow{ID: "lead", Role: "lead"}
		count["lead"] = lead
		rows := []*TeamMemberRow{lead}
		for _, m := range tm.Members {
			row := &TeamMemberRow{ID: m.ID, Role: m.Role, Agent: m.Agent, Model: m.Model, Status: m.Status}
			count[m.ID] = row
			rows = append(rows, row)
		}
		merged := map[string]bool{}
		for _, ev := range events {
			if !strings.HasPrefix(ev.Kind, "team.") || ev.Meta["team"] != tm.ID {
				continue
			}
			kind := strings.TrimPrefix(ev.Kind, "team.")
			who := count[ev.Meta["member"]]
			switch kind {
			case "assign":
				add(ev.ID)
				if v, ok := stage[ev.ID]; ok && v == "" {
					stage[ev.ID] = ev.Note
				}
			case "pickup", "submit", "approve", "changes", "merge":
				add(ev.ID)
				if _, ok := stage[ev.ID]; ok {
					stage[ev.ID] = ev.To
				}
			}
			switch kind {
			case "submit":
				if who != nil {
					who.Submits++
				}
			case "approve":
				if who != nil {
					who.Approves++
				}
			case "changes":
				r.Changes++
				if who != nil {
					who.Changes++
				}
			case "merge":
				merged[ev.ID] = true
				lead.Merges++
			}
		}
		if f.Milestone != "" {
			in := false
			for _, id := range order {
				if byID[id].Milestone == f.Milestone {
					in = true
				}
			}
			if !in && !store.Contains(tm.Scope, f.Milestone) {
				continue
			}
		}
		first := ""
		if len(tm.Pipeline) > 0 {
			first = tm.Pipeline[0]
		}
		per := map[string]int{}
		for _, id := range order {
			st := stage[id]
			switch {
			case byID[id].Status == store.TaskDone:
				st = stageDone
			case st == "":
				st = byID[id].Stage
			}
			if st == "" {
				st = first
			}
			per[st]++
		}
		r.Tasks = len(order)
		r.Merged = len(merged)
		for _, st := range append(append([]string{}, tm.Pipeline...), stageMerge, stageDone) {
			if per[st] > 0 {
				r.Stages = append(r.Stages, StageCount{st, per[st]})
				delete(per, st)
			}
		}
		for st, n := range per { // stages no longer in the pipeline
			r.Stages = append(r.Stages, StageCount{st, n})
		}

		// Sessions and time: the lead's session, and each member's.
		sessOf := map[string]*TeamMemberRow{}
		if tm.Lead != "" {
			sessOf[tm.Lead] = lead
		}
		for _, m := range tm.Members {
			for _, id := range m.Sessions {
				sessOf[id] = count[m.ID]
			}
		}
		for _, x := range sessions {
			row := sessOf[x.ID]
			if row == nil && x.Team == tm.ID {
				if x.Role == "lead" {
					row = lead
				} else {
					row = count[x.Member]
				}
				if row != nil {
					sessOf[x.ID] = row
				}
			}
			if row == nil {
				continue
			}
			fin := x.FinishedAt
			if fin == "" {
				fin = store.NowStr()
			}
			row.Sessions++
			row.Minutes += store.Minutes(x.StartedAt, fin)
		}
		for _, u := range recs {
			row := sessOf[u.Session]
			if row == nil && u.Team == tm.ID && u.Role == "lead" {
				row = lead
			}
			if row == nil && u.Team != tm.ID {
				continue
			}
			r.Tokens += u.Total()
			if row != nil {
				row.Tokens += u.Total()
			}
		}
		for _, row := range rows {
			r.Members = append(r.Members, *row)
		}
		out = append(out, r)
	}
	return out
}
