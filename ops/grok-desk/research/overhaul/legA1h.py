import sys,numpy as np,pandas as pd; sys.path.insert(0,'.')
import wick1h as W
from wick1h import *
# recompute hot score universe from 1h panel (trailing 24h), point in time, top-K
q24=pd.DataFrame(np.nan_to_num(QV)).rolling(24).sum().values
hi24=pd.DataFrame(Hh).rolling(24).max().values; lo24=pd.DataFrame(L).rolling(24).min().values
c24=np.vstack([np.full((24,S),np.nan),C[:-24]])
with np.errstate(all='ignore'):
    sc=0.5*(hi24/lo24-1)*100+0.3*np.abs(C/c24-1)*100+3*np.log10(q24/1e6)
sc=np.where((q24>=1e7)&OKCOL[None,:]&np.isfinite(C),sc,-np.inf); sc=np.nan_to_num(sc,nan=-np.inf)
rk=np.argsort(np.argsort(-sc,axis=1),axis=1)+1
for K in (10,20,30,50): W.MASKS[f'hot{K}r']=(rk<=K)&np.isfinite(sc)&(sc>-np.inf)
def show(name,r,ent,win,a=MI[3],b=N):
    st=stats(r,a=a,b=b); m=(ent>=a)&(ent<b)
    print(f"{name:48s} ret {st['ret']*100:7.1f}% mdd {st['mdd']*100:5.1f}% cal {st['cal']:5.2f} n {m.sum():4d} tpd {m.sum()/((b-a)/24):.2f} win {win[m].mean()*100:4.1f}% worst {st['worst']*100:6.1f}% months {[round(x*100,1) for x in st['months']]}")
print("overlap hot10 json vs recomputed hot10r:", (W.MASKS['hot10']&W.MASKS['hot10r']).sum()/W.MASKS['hot10'].sum())
A=dict(w=2.5,v=4,r=5,side='both',ksl=3,rr=4,hold=24)
for U_ in ('hot10','hot10r','hot20r','hot30r','hot50r'):
    for cost in (0.0024,0.004):
        p=dict(A,U=U_); r,e,w=run(p,cost=cost)
        show(f"legA@1h {U_} cost {cost}  Apr-Jun",r,e,w,a=0,b=MI[3]); show(f"legA@1h {U_} cost {cost}  Jul-Nov",r,e,w)
        if U_ in ('hot10','hot20r') and cost==0.0024: np.save(f'legA1h_{U_}.npy',r)
