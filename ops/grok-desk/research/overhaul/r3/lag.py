import sys; sys.path.insert(0,'.')
import eng; from eng import *
f=lambda r:f"ret {r['ret']*100:6.1f}% mdd {r['mdd']*100:5.1f}% n {r['n']:4d} tpd {r['tpd']:.2f} win {r['win']*100:4.1f}% killed {r['killed']} worst {r['worst']*100:5.1f}%"
def v2(tr,per): return port(tr,{'15m':0.015,'1h':0.01},cap={'15m':4,'1h':4},start=per[0],end=per[1])
for LAGH in (1,2):
    eng.LAG=LAGH
    tr=merge_legs(leg_trades('15m',A15,('hot',10)),leg_trades('15m',B15,('hot',10)),leg_trades('1h',A1H,('hot',10)))
    print(f"hourly ranks lag {LAGH}h  OOS",f(v2(tr,OOS)),"| IS",f(v2(tr,IS)))
for lb in (0,1,2,4,8):
    tr=merge_legs(leg_trades15('15m',A15,10,lb),leg_trades15('15m',B15,10,lb),leg_trades15('1h',A1H,10,lb))
    print(f"15m ranks lag {lb} bars  OOS",f(v2(tr,OOS)),"| IS",f(v2(tr,IS)))
