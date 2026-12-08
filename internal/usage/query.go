package usage

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// Dimensions understood by Group.
var Dimensions = []string{"person", "agent", "model", "module", "ms", "task", "session", "day", "branch", "team", "role"}

// Row is usage summed over one value of a dimension.
type Row struct {
	Key    string  `json:"key"`
	In     int64   `json:"in"`
	Out    int64   `json:"out"`
	CR     int64   `json:"cr"`
	CW     int64   `json:"cw"`
	Total  int64   `json:"total"`
	N      int64   `json:"calls"`
	Cost   float64 `json:"cost,omitempty"`
	Priced bool    `json:"priced,omitempty"`
	// Budget and BudgetPct are set for tasks and milestones that have a budget.
	Budget    string  `json:"budget,omitempty"`
	BudgetPct float64 `json:"budget_pct,omitempty"`
}

// Filter narrows records.
type Filter struct {
	Since, Until string // YYYY-MM-DD, inclusive
	Member       string // member id
	Milestone    string
}

// Keep applies a filter.
func Keep(recs []Record, f Filter) []Record {
	since, hasS := store.ParseTime(f.Since)
	until, hasU := store.ParseTime(f.Until)
	var out []Record
	for _, r := range recs {
		t, ok := store.ParseTime(r.TS)
		if !ok {
			continue
		}
		if hasS && t.Before(since) || hasU && !t.Before(until.Add(24*time.Hour)) {
			continue
		}
		if f.Member != "" && r.By != f.Member && "agent:"+r.Agent != f.Member {
			continue
		}
		if f.Milestone != "" && r.Ms != f.Milestone {
			continue
		}
		out = append(out, r)
	}
	return out
}

// Cost estimates a record's cost; ok is false when no price matches its model.
func Cost(r Record, pricing map[string]store.Price) (float64, bool) {
	best := ""
	for k := range pricing {
		if strings.HasPrefix(r.Model, k) && len(k) > len(best) {
			best = k
		}
	}
	if best == "" {
		return 0, false
	}
	p := pricing[best]
	cr, cw := p.CacheRead, p.CacheWrite
	if cr == 0 {
		cr = p.In
	}
	if cw == 0 {
		cw = p.In
	}
	return (float64(r.In)*p.In + float64(r.Out)*p.Out + float64(r.CR)*cr + float64(r.CW)*cw) / 1e6, true
}

// Group sums records by a dimension, largest first. Tasks split a record evenly.
func Group(recs []Record, dim string, pricing map[string]store.Price) []Row {
	m := map[string]*Row{}
	add := func(k string, r Record, share float64) {
		if k == "" {
			k = "-"
		}
		x := m[k]
		if x == nil {
			x = &Row{Key: k}
			m[k] = x
		}
		x.In += int64(float64(r.In) * share)
		x.Out += int64(float64(r.Out) * share)
		x.CR += int64(float64(r.CR) * share)
		x.CW += int64(float64(r.CW) * share)
		x.N += r.N
		if c, ok := Cost(r, pricing); ok {
			x.Cost += c * share
			x.Priced = true
		}
	}
	for _, r := range recs {
		switch dim {
		case "person":
			add(r.By, r, 1)
		case "agent":
			add(r.Agent, r, 1)
		case "model":
			add(r.Model, r, 1)
		case "module":
			add(r.Module, r, 1)
		case "ms":
			add(r.Ms, r, 1)
		case "session":
			add(r.Session, r, 1)
		case "team":
			add(dash(r.Team), r, 1)
		case "role":
			add(dash(r.Role), r, 1)
		case "branch":
			add(r.Branch, r, 1)
		case "day":
			add(day(r.TS), r, 1)
		case "task":
			if len(r.Tasks) == 0 {
				add("-", r, 1)
			}
			for _, t := range r.Tasks {
				add(t, r, 1/float64(len(r.Tasks)))
			}
		default:
			add("total", r, 1)
		}
	}
	out := make([]Row, 0, len(m))
	for _, x := range m {
		x.Total = x.In + x.Out + x.CR + x.CW
		out = append(out, *x)
	}
	sort.Slice(out, func(i, j int) bool {
		if dim == "day" {
			return out[i].Key < out[j].Key
		}
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func day(ts string) string {
	if t, ok := store.ParseTime(ts); ok {
		return t.In(store.Zone()).Format("2006-01-02")
	}
	return ts
}

// Human formats 1234567 as "1.2M".
func Human(n int64) string {
	f := float64(n)
	unit := ""
	switch {
	case n >= 1e9:
		f, unit = f/1e9, "B"
	case n >= 1e6:
		f, unit = f/1e6, "M"
	case n >= 1e3:
		f, unit = f/1e3, "K"
	default:
		return strconv.FormatInt(n, 10)
	}
	prec := 1
	if f >= 100 {
		prec = 0
	}
	s := strconv.FormatFloat(f, 'f', prec, 64)
	return strings.TrimSuffix(s, ".0") + unit
}

// dash stands in for an empty key.
func dash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}
