"""Walk-forward selection: per train window pick the config with best train Calmar (combo or alone),
run it on the next month, chain the 5 test months (each starts fresh at 1000)."""
import sys, pickle, numpy as np
sys.path.insert(0,"/workspace/ahh-bt/fast")
from common import calmar
MONTHS=["Jul","Aug","Sep","Oct","Nov"]; DAYS=153
def wf(rows,mode,minn):
    eq=1; n=w=0; worst=0; picks=[]
    for k in range(5):
        best=max(rows,key=lambda r:calmar(r[f"tr_{mode}"][k],minn))
        if calmar(best[f"tr_{mode}"][k],minn)<=-9: picks.append(None); continue
        t=best[f"te_{mode}"][k]; eq*=1+t["ret"]; n+=t["n"]; w+=t["win"]*t["n"]; worst=max(worst,t["mdd"]); picks.append((best["sp"],best["ex"],round(t["ret"]*100,1)))
    return dict(ret=eq-1,n=n,tpd=n/DAYS,win=w/max(n,1),worst=worst,picks=picks)
if __name__=="__main__":
    for fam in sys.argv[1:]:
        rows=pickle.load(open(f"fast/wf_{fam}.pkl","rb"))
        a=wf(rows,"alone",60); c=wf(rows,"combo",60)
        med=[np.median([r["te_alone"][k]["ret"] for r in rows])*100 for k in range(5)]
        print(f"== {fam} ({len(rows)} configs)")
        print(f" leg alone WF OOS: {a['ret']*100:6.1f}%  trades {a['n']} ({a['tpd']:.1f}/day) win {a['win']*100:.0f}% worst-month DD {a['worst']*100:.1f}%")
        print(f" combo+leg WF OOS: {c['ret']*100:6.1f}%  trades {c['n']} ({c['tpd']:.1f}/day) win {c['win']*100:.0f}% worst-month DD {c['worst']*100:.1f}%")
        print("  median config alone per test month:",[f"{x:.1f}" for x in med])
        for k,p in enumerate(c["picks"]): print("  combo pick",MONTHS[k],p)
        for k,p in enumerate(a["picks"]): print("  alone pick",MONTHS[k],p)
