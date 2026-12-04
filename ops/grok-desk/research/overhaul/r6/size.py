import sys,pickle; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np
from lite import port,OOS,IS,MON
A=pickle.load(open('exits.pkl','rb')); B=pickle.load(open('exits2.pkl','rb'))
def L(tr,k): return [t[:7]+(k,)+t[8:] for t in tr]
legs={'T5cur':L(A[('T5','cur pct1.5/0.8 tp3R')],'T5'),'W5cur':L(A[('W5','cur r1/0.7 noTP')],'W5'),'W15cur':L(A[('W15','cur r1/0.7 noTP')],'W15'),
 'T5tp1R':L(A[('T5','TP1R only')],'T5'),'T5tp2R':L(A[('T5','TP2R only')],'T5'),'T15tp2R':L(B[('T15',2,'TP2R')],'T15'),'W5tp2R':L(B[('W5m',2.5,4,'TP2R')],'W5')}
sets={'current (T5+W5+W15)':['T5cur','W5cur','W15cur'],'T5 TP1R + W5 TP2R':['T5tp1R','W5tp2R'],'T5 TP2R + W5 TP2R':['T5tp2R','W5tp2R'],
 'T15 TP2R + W5 TP2R':['T15tp2R','W5tp2R'],'T5 TP1R + T15 TP2R + W5 TP2R':['T5tp1R','T15tp2R','W5tp2R']}
for nm,ks in sets.items():
    tr=sorted([t for k in ks for t in legs[k]],key=lambda x:(x[0],-x[9])); keys={t[7] for t in tr}
    msl=np.median([t[5] for t in tr])
    for risk in (0.001,0.0025,0.005,0.01):
        for mp in (5,10,20):
            kw=dict(maxpos=mp,cap={k:mp for k in keys},mm=0.25,lev=20,dl=0.2,dd=0.6)
            r=[port(tr,{k:risk for k in keys},start=a,end=b,**kw) for a,b in (IS,OOS)]
            print(f'{nm:30s} risk {risk*100:.2f}% slots {mp:2d} ~${1000*risk/msl:4.0f}/trade | IS {100*r[0]["ret"]:+6.1f}% dd {100*r[0]["mdd"]:3.0f}% {r[0]["tpd"]:5.1f}/d {"KILL" if r[0]["killed"] else "    "} | OOS {100*r[1]["ret"]:+6.1f}% dd {100*r[1]["mdd"]:3.0f}% {r[1]["tpd"]:5.1f}/d {"KILL" if r[1]["killed"] else ""} wOOS {min(r[1]["months"])*100:+.0f}%',flush=True)
