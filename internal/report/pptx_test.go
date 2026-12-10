package report

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func testData() *Data {
	return &Data{
		Project: "alpha", GeneratedAt: "2026-12-09T10:00:00+08:00", GeneratedBy: "alice", Today: "2026-12-09",
		Totals: Totals{Tasks: 10, Done: 6, Doing: 2, Blocked: 1, Overdue: 1, Percent: 60},
		Milestones: []MsRow{
			{ID: "M0", Title: "Core", Status: "active", Total: 6, Done: 4, Percent: 66.7},
			{ID: "M1", Title: "Extra", Status: "planned", Total: 4, Done: 2, Percent: 50},
		},
		Tasks: []TaskRow{
			{ID: "M0-T01", Milestone: "M0", Title: "Do the thing", Status: "doing", Owner: "alice", Due: "2026-12-12"},
			{ID: "M0-T02", Milestone: "M0", Title: "Blocked <thing> & more", Status: "blocked", SlipDays: 3},
		},
		People: []Contrib{{ID: "alice", Name: "Alice", Kind: "human", TasksDone: 4, Sessions: 3, Minutes: 90}},
		Tokens: &TokenStats{Total: struct {
			Key       string  `json:"key"`
			In        int64   `json:"in"`
			Out       int64   `json:"out"`
			CR        int64   `json:"cr"`
			CW        int64   `json:"cw"`
			Total     int64   `json:"total"`
			N         int64   `json:"calls"`
			Cost      float64 `json:"cost,omitempty"`
			Priced    bool    `json:"priced,omitempty"`
			Budget    string  `json:"budget,omitempty"`
			BudgetPct float64 `json:"budget_pct,omitempty"`
		}{Total: 1500000, N: 12}},
	}
}

func TestPPTX(t *testing.T) {
	b := PPTX(testData())
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	parts := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		parts[f.Name] = b
	}
	for _, want := range []string{
		"[Content_Types].xml", "_rels/.rels", "docProps/core.xml",
		"ppt/presentation.xml", "ppt/_rels/presentation.xml.rels",
		"ppt/slideMasters/slideMaster1.xml", "ppt/slideLayouts/slideLayout1.xml", "ppt/theme/theme1.xml",
		"ppt/slides/slide1.xml", "ppt/slides/slide7.xml", "ppt/slides/_rels/slide7.xml.rels",
	} {
		if _, ok := parts[want]; !ok {
			t.Fatalf("missing part %s", want)
		}
	}
	// every XML part must parse
	for name, body := range parts {
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		if err := xml.Unmarshal(body, new(any)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var pres struct {
		Slides []struct {
			ID  string `xml:"id,attr"`
			RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if err := xml.Unmarshal(parts["ppt/presentation.xml"], &pres); err != nil {
		t.Fatal(err)
	}
	if len(pres.Slides) != 7 {
		t.Fatalf("slides in presentation.xml: %d", len(pres.Slides))
	}
	// content: title, escaping, numbers
	s1 := string(parts["ppt/slides/slide1.xml"])
	if !strings.Contains(s1, "alpha") || !strings.Contains(s1, "60%") {
		t.Fatalf("slide 1: %s", s1)
	}
	if s3 := string(parts["ppt/slides/slide3.xml"]); !strings.Contains(s3, "Core") || !strings.Contains(s3, "67%") {
		t.Fatalf("milestones: %s", s3)
	}
	if s5 := string(parts["ppt/slides/slide5.xml"]); !strings.Contains(s5, "Blocked &lt;thing&gt; &amp; more") {
		t.Fatalf("escaping: %s", s5)
	}
	if s7 := string(parts["ppt/slides/slide7.xml"]); !strings.Contains(s7, "M0-T02") {
		t.Fatalf("risks: %s", s7)
	}
}

func TestPPTXTeamPage(t *testing.T) {
	d := testData()
	d.Teams = []TeamRow{{
		ID: "TM1", Goal: "export everything", Status: "closed", Tasks: 2, Merged: 2,
		Pipeline: []string{"impl", "review"},
		Stages:   []StageCount{{Stage: "impl", N: 1}, {Stage: "review", N: 1}},
		Members:  []TeamMemberRow{{ID: "lead", Role: "lead", Sessions: 1}, {ID: "dev", Role: "impl", Sessions: 2}},
	}}
	b := PPTX(d)
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var team string
	for _, f := range zr.File {
		if f.Name != "ppt/slides/slide8.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(rc)
		rc.Close()
		team = string(raw)
	}
	if team == "" {
		t.Fatal("missing team slide")
	}
	if !strings.Contains(team, "TM1") || !strings.Contains(team, "lead") {
		t.Fatalf("team slide: %s", team)
	}
}
