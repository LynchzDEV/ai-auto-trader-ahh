import itertools,pickle,os,numpy as np
from e5 import *
def st(tr,a,b):
    x=[t for t in tr if a<=t[0]<b]; d=(b-a)/86400000
    if not x: return 0,0,0
    net=np.array([t[4]-t[6] for t in x]); return len(x)/d,net.mean(),(net/np.array([t[5] for t in x])).mean()
EX={'A':(3,4,1440),'D':(3,2,720),'C':(2,2,480),'E':(2,3,720)}
WS=(1.5,2.0,2.5,3.0) if F_==1 else (1.5,2.0,2.5)
res={}
for w,v,r,K,ex,mk in itertools.product(WS,(2,3,4,6),(0,5,10),(10,20,30),EX,(0,1)):
    ksl,rr,hold=EX[ex]; tr=trades(w,v,r,K,ksl,rr,hold,mk)
    i=st(tr,*IS); o=st(tr,*OOS); res[(w,v,r,K,ex,mk)]=(i,o)
    print(f'agg{F_} w{w} v{v} r{r} K{K} {ex} {"maker" if mk else "taker"} | IS {i[0]:5.1f}/d {100*i[1]:+.3f}% R{i[2]:+.3f} | OOS {o[0]:5.1f}/d {100*o[1]:+.3f}% R{o[2]:+.3f}',flush=True)
pickle.dump(res,open(f'grid5_agg{F_}.pkl','wb')); print('done')
