# AT-28 (pass 6, PAPER research only, backtest not live): desk4 Cascade Fade (current = AT-26 8h loss cooldown),
# idea = size by majors' OI 24h change (10 majors, data.binance.vision metrics; AT-19 stable spread both halves).
# Thresholds: walk-forward = terciles/median of the HOURLY feature from Apr 2 to each month start (no look-ahead).
import sys,os,heapq,numpy as np,pandas as pd
sys.path.insert(0,'/home/box/ahh-ops/grok-desk/research/overhaul/at26'); 
exec(open('/home/box/ahh-ops/grok-desk/research/overhaul/at26/cool.py').read().split("report('current'")[0])
F=pd.read_pickle('/workspace/at19/feat.pkl'); HR=3600000
FT=F.ts.values.astype(np.int64); FV=F.oi_maj_chg24.values.astype(float)
def feat_at(Ts):
    k=np.searchsorted(FT,(Ts//HR)*HR,side='right')-1
    return FV[k] if k>=0 else np.nan
MON8=[int(x) for x in MON]
def thr(end,start=MON8[0]):
    m=(FT>=start)&(FT<end)&np.isfinite(FV); v=FV[m]; return np.quantile(v,[1/3,0.5,2/3])
def weights(tr,mode,static=None):
    w=[]
    for t in tr:
        Ts=t[0]
        if static is not None: q=static
        else:
            ms=max([x for x in MON8 if x<=Ts] or [MON8[0]]); q=thr(max(ms,MON8[1]))  # Apr trades use Apr-only thr (IS)
        f=feat_at(Ts)
        if not np.isfinite(f): w.append(1.0); continue
        if mode=='base': w.append(1.0)
        elif mode=='t3': w.append(1.5 if f>=q[2] else (0.5 if f<q[0] else 1.0))
        elif mode=='m2': w.append(1.5 if f>=q[1] else 0.5)
        elif mode=='off0': w.append(0.0 if f<q[0] else 1.0)
    return np.array(w)
def portw(tr,w,risk,start,end,maxpos=6,lev=20,mm=0.25,dl=0.2,kill=0.6,target=2.0):
    eq=1000.0;peak=eq;mdd=0;op=[];syms=set();used=0;day=None;ds=eq;halt=False;killed=None;hit=None;n=0
    def cu(Tt):
        nonlocal eq,peak,mdd,used,n,halt,killed,hit
        while op and op[0][0]<=Tt:
            Te,s,p,mg=heapq.heappop(op); eq+=p;used-=mg;syms.discard(s);n+=1
            peak=max(peak,eq);mdd=max(mdd,1-eq/peak)
            if hit is None and eq>=1000*target: hit=Te
            if eq<=ds*(1-dl): halt=True
            if killed is None and eq<=peak*(1-kill): killed=Te
    for (Ts,Te,s,d,r,sl,fund,tf,leg,vr),wi in zip(tr,w):
        if Ts<start: continue
        if Ts>=end: break
        cu(Ts)
        if killed: break
        dd_=Ts//86400000
        if dd_!=day: day=dd_;ds=eq;halt=False
        if halt or len(op)>=maxpos or s in syms or wi<=0: continue
        notional=min(eq*risk*wi/sl,eq*mm*lev); mg=notional/lev
        if used+mg>eq: continue
        heapq.heappush(op,(Te,s,notional*(r-COST-fund),mg));syms.add(s);used+=mg
    cu(1<<62)
    D=lambda t:(t-start)/86400000 if t else None
    return dict(ret=eq/1000-1,mdd=mdd,n=n,d2x=D(hit),kill=D(killed))
def bootw(tr,w,a,bnd):
    d=df_(tr); d['w']=w; d=d[d.w>0].reset_index(drop=True)
    D=S15.Data(d,a,bnd); seq=S15.make_seq(D.nd,3000,180,1,seed=7)
    return S15.evaluate(D,seq,S15.params(RISK,6,cap=5.0,lev=20.0,dl=0.2,kill=0.6))
def rollw(tr,w,a,bnd,step=3,Hd=120):
    res=[];s=a
    while s+30*86400000<=bnd:
        res.append(portw(tr,w,RISK,s,min(s+Hd*86400000,bnd))); s+=step*86400000
    hits=[r['d2x'] for r in res if r['d2x'] is not None]; kills=sum(1 for r in res if r['kill'] is not None and (r['d2x'] is None or r['kill']<r['d2x']))
    return len(res),len(hits),(float(np.median(hits)) if hits else None),kills,float(np.median([r['ret'] for r in res]))
def Rw(tr,w,a,b):
    x=[(t[4]-COST-t[6])/t[5]*wi for t,wi in zip(tr,w) if a<=t[0]<b and wi>0]; return len(x),(np.mean(x) if x else np.nan)
tr=trades_cd(8)
print('trades',len(tr),'feature coverage',np.mean([np.isfinite(feat_at(t[0])) for t in tr]))
print('MON',[pd.Timestamp(x,unit='ms').strftime('%m-%d') for x in MON8])
qs=thr(MON8[3]); print('Apr-Jun hourly thr t1/med/t2',np.round(qs,4),' Apr-Nov',np.round(thr(MON8[-1]),4))
f=lambda d:'--' if d is None else '%.0f'%d
res={}
for mode in ('base','t3','m2','off0'):
    wS=weights(tr,mode,static=qs)   # IS-fitted thresholds (in-sample check)
    wW=weights(tr,mode)             # expanding walk-forward thresholds
    nI,RI=Rw(tr,wS,*IS); pI=portw(tr,wS,RISK,*IS); bI=bootw(tr,wS,*S15.IS)
    nO,RO=Rw(tr,wW,*OOS); pO=portw(tr,wW,RISK,*OOS); bO=bootw(tr,wW,*S15.OOS); ro=rollw(tr,wW,*OOS)
    fold=[]
    for i in range(1,len(MON8)-1):
        p=portw(tr,wW,RISK,MON8[i],MON8[i+1]); fold.append((Rw(tr,wW,MON8[i],MON8[i+1])[1],p['ret']))
    res[mode]=fold
    print(f"{mode:5s} | IS n{nI} R{RI:+.3f} ret{100*pI['ret']:+.0f}% dd{100*pI['mdd']:.0f}% P2x{100*bI['phit']:.0f}% | OOS(WF thr) n{nO} R{RO:+.3f} ret{100*pO['ret']:+.0f}% dd{100*pO['mdd']:.0f}% kill {f(pO['kill'])} | boot OOS P2x {100*bO['phit']:.0f}% med2x {f(bO['medhit'] if bO['phit']>0 else None)}d pkill {100*bO['pblow']:.0f}% | roll 2x {ro[1]}/{ro[0]} med {f(ro[2])} kill {ro[3]} medret {100*ro[4]:+.0f}%",flush=True)
    print('   folds May..Nov R/ret:',' '.join(f"{r:+.3f}/{100*x:+.0f}%" for r,x in fold),flush=True)
for mode in ('t3','m2','off0'):
    wins=sum(1 for a,b in zip(res[mode],res['base']) if a[1]>b[1] and a[0]>b[0]); print(mode,'folds beaten (ret and R)',wins,'/',len(res['base']))
