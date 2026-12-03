import numpy as np
def nz(x): return np.nan_to_num(x,nan=0.0)
def breakout(F,p):
    N=p["N"]; vr=F["qv"]/np.maximum(F["vma"],1); c,o,h,l=F["c"],F["o"],F["h"],F["l"]
    pos=(c-l)/np.maximum(h-l,1e-12)
    up=(c>F[f"hh{N}"])&(vr>=p["v"])&(pos>=0.6)
    dn=(c<F[f"ll{N}"])&(vr>=p["v"])&(pos<=0.4)
    if p.get("trend"): up&=(F["e20"]>F["e50"])&(c>F["e200"]); dn&=(F["e20"]<F["e50"])&(c<F["e200"])
    if p.get("oi") is not None:
        up&=nz(F["oich4"])>=p["oi"]; dn&=nz(F["oich4"])>=p["oi"]
    if p.get("side")=="long": dn[:]=False
    if p.get("side")=="short": up[:]=False
    return up,dn
def wickmr(F,p):
    c,o,h,l,a=F["c"],F["o"],F["h"],F["l"],F["atr"]; vr=F["qv"]/np.maximum(F["vma"],1)
    lw=np.minimum(o,c)-l; uw=h-np.maximum(o,c)
    L=(lw>=p["w"]*a)&(vr>=p["v"])&(F["rsi"]<=50-p["r"])&(c>=l+0.5*(h-l))
    S=(uw>=p["w"]*a)&(vr>=p["v"])&(F["rsi"]>=50+p["r"])&(c<=h-0.5*(h-l))
    if p.get("side")=="long": S[:]=False
    if p.get("side")=="short": L[:]=False
    return L,S
def pullback(F,p):
    c,o,h,l,e20,e50=F["c"],F["o"],F["h"],F["l"],F["e20"],F["e50"]
    slope=e50/np.roll(e50,8)-1
    L=(e20>e50)&(slope>p["s"])&(l<=e20*(1+p["tol"]))&(c>e20)&(c>o)&(F["rsi"]>40)&(F["rsi"]<60)
    S=(e20<e50)&(slope<-p["s"])&(h>=e20*(1-p["tol"]))&(c<e20)&(c<o)&(F["rsi"]>40)&(F["rsi"]<60)
    if p.get("side")=="long": S[:]=False
    if p.get("side")=="short": L[:]=False
    return L,S
def squeeze(F,p):
    N=p["N"]; c=F["c"]; f=F["fund"]; vr=F["qv"]/np.maximum(F["vma"],1)
    L=(f<=-p["f"])&(c>F[f"hh{N}"])&(vr>=p["v"])
    S=(f>=p["f"])&(c<F[f"ll{N}"])&(vr>=p["v"])
    if p.get("oi") is not None: L&=nz(F["oich16"])>=p["oi"]; S&=nz(F["oich16"])>=p["oi"]
    return L,S
def pumpfade(F,p):
    # after big 24h move, fade when momentum breaks: close crosses below e20 after extended
    c,o,h,l,e20=F["c"],F["o"],F["h"],F["l"],F["e20"]; ch=nz(F["chg24"])
    prev=np.roll(c,1)>np.roll(e20,1)
    S=(ch>=p["P"])&prev&(c<e20)&(F["rsi"]<50)
    prevd=np.roll(c,1)<np.roll(e20,1)
    L=(ch<=-p["P"]*0.6)&prevd&(c>e20)&(F["rsi"]>50)
    if p.get("side")=="short": L[:]=False
    if p.get("side")=="long": S[:]=False
    return L,S
