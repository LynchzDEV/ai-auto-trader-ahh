"""Frozen-config OOS (Jul-Nov 2026) + stress: entry delay, 2x slippage, risk levels, neighbours."""
import numpy as np, datetime as dt, json, sys
import engine; from engine import *; import fams
def ms(y,m): return int(dt.datetime(y,m,1,tzinfo=dt.timezone.utc).timestamp()*1000)
OOS=(ms(2026,7),ms(2026,12)); IS=(ms(2026,4),ms(2026,7))
def trades_d(sigs,ex,delay=5):
    FE,_=data(); res=[]
    for T,s,d,atrp in sigs:
        F,P=FE[s]; t=P["t"]; E=T+delay*60000
        j=np.searchsorted(t,E)
        if j>=len(t) or t[j]!=E: continue
        sl=min(max(ex["ksl"]*atrp,0.005),0.08); tp=sl*ex["rr"] if ex["rr"]>0 else 10.0
        act=sl*ex["ta"] if ex["ta"]>0 else 0.0; trl=sl*ex["td"]
        k,r,why=sim(t,P["o"],P["h"],P["l"],P["c"],j,d,sl,tp,act,trl,ex["hold"])
        Te=int(t[k])+M5; ft,fr=P["ft"],P["fr"]
        a=np.searchsorted(ft,E,side="right"); b=np.searchsorted(ft,Te,side="right")
        res.append((E,Te,s,d,r,sl,fr[a:b].sum()*d,why))
    return res
def run(sp,ex,delay=5,slip=0.0008,risk=0.02,per=OOS,fam="wickmr"):
    engine.SLIP=slip
    sg=signals(getattr(fams,fam),sp); tr=trades_d(sg,ex,delay)
    r=engine.portfolio(tr,risk=risk,start=per[0],end=per[1])
    engine.SLIP=0.0008
    return r
def fmt(r): return f'ret {r["ret"]*100:7.1f}%  mdd {r["mdd"]*100:5.1f}%  n {r["n"]:3d}  win {r["win"]*100:4.1f}%  killed {r["killed"]}'
if __name__=="__main__":
    data()
    SP=dict(w=2.5,v=4,r=5,side="both"); EX=dict(ksl=3,rr=4,ta=0,td=0,hold=288)
    print("FROZEN config (picked on Apr-Jun train):",SP,EX)
    print("IS  Apr-Jun 2%      ",fmt(run(SP,EX,per=IS)))
    for risk in (0.02,0.03,0.04,0.05):
        print(f"OOS Jul-Nov risk {risk*100:.0f}% ",fmt(run(SP,EX,risk=risk)))
    print("-- stress at 3% risk")
    for dl in (5,10,15,20):
        for sl in (0.0008,0.0016):
            print(f"delay {dl:2d}m slip {sl*1e4:.0f}bps ",fmt(run(SP,EX,delay=dl,slip=sl,risk=0.03)))
    print("-- neighbours OOS Jul-Nov, 3% risk, delay 5")
    for w in (2.0,2.5,3.0):
        for v in (3,4,5):
            for r in (5,10):
                print(f"w{w} v{v} r{r}  ",fmt(run(dict(w=w,v=v,r=r,side="both"),EX,risk=0.03)))
    for ex in (dict(ksl=2,rr=4,ta=0,td=0,hold=288),dict(ksl=4,rr=4,ta=0,td=0,hold=288),dict(ksl=3,rr=3,ta=0,td=0,hold=288),dict(ksl=3,rr=4,ta=0,td=0,hold=144),dict(ksl=3,rr=4,ta=0,td=0,hold=576),dict(ksl=3,rr=4,ta=2,td=1,hold=288)):
        print(ex,fmt(run(SP,ex,risk=0.03)))
    print("-- long only / short only (frozen exits), 3%")
    for sd in ("long","short"): print(sd,fmt(run(dict(SP,side=sd),EX,risk=0.03)))
