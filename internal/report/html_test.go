package report

import (
	"strings"
	"testing"
)

// The report skill writes each Chinese sentence followed by its English
// translation. English sentences may quote Chinese milestone titles.
func TestSummaryPairs(t *testing.T) {
	s := "整体完成 92%，无阻塞。\n92% complete; milestone 治理与长期维护 is done.\nM10 进入实现。\nM10 is in implementation."
	got := summaryPairs(s)
	if len(got) != 2 {
		t.Fatalf("pairs = %d, want 2: %v", len(got), got)
	}
	if got[0][0] != "整体完成 92%，无阻塞。" || !strings.HasPrefix(got[0][1], "92% complete") {
		t.Fatalf("first pair = %v", got[0])
	}
	if got[1][0] != "M10 进入实现。" || got[1][1] != "M10 is in implementation." {
		t.Fatalf("second pair = %v", got[1])
	}
}

func TestSummaryPairsOddFallback(t *testing.T) {
	got := summaryPairs("整体完成 92%\n92% complete\n无阻塞")
	if len(got) != 2 {
		t.Fatalf("pairs = %d, want 2", len(got))
	}
	if got[0][0] != "整体完成 92%" || got[0][1] != "92% complete" {
		t.Fatalf("first pair = %v", got[0])
	}
	if got[1][0] != "无阻塞" || got[1][1] != "" {
		t.Fatalf("second pair = %v", got[1])
	}
}

func TestSparkSVGNeedsASeries(t *testing.T) {
	if s := sparkSVG(nil); s != "" {
		t.Fatal("empty series must not draw")
	}
	if s := sparkSVG([]Point{{Date: "2026-12-10", Remaining: 3}}); s != "" {
		t.Fatal("a single point must not draw")
	}
	if s := sparkSVG([]Point{{Date: "2026-12-09", Remaining: 3}, {Date: "2026-12-10", Remaining: 1}}); !strings.Contains(s, "<svg") {
		t.Fatal("two points should draw")
	}
}

func TestMilestonePages(t *testing.T) {
	d := &Data{
		Project:  "demo",
		Language: "zh",
		Today:    "2026-12-10",
	}
	d.Totals = Totals{Tasks: 12, Done: 12, Percent: 100}
	for i := 0; i < 12; i++ {
		d.Milestones = append(d.Milestones, MsRow{ID: "M" + string(rune('A'+i)), Title: "milestone", Status: "done", Total: 1, Done: 1, Percent: 100})
	}
	html := HTML(d)
	if n := strings.Count(html, `<section class="slide`); n < 5 {
		t.Fatalf("deck has %d pages", n)
	}
	if !strings.Contains(html, " (2/2)") {
		t.Fatal("twelve milestones should paginate")
	}
	if strings.Contains(html, "%TOTAL%") {
		t.Fatal("page numbers were not filled in")
	}
}
