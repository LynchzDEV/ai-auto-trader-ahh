# Generates all.html, versions.html and desk.html from hf.html's shared CSS/helpers. Run before build_worker.py.
import os
H = os.path.dirname(os.path.abspath(__file__))
h = open(os.path.join(H, 'hf.html')).read()
css = h[h.index('<style>'):h.index('</style>')] + '''
.dot{display:inline-block;width:10px;height:10px;border-radius:50%;margin-right:6px;vertical-align:middle}
.bar{background:#1f2937;border-radius:6px;height:8px;width:110px;display:inline-block;vertical-align:middle;overflow:hidden;margin-right:6px}
.bar>i{display:block;height:100%}
.nav{margin:2px 0 10px;font-size:13px}.nav a{color:#93c5fd;margin-right:14px}
th.l,td.l{text-align:left!important}
h3{font-size:14px;margin:12px 0 6px}
.legend span{margin-right:14px;font-size:12px}
</style>'''
helpers = h[h.index('function $(id)'):h.index('function card(')]
navjs = r'''
function shortLabel(x){return String((x&&x.label)||(x&&x.id)||'').replace(/\s*\(.*\)\s*$/,'')}
function navHtml(L){var h='<a href="/grokdesk/all">All desks</a><a href="/grokdesk/versions">Versions</a>';(L||[]).forEach(function(x){h+='<a href="/grokdesk/'+esc(x.id)+'">'+esc(shortLabel(x))+'</a>'});return h}
'''
head = '<!doctype html>\n<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">\n<title>TITLE</title>\n' + css + '</head>\n<body>\n<div class="wrap">\n'
poll_desks = '''
function tick(){
  if(document.hidden){setTimeout(tick,POLL);return}
  fetch('/api/grokdesk/desks',{cache:'no-store'}).then(function(r){if(!r.ok)return r.text().then(function(t){throw new Error('HTTP '+r.status+' '+t.slice(0,120))});return r.json()})
  .then(function(d){$('err').textContent='';if($('nav'))$('nav').innerHTML=navHtml(d.desks);render(d)}).catch(function(e){$('err').textContent='Could not load desks: '+e.message})
  .then(function(){setTimeout(tick,POLL)});
}
tick();
})();
</script></div></body></html>'''
all_body = '''<h1>All paper desks <span class="muted" style="font-size:13px">(paper only · read-only · refreshes every 10s)</span></h1>
<div class="nav" id="nav"><a href="/grokdesk/all">All desks</a><a href="/grokdesk/versions">Versions</a></div>
<div class="sub" id="sub">Loading…</div><div id="err"></div>
<section><h2>Comparison <span class="muted" style="font-size:12px">(current version of each desk)</span></h2><table id="cmp"></table></section>
<section><h2>Equity, % since each version's start <span id="win" style="font-size:12px;margin-left:10px"></span></h2><div class="legend" id="legend"></div><svg id="chart" viewBox="0 0 1000 220" preserveAspectRatio="none" style="height:240px"></svg><div class="muted" style="font-size:11px" id="axis"></div></section>
<div id="desks"></div>
<script>
(function(){
var POLL=10000;
''' + helpers + navjs + '''
function prog(p,c){var w=Math.max(0,Math.min(100,p||0));return '<span class="bar"><i style="width:'+w+'%;background:'+c+'"></i></span>'+sgn(p,1,'%')}
function render(D){
  var L=D.desks||[],pushed=D.pushed_at?Date.parse(D.pushed_at):0;
  $('sub').textContent='Pushed '+(pushed?Math.round((Date.now()-pushed)/1000)+'s ago':'?')+' · '+L.length+' desks · progress = net % toward +100% of the version start equity';
  var h='<tr><th class="l">Desk</th><th class="l">Strategy / version</th><th>Equity</th><th>Net PnL</th><th class="l">Progress to +100%</th><th>Closed trades</th><th>Win rate</th><th>Open pos.</th><th>Max DD</th><th class="l">Status</th></tr>';
  L.forEach(function(x){var v=x.version||{},a=x.account||{},st=x.status||{},c=x.color||'#e5e7eb';
    if(x.error){h+='<tr><td class="l"><span class="dot" style="background:'+c+'"></span>'+esc(x.label)+'</td><td class="l muted" colspan="9">no data ('+esc(x.error)+')</td></tr>';return}
    h+='<tr><td class="l"><span class="dot" style="background:'+c+'"></span><a href="/grokdesk/'+esc(x.id)+'" style="color:#e5e7eb">'+esc(x.label)+'</a></td><td class="l">'+esc(x.strategy)+' · v'+esc(v.n)+'<div class="muted" style="font-size:11px">since '+bkk(v.started_ms)+'</div></td><td>'+num(a.equity,2)+'</td><td>'+sgn(v.net_pnl,2)+' <span style="font-size:12px">'+sgn(v.net_pnl_pct,2,'%')+'</span></td><td class="l">'+prog(v.progress_to_2x_pct,c)+'</td><td>'+esc(v.trades)+'</td><td>'+(v.win_rate_pct==null?'–':num(v.win_rate_pct,1)+'%')+'</td><td>'+esc(a.open_positions)+'</td><td>'+num(v.max_drawdown_pct,2)+'%</td><td class="l">'+(st.killed||a.killed?'<b class="neg">KILLED</b>':st.halted||a.halted?'<b class="neg">halted</b>':'<span class="pos">running</span>')+' <span class="muted" style="font-size:11px">cycle '+esc(st.last_cycle||'')+'</span></td></tr>'});
  $('cmp').innerHTML=h;
  // overlaid chart in % of version start equity
  var now=Date.now(),rec=(D.desks||[]).map(function(x){return (x.version||{}).started_ms||0}).filter(function(t){return t>now-6*3600e3}),auto=rec.length?Math.min.apply(null,rec)-5*60e3:now-24*3600e3,WIN=(window.__win===-1)?0:(window.__win||0),wmin=window.__win===-1?0:(WIN?now-WIN:auto),t0=Infinity,t1=-Infinity,lo=0,hi=0,S=[];
  $('win').innerHTML=[['recent runs','r'],['6h',6],['24h',24],['3d',72],['all',0]].map(function(w){var on=w[1]==='r'?!window.__win:(w[1]?w[1]*3600e3===window.__win:window.__win===-1);return '<a href="#" data-w="'+w[1]+'" style="margin-right:8px;color:'+(on?'#fff':'#93c5fd')+';'+(on?'font-weight:700':'')+'">'+w[0]+'</a>'}).join('');
  Array.prototype.forEach.call($('win').querySelectorAll('a'),function(a){a.onclick=function(e){e.preventDefault();var v=a.getAttribute('data-w');window.__win=v==='r'?0:(+v?+v*3600e3:-1);render(window.__last)}});
  window.__last=D;
  L.forEach(function(x){var v=x.version||{},b=v.start_equity||1000,C=(x.equity_curve||[]).filter(function(p){return typeof p.equity==='number'&&p.t});
    if(x.account&&typeof x.account.equity==='number')C=C.concat([{t:Date.now(),equity:x.account.equity}]);
    if(v.started_ms)C=[{t:v.started_ms,equity:b}].concat(C);
    var P=C.map(function(p){return {t:p.t,y:100*(p.equity/b-1)}});
    if(wmin>0){var before=P.filter(function(p){return p.t<wmin}),inw=P.filter(function(p){return p.t>=wmin});P=(before.length?[{t:wmin,y:before[before.length-1].y}]:[]).concat(inw)}P.forEach(function(p){t0=Math.min(t0,p.t);t1=Math.max(t1,p.t);lo=Math.min(lo,p.y);hi=Math.max(hi,p.y)});S.push({c:x.color||'#e5e7eb',P:P,l:x.label})});
  if(hi-lo<2){hi+=1;lo-=1}
  var sv='',zy=(210-(0-lo)/(hi-lo)*200).toFixed(1);
  sv+='<line x1="0" x2="1000" y1="'+zy+'" y2="'+zy+'" stroke="#374151" stroke-dasharray="4 4" vector-effect="non-scaling-stroke"/>';
  if(hi>=100){var y2=(210-(100-lo)/(hi-lo)*200).toFixed(1);sv+='<line x1="0" x2="1000" y1="'+y2+'" y2="'+y2+'" stroke="#a16207" stroke-dasharray="4 4" vector-effect="non-scaling-stroke"/>'}
  S.forEach(function(s){if(s.P.length<2)return;sv+='<polyline fill="none" stroke="'+s.c+'" stroke-width="2" vector-effect="non-scaling-stroke" points="'+s.P.map(function(p){return ((p.t-t0)/Math.max(1,t1-t0)*1000).toFixed(1)+','+(210-(p.y-lo)/(hi-lo)*200).toFixed(1)}).join(' ')+'"/>'});
  sv+='<text x="4" y="12" fill="#9ca3af" font-size="11">'+num(hi,1)+'%</text><text x="4" y="216" fill="#9ca3af" font-size="11">'+num(lo,1)+'%</text>';
  $('chart').innerHTML=sv;
  $('legend').innerHTML=S.map(function(s){return '<span><span class="dot" style="background:'+s.c+'"></span>'+esc(s.l)+'</span>'}).join('');
  $('axis').textContent=isFinite(t0)?(bkk(t0)+' → '+bkk(t1)+' Bangkok · dashed grey 0%, dashed amber +100% (when in range)'):'';
  var out='';
  L.forEach(function(x){if(x.error)return;var P=(x.positions||[]).slice().sort(function(a,b){return b.open_time-a.open_time}),T=(x.trades||[]).slice().sort(function(a,b){return b.close_time-a.close_time}).slice(0,25),c=x.color||'#e5e7eb';
    out+='<section id="d-'+esc(x.id)+'"><h2><span class="dot" style="background:'+c+'"></span>'+esc(x.label)+' <span class="muted" style="font-size:12px">'+esc(x.strategy)+' · v'+esc((x.version||{}).n)+' · legs: '+esc((x.legs||[]).join(', '))+' · <a href="/grokdesk/'+esc(x.id)+'" style="color:#93c5fd">full page</a></span></h2>';
    out+='<h3>Open positions ('+P.length+')</h3><table><tr><th class="l">Symbol</th><th class="l">Side</th><th class="l">Leg</th><th>Entry</th><th>Mark</th><th>Stop</th><th>Target</th><th>Notional</th><th>uPnL</th><th>uPnL %</th><th>Age</th></tr>';
    P.forEach(function(p){out+='<tr><td class="l">'+esc(p.symbol)+'</td><td class="l">'+side(p.side)+'</td><td class="l">'+esc(leg(p.reason))+'</td><td>'+px(p.entry)+'</td><td>'+px(p.mark)+'</td><td>'+px(p.stop)+'</td><td>'+px(p.take)+'</td><td>'+num(p.notional,2)+'</td><td>'+sgn(p.unrealized_pnl,2)+'</td><td>'+sgn(p.pnl_price_pct,2,'%')+'</td><td>'+age(p.open_time)+'</td></tr>'});
    if(!P.length)out+='<tr><td class="l muted" colspan="11">No open positions.</td></tr>';
    out+='</table><h3>Recent closed trades (latest '+T.length+' of '+esc(x.closed_trades_version)+' in this version)</h3><table><tr><th class="l">Closed (Bangkok)</th><th class="l">Symbol</th><th class="l">Side</th><th>Entry</th><th>Exit</th><th>Net PnL</th><th>Fees</th><th>Held</th><th>Exit reason</th></tr>';
    T.forEach(function(t){out+='<tr><td class="l">'+bkk(t.close_time)+'</td><td class="l">'+esc(t.symbol)+'</td><td class="l">'+side(t.side)+'</td><td>'+px(t.entry)+'</td><td>'+px(t.exit)+'</td><td>'+sgn(t.net_pnl,2)+'</td><td>'+num(t.fees,3)+'</td><td>'+Math.round((t.close_time-t.open_time)/60000)+'m</td><td>'+why(t.reason)+'</td></tr>'});
    if(!T.length)out+='<tr><td class="l muted" colspan="9">No closed trades in this version yet.</td></tr>';
    out+='</table></section>'});
  $('desks').innerHTML=out;
}
'''
ver_body = '''<h1>Desk versions <span class="muted" style="font-size:13px">(each reset to 1000 USDT or redeploy is a new numbered version)</span></h1>
<div class="nav" id="nav"><a href="/grokdesk/all">All desks</a><a href="/grokdesk/versions">Versions</a></div>
<div class="sub" id="sub">Loading…</div><div id="err"></div>
<div id="vers"></div>
<script>
(function(){
var POLL=30000;
''' + helpers + navjs + '''
function render(D){
  var L=D.desks||[],key=JSON.stringify(L.map(function(x){return [x.id,(x.version||{}).n,(x.version||{}).trades,(x.versions||[]).length]}));
  $('sub').textContent='Pushed '+(D.pushed_at||'?')+' UTC · '+L.length+' desks';
  if(key===window.__vk)return;window.__vk=key;
  var out='';
  L.forEach(function(x){var v=x.version||{},VS=x.versions||[],c=x.color||'#e5e7eb';
    out+='<section><h2><span class="dot" style="background:'+c+'"></span><a href="/grokdesk/'+esc(x.id)+'" style="color:#e5e7eb">'+esc(x.label)+'</a> <a href="/grokdesk/'+esc(x.id)+'" class="muted" style="font-size:12px;color:#93c5fd;font-weight:400">full page</a></h2>';
    out+='<div class="ver"><b>Current: version '+esc(v.n)+'</b> · '+esc(v.name)+' · started '+bkk(v.started_ms)+' Bangkok · start '+num(v.start_equity,2)+' → now '+num(v.equity,2)+' ('+sgn(v.net_pnl,2)+', '+sgn(v.net_pnl_pct,2,'%')+') · '+esc(v.trades)+' trades'+(v.note?'<div class="muted" style="font-size:12px">'+esc(v.note)+'</div>':'')+'</div>';
    out+='<table><tr><th class="l">Version</th><th class="l">Name</th><th class="l">Config</th><th class="l">Started (Bangkok)</th><th class="l">Ended</th><th>Start eq.</th><th>End eq.</th><th>Net PnL</th><th>Trades</th><th>Win rate</th><th>Max DD</th></tr>';
    VS.forEach(function(p){out+='<tr><td class="l">v'+esc(p.n)+'</td><td class="l">'+esc(p.name)+'</td><td class="l">'+esc(p.config_name)+'</td><td class="l">'+bkk(p.started_ms)+'</td><td class="l">'+(p.ended_ms?bkk(p.ended_ms):'–')+'</td><td>'+num(p.start_equity,2)+'</td><td>'+num(p.end_equity,2)+'</td><td>'+sgn(p.net_pnl,2)+'</td><td>'+esc(p.trades)+'</td><td>'+(p.win_rate_pct==null?'–':num(p.win_rate_pct,1)+'%')+'</td><td>'+(p.max_drawdown_pct==null?'–':num(p.max_drawdown_pct,2)+'%')+'</td></tr>'});
    if(!VS.length)out+='<tr><td class="l muted" colspan="11">No past versions.</td></tr>';
    out+='</table>';
    VS.forEach(function(p){var T=(p.trade_list||[]).slice().sort(function(a,b){return b.close_time-a.close_time});
      out+='<details><summary>v'+esc(p.n)+' · '+esc(p.name)+' · '+T.length+' trades'+(p.note?' · '+esc(p.note):'')+'</summary><table><tr><th class="l">Closed (Bangkok)</th><th class="l">Symbol</th><th class="l">Side</th><th>Entry</th><th>Exit</th><th>Net PnL</th><th>Fees</th><th>Held</th><th>Exit reason</th></tr>';
      T.forEach(function(t){out+='<tr><td class="l">'+bkk(t.close_time)+'</td><td class="l">'+esc(t.symbol)+'</td><td class="l">'+side(t.side)+'</td><td>'+px(t.entry)+'</td><td>'+px(t.exit)+'</td><td>'+sgn(t.net_pnl,3)+'</td><td>'+num(t.fees,3)+'</td><td>'+Math.round((t.close_time-t.open_time)/60000)+'m</td><td>'+why(t.reason)+'</td></tr>'});
      if(!T.length)out+='<tr><td class="l muted" colspan="9">No trades in this version.</td></tr>';
      out+='</table></details>'});
    out+='</section>'});
  $('vers').innerHTML=out;
}
'''
desk_body = r'''<h1 id="title">Paper desk</h1>
<div class="nav" id="nav"><a href="/grokdesk/all">All desks</a><a href="/grokdesk/versions">Versions</a></div>
<div class="ver" id="ver"></div>
<div class="sub" id="sub">Loading…</div>
<div id="err"></div>
<div class="cards" id="cards"></div>
<section><h2>Equity</h2><svg id="curve" viewBox="0 0 1000 120" preserveAspectRatio="none"></svg></section>
<section><h2>Open positions <span class="muted" id="npos"></span></h2><table id="pos"></table></section>
<section><h2>Closed trades (this version) <span class="muted" id="ntr"></span></h2><table id="tr"></table></section>
<section><h2>Past versions <span class="muted" id="nvers"></span></h2><div class="muted" style="font-size:12px;margin-bottom:6px">Each reset to 1000 USDT or redeploy starts a new numbered version. Archived ledgers stay here. Click a version to see its trades. All desks are also on the <a href="/grokdesk/versions" style="color:#93c5fd">Versions</a> page.</div><table id="vers"></table><div id="vtrades"></div></section>
<script>
(function(){
var POLL=5000;
var ID=(location.pathname.replace(/\/+$/,'').match(/\/grokdesk(?:\/([A-Za-z0-9_-]+))?$/)||[])[1]||'main';
''' + helpers + navjs + r'''
function card(k,v){return '<div class="card"><div class="k">'+k+'</div><div class="v">'+v+'</div></div>'}
function render(d){
  if(d.error){$('err').textContent=d.error;return}
  var a=d.account||{},st=d.status||{},V=d.version||{};
  document.title=(d.label||ID)+' (paper)';
  $('title').innerHTML=esc(d.label||ID)+' <span class="muted" style="font-size:13px">'+esc(d.strategy||'')+(d.legs&&d.legs.length?' · legs: '+esc(d.legs.join(', ')): '')+' · paper only · read-only</span>';
  var pushed=d.pushed_at?Date.parse(d.pushed_at):0;
  $('sub').innerHTML='Desk generated '+esc(d.generated_at||'?')+' UTC · pushed '+(pushed?Math.round((Date.now()-pushed)/1000)+'s ago':'?')+' · last cycle '+esc(st.last_cycle||'?')+' · cycles '+esc(st.cycles)+' · page refreshes every 5s'+(st.killed||a.killed?' · <b class="neg">KILLED</b>':'')+(st.halted||a.halted?' · <b class="neg">halted</b>':'')+(st.desk_stale?' · <b class="neg">desk stale</b>':'');
  $('cards').innerHTML=card('Equity (USDT)',num(a.equity,2))+card('Net PnL',sgn(V.net_pnl!=null?V.net_pnl:a.net_pnl,2)+' <span style="font-size:13px">'+sgn(V.net_pnl_pct!=null?V.net_pnl_pct:a.net_pnl_pct,2,'%')+'</span>')+card('Realized',sgn(a.realized_pnl,2))+card('Unrealized',sgn(a.unrealized_pnl,2))+card('Today',sgn(a.day_pnl,2))+card('Fees / funding',num(a.fees_paid,2)+' / '+num(a.funding_paid,2))+card('Open / closed',esc(a.open_positions)+' / '+esc(V.trades!=null?V.trades:a.closed_trades))+card('Win rate',(V.trades||a.closed_trades)?num(V.win_rate_pct!=null?V.win_rate_pct:a.win_rate_pct,0)+'%':'–')+card('Drawdown',num(V.max_drawdown_pct!=null?V.max_drawdown_pct:a.drawdown_pct,2)+'%');
  var P=(d.positions||[]).slice().sort(function(x,y){return y.open_time-x.open_time});
  $('npos').textContent='('+P.length+')';
  var h='<tr><th>Symbol</th><th>Side</th><th>Leg</th><th>Entry</th><th>Mark</th><th>Stop</th><th>Target</th><th>Notional</th><th>uPnL</th><th>uPnL %</th><th>Age</th></tr>';
  P.forEach(function(p){h+='<tr><td>'+esc(p.symbol)+'</td><td>'+side(p.side)+'</td><td>'+esc(leg(p.reason))+'</td><td>'+px(p.entry)+'</td><td>'+px(p.mark)+'</td><td>'+px(p.stop)+'</td><td>'+px(p.take)+'</td><td>'+num(p.notional,2)+'</td><td>'+sgn(p.unrealized_pnl,3)+'</td><td>'+sgn(p.pnl_price_pct,2,'%')+'</td><td>'+age(p.open_time)+'</td></tr>'});
  if(!P.length)h+='<tr><td colspan="11" class="muted" style="text-align:left">No open positions.</td></tr>';
  $('pos').innerHTML=h;
  var T=(d.trades||[]).slice().sort(function(x,y){return y.close_time-x.close_time});
  $('ntr').textContent='(all '+T.length+' in this version'+(d.closed_trades_version!=null && d.closed_trades_version>T.length?' · showing latest of '+d.closed_trades_version:'')+')';
  $('ver').innerHTML=V&&V.n?('<b>Version '+esc(V.n)+'</b> · '+esc(V.name)+' · started '+bkk(V.started_ms)+' Bangkok · start '+num(V.start_equity,2)+' USDT → now '+num(V.equity,2)+' ('+sgn(V.net_pnl,2)+', '+sgn(V.net_pnl_pct,2,'%')+')'+(V.start_equity?' · goal +100% = '+num(2*V.start_equity,0)+' USDT':'')+(V.note?'<div class="muted" style="font-size:12px">'+esc(V.note)+'</div>':'')):'<span class="muted">no version info</span>';
  var VS=d.versions||[],key=JSON.stringify(VS.map(function(v){return [v.n,v.trades,v.end_equity]}));
  if(key!==window.__vk){window.__vk=key;
    $('nvers').textContent='('+VS.length+')';
    var vh='<tr><th>Version</th><th>Name</th><th>Config</th><th>Started (Bangkok)</th><th>Ended</th><th>Start eq.</th><th>End eq.</th><th>Net PnL</th><th>Trades</th><th>Win rate</th><th>Max DD</th></tr>';
    VS.forEach(function(v){vh+='<tr><td>v'+esc(v.n)+'</td><td>'+esc(v.name)+'</td><td>'+esc(v.config_name)+'</td><td>'+bkk(v.started_ms)+'</td><td>'+(v.ended_ms?bkk(v.ended_ms):'–')+'</td><td>'+num(v.start_equity,2)+'</td><td>'+num(v.end_equity,2)+'</td><td>'+sgn(v.net_pnl,2)+'</td><td>'+esc(v.trades)+'</td><td>'+(v.win_rate_pct==null?'–':num(v.win_rate_pct,1)+'%')+'</td><td>'+(v.max_drawdown_pct==null?'–':num(v.max_drawdown_pct,2)+'%')+'</td></tr>'});
    if(!VS.length)vh+='<tr><td colspan="11" class="muted" style="text-align:left">No past versions.</td></tr>';
    $('vers').innerHTML=vh;
    var dh='';
    VS.forEach(function(v){var L=(v.trade_list||[]).slice().sort(function(x,y){return y.close_time-x.close_time});
      dh+='<details><summary>v'+esc(v.n)+' · '+esc(v.name)+' · '+L.length+' trades'+(v.note?' · '+esc(v.note):'')+'</summary><table><tr><th>Closed (Bangkok)</th><th>Symbol</th><th>Side</th><th>Entry</th><th>Exit</th><th>Net PnL</th><th>Fees</th><th>Held</th><th>Exit reason</th></tr>';
      L.forEach(function(t){dh+='<tr><td>'+bkk(t.close_time)+'</td><td>'+esc(t.symbol)+'</td><td>'+side(t.side)+'</td><td>'+px(t.entry)+'</td><td>'+px(t.exit)+'</td><td>'+sgn(t.net_pnl,3)+'</td><td>'+num(t.fees,3)+'</td><td>'+Math.round((t.close_time-t.open_time)/60000)+'m</td><td>'+why(t.reason)+'</td></tr>'});
      if(!L.length)dh+='<tr><td colspan="9" class="muted" style="text-align:left">No trades in this version.</td></tr>';
      dh+='</table></details>'});
    $('vtrades').innerHTML=dh;}
  h='<tr><th>Closed (Bangkok)</th><th>Symbol</th><th>Side</th><th>Entry</th><th>Exit</th><th>Net PnL</th><th>Fees</th><th>Held</th><th>Exit reason</th></tr>';
  T.forEach(function(t){h+='<tr><td>'+bkk(t.close_time)+'</td><td>'+esc(t.symbol)+'</td><td>'+side(t.side)+'</td><td>'+px(t.entry)+'</td><td>'+px(t.exit)+'</td><td>'+sgn(t.net_pnl,3)+'</td><td>'+num(t.fees,3)+'</td><td>'+Math.round((t.close_time-t.open_time)/60000)+'m</td><td>'+why(t.reason)+'</td></tr>'});
  if(!T.length)h+='<tr><td colspan="9" class="muted" style="text-align:left">No closed trades in this version yet.</td></tr>';
  $('tr').innerHTML=h;
  var C=(d.equity_curve||[]).filter(function(p){return typeof p.equity==='number'&&p.t});
  if(a&&typeof a.equity==='number')C=C.concat([{t:Date.now(),equity:a.equity}]);
  if(V.started_ms&&V.start_equity)C=[{t:V.started_ms,equity:V.start_equity}].concat(C);
  if(C.length>1){var lo=Infinity,hi=-Infinity;C.forEach(function(p){lo=Math.min(lo,p.equity);hi=Math.max(hi,p.equity)});if(hi-lo<1){hi+=0.5;lo-=0.5}
    var t0=C[0].t,t1=C[C.length-1].t||t0+1,col=(C[C.length-1].equity>=C[0].equity?'#34d399':'#f87171'),pts=C.map(function(p){return ((p.t-t0)/Math.max(1,t1-t0)*1000).toFixed(1)+','+(115-(p.equity-lo)/(hi-lo)*110).toFixed(1)}).join(' ');
    $('curve').innerHTML='<polyline fill="none" stroke="'+col+'" stroke-width="2" vector-effect="non-scaling-stroke" points="'+pts+'"/><text x="4" y="12" fill="#9ca3af" font-size="11">'+num(hi,2)+'</text><text x="4" y="116" fill="#9ca3af" font-size="11">'+num(lo,2)+'</text>';}
}
function tick(){
  if(document.hidden){setTimeout(tick,POLL);return}
  Promise.all([
    fetch('/api/grokdesk/desk/'+encodeURIComponent(ID),{cache:'no-store'}).then(function(r){if(!r.ok)return r.text().then(function(t){throw new Error('HTTP '+r.status+' '+t.slice(0,120))});return r.json()}),
    fetch('/api/grokdesk/desks',{cache:'no-store'}).then(function(r){return r.ok?r.json():null}).catch(function(){return null})
  ]).then(function(res){var d=res[0],all=res[1];$('err').textContent='';if(all&&all.desks)$('nav').innerHTML=navHtml(all.desks);render(d)}).catch(function(e){$('err').textContent='Could not load desk: '+e.message})
  .then(function(){setTimeout(tick,POLL)});
}
tick();
})();
</script></div></body></html>'''
open(os.path.join(H, 'all.html'), 'w').write(head.replace('TITLE', 'All paper desks') + all_body + poll_desks)
open(os.path.join(H, 'versions.html'), 'w').write(head.replace('TITLE', 'Desk versions') + ver_body + poll_desks)
open(os.path.join(H, 'desk.html'), 'w').write(head.replace('TITLE', 'Paper desk') + desk_body)
print('pages ok')
