package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

// Labels holds the per-language strings used by renderers.
type Labels map[string]string

var labels = map[string]Labels{
	"en": {
		"progress": "Progress", "milestones": "Milestones", "team_spend": "Team & spend", "exec_summary": "Executive summary", "what_changed": "What changed", "next": "Next",
		"current_ms": "Current milestone", "delivery": "Delivery", "watch": "Risks", "milestone": "Milestone",
		"progress_col": "Progress", "delivery_col": "Delivery", "slip_col": "Slip", "task": "Task", "date": "Date",
		"no_due": "No due date", "in_progress": "In progress", "on_time": "On time", "contributors": "Contributors",
		"kind": "Kind", "recent_sessions": "Recent sessions", "token_mix": "Token mix", "token_total": "Tokens",
		"conclusion": "Takeaway", "action": "Action", "overall": "Overall", "full_period": "Full period",
		"remaining_tasks": "Remaining", "scope": "scope", "human_kind": "Human", "agent_kind": "Agent",
		"overdue_blocked": "Overdue / blocked", "in_flight": "In flight", "open_tasks": "open", "close_hint": "Confirm acceptance before closing", "no_done": "No completed tasks yet", "tasks": "Tasks", "done": "done", "doing": "doing",
		"review": "review", "todo": "todo", "blocked": "blocked", "dropped": "dropped", "overdue": "overdue",
		"planned": "planned", "active": "active", "people": "Contributors", "sessions": "Open sessions",
		"id": "ID", "title": "Title", "status": "Status", "owner": "Owner", "due": "Due", "start": "Start",
		"finish": "Finished", "slip": "Slip (days)", "est": "Est.", "actual": "Actual", "waiting": "Waiting on",
		"generated": "Generated", "by": "by", "risks": "Risks & blockers", "over_budget": "over token budget", "overview": "Overview",
		"timeline": "Milestone flow", "gantt": "Schedule: plan vs actual", "burn": "Burndown",
		"summary": "Summary & next steps", "period_done": "done in period", "complete": "complete",
		"remaining": "remaining", "ideal": "ideal", "today": "today", "human": "People", "agent": "Agents",
		"tasks_done": "tasks done", "hours": "hours", "none": "None", "decisions": "decisions",
		"report": "Progress Report", "plan": "plan", "actual_bar": "actual", "early": "early", "late": "late",
		"members": "members", "nothing_blocked": "No blocked or overdue tasks.", "d": "d", "next_up": "In progress & next up", "tokens": "Token usage", "tok": "Tokens", "by_person": "By person", "by_agent": "By agent", "by_model": "By model", "by_module": "By module", "by_ms": "By milestone", "input": "input", "output": "output", "cache": "cache", "cost": "est. cost", "calls": "model calls", "daily": "Tokens per day", "cache_share": "from cache", "unattributed": "(unattributed)",
		"team": "Team", "teams": "Teams", "role": "Role", "mode": "mode", "pipeline": "Pipeline", "lead": "lead", "running": "running", "closed": "closed",
		"idle": "idle", "queued": "queued", "stopped": "stopped", "new": "new", "merge": "merge", "impl": "impl", "test": "test", "stage": "Stage",
		"merged": "merged", "sent_back": "sent back", "submits": "handed on", "approves": "approved", "time": "Time", "agent_model": "Agent", "sess": "Sessions",
		"member": "Member", "branch": "Branch", "team_tasks": "tasks", "st_review": "review",
		"compare": "Period comparison", "created": "tasks added",
	},
	"zh": {
		"progress": "进度", "milestones": "里程碑", "team_spend": "团队与投入", "exec_summary": "执行摘要", "what_changed": "本期结论", "next": "接下来",
		"current_ms": "当前里程碑", "delivery": "交付明细", "watch": "风险与关注", "milestone": "里程碑",
		"progress_col": "进度", "delivery_col": "交付", "slip_col": "偏差", "task": "任务", "date": "日期",
		"no_due": "无截止", "in_progress": "进行中", "on_time": "按时", "contributors": "参与成员",
		"kind": "类型", "recent_sessions": "最近会话", "token_mix": "Token 结构", "token_total": "Token 总量",
		"conclusion": "结论", "action": "动作", "overall": "整体完成度", "full_period": "全周期",
		"remaining_tasks": "剩余任务", "scope": "范围", "human_kind": "人", "agent_kind": "Agent",
		"overdue_blocked": "延期与阻塞", "in_flight": "在途", "open_tasks": "未完成", "close_hint": "关闭前确认验收标准", "no_done": "本期无已完成任务", "tasks": "任务", "done": "已完成", "doing": "进行中",
		"review": "待审核", "todo": "未开始", "blocked": "阻塞", "dropped": "已取消", "overdue": "已延期",
		"planned": "计划中", "active": "进行中", "people": "成员贡献", "sessions": "进行中的 session",
		"id": "编号", "title": "名称", "status": "状态", "owner": "负责人", "due": "截止", "start": "开始",
		"finish": "完成", "slip": "偏差(天)", "est": "预估", "actual": "实际", "waiting": "等待",
		"generated": "生成于", "by": "生成人", "risks": "风险与阻塞", "over_budget": "超出 token 预算", "overview": "总览",
		"timeline": "里程碑流程", "gantt": "排期：计划 vs 实际", "burn": "燃尽图",
		"summary": "结论与下一步", "period_done": "本期完成", "complete": "完成率",
		"remaining": "剩余", "ideal": "理想", "today": "今天", "human": "人员", "agent": "Agent",
		"tasks_done": "完成任务", "hours": "小时", "none": "无", "decisions": "项决策",
		"report": "项目进度报告", "plan": "计划", "actual_bar": "实际", "early": "提前", "late": "延期",
		"members": "成员", "nothing_blocked": "没有阻塞或延期的任务。", "d": " 天", "next_up": "进行中与下一步", "tokens": "Token 用量", "tok": "Token", "by_person": "按人", "by_agent": "按 agent", "by_model": "按模型", "by_module": "按功能模块", "by_ms": "按里程碑", "input": "输入", "output": "输出", "cache": "缓存", "cost": "估算成本", "calls": "次模型调用", "daily": "每日 token", "cache_share": "来自缓存", "unattributed": "（未归属）",
		"team": "团队", "teams": "团队", "role": "角色", "mode": "模式", "pipeline": "流水线", "lead": "主管", "running": "运行中", "closed": "已结束",
		"idle": "空闲", "queued": "排队", "stopped": "已停止", "new": "新加入", "merge": "合并", "impl": "实现", "test": "测试", "stage": "阶段",
		"merged": "已合并", "sent_back": "打回", "submits": "交出", "approves": "通过", "time": "时长", "agent_model": "Agent", "sess": "Session 数",
		"member": "成员", "branch": "分支", "team_tasks": "任务", "st_review": "审核",
		"compare": "周期对比", "created": "新增任务",
	},
}

// biOverride holds bilingual labels that do not read well as "中文 / English".
var biOverride = Labels{
	"d": "d", "unattributed": "(未归属 / unattributed)",
}

func init() {
	bi := Labels{}
	for k, en := range labels["en"] {
		zh := labels["zh"][k]
		switch {
		case biOverride[k] != "":
			bi[k] = biOverride[k]
		case zh == "" || zh == en:
			bi[k] = en
		default:
			bi[k] = zh + " / " + en
		}
	}
	labels["bi"] = bi
}

// Bi returns the bilingual (Chinese / English) labels that reports use,
// whatever language the project was initialized with.
func Bi() Labels { return labels["bi"] }

// L returns labels for a language ("zh", "en" or "bi").
func L(lang string) Labels {
	if l, ok := labels[lang]; ok {
		return l
	}
	return labels["en"]
}

// S returns a status label.
func (l Labels) S(status string) string {
	if v, ok := l[status]; ok {
		return v
	}
	return status
}

// St returns a team stage or role label ("review" there is a stage, not a task status).
func (l Labels) St(stage string) string {
	if v, ok := l["st_"+stage]; ok {
		return v
	}
	return l.S(stage)
}

// Bar draws a text progress bar.
func Bar(p float64, width int) string {
	n := int(p/100*float64(width) + 0.5)
	if n > width {
		n = width
	}
	return strings.Repeat("█", n) + strings.Repeat("░", width-n)
}

// Markdown writes a full Markdown report (tables + Mermaid charts).
func Markdown(w io.Writer, d *Data) {
	l := Bi()
	fmt.Fprintf(w, "# %s · %s\n\n", d.Project, l["report"])
	fmt.Fprintf(w, "> %s %s · %s %s\n\n", l["generated"], d.GeneratedAt[:16], l["by"], d.GeneratedBy)
	t := d.Totals
	fmt.Fprintf(w, "**%s %.1f%%** (%d/%d) · %s %d · %s %d · %s %d · %s %d · %s %d\n\n",
		l["complete"], t.Percent, t.Done, t.Tasks-t.Dropped, l["doing"], t.Doing+t.Review, l["todo"], t.Todo,
		l["blocked"], t.Blocked, l["overdue"], t.Overdue, l["period_done"], t.PeriodDn)
	if c := d.Compare; c != nil {
		fmt.Fprintf(w, "## %s\n\n| %s | %s → %s | %s → %s |\n|---|---|---|\n", l["compare"],
			l["title"], c.Previous.Since, c.Previous.Until, c.Current.Since, c.Current.Until)
		fmt.Fprintf(w, "| %s | %d | %d |\n", l["done"], c.Previous.Done, c.Current.Done)
		fmt.Fprintf(w, "| %s | %d | %d |\n", l["created"], c.Previous.Added, c.Current.Added)
		fmt.Fprintf(w, "| %s | %d | %d |\n", l["sess"], c.Previous.Sessions, c.Current.Sessions)
		fmt.Fprintf(w, "| %s | %d | %d |\n\n", l["overdue"], c.Previous.Overdue, c.Current.Overdue)
	}
	if d.Summary != "" {
		fmt.Fprintf(w, "## %s\n\n%s\n\n", l["summary"], d.Summary)
	}
	if len(d.Milestones) > 0 {
		fmt.Fprintf(w, "## %s\n\n", l["timeline"])
		fmt.Fprintln(w, "```mermaid")
		Mermaid(w, d)
		fmt.Fprintln(w, "```")
		fmt.Fprintln(w)
		fmt.Fprintf(w, "| %s | %s | %s | %s | %s | %s | %s |\n|---|---|---|---|---|---|---|\n",
			l["id"], l["title"], l["status"], l["progress"], l["owner"], l["due"], l["slip"])
		for _, m := range d.Milestones {
			fmt.Fprintf(w, "| %s | %s | %s | %s %.0f%% (%d/%d) | %s | %s | %s |\n", m.ID, esc(m.Title), l.S(m.Status),
				Bar(m.Percent, 10), m.Percent, m.Done, m.Total, m.Owner, m.Due, slip(m.SlipDays))
		}
		fmt.Fprintln(w)
	}
	if gantt := MermaidGantt(d); gantt != "" {
		fmt.Fprintf(w, "## %s\n\n```mermaid\n%s```\n\n", l["gantt"], gantt)
	}
	if len(d.Tasks) > 0 {
		fmt.Fprintf(w, "## %s\n\n| %s | %s | %s | %s | %s | %s | %s | %s |\n|---|---|---|---|---|---|---|---|\n",
			l["tasks"], l["id"], l["title"], l["status"], l["owner"], l["start"], l["due"], l["finish"], l["slip"])
		for _, r := range d.Tasks {
			st := l.S(r.Status)
			if r.Overdue {
				st += " ⚠"
			}
			fmt.Fprintf(w, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", r.ID, esc(r.Title), st,
				owners(r), day(r.StartedAt), r.Due, day(r.FinishedAt), slip(r.SlipDays))
		}
		fmt.Fprintln(w)
	}
	if len(d.People) > 0 {
		fmt.Fprintf(w, "## %s\n\n| %s | | %s | %s |\n|---|---|---|---|\n", l["people"], l["owner"], l["tasks_done"], l["hours"])
		for _, c := range d.People {
			fmt.Fprintf(w, "| %s | %s | %d | %.1f |\n", c.Name, l[c.Kind], c.TasksDone, float64(c.Minutes)/60)
		}
		fmt.Fprintln(w)
	}
	if tk := d.Tokens; tk != nil {
		tt := tk.Total
		fmt.Fprintf(w, "## %s\n\n**%s** · %s %s · %s %s · %s %s/%s · %d %s", l["tokens"], usage.Human(tt.Total),
			l["input"], usage.Human(tt.In), l["output"], usage.Human(tt.Out), l["cache"], usage.Human(tt.CR), usage.Human(tt.CW), tt.N, l["calls"])
		if tt.Priced {
			fmt.Fprintf(w, " · %s $%.2f", l["cost"], tt.Cost)
		}
		fmt.Fprint(w, "\n\n")
		for _, g := range []struct {
			label string
			rows  []usage.Row
		}{{l["by_person"], tk.ByPerson}, {l["by_agent"], tk.ByAgent}, {l["by_model"], tk.ByModel}, {l["by_module"], tk.ByModule}, {l["by_ms"], tk.ByMs}} {
			fmt.Fprintf(w, "| %s | %s | %% | %s | %s | %s |\n|---|---|---|---|---|---|\n", g.label, l["tok"], l["input"], l["output"], l["cache"])
			for i, r := range g.rows {
				if i == 10 {
					break
				}
				name := r.Key
				if n, ok := tk.Names[r.Key]; ok {
					name = n
				}
				if name == "-" {
					name = l["unattributed"]
				}
				fmt.Fprintf(w, "| %s | %s | %.0f%% | %s | %s | %s |\n", esc(name), usage.Human(r.Total), share(r.Total, tt.Total),
					usage.Human(r.In), usage.Human(r.Out), usage.Human(r.CR+r.CW))
			}
			fmt.Fprintln(w)
		}
	}
	if len(d.Teams) > 0 {
		teamsMarkdown(w, d, l)
	}
	fmt.Fprintf(w, "## %s\n\n", l["risks"])
	risky := false
	for _, r := range d.Tasks {
		over := r.BudgetPct >= 100 && r.Status != "done" && r.Status != "dropped"
		if r.Status == "blocked" || r.Overdue || (len(r.WaitingOn) > 0 && r.Status != "done") || over {
			risky = true
			fmt.Fprintf(w, "- **%s** %s — %s", r.ID, esc(r.Title), l.S(r.Status))
			if r.Overdue {
				fmt.Fprintf(w, ", %s %d", l["late"], r.SlipDays)
			}
			if len(r.WaitingOn) > 0 {
				fmt.Fprintf(w, ", %s %s", l["waiting"], strings.Join(r.WaitingOn, ", "))
			}
			if over {
				fmt.Fprintf(w, ", %s %.0f%% (%s)", l["over_budget"], r.BudgetPct, r.Budget)
			}
			fmt.Fprintln(w)
		}
	}
	if !risky {
		fmt.Fprintln(w, l["nothing_blocked"])
	}
}

// Mermaid writes a milestone flowchart (without the fence).
func Mermaid(w io.Writer, d *Data) {
	fmt.Fprintln(w, "flowchart LR")
	for i, m := range d.Milestones {
		label := fmt.Sprintf("%s %s<br/>%.0f%%", m.ID, esc(m.Title), m.Percent)
		if m.Due != "" {
			label += " · " + m.Due[5:]
		}
		fmt.Fprintf(w, "  %s[\"%s\"]:::%s\n", m.ID, strings.ReplaceAll(label, `"`, "'"), msClass(m))
		if i > 0 {
			fmt.Fprintf(w, "  %s --> %s\n", d.Milestones[i-1].ID, m.ID)
		}
	}
	fmt.Fprintln(w, "  classDef done fill:#16a34a,color:#fff,stroke:#15803d")
	fmt.Fprintln(w, "  classDef active fill:#2563eb,color:#fff,stroke:#1d4ed8")
	fmt.Fprintln(w, "  classDef planned fill:#f1f5f9,color:#334155,stroke:#94a3b8,stroke-dasharray:4")
	fmt.Fprintln(w, "  classDef late fill:#dc2626,color:#fff,stroke:#b91c1c")
	fmt.Fprintln(w, "  classDef dropped fill:#e2e8f0,color:#94a3b8,stroke:#cbd5e1")
}

func msClass(m MsRow) string {
	if m.Overdue {
		return "late"
	}
	switch m.Status {
	case "done", "active", "dropped":
		return m.Status
	}
	return "planned"
}

// MermaidGantt returns a gantt chart for tasks with dates, or "".
func MermaidGantt(d *Data) string {
	var b strings.Builder
	n := 0
	cur := ""
	for _, r := range d.Tasks {
		start := r.PlannedStart
		if start == "" {
			start = day(r.StartedAt)
		}
		end := r.Due
		if r.FinishedAt != "" {
			end = day(r.FinishedAt)
		}
		if start == "" || end == "" || end < start {
			continue
		}
		if n == 0 {
			b.WriteString("gantt\n  dateFormat YYYY-MM-DD\n  axisFormat %m-%d\n")
		}
		if r.Milestone != cur {
			cur = r.Milestone
			fmt.Fprintf(&b, "  section %s\n", cur)
		}
		tag := ""
		switch {
		case r.Status == "done":
			tag = "done, "
		case r.Overdue:
			tag = "crit, "
		case r.Status == "doing" || r.Status == "review":
			tag = "active, "
		}
		title := strings.NewReplacer(":", " ", "#", " ").Replace(r.ID + " " + oneLine(r.Title, 30))
		fmt.Fprintf(&b, "  %s :%s%s, %s, %s\n", title, tag, strings.ReplaceAll(strings.ToLower(r.ID), "-", ""), start, end)
		n++
	}
	return b.String()
}

// CSV writes the task table.
func CSV(w io.Writer, d *Data) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "milestone", "title", "status", "owner", "assignees", "planned_start", "due",
		"started_at", "finished_at", "estimate", "actual", "slip_days", "overdue", "deps", "waiting_on", "tokens", "commits"})
	for _, r := range d.Tasks {
		_ = cw.Write([]string{r.ID, r.Milestone, r.Title, r.Status, r.Owner, strings.Join(r.Assignees, ";"),
			r.PlannedStart, r.Due, r.StartedAt, r.FinishedAt, r.Estimate, r.Actual, fmt.Sprint(r.SlipDays),
			fmt.Sprint(r.Overdue), strings.Join(r.Deps, ";"), strings.Join(r.WaitingOn, ";"), fmt.Sprint(r.Tokens), strings.Join(r.Commits, ";")})
	}
	cw.Flush()
	return cw.Error()
}

func share(a, b int64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) * 100 / float64(b)
}

// teamsMarkdown writes the Teams section: one line of facts and a member table per team.
func teamsMarkdown(w io.Writer, d *Data, l Labels) {
	fmt.Fprintf(w, "## %s\n\n", l["teams"])
	for _, t := range d.Teams {
		fmt.Fprintf(w, "### %s · %s\n\n", t.ID, esc(t.Goal))
		fmt.Fprintf(w, "%s · %s %s · %s %s · %s `%s` · %s %s\n\n", l.S(t.Status), l["mode"], t.Mode,
			l["pipeline"], strings.Join(append(append([]string{}, t.Pipeline...), stageMerge, stageDone), " → "),
			l["branch"], t.Branch, l["time"], orDash(store.FmtMinutes(t.Minutes)))
		fmt.Fprintf(w, "%d %s · %s %d · %s %d", t.Tasks, l["team_tasks"], l["merged"], t.Merged, l["sent_back"], t.Changes)
		if len(t.Stages) > 0 {
			var parts []string
			for _, sc := range t.Stages {
				parts = append(parts, fmt.Sprintf("%s %d", l.St(sc.Stage), sc.N))
			}
			fmt.Fprintf(w, " · %s: %s", l["stage"], strings.Join(parts, ", "))
		}
		if t.Tokens > 0 {
			fmt.Fprintf(w, " · %s %s", l["tok"], usage.Human(t.Tokens))
		}
		fmt.Fprint(w, "\n\n")
		fmt.Fprintf(w, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n|---|---|---|---|---|---|---|---|---|---|\n",
			l["member"], l["role"], l["agent_model"], l["status"], l["sess"], l["time"], l["submits"], l["approves"], l["sent_back"], l["tok"])
		for _, m := range t.Members {
			fmt.Fprintf(w, "| %s | %s | %s | %s | %d | %s | %d | %d | %d | %s |\n", esc(m.ID), l.St(m.Role), esc(agentModel(m)), l.S(m.Status),
				m.Sessions, store.FmtMinutes(m.Minutes), m.Submits, m.Approves, m.Changes, tokOrDash(m.Tokens))
		}
		fmt.Fprintln(w)
	}
}

func agentModel(m TeamMemberRow) string {
	if m.Model != "" {
		return m.Agent + " · " + m.Model
	}
	return m.Agent
}

// TeamsCSV writes one row per team member, the lead included.
func TeamsCSV(w io.Writer, d *Data) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"team", "goal", "team_status", "mode", "pipeline", "branch", "member", "role", "agent", "model",
		"status", "sessions", "minutes", "submits", "approves", "changes", "merges", "tokens"})
	for _, t := range d.Teams {
		for _, m := range t.Members {
			_ = cw.Write([]string{t.ID, t.Goal, t.Status, t.Mode, strings.Join(t.Pipeline, ";"), t.Branch, m.ID, m.Role, m.Agent, m.Model,
				m.Status, fmt.Sprint(m.Sessions), fmt.Sprint(m.Minutes), fmt.Sprint(m.Submits), fmt.Sprint(m.Approves),
				fmt.Sprint(m.Changes), fmt.Sprint(m.Merges), fmt.Sprint(m.Tokens)})
		}
	}
	cw.Flush()
	return cw.Error()
}

// TokensCSV writes the raw (hourly) usage records.
func TokensCSV(w io.Writer, d *Data) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"hour", "person", "agent", "model", "branch", "session", "tasks", "milestone", "module",
		"input", "output", "cache_read", "cache_write", "total", "calls"})
	if d.Tokens != nil {
		for _, r := range d.Tokens.Records {
			_ = cw.Write([]string{r.TS, r.By, r.Agent, r.Model, r.Branch, r.Session, strings.Join(r.Tasks, ";"), r.Ms, r.Module,
				fmt.Sprint(r.In), fmt.Sprint(r.Out), fmt.Sprint(r.CR), fmt.Sprint(r.CW), fmt.Sprint(r.Total()), fmt.Sprint(r.N)})
		}
	}
	cw.Flush()
	return cw.Error()
}

func esc(s string) string { return strings.ReplaceAll(s, "|", "\\|") }

func owners(r TaskRow) string {
	ps := append([]string{}, r.Assignees...)
	if r.Owner != "" && !contains(ps, r.Owner) {
		ps = append([]string{r.Owner}, ps...)
	}
	return strings.Join(ps, ", ")
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func day(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func slip(n int) string {
	switch {
	case n > 0:
		return fmt.Sprintf("+%d", n)
	case n < 0:
		return fmt.Sprint(n)
	}
	return ""
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
