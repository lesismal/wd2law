package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("hook", "session-start | pre-compact | stop | post-commit | prepare-commit-msg <file> [source]   run by agent/git hooks (install --hooks / --git-hooks); prints only what the agent should see", cmdHook)
}

// stdin is what hooks read their event JSON from (tests replace it).
var stdin io.Reader = os.Stdin

// hookInput is the subset of an agent's hook payload wd2law uses.
type hookInput struct {
	Cwd            string `json:"cwd"`
	Source         string `json:"source"` // SessionStart: startup|resume|clear|compact
	StopHookActive bool   `json:"stop_hook_active"`
}

const hookMax = 800 // characters a hook may inject into the agent's context

// cmdHook never fails: a broken hook must not block the agent.
func cmdHook(e *Env) error {
	var in hookInput
	if e.pos(0) != "post-commit" && e.pos(0) != "prepare-commit-msg" {
		b, _ := io.ReadAll(io.LimitReader(stdin, 1<<20))
		_ = json.Unmarshal(b, &in)
	}
	if in.Cwd != "" && !e.Args.Has("dir") {
		e.Dir = in.Cwd
	}
	if _, err := store.Find(e.Dir); err != nil {
		return nil // not a wd2law project: stay silent
	}
	s, err := e.open()
	if err != nil {
		return nil
	}
	switch e.pos(0) {
	case "session-start":
		e.printf("%s", clip(contextBrief(e, s, in.Source == "compact"), hookMax))
	case "pre-compact":
		// the agent cannot hear us now; leave a mark in the session so the record shows it
		if x, err := e.currentSession(s, ""); err == nil {
			x.Body = strings.TrimSpace(x.Body) + "\n" + logLine(s, "compact", "context compacted")
			_ = s.SaveSession(x)
		}
	case "stop":
		hookStop(e, s, in)
	case "post-commit":
		recordCommit(s)
	case "prepare-commit-msg":
		addTrailer(s, e.pos(1), e.pos(2))
	}
	return nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…\n"
}

// contextBrief is `wd2law context` cut to what a fresh agent needs first.
func contextBrief(e *Env, s *store.Store, compacted bool) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("wd2law: %s", s.Project.Name)
	if compacted {
		w(" · %s", e.t("context was compacted; re-ground with `wd2law context`", "上下文已压缩；用 `wd2law context` 重新确认状态"))
	}
	w("\n")
	w("%s", updateNotice(e, s))
	if lt, me := teamOf(s); lt != nil {
		if me == "lead" {
			w("%s\n", e.t("you lead team "+lt.ID+": `wd2law team status`; members report through `wd2law team inbox`", "你在带领团队 "+lt.ID+"：`wd2law team status`；成员的汇报用 `wd2law team inbox` 查看"))
			for i, t := range leadTodo(e, s, lt) {
				if i == 3 {
					break
				}
				w("→ %s\n", t)
			}
			return b.String()
		}
		if m := lt.member(me); m != nil {
			w("%s/%s (%s) · %s\n", lt.ID, m.ID, m.Role, oneLine(lt.Goal, 80))
			if t := lt.task(m.Task); t != nil {
				w("task %s [%s] %s · %s\n", t.ID, t.Stage, oneLine(t.Title, 60), t.Branch)
			} else {
				w("%s\n", e.t("no current task: `wd2law team next`", "没有当前任务：`wd2law team next`"))
			}
			if n := len(unread(lt, readMail(s, lt.ID), me)); n > 0 {
				w("%d %s\n", n, e.t("unread message(s): `wd2law team inbox`", "条未读消息：`wd2law team inbox`"))
			}
			return b.String()
		}
	} else if et, em := envTeam(); et != "" && em != "" {
		w("%s `wd2law team join %s %s`\n", e.t("you are a team member: start with", "你是团队成员：先运行"), et, em)
		return b.String()
	}
	if h := handoffSummary(s); h != "" {
		w("handoff: %s\n", oneLine(h, 160))
	}
	if x, err := e.currentSession(s, ""); err == nil {
		w("session %s · %s · %s\n", x.ID, strings.Join(x.Tasks, ","), oneLine(x.Intent, 80))
		if x.Last != "" {
			w("last: %s\n", oneLine(x.Last, 160))
		}
		if len(x.Next) > 0 {
			w("next: %s\n", oneLine(strings.Join(x.Next, "; "), 160))
		}
	} else {
		if t := nextTask(s); t != nil {
			w("next todo: %s %s\n", t.ID, oneLine(t.Title, 60))
		}
		w("%s\n", e.t("no open session: `wd2law session start <task>` before task work", "没有打开的 session：做任务前先 `wd2law session start <任务>`"))
	}
	if n := len(untrackedCommits(s)); n > 0 {
		w("⚠ %d %s\n", n, e.t("commit(s) belong to no task (`wd2law task adopt`)", "个提交不属于任何任务（`wd2law task adopt`）"))
	}
	return b.String()
}

type hookState struct {
	StopFingerprint string `json:"stop_fingerprint,omitempty"`
	TeamFingerprint string `json:"team_fingerprint,omitempty"`
}

func loadHookState(s *store.Store) hookState {
	var st hookState
	if b, err := os.ReadFile(s.Path("local", "hook.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func saveHookState(s *store.Store, st hookState) {
	b, _ := json.MarshalIndent(st, "", "  ")
	_ = store.WriteFile(s.Path("local", "hook.json"), b)
}

// hookStop asks the agent once to record work done outside any session.
func hookStop(e *Env, s *store.Store, in hookInput) {
	if in.StopHookActive {
		return
	}
	if hookStopTeam(e, s) || s.CurrentSession() != "" {
		return
	}
	var keep []string
	for _, l := range strings.Split(gitStatusShort(s.Root), "\n") {
		f := strings.TrimSpace(l)
		if len(f) > 3 {
			f = strings.TrimSpace(f[2:])
		}
		if f == "" || store.Contains(rulesFiles(s.Project.Agents), f) {
			continue // wd2law's own rules files are not task work
		}
		keep = append(keep, l)
	}
	if len(keep) == 0 {
		return
	}
	changes := strings.Join(keep, "\n")
	sum := sha256.Sum256([]byte(changes))
	fp := hex.EncodeToString(sum[:8])
	st := loadHookState(s)
	if st.StopFingerprint == fp {
		return // already reminded about these same changes
	}
	st.StopFingerprint = fp
	saveHookState(s, st)
	n := strings.Count(changes, "\n") + 1
	reason := fmt.Sprintf(e.t(
		"wd2law: %d changed file(s) but no wd2law session is open. If this is task work, record it: `wd2law session start <task>` (or `wd2law task add <M> \"title\"` first), checkpoint, then `wd2law done`. If not, just stop.",
		"wd2law：有 %d 个文件改动，但没有打开的 wd2law session。如果这是任务工作，请记录：`wd2law session start <任务>`（或先 `wd2law task add <M> \"标题\"`），再 checkpoint、`wd2law done`。如果不是，直接结束即可。"), n)
	enc := json.NewEncoder(e.Out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]string{"decision": "block", "reason": clip(reason, 400)})
}

// hookStopTeam keeps a team going: a member with unread messages, or a lead
// with work waiting on it, is asked once (per state) to deal with it before stopping.
func hookStopTeam(e *Env, s *store.Store) bool {
	lt, me := teamOf(s)
	if lt == nil {
		return false
	}
	var items []string
	if me == "lead" {
		items = leadTodo(e, s, lt)
	} else {
		for _, m := range unread(lt, readMail(s, lt.ID), me) {
			items = append(items, mailLine(m))
		}
		if m := lt.member(me); m != nil && m.Task == "" {
			if t := firstAssignment(lt, m, lt.Auto); t != nil {
				items = append(items, fmt.Sprintf("%s: `wd2law team next`", t.ID))
			}
		}
	}
	if len(items) == 0 {
		return true
	}
	sum := sha256.Sum256([]byte(strings.Join(items, "\n")))
	fp := hex.EncodeToString(sum[:8])
	st := loadHookState(s)
	if st.TeamFingerprint == fp {
		return true
	}
	st.TeamFingerprint = fp
	saveHookState(s, st)
	head := e.t("wd2law team "+lt.ID+": before stopping, deal with:", "wd2law 团队 "+lt.ID+"：结束前请先处理：")
	reason := head + "\n- " + strings.Join(items, "\n- ")
	enc := json.NewEncoder(e.Out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]string{"decision": "block", "reason": clip(reason, 600)})
	return true
}
