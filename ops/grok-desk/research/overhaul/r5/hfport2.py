import sys,pickle; sys.path.insert(0,'/workspace/overhaul/r5')
from lite import port,OOS,IS,MON
L=pickle.load(open('hf_legs.pkl','rb'))
def relabel(tr,k): return [t[:7]+(k,)+t[8:] for t in tr]
ls=[relabel(L[('5m','old','s')],'T5'),relabel(L[('5m','old','p')],'P5'),relabel(L[('15m','wick','B',1.5,2)],'W15'),relabel(L[('5m','wick','B',2.5,4)],'W5'),relabel(L[('5m','old','b')],'B5')]
for nm,sel in (('T5 only',[0]),('all5',[0,1,2,3,4]),('T5+W15+W5',[0,2,3])):
    tr=sorted([t for i in sel for t in ls[i]],key=lambda x:(x[0],-x[9])); keys={t[7] for t in tr}
    for risk in (0.001,0.0015):
        kw=dict(maxpos=20,cap={k:20 for k in keys},mm=0.10,lev=20,dl=0.2,dd=0.6)
        m=[port(tr,{k:risk for k in keys},start=MON[i],end=MON[i+1],**kw) for i in range(8)]
        full=[port(tr,{k:risk for k in keys},start=a,end=b,**kw) for a,b in (IS,OOS)]
        print(f'{nm:10s} risk {risk*100:.2f}% | months ret:',' '.join(f'{100*x["ret"]:+.0f}%' for x in m),'| tpd',' '.join(f'{x["tpd"]:.0f}' for x in m),f'| AJ {100*full[0]["ret"]:+.1f}% dd {100*full[0]["mdd"]:.0f}% {"KILL" if full[0]["killed"] else ""} | JN {100*full[1]["ret"]:+.1f}% dd {100*full[1]["mdd"]:.0f}% {"KILL" if full[1]["killed"] else ""}',flush=True)
