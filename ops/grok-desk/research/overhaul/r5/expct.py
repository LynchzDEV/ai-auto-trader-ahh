import sys; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np, old
from lite import OOS,IS
BASE=dict(N=20,v=2.0,ext=3.0,mat=36,oi=True,types='bp',side='both',ta=0.015,td=0.008)
for tf in ('5m','15m'):
    F=old.build(tf)
    for ty in ('b','p','s','bp'):
        for side in ('both','short'):
            tr=old.trades(F,dict(BASE,types=ty,side=side),tf)
            for nm,(a,b) in (('Apr-Jun',IS),('Jul-Nov',OOS)):
                x=[t for t in tr if a<=t[0]<b]
                if not x: continue
                g=np.array([t[4] for t in x]); f=np.array([t[6] for t in x]); sl=np.array([t[5] for t in x])
                net=g-0.0024-f
                print(tf,ty,side,nm,'n',len(x),'gross/trade %.3f%%'%(100*g.mean()),'net/trade %.3f%%'%(100*net.mean()),'net in R %.3f'%((net/sl).mean()),'win %.2f'%((net>0).mean()),flush=True)
