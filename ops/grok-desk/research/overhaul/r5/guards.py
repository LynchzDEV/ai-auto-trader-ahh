import sys,os; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np, pandas as pd, old
from lite import OOS,IS,port
r=np.load('/workspace/overhaul/r3/ranks.npz'); s1=[str(s) for s in np.load('/workspace/overhaul/p1h.npz')['syms']]
TRAD=np.array([bool(r['TRADFI'][s1.index(s)]) if s in s1 else False for s in old.SY5])
print('tradfi symbols in 5m universe:',[s for s,t in zip(old.SY5,TRAD) if t][:40],flush=True)
orig=old.signals
def mk(F):
    c=F['P']['c']
    with np.errstate(all='ignore'):
        sl_l=np.maximum((c-F['swl'])/c,0.03); sl_s=np.maximum((F['swh']-c)/c,0.03)
        tp_l=(F['hi'][48]-c)/c; tp_s=(c-F['lo'][48])/c
        G={'spread':(F['spread']>=0.003,)*2,
           'volume':(F['vr']>=1.0,)*2,
           'fomo':((F['hi'][48]-c)/c>0.01,(c-F['lo'][48])/c>0.01),
           'rr':(tp_l>=3*sl_l,tp_s>=3*sl_s)}
    return G
SZ=dict(maxpos=3,mm=0.15,lev=20,dd=0.4)
for tf in ('15m','5m'):
    F=old.build(tf); G=mk(F)
    for oi in (True,False):
      for gset in ([],['spread'],['volume'],['fomo'],['rr'],['spread','volume','fomo'],['spread','volume','fomo','rr']):
        for trad in ('incl','excl'):
            def sig(F_,p,gset=gset,trad=trad):
                L,S=orig(F_,p)
                for g in gset: L=L&G[g][0]; S=S&G[g][1]
                if trad=='excl': L=L&~TRAD[None,:]; S=S&~TRAD[None,:]
                return L,S
            old.signals=sig
            p=dict(N=20,v=2.0,ext=3.0,mat=36,oi=oi,types='bps',side='both',ta=0.015,td=0.008)
            tr=old.trades(F,p,tf)
            out=[]
            for nm,(a,b) in (('AJ',IS),('JN',OOS)):
                x=[t for t in tr if a<=t[0]<b]
                net=np.array([t[4]-0.0024-t[6] for t in x]) if x else np.array([0.0])
                pr=port(tr,{'old':0.015},start=a,end=b,**SZ)
                out.append(f"{nm} n {len(x):5d} net/trade {100*net.mean():+.3f}% port {100*pr['ret']:+.1f}% dd {100*pr['mdd']:.0f}% {'KILLED' if pr['killed'] else ''}")
            print(tf,'OI' if oi else 'noOI',f"{'+'.join(gset) or 'no guards':28s}",trad,' | '.join(out),flush=True)
    old.signals=orig
