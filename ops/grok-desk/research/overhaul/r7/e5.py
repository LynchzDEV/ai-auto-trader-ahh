# 5m wick-fade engine on the hot-ranked universe (rank recomputed at every 5m close from rolling 24h), taker or maker entries
import sys,os,glob,time; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np,pandas as pd,numba
from lite import t0,IS,OOS,MON
z=np.load('/workspace/overhaul/r5/p5.npz'); SY=[str(s) for s in z['syms']]; S=len(SY)
O,H,L,C,Q=[z[k] for k in 'ohlcq']; NB=len(C); STEP=300000
def wilder(x,n): return pd.DataFrame(x).ewm(alpha=1/n,adjust=False).mean().values.astype(np.float32)
def rank():
    q=pd.DataFrame(np.nan_to_num(Q)).rolling(288).sum().values.astype(np.float32)
    hi=pd.DataFrame(H).rolling(288).max().values.astype(np.float32); lo=pd.DataFrame(L).rolling(288).min().values.astype(np.float32)
    c288=np.vstack([np.full((288,S),np.nan,np.float32),C[:-288]])
    bad=np.array([s in ("USDCUSDT","BTCDOMUSDT","FDUSDUSDT","USDEUSDT") for s in SY])
    with np.errstate(all='ignore'): sc=0.5*(hi/lo-1)*100+0.3*np.abs(C/c288-1)*100+3*np.log10(q/1e6)
    del hi,lo,c288
    sc=np.where((q>=1e7)&~bad[None,:]&np.isfinite(C),sc,-np.inf); del q
    sc=np.nan_to_num(sc,nan=-np.inf)
    r=np.zeros(sc.shape,np.int16)
    for i in range(0,len(sc),5000):
        b=sc[i:i+5000]; rr=(np.argsort(np.argsort(-b,axis=1),axis=1)+1).astype(np.int16); rr[~np.isfinite(b)]=0; r[i:i+5000]=rr
    return r
RK=rank(); print('rank done',flush=True)
F_=int(os.environ.get('AGG','1')); STEP=300000*F_
if F_>1:
    n=NB//F_; rs=lambda x:x[:n*F_].reshape(n,F_,-1)
    with np.errstate(all='ignore'):
        bad=~np.isfinite(rs(C)).all(1)
        O,C,H,L,Q=rs(O)[:,0].copy(),rs(C)[:,-1].copy(),np.nanmax(rs(H),1),np.nanmin(rs(L),1),np.nansum(rs(Q),1)
    for a in (O,C,H,L,Q): a[bad]=np.nan
    RK=RK[F_-1:n*F_:F_].copy(); NB=n
pc=np.vstack([C[:1],C[:-1]]); tr=np.fmax(H-L,np.fmax(np.abs(H-pc),np.abs(L-pc))); del pc
ATR=wilder(tr,14); del tr
d=np.nan_to_num(np.diff(C,axis=0,prepend=C[:1])); RSI=(100-100/(1+wilder(np.maximum(d,0),14)/np.maximum(wilder(np.maximum(-d,0),14),1e-12))).astype(np.float32); del d
VR=(Q/pd.DataFrame(Q).rolling(20).mean().shift(1).values).astype(np.float32)
fin=np.isfinite(C); RUN=np.zeros(C.shape,np.int16)
for i in range(1,NB): RUN[i]=np.where(fin[i],np.minimum(RUN[i-1]+1,30000),0)
with np.errstate(all='ignore'):
    LW=(np.fmin(O,C)-L)/ATR; UW=(H-np.fmax(O,C))/ATR; POS=(C-L)/np.maximum(H-L,1e-12); ATRP=ATR/C
def load_fc():
    col={s:i for i,s in enumerate(SY)}; nh=NB//12+2; F=np.zeros((nh,S),np.float32)
    for f in glob.glob('/workspace/overhaul/funding/*.csv'):
        s=os.path.basename(f).rsplit('-',2)[0]
        if s not in col: continue
        dd=pd.read_csv(f); ti=((dd.iloc[:,0].values-t0)//3600000).astype(int); ok=(ti>=0)&(ti<nh)
        np.add.at(F[:,col[s]],ti[ok],dd.iloc[:,-1].values[ok])
    return np.cumsum(F,0)
FC=load_fc(); print('feats done',flush=True)
@numba.njit(cache=True)
def sim2(o,h,l,c,i,d,sl,tp,maxb,maker):
    """signal on bar i close. taker: enter at o[i+1]. maker: limit at c[i], valid during bar i+1 only.
    returns (exit bar, gross return, exit kind 0=stop/time 1=target, -1=no fill)"""
    n=len(o); j=i+1
    if j>=n or not (o[j]>0): return -1,0.0,-1
    if maker:
        lim=c[i]
        if d==1:
            if o[j]<=lim: e=o[j]
            elif l[j]<=lim: e=lim
            else: return -1,0.0,-1
            if l[j]<=e*(1-sl): return j,-sl,0   # conservative: stop also inside the fill bar
        else:
            if o[j]>=lim: e=o[j]
            elif h[j]>=lim: e=lim
            else: return -1,0.0,-1
            if h[j]>=e*(1+sl): return j,-sl,0
        k=j+1
    else:
        e=o[j]; k=j
    stop=e*(1-d*sl); tgt=e*(1+d*tp)
    while k<n and k<j+maxb:
        if not (c[k]>0): return k-1,(c[k-1]/e-1)*d,0
        if d==1:
            if o[k]<=stop: return k,o[k]/e-1,0
            if l[k]<=stop: return k,stop/e-1,0
            if h[k]>=tgt: return k,max(tgt,o[k])/e-1,1
        else:
            if o[k]>=stop: return k,1-o[k]/e,0
            if h[k]>=stop: return k,1-stop/e,0
            if l[k]<=tgt: return k,1-min(tgt,o[k])/e,1
        k+=1
    k=min(k,n-1); return k,(c[k]/e-1)*d,0
TAKER=0.0004; MAKER=0.0002; SLIP=0.0008
def cost(maker,kind):
    ent=MAKER if maker else TAKER+SLIP
    ex=MAKER if (maker and kind==1) else TAKER+SLIP   # maker mode also rests the target as a limit
    return ent+ex
def trades(w,v,r,K,ksl,rr,hold,maker,side='both',name='W5',hours=None):
    um=(RK>0)&(RK<=K)
    base=um&(VR>=v)&(RUN>=(220 if F_<12 else 100))&np.isfinite(ATR)
    if hours is not None:
        hr=((np.arange(NB)*STEP+t0)//3600000)%24; base&=np.isin(hr,hours)[:,None]
    Ls=base&(LW>=w)&(RSI<=50-r)&(POS>=0.5); Ss=base&(UW>=w)&(RSI>=50+r)&(POS<=0.5)
    if side=='long': Ss[:]=False
    out=[]; maxb=int(hold*60000//STEP)
    for dd,Mk in ((1,Ls),(-1,Ss)):
        ii,jj=np.nonzero(Mk); order=np.lexsort((ii,jj)); busy={}
        for i,j in zip(ii[order],jj[order]):
            if busy.get(j,-1)>=i: continue
            sl=min(max(ksl*float(ATRP[i,j]),0.005),0.08); tp=sl*rr if rr>0 else 10.0
            k,g,kind=sim2(O[:,j],H[:,j],L[:,j],C[:,j],i,dd,sl,tp,maxb,maker)
            if k<0: continue
            busy[j]=k
            ha=((i+1)*STEP)//3600000+1; hb=((k+1)*STEP)//3600000
            fund=float(FC[hb-1,j]-FC[ha-1,j])*dd if hb>ha and ha>0 else 0.0
            net=g-cost(maker,kind)
            out.append((t0+(i+1)*STEP,t0+(k+1)*STEP,SY[j],dd,net,sl,fund,name,str(F_),float(np.nan_to_num(VR[i,j]))))
    out.sort(key=lambda x:(x[0],-x[9])); return out
