package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// wd2law want keeps a queue of requirements (requests/R<n>.md). Anyone can add
// one; a member's goes through its team's live state, since only the lead
// writes records. A requirement is split into tasks (`want link`), a loop takes
// those tasks into its team, and the requirement is done when they all are.

func init() {
	reg("want", `"<requirement>" [--prio high|normal|low] [--kind K] [--ms M] [--body T | --file F] | list [--status S] [--json] | show <R> | link <R> <task>... | prio <R> high|normal|low | park <R> ["why"] | drop <R> ["why"] | reopen <R>   the requirement queue: add a requirement; split it into tasks and link them; a running loop takes linked tasks into its team; done when its tasks are`, cmdWant)
}

// intakeReq is a requirement a member asked for, waiting for the lead to record it.
type intakeReq struct {
	ID    string `json:"id"`
	TS    string `json:"ts"`
	From  string `json:"from"`
	Title string `json:"title"`
	Prio  string `json:"prio,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Ms    string `json:"ms,omitempty"`
	Body  string `json:"body,omitempty"`
}

var wantActions = []string{"list", "show", "link", "prio", "park", "drop", "reopen"}

func cmdWant(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	act := e.pos(0)
	if !hasString(wantActions, act) {
		return wantAdd(e, s)
	}
	e.Args.Pos = e.Args.Pos[1:]
	if act == "list" {
		return wantList(e, s)
	}
	id := strings.ToUpper(e.pos(0))
	if id == "" {
		return badUsage("%s needs a request id (R1…)", act)
	}
	r, err := s.Request(id)
	if err != nil {
		return err
	}
	if act == "show" {
		return wantShow(e, s, r)
	}
	if s.Member {
		return fmt.Errorf("%s", e.t("a member cannot change requests: ask the lead (`wd2law team msg lead`)", "成员不能修改需求：请找主管（`wd2law team msg lead`）"))
	}
	why := strings.TrimSpace(strings.Join(e.Args.Pos[1:], " "))
	from := r.Status
	switch act {
	case "link":
		ids := upper(splitIDs(e.Args.Pos[1:]))
		if len(ids) == 0 {
			return badUsage("link needs tasks: wd2law want link %s M3-T01 M3-T02", r.ID)
		}
		for _, tid := range ids {
			t, err := s.Task(tid)
			if err != nil {
				return err
			}
			if t.Req != "" && t.Req != r.ID {
				return fmt.Errorf("%s %s %s", tid, e.t("already belongs to", "已属于"), t.Req)
			}
			t.Req = r.ID
			if err := s.SaveTask(t); err != nil {
				return err
			}
			if !hasString(r.Tasks, tid) {
				r.Tasks = append(r.Tasks, tid)
			}
		}
		if r.Status == store.ReqNew || r.Status == store.ReqPlanning {
			r.Status = store.ReqPlanned
		}
	case "prio":
		p := strings.ToLower(e.pos(1))
		if !hasString(store.ReqPrios, p) {
			return badUsage("prio is high, normal or low")
		}
		r.Prio = p
	case "park":
		r.Status = store.ReqParked
	case "drop":
		r.Status = store.ReqRejected
		r.FinishedAt = store.NowStr()
	case "reopen":
		r.Status, r.FinishedAt = store.ReqNew, ""
		if len(r.Tasks) > 0 {
			r.Status = store.ReqPlanned
		}
	}
	if why != "" && (act == "park" || act == "drop") {
		r.Body = strings.TrimSpace(r.Body+"\n\n"+logLine(s, act, why)) + "\n"
	}
	if err := s.SaveRequest(r); err != nil {
		return err
	}
	_ = s.EmitMeta("want."+act, r.ID, from, r.Status, why, map[string]string{"tasks": strings.Join(r.Tasks, ","), "prio": r.Prio})
	e.printf("%s\n", reqLine(e, s, r))
	return nil
}

// splitIDs splits arguments on commas and spaces.
func splitIDs(pos []string) []string {
	var out []string
	for _, p := range pos {
		out = append(out, strings.FieldsFunc(p, func(r rune) bool { return r == ',' || r == ' ' })...)
	}
	return out
}

func wantAdd(e *Env, s *store.Store) error {
	a := e.Args
	title := strings.TrimSpace(strings.Join(a.Pos, " "))
	if title == "" {
		return badUsage("want needs the requirement: wd2law want \"export to Excel\"")
	}
	prio := strings.ToLower(a.Str("prio"))
	if prio == "" {
		prio = "normal"
	}
	if !hasString(store.ReqPrios, prio) {
		return badUsage("--prio is high, normal or low")
	}
	body := a.Str("body")
	if f := a.Str("file"); f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		body = string(b)
	}
	ms := strings.ToUpper(a.Str("ms"))
	if ms != "" && !s.Member {
		if _, err := s.Milestone(ms); err != nil {
			return err
		}
	}
	unlock, err := lockShared(s)
	if err != nil {
		return err
	}
	id := nextReqID(s)
	if s.Member {
		lt, me := teamOf(s)
		if lt == nil {
			unlock()
			return fmt.Errorf("%s", e.t("this member's team is gone", "这个成员的团队已不存在"))
		}
		_, err = updateLive(s, lt.ID, func(l *liveTeam) error {
			l.Intake = append(l.Intake, intakeReq{ID: id, TS: store.NowStr(), From: l.ID + "/" + me, Title: title, Prio: prio,
				Kind: a.Str("kind"), Ms: ms, Body: body})
			return nil
		})
		unlock()
		if err != nil {
			return err
		}
		e.printf("%s [%s] %s · %s\n", id, prio, title, e.t("queued for the lead to record", "已排队，等待主管记录"))
		return nil
	}
	r := &store.Request{Meta: s.NewMeta(id, title, store.ReqNew), Prio: prio, Kind: a.Str("kind"), Ms: ms, Source: s.MemberID()}
	r.Owner = s.MemberID()
	if strings.TrimSpace(body) != "" {
		r.Body = strings.TrimSpace(body) + "\n"
	}
	err = s.SaveRequest(r)
	unlock()
	if err != nil {
		return err
	}
	_ = s.EmitMeta("want.add", r.ID, "", store.ReqNew, title, map[string]string{"prio": prio})
	e.printf("%s\n", reqLine(e, s, r))
	if openLoop(s) != "" {
		e.printf("%s\n", e.t("next: split it into tasks (`wd2law task add` or `wd2law plan import`), then `wd2law want link "+r.ID+" <tasks>`; the running loop takes them",
			"下一步：拆成任务（`wd2law task add` 或 `wd2law plan import`），再 `wd2law want link "+r.ID+" <任务>`；运行中的 loop 会接手"))
	} else {
		e.printf("%s\n", e.t("next: split it into tasks, `wd2law want link "+r.ID+" <tasks>`; `wd2law loop` works through them",
			"下一步：拆成任务，`wd2law want link "+r.ID+" <任务>`；`wd2law loop` 会逐个完成"))
	}
	return nil
}

// nextReqID hands out request ids every worktree agrees on (a counter in the
// shared git dir, never below the records here). Call it with lockShared held.
func nextReqID(s *store.Store) string {
	var used []string
	p := ""
	if d := sharedDir(s); d != "" {
		p = filepath.Join(d, "requests.json")
		var c struct {
			Last string `json:"last"`
		}
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &c) == nil {
			used = append(used, c.Last)
		}
	}
	id := s.NextRequestID(used...)
	if p != "" {
		b, _ := json.Marshal(map[string]string{"last": id})
		_ = store.WriteFileRaw(p, b)
	}
	return id
}

// openLoop is the id of a loop's team this checkout leads, or "".
func openLoop(s *store.Store) string {
	lt, me := teamOf(s)
	if lt != nil && me == "lead" && lt.Open {
		return lt.ID
	}
	return ""
}

func reqLine(e *Env, s *store.Store, r *store.Request) string {
	line := fmt.Sprintf("%s [%s] %s · %s", r.ID, r.Status, r.Prio, r.Title)
	if len(r.Tasks) > 0 {
		done := 0
		for _, id := range r.Tasks {
			if t, err := s.Task(id); err == nil && t.Status == store.TaskDone {
				done++
			}
		}
		line += fmt.Sprintf(" · %s %d/%d", strings.Join(r.Tasks, ","), done, len(r.Tasks))
	}
	return line
}

func wantList(e *Env, s *store.Store) error {
	if !s.Member {
		syncRequests(s)
	}
	rs, err := s.Requests()
	if err != nil {
		return err
	}
	if st := e.Args.Str("status"); st != "" {
		var keep []*store.Request
		for _, r := range rs {
			if r.Status == st {
				keep = append(keep, r)
			}
		}
		rs = keep
	}
	sortRequests(rs)
	var pending []intakeReq
	for _, id := range liveTeamIDs(s) {
		if lt, err := loadLive(s, id); err == nil {
			pending = append(pending, lt.Intake...)
		}
	}
	if e.Args.Bool("json") {
		if rs == nil {
			rs = []*store.Request{}
		}
		if pending == nil {
			pending = []intakeReq{}
		}
		return e.jsonOut(map[string]any{"requests": rs, "queued": pending})
	}
	for _, r := range rs {
		e.printf("%s\n", reqLine(e, s, r))
	}
	for _, q := range pending {
		e.printf("%s [%s] %s · %s · %s %s\n", q.ID, e.t("queued", "排队"), q.Prio, q.Title, e.t("from", "来自"), q.From)
	}
	if len(rs) == 0 && len(pending) == 0 {
		e.printf("%s\n", e.t("no requests: `wd2law want \"...\"` adds one", "没有需求：`wd2law want \"...\"` 添加一个"))
	}
	return nil
}

func wantShow(e *Env, s *store.Store, r *store.Request) error {
	if e.Args.Bool("json") {
		return e.jsonOut(map[string]any{"request": r, "body": r.Body})
	}
	e.printf("%s\n", reqLine(e, s, r))
	var meta []string
	for _, kv := range [][2]string{{"kind", r.Kind}, {"ms", r.Ms}, {"source", r.Source}, {"created", shortTime(r.CreatedAt)}, {"finished", shortTime(r.FinishedAt)}} {
		if kv[1] != "" {
			meta = append(meta, kv[0]+" "+kv[1])
		}
	}
	if len(meta) > 0 {
		e.printf("  %s\n", strings.Join(meta, " · "))
	}
	for _, id := range r.Tasks {
		if t, err := s.Task(id); err == nil {
			st := t.Status
			if t.Stage != "" && st != store.TaskDone {
				st += "/" + t.Stage
			}
			e.printf("  %s [%s] %s\n", t.ID, st, t.Title)
		}
	}
	if b := strings.TrimSpace(r.Body); b != "" {
		e.printf("\n%s\n", b)
	}
	return nil
}

// syncRequests marks planned requests done once all their tasks are done (or dropped, with one done).
func syncRequests(s *store.Store) []string {
	rs, _ := s.Requests()
	var out []string
	for _, r := range rs {
		if r.Status != store.ReqPlanned || len(r.Tasks) == 0 {
			continue
		}
		done, open := 0, 0
		for _, id := range r.Tasks {
			t, err := s.Task(id)
			switch {
			case err != nil || t.Status == store.TaskDropped:
			case t.Status == store.TaskDone:
				done++
			default:
				open++
			}
		}
		if open == 0 && done > 0 {
			r.Status, r.FinishedAt = store.ReqDone, store.NowStr()
			if s.SaveRequest(r) == nil {
				_ = s.EmitMeta("want.done", r.ID, store.ReqPlanned, store.ReqDone, r.Title, map[string]string{"tasks": strings.Join(r.Tasks, ",")})
				out = append(out, r.ID)
			}
		}
	}
	return out
}

// loopIntake records what members asked for, takes linked tasks into the
// team, closes finished requests and tells the lead what waits to be split.
func loopIntake(e *Env, s *store.Store, id string) []string {
	var out []string
	var took []intakeReq
	if _, err := updateLive(s, id, func(l *liveTeam) error {
		took, l.Intake = l.Intake, nil
		return nil
	}); err != nil {
		return nil
	}
	for _, q := range took {
		r := &store.Request{Meta: s.NewMeta(q.ID, q.Title, store.ReqNew), Prio: q.Prio, Kind: q.Kind, Ms: q.Ms, Source: q.From}
		r.CreatedAt = q.TS
		if strings.TrimSpace(q.Body) != "" {
			r.Body = strings.TrimSpace(q.Body) + "\n"
		}
		if err := s.SaveRequest(r); err != nil {
			_, _ = updateLive(s, id, func(l *liveTeam) error { l.Intake = append(l.Intake, q); return nil })
			continue
		}
		_ = s.EmitMeta("want.add", r.ID, "", store.ReqNew, r.Title, map[string]string{"prio": r.Prio, "source": q.From})
		out = append(out, fmt.Sprintf(e.t("%s recorded (from %s): %s", "%s 已记录（来自 %s）：%s"), r.ID, q.From, r.Title))
	}
	for _, rid := range syncRequests(s) {
		out = append(out, fmt.Sprintf(e.t("%s done: all its tasks are merged", "%s 已完成：它的任务都已合并"), rid))
	}
	lt, err := loadLive(s, id)
	if err != nil {
		return out
	}
	rs, _ := s.Requests()
	sortRequests(rs)
	var add []string
	prio := map[string]string{}
	for _, r := range rs {
		switch r.Status {
		case store.ReqPlanned:
			for _, tid := range r.Tasks {
				if t := lt.task(tid); t != nil && t.Stage != stageDone && t.Prio != r.Prio {
					prio[tid] = r.Prio
				}
				if lt.task(tid) != nil || hasString(add, tid) {
					continue
				}
				prio[tid] = r.Prio
				if t, err := s.Task(tid); err == nil && t.Status != store.TaskDone && t.Status != store.TaskDropped {
					add = append(add, tid)
				}
			}
		case store.ReqNew:
			tellLead(e, s, id, "req-"+r.ID, fmt.Sprintf(e.t("%s waits to be split into tasks: %s · then `wd2law want link %s <tasks>`", "%s 等待拆分成任务：%s · 然后 `wd2law want link %s <任务>`"), r.ID, r.Title, r.ID))
		}
	}
	if len(add) > 0 {
		if added, err := addScope(e, s, lt, add); err == nil && len(added) > 0 {
			out = append(out, fmt.Sprintf(e.t("took in %s", "已接手 %s"), strings.Join(added, ", ")))
		}
	}
	if len(prio) > 0 {
		_, _ = updateLive(s, id, func(l *liveTeam) error {
			for tid, p := range prio {
				if t := l.task(tid); t != nil {
					t.Prio = p
				}
			}
			return nil
		})
	}
	return out
}
