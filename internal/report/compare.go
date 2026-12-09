package report

import (
	"fmt"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// PeriodStats is what one window looked like. Every number is counted from
// the records of that window, so two reports of the same window agree.
type PeriodStats struct {
	Since    string `json:"since"`
	Until    string `json:"until"`
	Done     int    `json:"done"`
	Dropped  int    `json:"dropped"`
	Added    int    `json:"added"`
	Sessions int    `json:"sessions"`
	Overdue  int    `json:"overdue"`
}

// Compare is a period against the window of the same length before it.
type Compare struct {
	Current  PeriodStats `json:"current"`
	Previous PeriodStats `json:"previous"`
}

// CompareWindow compares [since, until] with the window of the same length
// just before it. Both may be empty: then the period is the 28 days up to
// today.
func CompareWindow(s *store.Store, since, until string) *Compare {
	if until == "" {
		until = store.Today()
	}
	u, ok := store.ParseTime(until)
	if !ok {
		u = store.Now()
	}
	if since == "" {
		since = u.AddDate(0, 0, -27).Format("2006-01-02")
	}
	s0, ok := store.ParseTime(since)
	if !ok {
		s0 = u.AddDate(0, 0, -27)
	}
	u = time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, u.Location())
	days := int(u.Sub(s0).Hours()/24) + 1
	if days < 1 {
		days = 1
	}
	prevUntil := s0.AddDate(0, 0, -1)
	prevSince := prevUntil.AddDate(0, 0, -(days - 1))
	return &Compare{
		Current:  periodStats(s, since, until),
		Previous: periodStats(s, prevSince.Format("2006-01-02"), prevUntil.Format("2006-01-02")),
	}
}

func periodStats(s *store.Store, since, until string) PeriodStats {
	p := PeriodStats{Since: since, Until: until}
	in := func(ts string) bool {
		d, ok := dateOf(ts)
		if !ok {
			return false
		}
		day := d.Format("2006-01-02")
		return day >= since && day <= until
	}
	tasks, _ := s.Tasks("")
	for _, t := range tasks {
		if in(t.CreatedAt) {
			p.Added++
		}
		switch t.Status {
		case store.TaskDone:
			if in(t.FinishedAt) {
				p.Done++
				if d, ok := dateOf(t.FinishedAt); ok && t.Due != "" && d.Format("2006-01-02") > t.Due {
					p.Overdue++
				}
			}
		case store.TaskDropped:
			if in(t.UpdatedAt) {
				p.Dropped++
			}
		default:
			if t.Due != "" && t.Due < until {
				p.Overdue++ // still open at the end of the window
			}
		}
	}
	xs, _ := s.Sessions(true)
	for _, x := range xs {
		if in(x.StartedAt) {
			p.Sessions++
		}
	}
	return p
}

// Delta renders "before → after (+n)" for a comparison card.
func Delta(before, after int) string {
	d := after - before
	switch {
	case d > 0:
		return fmt.Sprintf("%d → %d (+%d)", before, after, d)
	case d < 0:
		return fmt.Sprintf("%d → %d (%d)", before, after, d)
	}
	return fmt.Sprintf("%d → %d (=)", before, after)
}
