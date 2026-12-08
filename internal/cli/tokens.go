package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

func init() {
	reg("tokens", "[sync] | [--by person,agent,model,module,ms,task,session,day,branch,team,role] [--since D] [--until D] [--member who] [--ms M] [--json] | add --in N --out N [--cache-read N] [--cache-write N] [--model M] [--task ID] [--module X] [--agent A]", cmdTokens)
}

// autoSync collects new usage quietly; it never fails the calling command.
func autoSync(s *store.Store) {
	if os.Getenv("WD2LAW_NO_USAGE") != "" {
		return
	}
	_, _ = usage.Sync(s, usage.Env{})
}

func cmdTokens(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	switch e.pos(0) {
	case "sync":
		st, err := usage.Sync(s, usage.Env{})
		if err != nil {
			return err
		}
		var parts []string
		for _, k := range sortedIntKeys(st.Calls) {
			parts = append(parts, fmt.Sprintf("%s %d", k, st.Calls[k]))
		}
		if len(parts) == 0 {
			parts = []string{e.t("nothing new", "没有新数据")}
		}
		e.printf("%s: %s · %d %s\n", e.t("synced", "已同步"), strings.Join(parts, ", "), st.Records, e.t("rows", "行"))
		for _, er := range st.Errors {
			e.printf("⚠ %s\n", er)
		}
		return nil
	case "add":
		num := func(k string) (int64, error) {
			v := a.Str(k)
			if v == "" {
				return 0, nil
			}
			return strconv.ParseInt(v, 10, 64)
		}
		r := usage.Record{TS: hourOf(store.Now()).Format(time.RFC3339), Manual: true, N: 1,
			Agent: a.Str("agent"), Model: a.Str("model"), Module: a.Str("module"), By: s.MemberID(), Branch: s.Who.Branch}
		if a.Has("member") {
			r.By = s.ResolveMember(a.Str("member"))
		}
		if r.Agent == "" {
			r.Agent = s.Who.Agent
		}
		if r.Agent == "" {
			r.Agent = "other"
		}
		if r.Module == "" {
			r.Module = "-"
		}
		for k, p := range map[string]*int64{"in": &r.In, "out": &r.Out, "cache-read": &r.CR, "cache-write": &r.CW} {
			v, err := num(k)
			if err != nil {
				return badUsage("--%s must be a number", k)
			}
			*p = v
		}
		if r.Total() == 0 {
			return badUsage("give at least --in or --out")
		}
		if id := a.Str("task"); id != "" {
			t, err := s.Task(id)
			if err != nil {
				return err
			}
			r.Tasks, r.Ms = []string{t.ID}, t.Milestone
		} else if cur := s.CurrentSession(); cur != "" {
			if x, err := s.Session(cur); err == nil {
				r.Session, r.Tasks = x.ID, x.Tasks
				if len(x.Tasks) > 0 {
					r.Ms, _, _ = store.SplitTaskID(x.Tasks[0])
				}
			}
		}
		if err := usage.Append(s, []usage.Record{r}); err != nil {
			return err
		}
		e.printf("+%s tokens · %s · %s\n", usage.Human(r.Total()), r.Agent, strings.Join(r.Tasks, ","))
		return nil
	case "":
	default:
		return badUsage("unknown tokens action %q", e.pos(0))
	}

	if !a.Bool("no-sync") {
		autoSync(s)
	}
	recs, err := usage.Load(s)
	if err != nil {
		return err
	}
	f := usage.Filter{Since: a.Str("since"), Until: a.Str("until"), Milestone: strings.ToUpper(a.Str("ms"))}
	if a.Has("member") {
		f.Member = s.ResolveMember(a.Str("member"))
	}
	recs = usage.Keep(recs, f)
	dims := a.List("by")
	if len(dims) == 0 {
		dims = []string{"person", "agent", "module", "ms"}
	}
	for _, d := range dims {
		if !store.Contains(usage.Dimensions, d) {
			return badUsage("--by must be among %s", strings.Join(usage.Dimensions, ","))
		}
	}
	price := s.Project.Pricing
	total := usage.Group(recs, "", price)
	if a.Bool("json") {
		out := map[string]any{"total": total}
		for _, d := range dims {
			rows := usage.Group(recs, d, price)
			annotateBudgets(s, d, rows)
			out[d] = rows
		}
		return e.jsonOut(out)
	}
	if len(total) == 0 {
		e.printf("%s\n", e.t("no token usage recorded yet (supported: Claude Code, Codex, DeepSeek Harness, Hermes; others: `wd2law tokens add`)",
			"还没有 token 记录（自动采集：Claude Code、Codex、DeepSeek Harness、Hermes；其他 agent 用 `wd2law tokens add`）"))
		return nil
	}
	t := total[0]
	e.printf("%s %s · in %s · out %s · cache r/w %s/%s · %d %s%s\n", e.t("tokens", "token"), usage.Human(t.Total),
		usage.Human(t.In), usage.Human(t.Out), usage.Human(t.CR), usage.Human(t.CW), t.N, e.t("calls", "次调用"), costStr(t))
	for _, d := range dims {
		rows := usage.Group(recs, d, price)
		annotateBudgets(s, d, rows)
		e.printf("%s:", dimLabel(e, d))
		limit := 8
		if d == "day" {
			limit = 31
			if len(rows) > limit {
				rows = rows[len(rows)-limit:]
			}
		}
		for i, r := range rows {
			if i == limit {
				e.printf(" …")
				break
			}
			e.printf(" %s %s (%.0f%%)%s", r.Key, usage.Human(r.Total), float64(r.Total)*100/float64(t.Total), costStr(r))
			if r.Budget != "" {
				e.printf(" [%s %s %.0f%%]", e.t("budget", "预算"), r.Budget, r.BudgetPct)
			}
			if i < len(rows)-1 && i < limit-1 {
				e.printf(",")
			}
		}
		e.printf("\n")
	}
	return nil
}

func costStr(r usage.Row) string {
	if !r.Priced {
		return ""
	}
	return fmt.Sprintf(" ≈$%.2f", r.Cost)
}

func dimLabel(e *Env, d string) string {
	zh := map[string]string{"person": "按人", "agent": "按 agent", "model": "按模型", "module": "按模块", "ms": "按里程碑",
		"task": "按任务", "session": "按 session", "day": "按天", "branch": "按分支", "team": "按团队", "role": "按角色"}
	if e.zh {
		return zh[d]
	}
	return "by " + d
}

func sortedIntKeys(m map[string]int) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	for i := range ks {
		for j := i + 1; j < len(ks); j++ {
			if ks[j] < ks[i] {
				ks[i], ks[j] = ks[j], ks[i]
			}
		}
	}
	return ks
}

// hourOf is the start of t's hour in the project zone.
func hourOf(t time.Time) time.Time {
	t = t.In(store.Zone())
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, store.Zone())
}
