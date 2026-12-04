# parity: live pdesk strategy code vs r8 backtest signals on the same historical 15m bars
import sys,os,pickle,random; sys.path.insert(0,'/workspace/overhaul/r8'); sys.path.insert(0,'/home/box/ahh-ops/grok-desk/pdesk')
import numpy as np
from lib8 import *
import strats
def bars(j,i):
    a=max(0,i-498); k=np.arange(a,i+1)
    return np.c_[t0+k*M15,O[a:i+1,j],H[a:i+1,j],L[a:i+1,j],C[a:i+1,j],np.nan_to_num(Q[a:i+1,j])].astype(float)
def check(name,kind,P,trf,n=150):
    tr=pickle.load(open(trf,'rb')); random.seed(0); smp=random.sample(tr,min(n,len(tr)))
    st=strats.REGISTRY[kind]; hit=0
    for t in smp:
        j=SY.index(t[2]); i=(t[0]-t0)//M15-1
        sig=st.signals(dict(top=[t[2]],data={t[2]:bars(j,i)},cfg=P))
        hit+=any(s['side']==t[3] for s in sig)
    # false positives on random universe bars not in the trade list
    keys={(t[2],(t[0]-t0)//M15-1) for t in tr}; U10=umask('hot',P.get('K',10)); fp=0; m=0
    ii,jj=np.nonzero(U10[300:]); idx=random.sample(range(len(ii)),3000)
    for q in idx:
        i=ii[q]+300; j=jj[q]
        if RUN[i,j]<220: continue
        sig=st.signals(dict(top=[SY[j]],data={SY[j]:bars(j,i)},cfg=P)); m+=1
        if sig and (SY[j],i) not in keys: fp+=1
    print(f'{name}: backtest signals reproduced by live code {hit}/{len(smp)}; live-only signals on {m} random non-signal bars: {fp}',flush=True)
check('vel_fade','vel_fade',dict(K=10,k=5,v=4,ksl=3,rr=2,hold_mins=240),'/workspace/overhaul/r8/tr_vel_fade.pkl')
check('pump_fade','pump_fade',dict(K=10,p=0.15,rsi=75,ksl=3,rr=3,hold_mins=720),'/workspace/overhaul/r8/tr_pump_fade.pkl')
