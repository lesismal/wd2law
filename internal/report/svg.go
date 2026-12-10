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
	"done": "#0E9F6E", "active": "#4F46E5", "doing": "#2563EB", "review": "#7C3AED",
	"todo": "#64748B", "planned": "#64748B", "blocked": "#C2410C", "late": "#DC2626", "dropped": "#64748B",
}

// svgStyle styles exported standalone SVGs (light theme); the HTML deck overrides via CSS variables.
const svgStyle = `<style>
.ax{stroke:var(--grid,#E5E9F0)}.lbl{fill:var(--fg,#0E1729);font:600 13px system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
.sm{fill:var(--muted,#5A6B85);font:12px system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
.big{fill:var(--fg,#0E1729);font:650 28px system-ui,-apple-system,sans-serif}
.track{stroke:var(--track,#EEF1F6)}.bg{fill:var(--card,#ffffff)}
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

// FlowSVG draws the milestone scorecard: one row per milestone with status,
// progress, delivery and slip. A vertical list reads far better than a metro
// line once there are more than a handful of milestones.
func FlowSVG(d *Data) string {
	l := Bi()
	n := len(d.Milestones)
	W := 1180
	H := 54 + n*38 + 12
	if n == 0 {
		H = 140
	}
	var b strings.Builder
	b.WriteString(svgOpen(W, H, l["timeline"]))
	if n == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="sm" text-anchor="middle">%s</text></svg>`, W/2, H/2, l["none"])
		return b.String()
	}
	head := func(x int, text string, anchor string) {
		fmt.Fprintf(&b, `<text x="%d" y="20" class="sm" text-anchor="%s" style="font-size:10.5px;letter-spacing:.08em;text-transform:uppercase;fill:#93A1B5">%s</text>`, x, anchor, e(text))
	}
	head(0, l["milestones"], "start")
	head(690, l["progress"], "start")
	head(905, l["due"], "start")
	head(1170, l["slip"], "end")
	fmt.Fprintf(&b, `<line x1="0" y1="30" x2="%d" y2="30" class="ax"/>`, W)
	for i, m := range d.Milestones {
		y := 50 + i*38
		col := statusColor[m.Status]
		if m.Overdue {
			col = statusColor["late"]
		}
		fmt.Fprintf(&b, `<line x1="0" y1="%d" x2="%d" y2="%d" stroke="#EEF1F6"/>`, y+18, W, y+18)
		fmt.Fprintf(&b, `<circle cx="6" cy="%d" r="4" fill="%s"/>`, y+5, col)
		fmt.Fprintf(&b, `<text x="20" y="%d" class="sm" style="font-family:ui-monospace,Menlo,monospace;font-size:11px;fill:#93A1B5">%s</text>`, y+9, e(m.ID))
		fmt.Fprintf(&b, `<text x="64" y="%d" class="lbl" style="font-size:13px">%s</text>`, y+9, e(trunc(m.Title, 34)))
		// progress bar
		fmt.Fprintf(&b, `<rect x="690" y="%d" width="100" height="5" rx="2.5" fill="#EEF1F6"/>`, y+1)
		fill := "#4F46E5"
		if m.Status == "done" {
			fill = statusColor["done"]
		}
		fmt.Fprintf(&b, `<rect x="690" y="%d" width="%.0f" height="5" rx="2.5" fill="%s"/>`, y+1, 100*m.Percent/100, fill)
		fmt.Fprintf(&b, `<text x="802" y="%d" class="sm" style="font-size:11px">%.0f%% · %d/%d</text>`, y+9, m.Percent, m.Done, m.Total)
		due := m.Due
		if due == "" {
			due = "—"
		}
		fmt.Fprintf(&b, `<text x="905" y="%d" class="sm" style="font-size:11.5px">%s</text>`, y+9, e(due))
		tag := l.S(m.Status)
		tc := col
		switch {
		case m.Status != "done":
			tag = l.S(m.Status)
		case m.SlipDays < 0:
			tag = fmt.Sprintf("%s %d%s", l["early"], -m.SlipDays, l["d"])
			tc = statusColor["done"]
		case m.SlipDays > 0:
			tag = fmt.Sprintf("%s %d%s", l["late"], m.SlipDays, l["d"])
			tc = statusColor["late"]
		default:
			tag = l["on_time"]
			tc = "#93A1B5"
		}
		fmt.Fprintf(&b, `<text x="1170" y="%d" text-anchor="end" class="sm" style="font-size:11.5px;font-weight:600;fill:%s">%s</text>`, y+9, tc, e(tag))
	}
	b.WriteString("</svg>")
	return b.String()
}

// GanttSVG draws the schedule as due-vs-finished dumbbells: the vertical
// tick is the planned due date, the dot is the actual finish (or today for
// open work), and the connector shows early vs late. It covers the active
// milestone, which is what a reader can act on.
func GanttSVG(d *Data, from, to int) string {
	l := Bi()
	pick := d.Tasks
	title := l["gantt"]
	if m := activeMilestone(d.Milestones); m != nil {
		var own []TaskRow
		for _, r := range d.Tasks {
			if r.Milestone == m.ID {
				own = append(own, r)
			}
		}
		if len(own) > 0 {
			pick, title = own, m.ID+" · "+l["gantt"]
		}
	}
	var rows []TaskRow
	for _, r := range pick {
		if r.Due != "" || r.FinishedAt != "" || r.StartedAt != "" {
			rows = append(rows, r)
		}
	}
	if len(rows) > 14 {
		rows = rows[:14]
	}
	W := 1180
	top, rowH := 46, 34
	H := top + rowH*len(rows) + 40
	if H < 180 {
		H = 180
	}
	left, right := 460, 40
	today, _ := time.ParseInLocation("2006-01-02", d.Today, store.Zone())
	lo, hi := today, today
	for _, r := range rows {
		for _, ts := range []string{r.Due, r.FinishedAt, r.StartedAt} {
			t, ok := dateOf(ts)
			if !ok {
				continue
			}
			if t.Before(lo) {
				lo = t
			}
			if t.After(hi) {
				hi = t
			}
		}
	}
	lo = lo.AddDate(0, 0, -2)
	hi = hi.AddDate(0, 0, 2)
	if hi.Sub(lo).Hours() < 24*14 {
		hi = lo.AddDate(0, 0, 14)
	}
	span := hi.Sub(lo).Hours() / 24
	px := func(t time.Time) float64 {
		return float64(left) + (t.Sub(lo).Hours()/24)/span*float64(W-left-right)
	}
	var b strings.Builder
	b.WriteString(svgOpen(W, H, title))
	fmt.Fprintf(&b, `<text x="0" y="22" class="lbl" style="font-size:16px;font-weight:650">%s</text>`, e(title))
	// axis: six evenly spaced ticks
	for i := 0; i < 6; i++ {
		t := lo.AddDate(0, 0, int(span)*i/5)
		x := px(t)
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="sm" text-anchor="middle" style="font-size:10.5px;fill:#93A1B5">%s</text>`, x, top-8, t.Format("01-02"))
	}
	fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" class="ax"/>`, left, top-2, W-right, top-2)
	tx := px(today)
	fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="#4F46E5" stroke-width="1.5" stroke-dasharray="4 4" opacity=".55"/>`, tx, top, tx, H-26)
	fmt.Fprintf(&b, `<text x="%.1f" y="%d" class="sm" text-anchor="middle" style="font-size:10px;fill:#4F46E5">%s</text>`, tx, H-8, l["today"])
	for i, r := range rows {
		y := top + i*rowH + rowH/2
		fin, hasFin := dateOf(r.FinishedAt)
		due, hasDue := dateOf(r.Due)
		doing := r.Status != "done" && r.Status != "dropped"
		dot, hasDot := fin, hasFin
		if !hasDot && doing {
			dot, hasDot = today, true
		}
		if hasDue && hasDot {
			x1, x2 := px(dot), px(due)
			col := statusColor["done"]
			if doing {
				col = statusColor["doing"]
			} else if r.SlipDays > 0 {
				col = statusColor["late"]
			}
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="%s" stroke-width="2" opacity=".45"/>`, x1, y, x2, y, col)
		}
		if hasDue {
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="#5A6B85" stroke-width="2" opacity=".45"/>`, px(due), y-5, px(due), y+5)
		}
		if hasDot {
			col := statusColor["done"]
			if doing {
				col = statusColor["doing"]
			}
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%d" r="4.5" fill="%s"/>`, px(dot), y, col)
		}
		fmt.Fprintf(&b, `<text x="10" y="%d" class="sm" style="font-family:ui-monospace,Menlo,monospace;font-size:10.5px;fill:#93A1B5">%s</text>`, y+4, e(r.ID))
		fmt.Fprintf(&b, `<text x="70" y="%d" class="lbl" style="font-size:12.5px">%s</text>`, y+4, e(trunc(r.Title, 30)))
		tag, tc := "", "#93A1B5"
		switch {
		case doing:
			tag, tc = l["in_progress"], statusColor["doing"]
		case !hasDue:
			tag = l["no_due"]
		case r.SlipDays < 0:
			tag, tc = fmt.Sprintf("%s %d%s", l["early"], -r.SlipDays, l["d"]), statusColor["done"]
		case r.SlipDays > 0:
			tag, tc = fmt.Sprintf("%s %d%s", l["late"], r.SlipDays, l["d"]), statusColor["late"]
		default:
			tag = l["on_time"]
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" class="sm" style="font-size:11px;font-weight:600;fill:%s">%s</text>`, W-10, y+4, tc, e(tag))
	}
	// legend
	fmt.Fprintf(&b, `<circle cx="8" cy="%d" r="4" fill="#4F46E5"/><text x="18" y="%d" class="sm" style="font-size:10.5px">%s</text>`, H-12, H-8, e(l["finish"]))
	fmt.Fprintf(&b, `<line x1="150" y1="%d" x2="150" y2="%d" stroke="#5A6B85" stroke-width="2" opacity=".45"/><text x="158" y="%d" class="sm" style="font-size:10.5px">%s</text>`, H-17, H-7, H-8, e(l["due"]))
	b.WriteString("</svg>")
	return b.String()
}

// BurnSVG draws remaining work vs the ideal line.
func BurnSVG(d *Data) string {
	l := Bi()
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
	fmt.Fprintf(&b, `<path d="%s" fill="#94A3B8" opacity=".10"/>`, area)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#94A3B8" stroke-width="2" stroke-dasharray="6 5"/>`, path(func(p Point) float64 { return p.Ideal }))
	rem := path(func(p Point) float64 { return float64(p.Remaining) })
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#4F46E5" stroke-width="4" stroke-linejoin="round" stroke-linecap="round" class="draw"/>`, rem)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#0E9F6E" stroke-width="3" stroke-linejoin="round" class="draw"/>`, path(func(p Point) float64 { return float64(p.Done) }))
	last := pts[n-1]
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="6" fill="#4F46E5"/>`, px(n-1), py(float64(last.Remaining)))
	lg := []struct{ c, t, dash string }{{"#3b82f6", l["remaining"], ""}, {"#10b981", l["done"], ""}, {"#94a3b8", l["ideal"], ` stroke-dasharray="6 5"`}}
	for i, g := range lg {
		x := left + 10 + i*170
		fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-width="3"%s/><text x="%d" y="%d" class="sm">%s</text>`, x, H-10, x+24, H-10, g.c, g.dash, x+30, H-5, g.t)
	}
	b.WriteString("</svg>")
	return b.String()
}

// DonutSVG shows the task status split with the completion % in the middle.
func DonutSVG(d *Data) string {
	l := Bi()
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
	l := Bi()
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
		col := "#4F46E5"
		icon := "●"
		if c.Kind == "agent" {
			col = "#7C3AED"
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

var agentPalette = []string{"#4F46E5", "#0EA5E9", "#C2410C", "#DB2777", "#0E9F6E", "#2563EB", "#DC2626"}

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
	l := Bi()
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
