import sys,os; os.chdir('/workspace/overhaul/r3'); sys.path.insert(0,'/workspace/overhaul/r3')
import numpy as np,pandas as pd,itertools,pickle
import eng; from eng import *
eng.LAG=1
n1=C1.shape[0]; bi=SY.index('BTCUSDT')
def ema(x,n): return pd.DataFrame(x).ewm(span=n,adjust=False).mean().values
E1={n:ema(np.nan_to_num(C1,nan=np.nan),n) for n in (20,50,200)}
BT=C1[:,bi]; BE200=E1[200][:,bi]; BE50=E1[50][:,bi]
REG={'none':np.ones(n1,bool),'btc200':BT<BE200,'btc50_200':(BT<BE200)&(BE50<BE200),
     'btc24':np.r_[np.zeros(24,bool),BT[24:]<BT[:-24]]}
LOWN={n:pd.DataFrame(L1a).rolling(n).min().shift(1).values for n in (24,48,96)}
RET24=np.vstack([np.full((24,S),np.nan),C1[24:]/C1[:-24]-1])
RET4=np.vstack([np.full((4,S),np.nan),C1[4:]/C1[:-4]-1])
def umask1(U):
    kind,K=U
    if kind=='hot':  # RANK15 at the 1h close (15m index 4i+3)
        rk=RANK15[np.clip(np.arange(n1)*4+3,0,NB-1)]
    else:
        rk=LIQ[np.clip(np.arange(n1),0,LIQ.shape[0]-1)]
    return (rk>0)&(rk<=K)
def trades(sig,p,name):
    out=[]; maxb=int(p['hold']//15)
    for i,j in zip(*np.nonzero(sig)):
        jj=(i+1)*4
        if jj>=NB or not np.isfinite(F1['atrp'][i,j]): continue
        sl=min(max(p['ksl']*F1['atrp'][i,j],0.005),0.08); tp=sl*p['rr'] if p['rr']>0 else 10.0
        act=sl*p['ta'] if p['ta']>0 else 0.0; trl=sl*p['td']
        k,r=sim(O[:,j],Hh[:,j],L[:,j],C[:,j],jj,-1,sl,tp,act,trl,maxb)
        if k<0: continue
        ha=jj//4; hb=(k+1)//4
        fund=-(FC[hb-1,j]-FC[ha-1,j]) if (hb>ha and ha>0) else 0.0
        out.append((t0+jj*M15,t0+(k+1)*M15,SY[j],-1,r,sl,fund,'S',name,float(-np.nan_to_num(RET24[i,j]))))
    out.sort(key=lambda x:(x[0],-x[9])); return out
base_ok=(F1['run']>=100)&np.isfinite(F1['atr'])
def breakdown(U,N,v,reg,atrmax):
    s=umask1(U)&base_ok&(C1<LOWN[N])&(F1['vr']>=v)&REG[reg][:,None]&(F1['atrp']<=atrmax)
    return s
def pullback(U,reg):
    # coin downtrend (EMA50<EMA200, close<EMA200), bar pokes above EMA20 and closes back below it, RSI 45-60
    s=umask1(U)&base_ok&(E1[50]<E1[200])&(C1<E1[200])&(H1a>=E1[20])&(C1<E1[20])&(F1['rsi']>=45)&(F1['rsi']<=62)&REG[reg][:,None]
    return s
def xsec(U,reg,m,thr,every):
    um=umask1(U)&base_ok&REG[reg][:,None]
    r=np.where(um&np.isfinite(RET24),RET24,np.inf)
    s=np.zeros_like(um)
    for i in range(0,n1,every):
        o=np.argsort(r[i])[:m]
        for j in o:
            if r[i,j]<thr: s[i,j]=True
    return s
EX={'fast':dict(ksl=2,rr=3,ta=1,td=0.7,hold=480),'trail':dict(ksl=3,rr=0,ta=1,td=1.0,hold=1440),'tp':dict(ksl=2.5,rr=2,ta=0,td=0,hold=720)}
rows=[]
def ev(name,sig,cfg):
    for ex,p in EX.items():
        tr=trades(sig,p,name)
        for nm,(a,b) in (('is',IS),('oos',OOS)):
            pass
        ri=port(tr,{'S':0.01},maxpos=3,cap={'S':3},start=IS[0],end=IS[1]); ro=port(tr,{'S':0.01},maxpos=3,cap={'S':3},start=OOS[0],end=OOS[1])
        rows.append(dict(name=name,cfg=cfg,ex=ex,**{k+'_is':v for k,v in ri.items() if k!='months'},**{k+'_oos':v for k,v in ro.items() if k!='months'}))
for U in (('hot',10),('hot',20),('liq',20),('liq',40)):
    for reg in ('none','btc200','btc50_200','btc24'):
        for N in (24,48):
            for v in (1.0,2.0):
                ev('brk',breakdown(U,N,v,reg,0.03),(U,reg,N,v))
        ev('pb',pullback(U,reg),(U,reg))
        for m,thr,every in ((2,-0.03,4),(3,-0.05,4),(2,-0.05,24)):
            if reg=='none': continue
            ev('xs',xsec(U,reg,m,thr,every),(U,reg,m,thr,every))
    print(U,len(rows),flush=True)
df=pd.DataFrame(rows); df.to_pickle('/workspace/overhaul/r4/short_df.pkl')
