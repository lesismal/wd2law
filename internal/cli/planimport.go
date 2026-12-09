package cli

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

func cmdPlan(e *Env) error {
	switch e.pos(0) {
	case "draft":
		return cmdPlanDraft(e)
	case "import":
		if e.pos(1) != "" {
			return cmdPlanImport(e)
		}
	}
	return badUsage("expected `plan import <file|->` or `plan draft`")
}

type planTask struct {
	line    string
	id      string
	title   string
	attrs   map[string]string
	checked bool
	accept  []string
	commits []commitInfo // newest first
}

type planMs struct {
	id, title string
	attrs     map[string]string
	tagAt     time.Time
	tasks     []*planTask
}

// parsePlan reads an outline and checks every attribute, resolving commits and
// tags, before anything is written.
func parsePlan(s *store.Store, r io.Reader) ([]*planMs, error) {
	var plan []*planMs
	var last *planTask
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		bad := func(err error) error { return fmt.Errorf("line %d: %w", n, err) }
		if m := msLine.FindStringSubmatch(line); m != nil {
			title, attrs := parseAttrs(m[2])
			if err := checkAttrs(attrs, store.MsStatuses); err != nil {
				return nil, bad(err)
			}
			pm := &planMs{id: strings.ToUpper(m[1]), title: title, attrs: attrs}
			if tag := attrs["tag"]; tag != "" {
				at, err := tagTime(s.Root, tag)
				if err != nil {
					return nil, bad(err)
				}
				pm.tagAt = at
			}
			plan = append(plan, pm)
			last = nil
			continue
		}
		if m := accLine.FindStringSubmatch(line); m != nil && last != nil {
			last.accept = append(last.accept, strings.TrimSpace(m[1]))
			continue
		}
		if m := taskLine.FindStringSubmatch(line); m != nil {
			if len(plan) == 0 {
				return nil, fmt.Errorf("task before any milestone heading: %q", line)
			}
			title, attrs := parseAttrs(m[2])
			if err := checkAttrs(attrs, store.TaskStatuses); err != nil {
				return nil, bad(err)
			}
			pt := &planTask{line: line, id: strings.ToUpper(m[1]), title: title, attrs: attrs,
				checked: strings.Contains(line, "[x]") || strings.Contains(line, "[X]")}
			if v := attrs["commits"]; v != "" {
				cs, err := resolveCommits(s.Root, v)
				if err != nil {
					return nil, bad(err)
				}
				pt.commits = cs
			}
			cur := plan[len(plan)-1]
			cur.tasks = append(cur.tasks, pt)
			last = pt
		}
	}
	return plan, sc.Err()
}

func checkAttrs(attrs map[string]string, statuses []string) error {
	for _, k := range []string{"due", "start", "started", "finished"} {
		if err := checkDate(attrs[k]); err != nil {
			return err
		}
	}
	if v := attrs["budget"]; v != "" {
		if _, err := store.ParseBudget(v); err != nil {
			return err
		}
	}
	if v := attrs["status"]; v != "" && !store.Contains(statuses, v) {
		return fmt.Errorf("status %q (want %s)", v, strings.Join(statuses, "|"))
	}
	return nil
}

func setAttrs(s *store.Store, m *store.Meta, attrs map[string]string) {
	for k, v := range attrs {
		switch k {
		case "due":
			m.Due = v
		case "start":
			m.PlannedStart = v
		case "owner":
			m.Owner = s.ResolveMember(v)
		case "assignee", "assignees":
			for _, x := range strings.Split(v, ",") {
				if x = strings.TrimSpace(x); x != "" {
					m.Assignees = append(m.Assignees, s.ResolveMember(x))
				}
			}
		case "reviewer":
			m.Reviewer = s.ResolveMember(v)
		case "est", "estimate":
			m.Estimate = v
		case "budget":
			m.Budget = v
		case "refs":
			for _, x := range strings.Split(v, ",") {
				if x = strings.TrimSpace(x); x != "" && !store.Contains(m.Refs, x) {
					m.Refs = append(m.Refs, x)
				}
			}
		}
	}
}

type importResult struct {
	newMs, oldMs, tasks, skipped []string
}

func cmdPlanImport(e *Env) error {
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
	plan, err := parsePlan(s, r)
	if err != nil {
		return err
	}
	dry := e.Args.Bool("dry-run")
	if dry {
		// import into a scratch copy: the preview runs exactly the code that writes
		tmp, err := scratchCopy(s.Dir)
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		s.Dir = tmp
	}
	res, err := applyPlan(s, plan)
	if err != nil {
		return err
	}
	if ms, err := s.Milestones(); err == nil {
		for _, m := range ms {
			_ = reconcileMs(s, m.ID, "")
		}
	}
	writeOverview(s)
	printImport(e, s, res)
	verb := "imported"
	if dry {
		verb = "dry run: would import"
	}
	e.printf("%s %d milestones, %d tasks", verb, len(res.newMs), len(res.tasks))
	if len(res.skipped) > 0 {
		e.printf(", skipped %d", len(res.skipped))
	}
	if dry {
		e.printf(" (nothing written)")
	}
	e.printf("\n")
	return nil
}

// applyPlan creates what the outline adds. Existing records are never changed:
// a milestone heading that matches one by id, title or tag appends to it, and a
// task whose id, title (in its milestone) or commits are already recorded is skipped.
func applyPlan(s *store.Store, plan []*planMs) (importResult, error) {
	var res importResult
	known := knownCommits(s)
	for _, pm := range plan {
		cur, existing, err := findMs(s, pm)
		if err != nil {
			return res, err
		}
		if existing {
			res.oldMs = append(res.oldMs, cur.ID)
		} else {
			cur.Order = store.MsNum(cur.ID)
			cur.Owner = s.MemberID()
			setAttrs(s, &cur.Meta, pm.attrs)
			if tag := pm.attrs["tag"]; tag != "" {
				cur.Refs = append(cur.Refs, "tag:"+tag)
			}
			if err := s.SaveMilestone(cur); err != nil {
				return res, err
			}
			_ = s.Emit("ms.add", cur.ID, "", cur.Status, cur.Title)
			res.newMs = append(res.newMs, cur.ID)
		}
		hist := !pm.tagAt.IsZero() || pm.attrs["started"] != "" || pm.attrs["finished"] != ""
		for _, pt := range pm.tasks {
			if why := dupTask(s, cur.ID, pt, known); why != "" {
				res.skipped = append(res.skipped, fmt.Sprintf("%s — %s", oneLine(pt.title, 60), why))
				continue
			}
			t, evidence, err := addPlanTask(s, cur.ID, pt)
			if err != nil {
				return res, err
			}
			known = append(known, t.Commits...)
			hist = hist || evidence
			res.tasks = append(res.tasks, t.ID)
		}
		if !existing {
			if err := finishMs(s, cur, pm, hist); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

func findMs(s *store.Store, pm *planMs) (*store.Milestone, bool, error) {
	if pm.id != "" {
		if m, err := s.Milestone(pm.id); err == nil {
			return m, true, nil
		}
	} else {
		ms, _ := s.Milestones()
		for _, m := range ms {
			if strings.EqualFold(m.Title, pm.title) || pm.attrs["tag"] != "" && store.Contains(m.Refs, "tag:"+pm.attrs["tag"]) {
				return m, true, nil
			}
		}
	}
	id := pm.id
	if id == "" {
		id = s.NextMilestoneID()
	}
	return &store.Milestone{Meta: s.NewMeta(id, pm.title, store.MsPlanned)}, false, nil
}

func dupTask(s *store.Store, msID string, pt *planTask, known []string) string {
	if pt.id != "" {
		if _, err := s.Task(pt.id); err == nil {
			return pt.id + " exists"
		}
	}
	ts, _ := s.Tasks(msID)
	for _, t := range ts {
		if strings.EqualFold(t.Title, pt.title) {
			return "same title as " + t.ID
		}
	}
	for _, c := range pt.commits {
		if hasCommit(known, c.Hash) {
			all, _ := s.Tasks("")
			for _, t := range all {
				if hasCommit(t.Commits, c.Hash) {
					return "commit " + c.Hash + " already in " + t.ID
				}
			}
			return "commit " + c.Hash + " already recorded"
		}
	}
	return ""
}

// addPlanTask creates one task; dates and people come from its commits and
// started/finished attributes. evidence reports whether it carries history.
func addPlanTask(s *store.Store, msID string, pt *planTask) (*store.Task, bool, error) {
	id := pt.id
	if id == "" {
		id = s.NextTaskID(msID)
	}
	t := &store.Task{Meta: s.NewMeta(id, pt.title, store.TaskTodo), Milestone: msID}
	setAttrs(s, &t.Meta, pt.attrs)
	if v := pt.attrs["deps"]; v != "" {
		t.Deps = normalizeDeps(strings.Split(strings.ReplaceAll(v, " ", ""), ","))
	}
	if len(pt.accept) > 0 {
		t.Body = acceptBody(pt.accept)
	}
	switch {
	case pt.checked:
		t.Status = store.TaskDone
	case pt.attrs["status"] != "":
		t.Status = pt.attrs["status"]
	case len(pt.commits) > 0:
		t.Status = store.TaskDoing
	}
	var at attribution
	source := "doc"
	if len(pt.commits) > 0 {
		source = "git"
		at = attribute(s, pt.commits)
		for i := len(pt.commits) - 1; i >= 0; i-- {
			t.Commits = append(t.Commits, pt.commits[i].Hash)
		}
		if pt.attrs["owner"] == "" && at.Owner != "" {
			t.Owner = at.Owner
		}
		if pt.attrs["assignee"] == "" && pt.attrs["assignees"] == "" && len(at.Assignees) > 0 {
			t.Assignees = at.Assignees
		}
	}
	evidence := len(pt.commits) > 0 || pt.attrs["started"] != "" || pt.attrs["finished"] != ""
	if t.Status != store.TaskTodo {
		t.StartedAt = firstOf(dayStamp(pt.attrs["started"]), stamp(at.Start))
	}
	if t.Status == store.TaskDone {
		t.FinishedAt = firstOf(dayStamp(pt.attrs["finished"]), stamp(at.End), store.NowStr())
	}
	if err := s.SaveTask(t); err != nil {
		return nil, false, err
	}
	_ = s.Emit("task.add", t.ID, "", t.Status, t.Title)
	if evidence && t.Status != store.TaskTodo {
		ts := t.StartedAt
		if t.Status == store.TaskDone {
			ts = t.FinishedAt
		}
		emitHistory(s, "task.status", t.ID, store.TaskTodo, t.Status, ts, t.Owner, at.Actor, source, t.Commits)
	}
	return t, evidence, nil
}

// finishMs gives a new milestone its status, dates and owner from its tasks.
func finishMs(s *store.Store, m *store.Milestone, pm *planMs, hist bool) error {
	ts, _ := s.Tasks(m.ID)
	done, open, started := 0, 0, false
	minStart, maxFin := "", ""
	owners := map[string]int{}
	var order []string
	for _, t := range ts {
		if t.Status == store.TaskDropped {
			continue
		}
		if t.Status == store.TaskDone {
			done++
		} else {
			open++
		}
		if t.Status != store.TaskTodo {
			started = true
		}
		if st := firstOf(t.StartedAt, t.FinishedAt); st != "" && (minStart == "" || before(st, minStart)) {
			minStart = st
		}
		if t.FinishedAt != "" && (maxFin == "" || before(maxFin, t.FinishedAt)) {
			maxFin = t.FinishedAt
		}
		if t.Owner != "" && !strings.HasPrefix(t.Owner, "agent:") {
			if owners[t.Owner] == 0 {
				order = append(order, t.Owner)
			}
			owners[t.Owner]++
		}
	}
	st := pm.attrs["status"]
	if st == "" {
		switch {
		case open == 0 && done > 0:
			st = store.MsDone
		case started:
			st = store.MsActive
		default:
			st = store.MsPlanned
		}
	}
	if pm.attrs["owner"] == "" && len(order) > 0 {
		best := order[0]
		for _, o := range order {
			if owners[o] > owners[best] {
				best = o
			}
		}
		m.Owner = best
	}
	if st == store.MsPlanned {
		return s.SaveMilestone(m)
	}
	m.Status = st
	if st == store.MsActive || st == store.MsDone {
		var tag string
		if !pm.tagAt.IsZero() {
			tag = stamp(pm.tagAt)
		}
		m.StartedAt = firstOf(dayStamp(pm.attrs["started"]), minStart, tag, store.NowStr())
		if st == store.MsDone {
			m.FinishedAt = firstOf(dayStamp(pm.attrs["finished"]), tag, maxFin, store.NowStr())
		}
	}
	if err := s.SaveMilestone(m); err != nil {
		return err
	}
	emit := func(from, to, ts string) {
		if hist {
			emitHistory(s, "ms.status", m.ID, from, to, ts, m.Owner, "", "history", nil)
		} else {
			_ = s.Emit("ms.status", m.ID, from, to, "")
		}
	}
	switch st {
	case store.MsActive:
		emit(store.MsPlanned, store.MsActive, m.StartedAt)
	case store.MsDone:
		emit(store.MsPlanned, store.MsActive, m.StartedAt)
		emit(store.MsActive, store.MsDone, m.FinishedAt)
	default:
		emit(store.MsPlanned, st, store.NowStr())
	}
	return nil
}

func firstOf(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func before(a, b string) bool {
	ta, _ := store.ParseTime(a)
	tb, _ := store.ParseTime(b)
	return ta.Before(tb)
}

func printImport(e *Env, s *store.Store, res importResult) {
	span := func(from, to string) string {
		if from == "" && to == "" {
			return ""
		}
		return fmt.Sprintf(" · %s → %s", day(from), day(to))
	}
	for _, id := range res.oldMs {
		if m, err := s.Milestone(id); err == nil {
			e.printf("= %s %s (exists; tasks appended)\n", m.ID, oneLine(m.Title, 50))
		}
	}
	for _, id := range res.newMs {
		if m, err := s.Milestone(id); err == nil {
			e.printf("+ %s [%s] %s%s @%s\n", m.ID, m.Status, oneLine(m.Title, 50), span(m.StartedAt, m.FinishedAt), m.Owner)
		}
	}
	for _, id := range res.tasks {
		t, err := s.Task(id)
		if err != nil {
			continue
		}
		e.printf("+ %s [%s] %s%s", t.ID, t.Status, oneLine(t.Title, 50), span(t.StartedAt, t.FinishedAt))
		if t.Owner != "" {
			e.printf(" @%s", t.Owner)
		}
		if len(t.Commits) > 0 {
			e.printf(" · %d commit(s)", len(t.Commits))
		}
		e.printf("\n")
	}
	for _, x := range res.skipped {
		e.printf("= skipped: %s\n", x)
	}
}

// day is YYYY-MM-DD of a timestamp in the project zone, "…" when empty.
func day(ts string) string {
	t, ok := store.ParseTime(ts)
	if !ok {
		return "…"
	}
	return t.In(store.Zone()).Format("2006-01-02")
}

// scratchCopy copies a .wd2law directory (without local state, reports and usage) for a dry run.
func scratchCopy(dir string) (string, error) {
	tmp, err := os.MkdirTemp("", "wd2law-dry-")
	if err != nil {
		return "", err
	}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if rel == "local" || rel == "reports" || rel == "usage" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(tmp, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tmp, rel), b, 0o644)
	})
	if err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	return tmp, nil
}
