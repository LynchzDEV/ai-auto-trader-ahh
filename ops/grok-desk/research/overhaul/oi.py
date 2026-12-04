import numpy as np,pandas as pd,glob,os,sys
sys.path.insert(0,'.'); from lib import T,col,N,S,Hms
OI=np.full((N,S),np.nan); TOP=np.full((N,S),np.nan)
for f in glob.glob('/workspace/ahh-bt/data/metrics/*.csv'):
    s=os.path.basename(f).rsplit('-',3)[0]
    if s not in col: continue
    try: d=pd.read_csv(f)
    except Exception: continue
    ts=pd.to_datetime(d.create_time).values.astype('datetime64[ms]').astype(np.int64)
    m=(ts%Hms)==0; ti=((ts[m]-T[0])//Hms).astype(int)-1   # value at hour boundary = state at close of hour ti
    ok=(ti>=0)&(ti<N)
    OI[ti[ok],col[s]]=d.sum_open_interest_value.values[m][ok]
    TOP[ti[ok],col[s]]=d.count_long_short_ratio.values[m][ok]
np.savez('oi.npz',OI=OI,LS=TOP); print(np.isfinite(OI).sum())
