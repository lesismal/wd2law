package cli

import (
	"fmt"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

// budgetsFor maps task or milestone ids to their budgets.
func budgetsFor(s *store.Store, dim string) map[string]string {
	out := map[string]string{}
	switch dim {
	case "task":
		ts, _ := s.Tasks("")
		for _, t := range ts {
			if t.Budget != "" {
				out[t.ID] = t.Budget
			}
		}
	case "ms":
		ms, _ := s.Milestones()
		for _, m := range ms {
			if m.Budget != "" {
				out[m.ID] = m.Budget
			}
		}
	}
	return out
}

// annotateBudgets fills Budget and BudgetPct on task or milestone rows.
func annotateBudgets(s *store.Store, dim string, rows []usage.Row) {
	bs := budgetsFor(s, dim)
	for i := range rows {
		v := bs[rows[i].Key]
		if v == "" {
			continue
		}
		b, err := store.ParseBudget(v)
		if err != nil {
			continue
		}
		rows[i].Budget = v
		rows[i].BudgetPct, _ = b.Pct(rows[i].Total, rows[i].Cost, rows[i].Priced)
	}
}

// budgetNotes prints budget use for the given tasks and their milestones.
func budgetNotes(e *Env, s *store.Store, ids []string) {
	tb, mb := budgetsFor(s, "task"), budgetsFor(s, "ms")
	want := map[string]string{} // id -> dim
	var order []string
	for _, id := range ids {
		if tb[id] != "" {
			want[id] = "task"
			order = append(order, id)
		}
		if ms, _, ok := store.SplitTaskID(id); ok && mb[ms] != "" && want[ms] == "" {
			want[ms] = "ms"
			order = append(order, ms)
		}
	}
	if len(order) == 0 {
		return
	}
	recs, _ := usage.Load(s)
	rows := map[string]usage.Row{}
	for _, dim := range []string{"task", "ms"} {
		for _, r := range usage.Group(recs, dim, s.Project.Pricing) {
			rows[dim+"/"+r.Key] = r
		}
	}
	for _, id := range order {
		dim := want[id]
		v := tb[id]
		if dim == "ms" {
			v = mb[id]
		}
		b, err := store.ParseBudget(v)
		if err != nil {
			continue
		}
		r := rows[dim+"/"+id]
		pct, ok := b.Pct(r.Total, r.Cost, r.Priced)
		used := usage.Human(r.Total)
		if b.USD > 0 {
			used = fmt.Sprintf("$%.2f", r.Cost)
		}
		if !ok {
			e.printf("   budget %s: %s (%s)\n", id, v, e.t("set pricing in project.yaml to track a cost budget", "在 project.yaml 配置 pricing 才能统计成本预算"))
			continue
		}
		mark := "  "
		switch {
		case pct >= 100:
			mark = "⚠ " + e.t("over budget: ", "超出预算：")
		case pct >= 80:
			mark = "⚠ "
		}
		e.printf("   %sbudget %s: %s / %s (%.0f%%)\n", mark, id, used, v, pct)
	}
}
