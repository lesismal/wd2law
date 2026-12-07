package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("security", "[--ms M] [--no-secrets] [--no-deps] [--dry-run] [--json]   scan for leaked secrets (S01–S10) and vulnerable dependencies (V01); writes a report, logs events, adds a fix task per new finding", cmdSecurity)
}

// secFinding is one security problem. Rule ids and fields are part of the output contract.
type secFinding struct {
	ID       string `json:"id"`                // rule id: S01–S10, V01
	Rule     string `json:"rule"`              // short rule name
	File     string `json:"file,omitempty"`    // path relative to the project root (secrets)
	Line     int    `json:"line,omitempty"`    // 1-based line (secrets)
	Scanner  string `json:"scanner,omitempty"` // dependency scanner name (V01)
	Advisory string `json:"advisory,omitempty"`
	Preview  string `json:"preview"`         // redacted; never the secret itself
	FP       string `json:"fingerprint"`     // stable across line moves; links the finding to its task
	Task     string `json:"task,omitempty"`  // fix task id
	State    string `json:"state,omitempty"` // new | open | accepted | regressed
}

// scannerRun is what one dependency scanner did.
type scannerRun struct {
	Name     string `json:"name"`
	Command  string `json:"command"`
	Status   string `json:"status"` // ok | findings | skipped | error
	Note     string `json:"note,omitempty"`
	Findings int    `json:"findings"`
}

type secReport struct {
	At       string       `json:"at"`
	Files    int          `json:"files_scanned"`
	Findings []secFinding `json:"findings"`
	Scanners []scannerRun `json:"scanners"`
	Resolved []string     `json:"resolved,omitempty"` // open fix tasks whose finding is gone
	Report   string       `json:"report,omitempty"`
}

type secretRule struct {
	id, name string
	re       *regexp.Regexp
	group    int     // submatch holding the secret value (0 = whole match)
	check    bool    // apply the placeholder filter
	minEnt   float64 // and require at least this Shannon entropy
}

// secretRules are the built-in secret patterns; ids are stable, new rules get new ids.
var secretRules = []secretRule{
	{"S01", "private-key", regexp.MustCompile(`-----BEGIN (?:RSA |EC |DSA |OPENSSH |ENCRYPTED |PGP )?PRIVATE KEY(?: BLOCK)?-----`), 0, false, 0},
	{"S02", "aws-access-key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`), 0, false, 0},
	{"S03", "github-token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{60,})\b`), 0, false, 0},
	{"S04", "slack-token", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), 0, false, 0},
	{"S05", "ai-api-key", regexp.MustCompile(`\bsk-(?:ant-|proj-)?[A-Za-z0-9_-]{32,}`), 0, false, 0},
	{"S06", "google-api-key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`), 0, false, 0},
	{"S07", "stripe-live-key", regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{20,}\b`), 0, false, 0},
	{"S08", "jwt", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), 0, false, 0},
	{"S09", "secret-assignment", regexp.MustCompile(`(?i)[a-z0-9_.-]*(?:password|passwd|secret|api[_-]?key|access[_-]?key|auth[_-]?token|token)[a-z0-9_.-]*["']?\s*[:=]\s*["']([^"'\s]{8,})["']`), 1, true, 3.0},
	{"S09", "secret-assignment", regexp.MustCompile(`^\s*(?:export\s+)?[A-Z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|API_KEY|ACCESS_KEY)[A-Z0-9_]*\s*=\s*([^\s"'#]{12,})\s*$`), 1, true, 3.0},
	{"S10", "url-credentials", regexp.MustCompile(`\b[a-z][a-z0-9+.-]{1,20}://[^\s/:@"'<>]{1,64}:([^\s/@"'<>]{3,128})@[^\s/"'<>]+`), 1, true, 0},
}

var placeholderRe = regexp.MustCompile(`(?i)example|sample|dummy|placeholder|changeme|change_me|your[_-]|redacted|xxxx|\*\*\*|\$\{|\$\(|\{\{|%s|%v|<[^>]*>|^\$[a-z_]|^(password|passwd|pass|secret|token)$`)

// plausibleSecret filters placeholders and low-entropy values out of the generic rules.
func plausibleSecret(v string, minEnt float64) bool {
	return !placeholderRe.MatchString(v) && entropy(v) >= minEnt
}

func entropy(s string) float64 {
	if s == "" {
		return 0
	}
	n := map[rune]int{}
	for _, r := range s {
		n[r]++
	}
	var h float64
	l := float64(len([]rune(s)))
	for _, c := range n {
		p := float64(c) / l
		h -= p * math.Log2(p)
	}
	return h
}

func redact(v string) string {
	r := []rune(v)
	if len(r) <= 8 {
		return strings.Repeat("*", len(r))
	}
	return string(r[:4]) + "…" + fmt.Sprintf("(%d chars)", len(r))
}

func fingerprint(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:6])
}

// allowMarker on a line suppresses secret findings on it.
const allowMarker = "wd2law:allow"

const maxScanSize = 2 << 20

// scanFiles lists the files to scan: tracked and untracked-but-not-ignored in git, else a walk.
func scanFiles(root string) []string {
	cmd := exec.Command("git", "ls-files", "-z", "-co", "--exclude-standard")
	cmd.Dir = root
	if b, err := cmd.Output(); err == nil {
		var out []string
		for _, p := range strings.Split(string(b), "\x00") {
			if p != "" && !skipPath(p) {
				out = append(out, p)
			}
		}
		return out
	}
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor":
				return filepath.SkipDir
			}
			if rel == ".wd2law/local" || rel == ".wd2law/reports" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && !skipPath(rel) {
			out = append(out, rel)
		}
		return nil
	})
	return out
}

func skipPath(rel string) bool {
	rel = filepath.ToSlash(rel)
	return strings.HasPrefix(rel, ".wd2law/local/") || strings.HasPrefix(rel, ".wd2law/reports/")
}

// scanSecrets runs the secret rules over the project's files.
func scanSecrets(root string) ([]secFinding, int) {
	var out []secFinding
	files := scanFiles(root)
	n := 0
	for _, rel := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxScanSize {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil || bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
			continue
		}
		n++
		seen := map[string]bool{}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 64*1024), maxScanSize)
		for ln := 1; sc.Scan(); ln++ {
			line := sc.Text()
			if strings.Contains(line, allowMarker) {
				continue
			}
			for _, r := range secretRules {
				for _, m := range r.re.FindAllStringSubmatch(line, -1) {
					v := m[r.group]
					if r.check && !plausibleSecret(v, r.minEnt) {
						continue
					}
					fp := fingerprint(r.id, rel, v)
					if seen[fp] {
						continue
					}
					seen[fp] = true
					preview := redact(v)
					if r.id == "S01" {
						preview = v
					}
					out = append(out, secFinding{ID: r.id, Rule: r.name, File: rel, Line: ln, Preview: preview, FP: fp})
				}
			}
		}
	}
	return out, n
}

// depScanner is a dependency vulnerability scanner found for the project.
type depScanner struct{ name, cmd string }

// depScanners picks scanners: conventions.security (a command, or "off"), else by project files.
func depScanners(s *store.Store) []depScanner {
	if c := strings.TrimSpace(s.Project.Conventions["security"]); c != "" {
		if l := strings.ToLower(c); l == "off" || l == "none" || l == "false" {
			return nil
		}
		return []depScanner{{"custom", c}}
	}
	has := func(f string) bool { _, err := os.Stat(filepath.Join(s.Root, f)); return err == nil }
	var out []depScanner
	if has("go.mod") {
		out = append(out, depScanner{"govulncheck", "govulncheck ./..."})
	}
	switch {
	case has("pnpm-lock.yaml"):
		out = append(out, depScanner{"pnpm-audit", "pnpm audit"})
	case has("yarn.lock"):
		out = append(out, depScanner{"yarn-audit", "yarn audit"})
	case has("package-lock.json") || has("package.json"):
		out = append(out, depScanner{"npm-audit", "npm audit"})
	}
	if has("requirements.txt") || has("pyproject.toml") || has("Pipfile.lock") {
		out = append(out, depScanner{"pip-audit", "pip-audit"})
	}
	if has("Cargo.lock") {
		out = append(out, depScanner{"cargo-audit", "cargo audit"})
	}
	if has("Gemfile.lock") {
		out = append(out, depScanner{"bundle-audit", "bundle-audit check"})
	}
	return out
}

var advisoryRe = regexp.MustCompile(`\b(GO-\d{4}-\d{4,}|GHSA(?:-[23456789cfghjmpqrvwx]{4}){3}|CVE-\d{4}-\d{4,}|RUSTSEC-\d{4}-\d{4}|PYSEC-\d{4}-\d+)\b`)

// runScanner runs one scanner; a non-zero exit with advisory ids yields one V01 per advisory.
func runScanner(s *store.Store, d depScanner) (scannerRun, []secFinding) {
	run := scannerRun{Name: d.name, Command: d.cmd}
	if d.name != "custom" {
		if _, err := exec.LookPath(strings.Fields(d.cmd)[0]); err != nil {
			run.Status, run.Note = "skipped", "not installed"
			return run, nil
		}
	}
	timeout := 10 * time.Minute
	if v := s.Project.Conventions["verify_timeout"]; v != "" {
		if t, err := time.ParseDuration(v); err == nil && t > 0 {
			timeout = t
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", d.cmd)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", d.cmd)
	}
	cmd.Dir = s.Root
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	if err == nil {
		run.Status = "ok"
		return run, nil
	}
	var xe *exec.ExitError
	if ctx.Err() == context.DeadlineExceeded {
		run.Status, run.Note = "error", fmt.Sprintf("timed out after %s (conventions.verify_timeout)", timeout)
		return run, nil
	}
	if errors.As(err, &xe) && xe.ExitCode() == 127 {
		run.Status, run.Note = "skipped", "not installed"
		return run, nil
	}
	var out []secFinding
	seen := map[string]bool{}
	for _, line := range strings.Split(buf.String(), "\n") {
		id := advisoryRe.FindString(line)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, secFinding{ID: "V01", Rule: "vulnerable-dependency", Scanner: d.name, Advisory: id, Preview: oneLine(line, 100), FP: fingerprint("V01", d.name, id)})
	}
	if len(out) == 0 {
		run.Status, run.Note = "error", oneLine(tailLines(buf.String(), 3), 200)
		return run, nil
	}
	run.Status, run.Findings = "findings", len(out)
	return run, out
}

const secRefPrefix = "sec:"

// securityMilestone picks where fix tasks go: --ms, conventions.security_ms, the first
// active milestone, the first planned one; with none, a "Security" milestone is created.
func securityMilestone(e *Env, s *store.Store, dry bool) (string, error) {
	if m := strings.ToUpper(e.Args.Str("ms")); m != "" {
		if _, err := s.Milestone(m); err != nil {
			return "", err
		}
		return m, nil
	}
	if m := strings.ToUpper(strings.TrimSpace(s.Project.Conventions["security_ms"])); m != "" {
		if _, err := s.Milestone(m); err == nil {
			return m, nil
		}
	}
	ms, err := s.Milestones()
	if err != nil {
		return "", err
	}
	for _, want := range []string{store.MsActive, store.MsPlanned} {
		for _, m := range ms {
			if m.Status == want {
				return m.ID, nil
			}
		}
	}
	if dry {
		return "", nil
	}
	m := &store.Milestone{Meta: s.NewMeta(s.NextMilestoneID(), e.t("Security", "安全"), store.MsPlanned)}
	m.Order = store.MsNum(m.ID)
	m.Owner = s.MemberID()
	if err := s.SaveMilestone(m); err != nil {
		return "", err
	}
	_ = s.Emit("ms.add", m.ID, "", m.Status, m.Title)
	return m.ID, nil
}

func (f secFinding) where() string {
	if f.File != "" {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.Scanner + " " + f.Advisory
}

func secTaskTitle(e *Env, f secFinding) string {
	if f.ID == "V01" {
		return e.t(fmt.Sprintf("Security: fix %s (%s)", f.Advisory, f.Scanner), fmt.Sprintf("安全：修复 %s（%s）", f.Advisory, f.Scanner))
	}
	return e.t(fmt.Sprintf("Security: remove %s from %s", f.Rule, f.File), fmt.Sprintf("安全：移除 %s 中的 %s", f.File, f.Rule))
}

func secTaskBody(e *Env, f secFinding) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s · %s · `%s`\n\n", f.ID, f.Rule, f.where(), f.Preview)
	if f.ID == "V01" {
		b.WriteString(acceptBody([]string{
			e.t("upgrade or replace the affected dependency", "升级或替换受影响的依赖"),
			e.t("`wd2law security` no longer reports "+f.Advisory, "`wd2law security` 不再报告 "+f.Advisory),
		}))
	} else {
		b.WriteString(acceptBody([]string{
			e.t("the credential is revoked or rotated (it is in git history)", "该凭据已吊销或轮换（它已进入 git 历史）"),
			e.t("the value is removed from the file and read from the environment or a secret store", "文件中已移除该值，改从环境变量或密钥管理读取"),
			e.t("`wd2law security` no longer reports it (a false positive: add `wd2law:allow` on the line)", "`wd2law security` 不再报告（误报：在该行加 `wd2law:allow`）"),
		}))
	}
	return b.String()
}

func cmdSecurity(e *Env) error {
	s, err := e.open()
	if err != nil {
		return err
	}
	a := e.Args
	dry := a.Bool("dry-run")
	rep := secReport{At: store.NowStr(), Findings: []secFinding{}, Scanners: []scannerRun{}}
	if !a.Bool("no-secrets") {
		rep.Findings, rep.Files = scanSecrets(s.Root)
	}
	if !a.Bool("no-deps") {
		for _, d := range depScanners(s) {
			run, got := runScanner(s, d)
			rep.Scanners = append(rep.Scanners, run)
			rep.Findings = append(rep.Findings, got...)
		}
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		x, y := rep.Findings[i], rep.Findings[j]
		if x.ID != y.ID {
			return x.ID < y.ID
		}
		return x.where() < y.where()
	})

	// link findings to fix tasks by their sec:<fingerprint> ref
	tasks, _ := s.Tasks("")
	byFP := map[string][]*store.Task{}
	for _, t := range tasks {
		for _, r := range t.Refs {
			if strings.HasPrefix(r, secRefPrefix) {
				byFP[strings.TrimPrefix(r, secRefPrefix)] = append(byFP[strings.TrimPrefix(r, secRefPrefix)], t)
			}
		}
	}
	found := map[string]bool{}
	msID := ""
	created := 0
	for i := range rep.Findings {
		f := &rep.Findings[i]
		found[f.FP] = true
		state, task := "new", ""
		for _, t := range byFP[f.FP] {
			switch t.Status {
			case store.TaskDone:
				if state == "new" {
					state, task = "regressed", t.ID
				}
			case store.TaskDropped:
				if state == "new" || state == "regressed" {
					state, task = "accepted", t.ID
				}
			default:
				state, task = "open", t.ID
			}
		}
		f.State, f.Task = state, task
		if state != "new" && state != "regressed" {
			continue
		}
		if dry {
			f.Task = ""
			continue
		}
		if msID == "" {
			if msID, err = securityMilestone(e, s, false); err != nil {
				return err
			}
		}
		t := &store.Task{Meta: s.NewMeta(s.NextTaskID(msID), secTaskTitle(e, *f), store.TaskTodo), Milestone: msID}
		t.Refs = []string{secRefPrefix + f.FP}
		t.Body = secTaskBody(e, *f)
		if err := s.SaveTask(t); err != nil {
			return err
		}
		_ = s.Emit("task.add", t.ID, "", t.Status, t.Title)
		_ = s.EmitMeta("security.finding", t.ID, "", state, f.ID+" "+f.Rule+" "+f.where(),
			map[string]string{"rule": f.ID, "fingerprint": f.FP})
		f.Task = t.ID
		created++
	}
	for fp, ts := range byFP {
		if found[fp] {
			continue
		}
		for _, t := range ts {
			if t.Status != store.TaskDone && t.Status != store.TaskDropped {
				rep.Resolved = append(rep.Resolved, t.ID)
			}
		}
	}
	sort.Slice(rep.Resolved, func(i, j int) bool { return store.TaskLess(rep.Resolved[i], rep.Resolved[j]) })

	failing := 0
	for _, f := range rep.Findings {
		if f.State != "accepted" {
			failing++
		}
	}
	scanErrs := 0
	for _, r := range rep.Scanners {
		if r.Status == "error" {
			scanErrs++
		}
	}
	if !dry {
		rep.Report = filepath.ToSlash(filepath.Join(".wd2law", "reports", "security", "latest.md"))
		if err := writeSecReport(s, rep); err != nil {
			return err
		}
		_ = s.EmitMeta("security.scan", "", "", "", fmt.Sprintf("%d findings, %d new tasks", len(rep.Findings), created), map[string]string{
			"findings": fmt.Sprint(len(rep.Findings)), "new": fmt.Sprint(created), "files": fmt.Sprint(rep.Files), "scanners": scannerSummary(rep.Scanners),
		})
		if created > 0 {
			writeOverview(s)
		}
	}

	if a.Bool("json") {
		if err := e.jsonOut(rep); err != nil {
			return err
		}
	} else {
		printSecReport(e, rep)
	}
	switch {
	case failing > 0:
		return fmt.Errorf("security: %d finding(s) need attention", failing)
	case scanErrs > 0:
		return fmt.Errorf("security: %d scanner(s) failed", scanErrs)
	}
	return nil
}

func scannerSummary(rs []scannerRun) string {
	var p []string
	for _, r := range rs {
		p = append(p, r.Name+"="+r.Status)
	}
	return strings.Join(p, ",")
}

func secLine(f secFinding) string {
	l := fmt.Sprintf("%s %-22s %s  %s", f.ID, f.Rule, f.where(), f.Preview)
	if f.ID == "V01" {
		l = fmt.Sprintf("%s %-22s %s", f.ID, f.Rule, f.where())
	}
	if f.Task != "" {
		l += fmt.Sprintf("  → %s (%s)", f.Task, f.State)
	} else if f.State != "" {
		l += fmt.Sprintf("  (%s)", f.State)
	}
	return l
}

func printSecReport(e *Env, r secReport) {
	e.printf("%s\n", e.t(fmt.Sprintf("security: %d files scanned, %d findings", r.Files, len(r.Findings)),
		fmt.Sprintf("安全扫描：扫描 %d 个文件，发现 %d 个问题", r.Files, len(r.Findings))))
	for _, sc := range r.Scanners {
		l := fmt.Sprintf("  %s: %s", sc.Name, sc.Status)
		if sc.Note != "" {
			l += " (" + sc.Note + ")"
		}
		e.printf("%s\n", l)
	}
	for _, f := range r.Findings {
		e.printf("  %s\n", secLine(f))
	}
	if len(r.Resolved) > 0 {
		e.printf("%s %s\n", e.t("no longer found, verify and finish:", "已不再出现，确认后完成："), strings.Join(r.Resolved, " "))
	}
	if r.Report != "" {
		e.printf("%s %s\n", e.t("report:", "报告："), r.Report)
	}
}

// writeSecReport writes latest.md and latest.json under the git-ignored reports/security/.
func writeSecReport(s *store.Store, r secReport) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Security scan / 安全扫描 — %s\n\n", r.At)
	fmt.Fprintf(&b, "Files scanned / 扫描文件: %d · Findings / 发现: %d\n\n", r.Files, len(r.Findings))
	if len(r.Scanners) > 0 {
		b.WriteString("## Scanners / 扫描器\n\n| scanner | command | status | note |\n|---|---|---|---|\n")
		for _, sc := range r.Scanners {
			fmt.Fprintf(&b, "| %s | `%s` | %s | %s |\n", sc.Name, sc.Command, sc.Status, strings.ReplaceAll(sc.Note, "|", "\\|"))
		}
		b.WriteString("\n")
	}
	b.WriteString("## Findings / 发现\n\n")
	if len(r.Findings) == 0 {
		b.WriteString("None / 无\n")
	} else {
		b.WriteString("| rule | where | preview | task | state |\n|---|---|---|---|---|\n")
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "| %s %s | %s | `%s` | %s | %s |\n", f.ID, f.Rule, f.where(), strings.ReplaceAll(f.Preview, "|", "\\|"), f.Task, f.State)
		}
	}
	if len(r.Resolved) > 0 {
		fmt.Fprintf(&b, "\nNo longer found / 已不再出现: %s\n", strings.Join(r.Resolved, ", "))
	}
	dir := s.Path("reports", "security")
	if err := store.WriteFile(filepath.Join(dir, "latest.md"), []byte(b.String())); err != nil {
		return err
	}
	j, _ := json.MarshalIndent(r, "", "  ")
	return store.WriteFile(filepath.Join(dir, "latest.json"), append(j, '\n'))
}
