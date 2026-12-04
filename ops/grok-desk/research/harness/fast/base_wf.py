import sys; sys.path.insert(0,"/workspace/ahh-bt/fast")
from common import *
A,B=base(); cb=merge(A,B)
for risk in (0.025,0.03,0.04):
    eq=1;n=0;w=0;worst=0
    for per in TEST:
        r=pf(cb,per,risk=risk); eq*=1+r["ret"]; n+=r["n"]; w+=r["win"]*r["n"]; worst=max(worst,r["mdd"])
    print(f"wick_combo_v1 risk {risk*100}%: monthly-chained OOS {(eq-1)*100:.1f}% n {n} ({n/153:.1f}/day) win {w/n*100:.0f}% worst-month DD {worst*100:.1f}% | continuous Jul-Nov {fmt(pf(cb,OOS,risk=risk))}")
