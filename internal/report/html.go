package report

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/lesismal/wd2law/internal/store"
	"github.com/lesismal/wd2law/internal/usage"
)

// The report deck: a print-first, message-first slide deck.
//
// Every page is one conclusion, not one table: the title states what the
// reader should remember, the body proves it with CLI-computed numbers.
// Pages are laid out on a fixed 1280x720 canvas with a 496px content budget;
// tables paginate instead of overflowing.

const deckCSS = `
*{box-sizing:border-box;margin:0;padding:0}
:root{
  --ink:#0E1729;--muted:#5A6B85;--faint:#93A1B5;
  --bg:#F7F8FA;--surface:#FFFFFF;--line:#E5E9F0;--soft:#F0F3F8;
  --accent:#4F46E5;--accent-deep:#4338CA;--accent-soft:#ECEFFE;
  --done:#0E9F6E;--done-soft:#E6F7F0;
  --doing:#2563EB;--doing-soft:#EAF1FE;
  --review:#7C3AED;--review-soft:#F2ECFE;
  --todo:#64748B;--todo-soft:#EEF2F7;
  --blocked:#C2410C;--blocked-soft:#FFF3EA;
  --late:#DC2626;--late-soft:#FDECEC;
  --radius:14px;
}
html.dark{
  --ink:#E9EEF7;--muted:#9AA8BE;--faint:#6D7C95;
  --bg:#0B1220;--surface:#121C2E;--line:#1F2B42;--soft:#172238;
  --accent:#818CF8;--accent-deep:#A5B4FC;--accent-soft:#1D2547;
  --done:#34D399;--done-soft:#0E2E25;
  --doing:#60A5FA;--doing-soft:#0F2440;
  --review:#A78BFA;--review-soft:#231A3D;
  --todo:#94A3B8;--todo-soft:#1B2639;
  --blocked:#FB923C;--blocked-soft:#33200F;
  --late:#F87171;--late-soft:#3A1616;
}
html,body{height:100%}
body{background:#0D1117;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Display","SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei",system-ui,sans-serif;color:var(--ink);-webkit-font-smoothing:antialiased;text-rendering:optimizeLegibility}
#stage{position:fixed;inset:0;display:grid;place-items:center;overflow:hidden}
.slide{position:absolute;width:1280px;height:720px;background:var(--bg);color:var(--ink);opacity:0;visibility:hidden;transition:opacity .3s ease;overflow:hidden}
.slide.on{opacity:1;visibility:visible}
.pad{position:absolute;inset:0;padding:44px 64px 56px;display:flex;flex-direction:column}
.kicker{display:flex;align-items:center;gap:10px;font-size:10.5px;font-weight:650;letter-spacing:.16em;text-transform:uppercase;color:var(--accent-deep)}
.kicker:before{content:"";width:16px;height:2px;border-radius:1px;background:var(--accent)}
.kicker em{font-style:normal;color:var(--faint);font-weight:600;letter-spacing:.12em}
.title{font-size:38px;line-height:1.18;font-weight:650;letter-spacing:-.022em;margin-top:14px;max-width:1040px}
.lede{margin-top:9px;font-size:16px;line-height:1.45;color:var(--muted);max-width:920px;font-weight:400}
.head{flex:none}
.body{flex:1;min-height:0;display:flex;flex-direction:column;margin-top:20px}
.foot{position:absolute;left:64px;right:64px;bottom:18px;height:26px;padding-top:9px;border-top:1px solid var(--line);display:flex;justify-content:space-between;align-items:flex-start;font-size:10.5px;color:var(--faint);letter-spacing:.02em}
.foot .pg{font-variant-numeric:tabular-nums;letter-spacing:.08em}
.stats{display:grid;grid-template-columns:repeat(4,1fr);background:var(--surface);border:1px solid var(--line);border-radius:var(--radius);overflow:hidden;flex:none}
.stat{padding:15px 22px 14px;border-left:1px solid var(--line);min-width:0}
.stat:first-child{border-left:none}
.stat b{display:block;font-size:32px;line-height:1.1;font-weight:650;letter-spacing:-.025em;font-variant-numeric:tabular-nums;white-space:nowrap}
.stat .lab{display:block;margin-top:6px;font-size:11.5px;color:var(--muted);font-weight:500;white-space:nowrap}
.stat .lab em{font-style:normal;color:var(--faint);font-size:9px;letter-spacing:.08em;text-transform:uppercase;margin-left:7px;font-weight:600}
.card{background:var(--surface);border:1px solid var(--line);border-radius:var(--radius);padding:20px 22px}
.card-h{display:flex;align-items:center;justify-content:space-between;margin-bottom:12px}
.card-h h3{font-size:10.5px;font-weight:650;letter-spacing:.12em;text-transform:uppercase;color:var(--faint)}
.card-h .note{font-size:10.5px;color:var(--faint)}
.tbl{width:100%;border-collapse:collapse;table-layout:fixed}
.tbl th{text-align:left;font-size:9.5px;font-weight:650;letter-spacing:.1em;text-transform:uppercase;color:var(--faint);padding:0 10px 9px;border-bottom:1px solid var(--line);white-space:nowrap}
.tbl th em{font-style:normal;font-size:8.5px;letter-spacing:.06em;color:var(--faint);opacity:.75;margin-left:5px;font-weight:600}
.tbl td{padding:0 10px;height:42px;border-bottom:1px solid var(--soft);font-size:13.5px;vertical-align:middle;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.tbl tr:last-child td{border-bottom:none}
.mono{font-family:"SF Mono",SFMono-Regular,ui-monospace,Menlo,monospace;font-size:11.5px;letter-spacing:-.01em;font-variant-numeric:tabular-nums}
.chip{display:inline-flex;align-items:center;gap:5px;height:21px;padding:0 8px;border-radius:5px;font-size:10.5px;font-weight:600;background:var(--todo-soft);color:var(--todo);white-space:nowrap}
.chip i{width:5px;height:5px;border-radius:50%;background:currentColor;flex:none}
.chip.done{background:var(--done-soft);color:var(--done)}
.chip.doing{background:var(--doing-soft);color:var(--doing)}
.chip.review{background:var(--review-soft);color:var(--review)}
.chip.blocked{background:var(--blocked-soft);color:var(--blocked)}
.chip.late{background:var(--late-soft);color:var(--late)}
.dot{width:8px;height:8px;border-radius:50%;display:inline-block;flex:none}
.prog{display:flex;align-items:center;gap:10px}
.prog .track{width:92px;height:5px;border-radius:3px;background:var(--soft);overflow:hidden;flex:none}
.prog .track i{display:block;height:100%;border-radius:3px;background:var(--done)}
.prog .track i.active{background:var(--accent)}
.prog .val{font-size:11px;color:var(--muted);font-variant-numeric:tabular-nums;white-space:nowrap}
.prog .val b{color:var(--ink);font-weight:650}
.early{color:var(--done);font-weight:600}
.late{color:var(--late);font-weight:600}
.mut{color:var(--faint)}
.small{font-size:11px}
.sm{font-size:12px}
/* cover */
.cover{background:radial-gradient(1100px 620px at 88% -15%,#1B2A55 0%,#0A101D 58%);color:#F5F8FD;--line:#22304C;--soft:#141E33}
.cover .pad{padding:38px 64px 0}
.cover-top{display:flex;justify-content:space-between;align-items:center;padding-bottom:16px;border-bottom:1px solid rgba(255,255,255,.09)}
.cover .brand{font-size:13.5px;letter-spacing:.2em;font-weight:650;color:#C7D2FE}
.cover .date{font-size:11px;color:#8FA0BD;letter-spacing:.08em;font-variant-numeric:tabular-nums}
.cover-main{flex:1;display:flex;align-items:center;justify-content:space-between;gap:40px;min-height:0}
.cover-kicker{font-size:10.5px;letter-spacing:.18em;text-transform:uppercase;color:#A5B4FC;font-weight:600;display:flex;align-items:center;gap:10px}
.cover-kicker:before{content:"";width:18px;height:2px;background:#6366F1;border-radius:1px}
.cover h1{font-size:94px;line-height:1;letter-spacing:-.045em;font-weight:680;margin:20px 0 16px;color:#F8FAFC}
.cover h1 .dot{color:#818CF8}
.cover-sub{font-size:20px;color:#B6C2D8;letter-spacing:.01em}
.cover-meta{display:flex;gap:10px;align-items:center;margin-top:24px;font-size:11.5px;color:#8FA0BD}
.cover-meta .pill{padding:5px 10px;border:1px solid rgba(255,255,255,.16);border-radius:6px;color:#C7D2FE;font-size:10.5px;letter-spacing:.08em;text-transform:uppercase}
.cover-stats{flex:none;display:grid;grid-template-columns:repeat(4,1fr);border-top:1px solid rgba(255,255,255,.09);padding:16px 0 20px;margin-top:8px}
.cover-stat{padding:0 26px;border-left:1px solid rgba(255,255,255,.07)}
.cover-stat:first-child{padding-left:0;border-left:none}
.cover-stat b{display:block;font-size:29px;font-weight:650;letter-spacing:-.025em;font-variant-numeric:tabular-nums}
.cover-stat span{display:block;margin-top:5px;font-size:10.5px;color:#8FA0BD;letter-spacing:.02em}
.cover-stat em{font-style:normal;font-size:9px;letter-spacing:.1em;text-transform:uppercase;color:#66799A;margin-left:7px}
.ring-wrap{display:flex;flex-direction:column;align-items:center;gap:12px}
.ring-cap{font-size:10.5px;letter-spacing:.14em;text-transform:uppercase;color:#8FA0BD}
/* summary */
.sum-grid{flex:1;display:grid;grid-template-columns:1.32fr 1fr;gap:20px;min-height:0}
.concl-item{display:flex;gap:16px;padding:12px 0;border-top:1px solid var(--soft)}
.concl-item:first-of-type{border-top:none;padding-top:2px}
.cnum{font-size:10.5px;color:var(--accent);font-weight:700;width:20px;flex:none;padding-top:4px;font-variant-numeric:tabular-nums;letter-spacing:.04em}
.concl-item h4{font-size:15px;font-weight:600;line-height:1.4;letter-spacing:-.01em}
.concl-item p{font-size:11px;color:var(--muted);margin-top:4px;line-height:1.45}
.next-row{display:flex;gap:14px;padding:11px 0;border-top:1px solid var(--soft)}
.next-row:first-of-type{border-top:none;padding-top:2px}
.next-row .date{font-size:10.5px;color:var(--accent-deep);font-weight:650;width:52px;flex:none;padding-top:2px;font-variant-numeric:tabular-nums;letter-spacing:.03em}
.next-row .tx{font-size:12.5px;line-height:1.4;font-weight:550;min-width:0}
.next-row .tx b{display:block;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-weight:600}
.next-row .tx span{display:block;margin-top:3px;font-size:10.5px;color:var(--faint);font-weight:400}
.spark{margin-top:auto;padding-top:12px;border-top:1px solid var(--soft)}
.spark-h{display:flex;justify-content:space-between;align-items:baseline;font-size:10px;color:var(--faint);letter-spacing:.1em;text-transform:uppercase;margin-bottom:4px}
.spark-h b{font-size:20px;color:var(--ink);font-weight:650;letter-spacing:0;text-transform:none}
.spark-x{display:flex;justify-content:space-between;font-size:9px;color:var(--faint);margin-top:1px;letter-spacing:.04em;font-variant-numeric:tabular-nums}
.release{margin-top:auto;display:flex;align-items:center;gap:10px;padding:10px 13px;border-radius:10px;background:var(--soft);font-size:11px;color:var(--muted);min-width:0}
.release .tag{font-family:"SF Mono",SFMono-Regular,ui-monospace,Menlo,monospace;font-size:10.5px;font-weight:650;color:var(--done);background:var(--done-soft);padding:4px 8px;border-radius:6px;letter-spacing:.02em;flex:none}
.release b{color:var(--ink);font-weight:600;font-size:11.5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.release .r{margin-left:auto;flex:none}
/* milestones */
.ms-card{flex:none;padding:8px 18px 4px;display:flex;flex-direction:column;min-height:0}
.ms-tbl{table-layout:fixed;width:100%;border-collapse:collapse}
.ms-tbl th{text-align:left;font-size:9.5px;font-weight:650;letter-spacing:.1em;text-transform:uppercase;color:var(--faint);padding:8px 10px;border-bottom:1px solid var(--line);white-space:nowrap}
.ms-tbl th em{font-style:normal;font-size:8.5px;opacity:.75;margin-left:5px;font-weight:600}
.ms-tbl td{padding:0 10px;height:41px;border-bottom:1px solid var(--soft);font-size:13px;vertical-align:middle}
.ms-tbl tr:last-child td{border-bottom:none}
.ms-name{display:flex;align-items:center;gap:10px;min-width:0}
.ms-name .id{font-family:"SF Mono",SFMono-Regular,ui-monospace,Menlo,monospace;font-size:11px;color:var(--faint);width:28px;flex:none}
.ms-name .nm{font-weight:550;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
/* schedule */
.chips-line{display:flex;gap:22px;align-items:center;font-size:11.5px;color:var(--muted);margin-top:12px;flex:none}
.chips-line b{color:var(--ink);font-weight:650;font-variant-numeric:tabular-nums}
.chips-line .sep{width:1px;height:12px;background:var(--line)}
.gantt{flex:1;display:flex;flex-direction:column;background:var(--surface);border:1px solid var(--line);border-radius:var(--radius);padding:12px 20px 4px;min-height:0}
.g-head{display:grid;grid-template-columns:282px 1fr 88px;align-items:end;padding-bottom:6px;border-bottom:1px solid var(--line);font-size:9.5px;letter-spacing:.1em;text-transform:uppercase;color:var(--faint)}
.g-axis{position:relative;height:14px}
.g-axis span{position:absolute;transform:translateX(-50%);font-size:9.5px;letter-spacing:.03em;color:var(--faint);white-space:nowrap;font-variant-numeric:tabular-nums}
.g-head .r{text-align:right}
.g-rows{flex:1;display:flex;flex-direction:column;min-height:0}
.g-row{display:grid;grid-template-columns:282px 1fr 88px;align-items:center;flex:1;min-height:40px;border-bottom:1px solid var(--soft);position:relative}
.g-row:last-child{border-bottom:none}
.g-label{display:flex;align-items:center;gap:9px;padding-right:16px;min-width:0}
.g-label .id{font-family:"SF Mono",SFMono-Regular,ui-monospace,Menlo,monospace;font-size:10.5px;color:var(--faint);width:46px;flex:none}
.g-label .nm{font-size:12.5px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;font-weight:500}
.g-track{position:relative;height:100%}
.g-today{position:absolute;top:0;bottom:0;width:1px;background:var(--accent);opacity:.45}
.g-due{position:absolute;top:50%;width:2px;height:11px;transform:translate(-50%,-50%);background:var(--muted);opacity:.45;border-radius:1px}
.g-fin{position:absolute;top:50%;width:8px;height:8px;border-radius:50%;transform:translate(-50%,-50%);background:var(--accent);box-shadow:0 0 0 3px var(--surface)}
.g-fin.doing{background:var(--doing)}
.g-line{position:absolute;top:50%;height:2px;transform:translateY(-50%);border-radius:1px}
.g-slip{text-align:right;font-size:10.5px;color:var(--muted);font-variant-numeric:tabular-nums;white-space:nowrap}
.legend{display:flex;gap:20px;align-items:center;margin-top:9px;font-size:10px;color:var(--faint);letter-spacing:.02em;flex:none}
.legend span{display:flex;align-items:center;gap:6px}
.legend .k{width:8px;height:8px;border-radius:50%;background:var(--accent)}
.legend .k.due{width:2px;height:9px;border-radius:1px;background:var(--muted);opacity:.45}
.legend .k.line{width:18px;height:2px;border-radius:1px;background:var(--done);opacity:.45}
.legend .k.today{width:1px;height:11px;border-radius:0;background:var(--accent);opacity:.55}
/* delivery */
.del-card{flex:none;padding:6px 18px 10px;display:flex;flex-direction:column;min-height:0}
.del-card .tbl td{height:38px}
.del-note{margin-top:auto;padding-top:8px;border-top:1px solid var(--soft);font-size:10px;color:var(--faint);display:flex;justify-content:space-between}
/* team & spend */
.tgrid{display:flex;gap:20px;flex:1;min-height:0;margin-top:18px}
.team-card{flex:1.18;display:flex;flex-direction:column;min-height:0;padding:18px 20px}
.tok-card{flex:1;display:flex;flex-direction:column;min-height:0;padding:18px 20px}
.tok-group{margin-bottom:10px}
.tok-group:last-child{margin-bottom:0}
.tok-title{font-size:9.5px;letter-spacing:.1em;text-transform:uppercase;color:var(--faint);font-weight:650;margin-bottom:5px}
.tok-row{display:grid;grid-template-columns:104px 1fr 74px;gap:10px;align-items:center;margin:6px 0;font-size:11.5px}
.tok-row .nm{white-space:nowrap;overflow:hidden;text-overflow:ellipsis;color:var(--ink)}
.tok-row .bar{height:6px;border-radius:3px;background:var(--soft);overflow:hidden}
.tok-row .bar i{display:block;height:100%;border-radius:3px;background:var(--accent)}
.tok-row .v{text-align:right;color:var(--muted);font-variant-numeric:tabular-nums;white-space:nowrap}
.tok-row .v b{color:var(--ink);font-weight:650}
.daily{display:flex;gap:10px;align-items:flex-end;height:70px;padding-top:2px}
.dcol{flex:1;display:flex;flex-direction:column;align-items:center;gap:3px;height:100%}
.dcol b{font-size:9px;color:var(--muted);font-weight:600;font-variant-numeric:tabular-nums;margin-top:auto}
.dcol .db{width:100%;max-width:70px;border-radius:4px 4px 2px 2px;background:var(--accent);opacity:.85}
.dcol em{font-style:normal;font-size:9px;color:var(--faint);letter-spacing:.02em}
.sub-h{font-size:9.5px;letter-spacing:.1em;text-transform:uppercase;color:var(--faint);font-weight:650;margin:12px 0 2px}
.sess{display:flex;gap:9px;padding:8px 0;border-top:1px solid var(--soft);align-items:flex-start}
.sess .sdot{width:6px;height:6px;border-radius:50%;background:var(--doing);margin-top:5px;flex:none}
.sess b{display:block;font-size:11.5px;font-weight:550;line-height:1.35;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:360px}
.sess span{display:block;font-size:9.5px;color:var(--faint);margin-top:2px}
/* risks */
.watch-grid{display:grid;grid-template-columns:repeat(3,1fr);gap:16px;margin-top:18px;flex:1;min-height:0;align-content:center}
.watch-card{background:var(--surface);border:1px solid var(--line);border-radius:var(--radius);padding:20px;display:flex;flex-direction:column;min-height:0;align-self:stretch}
.wbadge{width:24px;height:24px;border-radius:7px;background:var(--blocked-soft);color:var(--blocked);display:grid;place-items:center;font-size:10px;font-weight:700;flex:none;margin-bottom:14px}
.watch-card h4{font-size:15px;font-weight:600;line-height:1.4;letter-spacing:-.01em}
.watch-card p{font-size:11.5px;color:var(--muted);margin-top:8px;line-height:1.55}
.wact{margin-top:12px;padding:9px 11px;border-radius:8px;background:var(--soft);font-size:10.5px;color:var(--muted);line-height:1.45}
.wmeta{margin-top:14px;padding-top:11px;border-top:1px solid var(--soft);display:flex;justify-content:space-between;gap:8px;font-size:10px;color:var(--faint)}
.close-band{display:flex;align-items:center;gap:14px;background:var(--surface);border:1px solid var(--line);border-left:3px solid var(--accent);border-radius:12px;padding:15px 20px;margin-top:18px;flex:none}
.close-band b{font-size:10px;letter-spacing:.12em;text-transform:uppercase;color:var(--accent-deep);white-space:nowrap}
.close-band span{font-size:12.5px;line-height:1.45}
.close-band .r{margin-left:auto;font-size:10px;color:var(--faint);white-space:nowrap}
/* team pages */
.team-head{display:flex;gap:14px;align-items:center;margin-top:-6px;margin-bottom:14px;font-size:11px;color:var(--muted);flex-wrap:wrap}
.team-head .mono{color:var(--faint)}
.pipe{display:flex;height:10px;border-radius:5px;overflow:hidden;background:var(--soft);flex:none}
.pipe i{display:block;height:100%}
.stage-legend{display:flex;gap:16px;font-size:10px;color:var(--faint);margin:8px 0 12px;flex-wrap:wrap}
.stage-legend span{display:flex;align-items:center;gap:6px}
.stage-legend i{width:8px;height:8px;border-radius:2px;display:inline-block}
/* empty */
.empty{color:var(--faint);font-size:14px;margin:auto;text-align:center;line-height:1.6}
#nav{position:fixed;left:0;right:0;bottom:0;height:3px;background:rgba(255,255,255,.05);z-index:9}
#nav>div{height:100%;background:var(--accent);transition:width .3s ease}
#hint{position:fixed;right:14px;top:12px;font-size:11px;color:#64748B;opacity:.65;z-index:9;letter-spacing:.1em;transition:opacity .8s}
#hint.off{opacity:0}
@media (prefers-reduced-motion:reduce){.slide{transition:none}}
@media print{@page{size:1280px 720px;margin:0}html,body{background:#fff}#stage{position:static;display:block}
.slide{position:relative;opacity:1!important;visibility:visible!important;transform:none!important;page-break-after:always;break-after:page}
#nav,#hint{display:none}*{-webkit-print-color-adjust:exact;print-color-adjust:exact}}
`

const deckJS = `
(function(){
var s=[].slice.call(document.querySelectorAll('.slide')),i=0,root=document.documentElement;
var st=localStorage.getItem('wd2law-report-theme');if(st==='dark'||location.search.indexOf('theme=dark')>=0)root.classList.add('dark');
function fit(){var k=Math.min(innerWidth/1280,innerHeight/720);s.forEach(function(x){x.style.transform='scale('+k+')'})}
function go(n){i=Math.max(0,Math.min(s.length-1,n));s.forEach(function(x,k){x.classList.toggle('on',k===i)});
var bar=document.querySelector('#nav>div');if(bar)bar.style.width=((i+1)/s.length*100)+'%';history.replaceState(null,'','#'+(i+1))}
addEventListener('keydown',function(e){var k=e.key;
if(k==='ArrowRight'||k==='PageDown'||k===' '||k==='Enter')go(i+1);
else if(k==='ArrowLeft'||k==='PageUp'||k==='Backspace')go(i-1);
else if(k==='Home')go(0);else if(k==='End')go(s.length-1);
else if(k==='f'||k==='F'){if(document.fullscreenElement)document.exitFullscreen();else root.requestFullscreen()}
else if(k==='t'||k==='T'){root.classList.toggle('dark');localStorage.setItem('wd2law-report-theme',root.classList.contains('dark')?'dark':'light')}
else if(k==='p'||k==='P')print()});
addEventListener('click',function(e){if(e.target.closest('a'))return;go(e.clientX>innerWidth/3?i+1:i-1)});
setTimeout(function(){var h=document.getElementById('hint');if(h)h.classList.add('off')},4500);
addEventListener('resize',fit);fit();go((parseInt(location.hash.slice(1))||1)-1);
})();
`

// deck builds one HTML report.
type deck struct {
	b      strings.Builder
	d      *Data
	l      Labels // primary language
	l2     Labels // secondary language
	accent string
	n      int
	footer string
}

// bi labels a chrome element in the report language with the other language
// as a small secondary note.
func (k *deck) bi(key string) string {
	zh, en := labels["zh"][key], labels["en"][key]
	if k.d.Language == "en" {
		return e(en) + ` <em>` + e(zh) + `</em>`
	}
	return e(zh) + ` <em>` + e(en) + `</em>`
}

func (k *deck) pri(key string) string {
	if v := k.l[key]; v != "" {
		return e(v)
	}
	return e(key)
}

func (k *deck) sec(key string) string {
	if v := k.l2[key]; v != "" {
		return e(v)
	}
	return e(key)
}

func (k *deck) kicker(key string) string {
	return k.pri(key) + ` <em>` + k.sec(key) + `</em>`
}

func (k *deck) open(key, title, lede string) {
	k.n++
	fmt.Fprintf(&k.b, `<section class="slide"><div class="pad"><div class="head"><div class="kicker">`+
		`%s</div><h1 class="title">%s</h1><p class="lede">%s</p></div><div class="body">`,
		k.kicker(key), title, lede)
}

func (k *deck) close() {
	fmt.Fprintf(&k.b, `</div></div><div class="foot"><span>%s</span><span class="pg">%02d / %%TOTAL%%</span></div></section>`,
		e(k.footer), k.n)
}

func stat(value, label string) string {
	return fmt.Sprintf(`<div class="stat"><b>%s</b><span class="lab">%s</span></div>`, value, label)
}

func (k *deck) stats(values ...string) string {
	return `<div class="stats">` + strings.Join(values, "") + `</div>`
}

func (k *deck) chip(status string, overdue bool) string {
	class := map[string]string{
		"done": "done", "doing": "doing", "review": "review", "blocked": "blocked",
		"todo": "todo", "planned": "todo", "active": "doing",
	}[status]
	if class == "" {
		class = "todo"
	}
	label := k.pri(status)
	if overdue {
		class = "late"
		label += " · " + k.pri("overdue")
	}
	return fmt.Sprintf(`<span class="chip %s"><i></i>%s</span>`, class, e(label))
}

func progressHTML(p float64, done, total int, active bool) string {
	class := ""
	if active {
		class = "active"
	}
	if p < 3 && p > 0 {
		p = 3
	}
	return fmt.Sprintf(`<div class="prog"><span class="track"><i class="%s" style="width:%.0f%%"></i></span>`+
		`<span class="val"><b>%.0f%%</b> · %d/%d</span></div>`, class, p, p, done, total)
}

func shortDay(ts string) string {
	d := day(ts)
	if len(d) >= 10 {
		return d[5:10]
	}
	return d
}

func ringSVG(percent float64, done, total int) string {
	const size, stroke = 200.0, 13.0
	r := (size-stroke)/2 - 2
	c := 2 * math.Pi * r
	cx := size / 2
	on := c * percent / 100
	return fmt.Sprintf(`<svg width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" aria-hidden="true">`+
		`<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="rgba(255,255,255,.10)" stroke-width="%.0f"/>`+
		`<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#818CF8" stroke-width="%.0f" stroke-linecap="round"`+
		` stroke-dasharray="%.1f %.1f" transform="rotate(-90 %.1f %.1f)"/>`+
		`<text x="%.1f" y="%.1f" text-anchor="middle" fill="#F8FAFC" font-size="44" font-weight="650" letter-spacing="-1">%.0f%%</text>`+
		`<text x="%.1f" y="%.1f" text-anchor="middle" fill="#8FA0BD" font-size="11" letter-spacing="1">%d / %d</text></svg>`,
		size, size, size, size, cx, cx, r, stroke, cx, cx, r, stroke, on, c, cx, cx, cx, cx-4, percent, cx, cx+22, done, total)
}

func sparkSVG(points []Point) string {
	if len(points) < 2 {
		return ""
	}
	const w, h = 300.0, 62.0
	xs := make([]float64, len(points))
	for i := range points {
		xs[i] = 3 + float64(i)*(w-6)/float64(len(points)-1)
	}
	top := 1.0
	for _, p := range points {
		if v := float64(p.Remaining) * 1.25; v > top {
			top = v
		}
	}
	y := func(v int) float64 { return h - 6 - float64(v)/top*(h-12) }
	var line, area strings.Builder
	for i, p := range points {
		if i > 0 {
			line.WriteByte(' ')
			area.WriteString(" L")
		}
		fmt.Fprintf(&line, "%.1f,%.1f", xs[i], y(p.Remaining))
		fmt.Fprintf(&area, "%.1f,%.1f", xs[i], y(p.Remaining))
	}
	last := points[len(points)-1]
	return fmt.Sprintf(`<svg viewBox="0 0 %.0f %.0f" width="100%%" height="%.0f" preserveAspectRatio="none" aria-hidden="true">`+
		`<path d="M%.1f,%.0f L%s L%.1f,%.0f Z" fill="var(--accent-soft)"/>`+
		`<polyline points="%s" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke"/>`+
		`<circle cx="%.1f" cy="%.1f" r="3.5" fill="var(--accent)"/></svg>`,
		w, h, h, xs[0], h-4, area.String(), xs[len(xs)-1], h-4, line.String(), xs[len(xs)-1], y(last.Remaining))
}

// hasHan reports whether s contains Chinese characters.
func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

// summaryPairs splits the agent-written summary into Chinese/English pairs.
func summaryPairs(s string) [][2]string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*•"))
		if line != "" {
			lines = append(lines, line)
		}
	}
	// The report skill writes each Chinese sentence followed by its English
	// translation, so lines pair up two by two.
	if len(lines) >= 2 && len(lines)%2 == 0 {
		out := make([][2]string, 0, len(lines)/2)
		for i := 0; i < len(lines); i += 2 {
			out = append(out, [2]string{lines[i], lines[i+1]})
		}
		return out
	}
	// Fallback: group by script.
	var zh, en []string
	for _, line := range lines {
		if isEnglishLine(line) {
			en = append(en, line)
		} else {
			zh = append(zh, line)
		}
	}
	n := len(zh)
	if len(en) > n {
		n = len(en)
	}
	out := make([][2]string, 0, n)
	for i := 0; i < n; i++ {
		var p [2]string
		if i < len(zh) {
			p[0] = zh[i]
		}
		if i < len(en) {
			p[1] = en[i]
		}
		out = append(out, p)
	}
	return out
}

func latestDone(tasks []TaskRow) *TaskRow {
	var best *TaskRow
	for i := range tasks {
		r := &tasks[i]
		if r.Status != store.TaskDone || r.FinishedAt == "" {
			continue
		}
		if best == nil || r.FinishedAt > best.FinishedAt {
			best = r
		}
	}
	return best
}

func openTasks(tasks []TaskRow) []TaskRow {
	var out []TaskRow
	for _, r := range tasks {
		switch r.Status {
		case store.TaskDone, store.TaskDropped:
		default:
			out = append(out, r)
		}
	}
	return out
}

func activeMilestone(ms []MsRow) *MsRow {
	for i := range ms {
		if ms[i].Status == store.MsActive {
			return &ms[i]
		}
	}
	return nil
}

func (k *deck) cover() {
	d := k.d
	t := d.Totals
	k.n++
	sub := "项目进度、里程碑与投入"
	if langOf(d) == "en" {
		sub = "Progress, milestones and effort"
	}
	period := coverPeriod(d)
	if d.Filter.Since != "" {
		period = d.Filter.Since + " → " + d.Today
	}
	var b strings.Builder
	on := ""
	if k.n == 1 {
		on = " on"
	}
	fmt.Fprintf(&b, `<section class="slide cover%s"><div class="pad"><div class="cover-top">`+
		`<span class="brand">%s</span><span class="date">%s</span></div>`+
		`<div class="cover-main"><div><div class="cover-kicker">%s</div><h1>%s<span class="dot">.</span></h1>`+
		`<p class="cover-sub">%s</p><div class="cover-meta"><span class="pill">%s</span><span>%s</span>`+
		`<span style="opacity:.5">·</span><span>%d %s · %d %s</span></div></div>`+
		`<div class="ring-wrap">%s<div class="ring-cap">%s</div></div></div>`+
		`<div class="cover-stats">`+
		`<div class="cover-stat"><b>%d</b><span>%s</span></div>`+
		`<div class="cover-stat"><b>%d</b><span>%s</span></div>`+
		`<div class="cover-stat"><b>%d</b><span>%s</span></div>`+
		`<div class="cover-stat"><b>%d</b><span>%s</span></div>`+
		`</div></div></section>`,
		on, e(d.Project), e(d.Today), k.kicker("report"), e(d.Project), e(sub), k.pri("full_period"), period,
		t.Tasks, k.pri("tasks"), len(d.Milestones), k.pri("milestones"),
		ringSVG(t.Percent, t.Done, t.Tasks-t.Dropped),
		k.bi("overall"),
		len(d.Milestones), k.bi("milestones"), t.Tasks, k.bi("tasks"), t.Done, k.bi("done"), d.Decisions, k.bi("decisions"))
	k.b.WriteString(b.String())
}

func (k *deck) summaryPage() {
	d := k.d
	t := d.Totals
	msDone := 0
	for _, m := range d.Milestones {
		if m.Status == store.MsDone {
			msDone++
		}
	}
	delivered, openN := t.Done, t.Tasks-t.Done-t.Dropped
	zh := fmt.Sprintf("整体完成 %.0f%%，%d 项任务在途", t.Percent, openN)
	en := fmt.Sprintf("%.0f%% complete, %d tasks open", t.Percent, openN)
	if openN == 0 {
		zh = fmt.Sprintf("整体完成 %.0f%%，%d 项任务全部交付", t.Percent, delivered)
		en = fmt.Sprintf("%.0f%% complete, all %d tasks delivered", t.Percent, delivered)
	}
	title, lede := k.bilingual(zh, en)

	sum := strings.TrimSpace(d.Summary)
	if sum == "" {
		sum = autoSummary(d, k.l)
	}
	pairs := summaryPairs(sum)
	if len(pairs) > 4 {
		pairs = pairs[:4]
	}
	var concl strings.Builder
	for i, p := range pairs {
		h, sub := p[0], p[1]
		if langOf(d) == "en" {
			h, sub = p[1], p[0]
		}
		if h == "" {
			h, sub = p[1], p[0]
		}
		fmt.Fprintf(&concl, `<div class="concl-item"><div class="cnum">%02d</div><div><h4>%s</h4><p>%s</p></div></div>`,
			i+1, e(h), e(sub))
	}

	var next strings.Builder
	n := 0
	for _, r := range openTasks(d.Tasks) {
		if n == 3 {
			break
		}
		n++
		meta := k.pri(r.Status)
		if o := owners(r); o != "" {
			meta += " · @" + o
		}
		when := "—"
		if r.Due != "" {
			when = shortDay(r.Due)
		}
		fmt.Fprintf(&next, `<div class="next-row"><div class="date">%s</div><div class="tx"><b>%s</b><span>%s</span></div></div>`,
			when, e(r.ID+" · "+trunc(r.Title, 40)), e(meta))
	}
	if n == 0 {
		if m := activeMilestone(d.Milestones); m != nil {
			fmt.Fprintf(&next, `<div class="next-row"><div class="date">%s</div><div class="tx"><b>%s</b><span>%s</span></div></div>`,
				shortDay(m.Due), e(m.ID+" · "+trunc(m.Title, 40)), k.pri("milestone")+" · "+k.pri("done"))
		} else {
			fmt.Fprintf(&next, `<div class="next-row"><div class="date">—</div><div class="tx"><b>%s</b><span>%s</span></div></div>`,
				k.pri("none"), k.pri("nothing_blocked"))
		}
	}

	rel := fmt.Sprintf(`<div class="release"><span class="tag">—</span><b>%s</b><span class="r">%s</span></div>`,
		k.pri("no_done"), shortDay(d.Today))
	if r := latestDone(d.Tasks); r != nil {
		rel = fmt.Sprintf(`<div class="release"><span class="tag">%s</span><b>%s</b><span class="r">%s %s</span></div>`,
			e(r.ID), e(trunc(r.Title, 34)), k.pri("finish"), shortDay(r.FinishedAt))
	}

	compare := ""
	if c := d.Compare; c != nil {
		compare = fmt.Sprintf(`<div class="small mut" style="margin-top:10px">%s · %s</div>`,
			k.bi("compare"), e(Delta(c.Previous.Done, c.Current.Done)+" "+k.pri("done")))
	}

	body := k.stats(
		stat(fmt.Sprintf("%.0f%%", t.Percent), k.bi("complete")),
		stat(fmt.Sprint(t.Done), k.bi("tasks_done")),
		stat(fmt.Sprintf("%d / %d", msDone, len(d.Milestones)), k.bi("milestones")),
		stat(fmt.Sprint(t.Overdue+t.Blocked), k.bi("overdue_blocked")),
	) + compare + fmt.Sprintf(`<div class="sum-grid" style="margin-top:18px">
		<div class="card" style="display:flex;flex-direction:column"><div class="card-h"><h3>%s</h3></div>%s%s</div>
		<div class="card" style="display:flex;flex-direction:column"><div class="card-h"><h3>%s</h3></div>%s
		%s</div></div>`,
		k.bi("what_changed"), concl.String(), rel,
		k.bi("next"), next.String(), k.sparkBlock())

	k.open("exec_summary", title, lede)
	k.b.WriteString(body)
	k.close()
}

// sparkBlock renders the burndown sparkline, or nothing when there is no
// series to draw (a single point is not a trend).
func (k *deck) sparkBlock() string {
	d := k.d
	if len(d.Burn) < 2 {
		return ""
	}
	return fmt.Sprintf(`<div class="spark"><div class="spark-h"><span>%s</span><b>%d</b></div>%s`+
		`<div class="spark-x"><span>%s</span><span>%s %d → %d</span><span>%s</span></div></div>`,
		k.bi("remaining_tasks"), remaining(d), sparkSVG(d.Burn),
		firstDay(d.Burn), k.pri("scope"), scopeFirst(d), scopeLast(d), lastDay(d.Burn))
}

func (k *deck) bilingual(zh, en string) (string, string) {
	if k.d.Language == "en" {
		return en, zh
	}
	return zh, en
}

func remaining(d *Data) int {
	if n := len(d.Burn); n > 0 {
		return d.Burn[n-1].Remaining
	}
	return 0
}

func firstDay(points []Point) string {
	if len(points) == 0 {
		return "—"
	}
	return shortDay(points[0].Date)
}

func lastDay(points []Point) string {
	if len(points) == 0 {
		return "—"
	}
	return shortDay(points[len(points)-1].Date)
}

func scopeFirst(d *Data) int {
	if len(d.Burn) == 0 {
		return 0
	}
	return d.Burn[0].Scope
}

func scopeLast(d *Data) int {
	if len(d.Burn) == 0 {
		return 0
	}
	return d.Burn[len(d.Burn)-1].Scope
}

func (k *deck) milestonesPage() {
	d := k.d
	const perPage = 11
	early := 0
	for _, m := range d.Milestones {
		if s := m.SlipDays; s < 0 {
			early -= s
		}
	}
	zh := fmt.Sprintf("%d / %d 个里程碑已交付", 0, len(d.Milestones))
	done := 0
	for _, m := range d.Milestones {
		if m.Status == store.MsDone {
			done++
		}
	}
	zh = fmt.Sprintf("%d / %d 个里程碑已交付", done, len(d.Milestones))
	if early > 0 {
		zh += fmt.Sprintf("，累计提前 %d 天", early)
	}
	en := fmt.Sprintf("%d of %d milestones shipped", done, len(d.Milestones))
	if early > 0 {
		en += fmt.Sprintf(" %d days ahead in total", early)
	}
	title, lede := k.bilingual(zh, en)
	pages := (len(d.Milestones) + perPage - 1) / perPage
	if pages == 0 {
		pages = 1
	}
	for p := 0; p < pages; p++ {
		t := title
		if pages > 1 {
			t += fmt.Sprintf(" (%d/%d)", p+1, pages)
		}
		k.open("milestones", e(t), e(lede))
		var rows strings.Builder
		end := (p + 1) * perPage
		if end > len(d.Milestones) {
			end = len(d.Milestones)
		}
		for _, m := range d.Milestones[p*perPage : end] {
			rows.WriteString(k.msRow(m))
		}
		if len(d.Milestones) == 0 {
			fmt.Fprintf(&rows, `<div class="empty">%s</div>`, k.pri("none"))
		}
		fmt.Fprintf(&k.b, `<div class="card ms-card"><table class="ms-tbl">`+
			`<colgroup><col style="width:auto"><col style="width:250px"><col style="width:150px"><col style="width:110px"></colgroup>`+
			`<tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr>%s</table></div>`,
			k.bi("milestones"), k.bi("progress_col"), k.bi("delivery_col"), k.bi("slip_col"), rows.String())
		k.close()
	}
}

func (k *deck) msRow(m MsRow) string {
	color := "var(--done)"
	if m.Status == store.MsActive {
		color = "var(--accent)"
	} else if m.Status != store.MsDone {
		color = "var(--todo)"
	}
	when := "—"
	if m.Status == store.MsDone {
		when = k.pri("finish") + " " + shortDay(m.FinishedAt)
	} else if m.Due != "" {
		when = k.pri("due") + " " + m.Due
	}
	var slip string
	switch {
	case m.Status != store.MsDone:
		slip = `<span style="color:var(--accent);font-weight:600">` + k.pri("in_progress") + `</span>`
	case m.SlipDays < 0:
		slip = fmt.Sprintf(`<span class="early">%s %d %s</span>`, k.pri("early"), -m.SlipDays, k.pri("d"))
	case m.SlipDays > 0:
		slip = fmt.Sprintf(`<span class="late">%s %d %s</span>`, k.pri("late"), m.SlipDays, k.pri("d"))
	default:
		slip = `<span class="mut">` + k.pri("on_time") + `</span>`
	}
	return fmt.Sprintf(`<tr><td><div class="ms-name"><span class="dot" style="background:%s"></span>`+
		`<span class="id">%s</span><span class="nm">%s</span></div></td>`+
		`<td>%s</td><td class="small" style="color:var(--muted)">%s</td><td class="small">%s</td></tr>`,
		color, e(m.ID), e(m.Title), progressHTML(m.Percent, m.Done, m.Total, m.Status == store.MsActive), when, slip)
}

func (k *deck) schedulePage() {
	d := k.d
	m := activeMilestone(d.Milestones)
	if m == nil {
		// fall back to the milestone that still has open work
		for i := range d.Milestones {
			ms := &d.Milestones[i]
			open := 0
			for _, t := range d.Tasks {
				if t.Milestone == ms.ID && t.Status != store.TaskDone && t.Status != store.TaskDropped {
					open++
				}
			}
			if open > 0 {
				m = ms
				break
			}
		}
	}
	if m == nil {
		return
	}
	var tasks []TaskRow
	for _, t := range d.Tasks {
		if t.Milestone == m.ID {
			tasks = append(tasks, t)
		}
	}
	if len(tasks) == 0 {
		return
	}
	done := 0
	for _, t := range tasks {
		if t.Status == store.TaskDone {
			done++
		}
	}
	open := len(tasks) - done
	zh := fmt.Sprintf("%s 完成 %d / %d", m.ID, done, len(tasks))
	if open > 0 {
		zh += fmt.Sprintf("，剩 %d 项在途", open)
	}
	en := fmt.Sprintf("%s has %d of %d tasks done", m.ID, done, len(tasks))
	if open > 0 {
		en += fmt.Sprintf("; %d still open", open)
	}
	title, lede := k.bilingual(zh, en)

	const perPage = 9
	pages := (len(tasks) + perPage - 1) / perPage
	start, end := scheduleRange(tasks, d.Today)
	for p := 0; p < pages; p++ {
		t := title
		if pages > 1 {
			t += fmt.Sprintf(" (%d/%d)", p+1, pages)
		}
		k.open("current_ms", e(t), e(lede))
		fmt.Fprintf(&k.b, `<div class="chips-line"><span><b>%d</b> %s</span><span class="sep"></span>`+
			`<span><b>%d</b> %s</span><span class="sep"></span><span><b>%.0f%%</b> %s</span>`+
			`<span class="sep"></span><span>%s <b>%s</b></span></div>`,
			len(tasks), k.pri("tasks"), done, k.pri("done"), m.Percent, k.pri("progress"),
			k.pri("due"), orDash(m.Due))
		var rows strings.Builder
		last := (p + 1) * perPage
		if last > len(tasks) {
			last = len(tasks)
		}
		for _, r := range tasks[p*perPage : last] {
			rows.WriteString(k.ganttRow(r, start, end, d.Today))
		}
		fmt.Fprintf(&k.b, `<div class="gantt" style="margin-top:14px"><div class="g-head"><span>%s</span><div class="g-axis">%s</div><span class="r">%s</span></div>`+
			`<div class="g-rows">%s</div></div>`+
			`<div class="legend"><span><i class="k"></i>%s</span><span><i class="k due"></i>%s</span>`+
			`<span><i class="k line"></i>%s</span><span><i class="k today"></i>%s %s</span>`+
			`<span style="margin-left:auto">%s</span></div>`,
			k.bi("task"), axisTicks(start, end), k.bi("slip_col"), rows.String(),
			k.pri("finish"), k.pri("due"), k.pri("early"), k.pri("today"), shortDay(d.Today), e(m.ID))
		k.close()
	}
}

func (k *deck) ganttRow(r TaskRow, start, end, today string) string {
	pos := func(day string) float64 {
		if day == "" {
			return -1
		}
		a, ok := dateOf(start)
		if !ok {
			return -1
		}
		b, ok := dateOf(day)
		if !ok {
			return -1
		}
		span := days(a, endDate(end, a))
		if span <= 0 {
			return 0
		}
		p := float64(days(a, b)) * 100 / float64(span)
		if p < 0 {
			p = 0
		}
		if p > 100 {
			p = 100
		}
		return p
	}
	fin := oneDay(r.FinishedAt)
	due := r.Due
	doing := r.Status != store.TaskDone && r.Status != store.TaskDropped
	dot := fin
	if dot == "" && doing {
		dot = today
	}
	var bits strings.Builder
	if dot != "" && due != "" {
		a, b := pos(dot), pos(due)
		if a > b {
			a, b = b, a
		}
		color := "var(--done)"
		if doing {
			color = "var(--doing)"
		} else if r.SlipDays > 0 {
			color = "var(--late)"
		} else if r.SlipDays == 0 {
			color = "var(--faint)"
		}
		fmt.Fprintf(&bits, `<span class="g-line" style="left:%.2f%%;width:%.2f%%;background:%s;opacity:.35"></span>`, a, b-a, color)
	}
	if due != "" {
		fmt.Fprintf(&bits, `<span class="g-due" style="left:%.2f%%"></span>`, pos(due))
	}
	if dot != "" {
		fmt.Fprintf(&bits, `<span class="g-fin %s" style="left:%.2f%%"></span>`, map[bool]string{true: "doing", false: ""}[doing], pos(dot))
	}
	fmt.Fprintf(&bits, `<span class="g-today" style="left:%.2f%%"></span>`, pos(today))
	var slip string
	switch {
	case doing:
		slip = k.pri("in_progress")
	case due == "":
		slip = k.pri("no_due")
	case r.SlipDays < 0:
		slip = fmt.Sprintf("%s %d %s", k.pri("early"), -r.SlipDays, k.pri("d"))
	case r.SlipDays > 0:
		slip = fmt.Sprintf("%s %d %s", k.pri("late"), r.SlipDays, k.pri("d"))
	default:
		slip = k.pri("on_time")
	}
	return fmt.Sprintf(`<div class="g-row"><div class="g-label"><span class="id">%s</span>`+
		`<span class="nm">%s</span></div><div class="g-track">%s</div><div class="g-slip">%s</div></div>`,
		e(r.ID), e(trunc(r.Title, 22)), bits.String(), e(slip))
}

func oneDay(ts string) string {
	d := day(ts)
	if len(d) >= 10 {
		return d[:10]
	}
	return ""
}

func endDate(end string, fallback time.Time) time.Time {
	if t, ok := dateOf(end); ok {
		return t
	}
	return fallback
}

// scheduleRange returns a padded date range that covers every due and finish
// date of the given tasks, plus today. It never shrinks below 14 days.
func scheduleRange(tasks []TaskRow, today string) (string, string) {
	dates := []string{today}
	for _, r := range tasks {
		dates = append(dates, r.Due, oneDay(r.FinishedAt), oneDay(r.StartedAt))
	}
	var lo, hi time.Time
	for _, s := range dates {
		d, ok := dateOf(s)
		if !ok {
			continue
		}
		if lo.IsZero() || d.Before(lo) {
			lo = d
		}
		if hi.IsZero() || d.After(hi) {
			hi = d
		}
	}
	if lo.IsZero() {
		lo, _ = dateOf(today)
		hi = lo
	}
	lo = lo.AddDate(0, 0, -2)
	hi = hi.AddDate(0, 0, 2)
	if days(lo, hi) < 14 {
		hi = lo.AddDate(0, 0, 14)
	}
	return lo.Format("2006-01-02"), hi.Format("2006-01-02")
}

func axisTicks(start, end string) string {
	a, ok := dateOf(start)
	if !ok {
		return ""
	}
	b, ok := dateOf(end)
	if !ok {
		return ""
	}
	n := 6
	var out strings.Builder
	for i := 0; i < n; i++ {
		d := a.AddDate(0, 0, days(a, b)*i/(n-1))
		p := float64(i) * 100 / float64(n-1)
		fmt.Fprintf(&out, `<span style="left:%.2f%%">%s</span>`, p, d.Format("01-02"))
	}
	return out.String()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func (k *deck) deliveryPage() {
	d := k.d
	var open, done []TaskRow
	for _, r := range d.Tasks {
		switch r.Status {
		case store.TaskDone:
			done = append(done, r)
		case store.TaskDropped:
		default:
			open = append(open, r)
		}
	}
	sortTasksByFinish(done)
	var shown []TaskRow
	shown = append(shown, open...)
	for _, r := range done {
		if len(shown) >= 11 {
			break
		}
		shown = append(shown, r)
	}
	periodDone := d.Totals.PeriodDn
	zh := fmt.Sprintf("%d 项任务已交付", periodDone)
	if len(open) > 0 {
		zh += fmt.Sprintf("，%d 项在途", len(open))
	}
	en := fmt.Sprintf("%d tasks delivered", periodDone)
	if len(open) > 0 {
		en += fmt.Sprintf("; %d open", len(open))
	}
	title, lede := k.bilingual(zh, en)
	const perPage = 11
	pages := (len(shown) + perPage - 1) / perPage
	if pages == 0 {
		pages = 1
	}
	tok := d.Tokens != nil
	for p := 0; p < pages; p++ {
		t := title
		if pages > 1 {
			t += fmt.Sprintf(" (%d/%d)", p+1, pages)
		}
		k.open("delivery", e(t), e(lede))
		var rows strings.Builder
		last := (p + 1) * perPage
		if last > len(shown) {
			last = len(shown)
		}
		for _, r := range shown[p*perPage : last] {
			rows.WriteString(k.deliveryRow(r, tok))
		}
		thTok := ""
		if tok {
			thTok = `<th style="text-align:right">` + k.bi("tok") + `</th>`
		}
		fmt.Fprintf(&k.b, `<div class="card del-card"><table class="tbl">`+
			`<colgroup><col style="width:82px"><col><col style="width:94px"><col style="width:82px"><col style="width:100px"><col style="width:84px">%s</colgroup>`+
			`<tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th>%s</tr>%s</table>`+
			`<div class="del-note"><span>%s</span><span>%s</span></div></div>`,
			func() string {
				if tok {
					return `<col style="width:74px">`
				}
				return ""
			}(),
			k.bi("id"), k.bi("task"), k.bi("status"), k.bi("owner"), k.bi("date"), k.bi("slip_col"), thTok, rows.String(),
			fmt.Sprintf("%s %d + %s %d", k.pri("doing"), len(open), k.pri("done"), len(shown)-len(open)),
			fmt.Sprintf("%d %s · tasks.csv", len(d.Tasks), k.pri("tasks")))
		if len(shown) == 0 {
			fmt.Fprintf(&k.b, `<div class="empty">%s</div>`, k.pri("none"))
		}
		k.close()
	}
}

func sortTasksByFinish(rs []TaskRow) {
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j].FinishedAt > rs[j-1].FinishedAt; j-- {
			rs[j], rs[j-1] = rs[j-1], rs[j]
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (k *deck) deliveryRow(r TaskRow, tok bool) string {
	when := "—"
	if r.Status == store.TaskDone {
		when = shortDay(r.FinishedAt)
	} else if r.Due != "" {
		when = k.pri("due") + " " + shortDay(r.Due)
	}
	slip := `<span class="mut">—</span>`
	if r.Status == store.TaskDone {
		switch {
		case r.SlipDays < 0:
			slip = fmt.Sprintf(`<span class="early">−%d</span>`, -r.SlipDays)
		case r.SlipDays > 0:
			slip = fmt.Sprintf(`<span class="late">+%d</span>`, r.SlipDays)
		default:
			slip = `<span class="mut">0</span>`
		}
	}
	td := ""
	if tok {
		v := "—"
		if r.Tokens > 0 {
			v = usage.Human(r.Tokens)
		}
		td = `<td class="mono" style="text-align:right;color:var(--muted)">` + v + `</td>`
	}
	return fmt.Sprintf(`<tr><td class="mono" style="color:var(--faint)">%s</td><td>%s</td><td>%s</td>`+
		`<td>%s</td><td class="small" style="color:var(--muted)">%s</td><td class="small">%s</td>%s</tr>`,
		e(r.ID), e(r.Title), k.chip(r.Status, r.Overdue), e(orDash(r.Owner)), when, slip, td)
}

func (k *deck) teamPage() {
	d := k.d
	if len(d.People) == 0 {
		return
	}
	tk := d.Tokens
	humans, agents := 0, 0
	for _, p := range d.People {
		if p.Kind == "human" {
			humans++
		} else {
			agents++
		}
	}
	var title, lede string
	if tk != nil {
		peopleWord := "people"
		if humans == 1 {
			peopleWord = "person"
		}
		title, lede = k.bilingual(
			fmt.Sprintf("%d 人 + %d 个 agent，%s token 完成 %d 项", humans, agents, usage.Human(tk.Total.Total), d.Totals.Done),
			fmt.Sprintf("%d %s and %d agents spent %s tokens on %d tasks", humans, peopleWord, agents, usage.Human(tk.Total.Total), d.Totals.Done))
	} else {
		title, lede = k.bilingual(
			fmt.Sprintf("%d 名成员完成 %d 项任务", len(d.People), d.Totals.Done),
			fmt.Sprintf("%d contributors delivered %d tasks", len(d.People), d.Totals.Done))
	}

	body := ""
	if tk != nil {
		body += k.stats(
			stat(usage.Human(tk.Total.Total), k.bi("token_total")),
			stat(usage.Human(tk.Total.Out), k.bi("output")),
			stat(fmt.Sprintf("%.0f%%", share(tk.Total.CR, tk.Total.Total)), k.bi("cache_share")),
			func() string {
				if tk.Total.Priced {
					return stat(fmt.Sprintf("$%.2f", tk.Total.Cost), k.bi("cost"))
				}
				return stat(comma(tk.Total.N), k.bi("calls"))
			}(),
		)
		body += `<div class="tgrid">`
	} else {
		body += `<div style="display:flex;flex:1;min-height:0">`
	}

	var rows strings.Builder
	for _, p := range d.People {
		role := k.pri("agent_kind")
		if p.Kind == "human" {
			role = k.pri("human_kind")
		}
		fmt.Fprintf(&rows, `<tr><td><b>%s</b></td><td class="small" style="color:var(--muted)">%s</td>`+
			`<td class="mono" style="text-align:right">%d</td><td class="mono" style="text-align:right">%d</td>`+
			`<td class="mono" style="text-align:right">%s</td></tr>`,
			e(p.Name), role, p.TasksDone, p.Sessions, store.FmtMinutes(p.Minutes))
	}
	body += fmt.Sprintf(`<div class="card team-card"><div class="card-h"><h3>%s</h3><span class="note">%s</span></div>`+
		`<table class="tbl"><colgroup><col style="width:120px"><col><col style="width:70px"><col style="width:70px"><col style="width:70px"></colgroup>`+
		`<tr><th>%s</th><th>%s</th><th style="text-align:right">%s</th><th style="text-align:right">%s</th><th style="text-align:right">%s</th></tr>%s</table>`,
		k.bi("contributors"), k.pri("team"),
		k.bi("member"), k.bi("kind"), k.pri("tasks"), k.pri("sess"), k.pri("time"), rows.String())

	if len(d.Sessions) > 0 {
		body += `<div class="sub-h">` + k.bi("recent_sessions") + `</div>`
		for i, s := range d.Sessions {
			if i == 3 {
				break
			}
			when := strings.ReplaceAll(s.Since, "T", " ")
			if len(when) > 16 {
				when = when[:16]
			}
			body += fmt.Sprintf(`<div class="sess"><span class="sdot"></span><div><b>%s</b><span>%s · %s</span></div></div>`,
				e(trunc(s.Intent, 38)), e(s.Actor), e(when))
		}
	}
	body += fmt.Sprintf(`<div class="del-note" style="margin-top:auto"><span>%s</span><span>%d %s</span></div></div>`,
		k.pri("team"), len(d.Sessions), k.pri("sessions"))

	if tk != nil {
		body += `<div class="card tok-card"><div class="card-h"><h3>` + k.bi("token_mix") + `</h3><span class="note">` +
			usage.Human(tk.Total.Total) + ` total</span></div>`
		body += `<div class="tok-group"><div class="tok-title">` + k.pri("by_agent") + `</div>`
		for i, r := range tk.ByAgent {
			if i == 4 {
				break
			}
			body += barRow(r.Key, r.Total, tk.Total.Total, "var(--accent)")
		}
		body += `</div><div class="tok-group"><div class="tok-title">` + k.pri("by_module") + `</div>`
		for i, r := range tk.ByModule {
			if i == 5 {
				break
			}
			name := r.Key
			if name == "-" {
				name = k.pri("unattributed")
			}
			body += barRow(name, r.Total, tk.Total.Total, "var(--review)")
		}
		body += `</div>`
		if len(tk.Daily) > 0 {
			body += `<div class="tok-group"><div class="tok-title">` + k.pri("daily") + `</div><div class="daily">`
			days := tk.Daily
			if len(days) > 7 {
				days = days[len(days)-7:]
			}
			var maxv int64 = 1
			for _, x := range days {
				if x.Total > maxv {
					maxv = x.Total
				}
			}
			for _, x := range days {
				body += fmt.Sprintf(`<div class="dcol"><b>%s</b><span class="db" style="height:%.0fpx"></span><em>%s</em></div>`,
					usage.Human(x.Total), float64(x.Total)/float64(maxv)*38, shortDay(x.Date))
			}
			body += `</div></div>`
		}
		body += `</div>`
	}
	body += `</div>`

	k.open("team_spend", e(title), e(lede))
	k.b.WriteString(body)
	k.close()
}

func barRow(name string, n, total int64, color string) string {
	p := share(n, total)
	return fmt.Sprintf(`<div class="tok-row"><span class="nm">%s</span><span class="bar"><i style="width:%.1f%%;background:%s"></i></span>`+
		`<span class="v"><b>%s</b> · %.0f%%</span></div>`, e(name), p, color, usage.Human(n), p)
}

func (k *deck) risksPage() {
	d := k.d
	t := d.Totals
	var watch []watchCard
	// at-risk open tasks first
	for _, r := range d.Tasks {
		if len(watch) == 2 {
			break
		}
		if r.Status == store.TaskDone || r.Status == store.TaskDropped {
			continue
		}
		over := r.BudgetPct >= 100
		if !r.Overdue && r.Status != store.TaskBlocked && len(r.WaitingOn) == 0 && !over {
			continue
		}
		var why []string
		badge := ""
		if r.Overdue {
			why = append(why, fmt.Sprintf("%s %d %s", k.pri("late"), r.SlipDays, strings.TrimSpace(k.pri("d"))))
			badge = "var(--late-soft);color:var(--late)"
		}
		if r.Status == store.TaskBlocked {
			why = append(why, k.pri("blocked"))
			badge = "var(--blocked-soft);color:var(--blocked)"
		}
		if len(r.WaitingOn) > 0 {
			why = append(why, k.pri("waiting")+" "+strings.Join(r.WaitingOn, ", "))
		}
		if over {
			why = append(why, fmt.Sprintf("%s %.0f%%", k.pri("over_budget"), r.BudgetPct))
			badge = "var(--blocked-soft);color:var(--blocked)"
		}
		action := ""
		if r.Note != "" {
			action = trunc(r.Note, 60)
		}
		watch = append(watch, watchCard{
			title:  r.ID + " " + trunc(r.Title, 30),
			desc:   strings.Join(why, " · "),
			action: action,
			meta:   []string{k.pri(r.Status), "@" + orDash(r.Owner), shortDay(r.Due)},
			style:  badge,
		})
	}
	// every active milestone is worth a card: its closure is the next gate
	for i := range d.Milestones {
		if len(watch) == 3 {
			break
		}
		m := &d.Milestones[i]
		if m.Status != store.MsActive {
			continue
		}
		open := 0
		for _, t := range d.Tasks {
			if t.Milestone == m.ID && t.Status != store.TaskDone && t.Status != store.TaskDropped {
				open++
			}
		}
		watch = append(watch, watchCard{
			title:  m.ID + " " + trunc(m.Title, 30),
			desc:   fmt.Sprintf("%d / %d %s", m.Done, m.Total, k.pri("done")),
			action: k.pri("close_hint"),
			meta:   []string{k.pri("due") + " " + orDash(m.Due), fmt.Sprintf("%d %s", open, k.pri("open_tasks"))},
			style:  "var(--doing-soft);color:var(--doing)",
		})
	}
	// a planned milestone that has not started yet
	for i := range d.Milestones {
		if len(watch) == 3 {
			break
		}
		m := &d.Milestones[i]
		if m.Status != store.MsPlanned {
			continue
		}
		watch = append(watch, watchCard{
			title:  m.ID + " " + trunc(m.Title, 30),
			desc:   fmt.Sprintf("%d %s", m.Total, k.pri("tasks")),
			action: k.pri("milestone") + " · " + k.pri("todo"),
			meta:   []string{k.pri("due") + " " + orDash(m.Due)},
			style:  "var(--todo-soft);color:var(--todo)",
		})
	}
	// in-flight work is always worth a glance
	if len(watch) < 3 {
		open := openTasks(d.Tasks)
		if len(open) > 0 {
			var ids []string
			for _, r := range open {
				if len(ids) == 3 {
					break
				}
				ids = append(ids, r.ID)
			}
			watch = append(watch, watchCard{
				title: fmt.Sprintf("%d %s", len(open), k.pri("in_flight")),
				desc:  strings.Join(ids, " · "),
				meta:  []string{k.pri("doing") + " " + fmt.Sprint(d.Totals.Doing), k.pri("todo") + " " + fmt.Sprint(d.Totals.Todo)},
				style: "var(--todo-soft);color:var(--todo)",
			})
		}
	}
	title, lede := k.bilingual(
		fmt.Sprintf("%d 项延期 · %d 项阻塞，%d 项待跟进", t.Overdue, t.Blocked, len(watch)),
		fmt.Sprintf("%d overdue, %d blocked; %d items to follow up", t.Overdue, t.Blocked, len(watch)))
	k.open("watch", e(title), e(lede))

	k.b.WriteString(k.stats(
		stat(fmt.Sprint(t.Overdue), k.bi("overdue")),
		stat(fmt.Sprint(t.Blocked), k.bi("blocked")),
		stat(fmt.Sprint(t.Tasks-t.Done-t.Dropped), k.bi("in_flight")),
		stat(fmt.Sprint(d.Decisions), k.bi("decisions")),
	))
	cols := len(watch)
	if cols < 1 {
		cols = 1
	}
	fmt.Fprintf(&k.b, `<div class="watch-grid" style="grid-template-columns:repeat(%d,1fr)">`, cols)
	for i, w := range watch {
		style := w.style
		if style == "" {
			style = "var(--blocked-soft);color:var(--blocked)"
		}
		fmt.Fprintf(&k.b, `<div class="watch-card"><div class="wbadge" style="background:%s">%d</div>`+
			`<h4>%s</h4><p>%s</p>`, style, i+1, e(w.title), e(w.desc))
		if w.action != "" {
			fmt.Fprintf(&k.b, `<div class="wact">%s：%s</div>`, k.pri("action"), e(w.action))
		}
		fmt.Fprintf(&k.b, `<div class="wmeta">`)
		for _, m := range w.meta {
			fmt.Fprintf(&k.b, `<span>%s</span>`, e(m))
		}
		k.b.WriteString(`</div></div>`)
	}
	k.b.WriteString(`</div>`)
	concl := fmt.Sprintf("当前无延期与阻塞；完成在途任务后推进下一里程碑。")
	if t.Overdue+t.Blocked > 0 {
		concl = fmt.Sprintf("存在延期或阻塞，需要优先处理；处理结论记入决策。")
	}
	if k.d.Language == "en" {
		concl = "Nothing overdue or blocked; close open work, then move to the next milestone."
		if t.Overdue+t.Blocked > 0 {
			concl = "Overdue or blocked work needs a decision first; record the outcome as a decision."
		}
	}
	fmt.Fprintf(&k.b, `<div class="close-band"><b>%s</b><span>%s</span><span class="r">%d %s · %s</span></div>`,
		k.pri("conclusion"), e(concl), d.Decisions, k.pri("decisions"), e(d.Today))
	k.close()
}

type watchCard struct {
	title, desc, action string
	meta                []string
	style               string
}

// teamSlides adds one page per team: pipeline, tasks per stage, and what each
// member did. Running teams first, then the newest closed ones.
func (k *deck) teamSlides() {
	var show []TeamRow
	for i := len(k.d.Teams) - 1; i >= 0; i-- {
		if k.d.Teams[i].Status != "closed" {
			show = append(show, k.d.Teams[i])
		}
	}
	for i := len(k.d.Teams) - 1; i >= 0; i-- {
		if k.d.Teams[i].Status == "closed" {
			show = append(show, k.d.Teams[i])
		}
	}
	if len(show) > 6 {
		show = show[:6]
	}
	stageColor := func(st string) string {
		switch st {
		case "merge":
			return "var(--accent)"
		case "done":
			return "var(--done)"
		case "impl":
			return "var(--doing)"
		case "review":
			return "var(--review)"
		case "test":
			return "var(--blocked)"
		}
		return "var(--todo)"
	}
	const perPage = 6
	for _, t := range show {
		pages := (len(t.Members) + perPage - 1) / perPage
		if pages == 0 {
			pages = 1
		}
		for p := 0; p < pages; p++ {
			title := t.ID + " · " + t.Goal
			if pages > 1 {
				title += fmt.Sprintf(" (%d/%d)", p+1, pages)
			}
			k.open("team", e(title), k.pri("team"))
			status := k.chip(t.Status, false)
			modes := k.pri("mode") + " " + t.Mode
			fmt.Fprintf(&k.b, `<div class="team-head">%s<span>%s</span><span>%s</span>`+
				`<span class="mono">%s</span><span>%s</span></div>`,
				status, e(modes), e(strings.Join(stageNames(t.Pipeline, k.l), " → ")), e(t.Branch), e(store.FmtMinutes(t.Minutes)))
			k.b.WriteString(k.stats(
				stat(fmt.Sprint(t.Tasks), k.bi("tasks")),
				stat(fmt.Sprint(t.Merged), k.bi("merged")),
				stat(fmt.Sprint(t.Changes), k.bi("sent_back")),
				func() string {
					if t.Tokens > 0 {
						return stat(usage.Human(t.Tokens), k.bi("tok"))
					}
					return stat(fmt.Sprint(len(t.Members)-1), k.bi("members"))
				}(),
			))
			if t.Tasks > 0 {
				k.b.WriteString(`<div class="pipe">`)
				for _, sc := range t.Stages {
					fmt.Fprintf(&k.b, `<i style="width:%.2f%%;background:%s"></i>`,
						float64(sc.N)*100/float64(t.Tasks), stageColor(sc.Stage))
				}
				k.b.WriteString(`</div><div class="stage-legend">`)
				for _, sc := range t.Stages {
					fmt.Fprintf(&k.b, `<span><i style="background:%s"></i>%s %d</span>`,
						stageColor(sc.Stage), e(k.l.St(sc.Stage)), sc.N)
				}
				k.b.WriteString(`</div>`)
			}
			tok := t.Tokens > 0
			var rows strings.Builder
			end := (p + 1) * perPage
			if end > len(t.Members) {
				end = len(t.Members)
			}
			for _, m := range t.Members[p*perPage : end] {
				statusCell := ""
				if m.Status != "" {
					statusCell = k.chip(m.Status, false)
				}
				tokCell := ""
				if tok {
					tokCell = `<td class="mono" style="text-align:right">` + tokOrDash(m.Tokens) + `</td>`
				}
				fmt.Fprintf(&rows, `<tr><td class="mono">%s</td><td>%s</td><td>%s</td><td>%s</td>`+
					`<td class="mono" style="text-align:right">%d</td><td class="mono" style="text-align:right">%s</td>`+
					`<td class="mono" style="text-align:right">%d</td><td class="mono" style="text-align:right">%d</td>`+
					`<td class="mono" style="text-align:right">%d</td>%s</tr>`,
					e(m.ID), e(k.l.St(m.Role)), e(agentModel(m)), statusCell,
					m.Sessions, store.FmtMinutes(m.Minutes), m.Submits, m.Approves, m.Changes, tokCell)
			}
			thTok := ""
			if tok {
				thTok = `<th style="text-align:right">` + k.bi("tok") + `</th>`
			}
			fmt.Fprintf(&k.b, `<div class="card" style="flex:1;min-height:0;padding:8px 18px 4px"><table class="tbl">`+
				`<colgroup><col style="width:84px"><col style="width:80px"><col><col style="width:76px"><col style="width:60px">`+
				`<col style="width:64px"><col style="width:58px"><col style="width:58px"><col style="width:46px">%s</colgroup>`+
				`<tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th style="text-align:right">%s</th>`+
				`<th style="text-align:right">%s</th><th style="text-align:right">%s</th>`+
				`<th style="text-align:right">%s</th><th style="text-align:right">%s</th>%s</tr>%s</table></div>`,
				func() string {
					if tok {
						return `<col style="width:60px">`
					}
					return ""
				}(),
				k.bi("member"), k.bi("role"), k.bi("agent_model"), k.bi("status"), k.pri("sess"),
				k.pri("time"), k.pri("submits"), k.pri("approves"), k.pri("sent_back"), thTok, rows.String())
			k.close()
		}
	}
}

func stageNames(pipeline []string, l Labels) []string {
	out := make([]string, 0, len(pipeline)+2)
	for _, st := range pipeline {
		out = append(out, l.St(st))
	}
	out = append(out, l.St("merge"), l.St("done"))
	return out
}

// HTML renders the full slide deck.
func HTML(d *Data) string {
	accent := "#4F46E5"
	if c := d.Brand["primary"]; c != "" {
		accent = c
	}
	k := &deck{d: d, l: L(langOf(d)), l2: L(otherLang(d)), accent: accent}
	k.footer = fmt.Sprintf("%s · %s · %s · %s", d.Project, labels[langOf(d)]["report"], d.Today, d.GeneratedBy)
	k.cover()
	k.summaryPage()
	k.milestonesPage()
	k.schedulePage()
	k.deliveryPage()
	k.teamPage()
	k.risksPage()
	k.teamSlides()
	body := strings.ReplaceAll(k.b.String(), "%TOTAL%", fmt.Sprint(k.n))
	return fmt.Sprintf(`<!DOCTYPE html><html lang="%s"><head><meta charset="utf-8">`+
		`<meta name="viewport" content="width=device-width,initial-scale=1">`+
		`<meta name="color-scheme" content="light dark"><title>%s · %s</title><style>%s</style></head>`+
		`<body><div id="stage" style="--accent:%s;--accent-deep:%s">%s</div>`+
		`<div id="nav"><div></div></div><div id="hint">← → · F · T · P</div><script>%s</script></body></html>`,
		langOf(d), e(d.Project), e(labels[langOf(d)]["report"]), deckCSS, accent, accent, body, deckJS)
}

func langOf(d *Data) string {
	if d.Language == "en" {
		return "en"
	}
	return "zh"
}

func otherLang(d *Data) string {
	if langOf(d) == "en" {
		return "zh"
	}
	return "en"
}

// PortfolioHTML renders a cross-project deck: one overview page plus each
// project's milestone scorecard.
func PortfolioHTML(all []*Data) string {
	if len(all) == 0 {
		return HTML(&Data{Project: "wd2law", Language: "zh"})
	}
	base := *all[0]
	k := &deck{d: &base, l: L(langOf(&base)), l2: L(otherLang(&base)), accent: "#4F46E5"}
	k.footer = "wd2law portfolio"
	k.n++
	var rows strings.Builder
	for _, d := range all {
		rows.WriteString(fmt.Sprintf(`<tr><td><b>%s</b></td><td>%s</td><td class="mono">%d / %d</td>`+
			`<td class="mono">%d</td><td class="mono">%d</td><td class="mono">%d</td></tr>`,
			e(d.Project), progressHTML(d.Totals.Percent, d.Totals.Done, d.Totals.Tasks-d.Totals.Dropped, d.Totals.Doing > 0),
			d.Totals.Done, d.Totals.Tasks-d.Totals.Dropped, d.Totals.Doing+d.Totals.Review, d.Totals.Blocked, d.Totals.Overdue))
	}
	fmt.Fprintf(&k.b, `<section class="slide on"><div class="pad"><div class="head"><div class="kicker">%s</div>`+
		`<h1 class="title">%s</h1><p class="lede">%s</p></div><div class="body">`+
		`<div class="card"><table class="tbl"><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr>%s</table></div>`+
		`</div></div><div class="foot"><span>%s</span><span class="pg">01 / %%TOTAL%%</span></div></section>`,
		k.kicker("overview"), e(k.pri("overview")), e(k.pri("report")),
		k.bi("title"), k.bi("progress_col"), k.bi("done"), k.bi("doing"), k.bi("blocked"), k.bi("overdue"), rows.String(),
		e(k.footer))
	for _, d := range all {
		k.d = d
		k.l = L(langOf(d))
		k.l2 = L(otherLang(d))
		done := 0
		for _, m := range d.Milestones {
			if m.Status == store.MsDone {
				done++
			}
		}
		title := fmt.Sprintf("%s · %d / %d 个里程碑已交付", d.Project, done, len(d.Milestones))
		if langOf(d) == "en" {
			title = fmt.Sprintf("%s · %d of %d milestones shipped", d.Project, done, len(d.Milestones))
		}
		k.open("milestones", e(title), "")
		var mr strings.Builder
		for _, m := range d.Milestones {
			mr.WriteString(k.msRow(m))
		}
		fmt.Fprintf(&k.b, `<div class="card ms-card"><table class="ms-tbl">`+
			`<colgroup><col style="width:auto"><col style="width:250px"><col style="width:150px"><col style="width:110px"></colgroup>`+
			`<tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr>%s</table></div>`,
			k.bi("milestones"), k.bi("progress_col"), k.bi("delivery_col"), k.bi("slip_col"), mr.String())
		k.close()
	}
	body := strings.ReplaceAll(k.b.String(), "%TOTAL%", fmt.Sprint(k.n))
	return fmt.Sprintf(`<!DOCTYPE html><html lang="zh"><head><meta charset="utf-8"><title>wd2law portfolio</title>`+
		`<style>%s</style></head><body><div id="stage">%s</div><div id="nav"><div></div></div>`+
		`<script>%s</script></body></html>`, deckCSS, body, deckJS)
}

// tokOrDash formats a token count, or "" when unknown.
func tokOrDash(n int64) string {
	if n == 0 {
		return ""
	}
	return usage.Human(n)
}

// autoSummary is used when the agent did not supply one: facts only, no
// judgment. Chinese and English lines alternate so summaryPairs can pair them.
func autoSummary(d *Data, l Labels) string {
	t := d.Totals
	done, active := 0, 0
	var cur *MsRow
	for i := range d.Milestones {
		switch d.Milestones[i].Status {
		case store.MsDone:
			done++
		case store.MsActive:
			active++
			if cur == nil {
				cur = &d.Milestones[i]
			}
		}
	}
	var zh, en []string
	zh = append(zh, fmt.Sprintf("整体完成 %.0f%%（%d/%d），本期完成 %d 项", t.Percent, t.Done, t.Tasks-t.Dropped, t.PeriodDn))
	en = append(en, fmt.Sprintf("%.0f%% complete (%d/%d), %d done in period", t.Percent, t.Done, t.Tasks-t.Dropped, t.PeriodDn))
	if cur != nil {
		zh = append(zh, fmt.Sprintf("当前里程碑 %s %s：%.0f%%，截止 %s", cur.ID, cur.Title, cur.Percent, orDash(cur.Due)))
		en = append(en, fmt.Sprintf("Current milestone %s %s: %.0f%%, due %s", cur.ID, cur.Title, cur.Percent, orDash(cur.Due)))
	}
	if t.Overdue > 0 || t.Blocked > 0 {
		zh = append(zh, fmt.Sprintf("风险：延期 %d 项、阻塞 %d 项", t.Overdue, t.Blocked))
		en = append(en, fmt.Sprintf("Risks: %d overdue, %d blocked", t.Overdue, t.Blocked))
	} else {
		zh = append(zh, fmt.Sprintf("已交付 %d 个里程碑，%d 个进行中，无延期与阻塞", done, active))
		en = append(en, fmt.Sprintf("%d milestones delivered, %d in progress; nothing overdue or blocked", done, active))
	}
	var out []string
	for i := range zh {
		out = append(out, zh[i], en[i])
	}
	return strings.Join(out, "\n")
}

// coverPeriod returns the span covered by the report data, or today.
func coverPeriod(d *Data) string {
	lo, hi := "", ""
	for _, r := range d.Tasks {
		for _, s := range []string{oneDay(r.StartedAt), oneDay(r.FinishedAt), r.Due} {
			if s == "" {
				continue
			}
			if lo == "" || s < lo {
				lo = s
			}
			if hi == "" || s > hi {
				hi = s
			}
		}
	}
	if lo == "" || hi == "" {
		return d.Today
	}
	return shortDay(lo) + " → " + shortDay(hi)
}

// isEnglishLine reports whether a summary line is mostly Latin.
func isEnglishLine(s string) bool {
	latin, han := 0, 0
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			latin++
		case unicode.Is(unicode.Han, r):
			han++
		}
	}
	return latin > han*2
}

// comma formats an integer with thousands separators.
func comma(n int64) string {
	s := fmt.Sprint(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
