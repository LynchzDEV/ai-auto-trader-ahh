import numpy as np, pickle, json, numba, heapq
M5=300000; M15=900000; H=3600000; DAY=86400000
FEE=0.0004; SLIP=0.0008
_FE=None; _UNI=None
def data():
    global _FE,_UNI
    if _FE is None:
        _FE=pickle.load(open("data/feats.pkl","rb"))
        u=json.load(open("data/universe_1h.json")); _UNI={int(k):set(v) for k,v in u.items()}
    return _FE,_UNI

@numba.njit(cache=True)
def sim(t,o,h,l,c,j,d,sl,tp,act,trl,maxb):
    # d=+1 long -1 short ; pct params as fractions; returns exit idx, gross return, reason
    e=o[j]; n=len(o)
    if d==1:
        stop=e*(1-sl); tgt=e*(1+tp); peak=e
    else:
        stop=e*(1+sl); tgt=e*(1-tp); peak=e
    k=j
    while k<n:
        if k>j and t[k]-t[k-1]!=300000:
            return k-1,(c[k-1]/e-1)*d,3
        if d==1:
            if o[k]<=stop: return k,(o[k]/e-1),1
            if l[k]<=stop: return k,(stop/e-1),1
            if h[k]>=tgt: return k,(max(tgt,o[k])/e-1),2
            if h[k]>peak: peak=h[k]
            if act>0 and peak>=e*(1+act):
                ns=peak*(1-trl)
                if ns>stop: stop=ns
        else:
            if o[k]>=stop: return k,(e/o[k]-1)*0+(1-o[k]/e),1
            if h[k]>=stop: return k,(1-stop/e),1
            if l[k]<=tgt: return k,(1-min(tgt,o[k])/e),2
            if l[k]<peak: peak=l[k]
            if act>0 and peak<=e*(1-act):
                ns=peak*(1+trl)
                if ns<stop: stop=ns
        if k-j+1>=maxb: return k,(c[k]/e-1)*d,4
        k+=1
    return n-1,(c[n-1]/e-1)*d,3

def signals(fam,sp,start=None,end=None):
    """returns list of (Tdecision, sym, dir, slpct-base atr frac, fi)"""
    FE,UNI=data(); out=[]
    for s,(F,P) in FE.items():
        L,S=fam(F,sp)
        for d,m in ((1,L),(-1,S)):
            m=m&(F["run"]>=220)
            for i in np.nonzero(m)[0]:
                T=int(F["t"][i])+M15
                if start and T<start: continue
                if end and T>=end: continue
                if s not in UNI.get(T//H*H,()): continue
                out.append((T,s,d,F["atr"][i]/F["c"][i]))
    out.sort()
    return out

def trades(sigs,ex):
    """ex: dict ksl,rr,ta,td,hold ; returns array of trades"""
    FE,_=data(); res=[]
    for T,s,d,atrp in sigs:
        F,P=FE[s]; t=P["t"]
        j=np.searchsorted(t,T+M5)
        if j>=len(t) or t[j]!=T+M5: continue
        sl=min(max(ex["ksl"]*atrp,0.005),ex.get("slmax",0.08))
        tp=sl*ex["rr"] if ex["rr"]>0 else 10.0
        act=sl*ex["ta"] if ex["ta"]>0 else 0.0; trl=sl*ex["td"]
        k,r,why=sim(t,P["o"],P["h"],P["l"],P["c"],j,d,sl,tp,act,trl,ex["hold"])
        Te=int(t[k])+M5
        ft,fr=P["ft"],P["fr"]
        a=np.searchsorted(ft,T+M5,side="right"); b=np.searchsorted(ft,Te,side="right")
        fund=fr[a:b].sum()*d
        res.append((T+M5,Te,s,d,r,sl,fund,why))
    return res

def portfolio(tr,risk=0.03,maxpos=4,lev=20,maxmargin=0.5,dl=0.2,dd=0.4,eq0=1000.0,start=None,end=None):
    eq=eq0; peak=eq0; mdd=0.0; open_=[]; syms=set(); used=0.0
    day=None; dstart=eq; halted=False; killed=False; n=w=0; log=[]
    def close_until(T):
        nonlocal eq,peak,mdd,used,n,w,halted,dstart,day,killed
        while open_ and open_[0][0]<=T:
            Te,s,pnl,marg,_=heapq.heappop(open_)
            eq+=pnl; used-=marg; syms.discard(s); n+=1; w+=pnl>0
            peak=max(peak,eq); mdd=max(mdd,1-eq/peak)
            log.append((Te,pnl))
            if eq<=dstart*(1-dl): halted=True
            if eq<=peak*(1-dd): killed=True
    for Ts,Te,s,d,r,sl,fund,why in tr:
        if start and Ts<start: continue
        if end and Ts>=end: continue
        close_until(Ts)
        if killed: break
        dd_=Ts//DAY
        if dd_!=day: day=dd_; dstart=eq; halted=False
        if halted or len(open_)>=maxpos or s in syms: continue
        notional=min(eq*risk/sl, eq*maxmargin*lev)
        marg=notional/lev
        if used+marg>eq: continue
        pnl=notional*(r-2*FEE-2*SLIP-fund)
        heapq.heappush(open_,(Te,s,pnl,marg,Ts)); syms.add(s); used+=marg
    close_until(1<<62)
    return dict(ret=eq/eq0-1,mdd=mdd,n=n,win=w/max(n,1),killed=killed,eq=eq)
