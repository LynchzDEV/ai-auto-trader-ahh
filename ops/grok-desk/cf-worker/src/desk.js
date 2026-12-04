(function(){
var G=GD,m=location.pathname.replace(/\/+$/,'').match(/\/grokdesk(?:\/([A-Za-z0-9_-]+))?$/),ID=(m&&m[1])||'main',SHOW=15,all=false,curve=null;
function curvePts(d,D){
  var V=d.version||{},a=d.account||{},C=(d.equity_curve||[]).filter(function(p){return G.isn(p.equity)&&G.isn(p.t)}),gen=Date.parse(d.generated_at||D.pushed_at||'')||Date.now();
  if(V.started_ms&&G.isn(V.start_equity)&&(!C.length||C[0].t>V.started_ms))C=[{t:V.started_ms,equity:V.start_equity}].concat(C);
  if(G.isn(a.equity)&&(!C.length||C[C.length-1].t<gen))C=C.concat([{t:gen,equity:a.equity}]);
  return C;
}
function chart(C,base){
  if(C.length<2)return '<div class="empty">Not enough history for a curve yet.</div>';
  var lo=base,hi=base;C.forEach(function(p){lo=Math.min(lo,p.equity);hi=Math.max(hi,p.equity)});
  var pad=Math.max((hi-lo)*0.08,base*0.002);lo-=pad;hi+=pad;
  var t0=C[0].t,t1=C[C.length-1].t,W=600,H=160,X=function(t){return (t-t0)/Math.max(1,t1-t0)*W},Y=function(v){return H-(v-lo)/(hi-lo)*H};
  var pts=C.map(function(p){return X(p.t).toFixed(1)+','+Y(p.equity).toFixed(1)}).join(' ');
  var yb=Y(base).toFixed(1);
  return '<div class="chart" id="chart"><svg viewBox="0 0 '+W+' '+H+'" preserveAspectRatio="none" aria-label="Equity curve">'
   +'<line x1="0" x2="'+W+'" y1="'+yb+'" y2="'+yb+'" stroke="var(--line)" stroke-dasharray="3 4" vector-effect="non-scaling-stroke"/>'
   +'<polyline fill="none" stroke="var(--acc)" stroke-width="1.6" stroke-linejoin="round" vector-effect="non-scaling-stroke" points="'+pts+'"/></svg>'
   +'<span class="y" style="top:0">'+G.nf(hi,0)+'</span><span class="y" style="bottom:0">'+G.nf(lo,0)+'</span><span class="cur" id="cur"></span><span class="pt" id="pt"></span></div>'
   +'<div class="axis"><span id="ax1">'+G.when(t0)+'</span><span id="ax2">'+G.when(t1)+'</span></div>';
}
function hook(C,base){
  var el=G.$('chart');if(!el)return;
  var lo=base,hi=base;C.forEach(function(p){lo=Math.min(lo,p.equity);hi=Math.max(hi,p.equity)});var pad=Math.max((hi-lo)*0.08,base*0.002);lo-=pad;hi+=pad;
  var t0=C[0].t,t1=C[C.length-1].t,a1=G.$('ax1').textContent,a2=G.$('ax2').textContent;
  function mv(e){
    var r=el.getBoundingClientRect(),f=Math.max(0,Math.min(1,(e.clientX-r.left)/r.width)),t=t0+f*(t1-t0),b=0;
    for(var i=0;i<C.length;i++){if(Math.abs(C[i].t-t)<Math.abs(C[b].t-t))b=i}
    var p=C[b],x=(p.t-t0)/Math.max(1,t1-t0)*r.width,y=(1-(p.equity-lo)/(hi-lo))*r.height;
    G.$('cur').style.cssText='display:block;left:'+x+'px';G.$('pt').style.cssText='display:block;left:'+x+'px;top:'+y+'px';
    G.$('ax1').innerHTML=G.when(p.t);G.$('ax2').innerHTML=G.nf(p.equity,2)+' ('+G.sg(100*(p.equity/base-1),2,'%')+')';
  }
  function out(){G.$('cur').style.display='none';G.$('pt').style.display='none';G.$('ax1').textContent=a1;G.$('ax2').textContent=a2}
  el.addEventListener('pointermove',mv);el.addEventListener('pointerdown',mv);el.addEventListener('pointerleave',out);el.addEventListener('pointerup',function(e){if(e.pointerType==='touch')setTimeout(out,1800)});
}
function pos(p){
  var held=G.isn(p.held_mins)?p.held_mins:(G.isn(p.open_time)?(Date.now()-p.open_time)/60000:null);
  return '<li class="row"><span class="a">'+G.esc(p.symbol)+' <span class="mut sm">'+G.esc(p.side)+(G.isn(p.leverage)?' '+p.leverage+'x':'')+'</span></span><span class="r">'+G.sg(p.unrealized_pnl,2)+' <span class="sm">'+G.sg(p.roe_pct,1,'%')+'</span></span>'
   +'<span class="b">'+G.px(p.entry)+' to '+G.px(p.mark)+' &middot; stop '+G.px(p.stop)+' &middot; target '+G.px(p.take)+' &middot; notional '+G.nf(p.notional,0)+' &middot; held '+G.dur(held)+'</span>'
   +(p.reason?'<span class="b">'+G.esc(String(p.reason).length>90?String(p.reason).slice(0,88)+'...':p.reason)+'</span>':'')+'</li>';
}
function render(D){
  var d=(D.desks||[]).filter(function(x){return x.id===ID})[0];
  if(!d){G.mount('<div class="title">Desk not found</div><div class="err">There is no desk called '+G.esc(ID)+' in the latest snapshot. <a href="/grokdesk/all" style="text-decoration:underline">Back to overview</a>.</div>');document.title='Desk not found';return}
  document.title=G.short(d)+' - Paper desks';
  if(d.error||!d.account){G.mount('<div class="title"><span class="dot off"></span>'+G.esc(G.short(d))+'</div><div class="err">No data for this desk ('+G.esc(d.error||'empty')+').</div>');return}
  var a=d.account,V=d.version||{},st=d.status||{},s=G.state(d,D),pc=G.pct(d),s0=G.start(d),dd=G.maxdd(d),P=(d.positions||[]).slice().sort(function(x,y){return (y.open_time||0)-(x.open_time||0)}),
      T=(d.trades||[]).slice().sort(function(x,y){return (y.close_time||0)-(x.close_time||0)}),shown=all?T:T.slice(0,SHOW),legs=d.legs||[],nTr=G.isn(d.closed_trades_version)?d.closed_trades_version:T.length;
  var C=curvePts(d,D),h='<div class="title">'+G.dot(s)+'<span>'+G.esc(G.short(d))+'</span>'+(s.flag?'<span class="tag">'+s.flag+'</span>':'')+'</div>'
   +'<div class="sm mut" style="padding-left:17px">'+G.esc(d.strategy||'')+(s.live?'':' &middot; '+G.esc(s.txt))+'</div>'
   +'<section class="hero" style="padding-top:20px"><div class="big">'+G.nf(a.equity,2)+'</div><div class="sub">'+G.sg((a.equity||0)-s0,2)+' '+G.sg(pc,2,'%')+' <span class="mut">vs '+G.nf(s0,0)+' start</span></div>'+G.bar(pc)
   +'<div class="cap"><span>'+G.nf(Math.max(0,pc||0),1)+'% of the way to +100%</span><span>goal '+G.nf(2*s0,0)+'</span></div>'
   +'<dl class="grid d4"><div><dt>Realized</dt><dd>'+G.sg(a.realized_pnl,2)+'</dd></div><div><dt>Unrealized</dt><dd>'+G.sg(a.unrealized_pnl,2)+'</dd></div><div><dt>Today</dt><dd>'+G.sg(a.day_pnl,2)+'</dd></div><div><dt>Fees paid</dt><dd>'+G.nf(a.fees_paid,2)+'</dd></div>'
   +'<div><dt>Open</dt><dd>'+G.nf(a.open_positions,0)+'</dd></div><div><dt>Closed</dt><dd>'+G.nf(a.closed_trades,0)+'</dd></div><div><dt>Win rate</dt><dd>'+(a.closed_trades?G.nf(G.isn(V.win_rate_pct)?V.win_rate_pct:a.win_rate_pct,0)+'%':'-')+'</dd></div><div><dt>Max drawdown</dt><dd>'+G.nf(dd,1)+'%</dd></div></dl></section>'
   +'<h2>Equity</h2>'+chart(C,s0)
   +'<h2>Open positions &middot; '+P.length+'</h2>'+(P.length?'<ul class="rows">'+P.map(pos).join('')+'</ul>':'<div class="empty">No open positions.</div>')
   +'<h2>Recent closed trades &middot; '+nTr+'</h2>'+(shown.length?'<ul class="rows">'+shown.map(G.trade).join('')+'</ul>':'<div class="empty">No closed trades in this version yet.</div>')
   +(T.length>SHOW?'<button class="btn" data-act="more">'+(all?'Show fewer':'Show all '+T.length)+'</button>':'');
  var cm=G.isn(st.cycle_minutes)?'every '+st.cycle_minutes+' min':'-',lc=Date.parse(st.last_cycle||'');
  h+='<h2>Config</h2><dl class="kv"><dt>Desk</dt><dd>'+G.esc(d.label||d.id)+'</dd><dt>Strategy</dt><dd>'+G.esc(d.strategy||'-')+'</dd>'+(legs.length?'<dt>Legs</dt><dd>'+legs.map(G.esc).join('<br>')+'</dd>':'')
   +'<dt>Version</dt><dd>'+(V.n?'v'+G.esc(V.n)+' &middot; since '+G.when(V.started_ms)+(V.note?'<div class="mut sm">'+G.esc(V.note)+'</div>':''):'-')+'</dd>'
   +'<dt>Cycle</dt><dd>'+cm+(lc?' &middot; last '+G.ago(Date.now()-lc)+' ago':'')+'</dd>'
   +(G.isn(a.ledger_equity)&&Math.abs(a.ledger_equity-a.equity)>0.005?'<dt>Ledger</dt><dd>'+G.nf(a.ledger_equity,2)+' at the last cycle (status.sh). Figures above use live marks.</dd>':'')
   +'<dt>Snapshot</dt><dd>'+(s.age!=null?G.ago(s.age)+' old':'-')+' &middot; '+G.esc(s.txt)+'</dd></dl>'
   +'<div class="sm" style="margin-top:22px"><a class="mut" href="/grokdesk/versions#'+encodeURIComponent(d.id)+'" style="text-decoration:underline">Past versions</a></div>';
  G.mount(h);hook(C,s0);
}
G.$('app').addEventListener('click',function(e){var b=e.target.closest&&e.target.closest('[data-act="more"]');if(b){all=!all;G.reload()}});
G.run(render,ID);
})();
