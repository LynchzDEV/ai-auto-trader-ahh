import numpy as np,pandas as pd,numba,glob,os,heapq,datetime as dt
t0=1775001600000; M15=900000; H1=3600000
z=np.load('p15.npz'); SY=[str(s) for s in z['syms']]; S=len(SY)
O,Hh,L,C,Q=[z[k].astype(np.float64) for k in 'ohlcq']; NB=C.shape[0]
def wilder(x,n): return pd.DataFrame(x).ewm(alpha=1/n,adjust=False).mean().values
def feats(O,Hh,L,C,Q):
    pc=np.vstack([C[:1],C[:-1]]); tr=np.fmax(Hh-L,np.fmax(np.abs(Hh-pc),np.abs(L-pc)))
    atr=wilder(tr,14); d=np.nan_to_num(np.diff(C,axis=0,prepend=C[:1]))
    rsi=100-100/(1+wilder(np.maximum(d,0),14)/np.maximum(wilder(np.maximum(-d,0),14),1e-12))
    vma=pd.DataFrame(Q).rolling(20).mean().shift(1).values
    fin=np.isfinite(C); run=np.zeros(C.shape,np.int32)
    for i in range(1,len(C)): run[i]=np.where(fin[i],run[i-1]+1,0)
    with np.errstate(all='ignore'):
        return dict(atr=atr,rsi=rsi,vr=Q/vma,lw=(np.fmin(O,C)-L)/atr,uw=(Hh-np.fmax(O,C))/atr,pos=(C-L)/np.maximum(Hh-L,1e-12),atrp=atr/C,run=run)
F15=feats(O,Hh,L,C,Q)
# 1h bars from 15m
n1=NB//4
def agg(x,f): return f(x[:n1*4].reshape(n1,4,S),axis=1)
O1=O[0:n1*4:4]; C1=C[3:n1*4:4]; H1a=agg(Hh,np.max); L1a=agg(L,np.min); Q1=agg(Q,np.sum)
F1=feats(O1,H1a,L1a,C1,Q1)
# ranks (from p1h) mapped to p15 columns
R=np.load('ranks.npz'); s1=[str(s) for s in np.load('/workspace/overhaul/p1h.npz')['syms']]
m=np.array([s1.index(s) if s in s1 else -1 for s in SY])
def remap(A): 
    out=np.zeros((A.shape[0],S),np.int16); ok=m>=0; out[:,ok]=A[:,m[ok]]; return out
HOTR,HOTX,LIQ=remap(R['HOTR']),remap(R['HOTX']),remap(R['LIQ'])
# funding hourly
FUND=np.zeros((n1+2,S)); col={s:i for i,s in enumerate(SY)}
for f in glob.glob('/workspace/overhaul/funding/*.csv'):
    s=os.path.basename(f).rsplit('-',2)[0]
    if s not in col: continue
    d=pd.read_csv(f); ti=((d.iloc[:,0].values-t0)//H1).astype(int); ok=(ti>=0)&(ti<n1)
    np.add.at(FUND[:,col[s]],ti[ok],d.iloc[:,-1].values[ok])
FC=np.cumsum(FUND,0)
MON=[int(dt.datetime(2026,mm,1,tzinfo=dt.timezone.utc).timestamp()*1000) for mm in range(4,13)]
MAJ=None
def umask(kind,K,nh):
    """universe mask by hour row (nh rows)."""
    if kind=='hot': A=HOTR; m_=(A>0)&(A<=K)
    elif kind=='hotx': A=HOTX; m_=(A>0)&(A<=K)
    elif kind=='liq': A=LIQ; m_=(A>0)&(A<=K)
    elif kind=='blend': m_=((HOTR>0)&(HOTR<=10))|((LIQ>0)&(LIQ<=K))
    return m_
@numba.njit(cache=True)
def sim(o,h,l,c,j,d,sl,tp,act,trl,maxb):
    n=len(o); e=o[j]
    if not (e>0): return -1,0.0
    stop=e*(1-d*sl); tgt=e*(1+d*tp); peak=e; k=j
    while k<n and k<j+maxb:
        if not (c[k]>0): return k-1,(c[k-1]/e-1)*d
        if d==1:
            if o[k]<=stop: return k,o[k]/e-1
            if l[k]<=stop: return k,stop/e-1
            if h[k]>=tgt: return k,max(tgt,o[k])/e-1
            if h[k]>peak: peak=h[k]
            if act>0 and peak>=e*(1+act):
                ns=peak*(1-trl)
                if ns>stop: stop=ns
        else:
            if o[k]>=stop: return k,1-o[k]/e
            if h[k]>=stop: return k,1-stop/e
            if l[k]<=tgt: return k,1-min(tgt,o[k])/e
            if l[k]<peak: peak=l[k]
            if act>0 and peak<=e*(1-act):
                ns=peak*(1+trl)
                if ns<stop: stop=ns
        k+=1
    k=min(k,n-1); return k,(c[k]/e-1)*d
_cache={}
LAG=1
def leg_trades(tf,p,U):
    """p: dict(w,v,r,side,ksl,rr,ta,td,hold_min,minbars). U: (kind,K). returns list of (Ts,Te,sym,d,r,sl,fund,tf,leg,vr)."""
    key=(tf,tuple(sorted(p.items())),U,LAG)
    if key in _cache: return _cache[key]
    Fx=F15 if tf=='15m' else F1; step=1 if tf=='15m' else 4
    nb=Fx['atr'].shape[0]
    hr=np.arange(nb)*step//4 if tf=='15m' else np.arange(nb)  # hour index of bar start
    # bar close hour = (i+1)*step/4 ; use rank row closehour-2 (scanner up to 1h stale)
    rows=np.clip(((np.arange(nb)+1)*step)//4-LAG,0,HOTR.shape[0]-1)
    um=umask(*U,None)[rows]
    base=um&(Fx['vr']>=p['v'])&(Fx['run']>=p['minbars'])&np.isfinite(Fx['atr'])
    Ls=base&(Fx['lw']>=p['w'])&(Fx['rsi']<=50-p['r'])&(Fx['pos']>=0.5)
    Ss=base&(Fx['uw']>=p['w'])&(Fx['rsi']>=50+p['r'])&(Fx['pos']<=0.5)
    if p['side']=='long': Ss[:]=False
    out=[]
    maxb=int(p['hold_min']//15)
    for dd,Mk in ((1,Ls),(-1,Ss)):
        for i,j in zip(*np.nonzero(Mk)):
            jj=(i+1)*step  # entry 15m bar index (open = close of signal bar)
            if jj>=NB: continue
            atrp=Fx['atrp'][i,j]; sl=min(max(p['ksl']*atrp,0.005),0.08); tp=sl*p['rr'] if p['rr']>0 else 10.0
            act=sl*p['ta'] if p['ta']>0 else 0.0; trl=sl*p['td']
            k,r=sim(O[:,j],Hh[:,j],L[:,j],C[:,j],jj,dd,sl,tp,act,trl,maxb)
            if k<0: continue
            Ts=t0+jj*M15; Te=t0+(k+1)*M15
            ha=jj//4+ (1 if jj%4 else 0); hb=(k+1)//4
            fund=(FC[hb-1,j]-FC[ha-1,j] if hb>ha else 0.0)*dd if ha>0 else 0.0
            out.append((Ts,Te,SY[j],dd,r,sl,fund,tf,p.get('name',''),float(Fx['vr'][i,j])))
    out.sort(key=lambda x:(x[0],-x[9])); _cache[key]=out; return out
FEE,SLIP=0.0004,0.0008
def port(tr,risk,maxpos=6,cap={},lev=20,mm=0.15,dl=0.2,dd=0.4,start=None,end=None,cost=None):
    c2=2*(FEE+SLIP) if cost is None else cost
    eq=1000.0;peak=eq;mdd=0;op=[];syms=set();used=0;day=None;ds=eq;halt=False;killed=False;n=w=0;ntf={}
    curve=[]
    def cu(Tt):
        nonlocal eq,peak,mdd,used,n,w,halt,killed
        while op and op[0][0]<=Tt:
            Te,s,p,mg,tf=heapq.heappop(op); eq+=p;used-=mg;syms.discard(s);n+=1;w+=p>0;ntf[tf]-=1
            peak=max(peak,eq);mdd=max(mdd,1-eq/peak); curve.append((Te,eq))
            if eq<=ds*(1-dl): halt=True
            if eq<=peak*(1-dd): killed=True
    for Ts,Te,s,d,r,sl,fund,tf,leg,vr in tr:
        if start and Ts<start: continue
        if end and Ts>=end: continue
        cu(Ts)
        if killed: break
        dd_=Ts//86400000
        if dd_!=day: day=dd_;ds=eq;halt=False
        ntf.setdefault(tf,0)
        if halt or len(op)>=maxpos or s in syms or ntf[tf]>=cap.get(tf,99): continue
        notional=min(eq*risk[tf]/sl,eq*mm*lev); mg=notional/lev
        if used+mg>eq: continue
        heapq.heappush(op,(Te,s,notional*(r-c2-fund),mg,tf));syms.add(s);used+=mg;ntf[tf]+=1
    cu(1<<62)
    days=((end or MON[-1])-(start or MON[0]))/86400000
    months=[]
    e0=1000.0; ci=0
    for a,b in zip(MON[:-1],MON[1:]):
        if start and b<=start: continue
        if end and a>=end: continue
        e1=e0
        while ci<len(curve) and curve[ci][0]<b: e1=curve[ci][1]; ci+=1
        months.append(e1/e0-1); e0=e1
    return dict(ret=eq/1000-1,mdd=mdd,n=n,tpd=n/days,win=w/max(n,1),killed=killed,cal=(eq/1000-1)/max(mdd,1e-3),worst=min(months) if months else 0,months=months)
def merge_legs(*lists):
    seen=set(); out=[]
    for tl in lists:
        for x in tl:
            k=(x[0],x[2])
            if k in seen: continue
            seen.add(k); out.append(x)
    out.sort(key=lambda x:(x[0],x[7]!='15m',-x[9])); return out
A15=dict(name='A',w=2.5,v=4,r=5,side='both',ksl=3,rr=4,ta=0,td=0,hold_min=1440,minbars=220)
B15=dict(name='B',w=1.5,v=2,r=10,side='long',ksl=3,rr=0,ta=1,td=0.7,hold_min=240,minbars=220)
A1H=dict(name='A1h',w=2.5,v=4,r=5,side='both',ksl=3,rr=4,ta=0,td=0,hold_min=1440,minbars=100)
OOS=(MON[3],MON[8]); IS=(MON[0],MON[3])
# 15m-resolution hot rank (rolling 24h from 15m bars), computed at each 15m close incl. that bar
def _rank15():
    q=pd.DataFrame(np.nan_to_num(Q)).rolling(96).sum().values
    hi=pd.DataFrame(Hh).rolling(96).max().values; lo=pd.DataFrame(L).rolling(96).min().values
    c96=np.vstack([np.full((96,S),np.nan),C[:-96]])
    bad=np.array([s in ("USDCUSDT","BTCDOMUSDT","FDUSDUSDT","USDEUSDT") for s in SY])
    with np.errstate(all='ignore'): sc=0.5*(hi/lo-1)*100+0.3*np.abs(C/c96-1)*100+3*np.log10(q/1e6)
    sc=np.where((q>=1e7)&~bad[None,:]&np.isfinite(C),sc,-np.inf); sc=np.nan_to_num(sc,nan=-np.inf)
    r=(np.argsort(np.argsort(-sc,axis=1),axis=1)+1).astype(np.int16); r[~np.isfinite(sc)]=0; return r
RANK15=_rank15()
TF15=np.array([False]*S)
_tr=np.load('ranks.npz')['TRADFI']; s1=[str(s) for s in np.load('/workspace/overhaul/p1h.npz')['syms']]
TF15=np.array([bool(_tr[s1.index(s)]) if s in s1 else False for s in SY])
def leg_trades15(tf,p,K,lagbars,excl_tradfi=False):
    """universe = 15m-res hot top-K, ranks taken `lagbars` 15m bars before the signal bar close."""
    key=('r15',tf,tuple(sorted(p.items())),K,lagbars,excl_tradfi)
    if key in _cache: return _cache[key]
    Fx=F15 if tf=='15m' else F1; step=1 if tf=='15m' else 4; nb=Fx['atr'].shape[0]
    rk=RANK15.copy()
    if excl_tradfi:
        sc_mask=TF15[None,:]
        # re-rank without tradfi: approximate by dropping tradfi and shifting ranks
        rr=np.where(sc_mask|(rk==0),9999,rk); order=np.argsort(np.argsort(rr,axis=1),axis=1)+1
        rk=np.where(rr==9999,0,order).astype(np.int16)
    idx=np.clip((np.arange(nb)+1)*step-1-lagbars,0,NB-1)
    um=(rk[idx]>0)&(rk[idx]<=K)
    base=um&(Fx['vr']>=p['v'])&(Fx['run']>=p['minbars'])&np.isfinite(Fx['atr'])
    Ls=base&(Fx['lw']>=p['w'])&(Fx['rsi']<=50-p['r'])&(Fx['pos']>=0.5)
    Ss=base&(Fx['uw']>=p['w'])&(Fx['rsi']>=50+p['r'])&(Fx['pos']<=0.5)
    if p['side']=='long': Ss[:]=False
    out=[]; maxb=int(p['hold_min']//15)
    for dd,Mk in ((1,Ls),(-1,Ss)):
        for i,j in zip(*np.nonzero(Mk)):
            jj=(i+1)*step
            if jj>=NB: continue
            atrp=Fx['atrp'][i,j]; sl=min(max(p['ksl']*atrp,0.005),0.08); tp=sl*p['rr'] if p['rr']>0 else 10.0
            act=sl*p['ta'] if p['ta']>0 else 0.0; trl=sl*p['td']
            k,r=sim(O[:,j],Hh[:,j],L[:,j],C[:,j],jj,dd,sl,tp,act,trl,maxb)
            if k<0: continue
            Ts=t0+jj*M15; Te=t0+(k+1)*M15
            ha=jj//4+(1 if jj%4 else 0); hb=(k+1)//4
            fund=(FC[hb-1,j]-FC[ha-1,j] if hb>ha else 0.0)*dd if ha>0 else 0.0
            out.append((Ts,Te,SY[j],dd,r,sl,fund,tf,p.get('name',''),float(Fx['vr'][i,j])))
    out.sort(key=lambda x:(x[0],-x[9])); _cache[key]=out; return out
