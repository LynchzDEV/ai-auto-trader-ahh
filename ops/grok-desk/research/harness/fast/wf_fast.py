"""Walk-forward for candidate legs. For each config: standalone metrics and combo (wick_combo_v1 + leg) metrics
on every 3-month train window and the following test month. Selection is done later (select_fast.py)."""
import sys, time, pickle, itertools, multiprocessing as mp
sys.path.insert(0,"/workspace/ahh-bt/fast")
from common import *
fam=sys.argv[1]
G={
 "wick5":[dict(w=w,v=v,r=r,side=sd) for w in (2,2.5,3,4) for v in (3,5,8) for r in (5,10) for sd in ("both","long")],
 "bbmr5":[dict(k=k,r=r,v=v,side=sd) for k in (2.5,3,3.5) for r in (15,25) for v in (0,2) for sd in ("both","long")],
 "brk5":[dict(N=N,v=v,side=sd) for N in (48,144) for v in (3,5,8) for sd in ("both","long","short")],
 "wick15s":[dict(w=w,v=v,r=r,side="short") for w in (1.5,2.0) for v in (2,3) for r in (5,10)],
 "wick15b":[dict(w=w,v=v,r=r,side="both") for w in (1.5,2.0) for v in (1.5,2,3) for r in (5,10)],
}[fam]
EX=[dict(ksl=k,rr=rr,ta=ta,td=td,hold=hb) for k in (2,3,4) for rr in (2,3,0) for (ta,td) in ((0,0),(1,0.7)) for hb in (12,48,144) if not (rr==0 and ta==0)]
def work(sp):
    sg=signals5(fam,sp) if fam.endswith("5") else signals15("wickmr",sp)
    if len(sg)<30: return []
    A,B=base(); rows=[]
    for ex in EX:
        tr=trades(sg,ex); cb=merge(A,B,tr)
        rows.append(dict(fam=fam,sp=sp,ex=ex,nsig=len(sg),
            tr_alone=[pf(tr,w) for w in TRAIN],te_alone=[pf(tr,w) for w in TEST],
            tr_combo=[pf(cb,w) for w in TRAIN],te_combo=[pf(cb,w) for w in TEST],
            oos_alone=pf(tr,OOS),oos_combo=pf(cb,OOS)))
    return rows
if __name__=="__main__":
    t0=time.time(); engine.data(); base()
    if fam.endswith("5"): f5()
    print("data ready",time.time()-t0,flush=True)
    rows=[]
    with mp.get_context("fork").Pool(6) as p:
        for i,r in enumerate(p.imap_unordered(work,G)):
            rows+=r; print(f"{i+1}/{len(G)} {time.time()-t0:.0f}s",flush=True)
    pickle.dump(rows,open(f"fast/wf_{fam}.pkl","wb")); print("done",len(rows))
