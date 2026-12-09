"""Randomised parity tests for fastbt against verbatim copies of the Python loops (no data needed).
  venv/bin/python -m pytest research/grokdesk-bt/test_fastbt.py  (or run it directly)"""
import sys, os, heapq, numpy as np
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import fastbt

def port_ref(tr,risk,start,end,maxpos=6,lev=20,mm=0.25,dl=0.2,kill=0.6,target=2.0,COST=0.0024):
    # verbatim from research/overhaul/at10/tr.py
    eq=1000.0;peak=eq;mdd=0;op=[];syms=set();used=0;day=None;ds=eq;halt=False;killed=None;hit=None;n=0
    def cu(Tt):
        nonlocal eq,peak,mdd,used,n,halt,killed,hit
        while op and op[0][0]<=Tt:
            Te,s,p,mg=heapq.heappop(op); eq+=p;used-=mg;syms.discard(s);n+=1
            peak=max(peak,eq);mdd=max(mdd,1-eq/peak)
            if hit is None and eq>=1000*target: hit=Te
            if eq<=ds*(1-dl): halt=True
            if killed is None and eq<=peak*(1-kill): killed=Te
    for Ts,Te,s,d,r,sl,fund,tf,leg,vr in tr:
        if Ts<start: continue
        if Ts>=end: break
        cu(Ts)
        if killed: break
        dd_=Ts//86400000
        if dd_!=day: day=dd_;ds=eq;halt=False
        if halt or len(op)>=maxpos or s in syms: continue
        notional=min(eq*risk/sl,eq*mm*lev); mg=notional/lev
        if used+mg>eq: continue
        heapq.heappush(op,(Te,s,notional*(r-COST-fund),mg));syms.add(s);used+=mg
    cu(1<<62)
    D=lambda t:(t-start)/86400000 if t else None
    return dict(ret=eq/1000-1,mdd=mdd,n=n,d2x=D(hit),kill=D(killed))

def rand_trades(rng, n, nsym):
    syms=[f"S{i:02d}USDT" for i in range(nsym)]
    Ts=np.sort(rng.integers(0, 60*86400000, n))
    out=[]
    for t in Ts:
        hold=int(rng.choice([60000, 900000, 3600000*rng.integers(1,9)]))
        sl=float(rng.uniform(0.005,0.08)); r=float(rng.normal(0.002,0.03)); fu=float(rng.normal(0,0.0005))
        out.append((int(t)+86400000, int(t)+86400000+hold, syms[rng.integers(nsym)], int(rng.choice([1,-1])), r, sl, fu, '', '', float(rng.random())))
    out.sort(key=lambda x:(x[0],-x[9]))
    return out

def test_port_parity():
    rng=np.random.default_rng(7); bad=0; cases=0
    for it in range(60):
        tr=rand_trades(rng, int(rng.integers(0,1500)), int(rng.integers(1,40)))
        D=86400000; W=[(D*k, D*k+int(rng.integers(5,70))*D) for k in range(0,30,3)]
        for risk in (0.01,0.03,0.08):
            kw=dict(maxpos=int(rng.integers(1,8)), dl=float(rng.choice([0.05,0.2])), kill=float(rng.choice([0.2,0.6])))
            a=fastbt.port_many(tr,risk,W,**kw); b=[port_ref(tr,risk,s,e,**kw) for s,e in W]
            cases+=len(W); bad+=sum(x!=y for x,y in zip(a,b))
    assert bad==0, f"{bad}/{cases} mismatches"

def test_pairwise_sum():
    rng=np.random.default_rng(1)
    for n in range(0,400):
        a=rng.standard_normal(n+6)*1e-4
        assert np.sum(a[3:3+n])==fastbt._pw(a,3,n)

if __name__=="__main__":
    test_pairwise_sum(); test_port_parity(); print("fastbt tests OK")
