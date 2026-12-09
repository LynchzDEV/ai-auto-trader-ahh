"""Checks the numba engine against the original Python loops (signals_py, trades_py, portfolio_py)
on the real data: every family, several exits, several windows. Run from the data dir:
  cd /workspace/ahh-bt && venv/bin/python <repo>/research/grokdesk-bt/parity_test.py"""
import sys, os, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import engine as E, fams, datetime as dt
def ms(y,m): return int(dt.datetime(y,m,1,tzinfo=dt.timezone.utc).timestamp()*1000)
W=[(None,None)]+[(ms(2026,m),ms(2026,m+1)) for m in range(4,12)]+[(ms(2026,7),None)]
P={"breakout":dict(N=48,v=2,trend=1,oi=None,side="both"),"wickmr":dict(w=1.0,v=1.5,r=5,side="both"),
   "pullback":dict(s=0.003,tol=0.003,side="both"),"squeeze":dict(N=16,f=0.0003,v=1.5,oi=None),"pumpfade":dict(P=0.3,side="both")}
EX=[dict(ksl=1.5,rr=2,ta=0,td=0,hold=48),dict(ksl=3,rr=0,ta=1,td=0.7,hold=288),dict(ksl=4,rr=4,ta=2,td=1,hold=288,slmax=0.05)]
E.data(); bad=0; t0=time.time()
for f,sp in P.items():
    fam=getattr(fams,f)
    for a,b in ((None,None),(ms(2026,6),ms(2026,9))):
        sn=E.signals(fam,sp,a,b); so=E.signals_py(fam,sp,a,b)
        ok=sn==so; bad+=not ok
        for ex in EX:
            tn=E.trades(sn,ex); to=E.trades_py(so,ex); ok2=tn==to; bad+=not ok2
            for risk in (0.02,0.05):
                pn=E.portfolio_many(tn,W,risk=risk); po=[E.portfolio_py(to,risk=risk,start=x,end=y) for x,y in W]
                bad+=pn!=po
                bad+=[E.portfolio(tn,risk=risk,start=x,end=y) for x,y in W]!=po
        print(f"{f:9s} window={a is not None} signals={len(sn)} signals_ok={ok} trades_ok={ok2}",flush=True)
print("PARITY", "OK" if bad==0 else f"FAILED ({bad} mismatches)", f"{time.time()-t0:.1f}s")
sys.exit(bad>0)
