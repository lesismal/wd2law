package cli

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lesismal/wd2law/internal/store"
)

// Finding is one record-quality warning from `wd2law doctor`.
type Finding struct {
	ID      string `json:"id"`      // rule id, e.g. L01
	Rule    string `json:"rule"`    // short rule name
	Target  string `json:"target"`  // record id, e.g. M1-T03 or D003
	Message string `json:"message"` // what is wrong
}

// lintRules names each rule; the ids are part of the output contract.
var lintRules = map[string]string{
	"L01": "title",
	"L02": "dates",
	"L03": "done-without-evidence",
	"L04": "no-acceptance",
	"L05": "decision-sections",
	"L06": "untracked-commits",
	"L07": "stale",
	"L08": "cross-repo-deps",
}

var idLike = regexp.MustCompile(`(?i)^(M\d+(-T\d+)?|D\d+|S\d{8}-\d{6})$`)

// badTitle says why a title is not a real title ("" when it is fine).
func badTitle(title string) string {
	t := strings.TrimSpace(title)
	switch {
	case utf8.RuneCountInString(t) < 2:
		return "title is too short"
	case idLike.MatchString(t):
		return "title is a record id"
	}
	for _, set := range [][]string{store.MsStatuses, store.TaskStatuses, store.DecStatuses, {store.SessOpen, store.SessPaused, store.SessClosed}} {
		if store.Contains(set, strings.ToLower(t)) {
			return "title is a status word"
		}
	}
	return ""
}

func dateOf(ts string) string {
	t, ok := store.ParseTime(ts)
	if !ok {
		return ""
	}
	return t.In(store.Zone()).Format("2006-01-02")
}

// lint runs the record-quality rules over a project.
func lint(s *store.Store) []Finding {
	var out []Finding
	ignore := map[string]bool{}
	stale := 7
	if c := s.Project.Lint; c != nil {
		for _, id := range c.Ignore {
			ignore[strings.ToUpper(id)] = true
		}
		if c.StaleDays > 0 {
			stale = c.StaleDays
		}
	}
	add := func(id, target, format string, a ...any) {
		if !ignore[id] {
			out = append(out, Finding{ID: id, Rule: lintRules[id], Target: target, Message: fmt.Sprintf(format, a...)})
		}
	}
	dates := func(target string, m store.Meta, sameDayOK bool) {
		if m.PlannedStart != "" && m.Due != "" && m.PlannedStart > m.Due {
			add("L02", target, "planned start %s is after due %s", m.PlannedStart, m.Due)
		}
		if c := dateOf(m.CreatedAt); c != "" && m.Due != "" && (m.Due < c || (!sameDayOK && m.Due == c)) {
			add("L02", target, "due %s is not after creation (%s)", m.Due, c)
		}
	}

	ms, _ := s.Milestones()
	for _, m := range ms {
		if r := badTitle(m.Title); r != "" {
			add("L01", m.ID, "%s: %q", r, m.Title)
		}
		if m.Status != store.MsDone && m.Status != store.MsDropped {
			dates(m.ID, m.Meta, false)
		}
	}

	tasks, _ := s.Tasks("")
	xs, _ := s.Sessions(true)
	inSession := map[string]bool{}
	for _, x := range xs {
		for _, id := range x.Tasks {
			inSession[id] = true
		}
	}
	evs, _ := s.Events()
	importedDone := map[string]bool{}
	adopted := map[string]bool{}
	last := map[string]string{}
	for _, ev := range evs {
		if ev.ID == "" {
			continue
		}
		last[ev.ID] = ev.TS
		if ev.Kind == "task.add" && ev.To == store.TaskDone {
			importedDone[ev.ID] = true
		}
		if ev.Kind == "task.adopt" {
			adopted[ev.ID] = true
		}
	}
	cut := store.Now().Add(-time.Duration(stale) * 24 * time.Hour)
	for _, t := range tasks {
		if r := badTitle(t.Title); r != "" {
			add("L01", t.ID, "%s: %q", r, t.Title)
		}
		open := t.Status != store.TaskDone && t.Status != store.TaskDropped
		if open {
			dates(t.ID, t.Meta, true)
			if section(t.Body, "Acceptance", "验收标准") == "" {
				add("L04", t.ID, "no acceptance criteria (task set %s --accept \"...\")", t.ID)
			}
		}
		if t.Status == store.TaskDone && !inSession[t.ID] && !importedDone[t.ID] && !adopted[t.ID] && len(t.Commits) == 0 {
			add("L03", t.ID, "done but no session or commit worked on it")
		}
		if open {
			for _, d := range t.Deps {
				if _, _, cross := store.SplitRef(d); !cross {
					continue
				}
				if err := s.CheckRef(d); err != nil {
					add("L08", t.ID, "%v", err)
				}
			}
		}
		if t.Status == store.TaskDoing {
			if ts, ok := store.ParseTime(last[t.ID]); ok && ts.Before(cut) {
				add("L07", t.ID, "doing with no activity since %s", short(last[t.ID]))
			}
		}
	}

	ds, _ := s.Decisions()
	for _, d := range ds {
		if r := badTitle(d.Title); r != "" {
			add("L01", d.ID, "%s: %q (decide set %s --title \"...\")", r, d.Title, d.ID)
		}
		var miss []string
		for _, sec := range [][]string{{"Context", "背景"}, {"Decision", "决定"}, {"Consequences", "影响"}} {
			if section(d.Body, sec...) == "" {
				miss = append(miss, sec[0])
			}
		}
		if len(miss) > 0 && d.Status != store.DecSuperseded {
			add("L05", d.ID, "missing section(s): %s", strings.Join(miss, ", "))
		}
	}

	if n := len(untrackedCommits(s)); n > 0 {
		add("L06", "HEAD", "%d commit(s) belong to no task (wd2law task adopt <range> --ms M \"title\")", n)
	}
	return out
}
