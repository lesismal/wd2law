package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// wd2law retro looks back over a period and proposes project rules from what
// actually happened: skipped or failed verify, tasks without acceptance
// criteria, work done without evidence, commits outside sessions, overdue
// tasks, stale work. It only proposes; --apply writes the lines into
// .wd2law/rules/project.md (replacing the previous proposal) and syncs the
// managed block, so the change is visible in CLAUDE.md / AGENTS.md.

func init() {
	reg("retro", "[--since D] [--until D] [--apply] [--json]   look back over the period and propose project rules from what happened (verify, acceptance, evidence, commits, overdue); --apply writes them to the project rules", cmdRetro)
}

// retroStats is what the period looked like.
type retroStats struct {
	TasksDone        int      `json:"tasks_done"`
	TasksDropped     int      `json:"tasks_dropped"`
	Overdue          int      `json:"overdue"`
	CycleDays        float64  `json:"cycle_days"` // median, done tasks
	Sessions         int      `json:"sessions"`
	Checkpoints      int      `json:"checkpoints"`
	VerifyFailed     int      `json:"verify_failed"`
	VerifySkipped    int      `json:"verify_skipped"`
	NoAcceptance     int      `json:"no_acceptance"`
	UntrackedCommits int      `json:"untracked_commits"`
	Findings         []string `json:"findings,omitempty"` // "L04 ×3", worst first
}

// retroRule is one proposed project rule and why.
type retroRule struct {
	ID    string `json:"id"`
	Rule  string `json:"rule"`
	Why   string `json:"why"`
	Count int    `json:"count"`
}

// retroData is the whole retro, for --json.
type retroData struct {
	Project     string      `json:"project"`
	Since       string      `json:"since"`
	Until       string      `json:"until"`
	Stats       retroStats  `json:"stats"`
	Suggestions []retroRule `json:"suggestions"`
}

func cmdRetro(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	for _, k := range []string{"since", "until"} {
		if err := checkDate(a.Str(k)); err != nil {
			return err
		}
	}
	until := a.Str("until")
	if until == "" {
		until = store.Today()
	}
	since := a.Str("since")
	if since == "" {
		since = store.Now().AddDate(0, 0, -28).Format("2006-01-02")
	}
	d, err := retroCompute(s, since, until)
	if err != nil {
		return err
	}
	_ = s.EmitMeta("retro", since, "", until, fmt.Sprintf("%d done · %d rules", d.Stats.TasksDone, len(d.Suggestions)),
		map[string]string{"verify_failed": fmt.Sprint(d.Stats.VerifyFailed), "verify_skipped": fmt.Sprint(d.Stats.VerifySkipped)})
	if a.Bool("json") {
		return e.jsonOut(d)
	}
	printRetro(e, d)
	if a.Bool("apply") {
		files, err := retroApply(s, d.Suggestions)
		if err != nil {
			return err
		}
		e.printf("\n%s %s → %s\n", e.t("rules written and synced:", "规则已写入并同步："), s.Path("rules", "project.md"), strings.Join(files, ", "))
		_ = s.EmitMeta("rules.apply", "", "", "", "retro", map[string]string{"rules": fmt.Sprint(len(d.Suggestions)), "files": strings.Join(files, ",")})
		return nil
	}
	if len(d.Suggestions) > 0 {
		e.printf("\n%s `wd2law retro --apply`\n", e.t("write these into the project rules:", "把以上写入项目规则："))
	}
	return nil
}

// retroCompute gathers the period and derives the proposals.
func retroCompute(s *store.Store, since, until string) (*retroData, error) {
	d := &retroData{Project: s.Project.Name, Since: since, Until: until}
	tasks, err := s.Tasks("")
	if err != nil {
		return nil, err
	}
	var cycles []float64
	inPeriod := func(ts string) bool {
		day := dateOf(ts)
		return day != "" && day >= since && day <= until
	}
	for _, t := range tasks {
		switch t.Status {
		case store.TaskDone:
			if !inPeriod(t.FinishedAt) {
				continue
			}
			d.Stats.TasksDone++
			if fin := dateOf(t.FinishedAt); fin != "" && t.Due != "" && fin > t.Due {
				d.Stats.Overdue++
			}
			if st, ok := store.ParseTime(t.StartedAt); ok {
				if end, ok := store.ParseTime(t.FinishedAt); ok && end.After(st) {
					cycles = append(cycles, end.Sub(st).Hours()/24)
				}
			}
		case store.TaskDropped:
			if inPeriod(t.FinishedAt) {
				d.Stats.TasksDropped++
			}
		default:
			if t.Due != "" && t.Due < until {
				d.Stats.Overdue++ // still open and past its due date
			}
		}
	}
	d.Stats.CycleDays = median(cycles)

	xs, _ := s.Sessions(true)
	for _, x := range xs {
		if day := dateOf(x.StartedAt); day != "" && day >= since && day <= until {
			d.Stats.Sessions++
		}
	}

	evs, _ := s.Events()
	for _, ev := range evs {
		if day := dateOf(ev.TS); day == "" || day < since || day > until {
			continue
		}
		switch {
		case ev.Kind == "verify" && ev.To == "fail":
			d.Stats.VerifyFailed++
		case ev.Kind == "session.checkpoint":
			d.Stats.Checkpoints++
		case ev.Kind == "task.status" && ev.To == store.TaskDone && ev.Meta["verify"] == "skipped":
			d.Stats.VerifySkipped++
		}
	}

	// record quality: the same checks `wd2law doctor` runs
	counts := map[string]int{}
	for _, f := range lint(s) {
		counts[f.ID]++
	}
	d.Stats.NoAcceptance = counts["L04"]
	d.Stats.UntrackedCommits = counts["L06"]
	var ids []string
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if counts[ids[i]] != counts[ids[j]] {
			return counts[ids[i]] > counts[ids[j]]
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		d.Stats.Findings = append(d.Stats.Findings, fmt.Sprintf("%s ×%d", id, counts[id]))
	}

	zh := s.Project.Language == "zh"
	add := func(id string, n int, rule, why string) {
		if n > 0 {
			d.Suggestions = append(d.Suggestions, retroRule{ID: id, Rule: rule, Why: why, Count: n})
		}
	}
	if n := d.Stats.VerifyFailed + d.Stats.VerifySkipped; n > 0 {
		add("S01", n, t2(zh, "验证没通过就不要 `done`；确需跳过时写明原因，并在下次复盘时确认补上。",
			"Do not `done` while verify fails; when it must be skipped, say why and make it up before the next retro."),
			t2(zh, fmt.Sprintf("%d 次验证失败或跳过", n), fmt.Sprintf("%d failed or skipped verifications", n)))
	}
	add("S02", d.Stats.NoAcceptance, t2(zh, "任务开始前写好验收标准：`task set <ID> --accept \"...\"`。",
		"Give every task acceptance criteria before it starts: `task set <ID> --accept \"...\"`."),
		t2(zh, fmt.Sprintf("%d 个任务没有验收标准", d.Stats.NoAcceptance), fmt.Sprintf("%d tasks have none", d.Stats.NoAcceptance)))
	add("S03", counts["L03"], t2(zh, "完成任务用 `wd2law done`，让 session 和提交留下证据，不要只改状态。",
		"Finish tasks with `wd2law done`, so a session and commits are the evidence; do not just change the status."),
		t2(zh, fmt.Sprintf("%d 个任务完成时没有证据", counts["L03"]), fmt.Sprintf("%d tasks were done without evidence", counts["L03"])))
	add("S04", d.Stats.UntrackedCommits, t2(zh, "在工作 session 内提交；漏掉的用 `wd2law task adopt` 补录。",
		"Commit inside the work session; adopt what you missed with `wd2law task adopt`."),
		t2(zh, fmt.Sprintf("%d 个提交不属于任何任务", d.Stats.UntrackedCommits), fmt.Sprintf("%d commits belong to no task", d.Stats.UntrackedCommits)))
	add("S05", d.Stats.Overdue, t2(zh, "任务按天拆分；来不及的先改截止时间或拆分，不要留着过期日期。",
		"Split tasks small enough to finish in days; move the due date or split a task instead of leaving it overdue."),
		t2(zh, fmt.Sprintf("%d 个任务超期", d.Stats.Overdue), fmt.Sprintf("%d tasks are overdue", d.Stats.Overdue)))
	add("S06", counts["L07"], t2(zh, "进行中超过一周没有进展的任务，先 `note`，或暂停/放弃。",
		"A task in progress for over a week with no activity: `note` on it, or pause/drop it."),
		t2(zh, fmt.Sprintf("%d 个任务长期无进展", counts["L07"]), fmt.Sprintf("%d tasks went stale", counts["L07"])))
	add("S07", counts["L01"], t2(zh, "标题写清楚做什么，不要用状态词或记录编号。",
		"Titles say what the work is: not a status word, not a record id."),
		t2(zh, fmt.Sprintf("%d 条记录标题有问题", counts["L01"]), fmt.Sprintf("%d records have a bad title", counts["L01"])))
	add("S08", counts["L08"], t2(zh, "跨仓库依赖要指向存在的成员和任务。",
		"Cross-repo dependencies must point at a member and a task that exist."),
		t2(zh, fmt.Sprintf("%d 个跨仓库依赖无法解析", counts["L08"]), fmt.Sprintf("%d cross-repo dependencies do not resolve", counts["L08"])))
	if d.Stats.Sessions > 0 && d.Stats.Checkpoints == 0 {
		add("S09", d.Stats.Sessions, t2(zh, "上下文变长或阶段完成时 `wd2law note`，让交接有据可查。",
			"When the context grows or a stage ends, `wd2law note`, so the handoff has its facts."),
			t2(zh, "本期没有一次进展记录", "no progress was recorded this period"))
	}
	sort.SliceStable(d.Suggestions, func(i, j int) bool {
		if d.Suggestions[i].Count != d.Suggestions[j].Count {
			return d.Suggestions[i].Count > d.Suggestions[j].Count
		}
		return d.Suggestions[i].ID < d.Suggestions[j].ID
	})
	return d, nil
}

// t2 picks the project's language: calls read (zh, Chinese, English).
func t2(zh bool, cn, en string) string {
	if zh {
		return cn
	}
	return en
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2
}

func printRetro(e *Env, d *retroData) {
	st := d.Stats
	cycle := "-"
	switch {
	case st.CycleDays <= 0:
	case st.CycleDays < 1:
		cycle = fmt.Sprintf("%.0fm", st.CycleDays*24*60)
	default:
		cycle = fmt.Sprintf("%.1fd", st.CycleDays)
	}
	e.printf("%s %s → %s · %d %s · %d %s · %s %s · %s %d\n", e.t("retro", "复盘"), d.Since, d.Until,
		st.TasksDone, e.t("done", "完成"), st.TasksDropped, e.t("dropped", "放弃"),
		e.t("median cycle", "中位周期"), cycle, e.t("overdue", "超期"), st.Overdue)
	e.printf("%s %d · %s %d · %s %d/%d · %s %d\n", e.t("sessions", "session"), st.Sessions,
		e.t("checkpoints", "进展记录"), st.Checkpoints,
		e.t("verify failed/skipped", "验证失败/跳过"), st.VerifyFailed, st.VerifySkipped,
		e.t("commits outside tasks", "不属于任务的提交"), st.UntrackedCommits)
	if len(st.Findings) > 0 {
		e.printf("%s %s\n", e.t("record findings:", "记录问题："), strings.Join(st.Findings, ", "))
	}
	if len(d.Suggestions) == 0 {
		e.printf("%s\n", e.t("nothing to change: the period looks clean", "没有需要调整的：本期看起来干净"))
		return
	}
	e.printf("\n%s\n", e.t("proposed rules:", "建议加入的规则："))
	for _, s := range d.Suggestions {
		e.printf("  %s %s\n     %s\n", s.ID, s.Rule, s.Why)
	}
}

// retroApply writes the proposals into the project rules, replacing an earlier
// proposal as a whole so repeated retros do not pile up.
func retroApply(s *store.Store, rules []retroRule) ([]string, error) {
	path := s.Path("rules", "project.md")
	b, _ := os.ReadFile(path)
	body := string(b)
	var sb strings.Builder
	sb.WriteString("## Retro\n")
	for _, r := range rules {
		sb.WriteString("- " + r.Rule + "\n")
	}
	if len(rules) == 0 {
		// drop an earlier proposal: nothing holds this period
		if !strings.Contains(body, "## Retro") {
			return nil, nil
		}
	}
	body = replaceSection(body, "Retro", sb.String())
	if err := store.WriteFile(path, []byte(body)); err != nil {
		return nil, err
	}
	return syncRules(s)
}
