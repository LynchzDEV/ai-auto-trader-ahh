(function(){
var G=GD;
function render(D){
  var h='<h2 style="margin-top:30px">Versions</h2><div class="sm mut">Each reset to 1,000 USDT or redeploy starts a new numbered version. Past versions keep their trades.</div>';
  (D.desks||[]).forEach(function(d){
    var V=d.version||{},VS=d.versions||[];
    h+='<section class="vsec" id="'+G.esc(d.id)+'"><div class="title"><span class="name">'+G.dot(G.state(d,D))+'<a href="/grokdesk/'+encodeURIComponent(d.id)+'" class="t">'+G.esc(G.short(d))+'</a></span></div>';
    if(d.error){h+='<div class="empty">No data ('+G.esc(d.error)+').</div></section>';return}
    h+='<ul class="rows"><li class="row"><span class="a">v'+G.esc(V.n)+' <span class="mut sm">current &middot; '+G.esc(V.name||d.strategy||'')+'</span></span><span class="r">'+G.nf(V.equity,2)+' <span class="sm">'+G.sg(V.net_pnl_pct,2,'%')+'</span></span>'
     +'<span class="b">since '+G.when(V.started_ms)+' &middot; start '+G.nf(V.start_equity,0)+' &middot; '+G.nf(V.trades,0)+(V.trades===1?' trade':' trades')+' &middot; max drawdown '+G.nf(V.max_drawdown_pct,1)+'%'+(V.note?' &middot; '+G.esc(V.note):'')+'</span></li></ul>';
    VS.forEach(function(p){
      var T=(p.trade_list||[]).slice().sort(function(x,y){return (y.close_time||0)-(x.close_time||0)}),np=G.isn(p.net_pnl)?p.net_pnl:(G.isn(p.end_equity)&&G.isn(p.start_equity)?p.end_equity-p.start_equity:null);
      h+='<details data-k="'+G.esc(d.id)+'-'+G.esc(p.n)+'"><summary><span>v'+G.esc(p.n)+' <span class="mut sm">'+G.esc(p.name||'')+'</span></span><span>'+G.nf(p.end_equity,2)+' <span class="sm">'+G.sg(np,2)+'</span></span></summary>'
       +'<div class="sm mut" style="padding-bottom:10px">'+G.when(p.started_ms)+' to '+(p.ended_ms?G.when(p.ended_ms):'-')+' &middot; '+G.nf(p.trades,0)+(p.trades===1?' trade':' trades')+(G.isn(p.win_rate_pct)?' &middot; win rate '+G.nf(p.win_rate_pct,0)+'%':'')+(p.note?' &middot; '+G.esc(p.note):'')+'</div>'
       +(T.length?'<ul class="rows">'+T.map(G.trade).join('')+'</ul>':'<div class="empty" style="border:0;padding-top:0">No trades kept for this version.</div>')+'</details>';
    });
    if(!VS.length)h+='<div class="empty">No past versions.</div>';
    h+='</section>';
  });
  G.mount(h);
  if(location.hash&&!window.__scrolled){window.__scrolled=1;var e=document.getElementById(decodeURIComponent(location.hash.slice(1)));if(e)e.scrollIntoView()}
}
G.run(render,'');
})();
