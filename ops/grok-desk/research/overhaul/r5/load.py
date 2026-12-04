# build 5m panel (hot-universe symbol-months) + 5m OI from data.binance.vision metrics
import numpy as np,pandas as pd,glob,os,json,pickle
D='/workspace/ahh-bt/data'
t0=1775001600000; M5=300000; t1=1780272000000+30*86400000  # Apr1 .. ~Dec1
T1=int(pd.Timestamp('2026-12-01',tz='UTC').timestamp()*1000); N=(T1-t0)//M5
files=sorted(glob.glob(D+'/5m/*.csv')); syms=sorted({os.path.basename(f).rsplit('-',2)[0] for f in files}); col={s:i for i,s in enumerate(syms)}; S=len(syms)
A={k:np.full((N,S),np.nan,np.float32) for k in 'ohlcq'}
for f in files:
    s=os.path.basename(f).rsplit('-',2)[0]
    first=open(f).readline(); d=pd.read_csv(f,header=0 if first.startswith('open_time') else None)
    v=d.values; ti=((v[:,0].astype(np.int64)-t0)//M5).astype(int); ok=(ti>=0)&(ti<N)
    for k,c in zip('ohlcq',(1,2,3,4,7)): A[k][ti[ok],col[s]]=v[ok,c]
OI=np.full((N,S),np.nan,np.float32)
for f in glob.glob(D+'/metrics/*.csv'):
    s=os.path.basename(f).rsplit('-',3)[0]
    if s not in col: continue
    try: d=pd.read_csv(f)
    except Exception: continue
    ts=pd.to_datetime(d.create_time).values.astype('datetime64[ms]').astype(np.int64)
    ti=((ts-t0)//M5).astype(int)-1   # value stamped at t = state at close of bar t-5m
    ok=(ti>=0)&(ti<N); OI[ti[ok],col[s]]=d.sum_open_interest_value.values[ok]
uni=json.load(open(D+'/universe_1h.json'))
U=np.zeros(((N*M5)//3600000+1,S),bool)
for k,v in uni.items():
    h=(int(k)-t0)//3600000
    if 0<=h<U.shape[0]:
        for s in v:
            if s in col: U[h,col[s]]=True
np.savez('p5.npz',syms=np.array(syms),OI=OI,U=U,**A)
print(N,S,'5m finite',np.isfinite(A['c']).mean().round(3),'OI finite where in-universe',np.isfinite(OI[np.repeat(U,12,0)[:N]]).mean().round(3))
