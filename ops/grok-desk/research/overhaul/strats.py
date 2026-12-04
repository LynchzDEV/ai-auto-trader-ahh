import numpy as np, pandas as pd, numba, itertools, sys
sys.path.insert(0,'.')
from lib import *
_oi=np.load('oi.npz'); OI=_oi['OI']
def roll_sum(x,n): 
    c=np.cumsum(np.nan_to_num(x),0); o=np.zeros_like(c); o[n:]=c[n:]-c[:-n]; o[:n]=np.nan; return o
VOL=pd.DataFrame(R).rolling(168,min_periods=100).std().values
BTC=col['BTCUSDT']
def UN(n): return (U>0)&(U<=n)&np.isfinite(C)
def xs(score,mask,k,H,G=2.0,volw=0,exclude=None):
    W=np.zeros((N,S)); cur=np.zeros(S)
    for t in range(N):
        if t%H==0:
            m=mask[t]&np.isfinite(score[t])
            if exclude is not None: m[exclude]=False
            idx=np.nonzero(m)[0]
            cur=np.zeros(S)
            if len(idx)>=2*k:
                o=idx[np.argsort(score[t,idx])]
                lo,hi=o[:k],o[-k:]
                for side,ii in ((1,hi),(-1,lo)):
                    if volw:
                        iv=1/np.nan_to_num(VOL[t,ii],nan=1.0).clip(1e-4); w=iv/iv.sum()
                    else: w=np.ones(k)/k
                    cur[ii]=side*G/2*w
        else:
            cur=np.where(np.isfinite(C[t]),cur,0.0)
        W[t]=cur
    return W
def f_xsmom(p):
    sc=np.full((N,S),np.nan); L_=p['L']; sc[L_:]=LC[L_:]-LC[:-L_]
    return xs(sc,UN(p['N']),p['k'],p['H'],volw=p['volw'])
def f_xsrev(p):
    sc=np.full((N,S),np.nan); L_=p['L']; sc[L_:]=-(LC[L_:]-LC[:-L_])
    return xs(sc,UN(p['N']),p['k'],p['H'],volw=p['volw'])
def f_carry(p):
    fs=roll_sum(F,p['L'])
    sc=-p['sign']*fs
    return xs(sc,UN(p['N']),p['k'],p['H'],volw=p['volw'])
_beta=None
def beta():
    global _beta
    if _beta is None:
        rb=pd.Series(R[:,BTC]); df=pd.DataFrame(R)
        cov=df.rolling(168,min_periods=100).cov(rb); var=rb.rolling(168,min_periods=100).var()
        _beta=(cov.values/var.values[:,None])
    return _beta
def f_resid(p):
    b=np.nan_to_num(beta()); res=R-b*R[:,[BTC]]
    rs=roll_sum(res,p['L']); sd=pd.DataFrame(res).rolling(168,min_periods=100).std().values
    sc=-rs/(sd*np.sqrt(p['L']))
    W=xs(sc,UN(p['N']),p['k'],p['H'],exclude=[BTC])
    W[:,BTC]-= (W*b).sum(1)
    return W
@numba.njit(cache=True)
def _brk(C,Hh,L,mask,hi,lo,xhi,xlo,sqok,wpos,side):
    n,s=C.shape; W=np.zeros((n,s))
    for j in range(s):
        pos=0
        for t in range(1,n):
            c=C[t,j]
            if not np.isfinite(c): pos=0; continue
            if pos==1 and c<xlo[t,j]: pos=0
            elif pos==-1 and c>xhi[t,j]: pos=0
            if pos==0 and mask[t,j] and sqok[t,j]:
                if c>hi[t,j] and side>=0: pos=1
                elif c<lo[t,j] and side<=0: pos=-1
            if pos!=0: W[t,j]=pos*wpos[t,j]
    return W
def f_tsbrk(p):
    Lb=p['L']; df=pd.DataFrame(Hh); dl=pd.DataFrame(L)
    hi=df.rolling(Lb).max().shift(1).values; lo=dl.rolling(Lb).min().shift(1).values
    xhi=df.rolling(Lb//2).max().shift(1).values; xlo=dl.rolling(Lb//2).min().shift(1).values
    width=(hi-lo)/C
    if p['sq']>0:
        mw=pd.DataFrame(width).rolling(720,min_periods=300).mean().values; sqok=np.nan_to_num(width<p['sq']*mw).astype(bool)
    else: sqok=np.ones((N,S),bool)
    wpos=np.nan_to_num(np.minimum(0.004/VOL,0.4))
    W=_brk(C,Hh,L,UN(p['N']),np.nan_to_num(hi,nan=1e18),np.nan_to_num(lo,nan=-1),np.nan_to_num(xhi,nan=1e18),np.nan_to_num(xlo,nan=-1),sqok,wpos,p['side'])
    g=np.abs(W).sum(1); sc=np.where(g>2.0,2.0/np.maximum(g,1e-9),1.0); return W*sc[:,None]
@numba.njit(cache=True)
def _evt(Lsig,Ssig,hold,wt,maxpos,Cok,C,sl):
    n,s=Lsig.shape; W=np.zeros((n,s)); left=np.zeros(s,np.int64); sd=np.zeros(s); ep=np.zeros(s)
    for t in range(n):
        npos=0
        for j in range(s):
            if left[j]>0:
                if not Cok[t,j]: left[j]=0; continue
                left[j]-=1
                if sl>0 and sd[j]*(C[t,j]/ep[j]-1)<-sl: left[j]=0
                if left[j]>0: npos+=1
        for j in range(s):
            if left[j]==0 and npos<maxpos and Cok[t,j]:
                if Lsig[t,j]: left[j]=hold; sd[j]=1.0; npos+=1; ep[j]=C[t,j]
                elif Ssig[t,j]: left[j]=hold; sd[j]=-1.0; npos+=1; ep[j]=C[t,j]
        for j in range(s):
            if left[j]>0: W[t,j]=sd[j]*wt
    return W
def f_oi(p):
    with np.errstate(all='ignore'):
        r4=np.full((N,S),np.nan); r4[4:]=LC[4:]-LC[:-4]
        o4=np.full((N,S),np.nan); o4[4:]=OI[4:]/OI[:-4]-1
    X,Y=p['X'],p['Y']; m=HOT&np.isfinite(r4)&np.isfinite(o4)
    if p['mode']=='fade': Ls=m&(r4<-X)&(o4<-Y); Ss=m&(r4>X)&(o4<-Y)
    else: Ls=m&(r4>X)&(o4>Y); Ss=m&(r4<-X)&(o4>Y)
    return _evt(Ls,Ss,p['hold'],0.5,4,np.isfinite(C),np.nan_to_num(C,nan=1.0),p['sl'])
def grid(d): 
    ks=list(d); return [dict(zip(ks,v)) for v in itertools.product(*d.values())]
FAMS=dict(
 xsmom=(f_xsmom,grid(dict(L=[24,48,96,168,336],H=[4,8,24],k=[3,5,10],N=[20,40],volw=[0,1]))),
 xsrev=(f_xsrev,grid(dict(L=[1,2,4,8,24],H=[1,2,4,8],k=[3,5,10],N=[20,40],volw=[0,1]))),
 carry=(f_carry,grid(dict(L=[8,24,72],H=[8,24],k=[3,5,10],N=[20,40],volw=[0,1],sign=[1,-1]))),
 resid=(f_resid,grid(dict(L=[2,4,8,24],H=[1,4,8],k=[3,5],N=[20,40]))),
 tsbrk=(f_tsbrk,grid(dict(L=[24,48,96,168],N=[20,40],sq=[0,0.7,0.5],side=[1,0]))),
 oiflow=(f_oi,grid(dict(X=[0.03,0.05,0.08],Y=[0.02,0.04,0.08],hold=[2,4,8,24],mode=['fade','cont'],sl=[0,0.06,0.12]))),
)
