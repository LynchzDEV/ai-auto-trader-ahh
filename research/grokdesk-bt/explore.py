import itertools, sys, time, numpy as np
from engine import *; import fams
fam=sys.argv[1]
grids={
 "breakout":[dict(N=N,v=v,trend=tr,oi=oi,side=sd) for N in (16,48,96) for v in (2,4) for tr in (0,1) for oi in (None,0.03) for sd in ("both","long","short")],
 "wickmr":[dict(w=w,v=v,r=r,side=sd) for w in (1.0,1.5,2.5) for v in (2,4) for r in (10,20) for sd in ("both","long","short")],
 "pullback":[dict(s=s,tol=tol,side=sd) for s in (0.003,0.01) for tol in (0.0,0.003) for sd in ("both","long","short")],
 "squeeze":[dict(N=N,f=f,v=v,oi=oi) for N in (16,48) for f in (0.0003,0.001) for v in (1.5,3) for oi in (None,0.05)],
 "pumpfade":[dict(P=P,side=sd) for P in (0.3,0.5,0.8) for sd in ("both","short","long")],
}[fam]
exits=[dict(ksl=k,rr=rr,ta=ta,td=td,hold=hb) for k in (1.5,3) for rr in (2,4,0) for (ta,td) in ((0,0),(1,0.7),(2,1)) for hb in (48,288) if not (rr==0 and ta==0)]
data(); rows=[]
for sp in grids:
    sg=signals(getattr(fams,fam),sp)
    if len(sg)<30: continue
    for ex in exits:
        tr=trades(sg,ex)
        r=portfolio(tr,risk=0.02)
        g=np.array([x[4] for x in tr]); net=g-0.0024-np.array([x[6] for x in tr])
        rows.append((r["ret"],r["mdd"],r["n"],r["win"],len(tr),net.mean()/np.array([x[5] for x in tr]).mean(),sp,ex))
rows.sort(key=lambda x:-x[0])
print(fam,"combos",len(rows))
for x in rows[:12]: print(f"ret {x[0]*100:8.1f}% mdd {x[1]*100:5.1f}% n {x[2]:4d} win {x[3]*100:4.1f}% sigtr {x[4]:5d} R/trade {x[5]:+.3f}",x[6],x[7])
import pickle; pickle.dump(rows,open(f"res_explore_{fam}.pkl","wb"))
