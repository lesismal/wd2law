package report

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// PPTX renders the deck as a native PowerPoint file: 16:9, real shapes and
// text (not pictures), so the result stays editable in PowerPoint, Keynote and
// Google Slides. Everything it needs is in this file: a small but valid OPC
// package with one master, one blank layout and one theme.
func PPTX(d *Data) []byte {
	slides := pptxSlides(d)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := z.Create(name)
		if err != nil {
			return
		}
		_, _ = w.Write([]byte(body))
	}
	add("[Content_Types].xml", pptxContentTypes(len(slides)))
	add("_rels/.rels", pptxRootRels())
	add("docProps/core.xml", pptxCore(d))
	add("docProps/app.xml", pptxApp())
	add("ppt/presentation.xml", pptxPresentation(len(slides)))
	add("ppt/_rels/presentation.xml.rels", pptxPresentationRels(len(slides)))
	add("ppt/slideMasters/slideMaster1.xml", pptxMaster())
	add("ppt/slideMasters/_rels/slideMaster1.xml.rels", pptxMasterRels())
	add("ppt/slideLayouts/slideLayout1.xml", pptxLayout())
	add("ppt/slideLayouts/_rels/slideLayout1.xml.rels", pptxLayoutRels())
	add("ppt/theme/theme1.xml", pptxTheme())
	for i, s := range slides {
		add(fmt.Sprintf("ppt/slides/slide%d.xml", i+1), s)
		add(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", i+1), pptxSlideRels())
	}
	_ = z.Close()
	return buf.Bytes()
}

// --- the deck ---------------------------------------------------------------

const (
	emuW  = 12192000 // 16:9, 13.333in
	emuH  = 6858000  // 7.5in
	emuIn = 914400
	mgX   = 640080 // 0.7in margins
)

// deck colors (hex, no #)
const (
	cInk        = "0E1729"
	cMuted      = "5A6B85"
	cFaint      = "93A1B5"
	cAccent     = "4F46E5"
	cAccentDeep = "4338CA"
	cOk         = "0E9F6E"
	cWarn       = "DC2626"
	cTrack      = "EEF1F6"
	cLine       = "E5E9F0"
	cBg         = "F7F8FA"
	cSurface    = "FFFFFF"
	cDone       = "0E9F6E"
	cDoing      = "2563EB"
	cReview     = "7C3AED"
	cTodo       = "64748B"
	cBlocked    = "C2410C"
	cLate       = "DC2626"
)

type slide struct{ shapes []string }

func (s *slide) next() int { return len(s.shapes) + 2 }

// text adds a text box; lines become paragraphs.
func (s *slide) text(x, y, cx, cy, size int, bold bool, color string, lines ...string) {
	var ps strings.Builder
	for i, ln := range lines {
		if i > 0 {
			ps.WriteString(fmt.Sprintf(`<a:p><a:pPr><a:spcBef><a:spcPts val="600"/></a:spcBef></a:pPr><a:r><a:rPr lang="zh-CN" altLang="en-US" sz="%d" b="%v"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:rPr><a:t>%s</a:t></a:r></a:p>`, size, bold, color, pptxEsc(ln)))
			continue
		}
		ps.WriteString(fmt.Sprintf(`<a:p><a:r><a:rPr lang="zh-CN" altLang="en-US" sz="%d" b="%v"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:rPr><a:t>%s</a:t></a:r></a:p>`, size, bold, color, pptxEsc(ln)))
	}
	s.shapes = append(s.shapes, fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="text%d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln><a:noFill/></a:ln></p:spPr><p:txBody><a:bodyPr wrap="square" rtlCol="0"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		s.next(), s.next(), x, y, cx, cy, ps.String()))
}

// box adds a filled rectangle (progress bars, rules).
func (s *slide) box(x, y, cx, cy int, color string) {
	s.shapes = append(s.shapes, fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="box%d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p/></p:txBody></p:sp>`,
		s.next(), s.next(), x, y, cx, cy, color))
}

func (s *slide) xml() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		strings.Join(s.shapes, "") + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
}

func pptxSlides(d *Data) []string {
	p := &paper{d: d, l: L(langOf(d)), l2: L(otherLang(d))}
	var slides []*slide
	slides = append(slides, p.cover())
	slides = append(slides, p.summary())
	slides = append(slides, p.milestones()...)
	slides = append(slides, p.schedule()...)
	slides = append(slides, p.delivery()...)
	slides = append(slides, p.team()...)
	slides = append(slides, p.risks()...)
	slides = append(slides, p.teamPages()...)
	total := len(slides)
	var out []string
	for i, s := range slides {
		if i > 0 {
			s.footer(p.footer(), i+1, total)
		}
		out = append(out, s.xml())
	}
	return out
}

// paper carries the labels for one report deck.
type paper struct {
	d  *Data
	l  Labels
	l2 Labels
}

func (p *paper) t(key string) string {
	if v := p.l[key]; v != "" {
		return v
	}
	return key
}

func (p *paper) bi(key string) string {
	zh, en := labels["zh"][key], labels["en"][key]
	if langOf(p.d) == "en" {
		return en + " / " + zh
	}
	return zh + " / " + en
}

func (p *paper) footer() string {
	return fmt.Sprintf("%s · %s · %s · %s", p.d.Project, p.l["report"], p.d.Today, p.d.GeneratedBy)
}

const (
	pW  = emuW
	pH  = emuH
	pM  = mgX
	pCW = emuW - 2*mgX
)

func ip(in float64) int { return int(in * emuIn) }

func (s *slide) bg(color string) {
	s.box(0, 0, pW, pH, color)
}

func (s *slide) rule(x, y, w int, color string) {
	s.box(x, y, w, 9500, color)
}

func (s *slide) circle(x, y, d int, color string) {
	s.shapes = append(s.shapes, fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="dot%d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="ellipse"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p/></p:txBody></p:sp>`,
		s.next(), s.next(), x, y, d, d, color))
}

func (s *slide) bar(x, y, w, h int, pct float64, color string) {
	s.box(x, y, w, h, cTrack)
	if pct > 0 {
		if pct > 100 {
			pct = 100
		}
		s.box(x, y, int(float64(w)*pct/100), h, color)
	}
}

// txt is text with paragraph alignment ("l", "c", "r" or "").
func (s *slide) txt(align string, x, y, cx, cy, size int, bold bool, color string, lines ...string) {
	ppr := func(first bool) string {
		a := ""
		if align != "" {
			a = fmt.Sprintf(` algn="%s"`, align)
		}
		if first {
			return fmt.Sprintf(`<a:pPr%s/>`, a)
		}
		return fmt.Sprintf(`<a:pPr%s><a:spcBef><a:spcPts val="600"/></a:spcBef></a:pPr>`, a)
	}
	var ps strings.Builder
	for i, ln := range lines {
		fmt.Fprintf(&ps, `<a:p>%s<a:r><a:rPr lang="zh-CN" altLang="en-US" sz="%d" b="%v"><a:solidFill><a:srgbClr val="%s"/></a:solidFill></a:rPr><a:t>%s</a:t></a:r></a:p>`,
			ppr(i == 0), size, bold, color, pptxEsc(ln))
	}
	s.shapes = append(s.shapes, fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="text%d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln><a:noFill/></a:ln></p:spPr><p:txBody><a:bodyPr wrap="square" rtlCol="0"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		s.next(), s.next(), x, y, cx, cy, ps.String()))
}

func (s *slide) footer(left string, n, total int) {
	s.rule(pM, ip(6.88), pCW, cLine)
	s.txt("l", pM, ip(6.94), ip(9.6), ip(0.26), 800, false, cFaint, left)
	s.txt("r", pW-pM-ip(1.0), ip(6.94), ip(1.0), ip(0.26), 800, false, cFaint, fmt.Sprintf("%02d / %02d", n, total))
}

func (p *paper) head(s *slide, kicker, title, lede string) {
	s.text(pM, ip(0.38), pCW, ip(0.24), 1000, true, cAccentDeep, kicker)
	s.text(pM, ip(0.66), pCW, ip(0.62), 2800, true, cInk, title)
	if lede != "" {
		s.text(pM, ip(1.32), pCW, ip(0.34), 1200, false, cMuted, lede)
	}
}

type kv struct{ v, label string }

func (p *paper) stats(s *slide, y int, items ...kv) {
	s.box(pM, y, pCW, ip(0.86), cSurface)
	w := pCW / len(items)
	for i, it := range items {
		x := pM + i*w
		if i > 0 {
			s.box(x, y+ip(0.16), 9500, ip(0.54), cLine)
		}
		s.text(x+ip(0.22), y+ip(0.12), w-ip(0.3), ip(0.34), 2300, true, cInk, it.v)
		s.text(x+ip(0.22), y+ip(0.52), w-ip(0.3), ip(0.26), 900, false, cMuted, it.label)
	}
}

func (p *paper) cover() *slide {
	s := &slide{}
	d := p.d
	s.bg("0A101D")
	s.text(pM, ip(0.34), ip(4.0), ip(0.26), 1100, true, "C7D2FE", d.Project)
	s.txt("r", pW-pM-ip(2.2), ip(0.36), ip(2.2), ip(0.24), 900, false, "8FA0BD", d.Today)
	s.rule(pM, ip(0.75), pCW, "22304C")
	s.text(pM, ip(1.82), ip(8.0), ip(0.24), 1050, true, "A5B4FC", p.t("report")+" / Progress report")
	s.text(pM, ip(2.08), ip(8.2), ip(0.95), 5000, true, "F8FAFC", d.Project)
	sub := "项目进度、里程碑与投入"
	if langOf(d) == "en" {
		sub = "Progress, milestones and effort"
	}
	s.text(pM, ip(3.18), ip(8.4), ip(0.4), 1700, false, "B6C2D8", sub)
	period := coverPeriod(d)
	if d.Filter.Since != "" {
		period = d.Filter.Since + " → " + d.Today
	}
	s.text(pM, ip(3.72), ip(8.4), ip(0.3), 1050, false, "8FA0BD",
		fmt.Sprintf("%s · %s · %d %s · %d %s", p.t("full_period"), period, d.Totals.Tasks, p.t("tasks"), len(d.Milestones), p.t("milestones")))
	// overall completion at the right
	x := ip(9.35)
	s.text(x, ip(2.0), ip(3.3), ip(0.9), 4600, true, "F8FAFC", fmt.Sprintf("%.0f%%", d.Totals.Percent))
	s.text(x, ip(2.95), ip(3.3), ip(0.3), 1000, false, "8FA0BD", fmt.Sprintf("%d / %d %s", d.Totals.Done, d.Totals.Tasks-d.Totals.Dropped, p.t("done")))
	s.bar(x, ip(3.45), ip(3.0), ip(0.07), d.Totals.Percent, "818CF8")
	s.text(x, ip(3.62), ip(3.3), ip(0.26), 850, false, "66799A", "整体完成度 / overall")
	// totals
	s.rule(pM, ip(5.62), pCW, "22304C")
	stats := []kv{
		{fmt.Sprint(len(d.Milestones)), p.bi("milestones")},
		{fmt.Sprint(d.Totals.Tasks), p.bi("tasks")},
		{fmt.Sprint(d.Totals.Done), p.bi("done")},
		{fmt.Sprint(d.Decisions), p.bi("decisions")},
	}
	w := pCW / 4
	for i, it := range stats {
		xx := pM + i*w
		if i > 0 {
			s.box(xx, ip(5.86), 9500, ip(0.5), "1B2A44")
		}
		s.text(xx+ip(0.02), ip(5.84), w-ip(0.2), ip(0.4), 2200, true, "F8FAFC", it.v)
		s.text(xx+ip(0.02), ip(6.24), w-ip(0.2), ip(0.26), 850, false, "8FA0BD", it.label)
	}
	return s
}

func (p *paper) summary() *slide {
	s := &slide{}
	d := p.d
	t := d.Totals
	s.bg(cBg)
	delivered, openN := t.Done, t.Tasks-t.Done-t.Dropped
	title := fmt.Sprintf("%.0f%% %s · %d %s %s", t.Percent, p.t("complete"), openN, p.t("tasks"), p.t("in_progress"))
	if langOf(d) == "en" {
		title = fmt.Sprintf("%.0f%% complete · %d tasks open", t.Percent, openN)
	} else {
		title = fmt.Sprintf("整体完成 %.0f%%，%d 项任务在途", t.Percent, openN)
	}
	if openN == 0 {
		title = fmt.Sprintf("整体完成 %.0f%%，%d 项任务全部交付", t.Percent, delivered)
		if langOf(d) == "en" {
			title = fmt.Sprintf("%.0f%% complete · all %d tasks delivered", t.Percent, delivered)
		}
	}
	lede := fmt.Sprintf("%.0f%% complete, %d tasks open", t.Percent, openN)
	if langOf(d) == "en" {
		lede = fmt.Sprintf("整体完成 %.0f%%，%d 项任务在途", t.Percent, openN)
	}
	p.head(s, p.bi("exec_summary"), title, lede)
	msDone := 0
	for _, m := range d.Milestones {
		if m.Status == "done" {
			msDone++
		}
	}
	p.stats(s, ip(1.82),
		kv{fmt.Sprintf("%.0f%%", t.Percent), p.bi("complete")},
		kv{fmt.Sprint(t.Done), p.bi("tasks_done")},
		kv{fmt.Sprintf("%d / %d", msDone, len(d.Milestones)), p.bi("milestones")},
		kv{fmt.Sprint(t.Overdue + t.Blocked), p.bi("overdue_blocked")},
	)
	if c := d.Compare; c != nil {
		s.text(pM, ip(2.76), pCW, ip(0.24), 900, false, cFaint,
			fmt.Sprintf("%s · %s", p.bi("compare"), Delta(c.Previous.Done, c.Current.Done)+" "+p.t("done")))
	}
	// conclusions
	s.box(pM, ip(3.05), ip(7.0), ip(3.6), cSurface)
	s.text(pM+ip(0.24), ip(3.18), ip(6.5), ip(0.24), 900, true, cFaint, p.bi("what_changed"))
	pairs := summaryPairs(strings.TrimSpace(d.Summary))
	if len(pairs) == 0 {
		pairs = summaryPairs(autoSummary(d, p.l))
	}
	if len(pairs) > 4 {
		pairs = pairs[:4]
	}
	y := ip(3.52)
	for i, pair := range pairs {
		h, sub := pair[0], pair[1]
		if langOf(d) == "en" {
			h, sub = sub, h
		}
		if h == "" {
			h, sub = sub, ""
		}
		s.text(pM+ip(0.24), y, ip(0.4), ip(0.22), 900, true, cAccent, fmt.Sprintf("%02d", i+1))
		s.text(pM+ip(0.66), y, ip(6.1), ip(0.28), 1150, true, cInk, clip(h, 54))
		if sub != "" {
			s.text(pM+ip(0.66), y+ip(0.27), ip(6.1), ip(0.24), 900, false, cMuted, clip(sub, 70))
		}
		y += ip(0.76)
	}
	// next steps
	s.box(ip(7.65), ip(3.05), pW-pM-ip(7.65), ip(3.6), cSurface)
	s.text(ip(7.89), ip(3.18), ip(4.0), ip(0.24), 900, true, cFaint, p.bi("next"))
	y = ip(3.5)
	n := 0
	for _, r := range openTasks(d.Tasks) {
		if n == 3 {
			break
		}
		when := "—"
		if r.Due != "" {
			when = shortDay(r.Due)
		}
		s.text(ip(7.89), y, ip(0.85), ip(0.24), 900, true, cAccentDeep, when)
		s.text(ip(8.82), y, ip(3.4), ip(0.26), 1000, true, cInk, clip(r.ID+" · "+r.Title, 32))
		s.text(ip(8.82), y+ip(0.26), ip(3.4), ip(0.22), 850, false, cFaint, p.t(r.Status)+" · @"+orDash(r.Owner))
		y += ip(0.82)
		n++
	}
	if n == 0 {
		s.text(ip(7.89), y, ip(4.8), ip(0.3), 1000, false, cMuted, p.t("none"))
	}
	return s
}

func (p *paper) milestones() []*slide {
	d := p.d
	done, early := 0, 0
	for _, m := range d.Milestones {
		if m.Status == "done" {
			done++
		}
		if m.SlipDays < 0 {
			early -= m.SlipDays
		}
	}
	title := fmt.Sprintf("%d / %d 个里程碑已交付", done, len(d.Milestones))
	lede := fmt.Sprintf("%d of %d milestones shipped", done, len(d.Milestones))
	if early > 0 {
		title += fmt.Sprintf("，累计提前 %d 天", early)
		lede += fmt.Sprintf(" %d days ahead in total", early)
	}
	if langOf(d) == "en" {
		title, lede = lede, title
	}
	const per = 11
	pages := (len(d.Milestones) + per - 1) / per
	if pages == 0 {
		pages = 1
	}
	var out []*slide
	for pg := 0; pg < pages; pg++ {
		s := &slide{}
		s.bg(cBg)
		t := title
		if pages > 1 {
			t += fmt.Sprintf(" (%d/%d)", pg+1, pages)
		}
		p.head(s, p.bi("milestones"), t, lede)
		s.box(pM, ip(1.82), pCW, ip(4.85), cSurface)
		s.text(pM+ip(0.24), ip(1.92), ip(3.0), ip(0.2), 800, true, cFaint, p.bi("milestones"))
		s.text(pM+ip(4.8), ip(1.92), ip(1.4), ip(0.2), 800, true, cFaint, p.bi("progress_col"))
		s.text(pM+ip(7.1), ip(1.92), ip(1.5), ip(0.2), 800, true, cFaint, p.bi("delivery_col"))
		s.txt("r", pM+ip(9.4), ip(1.92), ip(2.5), ip(0.2), 800, true, cFaint, p.bi("slip_col"))
		s.rule(pM+ip(0.18), ip(2.15), pCW-ip(0.36), cLine)
		end := (pg + 1) * per
		if end > len(d.Milestones) {
			end = len(d.Milestones)
		}
		y := ip(2.28)
		for _, m := range d.Milestones[pg*per : end] {
			col := cDone
			if m.Status == "active" {
				col = cAccent
			} else if m.Status != "done" {
				col = cTodo
			}
			if m.Overdue {
				col = cLate
			}
			s.circle(pM+ip(0.24), y+ip(0.07), ip(0.09), col)
			s.text(pM+ip(0.4), y, ip(0.5), ip(0.26), 850, true, cFaint, m.ID)
			s.text(pM+ip(0.92), y, ip(3.8), ip(0.26), 1000, true, cInk, clip(m.Title, 30))
			s.bar(pM+ip(4.8), y+ip(0.08), ip(1.05), ip(0.06), m.Percent, col)
			s.text(pM+ip(5.95), y, ip(1.0), ip(0.26), 900, false, cMuted, fmt.Sprintf("%.0f%% · %d/%d", m.Percent, m.Done, m.Total))
			when := p.t("due") + " " + orDash(m.Due)
			if m.Status == "done" {
				when = p.t("finish") + " " + shortDay(m.FinishedAt)
			}
			s.text(pM+ip(7.1), y, ip(1.6), ip(0.26), 900, false, cMuted, when)
			slip, sc := p.t("in_progress"), cAccent
			switch {
			case m.Status != "done":
			case m.SlipDays < 0:
				slip, sc = fmt.Sprintf("%s %d%s", p.t("early"), -m.SlipDays, p.t("d")), cDone
			case m.SlipDays > 0:
				slip, sc = fmt.Sprintf("%s %d%s", p.t("late"), m.SlipDays, p.t("d")), cLate
			default:
				slip, sc = p.t("on_time"), cFaint
			}
			s.txt("r", pM+ip(9.4), y, ip(2.55), ip(0.26), 900, true, sc, slip)
			y += ip(0.39)
		}
		if len(d.Milestones) == 0 {
			s.text(pM+ip(0.3), y, pCW-ip(0.6), ip(0.3), 1100, false, cMuted, p.t("none"))
		}
		out = append(out, s)
	}
	return out
}

// scheduleRangePPT mirrors scheduleRange for the PPTX axis.
func pdateRange(tasks []TaskRow, today string) (string, string) {
	return scheduleRange(tasks, today)
}

func (p *paper) schedule() []*slide {
	d := p.d
	m := activeMilestone(d.Milestones)
	if m == nil {
		return nil
	}
	var tasks []TaskRow
	done := 0
	for _, t := range d.Tasks {
		if t.Milestone == m.ID {
			tasks = append(tasks, t)
			if t.Status == "done" {
				done++
			}
		}
	}
	if len(tasks) == 0 {
		return nil
	}
	openN := len(tasks) - done
	title := fmt.Sprintf("%s 完成 %d / %d", m.ID, done, len(tasks))
	if openN > 0 {
		title += fmt.Sprintf("，剩 %d 项在途", openN)
	}
	lede := fmt.Sprintf("%s has %d of %d tasks done", m.ID, done, len(tasks))
	if langOf(d) == "en" {
		title, lede = lede, title
	}
	const per = 8
	pages := (len(tasks) + per - 1) / per
	var out []*slide
	start, end := pdateRange(tasks, d.Today)
	for pg := 0; pg < pages; pg++ {
		s := &slide{}
		s.bg(cBg)
		t := title
		if pages > 1 {
			t += fmt.Sprintf(" (%d/%d)", pg+1, pages)
		}
		p.head(s, p.bi("current_ms"), t, lede)
		s.text(pM, ip(1.62), pCW, ip(0.24), 900, false, cMuted,
			fmt.Sprintf("%d %s · %d %s · %.0f%% · %s %s", len(tasks), p.t("tasks"), done, p.t("done"), m.Percent, p.t("due"), orDash(m.Due)))
		s.box(pM, ip(1.98), pCW, ip(4.6), cSurface)
		// axis
		axisX, axisW := pM+ip(4.4), pCW-ip(5.0)
		lo, _ := dateOf(start)
		hi, _ := dateOf(end)
		span := days(lo, hi)
		if span < 1 {
			span = 1
		}
		pos := func(day string) int {
			if day == "" {
				return -1
			}
			t, ok := dateOf(day)
			if !ok {
				return -1
			}
			pp := float64(days(lo, t)) / float64(span)
			if pp < 0 {
				pp = 0
			}
			if pp > 1 {
				pp = 1
			}
			return int(pp * float64(axisW))
		}
		// ticks
		for i := 0; i < 6; i++ {
			dd := lo.AddDate(0, 0, span*i/5)
			xx := axisX + int(float64(axisW)*float64(i)/5)
			s.text(xx-ip(0.3), ip(2.06), ip(0.6), ip(0.2), 800, false, cFaint, dd.Format("01-02"))
		}
		todayX := axisX + pos(d.Today)
		s.box(todayX, ip(2.32), 9500, ip(3.85), "4F46E5")
		s.txt("c", todayX-ip(0.6), ip(6.16), ip(1.2), ip(0.2), 700, false, cAccent, p.bi("today"))
		// rows
		y := ip(2.36)
		for _, r := range tasks[pg*per:] {
			if y > ip(6.3) {
				break
			}
			s.text(pM+ip(0.22), y+ip(0.04), ip(4.0), ip(0.24), 900, true, cInk, clip(r.ID+"  "+r.Title, 40))
			doing := r.Status != "done" && r.Status != "dropped"
			fin := oneDay(r.FinishedAt)
			if fin == "" && doing {
				fin = d.Today
			}
			if r.Due != "" && fin != "" {
				a, b := pos(fin), pos(r.Due)
				if a > b {
					a, b = b, a
				}
				col := cDone
				if doing {
					col = cDoing
				} else if r.SlipDays > 0 {
					col = cLate
				}
				s.box(axisX+a, y+ip(0.12), b-a, ip(0.02), col)
			}
			if r.Due != "" {
				xx := axisX + pos(r.Due)
				s.box(xx, y+ip(0.07), 9500, ip(0.12), cMuted)
			}
			if fin != "" {
				s.circle(axisX+pos(fin)-ip(0.035), y+ip(0.09), ip(0.07), cAccent)
			}
			slip, sc := p.t("in_progress"), cAccent
			switch {
			case doing:
			case r.Due == "":
				slip, sc = p.t("no_due"), cFaint
			case r.SlipDays < 0:
				slip, sc = fmt.Sprintf("%s %d%s", p.t("early"), -r.SlipDays, p.t("d")), cDone
			case r.SlipDays > 0:
				slip, sc = fmt.Sprintf("%s %d%s", p.t("late"), r.SlipDays, p.t("d")), cLate
			default:
				slip, sc = p.t("on_time"), cFaint
			}
			s.txt("r", pW-pM-ip(1.5), y, ip(1.3), ip(0.24), 850, true, sc, slip)
			y += ip(0.46)
		}
		out = append(out, s)
	}
	return out
}

func (p *paper) delivery() []*slide {
	d := p.d
	var open, done []TaskRow
	for _, r := range d.Tasks {
		switch r.Status {
		case "done":
			done = append(done, r)
		case "dropped":
		default:
			open = append(open, r)
		}
	}
	sortTasksByFinish(done)
	shown := append([]TaskRow{}, open...)
	for _, r := range done {
		if len(shown) >= 11 {
			break
		}
		shown = append(shown, r)
	}
	title := fmt.Sprintf("%d 项任务已交付", d.Totals.PeriodDn)
	if len(open) > 0 {
		title += fmt.Sprintf("，%d 项在途", len(open))
	}
	lede := fmt.Sprintf("%d tasks delivered", d.Totals.PeriodDn)
	if langOf(d) == "en" {
		title, lede = lede, title
	}
	const per = 11
	pages := (len(shown) + per - 1) / per
	if pages == 0 {
		pages = 1
	}
	var out []*slide
	for pg := 0; pg < pages; pg++ {
		s := &slide{}
		s.bg(cBg)
		t := title
		if pages > 1 {
			t += fmt.Sprintf(" (%d/%d)", pg+1, pages)
		}
		p.head(s, p.bi("delivery"), t, lede)
		s.box(pM, ip(1.82), pCW, ip(4.85), cSurface)
		cols := []struct {
			x, w float64
			key  string
		}{
			{0, 0.9, "id"}, {0.9, 4.3, "task"}, {5.3, 1.05, "status"}, {6.4, 1.25, "owner"},
			{7.7, 1.15, "date"}, {8.9, 1.0, "slip_col"},
		}
		for _, c := range cols {
			s.text(pM+ip(c.x+0.2), ip(1.94), ip(c.w-0.1), ip(0.2), 800, true, cFaint, p.bi(c.key))
		}
		if d.Tokens != nil {
			s.txt("r", pM+ip(9.9), ip(1.94), ip(1.9), ip(0.2), 800, true, cFaint, p.bi("tok"))
		}
		s.rule(pM+ip(0.18), ip(2.16), pCW-ip(0.36), cLine)
		y := ip(2.28)
		end := (pg + 1) * per
		if end > len(shown) {
			end = len(shown)
		}
		for _, r := range shown[pg*per : end] {
			s.text(pM+ip(0.2), y, ip(0.8), ip(0.24), 850, true, cFaint, r.ID)
			s.text(pM+ip(1.1), y, ip(4.3), ip(0.24), 950, true, cInk, clip(r.Title, 44))
			st, sc := p.t(r.Status), cMuted
			switch r.Status {
			case "done":
				sc = cDone
			case "doing":
				sc = cDoing
			case "blocked":
				sc = cBlocked
			case "review":
				sc = cReview
			}
			s.text(pM+ip(5.4), y, ip(1.0), ip(0.24), 850, true, sc, clip(st, 10))
			s.text(pM+ip(6.5), y, ip(1.1), ip(0.24), 850, false, cMuted, clip(orDash(r.Owner), 14))
			when := "—"
			if r.Status == "done" {
				when = shortDay(r.FinishedAt)
			} else if r.Due != "" {
				when = p.t("due") + " " + shortDay(r.Due)
			}
			s.text(pM+ip(7.8), y, ip(1.1), ip(0.24), 850, false, cMuted, when)
			slip, sc2 := "—", cFaint
			if r.Status == "done" {
				switch {
				case r.SlipDays < 0:
					slip, sc2 = fmt.Sprintf("−%d", -r.SlipDays), cDone
				case r.SlipDays > 0:
					slip, sc2 = fmt.Sprintf("+%d", r.SlipDays), cLate
				default:
					slip, sc2 = "0", cFaint
				}
			}
			s.text(pM+ip(8.95), y, ip(0.85), ip(0.24), 850, true, sc2, slip)
			if d.Tokens != nil {
				tv := "—"
				if r.Tokens > 0 {
					tv = humanTokens(r.Tokens)
				}
				s.txt("r", pM+ip(9.9), y, ip(1.9), ip(0.24), 850, false, cMuted, tv)
			}
			y += ip(0.39)
		}
		out = append(out, s)
	}
	return out
}

func (p *paper) team() []*slide {
	d := p.d
	if len(d.People) == 0 {
		return nil
	}
	s := &slide{}
	s.bg(cBg)
	humans, agents := 0, 0
	for _, c := range d.People {
		if c.Kind == "human" {
			humans++
		} else {
			agents++
		}
	}
	title := fmt.Sprintf("%d 名成员完成 %d 项任务", len(d.People), d.Totals.Done)
	lede := fmt.Sprintf("%d contributors delivered %d tasks", len(d.People), d.Totals.Done)
	if d.Tokens != nil {
		title = fmt.Sprintf("%d 人 + %d 个 agent，%s token 完成 %d 项", humans, agents, humanTokens(d.Tokens.Total.Total), d.Totals.Done)
		people := "people"
		if humans == 1 {
			people = "person"
		}
		lede = fmt.Sprintf("%d %s and %d agents spent %s tokens", humans, people, agents, humanTokens(d.Tokens.Total.Total))
	}
	if langOf(d) == "en" {
		title, lede = lede, title
	}
	p.head(s, p.bi("team_spend"), title, lede)
	if tk := d.Tokens; tk != nil {
		p.stats(s, ip(1.82),
			kv{humanTokens(tk.Total.Total), p.bi("token_total")},
			kv{humanTokens(tk.Total.Out), p.bi("output")},
			kv{fmt.Sprintf("%.0f%%", share(tk.Total.CR, tk.Total.Total)), p.bi("cache_share")},
			kv{fmt.Sprint(tk.Total.N), p.bi("calls")},
		)
	}
	s.box(pM, ip(3.0), ip(7.0), ip(3.55), cSurface)
	s.text(pM+ip(0.24), ip(3.12), ip(6.4), ip(0.22), 900, true, cFaint, p.bi("contributors"))
	s.text(pM+ip(4.4), ip(3.34), ip(0.9), ip(0.2), 750, true, cFaint, p.t("tasks"))
	s.text(pM+ip(5.3), ip(3.34), ip(1.0), ip(0.2), 750, true, cFaint, p.t("sess"))
	s.text(pM+ip(6.3), ip(3.34), ip(0.8), ip(0.2), 750, true, cFaint, p.t("time"))
	y := ip(3.58)
	for _, c := range d.People {
		kind := p.t("agent_kind")
		if c.Kind == "human" {
			kind = p.t("human_kind")
		}
		s.text(pM+ip(0.24), y, ip(3.2), ip(0.24), 1000, true, cInk, clip(c.Name, 24))
		s.text(pM+ip(3.5), y, ip(1.0), ip(0.24), 850, false, cMuted, kind)
		s.txt("r", pM+ip(4.5), y, ip(0.8), ip(0.24), 850, false, cInk, fmt.Sprint(c.TasksDone))
		s.txt("r", pM+ip(5.3), y, ip(0.7), ip(0.24), 850, false, cMuted, fmt.Sprint(c.Sessions))
		s.txt("r", pM+ip(6.0), y, ip(0.8), ip(0.24), 850, false, cMuted, fmtMinutes(c.Minutes))
		y += ip(0.4)
	}
	if tk := d.Tokens; tk != nil {
		s.box(ip(7.75), ip(3.0), pW-pM-ip(7.75), ip(3.55), cSurface)
		s.text(ip(7.99), ip(3.12), ip(4.0), ip(0.22), 900, true, cFaint, p.bi("token_mix"))
		y = ip(3.45)
		s.text(ip(7.99), y, ip(4.0), ip(0.2), 800, true, cFaint, p.t("by_agent"))
		y += ip(0.26)
		for i, r := range tk.ByAgent {
			if i == 3 {
				break
			}
			s.text(ip(7.99), y, ip(1.5), ip(0.22), 850, false, cInk, clip(r.Key, 20))
			s.bar(ip(9.55), y+ip(0.06), ip(1.85), ip(0.06), pctOf(r.Total, tk.Total.Total), cAccent)
			s.txt("r", ip(11.45), y, ip(0.8), ip(0.22), 850, false, cMuted, humanTokens(r.Total))
			y += ip(0.3)
		}
		y += ip(0.08)
		s.text(ip(7.99), y, ip(4.0), ip(0.2), 800, true, cFaint, p.t("by_module"))
		y += ip(0.26)
		for i, r := range tk.ByModule {
			if i == 4 {
				break
			}
			name := r.Key
			if name == "-" {
				name = p.t("unattributed")
			}
			s.text(ip(7.99), y, ip(1.5), ip(0.22), 850, false, cInk, clip(name, 20))
			s.bar(ip(9.55), y+ip(0.06), ip(1.85), ip(0.06), pctOf(r.Total, tk.Total.Total), cReview)
			s.txt("r", ip(11.45), y, ip(0.8), ip(0.22), 850, false, cMuted, humanTokens(r.Total))
			y += ip(0.3)
		}
	}
	return []*slide{s}
}

func stageColor(st string) string {
	switch st {
	case "merge":
		return cAccent
	case "done":
		return cDone
	case "impl":
		return cDoing
	case "review":
		return cReview
	case "test":
		return cBlocked
	}
	return cTodo
}

func pctOf(a, b int64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) * 100 / float64(b)
}

func fmtMinutes(m int) string {
	if m <= 0 {
		return "—"
	}
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh%02dm", m/60, m%60)
}

func (p *paper) risks() []*slide {
	d := p.d
	t := d.Totals
	type risk struct {
		title, desc, action string
		meta                []string
		color               string
	}
	var list []risk
	for _, r := range d.Tasks {
		if len(list) == 2 {
			break
		}
		if r.Status == "done" || r.Status == "dropped" {
			continue
		}
		over := r.BudgetPct >= 100
		if !r.Overdue && r.Status != "blocked" && len(r.WaitingOn) == 0 && !over {
			continue
		}
		var why []string
		col := cBlocked
		if r.Overdue {
			why = append(why, fmt.Sprintf("%s %d%s", p.t("late"), r.SlipDays, p.t("d")))
			col = cLate
		}
		if r.Status == "blocked" {
			why = append(why, p.t("blocked"))
		}
		if len(r.WaitingOn) > 0 {
			why = append(why, p.t("waiting")+" "+strings.Join(r.WaitingOn, ", "))
		}
		if over {
			why = append(why, fmt.Sprintf("%s %.0f%%", p.t("over_budget"), r.BudgetPct))
		}
		list = append(list, risk{
			title: r.ID + " " + clip(r.Title, 30),
			desc:  strings.Join(why, " · "),
			meta:  []string{p.t(r.Status), "@" + orDash(r.Owner), shortDay(r.Due)},
			color: col,
		})
	}
	for _, m := range d.Milestones {
		if len(list) == 3 {
			break
		}
		if m.Status != "active" {
			continue
		}
		open := 0
		for _, r := range d.Tasks {
			if r.Milestone == m.ID && r.Status != "done" && r.Status != "dropped" {
				open++
			}
		}
		list = append(list, risk{
			title: m.ID + " " + clip(m.Title, 30),
			desc:  fmt.Sprintf("%d / %d %s", m.Done, m.Total, p.t("done")),
			meta:  []string{p.t("due") + " " + orDash(m.Due), fmt.Sprintf("%d %s", open, p.t("open_tasks"))},
			color: cDoing,
		})
	}
	if len(list) < 3 {
		open := openTasks(d.Tasks)
		if len(open) > 0 {
			var ids []string
			for _, r := range open {
				if len(ids) == 3 {
					break
				}
				ids = append(ids, r.ID)
			}
			list = append(list, risk{
				title: fmt.Sprintf("%d %s", len(open), p.t("in_flight")),
				desc:  strings.Join(ids, " · "),
				meta:  []string{p.t("doing") + " " + fmt.Sprint(t.Doing), p.t("todo") + " " + fmt.Sprint(t.Todo)},
				color: cTodo,
			})
		}
	}
	s := &slide{}
	s.bg(cBg)
	title := fmt.Sprintf("%d 项延期 · %d 项阻塞，%d 项待跟进", t.Overdue, t.Blocked, len(list))
	lede := fmt.Sprintf("%d overdue, %d blocked, %d to follow up", t.Overdue, t.Blocked, len(list))
	if langOf(d) == "en" {
		title, lede = lede, title
	}
	p.head(s, p.bi("watch"), title, lede)
	p.stats(s, ip(1.82),
		kv{fmt.Sprint(t.Overdue), p.bi("overdue")},
		kv{fmt.Sprint(t.Blocked), p.bi("blocked")},
		kv{fmt.Sprint(t.Tasks - t.Done - t.Dropped), p.bi("in_flight")},
		kv{fmt.Sprint(d.Decisions), p.bi("decisions")},
	)
	cw := (pCW - ip(0.3)) / 3
	for i, r := range list {
		x := pM + i*(cw+ip(0.15))
		s.box(x, ip(3.0), cw, ip(2.55), cSurface)
		s.box(x+ip(0.2), ip(3.2), ip(0.26), ip(0.26), r.color)
		s.text(x+ip(0.54), ip(3.2), cw-ip(0.7), ip(0.24), 900, true, cFaint, fmt.Sprint(i+1))
		s.text(x+ip(0.2), ip(3.6), cw-ip(0.4), ip(0.5), 1150, true, cInk, clip(r.title, 36))
		s.text(x+ip(0.2), ip(4.15), cw-ip(0.4), ip(0.7), 900, false, cMuted, clip(r.desc, 70))
		meta := strings.Join(r.meta, " · ")
		s.text(x+ip(0.2), ip(5.2), cw-ip(0.4), ip(0.24), 800, false, cFaint, clip(meta, 50))
	}
	concl := "当前无延期与阻塞；完成在途任务后推进下一里程碑。"
	if t.Overdue+t.Blocked > 0 {
		concl = "存在延期或阻塞，需要优先处理；处理结论记入决策。"
	}
	if langOf(d) == "en" {
		concl = "Nothing overdue or blocked; close open work, then move to the next milestone."
		if t.Overdue+t.Blocked > 0 {
			concl = "Overdue or blocked work needs a decision first; record the outcome as a decision."
		}
	}
	s.box(pM, ip(5.85), pCW, ip(0.72), cSurface)
	s.box(pM, ip(5.85), ip(0.04), ip(0.72), cAccent)
	s.text(pM+ip(0.3), ip(5.98), ip(8.6), ip(0.3), 1050, true, cAccentDeep, p.t("conclusion"))
	s.text(pM+ip(1.65), ip(5.98), ip(8.4), ip(0.42), 1000, false, cInk, concl)
	return []*slide{s}
}

func (p *paper) teamPages() []*slide {
	var out []*slide
	for _, t := range p.d.Teams {
		if len(out) == 6 {
			break
		}
		if len(t.Members) == 0 {
			continue
		}
		s := &slide{}
		s.bg(cBg)
		p.head(s, p.bi("team"), t.ID+" · "+clip(t.Goal, 46), "")
		status := p.t(t.Status)
		s.text(pM, ip(1.4), pCW, ip(0.24), 900, false, cMuted,
			fmt.Sprintf("%s · %s %s · %s · %s", status, p.t("mode"), t.Mode, strings.Join(stageNames(t.Pipeline, p.l), " → "), t.Branch))
		p.stats(s, ip(1.75),
			kv{fmt.Sprint(t.Tasks), p.bi("tasks")},
			kv{fmt.Sprint(t.Merged), p.bi("merged")},
			kv{fmt.Sprint(t.Changes), p.bi("sent_back")},
			kv{fmt.Sprint(len(t.Members) - 1), p.bi("members")},
		)
		// tasks per pipeline stage
		if t.Tasks > 0 {
			x := pM
			var parts []string
			for _, sc := range t.Stages {
				w := pCW * sc.N / t.Tasks
				s.box(x, ip(2.74), w, ip(0.09), stageColor(sc.Stage))
				x += w
				parts = append(parts, fmt.Sprintf("%s %d", p.l.St(sc.Stage), sc.N))
			}
			s.text(pM, ip(2.86), pCW, ip(0.2), 800, false, cFaint, strings.Join(parts, "   ·   "))
		}
		s.box(pM, ip(3.08), pCW, ip(3.5), cSurface)
		y := ip(3.2)
		s.text(pM+ip(0.24), y, ip(1.4), ip(0.2), 800, true, cFaint, p.bi("member"))
		s.text(pM+ip(1.8), y, ip(1.2), ip(0.2), 800, true, cFaint, p.bi("role"))
		s.text(pM+ip(3.2), y, ip(2.4), ip(0.2), 800, true, cFaint, p.bi("agent_model"))
		s.text(pM+ip(6.0), y, ip(0.9), ip(0.2), 800, true, cFaint, p.t("sess"))
		s.text(pM+ip(7.0), y, ip(1.0), ip(0.2), 800, true, cFaint, p.t("time"))
		s.text(pM+ip(8.2), y, ip(1.0), ip(0.2), 800, true, cFaint, p.t("submits"))
		s.text(pM+ip(9.3), y, ip(1.0), ip(0.2), 800, true, cFaint, p.t("approves"))
		s.text(pM+ip(10.4), y, ip(1.0), ip(0.2), 800, true, cFaint, p.t("sent_back"))
		y += ip(0.3)
		for _, m := range t.Members {
			s.text(pM+ip(0.24), y, ip(1.45), ip(0.24), 900, true, cInk, clip(m.ID, 18))
			s.text(pM+ip(1.8), y, ip(1.3), ip(0.24), 850, false, cMuted, p.l.St(m.Role))
			s.text(pM+ip(3.2), y, ip(2.6), ip(0.24), 850, false, cMuted, clip(agentModel(m), 30))
			s.text(pM+ip(6.0), y, ip(0.8), ip(0.24), 850, false, cInk, fmt.Sprint(m.Sessions))
			s.text(pM+ip(7.0), y, ip(0.9), ip(0.24), 850, false, cMuted, fmtMinutes(m.Minutes))
			s.text(pM+ip(8.2), y, ip(0.9), ip(0.24), 850, false, cMuted, fmt.Sprint(m.Submits))
			s.text(pM+ip(9.3), y, ip(0.9), ip(0.24), 850, false, cMuted, fmt.Sprint(m.Approves))
			s.text(pM+ip(10.4), y, ip(0.9), ip(0.24), 850, false, cMuted, fmt.Sprint(m.Changes))
			y += ip(0.42)
			if y > ip(6.2) {
				break
			}
		}
		out = append(out, s)
	}
	return out
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

func humanTokens(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
}

// pptxEsc makes text safe inside a slide's XML.
func pptxEsc(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// --- the OPC package --------------------------------------------------------

const (
	nsA = `http://schemas.openxmlformats.org/drawingml/2006/main`
	nsR = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
	nsP = `http://schemas.openxmlformats.org/presentationml/2006/main`
)

func pptxContentTypes(slides int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>
<Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>
<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>
<Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>
<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>
`)
	for i := 1; i <= slides; i++ {
		fmt.Fprintf(&b, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`+"\n", i)
	}
	b.WriteString("</Types>")
	return b.String()
}

func pptxRootRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>
</Relationships>`
}

func pptxCore(d *Data) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
<dc:title>%s</dc:title><dc:creator>%s</dc:creator><cp:lastModifiedBy>wd2law</cp:lastModifiedBy>
</cp:coreProperties>`, pptxEsc(d.Project+" · wd2law report"), pptxEsc(d.GeneratedBy))
}

func pptxApp() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>wd2law</Application></Properties>`
}

func pptxPresentation(slides int) string {
	var ids strings.Builder
	for i := 1; i <= slides; i++ {
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%d"/>`, 255+i, i+1)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:presentation xmlns:a="%s" xmlns:r="%s" xmlns:p="%s" saveSubsetFonts="1">
<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>
<p:sldIdLst>%s</p:sldIdLst>
<p:sldSz cx="%d" cy="%d"/><p:notesSz cx="6858000" cy="9144000"/>
</p:presentation>`, nsA, nsR, nsP, ids.String(), emuW, emuH)
}

func pptxPresentationRels(slides int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/>
`)
	for i := 1; i <= slides; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`+"\n", i+1, i)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`+"\n", slides+2)
	b.WriteString("</Relationships>")
	return b.String()
}

func pptxMaster() string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldMaster xmlns:a="%s" xmlns:r="%s" xmlns:p="%s">
<p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>
<p:txStyles><p:titleStyle/><p:bodyStyle/><p:otherStyle/></p:txStyles>
</p:sldMaster>`, nsA, nsR, nsP)
}

func pptxMasterRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>
</Relationships>`
}

func pptxLayout() string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldLayout xmlns:a="%s" xmlns:r="%s" xmlns:p="%s" type="blank" preserve="1">
<p:cSld name="Blank"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree></p:cSld>
<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`, nsA, nsR, nsP)
}

func pptxLayoutRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>
</Relationships>`
}

func pptxSlideRels() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>
</Relationships>`
}

func pptxTheme() string {
	solid := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<a:theme xmlns:a="%s" name="wd2law"><a:themeElements>
<a:clrScheme name="wd2law">
<a:dk1><a:srgbClr val="0E1729"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
<a:dk2><a:srgbClr val="5A6B85"/></a:dk2><a:lt2><a:srgbClr val="F7F8FA"/></a:lt2>
<a:accent1><a:srgbClr val="4F46E5"/></a:accent1><a:accent2><a:srgbClr val="0E9F6E"/></a:accent2>
<a:accent3><a:srgbClr val="DC2626"/></a:accent3><a:accent4><a:srgbClr val="C2410C"/></a:accent4>
<a:accent5><a:srgbClr val="7C3AED"/></a:accent5><a:accent6><a:srgbClr val="0EA5E9"/></a:accent6>
<a:hlink><a:srgbClr val="4F46E5"/></a:hlink><a:folHlink><a:srgbClr val="7C3AED"/></a:folHlink>
</a:clrScheme>
<a:fontScheme name="wd2law"><a:majorFont><a:latin typeface="Calibri"/><a:ea typeface="微软雅黑"/><a:cs typeface=""/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/><a:ea typeface="微软雅黑"/><a:cs typeface=""/></a:minorFont></a:fontScheme>
<a:fmtScheme name="wd2law">
<a:fillStyleLst>%s%s%s</a:fillStyleLst>
<a:lnStyleLst><a:ln w="6350">%s</a:ln><a:ln w="12700">%s</a:ln><a:ln w="19050">%s</a:ln></a:lnStyleLst>
<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>
<a:bgFillStyleLst>%s%s%s</a:bgFillStyleLst>
</a:fmtScheme></a:themeElements><a:objectDefaults/><a:extraClrSchemeLst/></a:theme>`,
		nsA, solid, solid, solid, solid, solid, solid, solid, solid, solid)
}
