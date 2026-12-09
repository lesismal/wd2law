package report

import (
	"fmt"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

const deckCSS = `
:root{--bg:#0a0f1f;--bg2:#0f1730;--card:#121b33;--fg:#e8edf7;--muted:#8d9ab5;--grid:#1e2a47;--track:#1e2a47;--line:#22304f;
--accent:%[1]s;--done:#10b981;--doing:#3b82f6;--review:#8b5cf6;--todo:#94a3b8;--blocked:#f59e0b;--late:#ef4444}
:root.light{--bg:#f4f7fc;--bg2:#eaf0fb;--card:#ffffff;--fg:#0f172a;--muted:#5b6b86;--grid:#e3e9f3;--track:#e6ebf4;--line:#dbe3f0}
*{box-sizing:border-box;margin:0;padding:0}
html,body{height:100%%;background:#05080f;font-family:system-ui,-apple-system,"PingFang SC","Hiragino Sans GB","Microsoft YaHei",sans-serif;color:var(--fg)}
:root.light body{background:#c9d3e4}
#stage{position:fixed;inset:0;display:grid;place-items:center;overflow:hidden}
.slide{position:absolute;width:1280px;height:720px;padding:56px 64px 48px;background:
radial-gradient(900px 500px at 105%% -10%%,color-mix(in srgb,var(--accent) 22%%,transparent),transparent 60%%),
radial-gradient(700px 420px at -10%% 110%%,color-mix(in srgb,var(--done) 14%%,transparent),transparent 60%%),
linear-gradient(160deg,var(--bg),var(--bg2));opacity:0;visibility:hidden;transition:opacity .45s ease;display:flex;flex-direction:column;overflow:hidden}
.slide.on{opacity:1;visibility:visible}
.eyebrow{font-size:14px;letter-spacing:.14em;text-transform:uppercase;color:var(--muted);font-weight:700;display:flex;gap:10px;align-items:center}
.eyebrow i{width:26px;height:3px;border-radius:2px;background:var(--accent);display:inline-block}
h1{font-size:64px;line-height:1.05;font-weight:850;letter-spacing:-.02em;margin:18px 0 10px}
h2{font-size:38px;font-weight:800;letter-spacing:-.01em;margin:10px 0 22px}
.sub{color:var(--muted);font-size:20px}
.grad{background:linear-gradient(90deg,var(--fg),color-mix(in srgb,var(--accent) 70%%,var(--fg)));-webkit-background-clip:text;background-clip:text;color:transparent}
.body{flex:1;min-height:0;display:flex;flex-direction:column}
.foot{position:absolute;left:64px;right:64px;bottom:20px;display:flex;justify-content:space-between;font-size:12px;color:var(--muted)}
.row{display:flex;gap:20px}
.card{background:color-mix(in srgb,var(--card) 88%%,transparent);border:1px solid var(--line);border-radius:18px;padding:20px 22px;backdrop-filter:blur(6px)}
.kpi{flex:1}.kpi b{display:block;font-size:46px;font-weight:850;letter-spacing:-.02em;line-height:1.1}
.kpi span{color:var(--muted);font-size:15px;font-weight:600}
.kpi .bar{height:6px;border-radius:3px;background:var(--track);margin-top:12px;overflow:hidden}
.kpi .bar>div{height:100%%;border-radius:3px}
svg{max-width:100%%;height:auto;display:block}
svg .ax{stroke:var(--grid)}svg .lbl{fill:var(--fg);font:600 15px system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
svg .sm{fill:var(--muted);font:13px system-ui,-apple-system,"PingFang SC","Microsoft YaHei",sans-serif}
svg .big{fill:var(--fg);font:850 34px system-ui,-apple-system,sans-serif}svg .track{stroke:var(--track)}svg .bg{fill:var(--card)}
table{width:100%%;border-collapse:separate;border-spacing:0;font-size:15px}
th{text-align:left;color:var(--muted);font-weight:700;font-size:12px;letter-spacing:.08em;text-transform:uppercase;padding:0 10px 10px;border-bottom:1px solid var(--line)}
td{padding:9px 10px;border-bottom:1px solid var(--line);white-space:nowrap}
td.t{white-space:normal;max-width:380px;font-weight:600}
.mono{font-variant-numeric:tabular-nums;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:13px}
.pill{display:inline-flex;align-items:center;gap:6px;padding:3px 10px;border-radius:999px;font-size:12px;font-weight:700;background:color-mix(in srgb,var(--c) 18%%,transparent);color:var(--c)}
.pill:before{content:"";width:7px;height:7px;border-radius:50%%;background:var(--c)}
.late{color:var(--late);font-weight:700}.early{color:var(--done);font-weight:700}
.risk{border-left:4px solid var(--c)}.risk h4{font-size:17px;margin-bottom:6px}.risk p{color:var(--muted);font-size:14px;line-height:1.5}
.grid2{display:grid;grid-template-columns:1fr 1fr;gap:16px}
ul.big{list-style:none;display:flex;flex-direction:column;gap:14px;font-size:22px;line-height:1.45}
ul.big li{padding-left:30px;position:relative}ul.big li:before{content:"";position:absolute;left:4px;top:.55em;width:12px;height:12px;border-radius:4px;background:var(--accent);transform:rotate(45deg)}
.legend{display:flex;gap:22px;color:var(--muted);font-size:14px;margin-top:16px}.legend span{display:flex;align-items:center;gap:8px}
.legend i{width:12px;height:12px;border-radius:50%%;display:inline-block}
.empty{color:var(--muted);font-size:20px;margin:auto}
#nav{position:fixed;left:0;right:0;bottom:0;height:4px;background:rgba(255,255,255,.06);z-index:9}
#nav>div{height:100%%;background:var(--accent);transition:width .35s ease}
#hint{position:fixed;right:16px;top:12px;color:#8d9ab5;font-size:12px;opacity:.7;z-index:9;font-family:system-ui;transition:opacity 1s}#hint.off{opacity:0}
.slide.on .grow{animation:grow 1s cubic-bezier(.2,.8,.2,1) both}
.slide.on .draw{stroke-dasharray:4000;animation:draw 2s ease both}
.slide .pulse{transform-box:fill-box;transform-origin:center;animation:pulse 1.8s ease-in-out infinite}
.slide.on .rise{animation:rise .7s ease both}
svg .grow{transform-box:fill-box;transform-origin:left center}
@keyframes grow{from{transform:scaleX(0)}to{transform:scaleX(1)}}
@keyframes draw{from{stroke-dashoffset:4000}to{stroke-dashoffset:0}}
@keyframes pulse{0%%,100%%{transform:scale(.85);opacity:.45}50%%{transform:scale(1.25);opacity:0}}
@keyframes rise{from{opacity:0;transform:translateY(18px)}to{opacity:1;transform:none}}
@media print{@page{size:1280px 720px;margin:0}html,body{background:none}#stage{position:static;display:block}
.slide{position:relative;opacity:1;visibility:visible;transform:none!important;page-break-after:always;break-after:page}#nav,#hint{display:none}
*{-webkit-print-color-adjust:exact;print-color-adjust:exact}}
`

const deckJS = `
(function(){var s=[].slice.call(document.querySelectorAll('.slide')),i=0,root=document.documentElement;
var st=localStorage.getItem('wd2law-theme');if(st==='light')root.classList.add('light');
function fit(){var k=Math.min(innerWidth/1280,innerHeight/720);s.forEach(function(x){x.style.transform='scale('+k+')'})}
function count(el){var to=parseFloat(el.dataset.to),d=+el.dataset.dec||0,t0=null;function f(t){t0=t0||t;var p=Math.min(1,(t-t0)/900),v=to*(1-Math.pow(1-p,3));el.textContent=v.toFixed(d)+(el.dataset.suf||'');if(p<1)requestAnimationFrame(f)}requestAnimationFrame(f)}
function go(n){i=Math.max(0,Math.min(s.length-1,n));s.forEach(function(x,k){x.classList.toggle('on',k===i)});
[].forEach.call(s[i].querySelectorAll('[data-to]'),count);document.querySelector('#nav>div').style.width=((i+1)/s.length*100)+'%';history.replaceState(null,'','#'+(i+1))}
addEventListener('keydown',function(e){var k=e.key;if(k==='ArrowRight'||k==='PageDown'||k===' '||k==='Enter')go(i+1);else if(k==='ArrowLeft'||k==='PageUp'||k==='Backspace')go(i-1);
else if(k==='Home')go(0);else if(k==='End')go(s.length-1);else if(k==='f'||k==='F'){document.fullscreenElement?document.exitFullscreen():root.requestFullscreen()}
else if(k==='t'||k==='T'){root.classList.toggle('light');localStorage.setItem('wd2law-theme',root.classList.contains('light')?'light':'dark')}else if(k==='p'||k==='P')print()});
addEventListener('click',function(e){if(e.target.closest('a'))return;go(e.clientX>innerWidth/3?i+1:i-1)});
setTimeout(function(){document.getElementById('hint').classList.add('off')},4000);addEventListener('resize',fit);fit();go((parseInt(location.hash.slice(1))||1)-1)})();
`

var pillVar = map[string]string{"done": "--done", "doing": "--doing", "active": "--doing", "review": "--review",
	"todo": "--todo", "planned": "--todo", "blocked": "--blocked", "dropped": "--todo", "running": "--doing", "closed": "--done",
	"idle": "--todo", "queued": "--blocked", "stopped": "--todo", "new": "--todo"}

func pill(l Labels, status string, overdue bool) string {
	v := pillVar[status]
	if v == "" {
		v = "--todo"
	}
	label := l.S(status)
	if overdue {
		v = "--late"
		label += " · " + l["overdue"]
	}
	return fmt.Sprintf(`<span class="pill" style="--c:var(%s)">%s</span>`, v, e(label))
}

type deck struct {
	b      strings.Builder
	d      *Data
	l      Labels
	n      int
	total  int
	footer string
}

func (k *deck) open(eyebrow, title string) {
	k.n++
	fmt.Fprintf(&k.b, `<section class="slide"><div class="eyebrow"><i></i>%s</div>`, e(eyebrow))
	if title != "" {
		fmt.Fprintf(&k.b, `<h2 class="rise">%s</h2>`, e(title))
	}
	k.b.WriteString(`<div class="body">`)
}

func (k *deck) close() {
	fmt.Fprintf(&k.b, `</div><div class="foot"><span>%s</span><span>%d / %%TOTAL%%</span></div></section>`, e(k.footer), k.n)
}

func kpiText(v, label, color string) string {
	return fmt.Sprintf(`<div class="card kpi rise" style="padding:14px 20px"><b style="color:%s;font-size:36px">%s</b><span>%s</span></div>`, color, e(v), e(label))
}

// barList renders a compact horizontal bar list of the top rows.
func barList(l Labels, title string, rows []usage.Row, names map[string]string, total int64, n int, color string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<div><div class="eyebrow" style="margin-bottom:8px"><i></i>%s</div>`, e(title))
	for i, r := range rows {
		if i == n {
			break
		}
		name := r.Key
		if v, ok := names[r.Key]; ok {
			name = v
		}
		if name == "-" {
			name = l["unattributed"]
		}
		p := share(r.Total, total)
		fmt.Fprintf(&b, `<div style="display:grid;grid-template-columns:130px 1fr 118px;gap:10px;align-items:center;font-size:14px;margin:4px 0">`+
			`<span style="font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">%s</span>`+
			`<div style="height:10px;border-radius:5px;background:var(--track);overflow:hidden"><div class="grow" style="height:100%%;width:%.1f%%;background:%s;border-radius:5px;transform-origin:left"></div></div>`+
			`<span class="mono" style="text-align:right">%s · %.0f%%</span></div>`, e(name), p, color, usage.Human(r.Total), p)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func slipHTML(l Labels, n int) string {
	switch {
	case n > 0:
		return fmt.Sprintf(`<span class="late">+%d</span>`, n)
	case n < 0:
		return fmt.Sprintf(`<span class="early">%d</span>`, n)
	}
	return ""
}

func kpi(value float64, dec int, suffix, label, color string, barPct float64) string {
	bar := ""
	if barPct >= 0 {
		bar = fmt.Sprintf(`<div class="bar"><div class="grow" style="width:%.1f%%;background:%s"></div></div>`, barPct, color)
	}
	return fmt.Sprintf(`<div class="card kpi rise"><b style="color:%s" data-to="%g" data-dec="%d" data-suf="%s">%.*f%s</b><span>%s</span>%s</div>`,
		color, value, dec, suffix, dec, value, suffix, e(label), bar)
}

// HTML renders the full slide deck.
func HTML(d *Data) string {
	l := Bi()
	accent := "#6366f1"
	if c := d.Brand["primary"]; c != "" {
		accent = c
	}
	k := &deck{d: d, l: l}
	period := ""
	if d.Filter.Since != "" {
		period = d.Filter.Since + " → " + d.Today
	}
	k.footer = fmt.Sprintf("%s · %s %s · %s", d.Project, l["generated"], strings.Replace(d.GeneratedAt[:16], "T", " ", 1), d.GeneratedBy)
	t := d.Totals

	// 1. cover + KPIs
	k.open(l["report"]+" · "+d.Today, "")
	logo := ""
	if u := d.Brand["logo"]; u != "" {
		logo = fmt.Sprintf(`<img src="%s" alt="" style="height:44px;margin-top:18px">`, e(u))
	}
	scope := d.Type
	if d.Filter.Milestone != "" {
		scope += " · " + d.Filter.Milestone
	}
	if d.Filter.Member != "" {
		scope += " · @" + d.Filter.Member
	}
	if period != "" {
		scope += " · " + period
	}
	fmt.Fprintf(&k.b, `<div class="row" style="flex:1;align-items:center"><div style="flex:1">%s<h1 class="grad rise">%s</h1><p class="sub rise">%s</p>`+
		`<p class="sub rise" style="margin-top:8px;font-size:16px">%d %s · %d %s · %d %s</p></div><div class="rise" style="width:330px">%s</div></div>`,
		logo, e(d.Project), e(l["report"]+" · "+scope), len(d.Milestones), l["milestones"], t.Tasks-t.Dropped, l["tasks"], d.Decisions, l["decisions"], DonutSVG(d))
	k.b.WriteString(`<div class="row">`)
	k.b.WriteString(kpi(t.Percent, 0, "%", l["complete"], "var(--accent)", t.Percent))
	k.b.WriteString(kpi(float64(t.Done), 0, "", l["done"], "var(--done)", -1))
	k.b.WriteString(kpi(float64(t.Doing+t.Review), 0, "", l["doing"], "var(--doing)", -1))
	k.b.WriteString(kpi(float64(t.PeriodDn), 0, "", l["period_done"], "var(--review)", -1))
	late := "var(--late)"
	if t.Overdue == 0 {
		late = "var(--muted)"
	}
	k.b.WriteString(kpi(float64(t.Overdue), 0, "", l["overdue"], late, -1))
	k.b.WriteString(`</div>`)
	k.close()

	// 2. this period against the one before it
	if c := d.Compare; c != nil {
		k.open(l["compare"], fmt.Sprintf("%s → %s  ·  %s → %s", c.Previous.Since, c.Previous.Until, c.Current.Since, c.Current.Until))
		k.b.WriteString(`<div class="row">`)
		k.b.WriteString(kpiText(Delta(c.Previous.Done, c.Current.Done), l["done"], "var(--done)"))
		k.b.WriteString(kpiText(Delta(c.Previous.Added, c.Current.Added), l["created"], "var(--accent)"))
		k.b.WriteString(kpiText(Delta(c.Previous.Sessions, c.Current.Sessions), l["sess"], "var(--doing)"))
		late := "var(--late)"
		if c.Current.Overdue == 0 && c.Previous.Overdue == 0 {
			late = "var(--muted)"
		}
		k.b.WriteString(kpiText(Delta(c.Previous.Overdue, c.Current.Overdue), l["overdue"], late))
		k.b.WriteString(`</div>`)
		k.close()
	}

	// 3. milestone flow
	k.open(l["milestones"], l["timeline"])
	fmt.Fprintf(&k.b, `<div class="card rise" style="flex:1;display:grid;place-items:center">%s</div>`, FlowSVG(d))
	k.b.WriteString(`<div class="legend">`)
	for _, s := range []string{"done", "active", "planned", "late"} {
		lab := l.S(s)
		if s == "late" {
			lab = l["overdue"]
		}
		fmt.Fprintf(&k.b, `<span><i style="background:%s"></i>%s</span>`, statusColor[s], lab)
	}
	k.b.WriteString(`</div>`)
	k.close()

	// 3. gantt (paged)
	const ganttRows = 13
	for p := 0; p == 0 || p < len(d.Tasks); p += ganttRows {
		title := l["gantt"]
		if len(d.Tasks) > ganttRows {
			title += fmt.Sprintf(" (%d/%d)", p/ganttRows+1, (len(d.Tasks)+ganttRows-1)/ganttRows)
		}
		k.open(l["tasks"], title)
		if len(d.Tasks) == 0 {
			fmt.Fprintf(&k.b, `<p class="empty">%s</p>`, l["none"])
		} else {
			fmt.Fprintf(&k.b, `<div class="card rise" style="flex:1">%s</div>`, GanttSVG(d, p, p+ganttRows))
		}
		k.close()
	}

	// 4. burndown + side stats
	k.open(l["progress"], l["burn"])
	fmt.Fprintf(&k.b, `<div class="row" style="flex:1"><div class="card rise" style="flex:1.9">%s</div><div style="flex:1;display:flex;flex-direction:column;gap:16px">`, BurnSVG(d))
	rem := 0
	if n := len(d.Burn); n > 0 {
		rem = d.Burn[n-1].Remaining
	}
	k.b.WriteString(kpi(float64(rem), 0, "", l["remaining"], "var(--doing)", -1))
	k.b.WriteString(kpi(float64(t.Blocked), 0, "", l["blocked"], "var(--blocked)", -1))
	k.b.WriteString(kpi(float64(t.Overdue), 0, "", l["overdue"], late, -1))
	k.b.WriteString(`</div></div>`)
	k.close()

	// 5. task table (paged)
	const tableRows = 10
	tokTH := ""
	if d.Tokens != nil {
		tokTH = "<th>" + e(l["tok"]) + "</th>"
	}
	for p := 0; p < len(d.Tasks); p += tableRows {
		title := l["tasks"]
		if len(d.Tasks) > tableRows {
			title += fmt.Sprintf(" (%d/%d)", p/tableRows+1, (len(d.Tasks)+tableRows-1)/tableRows)
		}
		k.open(l["progress"], title)
		fmt.Fprintf(&k.b, `<div class="card rise"><table><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th>%s</tr>`,
			l["id"], l["title"], l["status"], l["owner"], l["start"], l["due"], l["finish"], l["slip"], tokTH)
		end := p + tableRows
		if end > len(d.Tasks) {
			end = len(d.Tasks)
		}
		for _, r := range d.Tasks[p:end] {
			tokTD := ""
			if d.Tokens != nil {
				tokTD = `<td class="mono">` + tokOrDash(r.Tokens) + `</td>`
			}
			fmt.Fprintf(&k.b, `<tr><td class="mono">%s</td><td class="t">%s</td><td>%s</td><td>%s</td><td class="mono">%s</td><td class="mono">%s</td><td class="mono">%s</td><td class="mono">%s</td>%s</tr>`,
				e(r.ID), e(trunc(r.Title, 30)), pill(l, r.Status, r.Overdue), e(owners(r)), day(r.StartedAt), r.Due, day(r.FinishedAt), slipHTML(l, r.SlipDays), tokTD)
		}
		k.b.WriteString(`</table></div>`)
		k.close()
	}

	// 6. people & agents
	k.open(l["members"], l["people"])
	fmt.Fprintf(&k.b, `<div class="card rise" style="flex:1">%s</div>`, PeopleSVG(d))
	k.close()

	// 6b. token usage
	if tk := d.Tokens; tk != nil {
		tt := tk.Total
		k.open(l["tokens"], l["tokens"])
		k.b.WriteString(`<div class="row" style="margin-bottom:16px">`)
		k.b.WriteString(kpiText(usage.Human(tt.Total), l["tok"], "var(--accent)"))
		k.b.WriteString(kpiText(usage.Human(tt.Out), l["output"], "var(--doing)"))
		k.b.WriteString(kpiText(fmt.Sprintf("%.0f%%", share(tt.CR, tt.Total)), l["cache_share"], "var(--done)"))
		if tt.Priced {
			k.b.WriteString(kpiText(fmt.Sprintf("$%.2f", tt.Cost), l["cost"], "var(--review)"))
		} else {
			k.b.WriteString(kpiText(fmt.Sprint(tt.N), l["calls"], "var(--review)"))
		}
		k.b.WriteString(`</div><div class="row" style="flex:1;min-height:0">`)
		fmt.Fprintf(&k.b, `<div class="card rise" style="flex:1.25">%s</div><div class="card rise" style="flex:1;display:flex;flex-direction:column;gap:10px">`, TokensSVG(d))
		k.b.WriteString(barList(l, l["by_person"], tk.ByPerson, tk.Names, tt.Total, 3, "var(--doing)"))
		k.b.WriteString(barList(l, l["by_agent"], tk.ByAgent, nil, tt.Total, 3, "var(--review)"))
		k.b.WriteString(barList(l, l["by_module"], tk.ByModule, nil, tt.Total, 5, "var(--accent)"))
		k.b.WriteString(`</div></div>`)
		k.close()
	}

	// 6c. teams
	teamSlides(k, d, l)

	// 7. risks
	k.open(l["risks"], l["risks"])
	var cards []string
	for _, r := range d.Tasks {
		if r.Status == "done" || r.Status == "dropped" {
			continue
		}
		over := r.BudgetPct >= 100
		if r.Status != "blocked" && !r.Overdue && len(r.WaitingOn) == 0 && !over {
			continue
		}
		c := "--blocked"
		var why []string
		if r.Overdue {
			c = "--late"
			why = append(why, fmt.Sprintf("%s %d%s · %s %s", l["late"], r.SlipDays, l["d"], l["due"], r.Due))
		}
		if r.Status == "blocked" {
			why = append(why, l["blocked"])
		}
		if len(r.WaitingOn) > 0 {
			why = append(why, l["waiting"]+" "+strings.Join(r.WaitingOn, ", "))
		}
		if over {
			if c == "--blocked" && r.Status != "blocked" && len(r.WaitingOn) == 0 {
				c = "--late"
			}
			why = append(why, fmt.Sprintf("%s %.0f%% (%s)", l["over_budget"], r.BudgetPct, r.Budget))
		}
		if o := owners(r); o != "" {
			why = append(why, "@"+o)
		}
		note := ""
		if r.Note != "" {
			note = fmt.Sprintf(`<p style="color:var(--fg);margin-top:6px">“%s”</p>`, e(trunc(r.Note, 60)))
		}
		cards = append(cards, fmt.Sprintf(`<div class="card risk rise" style="--c:var(%s)"><h4><span class="mono">%s</span> %s</h4><p>%s</p>%s</div>`,
			c, e(r.ID), e(trunc(r.Title, 40)), e(strings.Join(why, " · ")), note))
	}
	if len(cards) == 0 {
		fmt.Fprintf(&k.b, `<p class="empty">✓ %s</p>`, l["nothing_blocked"])
	} else {
		if len(cards) > 8 {
			cards = cards[:8]
		}
		fmt.Fprintf(&k.b, `<div class="grid2">%s</div>`, strings.Join(cards, ""))
	}
	k.close()

	// 8. summary & next
	k.open(l["summary"], l["summary"])
	k.b.WriteString(`<div class="row" style="flex:1"><div class="card rise" style="flex:1.4"><ul class="big">`)
	sum := strings.TrimSpace(d.Summary)
	if sum == "" {
		sum = autoSummary(d, l)
	}
	for _, line := range strings.Split(sum, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*•"))
		if line != "" {
			fmt.Fprintf(&k.b, `<li>%s</li>`, e(line))
		}
	}
	fmt.Fprintf(&k.b, `</ul></div><div class="card rise" style="flex:1"><div class="eyebrow" style="margin-bottom:14px"><i></i>%s</div><table>`, e(l["next_up"]))
	nx := 0
	for _, r := range d.Tasks {
		if (r.Status == "doing" || r.Status == "review") && nx < 8 {
			nx++
			fmt.Fprintf(&k.b, `<tr><td class="mono">%s</td><td class="t">%s</td><td>%s</td></tr>`, e(r.ID), e(trunc(r.Title, 14)), pill(l, r.Status, r.Overdue))
		}
	}
	for _, r := range d.Tasks {
		if r.Status == "todo" && len(r.WaitingOn) == 0 && nx < 8 {
			nx++
			fmt.Fprintf(&k.b, `<tr><td class="mono">%s</td><td class="t">%s</td><td class="mono">%s</td></tr>`, e(r.ID), e(trunc(r.Title, 14)), r.Due)
		}
	}
	if nx == 0 {
		fmt.Fprintf(&k.b, `<tr><td style="color:var(--muted)">%s</td></tr>`, l["none"])
	}
	k.b.WriteString(`</table></div></div>`)
	k.close()

	body := strings.ReplaceAll(k.b.String(), "%TOTAL%", fmt.Sprint(k.n))
	return fmt.Sprintf(`<!DOCTYPE html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`+
		`<title>%s · %s</title><style>%s</style></head><body><div id="stage">%s</div><div id="nav"><div></div></div>`+
		`<div id="hint">← → · F · T · P</div><script>%s</script></body></html>`,
		"zh-CN", e(d.Project), e(l["report"]), fmt.Sprintf(deckCSS, accent), body, deckJS)
}

// maxTeamSlides caps the team pages: running teams first, then the newest closed ones.
const (
	maxTeamSlides = 6
	teamRowsPer   = 8
)

var stageVar = []string{"--doing", "--review", "--blocked", "--accent", "--late"}

// teamSlides adds one page per team: its pipeline, where its tasks are, and what each member did.
func teamSlides(k *deck, d *Data, l Labels) {
	var show []TeamRow
	for i := len(d.Teams) - 1; i >= 0; i-- {
		if d.Teams[i].Status != "closed" {
			show = append(show, d.Teams[i])
		}
	}
	for i := len(d.Teams) - 1; i >= 0; i-- {
		if d.Teams[i].Status == "closed" {
			show = append(show, d.Teams[i])
		}
	}
	if len(show) > maxTeamSlides {
		show = show[:maxTeamSlides]
	}
	for _, t := range show {
		color := map[string]string{stageMerge: "var(--accent)", stageDone: "var(--done)"}
		for i, st := range t.Pipeline {
			if _, ok := color[st]; !ok {
				color[st] = "var(" + stageVar[i%len(stageVar)] + ")"
			}
		}
		for p := 0; p == 0 || p < len(t.Members); p += teamRowsPer {
			title := t.ID + " · " + trunc(t.Goal, 40)
			if len(t.Members) > teamRowsPer {
				title += fmt.Sprintf(" (%d/%d)", p/teamRowsPer+1, (len(t.Members)+teamRowsPer-1)/teamRowsPer)
			}
			k.open(l["team"], title)
			flow := append(append([]string{}, t.Pipeline...), stageMerge, stageDone)
			var names []string
			for _, st := range flow {
				names = append(names, l.St(st))
			}
			fmt.Fprintf(&k.b, `<p class="sub rise" style="margin:-10px 0 16px;font-size:16px">%s · %s %s · %s · <span class="mono">%s</span> · %s</p>`,
				pill(l, t.Status, false), e(l["mode"]), e(t.Mode), e(strings.Join(names, " → ")), e(t.Branch), e(orDash(store.FmtMinutes(t.Minutes))))
			k.b.WriteString(`<div class="row" style="margin-bottom:14px">`)
			k.b.WriteString(kpiText(fmt.Sprint(t.Tasks), l["tasks"], "var(--accent)"))
			k.b.WriteString(kpiText(fmt.Sprint(t.Merged), l["merged"], "var(--done)"))
			k.b.WriteString(kpiText(fmt.Sprint(t.Changes), l["sent_back"], "var(--blocked)"))
			k.b.WriteString(kpiText(fmt.Sprint(len(t.Members)-1), l["members"], "var(--doing)"))
			if t.Tokens > 0 {
				k.b.WriteString(kpiText(usage.Human(t.Tokens), l["tok"], "var(--review)"))
			}
			k.b.WriteString(`</div>`)
			if t.Tasks > 0 {
				k.b.WriteString(`<div class="rise" style="display:flex;height:14px;border-radius:7px;overflow:hidden;background:var(--track)">`)
				for _, sc := range t.Stages {
					c := color[sc.Stage]
					if c == "" {
						c = "var(--todo)"
					}
					fmt.Fprintf(&k.b, `<div class="grow" title="%s %d" style="width:%.2f%%;background:%s"></div>`, e(l.St(sc.Stage)), sc.N, float64(sc.N)*100/float64(t.Tasks), c)
				}
				k.b.WriteString(`</div><div class="legend" style="margin:8px 0 14px">`)
				for _, sc := range t.Stages {
					c := color[sc.Stage]
					if c == "" {
						c = "var(--todo)"
					}
					fmt.Fprintf(&k.b, `<span><i style="background:%s"></i>%s %d</span>`, c, e(l.St(sc.Stage)), sc.N)
				}
				k.b.WriteString(`</div>`)
			}
			tokTH := ""
			if t.Tokens > 0 {
				tokTH = "<th>" + e(l["tok"]) + "</th>"
			}
			fmt.Fprintf(&k.b, `<div class="card rise"><table><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th>%s</tr>`,
				l["member"], l["role"], l["agent_model"], l["status"], l["sess"], l["time"], l["submits"], l["approves"], l["sent_back"], tokTH)
			end := p + teamRowsPer
			if end > len(t.Members) {
				end = len(t.Members)
			}
			for _, m := range t.Members[p:end] {
				st := ""
				if m.Status != "" {
					st = pill(l, m.Status, false)
				}
				tokTD := ""
				if t.Tokens > 0 {
					tokTD = `<td class="mono">` + tokOrDash(m.Tokens) + `</td>`
				}
				fmt.Fprintf(&k.b, `<tr><td class="mono">%s</td><td>%s</td><td>%s</td><td>%s</td><td class="mono">%d</td><td class="mono">%s</td><td class="mono">%d</td><td class="mono">%d</td><td class="mono">%d</td>%s</tr>`,
					e(m.ID), e(l.St(m.Role)), e(trunc(agentModel(m), 26)), st, m.Sessions, store.FmtMinutes(m.Minutes), m.Submits, m.Approves, m.Changes, tokTD)
			}
			k.b.WriteString(`</table></div>`)
			k.close()
		}
	}
}

func tokOrDash(n int64) string {
	if n == 0 {
		return ""
	}
	return usage.Human(n)
}

// autoSummary is used when the agent did not supply one: facts only, no judgment.
func autoSummary(d *Data, l Labels) string {
	t := d.Totals
	var out []string
	out = append(out, fmt.Sprintf("整体完成 %.0f%%（%d/%d），本期完成 %d 项", t.Percent, t.Done, t.Tasks-t.Dropped, t.PeriodDn))
	for _, m := range d.Milestones {
		if m.Status == "active" {
			out = append(out, fmt.Sprintf("当前里程碑 %s %s：%.0f%%，截止 %s", m.ID, m.Title, m.Percent, orDash(m.Due)))
		}
	}
	if t.Overdue > 0 || t.Blocked > 0 {
		out = append(out, fmt.Sprintf("风险：延期 %d 项、阻塞 %d 项", t.Overdue, t.Blocked))
	}
	out = append(out, fmt.Sprintf("%.0f%% complete (%d/%d), %d done in period", t.Percent, t.Done, t.Tasks-t.Dropped, t.PeriodDn))
	for _, m := range d.Milestones {
		if m.Status == "active" {
			out = append(out, fmt.Sprintf("Current milestone %s %s: %.0f%%, due %s", m.ID, m.Title, m.Percent, orDash(m.Due)))
		}
	}
	if t.Overdue > 0 || t.Blocked > 0 {
		out = append(out, fmt.Sprintf("Risks: %d overdue, %d blocked", t.Overdue, t.Blocked))
	}
	return strings.Join(out, "\n")
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// PortfolioHTML renders a cross-project deck: one overview slide plus each project's milestone flow.
func PortfolioHTML(all []*Data) string {
	l := Bi()
	k := &deck{l: l}
	k.footer = "wd2law portfolio"
	title := "项目组合进度 / Portfolio progress"
	k.open(title, title)
	k.b.WriteString(`<div class="card rise"><table><tr>`)
	fmt.Fprintf(&k.b, `<th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr>`, l["title"], l["complete"], l["done"], l["doing"], l["blocked"], l["overdue"])
	for _, d := range all {
		t := d.Totals
		fmt.Fprintf(&k.b, `<tr><td class="t">%s</td><td style="width:40%%"><div class="kpi"><div class="bar" style="margin:0"><div class="grow" style="width:%.1f%%;background:var(--accent)"></div></div></div><span class="mono">%.0f%%</span></td><td class="mono">%d/%d</td><td class="mono">%d</td><td class="mono">%d</td><td class="mono">%d</td></tr>`,
			e(d.Project), t.Percent, t.Percent, t.Done, t.Tasks-t.Dropped, t.Doing+t.Review, t.Blocked, t.Overdue)
	}
	k.b.WriteString(`</table></div>`)
	k.close()
	for _, d := range all {
		k.open(d.Project, l["timeline"])
		fmt.Fprintf(&k.b, `<div class="card rise" style="flex:1;display:grid;place-items:center">%s</div>`, FlowSVG(d))
		k.close()
	}
	body := strings.ReplaceAll(k.b.String(), "%TOTAL%", fmt.Sprint(k.n))
	return fmt.Sprintf(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`+
		`<title>%s</title><style>%s</style></head><body><div id="stage">%s</div><div id="nav"><div></div></div><div id="hint">← → · F · T · P</div><script>%s</script></body></html>`,
		e(title), fmt.Sprintf(deckCSS, "#6366f1"), body, deckJS)
}
