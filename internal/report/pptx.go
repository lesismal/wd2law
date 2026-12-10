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
	cInk    = "0E1729"
	cMuted  = "5A6B85"
	cAccent = "4F46E5"
	cOk     = "0E9F6E"
	cWarn   = "DC2626"
	cTrack  = "EEF1F6"
	cLine   = "E5E9F0"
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
	var out []string
	out = append(out, titleSlide(d).xml())
	if d.Compare != nil {
		out = append(out, compareSlide(d).xml())
	}
	out = append(out, milestoneSlide(d).xml())
	out = append(out, inflightSlide(d).xml())
	out = append(out, peopleSlide(d).xml())
	out = append(out, riskSlide(d).xml())
	if d.Tokens != nil {
		out = append(out, tokenSlide(d).xml())
	}
	return out
}

// header is the line every content slide starts with.
func header(s *slide, title string) {
	s.text(mgX, 380000, emuW-2*mgX, 700000, 3200, true, cInk, title)
	s.box(mgX, 1000000, emuW-2*mgX, 12000, cLine)
}

func titleSlide(d *Data) *slide {
	s := &slide{}
	s.text(mgX, 1500000, emuW-2*mgX, 900000, 4400, true, cInk, d.Project)
	s.text(mgX, 2450000, emuW-2*mgX, 500000, 2200, false, cMuted, "进度报告 / Progress report")
	t := d.Totals
	s.text(mgX, 3300000, emuW-2*mgX, 1300000, 2000, false, cInk,
		fmt.Sprintf("完成 %d/%d · %.0f%% / %d of %d done · %.0f%%", t.Done, t.Tasks-t.Dropped, t.Percent, t.Done, t.Tasks-t.Dropped, t.Percent),
		fmt.Sprintf("进行中 %d · 阻塞 %d · 超期 %d / doing %d · blocked %d · overdue %d", t.Doing+t.Review, t.Blocked, t.Overdue, t.Doing+t.Review, t.Blocked, t.Overdue))
	s.text(mgX, 5800000, emuW-2*mgX, 400000, 1300, false, cMuted,
		fmt.Sprintf("%s · %s · wd2law", d.Today, d.GeneratedBy))
	return s
}

func compareSlide(d *Data) *slide {
	s := &slide{}
	c := d.Compare
	header(s, "周期对比 / Period comparison")
	s.text(mgX, 1100000, emuW-2*mgX, 400000, 1500, false, cMuted,
		fmt.Sprintf("%s → %s  ·  %s → %s", c.Previous.Since, c.Previous.Until, c.Current.Since, c.Current.Until))
	rows := [][3]string{
		{"完成 / done", fmt.Sprint(c.Previous.Done), Delta(c.Previous.Done, c.Current.Done)},
		{"新增任务 / tasks added", fmt.Sprint(c.Previous.Added), Delta(c.Previous.Added, c.Current.Added)},
		{"会话 / sessions", fmt.Sprint(c.Previous.Sessions), Delta(c.Previous.Sessions, c.Current.Sessions)},
		{"超期 / overdue", fmt.Sprint(c.Previous.Overdue), Delta(c.Previous.Overdue, c.Current.Overdue)},
	}
	y := 1600000
	for _, r := range rows {
		s.text(mgX, y, int(4.0*emuIn), 380000, 1500, false, cInk, r[0])
		s.text(mgX+int(4.2*emuIn), y, int(1.2*emuIn), 380000, 1400, false, cMuted, r[1])
		s.text(mgX+int(5.6*emuIn), y, int(4.0*emuIn), 380000, 1400, true, cInk, r[2])
		y += 500000
	}
	return s
}

func milestoneSlide(d *Data) *slide {
	s := &slide{}
	header(s, "里程碑 / Milestones")
	y := 1150000
	barX := int64(mgX) + int64(1.9*emuIn)
	barW := int64(3.2 * emuIn)
	n := 0
	for _, m := range d.Milestones {
		if n == 9 {
			break
		}
		s.text(mgX, y, int(1.8*emuIn), 380000, 1400, true, cInk, m.ID)
		s.box(int(barX), y+90000, int(barW), 90000, cTrack)
		fill := int(float64(barW) * m.Percent / 100)
		if fill > 0 {
			s.box(int(barX), y+90000, fill, 90000, cAccent)
		}
		s.text(int(barX+barW)+120000, y, int(1.2*emuIn), 380000, 1400, false, cInk, fmt.Sprintf("%.0f%% %d/%d", m.Percent, m.Done, m.Total))
		s.text(int(barX+barW)+int(1.4*emuIn), y, int(4.2*emuIn), 380000, 1400, false, cMuted, clip(m.Title, 44))
		y += 500000
		n++
	}
	if n == 0 {
		s.text(mgX, y, emuW-2*mgX, 400000, 1600, false, cMuted, "没有里程碑 / no milestones")
	}
	return s
}

func inflightSlide(d *Data) *slide {
	s := &slide{}
	header(s, "进行中的工作 / In flight")
	y := 1150000
	n := 0
	for _, t := range d.Tasks {
		if t.Status != "doing" && t.Status != "review" && t.Status != "blocked" && !t.Overdue {
			continue
		}
		if n == 10 {
			break
		}
		color := cInk
		if t.Status == "blocked" || t.Overdue {
			color = cWarn
		}
		s.text(mgX, y, int(1.1*emuIn), 380000, 1400, true, color, t.Status)
		s.text(mgX+int(1.1*emuIn), y, int(1.4*emuIn), 380000, 1400, false, cMuted, t.ID)
		s.text(mgX+int(2.6*emuIn), y, int(7.4*emuIn), 380000, 1400, false, cInk, clip(t.Title, 56))
		who := t.Owner
		if who == "" && len(t.Assignees) > 0 {
			who = strings.Join(t.Assignees, ",")
		}
		if t.Due != "" {
			who += " · " + t.Due
		}
		s.text(mgX+int(10.1*emuIn), y, int(2.4*emuIn), 380000, 1200, false, cMuted, clip(who, 26))
		y += 470000
		n++
	}
	if n == 0 {
		s.text(mgX, y, emuW-2*mgX, 400000, 1600, false, cMuted, "没有进行中的工作 / nothing in flight")
	}
	return s
}

func peopleSlide(d *Data) *slide {
	s := &slide{}
	header(s, "贡献 / Contributions")
	y := 1150000
	n := 0
	for _, p := range d.People {
		if n == 9 {
			break
		}
		name := p.Name
		if name == "" {
			name = p.ID
		}
		s.text(mgX, y, int(4.4*emuIn), 380000, 1500, true, cInk, clip(name, 30))
		s.text(mgX+int(4.5*emuIn), y, int(2.0*emuIn), 380000, 1400, false, cMuted, p.Kind)
		s.text(mgX+int(6.6*emuIn), y, int(1.6*emuIn), 380000, 1400, false, cInk, fmt.Sprintf("%d 任务", p.TasksDone))
		s.text(mgX+int(8.2*emuIn), y, int(1.8*emuIn), 380000, 1400, false, cMuted, fmt.Sprintf("%d 会话", p.Sessions))
		s.text(mgX+int(10.0*emuIn), y, int(2.2*emuIn), 380000, 1400, false, cMuted, fmt.Sprintf("%.1fh", float64(p.Minutes)/60))
		y += 470000
		n++
	}
	if n == 0 {
		s.text(mgX, y, emuW-2*mgX, 400000, 1600, false, cMuted, "没有贡献记录 / no contributions yet")
	}
	return s
}

func riskSlide(d *Data) *slide {
	s := &slide{}
	header(s, "风险与等待 / Risks and waiting")
	var lines []string
	for _, t := range d.Tasks {
		if len(lines) == 9 {
			break
		}
		switch {
		case t.Overdue:
			lines = append(lines, fmt.Sprintf("超期 / overdue  %s %s (+%dd)", t.ID, clip(t.Title, 40), t.SlipDays))
		case t.Status == "blocked":
			lines = append(lines, fmt.Sprintf("阻塞 / blocked  %s %s", t.ID, clip(t.Title, 40)))
		case len(t.WaitingOn) > 0 && t.Status != "done":
			lines = append(lines, fmt.Sprintf("等待 / waiting  %s %s ← %s", t.ID, clip(t.Title, 32), strings.Join(t.WaitingOn, ",")))
		}
	}
	if len(lines) == 0 {
		lines = []string{"没有阻塞或超期的工作 / nothing blocked or overdue"}
	}
	s.text(mgX, 1150000, emuW-2*mgX, 4200000, 1500, false, cInk, lines...)
	return s
}

func tokenSlide(d *Data) *slide {
	s := &slide{}
	header(s, "Token 用量 / Token usage")
	tk := d.Tokens
	s.text(mgX, 1100000, emuW-2*mgX, 420000, 1600, true, cInk,
		fmt.Sprintf("总计 / total %s · %d 次调用 / calls", humanTokens(tk.Total.Total), tk.Total.N))
	var lines []string
	for _, r := range tk.ByPerson {
		if len(lines) == 8 {
			break
		}
		lines = append(lines, fmt.Sprintf("%s · %s · %d", clip(r.Key, 24), humanTokens(r.Total), r.N))
	}
	if len(lines) == 0 {
		for _, r := range tk.ByModel {
			if len(lines) == 8 {
				break
			}
			lines = append(lines, fmt.Sprintf("%s · %s · %d", clip(r.Key, 24), humanTokens(r.Total), r.N))
		}
	}
	if len(lines) == 0 {
		lines = []string{"没有用量记录 / no usage records"}
	}
	s.text(mgX, 1700000, emuW-2*mgX, 4000000, 1500, false, cInk, lines...)
	return s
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
		return fmt.Sprintf("%.2fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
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
<a:dk1><a:srgbClr val="1F2937"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>
<a:dk2><a:srgbClr val="374151"/></a:dk2><a:lt2><a:srgbClr val="F3F4F6"/></a:lt2>
<a:accent1><a:srgbClr val="2563EB"/></a:accent1><a:accent2><a:srgbClr val="16A34A"/></a:accent2>
<a:accent3><a:srgbClr val="DC2626"/></a:accent3><a:accent4><a:srgbClr val="D97706"/></a:accent4>
<a:accent5><a:srgbClr val="7C3AED"/></a:accent5><a:accent6><a:srgbClr val="0891B2"/></a:accent6>
<a:hlink><a:srgbClr val="2563EB"/></a:hlink><a:folHlink><a:srgbClr val="7C3AED"/></a:folHlink>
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
