import sys,os,heapq,pickle; sys.path.insert(0,'/workspace/overhaul/r3'); os.chdir('/workspace/overhaul/r3')
import numpy as np, eng
from eng import leg_trades15,merge_legs,A15,B15,A1H,IS,OOS,MON,FEE,SLIP
C2=2*(FEE+SLIP)
H1B=dict(name='H1b',w=1.5,v=4,r=10,side='both',ksl=3,rr=2,ta=0,td=0,hold_min=720,minbars=100)
L={'A':leg_trades15('15m',A15,10,0),'B':leg_trades15('15m',B15,20,0),'A1h':leg_trades15('1h',A1H,18,0),'H1b':leg_trades15('1h',H1B,10,0)}
for k,v in L.items(): print(k,len(v),flush=True)
def run(tr,risk,start,end,maxpos=6,cap={'15m':4,'1h':4},lev=20,mm=0.25,dl=0.2,kill=0.6,target=2.0):
    eq=1000.0;peak=eq;mdd=0;op=[];syms=set();used=0;day=None;ds=eq;halt=False;killed=None;hit=None;n=0;ntf={}
    def cu(Tt):
        nonlocal eq,peak,mdd,used,n,halt,killed,hit
        while op and op[0][0]<=Tt:
            Te,s,p,mg,tf=heapq.heappop(op); eq+=p;used-=mg;syms.discard(s);n+=1;ntf[tf]-=1
            peak=max(peak,eq);mdd=max(mdd,1-eq/peak)
            if hit is None and eq>=1000*target: hit=Te
            if eq<=ds*(1-dl): halt=True
            if killed is None and eq<=peak*(1-kill): killed=Te
    for Ts,Te,s,d,r,sl,fund,tf,leg,vr in tr:
        if Ts<start: continue
        if Ts>=end: break
        cu(Ts)
        if killed: break
        dd_=Ts//86400000
        if dd_!=day: day=dd_;ds=eq;halt=False
        ntf.setdefault(tf,0)
        if halt or len(op)>=maxpos or s in syms or ntf[tf]>=cap.get(tf,99): continue
        notional=min(eq*risk[tf]/sl,eq*mm*lev); mg=notional/lev
        if used+mg>eq: continue
        heapq.heappush(op,(Te,s,notional*(r-C2-fund),mg,tf));syms.add(s);used+=mg;ntf[tf]+=1
    cu(1<<62)
    D=lambda t:(t-start)/86400000 if t else None
    return dict(ret=eq/1000-1,mdd=mdd,n=n,days_to_2x=D(hit),killed_day=D(killed))
SETS={'v3 (A+B+A1h)':['A','B','A1h'],'v3+H1b':['A','B','A1h','H1b']}
RES={}
for nm,ks in SETS.items():
    tr=merge_legs(*[L[k] for k in ks])
    for r15 in (0.015,0.03,0.04,0.05,0.06,0.08,0.10):
        risk={'15m':r15,'1h':r15*2/3}
        a=run(tr,risk,*IS); b=run(tr,risk,*OOS)
        starts=range(MON[0],MON[6],2*86400000)   # rolling starts Apr 1 .. Sep 30, run to end Nov
        rs=[run(tr,risk,s,MON[8]) for s in starts]
        hit=[x['days_to_2x'] for x in rs if x['days_to_2x'] is not None and (x['killed_day'] is None or x['killed_day']>x['days_to_2x'])]
        ruin=np.mean([x['killed_day'] is not None and (x['days_to_2x'] is None or x['killed_day']<x['days_to_2x']) for x in rs])
        f=lambda x:f"{100*x['ret']:+7.1f}% dd {100*x['mdd']:4.1f}% 2x@{x['days_to_2x'] and round(x['days_to_2x'])}d kill@{x['killed_day'] and round(x['killed_day'])}"
        print(f'{nm:14s} risk15 {100*r15:4.1f}% 1h {100*r15*2/3:4.1f}% | IS {f(a)} | OOS {f(b)} | rolling starts: reach2x {len(hit)}/{len(rs)} median {np.median(hit) if hit else None} d, ruin(60% DD first) {100*ruin:.0f}%',flush=True)
        RES[(nm,r15)]=(a,b,rs)
pickle.dump(RES,open('/workspace/overhaul/r7/goal.pkl','wb'))
