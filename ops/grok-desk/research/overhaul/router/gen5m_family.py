# Signal router research (FAMILY set: wick>=2 ATR, vol>=5x, top-40; live legs flagged, rest leg='family', no one-per-coin here): regenerate live-c's 5m native legs (W5_strict_x2 wick>=3 ATR, W5_wick_fade wick>=2.5 ATR; vol>=10x 20-bar avg,
# RSI14 >=60 short / <=40 long, close in the opposite half; scanner top-20; SL 4 ATR (clamped 0.5-8%), TP 2R, hold 480m, stop-first)
# on the pass 33 1m panel, with entry-time features for pattern matching. One position per coin. BACKTEST only, not live.
import numpy as np, pandas as pd, json, numba, pickle
from multiprocessing import Pool
D='/workspace/pass33dec/at10/'
meta=json.load(open(D+'meta.json')); SY=meta['syms']; T0=meta['T0']
P=None; RK=None; BTC=None
def init():
    global P,RK,BTC
    P=np.load(D+'P.npy',mmap_mode='r'); RK=np.load(D+'rank.npy',mmap_mode='r')
    BTC=pd.Series(np.asarray(P[3,SY.index('BTCUSDT')]).astype(np.float64)).ffill().values
def wil(x,n): return pd.Series(x).ewm(alpha=1/n,adjust=False).mean().values
@numba.njit(cache=True)
def sim(o,h,l,c,j,d,sl,tp,maxb,thr):
    n=len(o); e=o[j]
    if not (e>0): return -1,0.0,2
    stop=e*(1-d*sl); tgt=e*(1+d*tp); k=j
    while k<n and k<j+maxb:
        if not (c[k]>0): return k-1,(c[k-1]/e-1)*d,2
        if d==1:
            if o[k]<=stop: return k,o[k]/e-1,0
            if l[k]<=stop: return k,stop/e-1,0
            if h[k]>=tgt*(1+thr): return k,tgt/e-1,1
        else:
            if o[k]>=stop: return k,1-o[k]/e,0
            if h[k]>=stop: return k,1-stop/e,0
            if l[k]<=tgt*(1-thr): return k,1-tgt/e,1
        k+=1
    k=min(k,n-1); return k,(c[k]/e-1)*d,2
def sym(j):
    N=5; T=P.shape[2]; nb=T//N
    A=lambda k: np.asarray(P[k,j,:nb*N]).astype(np.float64).reshape(nb,N)
    o=A(0)[:,0]; h=np.nanmax(A(1),1); l=np.nanmin(A(2),1); c=A(3)[:,-1]; q=np.nansum(A(4),1)
    valid=np.isfinite(c)&(c>0)&np.isfinite(o)&np.isfinite(h)&np.isfinite(l)
    if valid.sum()<300: return []
    cc=pd.Series(np.where(valid,c,np.nan)).ffill().values; hh=np.where(valid,h,cc); ll=np.where(valid,l,cc); oo=np.where(valid,o,cc); qq=np.where(valid,q,0.0)
    pc=np.r_[cc[0],cc[:-1]]; tr=np.maximum(hh-ll,np.maximum(abs(hh-pc),abs(ll-pc))); dd=np.diff(cc,prepend=cc[0])
    atr=wil(tr,14); rsi=100-100/(1+wil(np.maximum(dd,0),14)/np.maximum(wil(np.maximum(-dd,0),14),1e-12))
    vma=pd.Series(qq).rolling(20).mean().shift(1).values; vr=qq/np.maximum(vma,1)
    run=pd.Series(valid.astype(float)).rolling(220).sum().values>=220
    ci=(np.arange(nb)+1)*N-1  # last minute of bar
    rk=np.asarray(RK[j])[ci]
    lw=(np.minimum(oo,cc)-ll)/np.maximum(atr,1e-12); uw=(hh-np.maximum(oo,cc))/np.maximum(atr,1e-12)
    rng=np.maximum(hh-ll,1e-12); cpos=(cc-ll)/rng
    base=run&valid&(atr>0)&(rk>0)&(rk<=40)&(ci+2<T)&(vr>=5)
    lng=base&(lw>=2.0)&(rsi<=40)&(cpos>=0.5); sht=base&(uw>=2.0)&(rsi>=60)&(cpos<=0.5)
    m=lng^sht
    o1,h1,l1,c1=[np.asarray(P[k,j]).astype(np.float64) for k in range(4)]
    c1f=pd.Series(c1).ffill().values
    out=[]; busy=-1
    for b in np.nonzero(m)[0]:
        i=int(ci[b]); d=1 if lng[b] else -1
        wk=lw[b] if d==1 else uw[b]
        atrp=atr[b]/cc[b]; sl=min(max(4*atrp,0.005),0.08)
        k,g,ex=sim(o1,h1,l1,c1,i+1,d,sl,2*sl,480,0.0002)
        if k<0: continue
        bt=BTC[i]; b7=BTC[i-10080] if i>=10080 else np.nan
        c24=c1f[i-1440] if i>=1440 else np.nan
        out.append(dict(Ts=T0+(i+1)*60000,Te=T0+(k+1)*60000,sym=SY[j],d=d,leg=('W5_strict' if wk>=3 else 'W5_wick') if (wk>=2.5 and vr[b]>=10 and rk[b]<=20) else 'family',g=g,sl=sl,ex=ex,
            wick=wk,vr=vr[b],rsi=rsi[b],atrp=atrp*100,rank=int(rk[b]),cpos=cpos[b],btc7=(bt/b7-1)*100 if b7>0 else np.nan,
            chg24=(c1f[i]/c24-1)*100 if c24>0 else np.nan,hour=int(((i+1)//60)%24)))
    return out
if __name__=='__main__':
    with Pool(4,initializer=init) as pool: R=pool.map(sym,range(len(SY)),chunksize=4)
    df=pd.DataFrame([r for x in R for r in x]).sort_values('Ts').reset_index(drop=True)
    pickle.dump(df,open('sig5m_family.pkl','wb'))
    print(len(df), df.leg.value_counts().to_dict(), df.d.value_counts().to_dict())
    COST=0.0024; df['R']=(df.g-COST)/df.sl
    df['mon']=pd.to_datetime(df.Ts,unit='ms').dt.to_period('M')
    print(df.groupby(['mon']).agg(n=('R','size'),win=('R',lambda r:(r>0).mean()),avgR=('R','mean')).to_string())
    print(df.groupby(['leg','d']).agg(n=('R','size'),win=('R',lambda r:(r>0).mean()),avgR=('R','mean')).to_string())
