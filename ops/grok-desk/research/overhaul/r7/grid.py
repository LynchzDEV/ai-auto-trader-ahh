import sys,os,itertools,pickle,time; sys.path.insert(0,'/workspace/overhaul/r3'); os.chdir('/workspace/overhaul/r3')
import numpy as np, eng
from eng import leg_trades15, IS, OOS
eng._cache.clear() if hasattr(eng,'_cache') else None
C2=0.0024
rows=[]; ALL={}
EX={'A':dict(ksl=3,rr=4,ta=0,td=0,hold_min=1440),'C':dict(ksl=2,rr=2,ta=0,td=0,hold_min=480),'D':dict(ksl=3,rr=2,ta=0,td=0,hold_min=720)}
def st(tr,a,b):
    x=[t for t in tr if a<=t[0]<b]; d=(b-a)/86400000
    if not x: return 0,0,0
    net=np.array([t[4]-C2-t[6] for t in x]); return len(x)/d, net.mean(), (net/np.array([t[5] for t in x])).mean()
for tf in ('15m','1h'):
    for w,v,r,K,ex in itertools.product((1.0,1.5,2.0,2.5),(1.5,2,3,4),(0,5,10),(10,20,40,80),('A','C','D')):
        p=dict(name='x',w=w,v=v,r=r,side='both',minbars=220 if tf=='15m' else 100,**EX[ex])
        tr=leg_trades15(tf,p,K,0); eng._cache.clear()
        i=st(tr,*IS); o=st(tr,*OOS)
        rows.append((tf,w,v,r,K,ex)+i+o)
        print(f'{tf} w{w} v{v} r{r} K{K} {ex} | IS {i[0]:5.1f}/d {100*i[1]:+.3f}% R{i[2]:+.3f} | OOS {o[0]:5.1f}/d {100*o[1]:+.3f}% R{o[2]:+.3f}',flush=True)
pickle.dump(rows,open('/workspace/overhaul/r7/grid.pkl','wb')); print('done')
