package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lesismal/wd2law/internal/report"
)

// --period turns "last week" / "last month" into a window, so cron jobs need
// no dates.
func TestReportPeriod(t *testing.T) {
	t.Setenv("WD2LAW_NOW", "2026-12-09T10:00:00+08:00") // a Wednesday
	a := Args{flags: map[string][]string{"period": {"weekly"}}}
	since, until, err := reportWindow(a)
	if err != nil || since != "2026-11-30" || until != "2026-12-06" {
		t.Fatalf("weekly: %s..%s %v", since, until, err)
	}
	a = Args{flags: map[string][]string{"period": {"monthly"}}}
	since, until, err = reportWindow(a)
	if err != nil || since != "2026-11-01" || until != "2026-11-30" {
		t.Fatalf("monthly: %s..%s %v", since, until, err)
	}
	a = Args{flags: map[string][]string{"period": {"weekly"}, "since": {"2026-12-01"}}}
	if _, _, err := reportWindow(a); err == nil {
		t.Fatal("--period with --since should be refused")
	}
	a = Args{flags: map[string][]string{"period": {"daily"}}}
	if _, _, err := reportWindow(a); err == nil {
		t.Fatal("unknown period should be refused")
	}
}

// --compare puts the period next to the one before it, in the JSON and in the
// text the command prints.
func TestReportCompare(t *testing.T) {
	h := newHarness(t)
	h.run("2026-10-05T09:00", "init", "--lang", "en", "--agents", "claude")
	h.run("2026-10-05T09:01", "ms", "add", "Core")
	h.run("2026-10-05T09:02", "task", "add", "M0", "October work")
	h.run("2026-10-06T09:03", "task", "set", "M0-T01", "--status", "done")
	h.run("2026-11-10T09:04", "task", "add", "M0", "November work")
	h.run("2026-11-11T09:05", "task", "set", "M0-T02", "--status", "done")

	out := h.run("2026-11-30T10:00", "report", "--since", "2026-11-01", "--until", "2026-11-30",
		"--compare", "--format", "json", "--out", filepath.Join(h.root, "out"))
	if !strings.Contains(out, "vs 2026-10-02 → 2026-10-31") {
		t.Fatalf("comparison line: %s", out)
	}
	b, err := os.ReadFile(filepath.Join(h.root, "out", "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d report.Data
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if d.Compare == nil {
		t.Fatal("no compare in the JSON")
	}
	if c := d.Compare; c.Current.Done != 1 || c.Previous.Done != 1 || c.Current.Since != "2026-11-01" || c.Previous.Until != "2026-10-31" {
		t.Fatalf("compare: %+v", c)
	}
	// the deck and the markdown carry it too
	h.run("2026-11-30T10:01", "report", "--since", "2026-11-01", "--until", "2026-11-30",
		"--compare", "--format", "md,pptx", "--out", filepath.Join(h.root, "out2"))
	md, err := os.ReadFile(filepath.Join(h.root, "out2", "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "Period comparison") || !strings.Contains(string(md), "| 已完成 / done | 1 | 1 |") {
		t.Fatalf("markdown compare:\n%s", md)
	}
}
