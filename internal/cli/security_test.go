package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesismal/wd2law/internal/store"
)

// fake secrets are built by concatenation so this file never matches the rules itself.
var (
	fakeAWS = "AKIA" + strings.Repeat("Q", 15) + "Z"
	fakePW  = "Zx9#kLp2" + "Wq7!vB"
	fakeURL = "postgres://admin" + ":s3cr3tPw9" + "@db.local/app"
)

func (h *harness) write(rel, body string) {
	h.t.Helper()
	p := filepath.Join(h.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) secJSON(at string, args ...string) (secReport, int) {
	h.t.Helper()
	h.t.Setenv("WD2LAW_NOW", at+":00+08:00")
	var out, errb strings.Builder
	code := Main(append([]string{"security", "--json", "-C", h.root}, args...), &out, &errb)
	var r secReport
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		h.t.Fatalf("security json: %v: %s%s", err, out.String(), errb.String())
	}
	return r, code
}

func TestSecurityScan(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "security=off")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.run("2026-12-01T09:01", "ms", "set", "M0", "--status", "active")

	// clean project: exit 0, report written
	if r, code := h.secJSON("2026-12-01T10:00"); code != 0 || len(r.Findings) != 0 || r.Files == 0 {
		t.Fatalf("clean: code %d %+v", code, r)
	}
	if _, err := os.Stat(filepath.Join(h.root, ".wd2law", "reports", "security", "latest.md")); err != nil {
		t.Fatal(err)
	}

	h.write("config/dev.env", "AWS_KEY="+fakeAWS+"\n"+`password = "`+fakePW+`"`+"\n"+`ok = "hunter2"`+"\n"+
		`placeholder: "your_api_key_here"`+"\n"+`token = "`+fakePW+`x" # wd2law:allow`+"\n")
	h.write(".wd2law/handoff-note.md", "db "+fakeURL+"\n")
	h.write(".wd2law/local/ignored.txt", "AWS_KEY="+fakeAWS+"\n")

	r, code := h.secJSON("2026-12-01T10:01")
	if code == 0 {
		t.Fatal("findings must exit non-zero")
	}
	got := map[string]secFinding{}
	for _, f := range r.Findings {
		got[f.ID] = f
		if strings.Contains(f.Preview, fakeAWS) || strings.Contains(f.Preview, fakePW) {
			t.Fatalf("secret not redacted: %+v", f)
		}
		if f.State != "new" || f.Task == "" {
			t.Fatalf("expected new finding with a task: %+v", f)
		}
	}
	if len(r.Findings) != 3 || got["S02"].File != "config/dev.env" || got["S09"].Line != 2 || got["S10"].File != ".wd2law/handoff-note.md" {
		t.Fatalf("findings: %+v", r.Findings)
	}
	s := h.store()
	tk, err := s.Task(got["S02"].Task)
	if err != nil || tk.Milestone != "M0" || !store.Contains(tk.Refs, "sec:"+got["S02"].FP) || !strings.Contains(tk.Body, "## Acceptance") {
		t.Fatalf("task: %+v %v", tk, err)
	}
	if out := h.run("2026-12-01T10:02", "log", "--kind", "security.finding"); strings.Count(out, "security.finding") != 3 {
		t.Fatalf("events: %s", out)
	}
	md, _ := os.ReadFile(filepath.Join(h.root, ".wd2law", "reports", "security", "latest.md"))
	if strings.Contains(string(md), fakeAWS) || !strings.Contains(string(md), "S02 aws-access-key") {
		t.Fatalf("report: %s", md)
	}

	// rerun: same findings, no new tasks; a moved line keeps its fingerprint
	h.write("config/dev.env", "\n\nAWS_KEY="+fakeAWS+"\n"+`password = "`+fakePW+`"`+"\n")
	r, _ = h.secJSON("2026-12-01T10:03")
	all, _ := h.store().Tasks("")
	if len(all) != 3 {
		t.Fatalf("rerun created tasks: %d", len(all))
	}
	for _, f := range r.Findings {
		if f.State != "open" {
			t.Fatalf("rerun state: %+v", f)
		}
	}

	// accept one (dropped), fix one (removed), finish one while still present (regressed)
	h.run("2026-12-01T10:04", "task", "set", got["S10"].Task, "--status", "dropped")
	h.write("config/dev.env", "AWS_KEY=${AWS_KEY}\n"+`password = "`+fakePW+`"`+"\n")
	h.run("2026-12-01T10:05", "task", "set", got["S09"].Task, "--status", "done")
	r, code = h.secJSON("2026-12-01T10:06")
	states := map[string]secFinding{}
	for _, f := range r.Findings {
		states[f.ID] = f
	}
	if states["S10"].State != "accepted" || states["S09"].State != "regressed" || states["S09"].Task == got["S09"].Task || code == 0 {
		t.Fatalf("states: %+v code %d", r.Findings, code)
	}
	if len(r.Resolved) != 1 || r.Resolved[0] != got["S02"].Task {
		t.Fatalf("resolved: %+v", r.Resolved)
	}

	// dry-run writes nothing
	before, _ := h.store().Tasks("")
	h.write("other.txt", "k = "+`"`+fakePW+`yy"`+"\n")
	if r, _ := h.secJSON("2026-12-01T10:07", "--dry-run"); r.Report != "" {
		t.Fatalf("dry-run wrote a report: %+v", r)
	}
	if after, _ := h.store().Tasks(""); len(after) != len(before) {
		t.Fatal("dry-run created tasks")
	}
}

func TestSecurityDeps(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "zh", "--conv",
		"security="+shellLine("echo 'Vulnerability #1: GO-2024-2687'; echo 'More info: https://pkg.go.dev/vuln/GO-2024-2687'; exit 3",
			"echo Vulnerability #1: GO-2024-2687& echo More info: https://pkg.go.dev/vuln/GO-2024-2687& exit /b 3"))
	r, code := h.secJSON("2026-12-01T10:00", "--no-secrets")
	if code == 0 || len(r.Findings) != 1 || r.Findings[0].Advisory != "GO-2024-2687" || r.Scanners[0].Status != "findings" {
		t.Fatalf("deps: code %d %+v", code, r)
	}
	tk, err := h.store().Task(r.Findings[0].Task)
	if err != nil || !strings.HasPrefix(tk.Title, "安全：修复 GO-2024-2687") {
		t.Fatalf("task: %+v %v", tk, err)
	}
	ms, _ := h.store().Milestones()
	if len(ms) != 1 || ms[0].Title != "安全" {
		t.Fatalf("milestone: %+v", ms)
	}

	// a failing scanner without advisories is an error, not a finding
	h2 := newHarness(t)
	h2.run("2026-12-01T09:00", "init", "--lang", "en", "--conv", "security="+shellLine("echo network down; exit 1", "echo network down& exit /b 1"))
	r, code = h2.secJSON("2026-12-01T10:00", "--no-secrets")
	if code == 0 || len(r.Findings) != 0 || r.Scanners[0].Status != "error" || !strings.Contains(r.Scanners[0].Note, "network down") {
		t.Fatalf("scanner error: code %d %+v", code, r)
	}
}
