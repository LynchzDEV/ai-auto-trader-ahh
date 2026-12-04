import sys,os,glob; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np,pandas as pd
from lite import sim,t0
z=np.load('/workspace/overhaul/r5/p5.npz'); SY5=[str(s) for s in z['syms']]; U=z['U']
def load_fc(syms,nh):
    col={s:i for i,s in enumerate(syms)}; F=np.zeros((nh+2,len(syms)),np.float32)
    for f in glob.glob('/workspace/overhaul/funding/*.csv'):
        s=os.path.basename(f).rsplit('-',2)[0]
        if s not in col: continue
        d=pd.read_csv(f); ti=((d.iloc[:,0].values-t0)//3600000).astype(int); ok=(ti>=0)&(ti<nh)
        np.add.at(F[:,col[s]],ti[ok],d.iloc[:,-1].values[ok])
    return np.cumsum(F,0),col
FC,col15=load_fc(SY5,len(U))
f32=lambda x:np.asarray(x,np.float32)
def ema(x,n): return f32(pd.DataFrame(x).ewm(span=n,adjust=False,ignore_na=True).mean().values)
def wilder(x,n): return f32(pd.DataFrame(x).ewm(alpha=1/n,adjust=False).mean().values)
def build(tf):
    f={'5m':1,'15m':3}[tf]; step=300000*f
    P={k:z[k] for k in 'ohlcq'}
    if f>1:
        n=P['c'].shape[0]//f; r=lambda x:x[:n*f].reshape(n,f,-1)
        with np.errstate(all='ignore'):
            bad=~np.isfinite(r(P['c'])).all(1)
            P=dict(o=r(P['o'])[:,0].copy(),c=r(P['c'])[:,-1].copy(),h=np.nanmax(r(P['h']),1),l=np.nanmin(r(P['l']),1),q=np.nansum(r(P['q']),1))
        for a in P.values(): a[bad]=np.nan
    o,h,l,c,q=P['o'],P['h'],P['l'],P['c'],P['q']
    e9,e21=ema(c,9),ema(c,21); m=ema(c,12)-ema(c,26); hist=m-ema(m,9); del m
    pc=np.vstack([c[:1],c[:-1]]); tr=np.fmax(h-l,np.fmax(np.abs(h-pc),np.abs(l-pc))); del pc
    atr=wilder(tr,14); del tr
    d=np.nan_to_num(np.diff(c,axis=0,prepend=c[:1])); rsi=f32(100-100/(1+wilder(np.maximum(d,0),14)/np.maximum(wilder(np.maximum(-d,0),14),1e-12))); del d
    with np.errstate(all='ignore'): vr=f32(q/pd.DataFrame(q).rolling(20).mean().shift(1).values)
    swl=f32(pd.DataFrame(l).rolling(10).min().values); swh=f32(pd.DataFrame(h).rolling(10).max().values)
    up=e9>e21; cross=np.zeros(c.shape,np.int16)
    for i in range(1,len(c)): cross[i]=np.where(up[i]!=up[i-1],0,np.minimum(cross[i-1]+1,30000))
    hr=(np.arange(len(c))*step)//3600000; fin=np.isfinite(c); run=np.zeros(c.shape,np.int16)
    for i in range(1,len(c)): run[i]=np.where(fin[i],np.minimum(run[i-1]+1,30000),0)
    um=U[np.clip(hr,0,len(U)-1)]&(run>=60); del run
    with np.errstate(all='ignore'): ext=np.abs(c-e21)/atr
    base=um&(ext<=5)&(vr>=0.4)
    with np.errstate(all='ignore'):
        TL=base&up&(c>e9)&(rsi>50)&(rsi<75)&(hist>0)&(cross<=36)
        TS=base&~up&(c<e9)&(rsi<50)&(rsi>25)&(hist<0)&(cross<=36)
    del e9,e21,hist,ext,cross,base,up
    return dict(P=P,step=step,atr=atr,rsi=rsi,vr=vr,swl=swl,swh=swh,um=um,TL=TL,TS=TS)
