package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// Joining a project midway: the facts of past work (when, who, which commits)
// come from git here, deterministically; which work forms a milestone or a task
// is the agent's judgement, written as a plan outline (`plan draft` → edit →
// `plan import`).

// coAuthorAgent maps a Co-Authored-By value ("Claude Opus <noreply@anthropic.com>") to an agent name.
func coAuthorAgent(v string) string {
	v = strings.ToLower(v)
	for _, k := range []struct{ sub, name string }{
		{"claude", "claude-code"}, {"codex", "codex"}, {"gemini", "gemini"}, {"cursor", "cursor"},
		{"opencode", "opencode"}, {"deepseek", "dsh"}, {"hermes", "hermes"},
	} {
		if strings.Contains(v, k.sub) {
			return k.name
		}
	}
	return ""
}

func isBot(c commitInfo) bool {
	return strings.Contains(strings.ToLower(c.Name), "[bot]") || strings.Contains(strings.ToLower(c.Email), "[bot]")
}

// attribution is who did a set of commits, and when.
type attribution struct {
	Owner      string   // member id with the most commits
	Assignees  []string // every human author, most commits first
	Actor      string   // "agent:<name>" when an agent co-authored most of them, else "human"
	Start, End time.Time
}

// attribute maps commit authors to members (registering them) and spans the commit times.
func attribute(s *store.Store, cs []commitInfo) attribution {
	var at attribution
	count := map[string]int{}
	first := map[string]int{}
	agents := map[string]int{}
	for i, c := range cs {
		if at.Start.IsZero() || c.Time.Before(at.Start) {
			at.Start = c.Time
		}
		if c.Time.After(at.End) {
			at.End = c.Time
		}
		for _, a := range c.Agents {
			agents[a]++
		}
		if isBot(c) || c.Name == "" {
			continue
		}
		id := s.Human(c.Name, c.Email)
		if _, ok := count[id]; !ok {
			first[id] = i
		}
		count[id]++
	}
	for id := range count {
		at.Assignees = append(at.Assignees, id)
	}
	sort.Slice(at.Assignees, func(i, j int) bool {
		a, b := at.Assignees[i], at.Assignees[j]
		if count[a] != count[b] {
			return count[a] > count[b]
		}
		return first[a] < first[b]
	})
	if len(at.Assignees) > 0 {
		at.Owner = at.Assignees[0]
	}
	at.Actor = "human"
	best, pick := 0, ""
	for a, n := range agents {
		if n > best || n == best && a < pick {
			best, pick = n, a
		}
	}
	if pick != "" {
		at.Actor = s.Agent(pick)
	}
	return at
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(store.Zone()).Format(time.RFC3339)
}

// resolveCommits expands "a..b", "rev" or "h1,h2" into work commits, newest first.
func resolveCommits(root, spec string) ([]commitInfo, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	var cs []commitInfo
	if strings.Contains(spec, "..") {
		if git(root, "rev-parse", "--verify", "-q", strings.SplitN(spec, "..", 2)[0]+"^{commit}") == "" {
			return nil, fmt.Errorf("commits %q: unknown revision", spec)
		}
		cs = gitLog(root, spec)
	} else {
		for _, h := range strings.Split(spec, ",") {
			if h = strings.TrimSpace(h); h == "" {
				continue
			}
			if git(root, "rev-parse", "--verify", "-q", h+"^{commit}") == "" {
				return nil, fmt.Errorf("commits: unknown revision %q", h)
			}
			cs = append(cs, gitLog(root, "-n", "1", h)...)
		}
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].Time.After(cs[j].Time) })
	}
	if len(cs) == 0 {
		return nil, fmt.Errorf("commits %q: no work commits (merges and .wd2law-only commits do not count)", spec)
	}
	return cs, nil
}

// tagTime is when a tag was made (the tagger date, or the commit date of a lightweight tag).
func tagTime(root, tag string) (time.Time, error) {
	out := git(root, "for-each-ref", "--format=%(creatordate:iso-strict)", "refs/tags/"+tag)
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]))
	if err != nil {
		return time.Time{}, fmt.Errorf("tag %q not found", tag)
	}
	return t, nil
}

// dayStamp turns YYYY-MM-DD (or RFC 3339) into an RFC 3339 time in the project zone.
func dayStamp(v string) string {
	t, ok := store.ParseTime(v)
	if !ok {
		return ""
	}
	return stamp(t)
}

// emitHistory writes a backdated status event: who did it and when, per git or a document.
func emitHistory(s *store.Store, kind, id, from, to, ts, by, actor, source string, commits []string) {
	if ts == "" {
		return
	}
	if by == "" || strings.HasPrefix(by, "agent:") {
		if strings.HasPrefix(by, "agent:") && (actor == "" || actor == "human") {
			actor = by
		}
		by = s.MemberID()
	}
	meta := map[string]string{"source": source, "imported_by": s.MemberID()}
	if len(commits) > 0 {
		meta["commits"] = strings.Join(commits, ",")
	}
	_ = s.EmitAt(ts, by, actor, kind, id, from, to, "", meta)
}

// knownCommits are the commits already recorded on tasks.
func knownCommits(s *store.Store) []string {
	var out []string
	ts, _ := s.Tasks("")
	for _, t := range ts {
		out = append(out, t.Commits...)
	}
	return out
}

// ---------- detection ----------

// Author is a commit author and their commit count (names only; emails are never printed).
type Author struct {
	Name    string `json:"name"`
	Commits int    `json:"commits"`
}

// tagInfo is a tag reachable from HEAD.
type tagInfo struct {
	Name   string
	Time   time.Time
	Commit string
}

func repoTags(root string) []tagInfo {
	out := git(root, "for-each-ref", "--merged", "HEAD", "--sort=creatordate",
		"--format=%(refname:short)%1f%(creatordate:iso-strict)%1f%(objectname)%1f%(*objectname)", "refs/tags")
	var ts []tagInfo
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\x1f")
		if len(f) < 4 || f[0] == "" {
			continue
		}
		t, _ := time.Parse(time.RFC3339, f[1])
		c := f[2]
		if f[3] != "" {
			c = f[3]
		}
		ts = append(ts, tagInfo{Name: f[0], Time: t, Commit: c})
	}
	return ts
}

func repoAuthors(root string) []Author {
	out := git(root, "log", "--no-merges", "--format=%an")
	n := map[string]int{}
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(strings.ToLower(l), "[bot]") {
			n[l]++
		}
	}
	var as []Author
	for k, v := range n {
		as = append(as, Author{k, v})
	}
	sort.Slice(as, func(i, j int) bool {
		if as[i].Commits != as[j].Commits {
			return as[i].Commits > as[j].Commits
		}
		return as[i].Name < as[j].Name
	})
	return as
}

var planDocRe = regexp.MustCompile(`(?i)^((roadmap|devplan|dev-plan|dev_plan|todo|changelog|changes|history|milestones?|plan|backlog)([._-].*)?\.(md|markdown|txt|org|rst)|todo|changelog)$`)

// planDocs lists roadmap/plan/TODO/changelog documents at the root and in docs/.
func planDocs(root string) []string {
	var out []string
	for _, dir := range []string{".", "docs", "doc"} {
		es, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range es {
			if !e.IsDir() && planDocRe.MatchString(e.Name()) {
				out = append(out, filepath.ToSlash(filepath.Join(dir, e.Name())))
			}
		}
	}
	return out
}

var githubRe = regexp.MustCompile(`github\.com[:/]+([^/\s]+)/([^/\s]+?)(?:\.git)?/?$`)

func githubRepo(remote string) string {
	if m := githubRe.FindStringSubmatch(strings.TrimSpace(remote)); m != nil {
		return m[1] + "/" + m[2]
	}
	return ""
}

// ---------- plan draft ----------

type draftTask struct {
	Title   string   `json:"title"`
	Commits string   `json:"commits"`
	Refs    []string `json:"refs,omitempty"`
	Author  string   `json:"author"`
	Start   string   `json:"started_at"`
	End     string   `json:"finished_at"`
	N       int      `json:"n_commits"`
}

type draftMs struct {
	Title string      `json:"title"`
	Tag   string      `json:"tag,omitempty"`
	Tasks []draftTask `json:"tasks"`
}

type fpCommit struct {
	Hash, Short, Name, Email, Subject, Body string
	Time                                    time.Time
	Merge                                   bool
}

// firstParent lists a range's first-parent commits, oldest first.
func firstParent(root string, args ...string) []fpCommit {
	base := append([]string{"log", "--first-parent", "--reverse", "--format=%H%x1f%h%x1f%aI%x1f%an%x1f%ae%x1f%P%x1f%s%x1f%b%x1e"}, args...)
	var out []fpCommit
	for _, rec := range strings.Split(git(root, base...), "\x1e") {
		f := strings.Split(strings.TrimLeft(rec, "\n"), "\x1f")
		if len(f) < 8 || f[0] == "" {
			continue
		}
		c := fpCommit{Hash: f[0], Short: f[1], Name: f[3], Email: f[4], Subject: f[6], Body: strings.TrimSpace(f[7])}
		c.Time, _ = time.Parse(time.RFC3339, f[2])
		c.Merge = len(strings.Fields(f[5])) > 1
		out = append(out, c)
	}
	return out
}

var (
	prMergeRe  = regexp.MustCompile(`^Merge pull request #(\d+)`)
	prSquashRe = regexp.MustCompile(`\(#(\d+)\)\s*$`)
)

func cleanTitle(s string) string {
	return oneLine(strings.TrimSpace(strings.ReplaceAll(s, "|", "/")), 80)
}

// draftTasks groups a range's work: one task per merged or squashed PR, other
// commits grouped by author and week.
func draftTasks(root string, known []string, rangeArgs []string) []draftTask {
	work := map[string]bool{}
	for _, c := range gitLog(root, append([]string{"--first-parent"}, rangeArgs...)...) {
		work[c.Hash] = true
	}
	var out []draftTask
	group := map[string]int{} // author+week → index in out
	for _, c := range firstParent(root, rangeArgs...) {
		if c.Merge {
			cs := gitLog(root, c.Short+"^1.."+c.Short)
			if len(cs) == 0 || anyKnown(known, cs) {
				continue
			}
			title := c.Subject
			var refs []string
			if m := prMergeRe.FindStringSubmatch(c.Subject); m != nil {
				refs = []string{"#" + m[1]}
				if l := strings.SplitN(c.Body, "\n", 2)[0]; strings.TrimSpace(l) != "" {
					title = l
				}
			}
			at := spanOf(cs)
			out = append(out, draftTask{Title: cleanTitle(title), Commits: c.Short + "^1.." + c.Short, Refs: refs,
				Author: cs[len(cs)-1].Name, Start: stamp(at[0]), End: stamp(at[1]), N: len(cs)})
			continue
		}
		if !work[c.Short] || hasCommit(known, c.Short) {
			continue
		}
		if m := prSquashRe.FindStringSubmatch(c.Subject); m != nil {
			out = append(out, draftTask{Title: cleanTitle(prSquashRe.ReplaceAllString(c.Subject, "")), Commits: c.Short,
				Refs: []string{"#" + m[1]}, Author: c.Name, Start: stamp(c.Time), End: stamp(c.Time), N: 1})
			continue
		}
		y, w := c.Time.In(store.Zone()).ISOWeek()
		key := fmt.Sprintf("%s|%d-%d", strings.ToLower(c.Email), y, w)
		if i, ok := group[key]; ok {
			g := &out[i]
			g.Commits += "," + c.Short
			g.N++
			g.End = stamp(c.Time)
			continue
		}
		group[key] = len(out)
		out = append(out, draftTask{Title: c.Subject, Commits: c.Short, Author: c.Name, Start: stamp(c.Time), End: stamp(c.Time), N: 1})
	}
	for i := range out {
		if !strings.Contains(out[i].Commits, "..") && out[i].N > 1 {
			out[i].Title = fmt.Sprintf("%s (+%d)", out[i].Title, out[i].N-1)
		}
		out[i].Title = cleanTitle(out[i].Title)
	}
	return out
}

func anyKnown(known []string, cs []commitInfo) bool {
	for _, c := range cs {
		if hasCommit(known, c.Hash) {
			return true
		}
	}
	return false
}

func spanOf(cs []commitInfo) [2]time.Time {
	var a, b time.Time
	for _, c := range cs {
		if a.IsZero() || c.Time.Before(a) {
			a = c.Time
		}
		if c.Time.After(b) {
			b = c.Time
		}
	}
	return [2]time.Time{a, b}
}

// cmdPlanDraft prints a plan outline of the repository's history, for an agent to edit and import.
func cmdPlanDraft(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	if git(s.Root, "rev-parse", "--verify", "-q", "HEAD") == "" {
		return fmt.Errorf("%s", e.t("no commits yet: nothing to draft", "还没有提交：没有可起草的内容"))
	}
	by := a.Str("by")
	if by == "" {
		by = "tag"
	}
	if by != "tag" && by != "month" {
		return badUsage("--by must be tag or month")
	}
	var limit []string // extra arguments that limit every range
	since := a.Str("since")
	if since != "" {
		if _, ok := store.ParseTime(since); ok && len(since) == 10 {
			limit = []string{"--since=" + since}
		} else if git(s.Root, "rev-parse", "--verify", "-q", since+"^{commit}") != "" {
			limit = []string{"^" + since}
		} else {
			return badUsage("--since: %q is neither a date (YYYY-MM-DD) nor a revision", since)
		}
	}
	known := knownCommits(s)
	var out []draftMs
	tags := repoTags(s.Root)
	if by == "tag" && len(tags) > 0 {
		prev := ""
		for _, t := range tags {
			rng := t.Commit
			if prev != "" {
				rng = prev + ".." + t.Commit
			}
			prev = t.Commit
			if ts := draftTasks(s.Root, known, append([]string{rng}, limit...)); len(ts) > 0 {
				out = append(out, draftMs{Title: t.Name, Tag: t.Name, Tasks: ts})
			}
		}
		if ts := draftTasks(s.Root, known, append([]string{prev + "..HEAD"}, limit...)); len(ts) > 0 {
			out = append(out, draftMs{Title: e.t("Unreleased", "未发布"), Tasks: ts})
		}
	} else {
		ts := draftTasks(s.Root, known, append([]string{"HEAD"}, limit...))
		idx := map[string]int{}
		for _, t := range ts {
			tm, _ := store.ParseTime(t.Start)
			k := tm.In(store.Zone()).Format("2006-01")
			i, ok := idx[k]
			if !ok {
				i = len(out)
				idx[k] = i
				out = append(out, draftMs{Title: k})
			}
			out[i].Tasks = append(out[i].Tasks, t)
		}
	}
	if a.Bool("json") {
		if out == nil {
			out = []draftMs{}
		}
		return e.jsonOut(out)
	}
	n := 0
	for _, m := range out {
		n += len(m.Tasks)
	}
	e.printf("> wd2law plan draft · %d %s, %d %s · %s\n", len(out), e.t("milestones", "个里程碑"), n, e.t("tasks", "个任务"),
		e.t("rename, merge and split tasks, add the planned work, then `wd2law plan import --dry-run <file>`",
			"改名、合并、拆分任务，补上计划中的工作，然后 `wd2law plan import --dry-run <文件>`"))
	if docs := planDocs(s.Root); len(docs) > 0 {
		e.printf("> docs: %s\n", strings.Join(docs, ", "))
	}
	for _, m := range out {
		e.printf("\n# %s", cleanTitle(m.Title))
		if m.Tag != "" {
			e.printf(" | tag %s", m.Tag)
		}
		e.printf("\n")
		for _, t := range m.Tasks {
			e.printf("- [x] %s | commits %s", t.Title, t.Commits)
			if len(t.Refs) > 0 {
				e.printf(" | refs %s", strings.Join(t.Refs, ","))
			}
			e.printf("\n")
		}
	}
	return nil
}
