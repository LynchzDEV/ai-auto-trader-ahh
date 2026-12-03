import pickle, sys, numpy as np
from wf_select import calmar, MONTHS
fam=sys.argv[1]; rows=pickle.load(open(f"wf_{fam}.pkl","rb"))
filt=sys.argv[2] if len(sys.argv)>2 else None
if filt: rows=[r for r in rows if r["sp"].get("side")==filt]
print(fam, filt, len(rows))
for K in (1,5,20):
    eq=1; ns=0; dds=[]
    for w in range(5):
        top=sorted(rows,key=lambda r:-calmar(r["train"][w]))[:K]
        top=[r for r in top if calmar(r["train"][w])>-9]
        if not top: continue
        rt=np.mean([r["test"][w]["ret"] for r in top]); eq*=1+rt; ns+=np.mean([r["test"][w]["n"] for r in top]); dds.append(np.mean([r["test"][w]["mdd"] for r in top]))
        print(f"  K{K} {MONTHS[w]} test ret {rt*100:6.1f}%  avg dd {dds[-1]*100:4.1f}%")
    print(f"K={K}: chained {(eq-1)*100:.1f}%  avg trades {ns:.0f}  max avg-DD {max(dds)*100:.1f}%")
allm=[np.median([r["test"][w]["ret"] for r in rows]) for w in range(5)]
print("median config per month:", [f"{x*100:.1f}" for x in allm])
