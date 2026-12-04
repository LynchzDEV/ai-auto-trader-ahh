"""Pick params per train window by Calmar (min 30 trades, not killed), report OOS test month."""
import pickle, sys, numpy as np
MONTHS=["Jul","Aug","Sep","Oct","Nov"]
def calmar(m): return m["ret"]/max(m["mdd"],0.03) if (m["n"]>=30 and not m["killed"] and m["ret"]>0) else -9
def select(rows, w, key=calmar):
    best=max(rows,key=lambda r:key(r["train"][w]))
    return best if key(best["train"][w])>-9 else None
if __name__=="__main__":
    for fam in sys.argv[1:]:
        rows=pickle.load(open(f"wf_{fam}.pkl","rb"))
        if fam.endswith("_long") or fam.endswith("_short"): pass
        print(f"== {fam}: {len(rows)} configs")
        eq=1.0; tot_n=0; tot_w=0; worst=0
        for w in range(5):
            b=select(rows,w)
            if b is None: print(MONTHS[w],"no train config passes -> flat"); continue
            t=b["test"][w]; eq*=1+t["ret"]; tot_n+=t["n"]; tot_w+=t["win"]*t["n"]; worst=max(worst,t["mdd"])
            print(f'{MONTHS[w]} train ret {b["train"][w]["ret"]*100:6.1f}% dd {b["train"][w]["mdd"]*100:4.1f}% | TEST ret {t["ret"]*100:6.1f}% dd {t["mdd"]*100:4.1f}% n {t["n"]:3d} win {t["win"]*100:3.0f}% | {b["sp"]} {b["ex"]}')
        print(f"OOS chained Jul-Nov: {(eq-1)*100:.1f}%  trades {tot_n}  win {tot_w/max(tot_n,1)*100:.0f}%  worst month DD {worst*100:.1f}%")
