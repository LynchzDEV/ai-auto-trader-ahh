import numpy as np, pickle, json, numba, heapq, os
import fastbt  # numba kernels: serial on purpose, so parallel backtests share the box fairly
M5=300000; M15=900000; H=3600000; DAY=86400000
FEE=0.0004; SLIP=0.0008
_FE=None; _UNI=None
def data():
    global _FE,_UNI
    if _FE is None:
        _FE=pickle.load(open("data/feats.pkl","rb"))
        u=json.load(open("data/universe_1h.json")); _UNI={int(k):set(v) for k,v in u.items()}
    return _FE,_UNI

_PAN=None
def panel():
    """All 5m bars and funding concatenated, symbols numbered in sorted-name order."""
    global _PAN
    if _PAN is None:
        FE,_=data(); names=sorted(FE); idx={s:i for i,s in enumerate(names)}
        P=[FE[s][1] for s in names]
        cat=lambda k,dt: np.concatenate([np.asarray(p[k],dt) for p in P]) if P else np.zeros(0,dt)
        off=np.r_[0,np.cumsum([len(p["t"]) for p in P])].astype(np.int64)
        foff=np.r_[0,np.cumsum([len(p["ft"]) for p in P])].astype(np.int64)
        _PAN=dict(names=names,names_arr=np.array(names,dtype=object),idx=idx,t=cat("t",np.int64),o=cat("o",float),h=cat("h",float),l=cat("l",float),
                  c=cat("c",float),ft=cat("ft",np.int64),fr=cat("fr",float),off=off,foff=foff)
    return _PAN

class Trades(list):
    """list of tuples (unchanged format) plus cached column arrays for the numba kernels."""
    cols=None; arr=None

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

_INU={}
def _inuni(s,F):
    # per-bar universe membership, computed once per symbol
    if s not in _INU:
        _,UNI=data(); T=(F["t"].astype(np.int64)+M15)//H*H
        hrs=np.unique(T); member={h for h in hrs.tolist() if s in UNI.get(h,())}
        _INU[s]=np.isin(T,np.fromiter(member,np.int64,len(member)))
    return _INU[s]

_FA=None; PAD=16
def feats_all():
    """15m features of every symbol, cut to the bars a signal can use (run>=220 and in the hot universe)
    plus the PAD bars before each, concatenated in sorted-name order. ~95% of bars are never tradable,
    so fams run on a few % of the data."""
    global _FA
    if _FA is None:
        FE,_=data(); names=panel()["names"]; parts={}; syms=[]; oks=[]
        for i,s in enumerate(names):
            F=FE[s][0]; ok=(F["run"]>=220)&_inuni(s,F)
            if not ok.any(): continue
            keep=ok.copy()
            for k in range(1,PAD+1): keep[:-k]|=ok[k:]
            ix=np.nonzero(keep)[0]
            for k,v in F.items(): parts.setdefault(k,[]).append(np.asarray(v)[ix])
            syms.append(np.full(len(ix),i,np.int64)); oks.append(ok[ix])
        _FA={k:np.concatenate(v) for k,v in parts.items() if len(v)==len(syms)}
        _FA["_sym"]=np.concatenate(syms); _FA["_ok"]=np.concatenate(oks)
    return _FA

def signals(fam,sp,start=None,end=None):
    """returns list of (Tdecision, sym, dir, slpct-base atr frac, fi)
    fam runs once on the tradable bars of all symbols (see feats_all). Every tradable bar keeps its
    PAD previous bars, so fams that look back up to PAD rows (np.roll/shift) give the same signals
    as per symbol. Set fam.per_symbol=True for a fam that looks back further."""
    if getattr(fam,"per_symbol",False): return signals_py(fam,sp,start,end)
    FA=feats_all(); L,S=fam(FA,sp)
    T=FA["t"].astype(np.int64)+M15; keep=FA["_ok"]
    if start: keep=keep&(T>=start)
    if end: keep=keep&(T<end)
    parts=[(np.nonzero(m&keep)[0],dd) for dd,m in ((1,L),(-1,S))]
    i=np.concatenate([p for p,_ in parts]); d=np.concatenate([np.full(len(p),dd,np.int64) for p,dd in parts])
    sy=FA["_sym"][i]; T=T[i]; o=np.lexsort((d,sy,T)); i,d,sy,T=i[o],d[o],sy[o],T[o]
    ap=FA["atr"][i]/FA["c"][i]
    out=Trades(zip(T.tolist(),panel()["names_arr"][sy].tolist(),d.tolist(),ap.tolist()))
    out.arr=(T,sy,d,ap)
    return out

def signals_py(fam,sp,start=None,end=None):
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
    PN=panel(); out=Trades()
    if not sigs: out.cols=None; return out
    arr=getattr(sigs,"arr",None)
    if arr is None or len(arr[0])!=len(sigs):
        arr=(np.array([x[0] for x in sigs],np.int64),np.array([PN["idx"][x[1]] for x in sigs],np.int64),
             np.array([x[2] for x in sigs],np.int64),np.array([x[3] for x in sigs],float))
        if isinstance(sigs,Trades): sigs.arr=arr
    T,sy,d,ap=arr
    ok,Ts,Te,R,SL,FU,WHY=fastbt.trades_batch(T,sy,d,ap,PN["t"],PN["o"],PN["h"],PN["l"],PN["c"],PN["off"],
        PN["ft"],PN["fr"],PN["foff"],float(ex["ksl"]),float(ex["rr"]),float(ex["ta"]),float(ex["td"]),
        int(ex["hold"]),float(ex.get("slmax",0.08)))
    c=(Ts[ok],Te[ok],sy[ok],d[ok],R[ok],SL[ok],FU[ok],WHY[ok])
    out.extend(zip(c[0].tolist(),c[1].tolist(),PN["names_arr"][c[2]].tolist(),c[3].tolist(),
                   c[4].tolist(),c[5].tolist(),c[6].tolist(),c[7].tolist()))
    out.cols=c
    return out

def trades_py(sigs,ex):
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

def _cols(tr):
    c=getattr(tr,"cols",None)
    if c is not None: return c
    PN=panel()
    if not tr: return None
    Ts=np.array([x[0] for x in tr],np.int64); Te=np.array([x[1] for x in tr],np.int64)
    sy=np.array([PN["idx"][x[2]] for x in tr],np.int64); d=np.array([x[3] for x in tr],np.int64)
    R=np.array([x[4] for x in tr],float); SL=np.array([x[5] for x in tr],float); FU=np.array([x[6] for x in tr],float)
    return (Ts,Te,sy,d,R,SL,FU,None)

def portfolio_many(tr,windows,risk=0.03,maxpos=4,lev=20,maxmargin=0.5,dl=0.2,dd=0.4,eq0=1000.0):
    """windows: list of (start,end) (None = open). risk may be a scalar or a list per window.
    Same numbers as [portfolio(tr,risk,start=a,end=b) for a,b in windows], in one numba call."""
    k=len(windows); rk=np.broadcast_to(np.asarray(risk,float),(k,)).copy()
    st=np.array([a or 0 for a,_ in windows],np.int64); en=np.array([b or 0 for _,b in windows],np.int64)
    c=_cols(tr)
    if c is None:
        return [dict(ret=0.0,mdd=0.0,n=0,win=0.0,killed=False,eq=eq0) for _ in windows]
    Ts,Te,sy,_,R,SL,FU,_=c
    adj=R-2*FEE-2*SLIP-FU
    o=fastbt.portfolio_many(Ts,Te,sy,adj,SL,rk,st,en,maxpos,float(lev),float(maxmargin),float(dl),float(dd),float(eq0),np.inf)
    return [dict(ret=e/eq0-1,mdd=m,n=int(n),win=w/max(int(n),1),killed=bool(kl>=0),eq=e) for e,m,n,w,kl,_ in o]

def portfolio(tr,risk=0.03,maxpos=4,lev=20,maxmargin=0.5,dl=0.2,dd=0.4,eq0=1000.0,start=None,end=None):
    return portfolio_many(tr,[(start,end)],risk,maxpos,lev,maxmargin,dl,dd,eq0)[0]

def portfolio_py(tr,risk=0.03,maxpos=4,lev=20,maxmargin=0.5,dl=0.2,dd=0.4,eq0=1000.0,start=None,end=None):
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
