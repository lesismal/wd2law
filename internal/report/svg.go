package report

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// Status colors shared by every chart.
var statusColor = map[string]string{
	"done": "#10b981", "active": "#3b82f6", "doing": "#3b82f6", "review": "#8b5cf6",
	"todo": "#94a3b8", "planned": "#94a3b8", "blocked": "#f59e0b", "late": "#ef4444", "dropped": "#64748b",
}

// svgStyle styles exported standalone SVGs (light theme); the HTML deck overrides via CSS variables.
const svgStyle = `<style>
.ax{stroke:var(--grid,#e2e8f0)}.lbl{fill:var(--fg,#0f172a);font:600 15px system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
.sm{fill:var(--muted,#64748b);font:13px system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
.big{fill:var(--fg,#0f172a);font:800 34px system-ui,-apple-system,sans-serif}
.track{stroke:var(--track,#e2e8f0)}.bg{fill:var(--card,#ffffff)}
</style>`

func e(s string) string { return html.EscapeString(s) }

func svgOpen(w, h int, title string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s">`, w, h, w, h, e(title))
}

// Standalone wraps an SVG body for export as a file.
func Standalone(svg string) string {
	i := strings.Index(svg, ">")
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + svg[:i+1] + svgStyle +
		`<rect width="100%" height="100%" fill="#ffffff"/>` + svg[i+1:]
}

// trunc shortens s to about n wide characters (CJK counts 1, Latin 0.55).
func trunc(s string, n int) string {
	w := 0.0
	r := []rune(s)
	for i, c := range r {
		if c < 0x2E80 {
			w += 0.55
		} else {
			w++
		}
		if w > float64(n) {
			return string(r[:i]) + "…"
		}
	}
	return s
}

// FlowSVG draws milestones as a metro line: done → active (pulsing) → planned.
func FlowSVG(d *Data) string {
	l := L(d.Language)
	n := len(d.Milestones)
	W, H := 1180, 380
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["timeline"]))
	if n == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="sm" text-anchor="middle">%s</text></svg>`, W/2, H/2, l["none"])
		return b.String()
	}
	pad := 90
	step := 0.0
	if n > 1 {
		step = float64(W-2*pad) / float64(n-1)
	}
	x := func(i int) float64 {
		if n == 1 {
			return float64(W) / 2
		}
		return float64(pad) + step*float64(i)
	}
	y := 150.0
	// progress position along the line: through done milestones, partially into the active one
	prog := 0.0
	for i, m := range d.Milestones {
		switch m.Status {
		case "done":
			prog = x(i)
		case "active":
			prog = x(i)
			if i+1 < n {
				prog += step * m.Percent / 100 * 0.5
			}
		}
	}
	fmt.Fprintf(&b, `<defs><linearGradient id="gline" gradientUnits="userSpaceOnUse" x1="%.0f" y1="0" x2="%.0f" y2="0"><stop offset="0" stop-color="#10b981"/><stop offset="1" stop-color="#3b82f6"/></linearGradient>`+
		`<filter id="glow" x="-50%%" y="-50%%" width="200%%" height="200%%"><feGaussianBlur stdDeviation="6" result="b"/><feMerge><feMergeNode in="b"/><feMergeNode in="SourceGraphic"/></feMerge></filter></defs>`, x(0), math.Max(prog, x(0)+1))
	fmt.Fprintf(&b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" class="track" stroke-width="10" stroke-linecap="round"/>`, x(0), y, x(n-1), y)
	if prog > x(0) {
		fmt.Fprintf(&b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" stroke="url(#gline)" stroke-width="10" stroke-linecap="round" class="grow"/>`, x(0), y, prog, y)
	}
	for i, m := range d.Milestones {
		cx := x(i)
		col := statusColor[m.Status]
		if m.Overdue {
			col = statusColor["late"]
		}
		r := 26.0
		switch {
		case m.Status == "done":
			fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s"/>`, cx, y, r, col)
			fmt.Fprintf(&b, `<path d="M%.1f %.1f l8 8 l14 -16" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>`, cx-11, y+1)
		case m.Status == "active" || m.Overdue && m.Status != "planned":
			fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s" opacity=".35" class="pulse"/>`, cx, y, r+10, col)
			fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" class="bg" stroke="%s" stroke-width="5" filter="url(#glow)"/>`, cx, y, r, col)
			// progress arc
			c := 2 * math.Pi * (r - 7)
			fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" fill="none" stroke="%s" stroke-width="8" stroke-dasharray="%.1f %.1f" transform="rotate(-90 %.0f %.0f)"/>`,
				cx, y, r-7, col, c*m.Percent/100, c, cx, y)
		default:
			dash := ""
			if m.Status == "dropped" {
				dash = ` stroke-dasharray="4 4"`
			}
			fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" class="bg" stroke="%s" stroke-width="4"%s/>`, cx, y, r-4, col, dash)
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="sm" text-anchor="middle" font-weight="700" style="font-size:15px">%s</text>`, cx, y-50, e(m.ID))
		maxc := 14
		if n > 5 {
			maxc = 8
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="lbl" text-anchor="middle" style="font-size:19px">%s</text>`, cx, y+64, e(trunc(m.Title, maxc)))
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="big" text-anchor="middle" fill="%s" style="fill:%s;font-size:32px">%.0f%%</text>`, cx, y+104, col, col, m.Percent)
		sub := fmt.Sprintf("%d/%d", m.Done, m.Total)
		if m.Due != "" {
			sub += " · " + m.Due[5:]
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="sm" text-anchor="middle" style="font-size:15px">%s</text>`, cx, y+130, e(sub))
		tag := l.S(m.Status)
		if m.Overdue {
			tag = fmt.Sprintf("%s %d%s", l["late"], m.SlipDays, l["d"])
		} else if m.Status == "done" && m.SlipDays != 0 {
			if m.SlipDays > 0 {
				tag = fmt.Sprintf("%s %d%s", l["late"], m.SlipDays, l["d"])
			} else {
				tag = fmt.Sprintf("%s %d%s", l["early"], -m.SlipDays, l["d"])
			}
		}
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="sm" text-anchor="middle" style="fill:%s;font-size:15px;font-weight:700">%s</text>`, cx, y+154, col, e(tag))
		if m.Owner != "" {
			fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="sm" text-anchor="middle" style="font-size:15px">@%s</text>`, cx, y-74, e(trunc(m.Owner, 14)))
		}
	}
	b.WriteString("</svg>")
	return b.String()
}

// GanttSVG draws plan (light) vs actual (solid) bars for rows [from, to).
func GanttSVG(d *Data, from, to int) string {
	l := L(d.Language)
	rows := d.Tasks
	if to > len(rows) {
		to = len(rows)
	}
	rows = rows[from:to]
	today, _ := time.ParseInLocation("2006-01-02", d.Today, store.Zone())
	// date range across all tasks so pages share the same axis
	var lo, hi time.Time
	span := func(ts string) {
		t, ok := dateOf(ts)
		if !ok {
			return
		}
		if lo.IsZero() || t.Before(lo) {
			lo = t
		}
		if hi.IsZero() || t.After(hi) {
			hi = t
		}
	}
	for _, r := range d.Tasks {
		span(r.PlannedStart)
		span(r.Due)
		span(r.StartedAt)
		span(r.FinishedAt)
	}
	span(d.Today)
	if lo.IsZero() {
		lo, hi = today, today
	}
	lo = lo.AddDate(0, 0, -1)
	hi = hi.AddDate(0, 0, 2)
	W := 1180
	left, right := 330, 20
	rowH := 34
	top := 40
	H := top + rowH*len(rows) + 30
	if H < 200 {
		H = 200
	}
	totalDays := hi.Sub(lo).Hours() / 24
	px := func(t time.Time) float64 {
		return float64(left) + (t.Sub(lo).Hours()/24)/totalDays*float64(W-left-right)
	}
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["gantt"]))
	// ticks
	stepDays := int(math.Ceil(totalDays / 10))
	if stepDays < 1 {
		stepDays = 1
	}
	for t := lo; !t.After(hi); t = t.AddDate(0, 0, stepDays) {
		xx := px(t)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" class="ax"/>`, xx, top-8, xx, H-20)
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="sm" text-anchor="middle">%s</text>`, xx, top-14, t.Format("01-02"))
	}
	for i, r := range rows {
		y := top + i*rowH
		col := statusColor[r.Status]
		if r.Overdue {
			col = statusColor["late"]
		}
		fmt.Fprintf(&b, `<circle cx="12" cy="%d" r="5" fill="%s"/>`, y+rowH/2, col)
		fmt.Fprintf(&b, `<text x="24" y="%d" class="sm" font-weight="700">%s</text>`, y+rowH/2+5, e(r.ID))
		fmt.Fprintf(&b, `<text x="98" y="%d" class="lbl" style="font-size:14px">%s</text>`, y+rowH/2+5, e(trunc(r.Title, 17)))
		ps, okS := dateOf(r.PlannedStart)
		pe, okE := dateOf(r.Due)
		as, okAS := dateOf(r.StartedAt)
		if okE && !okS {
			if okAS && as.Before(pe) {
				ps, okS = as, true
			} else {
				ps, okS = pe.AddDate(0, 0, -1), true
			}
		}
		if okS && okE && !pe.Before(ps) {
			x1, x2 := px(ps), px(pe.AddDate(0, 0, 1))
			fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="%.1f" height="10" rx="5" fill="%s" opacity=".42"/>`, x1, y+6, x2-x1, col)
		}
		if okAS {
			ae := today
			if fe, ok := dateOf(r.FinishedAt); ok {
				ae = fe
			}
			x1, x2 := px(as), px(ae.AddDate(0, 0, 1))
			fmt.Fprintf(&b, `<rect x="%.1f" y="%d" width="%.1f" height="12" rx="6" fill="%s" class="grow" style="animation-delay:%dms"/>`, x1, y+18, x2-x1, col, i*40)
		}
		if !okS && !okAS && !okE {
			fmt.Fprintf(&b, `<text x="%d" y="%d" class="sm">—</text>`, left+6, y+rowH/2+5)
		}
	}
	tx := px(today)
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="#ef4444" stroke-width="2" stroke-dasharray="5 4"/>`, tx, top-8, tx, H-20)
	fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="sm" text-anchor="middle" style="fill:#ef4444;font-weight:700">%s</text>`, tx, H-4, l["today"])
	// legend
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="22" height="9" rx="4" fill="#94a3b8" opacity=".35"/><text x="%d" y="%d" class="sm">%s</text>`, 24, H-14, 52, H-5, l["plan"])
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="22" height="10" rx="5" fill="#3b82f6"/><text x="%d" y="%d" class="sm">%s</text>`, 110, H-14, 138, H-5, l["actual_bar"])
	b.WriteString("</svg>")
	return b.String()
}

// BurnSVG draws remaining work vs the ideal line.
func BurnSVG(d *Data) string {
	l := L(d.Language)
	W, H := 760, 400
	left, right, top, bottom := 56, 20, 24, 48
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["burn"]))
	pts := d.Burn
	if len(pts) == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="sm" text-anchor="middle">%s</text></svg>`, W/2, H/2, l["none"])
		return b.String()
	}
	maxV := 1
	for _, p := range pts {
		if p.Scope > maxV {
			maxV = p.Scope
		}
	}
	n := len(pts)
	px := func(i int) float64 {
		if n == 1 {
			return float64(left+W-right) / 2
		}
		return float64(left) + float64(i)/float64(n-1)*float64(W-left-right)
	}
	py := func(v float64) float64 { return float64(top) + (1-v/float64(maxV))*float64(H-top-bottom) }
	for k := 0; k <= 4; k++ {
		v := float64(maxV) * float64(k) / 4
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" class="ax"/><text x="%d" y="%.1f" class="sm" text-anchor="end">%.0f</text>`,
			left, py(v), W-right, py(v), left-8, py(v)+4, v)
	}
	labelEvery := int(math.Ceil(float64(n) / 6))
	for i, p := range pts {
		if i%labelEvery == 0 || i == n-1 {
			fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="sm" text-anchor="middle">%s</text>`, px(i), H-bottom+22, p.Date[5:])
		}
	}
	path := func(get func(Point) float64) string {
		var sb strings.Builder
		for i, p := range pts {
			c := "L"
			if i == 0 {
				c = "M"
			}
			fmt.Fprintf(&sb, "%s%.1f %.1f ", c, px(i), py(get(p)))
		}
		return sb.String()
	}
	// scope area + done area
	area := path(func(p Point) float64 { return float64(p.Scope) }) + fmt.Sprintf("L%.1f %.1f L%.1f %.1f Z", px(n-1), py(0), px(0), py(0))
	fmt.Fprintf(&b, `<path d="%s" fill="#94a3b8" opacity=".12"/>`, area)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#94a3b8" stroke-width="2" stroke-dasharray="6 5"/>`, path(func(p Point) float64 { return p.Ideal }))
	rem := path(func(p Point) float64 { return float64(p.Remaining) })
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#3b82f6" stroke-width="4" stroke-linejoin="round" stroke-linecap="round" class="draw"/>`, rem)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#10b981" stroke-width="3" stroke-linejoin="round" class="draw"/>`, path(func(p Point) float64 { return float64(p.Done) }))
	last := pts[n-1]
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="6" fill="#3b82f6"/>`, px(n-1), py(float64(last.Remaining)))
	lg := []struct{ c, t, dash string }{{"#3b82f6", l["remaining"], ""}, {"#10b981", l["done"], ""}, {"#94a3b8", l["ideal"], ` stroke-dasharray="6 5"`}}
	for i, g := range lg {
		x := left + 10 + i*120
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="3"%s/><text x="%d" y="%d" class="sm">%s</text>`, x, H-10, x+24, H-10, g.c, g.dash, x+30, H-5, g.t)
	}
	b.WriteString("</svg>")
	return b.String()
}

// DonutSVG shows the task status split with the completion % in the middle.
func DonutSVG(d *Data) string {
	l := L(d.Language)
	t := d.Totals
	W, H := 360, 400
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["progress"]))
	parts := []struct {
		k string
		v int
	}{{"done", t.Done}, {"review", t.Review}, {"doing", t.Doing}, {"blocked", t.Blocked}, {"todo", t.Todo}}
	total := 0
	for _, p := range parts {
		total += p.v
	}
	cx, cy, r := 180.0, 160.0, 120.0
	c := 2 * math.Pi * r
	fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" fill="none" class="track" stroke-width="34"/>`, cx, cy, r)
	off := 0.0
	for _, p := range parts {
		if p.v == 0 || total == 0 {
			continue
		}
		seg := c * float64(p.v) / float64(total)
		fmt.Fprintf(&b, `<circle cx="%.0f" cy="%.0f" r="%.0f" fill="none" stroke="%s" stroke-width="34" stroke-dasharray="%.2f %.2f" stroke-dashoffset="%.2f" transform="rotate(-90 %.0f %.0f)"/>`,
			cx, cy, r, statusColor[p.k], math.Max(seg-2, 0.5), c, -off, cx, cy)
		off += seg
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="big" text-anchor="middle" style="font-size:52px">%.0f%%</text>`, cx, cy+12, t.Percent)
	fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="sm" text-anchor="middle">%d/%d %s</text>`, cx, cy+40, t.Done, t.Tasks-t.Dropped, l["done"])
	x := 14
	for _, p := range parts {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="6" fill="%s"/><text x="%d" y="%d" class="sm">%s %d</text>`, x+6, 330, statusColor[p.k], x+16, 335, l.S(p.k), p.v)
		x += 70
	}
	b.WriteString("</svg>")
	return b.String()
}

// PeopleSVG draws horizontal bars of tasks done and hours, people and agents grouped.
func PeopleSVG(d *Data) string {
	l := L(d.Language)
	rows := d.People
	if len(rows) > 12 {
		rows = rows[:12]
	}
	W := 1180
	rowH := 40
	H := 60 + rowH*len(rows) + 64
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["people"]))
	if len(rows) == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="40" class="sm" text-anchor="middle">%s</text></svg>`, W/2, l["none"])
		return b.String()
	}
	maxT, maxM := 1, 1
	for _, c := range rows {
		if c.TasksDone > maxT {
			maxT = c.TasksDone
		}
		if c.Minutes > maxM {
			maxM = c.Minutes
		}
	}
	colL, barW := 250, 400
	fmt.Fprintf(&b, `<text x="%d" y="30" class="sm" font-weight="700">%s</text><text x="%d" y="30" class="sm" font-weight="700">%s</text>`, colL, l["tasks_done"], colL+barW+80, l["hours"])
	kind := ""
	y := 50
	for i, c := range rows {
		if c.Kind != kind {
			kind = c.Kind
			fmt.Fprintf(&b, `<text x="0" y="%d" class="sm" font-weight="700" style="text-transform:uppercase;letter-spacing:.08em">%s</text>`, y+10, l[kind])
			y += 22
		}
		col := "#3b82f6"
		icon := "●"
		if c.Kind == "agent" {
			col = "#8b5cf6"
			icon = "◆"
		}
		fmt.Fprintf(&b, `<text x="0" y="%d" class="lbl"><tspan style="fill:%s">%s</tspan> %s</text>`, y+20, col, icon, e(trunc(c.Name, 20)))
		w1 := float64(barW) * float64(c.TasksDone) / float64(maxT)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="18" rx="9" class="track" style="fill:var(--track,#e2e8f0)"/><rect x="%d" y="%d" width="%.1f" height="18" rx="9" fill="%s" class="grow" style="animation-delay:%dms"/>`,
			colL, y+6, barW, colL, y+6, math.Max(w1, 0), col, i*60)
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="lbl">%d</text>`, colL+barW+12, y+20, c.TasksDone)
		w2 := float64(barW) * float64(c.Minutes) / float64(maxM)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="18" rx="9" style="fill:var(--track,#e2e8f0)"/><rect x="%d" y="%d" width="%.1f" height="18" rx="9" fill="%s" opacity=".55" class="grow" style="animation-delay:%dms"/>`,
			colL+barW+80, y+6, barW, colL+barW+80, y+6, w2, col, i*60+30)
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="lbl">%.1f</text>`, colL+2*barW+92, y+20, float64(c.Minutes)/60)
		y += rowH
	}
	b.WriteString("</svg>")
	return b.String()
}

var agentPalette = []string{"#8b5cf6", "#06b6d4", "#f59e0b", "#ec4899", "#10b981", "#3b82f6", "#ef4444"}

// AgentColors assigns stable colors to agents in order of usage.
func AgentColors(t *TokenStats) map[string]string {
	m := map[string]string{}
	for i, r := range t.ByAgent {
		m[r.Key] = agentPalette[i%len(agentPalette)]
	}
	return m
}

// TokensSVG draws tokens per day as bars stacked by agent.
func TokensSVG(d *Data) string {
	l := L(d.Language)
	W, H := 700, 330
	left, right, top, bottom := 56, 10, 16, 56
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["daily"]))
	t := d.Tokens
	if t == nil || len(t.Daily) == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="sm" text-anchor="middle">%s</text></svg>`, W/2, H/2, l["none"])
		return b.String()
	}
	days := t.Daily
	if len(days) > 31 {
		days = days[len(days)-31:]
	}
	var maxV int64 = 1
	for _, dd := range days {
		if dd.Total > maxV {
			maxV = dd.Total
		}
	}
	colors := AgentColors(t)
	py := func(v float64) float64 { return float64(top) + (1-v/float64(maxV))*float64(H-top-bottom) }
	for k := 0; k <= 4; k++ {
		v := float64(maxV) * float64(k) / 4
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" class="ax"/><text x="%d" y="%.1f" class="sm" text-anchor="end">%s</text>`,
			left, py(v), W-right, py(v), left-6, py(v)+4, humanTok(int64(v)))
	}
	slot := float64(W-left-right) / float64(len(days))
	bw := math.Min(slot*0.62, 46)
	every := int(math.Ceil(float64(len(days)) / 8))
	for i, dd := range days {
		x := float64(left) + slot*float64(i) + (slot-bw)/2
		acc := 0.0
		for _, a := range t.ByAgent {
			v := float64(dd.ByAgent[a.Key])
			if v == 0 {
				continue
			}
			y1, y2 := py(acc+v), py(acc)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" fill="%s" class="rise" style="animation-delay:%dms"/>`,
				x, y1, bw, math.Max(y2-y1, 1), colors[a.Key], i*30)
			acc += v
		}
		if i%every == 0 || i == len(days)-1 {
			fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="sm" text-anchor="middle">%s</text>`, x+bw/2, H-bottom+18, dd.Date[5:])
		}
	}
	x := left
	for _, a := range t.ByAgent {
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="12" height="12" rx="3" fill="%s"/><text x="%d" y="%d" class="sm">%s</text>`, x, H-16, colors[a.Key], x+18, H-6, e(a.Key))
		x += 30 + 8*len([]rune(a.Key))
	}
	b.WriteString("</svg>")
	return b.String()
}

func humanTok(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
