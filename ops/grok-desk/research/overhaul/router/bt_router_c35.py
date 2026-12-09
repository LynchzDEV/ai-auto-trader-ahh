# COST 0.35% round trip variant of bt_router.py. BACKTEST only, not live.
# Signal router walk-forward backtest on live-c's 5m native legs (W5_strict, W5_wick). History = family set (wick>=2, vol>=5x, top-40)
# outcomes closed before each signal. Thresholds picked on IN-SAMPLE only (Apr-Jun), applied OOS (Jul-Dec 7), plus monthly
# expanding-window walk-forward. Portfolio = p53lib.replay (live sizing, 153.6 cap, one position per coin, 0.24% cost). BACKTEST only, not live.
import sys, pickle, itertools, numpy as np, pandas as pd
sys.path.insert(0,'/home/box/ahh-ops/grok-desk/router')
import router_core as rc
exec(open('/home/box/ahh-ops/grok-desk/research/overhaul/pass53/p53lib.py').read())
F=pickle.load(open('sig5m_family.pkl','rb')); COST=0.0035; F['R']=(F.g-COST)/F.sl
H=rc.History()
for t,s,d,w,v,a,b7,c24,hr,R in zip(F.Te,F.sym,F.d,F.wick,F.vr,F.atrp,F.btc7,F.chg24,F.hour,F.R):
    H.add(int(t),rc.buckets(dict(side='long' if d==1 else 'short',wick=w,vr=v,atrp=a,btc7=b7,chg24=c24,hour=hr)),float(R))
L=F[F.leg!='family'].copy().reset_index(drop=True)
L['w']=np.where(L.leg=='W5_strict',1.125,0.5625)*np.where((L.d==1)&~(L.btc7>0),0.5,1.0)
L['fund']=0.0; L['leg_']=L.leg; L['leg']='hf'
SIG=[dict(side='long' if d==1 else 'short',wick=w,vr=v,atrp=a,btc7=b7,chg24=c24,hour=hr) for d,w,v,a,b7,c24,hr in zip(L.d,L.wick,L.vr,L.atrp,L.btc7,L.chg24,L.hour)]
GRID=[dict(levels=lv,n_min=n,win_skip=ws,r_skip=rs,window_days=wd) for lv,n,ws,rs,wd in itertools.product(('fine','coarse'),(20,30,50),(0.30,0.35,0.40),(-0.30,-0.15,0.0),(None,60,30))]
def decisions(p):
    return [rc.decide(H,s,int(t),p) for s,t in zip(SIG,L.Ts)]
DEC_CACHE={}
def kept(i):
    if i not in DEC_CACHE: DEC_CACHE[i]=np.array([d['verdict']=='TAKE' for d in decisions(GRID[i])])
    return DEC_CACHE[i]
def run(mask,a,e): return replay(L[mask],a,e)
END=int(L.Ts.max())+1
P_IS=(MON[0],MON[3]); P_OOS=(MON[3],END)
allm=np.ones(len(L),bool)
b_is=run(allm,*P_IS); b_oos=run(allm,*P_OOS)
sc=lambda r: -9 if r['kill'] else r['ret']/max(r['mdd'],0.05)
print(f"signals: live legs {len(L)} (IS {int(((L.Ts>=P_IS[0])&(L.Ts<P_IS[1])).sum())}, OOS {int((L.Ts>=P_OOS[0]).sum())}), history family {len(F)}")
print(f"BASELINE no filter: IS {b_is['ret']:+.1%} dd {b_is['mdd']:.0%} n {b_is['n']} | OOS {b_oos['ret']:+.1%} dd {b_oos['mdd']:.0%} n {b_oos['n']}")
res=[]
for i,p in enumerate(GRID):
    m=kept(i); ri=run(m,*P_IS); ro=run(m,*P_OOS)
    res.append(dict(i=i,IS=ri['ret'],ISdd=ri['mdd'],ISsc=sc(ri),OOS=ro['ret'],OOSdd=ro['mdd'],OOSsc=sc(ro),skipIS=int((~m&(L.Ts<P_IS[1]).values).sum()),skipOOS=int((~m&(L.Ts>=P_OOS[0]).values).sum())))
R=pd.DataFrame(res)
for metric in ('ISsc','IS'):
    best=R.sort_values(metric,ascending=False).iloc[0]; p=GRID[int(best.i)]
    print(f"IS-pick by {metric}: {p} -> IS {best.IS:+.1%} dd {best.ISdd:.0%} skipped {best.skipIS} | OOS {best.OOS:+.1%} dd {best.OOSdd:.0%} skipped {best.skipOOS}")
print(f"grid OOS distribution (all {len(GRID)} combos, NOT a pick): median {R.OOS.median():+.1%}, share beating baseline {(R.OOS>b_oos['ret']).mean():.0%}, best {R.OOS.max():+.1%}, worst {R.OOS.min():+.1%}")
# monthly expanding walk-forward: pick on [Apr, month q) by IS score, apply to month q
ch=[];cb=[];picks=[]
mons=MON[3:8]+[END]
for q in range(len(mons)-1):
    a,e=mons[q],mons[q+1]
    best=max(range(len(GRID)),key=lambda i: sc(run(kept(i),MON[0],a)))
    picks.append(best); ch.append(run(kept(best),a,e)['ret']); cb.append(run(allm,a,e)['ret'])
comp=lambda v: float(np.prod([1+x for x in v])-1)
print("WF monthly picks:",[ (GRID[i]['levels'],GRID[i]['n_min'],GRID[i]['win_skip'],GRID[i]['r_skip'],GRID[i]['window_days']) for i in picks])
print("WF monthly filter:",' '.join(f'{x:+.1%}' for x in ch),f"chained {comp(ch):+.1%} | baseline:",' '.join(f'{x:+.1%}' for x in cb),f"chained {comp(cb):+.1%}")
# list-level R of skipped vs kept OOS for the IS pick
p=GRID[int(R.sort_values('ISsc',ascending=False).iloc[0].i)]; D=decisions(p); m=np.array([d['verdict']=='TAKE' for d in D]); oo=(L.Ts>=P_OOS[0]).values
print(f"IS-pick OOS list level: kept n {int((m&oo).sum())} avgR {L.R[m&oo].mean():+.3f} | skipped n {int((~m&oo).sum())} avgR {L.R[~m&oo].mean() if (~m&oo).any() else float('nan'):+.3f} win {(L.R[~m&oo]>0).mean() if (~m&oo).any() else float('nan'):.0%}")
print("sharp share (OOS):",f"{np.mean([d['mode']=='sharp' for d,o in zip(D,oo) if o]):.0%}")
pickle.dump(dict(R=R,GRID=GRID,base=(b_is,b_oos),wf=(picks,ch,cb)),open('bt_router_res_c35.pkl','wb'))
