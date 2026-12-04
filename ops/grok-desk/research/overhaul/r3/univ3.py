import numpy as np,pandas as pd,json,datetime as dt,sys
sys.path.insert(0,'/workspace/overhaul')
z=np.load('/workspace/overhaul/p1h.npz'); T=z['T']; SY=[str(s) for s in z['syms']]; C=z['C'];H=z['H'];L=z['L'];QV=z['QV']
N,S=C.shape
wd=np.array([dt.datetime.fromtimestamp(t/1000,dt.timezone.utc).weekday() for t in T])
with np.errstate(all='ignore'): r=np.nanmean(QV[wd>=5],0)/np.nanmean(QV[wd<5],0)
TRADFI=np.nan_to_num(r)<0.35
bad=np.array([s in ("USDCUSDT","BTCDOMUSDT","FDUSDUSDT","USDEUSDT") for s in SY])
q24=pd.DataFrame(np.nan_to_num(QV)).rolling(24).sum().values
hi24=pd.DataFrame(H).rolling(24).max().values; lo24=pd.DataFrame(L).rolling(24).min().values
c24=np.vstack([np.full((24,S),np.nan),C[:-24]])
with np.errstate(all='ignore'):
    sc=0.5*(hi24/lo24-1)*100+0.3*np.abs(C/c24-1)*100+3*np.log10(q24/1e6)
sc=np.where((q24>=1e7)&~bad[None,:]&np.isfinite(C),sc,-np.inf); sc=np.nan_to_num(sc,nan=-np.inf)
HOTR=(np.argsort(np.argsort(-sc,axis=1),axis=1)+1).astype(np.int16); HOTR[~np.isfinite(sc)]=0
# hot rank excluding tradfi
sc2=np.where(TRADFI[None,:],-np.inf,sc)
HOTX=(np.argsort(np.argsort(-sc2,axis=1),axis=1)+1).astype(np.int16); HOTX[~np.isfinite(sc2)]=0
q168=pd.DataFrame(np.nan_to_num(QV)).rolling(168).sum().values
sl=np.where(~TRADFI[None,:]&~bad[None,:]&np.isfinite(C)&(q168>0),q168,-1)
LIQ=(np.argsort(np.argsort(-sl,axis=1),axis=1)+1).astype(np.int16); LIQ[sl<=0]=0
np.savez_compressed('ranks.npz',HOTR=HOTR,HOTX=HOTX,LIQ=LIQ,TRADFI=TRADFI)
need=set()
for t in range(N):
    ym=dt.datetime.fromtimestamp(T[t]/1000,dt.timezone.utc).strftime('%Y-%m')
    for j in np.nonzero(((HOTR[t]>0)&(HOTR[t]<=50))|((HOTX[t]>0)&(HOTX[t]<=50))|((LIQ[t]>0)&(LIQ[t]<=30)))[0]: need.add((SY[j],ym))
json.dump(sorted(need),open('need.json','w')); print(len(need),'symbol-months; tradfi count',TRADFI.sum())
# backtest hot10 composition vs live
h10=(HOTR>0)&(HOTR<=10)
print('backtest hot10 share tradfi (Jul-Nov):',round((h10&TRADFI[None,:])[2928:].sum()/h10[2928:].sum(),3))
