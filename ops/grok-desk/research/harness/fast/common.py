"""Faster-legs research (2026-12-04). Shared: 5m features, signal families, trade sim, combo portfolio."""
import numpy as np, pandas as pd, datetime as dt, sys
sys.path.insert(0,"/workspace/ahh-bt")
import engine; from engine import sim, M5, M15, H, DAY
import fams
def ms(y,m): return int(dt.datetime(y,m,1,tzinfo=dt.timezone.utc).timestamp()*1000)
MON=[ms(2026,m) for m in range(4,13)]
TRAIN=[(MON[i],MON[i+3]) for i in range(5)]; TEST=[(MON[i+3],MON[i+4]) for i in range(5)]
OOS=(MON[3],MON[8]); IS=(MON[0],MON[3])
def wilder(x,n):
    return pd.Series(x).ewm(alpha=1/n,adjust=False).mean().values
_F5=None
def f5():
    """5m features per symbol, computed from the 5m panel (same formulas as feats.py)."""
    global _F5
    if _F5 is None:
        FE,_=engine.data(); _F5={}
        for s,(F,P) in FE.items():
            t,o,h,l,c=P["t"],P["o"].astype(float),P["h"].astype(float),P["l"].astype(float),P["c"].astype(float)
            if len(t)<300: continue
            z=np.load(f"data/panel/{s}.npz"); qv=z["qv"].astype(float)
            gap=np.r_[True,np.diff(t)!=M5]; run=np.zeros(len(t),np.int32)
            for i in range(1,len(t)): run[i]=0 if gap[i] else run[i-1]+1
            pc=np.r_[c[0],c[:-1]]; tr=np.maximum(h-l,np.maximum(abs(h-pc),abs(l-pc)))
            d=np.diff(c,prepend=c[0])
            au=wilder(np.maximum(d,0),14); ad=wilder(np.maximum(-d,0),14)
            sma=pd.Series(c).rolling(20).mean().values; sd=pd.Series(c).rolling(20).std().values
            G=dict(t=t,o=o,h=h,l=l,c=c,qv=qv,run=run,atr=wilder(tr,14),rsi=100-100/(1+au/np.maximum(ad,1e-12)),
                   vma=pd.Series(qv).rolling(20).mean().shift(1).values,sma=sma,sd=sd,
                   hh48=pd.Series(h).rolling(48).max().shift(1).values,ll48=pd.Series(l).rolling(48).min().shift(1).values,
                   hh144=pd.Series(h).rolling(144).max().shift(1).values,ll144=pd.Series(l).rolling(144).min().shift(1).values)
            _F5[s]=G
    return _F5
# ---- 5m families: return L,S boolean arrays
def wick5(G,p):
    c,o,h,l,a=G["c"],G["o"],G["h"],G["l"],G["atr"]; vr=G["qv"]/np.maximum(G["vma"],1)
    lw=np.minimum(o,c)-l; uw=h-np.maximum(o,c)
    L=(lw>=p["w"]*a)&(vr>=p["v"])&(G["rsi"]<=50-p["r"])&(c>=l+0.5*(h-l))
    S=(uw>=p["w"]*a)&(vr>=p["v"])&(G["rsi"]>=50+p["r"])&(c<=h-0.5*(h-l))
    if p["side"]=="long": S[:]=False
    if p["side"]=="short": L[:]=False
    return L,S
def bbmr5(G,p):
    c=G["c"]; vr=G["qv"]/np.maximum(G["vma"],1)
    L=(c<G["sma"]-p["k"]*G["sd"])&(G["rsi"]<=p["r"])&(vr>=p["v"])
    S=(c>G["sma"]+p["k"]*G["sd"])&(G["rsi"]>=100-p["r"])&(vr>=p["v"])
    if p["side"]=="long": S[:]=False
    if p["side"]=="short": L[:]=False
    return L,S
def brk5(G,p):
    c,h,l=G["c"],G["h"],G["l"]; vr=G["qv"]/np.maximum(G["vma"],1); pos=(c-l)/np.maximum(h-l,1e-12)
    N=p["N"]
    L=(c>G[f"hh{N}"])&(vr>=p["v"])&(pos>=0.7)
    S=(c<G[f"ll{N}"])&(vr>=p["v"])&(pos<=0.3)
    if p["side"]=="long": S[:]=False
    if p["side"]=="short": L[:]=False
    return L,S
FAM5=dict(wick5=wick5,bbmr5=bbmr5,brk5=brk5)
def signals5(fam,p):
    _,UNI=engine.data(); out=[]
    for s,G in f5().items():
        L,S=FAM5[fam](G,p)
        for d,m in ((1,L),(-1,S)):
            m=m&(G["run"]>=200)
            for i in np.nonzero(m)[0]:
                T=int(G["t"][i])+M5
                if s not in UNI.get(T//H*H,()): continue
                out.append((T,s,d,G["atr"][i]/G["c"][i]))
    out.sort(); return out
def signals15(fam,p): return engine.signals(getattr(fams,fam),p)
def trades(sigs,ex,delay=0,leg=""):
    FE,_=engine.data(); res=[]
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
def merge(*lists):
    """priority = order of lists; drop a later-list trade with the same (entry time, symbol)."""
    seen=set(); out=[]
    for tl in lists:
        for x in tl:
            k=(x[0],x[2])
            if k in seen: continue
            seen.add(k); out.append(x)
    out.sort(key=lambda x:x[0]); return out
_BASE=None
def base():
    """wick_combo_v1 trades as deployed (A then B, delay 0)."""
    global _BASE
    if _BASE is None:
        A=trades(signals15("wickmr",dict(w=2.5,v=4,r=5,side="both")),dict(ksl=3,rr=4,ta=0,td=0,hold=288))
        B=trades(signals15("wickmr",dict(w=1.5,v=2,r=10,side="long")),dict(ksl=3,rr=0,ta=1,td=0.7,hold=48))
        _BASE=(A,B)
    return _BASE
def pf(tr,per,risk=0.025,**kw): return engine.portfolio(tr,risk=risk,start=per[0],end=per[1],**kw)
def calmar(m,minn=30): return m["ret"]/max(m["mdd"],0.03) if (m["n"]>=minn and not m["killed"] and m["ret"]>0) else -9
def fmt(r): return f'ret {r["ret"]*100:7.1f}%  mdd {r["mdd"]*100:5.1f}%  n {r["n"]:4d}  win {r["win"]*100:4.1f}%  killed {r["killed"]}'
