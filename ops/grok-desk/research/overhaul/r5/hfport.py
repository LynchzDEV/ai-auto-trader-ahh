import sys,pickle; sys.path.insert(0,'/workspace/overhaul/r5')
from lite import port,OOS,IS,MON
L=pickle.load(open('hf_legs.pkl','rb'))
def relabel(tr,k): return [t[:7]+(k,)+t[8:] for t in tr]
sets={
 'T5':[relabel(L[('5m','old','s')],'T5')],
 'T5+P5':[relabel(L[('5m','old','s')],'T5'),relabel(L[('5m','old','p')],'P5')],
 'T5+W15B1.5+W5B2.5':[relabel(L[('5m','old','s')],'T5'),relabel(L[('15m','wick','B',1.5,2)],'W15'),relabel(L[('5m','wick','B',2.5,4)],'W5')],
 'all':[relabel(L[('5m','old','s')],'T5'),relabel(L[('5m','old','p')],'P5'),relabel(L[('15m','wick','B',1.5,2)],'W15'),relabel(L[('5m','wick','B',2.5,4)],'W5'),relabel(L[('5m','old','b')],'B5')],
}
for nm,ls in sets.items():
    tr=sorted([t for l in ls for t in l],key=lambda x:(x[0],-x[9]))
    keys={t[7] for t in tr}
    for risk in (0.0025,0.005):
        for mp in (10,20):
            kw=dict(maxpos=mp,cap={k:mp for k in keys},mm=0.10,lev=20,dl=0.2,dd=0.6)
            r=[port(tr,{k:risk for k in keys},start=a,end=b,**kw) for a,b in (IS,OOS)]
            m=[port(tr,{k:risk for k in keys},start=MON[i],end=MON[i+1],**kw)['ret'] for i in range(8)]
            print(f'{nm:22s} risk {risk*100:.2f}% slots {mp:2d} | AJ {100*r[0]["ret"]:+.1f}% dd {100*r[0]["mdd"]:.0f}% {r[0]["tpd"]:.0f}/day {"KILL" if r[0]["killed"] else ""} | JN {100*r[1]["ret"]:+.1f}% dd {100*r[1]["mdd"]:.0f}% {r[1]["tpd"]:.0f}/day {"KILL" if r[1]["killed"] else ""} | worst month {100*min(m):+.1f}%',flush=True)
