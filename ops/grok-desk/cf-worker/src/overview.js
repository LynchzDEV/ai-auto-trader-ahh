(function(){
var G=GD;
function render(D){
  var L=D.desks||[],ok=L.filter(function(d){return !d.error&&d.account}),T={eq:0,st:0,re:0,un:0,op:0,cl:0,day:0};
  ok.forEach(function(d){var a=d.account;T.eq+=a.equity||0;T.st+=G.start(d);T.re+=a.realized_pnl||0;T.un+=a.unrealized_pnl||0;T.op+=a.open_positions||0;T.cl+=a.closed_trades||0;T.day+=a.day_pnl||0});
  var p=T.st?100*(T.eq/T.st-1):0,live=0;
  var h='<section class="hero"><div class="lbl">Total equity, '+ok.length+' desks</div><div class="big">'+G.nf(T.eq,2)+'</div>'
   +'<div class="sub">'+G.sg(T.eq-T.st,2)+' '+G.sg(p,2,'%')+' <span class="mut">vs '+G.nf(T.st,0)+' start</span></div>'+G.bar(p)
   +'<div class="cap"><span>'+G.nf(Math.max(0,p),1)+'% of the way to +100%</span><span>goal '+G.nf(2*T.st,0)+'</span></div>'
   +'<dl class="grid d4"><div><dt>Realized</dt><dd>'+G.sg(T.re,2)+'</dd></div><div><dt>Unrealized</dt><dd>'+G.sg(T.un,2)+'</dd></div><div><dt>Open positions</dt><dd>'+G.nf(T.op,0)+'</dd></div><div><dt>Closed trades</dt><dd>'+G.nf(T.cl,0)+'</dd></div></dl></section>';
  h+='<h2>Desks</h2>';
  L.forEach(function(d){
    if(d.error||!d.account){h+='<a class="desk" href="/grokdesk/'+encodeURIComponent(d.id)+'"><div class="l1"><span class="name"><span class="dot off"></span><span class="t">'+G.esc(G.short(d))+'</span></span></div><div class="l2"><span class="s">No data ('+G.esc(d.error||'empty')+')</span></div></a>';return}
    var a=d.account,s=G.state(d,D),pc=G.pct(d),dd=G.maxdd(d);if(s.live)live++;
    h+='<a class="desk" href="/grokdesk/'+encodeURIComponent(d.id)+'"><div class="l1"><span class="name">'+G.dot(s)+'<span class="t">'+G.esc(G.short(d))+'</span>'+(s.flag?'<span class="tag">'+s.flag+'</span>':'')+'</span><span class="eq">'+G.nf(a.equity,2)+'</span></div>'
     +'<div class="l2"><span class="s">'+G.esc(d.strategy||d.id)+'</span><span>'+G.sg(pc,2,'%')+'</span></div>'+G.bar(pc)
     +'<dl class="grid d6"><div><dt>Realized</dt><dd>'+G.sg(a.realized_pnl,2)+'</dd></div><div><dt>Unrealized</dt><dd>'+G.sg(a.unrealized_pnl,2)+'</dd></div><div><dt>Max drawdown</dt><dd>'+G.nf(dd,1)+'%</dd></div>'
     +'<div><dt>Open</dt><dd>'+G.nf(a.open_positions,0)+'</dd></div><div><dt>Closed</dt><dd>'+G.nf(a.closed_trades,0)+'</dd></div><div><dt>Today</dt><dd>'+G.sg(a.day_pnl,2)+'</dd></div></dl></a>';
  });
  G.mount(h);
}
G.run(render,'');
})();
