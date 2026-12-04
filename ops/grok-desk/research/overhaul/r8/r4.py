import sys,os; sys.path.insert(0,'/workspace/overhaul/r8')
from r3f import *
import r2 as R2
C2=COST
def monthly(tr,cost=COST):
    out=[]
    for a,b in zip(MON[:-1],MON[1:]):
        x=[t for t in tr if a<=t[0]<b]
        R=np.array([(t[4]-cost-t[6])/t[5] for t in x]) if x else np.array([0.])
        out.append(f"{R.mean():+.2f}({len(x)})")
    return ' '.join(out)
def report(nm,tr):
    print(f'--- {nm}',flush=True)
    for side in (1,-1):
        x=[t for t in tr if t[3]==side]; a=tstats(x,*IS); b=tstats(x,*OOS); print(f'   side {side:+d}: IS {fmt(a)} | OOS {fmt(b)}')
    lib8.COST=0.0048; a=tstats(tr,*IS); b=tstats(tr,*OOS); lib8.COST=0.0024
    print(f'   2x cost: IS R {a["R"]:+.3f} | OOS R {b["R"]:+.3f}')
    print('   monthly R:',monthly(tr))
    # outlier dependence: drop top 2% trades
    x=[t for t in tr if OOS[0]<=t[0]<OOS[1]]; R=np.sort([(t[4]-COST-t[6])/t[5] for t in x]); k=max(1,len(R)//50)
    print(f'   OOS R mean without top 2%: {R[:-k].mean():+.3f}  median {np.median(R):+.3f}')
    for risk in (0.01,0.02,0.03,0.05):
        for mp in (6,10):
            a=port(tr,risk,*IS,maxpos=mp); b=port(tr,risk,*OOS,maxpos=mp)
            starts=range(MON[0],MON[6],3*86400000); rs=[port(tr,risk,s,MON[8],maxpos=mp) for s in starts]
            hit=[x['d2x'] for x in rs if x['d2x'] is not None and (x['kill'] is None or x['kill']>x['d2x'])]
            ruin=np.mean([x['kill'] is not None and (x['d2x'] is None or x['kill']<x['d2x']) for x in rs])
            f=lambda x:f"{100*x['ret']:+7.1f}% dd {100*x['mdd']:4.1f}% n {x['n']} 2x@{x['d2x'] and round(x['d2x'])} kill@{x['kill'] and round(x['kill'])}"
            print(f'   risk {100*risk:.0f}% maxpos {mp}: IS {f(a)} | OOS {f(b)} | roll: 2x {len(hit)}/{len(rs)} med {np.median(hit) if hit else None}d ruin {100*ruin:.0f}%',flush=True)
CANDS={
 'fdip_x05_n16_k4':fund_trades(x=0.005,n=16,mode='dip',K=30,ksl=4),
 'fdip_x10_n16_k4':fund_trades(x=0.01,n=16,mode='dip',K=30,ksl=4),
 'fdip_x03_n2_k2':fund_trades(x=0.003,n=2,mode='dip',K=30,ksl=2),
 'fdip_x05_n2_k2':fund_trades(x=0.005,n=2,mode='dip',K=30,ksl=2),
 'pump_fade':s_pump(K=10,p=0.15,rsi=75,ksl=3,rr=3,hold=720),
 'wick2_short':R2.s_wick2(K=20,w=1.8,v=5,r=0,ksl=3,rr=3,side='short'),
 'vel_fade':s_vel(K=10,k=5,v=4,ksl=3,rr=2,hold=240),
 'wick_ctrl':s_wick(),
}
for nm,tr in CANDS.items(): report(nm,tr); pickle.dump(tr,open(f'tr_{nm}.pkl','wb'))
