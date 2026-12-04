import numpy as np,pandas as pd,glob,os
t0=1775001600000; t1=1796083200000; M=900000
NB=(t1-t0)//M
files=sorted(glob.glob('k15/*.csv'))
syms=sorted(set(os.path.basename(f).rsplit('-',2)[0] for f in files)); col={s:i for i,s in enumerate(syms)}
A={k:np.full((NB,len(syms)),np.nan,np.float32) for k in 'ohlcq'}
for f in files:
    s=os.path.basename(f).rsplit('-',2)[0]
    d=pd.read_csv(f)
    if not str(d.columns[0]).startswith('open'):
        d=pd.read_csv(f,header=None); d.columns=['open_time','open','high','low','close','volume','close_time','quote_volume','count','tbv','tbq','ignore']
    i=((d.open_time.values-t0)//M).astype(int); ok=(i>=0)&(i<NB); i=i[ok]; j=col[s]
    for k,c in zip('ohlcq',['open','high','low','close','quote_volume']): A[k][i,j]=d[c].values[ok]
np.savez('p15.npz',syms=np.array(syms),**A); print(NB,len(syms))
