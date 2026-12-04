import numpy as np, pandas as pd, glob, os, json
H=3600000
files=sorted(f for f in glob.glob("/workspace/ahh-bt/data/1h/*.csv"))
t0=1775001600000  # 2026-04-01
t1=1796083200000  # 2026-12-01
T=np.arange(t0,t1,H); n=len(T)
syms=sorted(set(os.path.basename(f).rsplit("-",2)[0] for f in files))
idx={s:i for i,s in enumerate(syms)}
O=np.full((n,len(syms)),np.nan);Hh=O.copy();L=O.copy();C=O.copy();QV=O.copy();TB=O.copy()
for f in files:
    s=os.path.basename(f).rsplit("-",2)[0]
    d=pd.read_csv(f)
    if not str(d.columns[0]).startswith("open"):
        d=pd.read_csv(f,header=None,names=["open_time","open","high","low","close","volume","close_time","quote_volume","count","taker_buy_volume","taker_buy_quote_volume","ignore"])
    ti=((d.open_time.values-t0)//H).astype(int); ok=(ti>=0)&(ti<n); ti=ti[ok]; j=idx[s]
    O[ti,j]=d.open.values[ok];Hh[ti,j]=d.high.values[ok];L[ti,j]=d.low.values[ok];C[ti,j]=d.close.values[ok];QV[ti,j]=d.quote_volume.values[ok];TB[ti,j]=d.taker_buy_quote_volume.values[ok]
np.savez_compressed("p1h.npz",T=T,syms=np.array(syms),O=O,H=Hh,L=L,C=C,QV=QV,TB=TB)
print(n,len(syms))
