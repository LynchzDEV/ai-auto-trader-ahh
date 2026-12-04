(function(){
'use strict';
var G=window.GD={},POLL=30000,last=null,onData=null,pushedAt=0;
G.$=function(id){return document.getElementById(id)};
G.esc=function(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return{'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})};
G.isn=function(x){return typeof x==='number'&&isFinite(x)};
G.nf=function(x,d){if(!G.isn(x))return '-';return x.toLocaleString('en-US',{minimumFractionDigits:d,maximumFractionDigits:d})};
G.sg=function(x,d,suf){if(!G.isn(x))return '<span class="mut">-</span>';var r=Number(x.toFixed(d)),c=r>0?'pos':r<0?'neg':'mut';return '<span class="'+c+'">'+(r>0?'+':'')+G.nf(r,d)+(suf||'')+'</span>'};
G.px=function(x){if(!G.isn(x))return '-';var a=Math.abs(x);if(a>=1000)return G.nf(x,2);if(a>=1)return G.nf(x,4);if(a===0)return '0';return Number(x.toPrecision(4)).toLocaleString('en-US',{maximumFractionDigits:10})};
G.ago=function(ms){if(!G.isn(ms))return '-';var s=Math.max(0,Math.round(ms/1000));if(s<90)return s+'s';var m=Math.round(s/60);if(m<90)return m+'m';var h=Math.round(m/60);if(h<48)return h+'h';return Math.round(h/24)+'d'};
G.dur=function(mins){if(!G.isn(mins))return '-';if(mins<90)return Math.round(mins)+'m';if(mins<2880)return (mins/60).toFixed(1)+'h';return (mins/1440).toFixed(1)+'d'};
G.when=function(ms){if(!G.isn(ms)||!ms)return '-';return new Date(ms).toLocaleString('en-GB',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit',hour12:false})};
G.start=function(d){var s=d.version&&d.version.start_equity,a=d.account||{};return G.isn(a.initial_equity)&&a.initial_equity>0?a.initial_equity:(G.isn(s)&&s>0?s:1000)};
G.pct=function(d){var a=d.account||{},s=G.start(d);return G.isn(a.equity)?100*(a.equity/s-1):null};
G.maxdd=function(d){var v=d.version||{},a=d.account||{},x=[v.max_drawdown_pct,a.drawdown_pct].filter(G.isn);return x.length?Math.max.apply(null,x):null};
G.short=function(d){return String((d&&(d.label||d.id))||'').replace(/\s*\(.*\)\s*$/,'')};
G.bar=function(p){var w=G.isn(p)?Math.max(0,Math.min(100,p)):0;return '<div class="bar"><i style="width:'+w.toFixed(1)+'%"></i></div>'};
G.state=function(d,D){
  if(d.error)return{live:false,txt:'no data'};
  var now=Date.now(),push=Date.parse(D.pushed_at||'')||0,gen=Date.parse(d.generated_at||'')||push,st=d.status||{},age=now-Math.max(push,gen)/1,
      cm=G.isn(st.cycle_minutes)?st.cycle_minutes:15,cyc=G.isn(st.last_cycle_age_sec)?st.last_cycle_age_sec*1000+(now-gen):0,
      killed=st.killed||(d.account||{}).killed,halted=st.halted;
  var why=killed?'killed':halted?'halted':st.desk_stale?'desk stale':age>15*60e3?'no recent push':cyc>Math.max(3*cm,15)*60e3?'no recent cycle':'';
  return{live:!why,txt:why||'live',age:age,cyc:cyc,flag:killed?'killed':halted?'halted':''};
};
G.dot=function(s){return '<span class="dot'+(s.live?'':' off')+'" title="'+G.esc(s.live?'live, updated '+G.ago(s.age)+' ago':s.txt)+'"></span>'};
G.mount=function(html){var app=G.$('app'),open={};Array.prototype.forEach.call(app.querySelectorAll('details[open]'),function(e){open[e.getAttribute('data-k')]=1});
  app.innerHTML=html;Array.prototype.forEach.call(app.querySelectorAll('details'),function(e){if(open[e.getAttribute('data-k')])e.open=true})};
G.nav=function(D,ID){
  var p=location.pathname.replace(/\/+$/,''),h='<a href="/grokdesk/all"'+(p==='/grokdesk/all'?' class="on"':'')+'>Overview</a>';
  ((D&&D.desks)||[]).forEach(function(d){h+='<a href="/grokdesk/'+encodeURIComponent(d.id)+'"'+(ID===d.id?' class="on"':'')+'>'+G.esc(G.short(d))+'</a>'});
  h+='<a href="/grokdesk/versions"'+(p==='/grokdesk/versions'?' class="on"':'')+'>Versions</a>';
  G.$('nav').innerHTML=h;var on=G.$('nav').querySelector('.on');if(on&&on.scrollIntoView&&!G._sc){G._sc=1;try{on.scrollIntoView({inline:'center',block:'nearest'})}catch(e){}}
};
G.foot=function(){var f=G.$('foot');if(!f)return;f.textContent='Paper trading only, read-only. '+(pushedAt?'Snapshot '+G.ago(Date.now()-pushedAt)+' old. ':'')+'Refreshes every 30s.'};
G.run=function(render,ID){
  onData=render;
  function load(){
    if(document.hidden)return;
    fetch('/api/grokdesk/desks',{cache:'no-store'}).then(function(r){if(!r.ok)throw new Error('HTTP '+r.status);return r.json()}).then(function(D){
      last=D;pushedAt=Date.parse(D.pushed_at||'')||0;G.$('err').textContent='';G.nav(D,ID);onData(D);G.foot();
    }).catch(function(e){G.$('err').textContent='Could not load the snapshot ('+e.message+'). Showing the last data, if any.'});
  }
  load();setInterval(load,POLL);setInterval(G.foot,10000);
  document.addEventListener('visibilitychange',function(){if(!document.hidden)load()});
  G.reload=function(){if(last)onData(last)};
};
G.trade=function(t){var held=G.isn(t.close_time)&&G.isn(t.open_time)?(t.close_time-t.open_time)/60000:null;
  return '<li class="row"><span class="a">'+G.esc(t.symbol)+' <span class="mut sm">'+G.esc(t.side)+'</span></span><span class="r">'+G.sg(t.net_pnl,2)+'</span>'
  +'<span class="b">'+G.px(t.entry)+' to '+G.px(t.exit)+' &middot; '+G.esc(String(t.reason||'').replace(/_/g,' '))+' &middot; held '+G.dur(held)+' &middot; '+G.when(t.close_time)+'</span></li>'};
})();
