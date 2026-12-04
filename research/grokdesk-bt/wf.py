"""Walk-forward grid: for each (signal params, exit params) compute portfolio metrics on every
train window (3 months) and every test month. Selection happens in wf_select.py."""
import sys, time, pickle, numpy as np, datetime as dt
from engine import *; import fams
fam=sys.argv[1]; side_filter=sys.argv[2] if len(sys.argv)>2 else None
def ms(y,m): return int(dt.datetime(y,m,1,tzinfo=dt.timezone.utc).timestamp()*1000)
MON=[ms(2026,m) for m in range(4,13)]  # Apr..Dec boundaries
TRAIN=[(MON[i],MON[i+3]) for i in range(5)]; TEST=[(MON[i+3],MON[i+4]) for i in range(5)]
grids={
 "breakout":[dict(N=N,v=v,trend=tr,oi=None,side=sd) for N in (16,48,96) for v in (2,4) for tr in (0,1) for sd in ("both","long","short")],
 "wickmr":[dict(w=w,v=v,r=r,side=sd) for w in (1.0,1.5,2.0,2.5) for v in (1.5,2,3,4) for r in (5,10,20) for sd in ("both","long","short")],
 "pullback":[dict(s=s,tol=tol,side=sd) for s in (0.003,0.01) for tol in (0.0,0.003) for sd in ("both","long","short")],
 "squeeze":[dict(N=N,f=f,v=v,oi=oi) for N in (16,48) for f in (0.0003,0.001) for v in (1.5,3) for oi in (None,0.05)],
 "pumpfade":[dict(P=P,side=sd) for P in (0.3,0.5,0.8) for sd in ("both","short","long")],
}[fam]
exits=[dict(ksl=k,rr=rr,ta=ta,td=td,hold=hb) for k in (1.5,2,3,4) for rr in (2,4,0) for (ta,td) in ((0,0),(1,0.7),(2,1)) for hb in (48,288) if not (rr==0 and ta==0)]
data(); rows=[]; t0=time.time()
for gi,sp in enumerate(grids):
    sg=signals(getattr(fams,fam),sp)
    if len(sg)<20: continue
    for ex in exits:
        tr=trades(sg,ex)
        tw=[portfolio(tr,risk=0.02,start=a,end=b) for a,b in TRAIN]
        te=[portfolio(tr,risk=0.02,start=a,end=b) for a,b in TEST]
        full=portfolio(tr,risk=0.02)
        rows.append(dict(fam=fam,sp=sp,ex=ex,train=tw,test=te,full=full))
    print(f"{gi+1}/{len(grids)} {time.time()-t0:.0f}s",flush=True)
pickle.dump(rows,open(f"wf_{fam}.pkl","wb"))
print("done",len(rows))
