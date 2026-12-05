package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("ms", "add \"<title>\" [--due D] [--start D] [--owner who] [--budget 2M|$5] [--desc T] | set <M> [--status S] [--title T] [--due D] [--start D] [--owner who] [--budget B] | show <M>", cmdMs)
	reg("task", "add <M> \"<title>\" [--due D] [--start D] [--owner who] [--assignee a,b] [--reviewer who] [--est 2h] [--budget 2M|$5] [--deps M1-T01] [--accept \"...\"]... | set <ID> [--status S] [same flags] [--note T] | show <ID> | list [--ms M] [--status S] [--member who] | next [--all] | adopt <commit|a..b|--untracked> --ms M \"<title>\"", cmdTask)
	reg("plan", "import <file|->   bulk-create milestones and tasks from a Markdown outline (see the wd2law skill)", cmdPlan)
	reg("decide", "\"<title>\" [--status proposed|accepted] [--context T] [--decision T] [--consequences T] [--refs a,b] | set <D> [--status S] [--by D] [--title T] | list", cmdDecide)
	reg("log", "[-n 20] [--since D] [--id X] [--kind K] [--json]   event history", cmdLog)
}

func checkDate(v string) error {
	if v == "" {
		return nil
	}
	if _, ok := store.ParseTime(v); !ok {
		return badUsage("bad date %q (want YYYY-MM-DD)", v)
	}
	return nil
}

// applyMeta sets the shared fields from flags.
func applyMeta(e *Env, s *store.Store, m *store.Meta) error {
	a := e.Args
	for _, k := range []string{"due", "start"} {
		if err := checkDate(a.Str(k)); err != nil {
			return err
		}
	}
	if a.Has("title") {
		m.Title = a.Str("title")
	}
	if a.Has("due") {
		m.Due = a.Str("due")
	}
	if a.Has("start") {
		m.PlannedStart = a.Str("start")
	}
	if a.Has("owner") {
		m.Owner = s.ResolveMember(a.Str("owner"))
	}
	if a.Has("assignee") {
		m.Assignees = nil
		for _, v := range a.List("assignee") {
			m.Assignees = append(m.Assignees, s.ResolveMember(v))
		}
	}
	if a.Has("reviewer") {
		m.Reviewer = s.ResolveMember(a.Str("reviewer"))
	}
	if a.Has("est") {
		m.Estimate = a.Str("est")
	}
	if a.Has("budget") {
		if _, err := store.ParseBudget(a.Str("budget")); err != nil {
			return badUsage("--budget: %v", err)
		}
		m.Budget = a.Str("budget")
	}
	if a.Has("refs") {
		m.Refs = a.List("refs")
	}
	return nil
}

func cmdMs(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	switch e.pos(0) {
	case "add":
		title := e.pos(1)
		if title == "" {
			return badUsage("ms add needs a title")
		}
		m := &store.Milestone{Meta: s.NewMeta(s.NextMilestoneID(), title, store.MsPlanned)}
		m.Order = store.MsNum(m.ID)
		m.Owner = s.MemberID()
		if err := applyMeta(e, s, &m.Meta); err != nil {
			return err
		}
		m.Title = title
		m.Body = e.Args.Str("desc")
		if err := s.SaveMilestone(m); err != nil {
			return err
		}
		_ = s.Emit("ms.add", m.ID, "", m.Status, title)
		writeOverview(s)
		e.printf("%s %s\n", m.ID, title)
	case "set":
		m, err := s.Milestone(e.pos(1))
		if err != nil {
			return err
		}
		if err := applyMeta(e, s, &m.Meta); err != nil {
			return err
		}
		if e.Args.Has("desc") {
			m.Body = e.Args.Str("desc")
		}
		if st := e.Args.Str("status"); st != "" && st != m.Status {
			if !store.Contains(store.MsStatuses, st) {
				return badUsage("status must be one of %s", strings.Join(store.MsStatuses, "|"))
			}
			setMsStatus(s, m, st, e.Args.Str("note"))
		}
		if err := s.SaveMilestone(m); err != nil {
			return err
		}
		_ = s.Emit("ms.update", m.ID, "", "", "")
		writeOverview(s)
		e.printf("%s %s [%s]\n", m.ID, m.Title, m.Status)
	case "show":
		m, err := s.Milestone(e.pos(1))
		if err != nil {
			return err
		}
		if e.Args.Bool("json") {
			return e.jsonOut(m)
		}
		e.printf("%s [%s] %s · owner %s · start %s · due %s\n", m.ID, m.Status, m.Title, m.Owner, m.PlannedStart, m.Due)
		if m.Body != "" {
			e.printf("%s\n", m.Body)
		}
		ts, _ := s.Tasks(m.ID)
		for _, t := range ts {
			e.printf("  %s [%s] %s\n", t.ID, t.Status, t.Title)
		}
	case "list", "":
		ms, err := s.Milestones()
		if err != nil {
			return err
		}
		if e.Args.Bool("json") {
			return e.jsonOut(ms)
		}
		for _, m := range ms {
			e.printf("%s [%s] %s · due %s\n", m.ID, m.Status, m.Title, m.Due)
		}
	default:
		return badUsage("unknown ms action %q", e.pos(0))
	}
	return nil
}

func setMsStatus(s *store.Store, m *store.Milestone, to, note string) {
	from := m.Status
	m.Status = to
	now := store.NowStr()
	if to == store.MsActive && m.StartedAt == "" {
		m.StartedAt = now
	}
	if to == store.MsDone {
		m.FinishedAt = now
	} else {
		m.FinishedAt = ""
	}
	_ = s.Emit("ms.status", m.ID, from, to, note)
}

// setTaskStatus changes a task's status and keeps its milestone in step.
func setTaskStatus(s *store.Store, t *store.Task, to, note string) error {
	return setTaskStatusMeta(s, t, to, note, nil)
}

// setTaskStatusMeta is setTaskStatus with structured event details.
func setTaskStatusMeta(s *store.Store, t *store.Task, to, note string, meta map[string]string) error {
	from := t.Status
	if from == to {
		return nil
	}
	now := store.NowStr()
	t.Status = to
	switch to {
	case store.TaskDoing, store.TaskReview:
		if t.StartedAt == "" {
			t.StartedAt = now
		}
		me := s.MemberID()
		if t.Owner == "" {
			t.Owner = me
		}
		if len(t.Assignees) == 0 {
			t.Assignees = []string{me}
		}
		t.FinishedAt = ""
	case store.TaskDone:
		t.Claim = nil
		if t.StartedAt == "" {
			t.StartedAt = now
		}
		t.FinishedAt = now
		t.ActualMin = taskMinutes(s, t.ID)
		if t.Actual == "" || t.ActualMin > 0 {
			t.Actual = store.FmtMinutes(t.ActualMin)
		}
	default:
		t.FinishedAt = ""
	}
	if to == store.TaskDropped {
		t.Claim = nil
	}
	if err := s.SaveTask(t); err != nil {
		return err
	}
	if to == store.TaskDone || to == store.TaskDropped {
		releaseClaims(s, "", []string{t.ID})
	}
	_ = s.EmitMeta("task.status", t.ID, from, to, note, meta)

	return reconcileMs(s, t.Milestone, to)
}

// reconcileMs keeps a milestone's status in step with its tasks.
func reconcileMs(s *store.Store, msID, lastTo string) error {
	m, err := s.Milestone(msID)
	if err != nil {
		return nil
	}
	ts, _ := s.Tasks(msID)
	open, done := 0, 0
	for _, x := range ts {
		switch x.Status {
		case store.TaskDone:
			done++
		case store.TaskDropped:
		default:
			open++
		}
	}
	started := done > 0 || (lastTo != "" && lastTo != store.TaskTodo && lastTo != store.TaskDropped)
	switch {
	case open == 0 && done > 0 && m.Status != store.MsDone && m.Status != store.MsDropped:
		setMsStatus(s, m, store.MsDone, "all tasks done")
	case open > 0 && m.Status == store.MsDone:
		setMsStatus(s, m, store.MsActive, "task reopened")
	case m.Status == store.MsPlanned && started:
		setMsStatus(s, m, store.MsActive, "")
	default:
		return nil
	}
	return s.SaveMilestone(m)
}

// taskMinutes sums the time of sessions that worked on a task.
func taskMinutes(s *store.Store, id string) int {
	xs, _ := s.Sessions(true)
	total := 0
	for _, x := range xs {
		if !store.Contains(x.Tasks, id) {
			continue
		}
		end := x.FinishedAt
		if end == "" {
			end = store.NowStr()
		}
		total += store.Minutes(x.StartedAt, end) / len(x.Tasks)
	}
	return total
}

func acceptBody(items []string) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Acceptance\n")
	for _, it := range items {
		b.WriteString("- " + strings.TrimSpace(strings.TrimPrefix(it, "- ")) + "\n")
	}
	return b.String()
}

func cmdTask(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	switch e.pos(0) {
	case "add":
		msID, title := strings.ToUpper(e.pos(1)), e.pos(2)
		if title == "" {
			return badUsage("task add needs <milestone> and <title>")
		}
		if _, err := s.Milestone(msID); err != nil {
			return err
		}
		t, err := addTask(e, s, msID, title)
		if err != nil {
			return err
		}
		writeOverview(s)
		e.printf("%s %s\n", t.ID, t.Title)
	case "set":
		t, err := s.Task(e.pos(1))
		if err != nil {
			return err
		}
		if err := applyMeta(e, s, &t.Meta); err != nil {
			return err
		}
		if a.Has("deps") {
			t.Deps = upper(a.List("deps"))
		}
		if acc := a.Raw("accept"); len(acc) > 0 {
			t.Body = replaceSection(t.Body, "Acceptance", acceptBody(acc))
		}
		if n := a.Str("note"); n != "" {
			t.Body = strings.TrimSpace(t.Body) + fmt.Sprintf("\n\n- %s %s: %s", store.Now().Format("2006-01-02 15:04"), s.MemberID(), n)
		}
		if err := s.SaveTask(t); err != nil {
			return err
		}
		if st := a.Str("status"); st != "" {
			if !store.Contains(store.TaskStatuses, st) {
				return badUsage("status must be one of %s", strings.Join(store.TaskStatuses, "|"))
			}
			if err := setTaskStatus(s, t, st, a.Str("note")); err != nil {
				return err
			}
		} else {
			_ = s.Emit("task.update", t.ID, "", "", a.Str("note"))
		}
		writeOverview(s)
		e.printf("%s [%s] %s\n", t.ID, t.Status, t.Title)
	case "show":
		t, err := s.Task(e.pos(1))
		if err != nil {
			return err
		}
		if a.Bool("json") {
			return e.jsonOut(t)
		}
		e.printf("%s [%s] %s\n", t.ID, t.Status, t.Title)
		e.printf("owner %s · assignees %s · reviewer %s · start %s · due %s · est %s · actual %s\n",
			t.Owner, strings.Join(t.Assignees, ","), t.Reviewer, t.PlannedStart, t.Due, t.Estimate, t.Actual)
		if len(t.Deps) > 0 {
			e.printf("deps %s\n", strings.Join(t.Deps, ","))
		}
		if t.Budget != "" {
			budgetNotes(e, s, []string{t.ID})
		}
		if t.StartedAt != "" || t.FinishedAt != "" {
			e.printf("started %s · finished %s\n", short(t.StartedAt), short(t.FinishedAt))
		}
		if t.Body != "" {
			e.printf("%s\n", t.Body)
		}
		printCommits(e, s.Root, t.Commits)
	case "list", "":
		ts, err := s.Tasks(a.Str("ms"))
		if err != nil {
			return err
		}
		member := ""
		if a.Has("member") {
			member = s.ResolveMember(a.Str("member"))
		}
		var out []*store.Task
		for _, t := range ts {
			if st := a.List("status"); len(st) > 0 && !store.Contains(st, t.Status) {
				continue
			}
			if member != "" && t.Owner != member && !store.Contains(t.Assignees, member) {
				continue
			}
			out = append(out, t)
		}
		if a.Bool("json") {
			return e.jsonOut(out)
		}
		for _, t := range out {
			e.printf("%s [%s] %s", t.ID, t.Status, oneLine(t.Title, 60))
			if t.Owner != "" {
				e.printf(" @%s", t.Owner)
			}
			if t.Due != "" {
				e.printf(" · %s", t.Due)
			}
			e.printf("\n")
		}
	case "adopt":
		return cmdTaskAdopt(e, s)
	case "next":
		if a.Bool("all") {
			shared := loadSharedClaims(s)
			ts, _ := s.Tasks("")
			for _, t := range ts {
				if c := othersClaim(s, t, shared); c != nil {
					e.printf("%s [%s] %s · %s %s\n", t.ID, t.Status, oneLine(t.Title, 50), e.t("claimed by", "认领："), claimDesc(c))
				}
			}
		}
		t := nextTask(s)
		if t == nil {
			e.printf("%s\n", e.t("no ready todo task", "没有可开始的任务"))
			return nil
		}
		e.printf("%s %s\n", t.ID, t.Title)
	default:
		return badUsage("unknown task action %q", e.pos(0))
	}
	return nil
}

func addTask(e *Env, s *store.Store, msID, title string) (*store.Task, error) {
	a := e.Args
	t := &store.Task{Meta: s.NewMeta(s.NextTaskID(msID), title, store.TaskTodo), Milestone: msID}
	if err := applyMeta(e, s, &t.Meta); err != nil {
		return nil, err
	}
	t.Title = title
	t.Deps = upper(a.List("deps"))
	t.Body = acceptBody(a.Raw("accept"))
	if err := s.SaveTask(t); err != nil {
		return nil, err
	}
	_ = s.Emit("task.add", t.ID, "", t.Status, title)
	return t, nil
}

func upper(l []string) []string {
	for i := range l {
		l[i] = strings.ToUpper(l[i])
	}
	return l
}

// replaceSection swaps "## name" section content (or appends it).
func replaceSection(body, name, section string) string {
	lines := strings.Split(body, "\n")
	start, end := -1, len(lines)
	for i, l := range lines {
		if start < 0 && strings.HasPrefix(l, "## ") && strings.TrimSpace(l[3:]) == name {
			start = i
			continue
		}
		if start >= 0 && strings.HasPrefix(l, "## ") {
			end = i
			break
		}
	}
	if start < 0 {
		return strings.TrimSpace(strings.TrimSpace(body) + "\n\n" + section)
	}
	out := append([]string{}, lines[:start]...)
	out = append(out, strings.TrimRight(section, "\n"))
	out = append(out, lines[end:]...)
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// nextTask is the first todo task whose deps are finished, in milestone order.
func nextTask(s *store.Store) *store.Task {
	ms, _ := s.Milestones()
	all, _ := s.Tasks("")
	shared := loadSharedClaims(s)
	st := map[string]string{}
	for _, t := range all {
		st[t.ID] = t.Status
	}
	for _, m := range ms {
		if m.Status == store.MsDone || m.Status == store.MsDropped {
			continue
		}
		for _, t := range all {
			if t.Milestone != m.ID || t.Status != store.TaskTodo {
				continue
			}
			ready := true
			for _, d := range t.Deps {
				if st[d] != store.TaskDone && st[d] != store.TaskDropped {
					ready = false
				}
			}
			if ready && othersClaim(s, t, shared) == nil {
				return t
			}
		}
	}
	return nil
}

// ---------- plan import ----------

var (
	msLine   = regexp.MustCompile(`^#{1,3}\s+(?:(M\d+)\s*[·:.\-]?\s*)?(.+)$`)
	taskLine = regexp.MustCompile(`^\s*[-*]\s+(?:\[[ xX]\]\s+)?(?:(M\d+-T\d+)\s+)?(.+)$`)
	accLine  = regexp.MustCompile(`^\s{2,}[-*]\s+(.+)$`)
)

// parseAttrs splits "title | due 2026-01-02 | owner bob" into title and attrs.
func parseAttrs(s string) (string, map[string]string) {
	parts := strings.Split(s, "|")
	attrs := map[string]string{}
	for _, p := range parts[1:] {
		p = strings.TrimSpace(p)
		k, v, _ := strings.Cut(p, " ")
		attrs[strings.ToLower(strings.TrimSuffix(k, ":"))] = strings.TrimSpace(v)
	}
	return strings.TrimSpace(parts[0]), attrs
}

func cmdPlan(e *Env) error {
	if e.pos(0) != "import" || e.pos(1) == "" {
		return badUsage("expected `plan import <file|->`")
	}
	s, err := e.open()
	if err != nil {
		return err
	}
	var r io.Reader = os.Stdin
	if f := e.pos(1); f != "-" {
		fh, err := os.Open(f)
		if err != nil {
			return err
		}
		defer fh.Close()
		r = fh
	}
	var cur *store.Milestone
	var last *store.Task
	nMs, nTask := 0, 0
	flush := func() error {
		if last != nil {
			if err := s.SaveTask(last); err != nil {
				return err
			}
		}
		last = nil
		return nil
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := msLine.FindStringSubmatch(line); m != nil {
			if err := flush(); err != nil {
				return err
			}
			title, attrs := parseAttrs(m[2])
			id := m[1]
			if id != "" {
				if ex, err := s.Milestone(id); err == nil {
					cur = ex
					continue
				}
			} else {
				id = s.NextMilestoneID()
			}
			cur = &store.Milestone{Meta: s.NewMeta(id, title, store.MsPlanned)}
			cur.Order = store.MsNum(id)
			cur.Owner = s.MemberID()
			if err := setAttrs(s, &cur.Meta, attrs); err != nil {
				return err
			}
			if st := attrs["status"]; store.Contains(store.MsStatuses, st) {
				cur.Status = st
			}
			if err := s.SaveMilestone(cur); err != nil {
				return err
			}
			_ = s.Emit("ms.add", cur.ID, "", cur.Status, title)
			nMs++
			continue
		}
		if m := accLine.FindStringSubmatch(line); m != nil && last != nil {
			last.Body = strings.TrimSpace(last.Body)
			if last.Body == "" {
				last.Body = "## Acceptance"
			}
			last.Body += "\n- " + strings.TrimSpace(m[1])
			continue
		}
		if m := taskLine.FindStringSubmatch(line); m != nil {
			if cur == nil {
				return fmt.Errorf("task before any milestone heading: %q", line)
			}
			if err := flush(); err != nil {
				return err
			}
			title, attrs := parseAttrs(m[2])
			id := m[1]
			if id == "" {
				id = s.NextTaskID(cur.ID)
			} else if _, err := s.Task(id); err == nil {
				continue // already imported
			}
			t := &store.Task{Meta: s.NewMeta(strings.ToUpper(id), title, store.TaskTodo), Milestone: cur.ID}
			if err := setAttrs(s, &t.Meta, attrs); err != nil {
				return err
			}
			if v := attrs["deps"]; v != "" {
				t.Deps = upper(strings.Split(strings.ReplaceAll(v, " ", ""), ","))
			}
			if st := attrs["status"]; store.Contains(store.TaskStatuses, st) {
				t.Status = st
			}
			if strings.Contains(line, "[x]") || strings.Contains(line, "[X]") {
				t.Status = store.TaskDone
				t.FinishedAt = store.NowStr()
			}
			if err := s.SaveTask(t); err != nil {
				return err
			}
			_ = s.Emit("task.add", t.ID, "", t.Status, title)
			last = t
			nTask++
		}
	}
	if err := flush(); err != nil {
		return err
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if ms, err := s.Milestones(); err == nil {
		for _, m := range ms {
			_ = reconcileMs(s, m.ID, "")
		}
	}
	writeOverview(s)
	e.printf("imported %d milestones, %d tasks\n", nMs, nTask)
	return nil
}

func setAttrs(s *store.Store, m *store.Meta, attrs map[string]string) error {
	for k, v := range attrs {
		switch k {
		case "due":
			if err := checkDate(v); err != nil {
				return err
			}
			m.Due = v
		case "start":
			if err := checkDate(v); err != nil {
				return err
			}
			m.PlannedStart = v
		case "owner":
			m.Owner = s.ResolveMember(v)
		case "assignee", "assignees":
			for _, x := range strings.Split(v, ",") {
				m.Assignees = append(m.Assignees, s.ResolveMember(x))
			}
		case "reviewer":
			m.Reviewer = s.ResolveMember(v)
		case "est", "estimate":
			m.Estimate = v
		case "budget":
			if _, err := store.ParseBudget(v); err != nil {
				return err
			}
			m.Budget = v
		}
	}
	return nil
}

// ---------- decisions ----------

func cmdDecide(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	switch e.pos(0) {
	case "list":
		ds, err := s.Decisions()
		if err != nil {
			return err
		}
		if a.Bool("json") {
			return e.jsonOut(ds)
		}
		for _, d := range ds {
			e.printf("%s [%s] %s · %s %s\n", d.ID, d.Status, d.Title, short(d.CreatedAt), d.CreatedBy)
		}
		return nil
	case "set":
		ds, _ := s.Decisions()
		for _, d := range ds {
			if !strings.EqualFold(d.ID, e.pos(1)) {
				continue
			}
			from := d.Status
			if a.Has("title") {
				if r := badTitle(a.Str("title")); r != "" {
					return badUsage("%s: %q", r, a.Str("title"))
				}
				d.Title = a.Str("title")
			}
			if st := a.Str("status"); st != "" {
				if !store.Contains(store.DecStatuses, st) {
					return badUsage("status must be one of %s", strings.Join(store.DecStatuses, "|"))
				}
				d.Status = st
			}
			if by := a.Str("by"); by != "" {
				d.Refs = append(d.Refs, "superseded-by:"+strings.ToUpper(by))
			}
			if err := s.SaveDecision(d); err != nil {
				return err
			}
			_ = s.Emit("decision.status", d.ID, from, d.Status, a.Str("by"))
			e.printf("%s [%s] %s\n", d.ID, d.Status, d.Title)
			return nil
		}
		return fmt.Errorf("decision %s not found", e.pos(1))
	}
	title := e.pos(0)
	if title == "" {
		return badUsage("decide needs a title")
	}
	if r := badTitle(title); r != "" {
		return badUsage("%s: %q (give the decision's subject as the title)", r, title)
	}
	st := a.Str("status")
	if st == "" {
		st = store.DecAccepted
	}
	if !store.Contains(store.DecStatuses, st) {
		return badUsage("status must be one of %s", strings.Join(store.DecStatuses, "|"))
	}
	d := &store.Decision{Meta: s.NewMeta(s.NextDecisionID(), title, st)}
	d.Owner = s.MemberID()
	d.Refs = a.List("refs")
	var b strings.Builder
	for _, sec := range []struct{ flag, en, zh string }{
		{"context", "Context", "背景"}, {"decision", "Decision", "决定"}, {"consequences", "Consequences", "影响"},
	} {
		if v := a.Str(sec.flag); v != "" {
			fmt.Fprintf(&b, "## %s\n\n%s\n\n", e.t(sec.en, sec.zh), v)
		}
	}
	d.Body = b.String()
	if err := s.SaveDecision(d); err != nil {
		return err
	}
	_ = s.Emit("decision.add", d.ID, "", st, title)
	e.printf("%s %s\n", d.ID, title)
	return nil
}

// ---------- log ----------

func cmdLog(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	evs, err := s.Events()
	if err != nil {
		return err
	}
	n := 20
	if v := a.Str("n"); v != "" {
		fmt.Sscan(v, &n)
	}
	var out []store.Event
	since, hasSince := store.ParseTime(a.Str("since"))
	for _, ev := range evs {
		if hasSince {
			if t, ok := store.ParseTime(ev.TS); !ok || t.Before(since) {
				continue
			}
		}
		if id := a.Str("id"); id != "" && !strings.EqualFold(ev.ID, id) {
			continue
		}
		if k := a.Str("kind"); k != "" && !strings.HasPrefix(ev.Kind, k) {
			continue
		}
		out = append(out, ev)
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	if a.Bool("json") {
		return e.jsonOut(out)
	}
	for _, ev := range out {
		e.printf("%s %s %s/%s%s %s", short(ev.TS), ev.Kind, ev.By, strings.TrimPrefix(ev.Actor, "agent:"), onBranch(ev.Branch), ev.ID)
		if ev.From != "" || ev.To != "" {
			e.printf(" %s→%s", ev.From, ev.To)
		}
		if ev.Note != "" {
			e.printf(" · %s", oneLine(ev.Note, 80))
		}
		e.printf("\n")
	}
	return nil
}
