# r8 generic 15m event backtester (paper research). Entry next-bar open, stops/targets on high/low, costs 0.24% RT + real funding.
import numpy as np,pandas as pd,numba,glob,os,heapq,datetime as dt,pickle
t0=1775001600000; M15=900000; H1=3600000
MON=[int(dt.datetime(2026,mm,1,tzinfo=dt.timezone.utc).timestamp()*1000) for mm in range(4,13)]
IS=(MON[0],MON[3]); OOS=(MON[3],MON[8]); COST=0.0024
CACHE='/workspace/overhaul/r8/base.pkl'
def wilder(x,n): return pd.DataFrame(x).ewm(alpha=1/n,adjust=False).mean().values.astype(np.float32)
def ema(x,n): return pd.DataFrame(x).ewm(span=n,adjust=False).mean().values.astype(np.float32)
def roll(x,n,f): return getattr(pd.DataFrame(x).rolling(n,min_periods=n),f)().values.astype(np.float32)
if os.path.exists(CACHE):
    B=pickle.load(open(CACHE,'rb'))
else:
    z=np.load('/workspace/overhaul/r3/p15.npz'); SY=[str(s) for s in z['syms']]; S=len(SY)
    O,H,L,C,Q=[z[k].astype(np.float32) for k in 'ohlcq']
    q96=roll(np.nan_to_num(Q),96,'sum'); hi=roll(H,96,'max'); lo=roll(L,96,'min')
    c96=np.vstack([np.full((96,S),np.nan,np.float32),C[:-96]])
    bad=np.array([s in ("USDCUSDT","BTCDOMUSDT","FDUSDUSDT","USDEUSDT") for s in SY])
    tr_=np.load('/workspace/overhaul/r3/ranks.npz')['TRADFI']; s1=[str(s) for s in np.load('/workspace/overhaul/p1h.npz')['syms']]
    tradfi=np.array([bool(tr_[s1.index(s)]) if s in s1 else False for s in SY])
    with np.errstate(all='ignore'): sc=0.5*(hi/lo-1)*100+0.3*np.abs(C/c96-1)*100+3*np.log10(q96/1e6)
    ok=(q96>=1e7)&~bad[None,:]&np.isfinite(C)
    sc=np.nan_to_num(np.where(ok,sc,-np.inf),nan=-np.inf)
    def rk(sc):
        r=np.zeros(sc.shape,np.int16)
        for i in range(0,len(sc),4000):
            b=sc[i:i+4000]; rr=(np.argsort(np.argsort(-b,axis=1),axis=1)+1).astype(np.int16); rr[~np.isfinite(b)]=0; r[i:i+4000]=rr
        return r
    HOT=rk(sc); lq=np.nan_to_num(np.where(ok,np.log(np.maximum(q96,1)),-np.inf),nan=-np.inf); LIQ=rk(lq)
    keep=np.where((((HOT>0)&(HOT<=40))|((LIQ>0)&(LIQ<=40))).any(0)|np.isin(SY,['BTCUSDT','ETHUSDT']))[0]
    SY=[SY[j] for j in keep]; O,H,L,C,Q,HOT,LIQ=[a[:,keep] for a in (O,H,L,C,Q,HOT,LIQ)]; tradfi=tradfi[keep]; S=len(SY)
    col={s:i for i,s in enumerate(SY)}; NB=len(C); n1=NB//4+2
    FUND=np.zeros((n1,S),np.float32); FR=np.full((n1,S),np.nan,np.float32)
    for f in glob.glob('/workspace/overhaul/funding/*.csv'):
        s=os.path.basename(f).rsplit('-',2)[0]
        if s not in col: continue
        d=pd.read_csv(f); ti=((d.iloc[:,0].values-t0)//H1).astype(int); okk=(ti>=0)&(ti<n1)
        np.add.at(FUND[:,col[s]],ti[okk],d.iloc[:,-1].values[okk]); FR[ti[okk],col[s]]=d.iloc[:,-1].values[okk]/d.iloc[:,1].values[okk]*8
    FR=pd.DataFrame(FR).ffill().values.astype(np.float32)  # last known funding per 8h
    B=dict(SY=SY,O=O,H=H,L=L,C=C,Q=Q,HOT=HOT,LIQ=LIQ,tradfi=tradfi,FC=np.cumsum(FUND,0),FR8=FR)
    pickle.dump(B,open(CACHE,'wb'),protocol=4)
globals().update(B); S=len(SY); NB=len(C)
pc=np.vstack([C[:1],C[:-1]]); TR=np.fmax(H-L,np.fmax(np.abs(H-pc),np.abs(L-pc))); ATR=wilder(TR,14); del pc
dC=np.nan_to_num(np.diff(C,axis=0,prepend=C[:1])); RSI=(100-100/(1+wilder(np.maximum(dC,0),14)/np.maximum(wilder(np.maximum(-dC,0),14),1e-12))).astype(np.float32)
VR=(Q/roll(Q,20,'mean').__array__()[np.r_[0,np.arange(NB-1)]]).astype(np.float32)
fin=np.isfinite(C); RUN=np.zeros(C.shape,np.int16)
for i in range(1,NB): RUN[i]=np.where(fin[i],np.minimum(RUN[i-1]+1,30000),0)
with np.errstate(all='ignore'): ATRP=ATR/C; POS=(C-L)/np.maximum(H-L,1e-12)
BTC=SY.index('BTCUSDT')
def ret(n): 
    with np.errstate(all='ignore'): return (C/np.vstack([np.full((n,S),np.nan,np.float32),C[:-n]])-1).astype(np.float32)
@numba.njit(cache=True)
def sim(o,h,l,c,ex,j,d,sl,tp,act,trl,maxb):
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
        if ex[k]: return k,(c[k]/e-1)*d   # signal exit at bar close
        k+=1
    k=min(k,n-1); return k,(c[k]/e-1)*d
def umask(kind='hot',K=20):
    A=HOT if kind=='hot' else LIQ; return (A>0)&(A<=K)&~tradfi[None,:]
def trades(Ls,Ss,ksl=3,rr=2,ta=0,td=0,hold=24*60,name='x',exL=None,exS=None,slmin=0.005,slmax=0.08,step=1):
    """Ls/Ss: bool (NB,S) signals at bar close i -> enter o[i+1]. step=4 for signals evaluated only at 1h closes (mask already)."""
    out=[]; maxb=int(hold//15); z=np.zeros(NB,np.bool_)
    for dd,Mk,EX in ((1,Ls,exL),(-1,Ss,exS)):
        if Mk is None: continue
        ii,jj=np.nonzero(Mk); order=np.lexsort((ii,jj)); busy={}
        for i,j in zip(ii[order],jj[order]):
            if busy.get(j,-1)>=i or i+1>=NB: continue
            a=ATRP[i,j]
            if not np.isfinite(a): continue
            sl=min(max(ksl*float(a),slmin),slmax); tp=sl*rr if rr>0 else 10.0
            act=sl*ta if ta>0 else 0.0; trl=sl*td
            k,g=sim(O[:,j],H[:,j],L[:,j],C[:,j],(EX[:,j] if EX is not None else z),i+1,dd,sl,tp,act,trl,maxb)
            if k<0: continue
            busy[j]=k; jj_=i+1
            ha=jj_//4+(1 if jj_%4 else 0); hb=(k+1)//4
            fund=float(FC[hb-1,j]-FC[ha-1,j])*dd if (hb>ha and ha>0) else 0.0
            out.append((t0+jj_*M15,t0+(k+1)*M15,SY[j],dd,g,sl,fund,'15m',name,float(np.nan_to_num(VR[i,j]))))
    out.sort(key=lambda x:(x[0],-x[9])); return out
def tstats(tr,a,b):
    x=[t for t in tr if a<=t[0]<b]; d=(b-a)/86400000
    if not x: return dict(n=0,tpd=0,net=0,R=0,win=0,hold=0)
    net=np.array([t[4]-COST-t[6] for t in x]); R=net/np.array([t[5] for t in x])
    return dict(n=len(x),tpd=len(x)/d,net=net.mean(),R=R.mean(),win=float(np.mean(net>0)),hold=float(np.median([(t[1]-t[0])/60000 for t in x])),
                tsum=R.sum())
def fmt(s): return f"{s['tpd']:5.1f}/d net {100*s['net']:+.3f}% R {s['R']:+.3f} win {s['win']:.2f} hold {s['hold']:.0f}m n {s['n']}"
def both(tr,lab=''):
    a=tstats(tr,*IS); b=tstats(tr,*OOS); print(f'{lab:44s} IS {fmt(a)} | OOS {fmt(b)}',flush=True); return a,b
def port(tr,risk,start,end,maxpos=6,lev=20,mm=0.25,dl=0.2,kill=0.6,target=2.0):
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
