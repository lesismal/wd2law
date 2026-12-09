package cli

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/content"
	"github.com/lesismal/wd2law/internal/report"
	"github.com/lesismal/wd2law/internal/rules"
	"github.com/lesismal/wd2law/internal/store"
)

// ProjectTypes are the supported project types.
var ProjectTypes = []string{"library", "service", "web-app", "cli", "monorepo", "docs", "generic"}

func init() {
	reg("init", "[--name N] [--type T] [--lang zh|en] [--tz ZONE] [--desc D] [--stack a,b] [--agents claude,codex,...] [--conv key=val]... [--detect] [--json]", cmdInit)
	reg("status", "[--all] [--json]   progress overview", cmdStatus)
	reg("context", "[--json]   minimal context to start or resume work", cmdContext)
	reg("rules", "sync   re-render the managed block in CLAUDE.md / AGENTS.md / GEMINI.md", cmdRules)
}

func cmdInit(e *Env) error {
	a := e.Args
	root, _ := filepath.Abs(e.Dir)
	if r, err := store.Find(root); err == nil && r != root && !a.Bool("force") {
		return fmt.Errorf("already inside wd2law project %s (use --force to nest a new one here)", r)
	}
	det := detect(root)
	if a.Bool("detect") {
		if a.Bool("json") {
			return e.jsonOut(det)
		}
		e.printf("name: %s\ntype: %s (one of %s)\nstack: %s\n", det.Name, det.Type, strings.Join(ProjectTypes, "|"), strings.Join(det.Stack, ","))
		for _, k := range sortedKeys(det.Conv) {
			e.printf("conv.%s: %s\n", k, det.Conv[k])
		}
		e.printf("readme: %s\nremote: %s\ncommits: %s (since %s)\nrules_files: %s\ntodo_comments: %d\nempty: %v\n",
			det.Readme, det.Remote, det.Commits, det.First, strings.Join(det.Rules, ","), det.TODOs, det.Empty)
		tags := fmt.Sprint(det.Tags)
		if det.LatestTag != "" {
			tags += fmt.Sprintf(" (latest %s %s)", det.LatestTag, det.TagDate)
		}
		var as []string
		for i, x := range det.Authors {
			if i == 5 {
				as = append(as, "…")
				break
			}
			as = append(as, fmt.Sprintf("%s %d", x.Name, x.Commits))
		}
		authors := fmt.Sprint(len(det.Authors))
		if len(as) > 0 {
			authors += " (" + strings.Join(as, ", ") + ")"
		}
		e.printf("tags: %s\nauthors: %s\nplan_docs: %s\ngithub: %s\n", tags, authors, strings.Join(det.PlanDocs, ","), det.GitHub)
		return nil
	}

	dir := filepath.Join(root, store.DirName)
	existing := false
	p := &store.Project{}
	if _, err := os.Stat(filepath.Join(dir, "project.yaml")); err == nil {
		existing = true
		s, err := store.OpenRoot(root, store.DetectIdentity(root, a.Str("agent")))
		if err != nil {
			return err
		}
		p = s.Project
	} else {
		p = &store.Project{SchemaVersion: store.SchemaVersion, Name: det.Name, Type: det.Type, Language: "en",
			Stack: det.Stack, Conventions: det.Conv, CreatedAt: store.NowStr()}
	}
	if v := a.Str("name"); v != "" {
		p.Name = v
	}
	if v := a.Str("type"); v != "" {
		if !store.Contains(ProjectTypes, v) {
			return badUsage("unknown --type %q (want %s)", v, strings.Join(ProjectTypes, "|"))
		}
		p.Type = v
	}
	if v := a.Str("lang"); v != "" {
		if v != "zh" && v != "en" {
			return badUsage("--lang must be zh or en")
		}
		p.Language = v
	}
	if v := a.Str("desc"); v != "" {
		p.Description = v
	}
	if v := a.List("stack"); len(v) > 0 {
		p.Stack = v
	}
	if v := a.List("agents"); len(v) > 0 {
		p.Agents = v
	}
	if len(p.Agents) == 0 {
		p.Agents = []string{"claude"}
	}
	// one time zone for the whole project, so every collaborator computes the same dates
	if v := a.Str("tz"); v != "" {
		if _, err := store.LoadZone(v, ""); err != nil {
			return badUsage("--tz: %v", err)
		}
		p.Timezone = v
	} else if p.Timezone == "" {
		p.Timezone = store.ZoneName(store.RawNow())
		if t, err := time.Parse(time.RFC3339, p.CreatedAt); err == nil && existing {
			p.Timezone = store.ZoneName(t) // keep the dates an existing project already has
		}
	}
	if loc, err := store.LoadZone(p.Timezone, p.CreatedAt); err == nil {
		store.SetZone(loc)
	}
	if p.Conventions == nil {
		p.Conventions = map[string]string{}
	}
	if !existing {
		p.Conventions["verify"] = "true" // new projects gate `done` on build/test; existing ones opt in
	}
	for _, kv := range a.Raw("conv") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return badUsage("--conv wants key=value")
		}
		p.Conventions[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}

	if err := os.MkdirAll(filepath.Join(dir, "plans"), 0o755); err != nil {
		return err
	}
	for _, sub := range []string{"sessions/active", "decisions", "events", "rules"} {
		_ = os.MkdirAll(filepath.Join(dir, sub), 0o755)
	}
	if ga, _ := os.ReadFile(filepath.Join(dir, ".gitattributes")); !strings.Contains(string(ga), "*.jsonl merge=union") {
		if err := store.WriteFile(filepath.Join(dir, ".gitattributes"), append(ga, gitattributes...)); err != nil {
			return err
		}
	}
	if err := store.WriteFile(filepath.Join(dir, ".gitignore"), []byte("local/\nreports/\n*.tmp\n")); err != nil {
		return err
	}
	if err := store.WriteFile(filepath.Join(dir, "project.yaml"), store.MarshalYAML(p)); err != nil {
		return err
	}
	s, err := store.OpenRoot(root, store.DetectIdentity(root, a.Str("agent")))
	if err != nil {
		return err
	}
	e.zh = s.Project.Language == "zh"
	if s.Project.CreatedBy == "" {
		s.Project.CreatedBy = s.MemberID()
	}
	s.AgentID()
	if err := s.SaveProject(); err != nil {
		return err
	}
	rulesPath := s.Path("rules", "project.md")
	if _, err := os.Stat(rulesPath); err != nil || a.Has("type") || a.Has("lang") {
		if err := store.WriteFile(rulesPath, []byte(projectRulesTemplate(s.Project))); err != nil {
			return err
		}
	}
	files, err := syncRules(s)
	if err != nil {
		return err
	}
	if existing {
		_ = s.Emit("project.update", "", "", "", "")
	} else {
		_ = s.Emit("project.init", "", "", s.Project.Type, s.Project.Name)
	}
	_ = store.Register(s.Project.Name, s.Root)
	writeOverview(s)
	verb := e.t("initialized", "已初始化")
	if existing {
		verb = e.t("updated", "已更新")
	}
	e.printf("wd2law %s: %s (%s, %s) · rules → %s\n", verb, s.Project.Name, s.Project.Type, s.Project.Language, strings.Join(files, ", "))
	ms, _ := s.Milestones()
	if len(ms) == 0 && det.Commits != "" && det.Commits != "0" {
		e.printf("%s\n", e.t("existing history: draft the plan with `wd2law plan draft > plan.md`, edit it, then `wd2law plan import --dry-run plan.md` and `wd2law plan import plan.md`",
			"已有历史：用 `wd2law plan draft > plan.md` 起草计划，修改后运行 `wd2law plan import --dry-run plan.md` 预览，再 `wd2law plan import plan.md` 导入"))
	} else if len(ms) == 0 {
		e.printf("%s\n", e.t("next: create milestones with `wd2law ms add \"<title>\" --due YYYY-MM-DD`, then tasks with `wd2law task add M1 \"<title>\"`",
			"下一步：`wd2law ms add \"<标题>\" --due YYYY-MM-DD` 创建里程碑，再用 `wd2law task add M1 \"<标题>\"` 添加任务"))
	}
	return nil
}

func sortedKeys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// projectRulesTemplate renders the type template with conventions filled in.
func projectRulesTemplate(p *store.Project) string {
	lang := p.Language
	if lang != "zh" {
		lang = "en"
	}
	typ := p.Type
	b, err := fs.ReadFile(content.FS, "templates/rules/"+typ+"."+lang+".md")
	if err != nil {
		b, _ = fs.ReadFile(content.FS, "templates/rules/generic."+lang+".md")
	}
	test := p.Conventions["test"]
	build := p.Conventions["build"]
	if test == "" {
		test = map[string]string{"zh": "项目测试", "en": "the project's tests"}[lang]
	}
	if build == "" {
		build = map[string]string{"zh": "构建", "en": "the build"}[lang]
	}
	out := strings.NewReplacer("{{test}}", test, "{{build}}", build).Replace(string(b))
	return strings.TrimSpace(out) + "\n"
}

// rulesFiles maps enabled agents to the rules files they read.
func rulesFiles(agents []string) []string {
	set := map[string]bool{}
	for _, a := range agents {
		switch a {
		case "claude", "claude-code":
			set["CLAUDE.md"] = true
		case "gemini":
			set["GEMINI.md"] = true
		default:
			set["AGENTS.md"] = true
		}
	}
	var out []string
	for _, f := range []string{"CLAUDE.md", "AGENTS.md", "GEMINI.md"} {
		if set[f] {
			out = append(out, f)
		}
	}
	return out
}

// rulesBlock is the managed block: a few workflow lines plus the project rules.
func rulesBlock(s *store.Store) string {
	zh := s.Project.Language == "zh"
	var b strings.Builder
	if zh {
		b.WriteString("## wd2law 项目管理\n")
		b.WriteString("- 项目状态在 `.wd2law/`，只通过 `wd2law` CLI 修改，不要整体读取；开始或继续工作先运行 `wd2law`。\n")
		b.WriteString("- 开始任务 `wd2law start [任务]`；暂停或上下文很长时 `wd2law note \"进展\"`。\n")
		b.WriteString("- 任务完成用 `wd2law done` 并按其输出清理；交接用 `wd2law save`。命令详见 `wd2law` skill。\n")
		b.WriteString("\n### 项目规则\n")
	} else {
		b.WriteString("## wd2law project management\n")
		b.WriteString("- Project state is in `.wd2law/`; change it only via the `wd2law` CLI and never read it wholesale. Start or resume work with `wd2law`.\n")
		b.WriteString("- Start a task: `wd2law start [task]`; before pausing or when context is long: `wd2law note \"progress\"`.\n")
		b.WriteString("- Finished task: `wd2law done`, then clean up what it lists; hand off: `wd2law save`. Details: the `wd2law` skill.\n")
		b.WriteString("\n### Project rules\n")
	}
	if r, err := os.ReadFile(s.Path("rules", "project.md")); err == nil {
		b.WriteString(strings.TrimSpace(string(r)))
		b.WriteString("\n")
	}
	var conv []string
	for _, k := range sortedKeys(s.Project.Conventions) {
		if strings.HasPrefix(k, "verify") || strings.HasPrefix(k, "team_") || k == "claim_ttl" || k == "commit_trailer" {
			continue // wd2law's own switches, not instructions for the agent
		}
		conv = append(conv, fmt.Sprintf("%s `%s`", k, s.Project.Conventions[k]))
	}
	if len(conv) > 0 {
		if zh {
			b.WriteString("- 约定：" + strings.Join(conv, "；") + "\n")
		} else {
			b.WriteString("- Conventions: " + strings.Join(conv, "; ") + "\n")
		}
	}
	return b.String()
}

// gitattributes makes git merge the append-only logs line by line, so several
// collaborators appending to the same monthly file never conflict.
const gitattributes = "*.jsonl merge=union\n"

func syncRules(s *store.Store) ([]string, error) {
	block := rulesBlock(s)
	files := rulesFiles(s.Project.Agents)
	for _, f := range files {
		if _, err := rules.Upsert(filepath.Join(s.Root, f), block); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func cmdRules(e *Env) error {
	if e.pos(0) != "sync" {
		return badUsage("expected `rules sync`")
	}
	s, err := e.open()
	if err != nil {
		return err
	}
	files, err := syncRules(s)
	if err != nil {
		return err
	}
	e.printf("rules synced → %s\n", strings.Join(files, ", "))
	return nil
}

// writeOverview regenerates .wd2law/README.md for humans browsing the repo.
func writeOverview(s *store.Store) {
	if s.Member {
		return // the lead's checkout writes it
	}
	d, err := report.Compute(s, report.Filter{})
	if err != nil {
		return
	}
	var buf bytes.Buffer
	buf.WriteString("<!-- generated by wd2law; do not edit -->\n")
	report.Markdown(&buf, d)
	_ = store.WriteFile(s.Path("README.md"), buf.Bytes())
}

func cmdStatus(e *Env) error {
	if e.Args.Bool("all") {
		return statusAll(e)
	}
	if root, w, err := e.workspaceScope(); err == nil {
		return wsPrint(e, root, w, false)
	}
	s, err := e.open()
	if err != nil {
		return err
	}
	d, err := report.Compute(s, report.Filter{})
	if err != nil {
		return err
	}
	if e.Args.Bool("json") {
		return e.jsonOut(d)
	}
	printStatus(e, d)
	for _, l := range teamLines(e, s) {
		e.printf("  %s\n", l)
	}
	return nil
}

func printStatus(e *Env, d *report.Data) {
	l := report.L(d.Language)
	t := d.Totals
	e.printf("%s · %d/%d %s (%.0f%%) · %s %d · %s %d · %s %d · %s %d\n", d.Project, t.Done, t.Tasks-t.Dropped, l["done"],
		t.Percent, l["doing"], t.Doing+t.Review, l["todo"], t.Todo, l["blocked"], t.Blocked, l["overdue"], t.Overdue)
	printProjectBoard(e, d)
}

// printProjectBoard prints a project's milestones, the work in flight and its sessions.
func printProjectBoard(e *Env, d *report.Data) {
	l := report.L(d.Language)
	for _, m := range d.Milestones {
		extra := ""
		if m.Due != "" {
			extra = " · " + l["due"] + " " + m.Due
		}
		if m.Overdue {
			extra += fmt.Sprintf(" ⚠%+dd", m.SlipDays)
		}
		e.printf("%-4s %s %3.0f%% %d/%d %-6s %s%s\n", m.ID, report.Bar(m.Percent, 10), m.Percent, m.Done, m.Total, l.S(m.Status), oneLine(m.Title, 40), extra)
	}
	for _, r := range d.Tasks {
		if r.Status == store.TaskDoing || r.Status == store.TaskReview || r.Status == store.TaskBlocked || r.Overdue {
			e.printf("  %s %s %s", l.S(r.Status), r.ID, oneLine(r.Title, 50))
			if r.Owner != "" {
				e.printf(" @%s", r.Owner)
			}
			if r.Due != "" {
				e.printf(" · %s", short(r.Due))
			}
			if r.Overdue {
				e.printf(" ⚠+%dd", r.SlipDays)
			}
			if len(r.WaitingOn) > 0 {
				e.printf(" · %s %s", l["waiting"], strings.Join(r.WaitingOn, ","))
			}
			e.printf("\n")
		}
	}
	for _, x := range d.Sessions {
		e.printf("  session %s @%s %s%s · %s\n", x.ID, x.Owner, x.Actor, onBranch(x.Branch), oneLine(x.Intent, 50))
	}
}

func statusAll(e *Env) error {
	reg := store.Registry()
	var all []*report.Data
	for _, r := range reg {
		s, err := store.OpenRoot(r.Root, store.DetectIdentity(r.Root, e.Args.Str("agent")))
		if err != nil {
			continue
		}
		d, err := report.Compute(s, report.Filter{})
		if err != nil {
			continue
		}
		all = append(all, d)
		if !e.Args.Bool("json") {
			t := d.Totals
			e.printf("%-20s %s %3.0f%% %d/%d · doing %d · blocked %d · overdue %d · %s\n", oneLine(d.Project, 20),
				report.Bar(t.Percent, 10), t.Percent, t.Done, t.Tasks-t.Dropped, t.Doing+t.Review, t.Blocked, t.Overdue, r.Root)
		}
	}
	if e.Args.Bool("json") {
		return e.jsonOut(all)
	}
	if len(all) == 0 {
		e.printf("no registered projects\n")
	}
	return nil
}

// cmdContext prints the smallest useful context for an agent to start/resume.
func cmdContext(e *Env) error {
	if root, w, err := e.workspaceScope(); err == nil {
		return wsContext(e, root, w)
	}
	s, err := e.open()
	if err != nil {
		return err
	}
	if _, me := teamOf(s); me != "" && me != "lead" && !e.Args.Bool("json") {
		return memberContext(e, s)
	}
	d, err := report.Compute(s, report.Filter{})
	if err != nil {
		return err
	}
	cur := s.CurrentSession()
	next := nextTask(s)
	if e.Args.Bool("json") {
		var task *store.Task
		if x, err := s.Session(cur); err == nil && len(x.Tasks) > 0 {
			task, _ = s.Task(x.Tasks[0])
		}
		return e.jsonOut(map[string]any{"project": s.Project.Name, "who": s.Who, "current_session": cur,
			"handoff": handoffSummary(s), "sessions": d.Sessions, "current_task": task, "next_task": next, "totals": d.Totals})
	}
	t := d.Totals
	e.printf("%s · %s · %s", s.Project.Name, store.Now().Format("2006-01-02 15:04"), s.Who.Name)
	if s.Who.Branch != "" {
		e.printf(" (%s)", s.Who.Branch)
	}
	e.printf(" · %s · %d/%d %s\n", s.Who.Actor(), t.Done, t.Tasks-t.Dropped, e.t("done", "完成"))
	e.printf("%s", updateNotice(e, s))
	if h := handoffSummary(s); h != "" {
		e.printf("handoff: %s\n", h)
	}
	shown := map[string]bool{}
	for _, x := range d.Sessions {
		mark := " "
		if x.ID == cur {
			mark = "*"
		}
		e.printf("%ssession %s @%s %s%s since %s · %s\n", mark, x.ID, x.Owner, x.Actor, onBranch(x.Branch), short(x.Since), oneLine(x.Intent, 80))
		if x.Last != "" {
			e.printf("   last: %s\n", oneLine(x.Last, 160))
		}
		if len(x.Next) > 0 {
			e.printf("   next: %s\n", oneLine(strings.Join(x.Next, "; "), 160))
		}
		for _, id := range x.Tasks {
			if shown[id] {
				continue
			}
			shown[id] = true
			if tk, err := s.Task(id); err == nil {
				printTaskBrief(e, tk)
			}
		}
		if x.ID == cur {
			budgetNotes(e, s, x.Tasks)
		}
	}
	if x, err := s.Session(cur); err == nil {
		shared := loadSharedClaims(s)
		for _, id := range x.Tasks {
			if t, err := s.Task(id); err == nil {
				if c := activeClaim(s, t, shared); c != nil && c.Session != cur && !mineClaim(s, c) {
					e.printf("⚠ %s %s %s\n", t.ID, e.t("was taken over by", "已被接手："), claimDesc(c))
				}
			}
		}
	}
	for _, c := range elsewhere(s) {
		e.printf("%s %s · %s\n", e.t("elsewhere:", "其他工作区："), c.Task, claimDesc(&c))
	}
	if cur == "" && len(d.Sessions) > 0 {
		e.printf("%s\n", e.t("no current session in this checkout; resume one with `wd2law session resume <id>` or start a new one",
			"当前工作目录没有进行中的 session；用 `wd2law session resume <id>` 接续，或开始新的 session"))
	}
	for _, r := range d.Tasks {
		if (r.Status == store.TaskDoing || r.Status == store.TaskReview || r.Status == store.TaskBlocked) && !shown[r.ID] {
			e.printf("%s %s %s @%s\n", r.Status, r.ID, oneLine(r.Title, 60), r.Owner)
		}
	}
	if lt, me := teamOf(s); me == "lead" {
		printBoard(e, s, lt)
	} else if et, em := envTeam(); et != "" && em != "" && me == "" {
		e.printf("%s `wd2law team join %s %s`\n", e.t("launched as a team member: join first with", "作为团队成员启动：先加入"), et, em)
	}
	if cs := untrackedCommits(s); len(cs) > 0 {
		e.printf("⚠ %d %s: %s\n", len(cs), e.t("commit(s) belong to no task (`wd2law task adopt --untracked --ms M \"title\"`)",
			"个提交不属于任何任务（`wd2law task adopt --untracked --ms M \"标题\"`）"), oneLine(cs[0].Hash+" "+cs[0].Subject, 60))
	}
	if next != nil {
		e.printf("next todo: %s %s", next.ID, oneLine(next.Title, 60))
		if next.Due != "" {
			e.printf(" · due %s", next.Due)
		}
		e.printf("\n")
	} else if len(d.Sessions) == 0 && t.Tasks > 0 && t.Done+t.Dropped == t.Tasks {
		e.printf("%s\n", e.t("all tasks done.", "所有任务已完成。"))
	} else if t.Tasks == 0 {
		e.printf("%s\n", e.t("no tasks yet: `wd2law ms add` / `wd2law task add`", "还没有任务：`wd2law ms add` / `wd2law task add`"))
	}
	return nil
}

func printTaskBrief(e *Env, t *store.Task) {
	e.printf("   task %s [%s] %s", t.ID, t.Status, t.Title)
	if t.Due != "" {
		e.printf(" · due %s", t.Due)
	}
	e.printf("\n")
	if acc := section(t.Body, "Acceptance", "验收标准"); acc != "" {
		e.printf("   accept: %s\n", oneLine(acc, 240))
	}
}

// section returns the text under a "## <name>" heading.
func section(body string, names ...string) string {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		h := strings.TrimSpace(strings.TrimLeft(l, "#"))
		if !strings.HasPrefix(l, "#") || !store.Contains(names, h) {
			continue
		}
		var out []string
		for _, x := range lines[i+1:] {
			if strings.HasPrefix(x, "#") {
				break
			}
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
		return strings.Join(out, " ")
	}
	return ""
}

func handoffSummary(s *store.Store) string {
	b, err := os.ReadFile(s.Path("handoff.md"))
	if err != nil {
		return ""
	}
	h := &struct {
		At   string `yaml:"created_at"`
		By   string `yaml:"created_by"`
		Br   string `yaml:"branch"`
		Note string `yaml:"note"`
	}{}
	if _, err := store.ParseDoc(b, h); err != nil {
		return ""
	}
	out := fmt.Sprintf("%s by %s%s", short(h.At), h.By, onBranch(h.Br))
	if h.Note != "" {
		out += " · " + oneLine(h.Note, 200)
	}
	return out
}

// onBranch renders " [branch]", or nothing.
func onBranch(b string) string {
	if b == "" {
		return ""
	}
	return " [" + b + "]"
}
