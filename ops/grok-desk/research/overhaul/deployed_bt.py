"""Sanity backtest of the exact phase-1 deployed config: wick_combo_v1 15m legs at 1.5% risk + legA_1h at 1.0% risk,
6 shared slots, max 4 per interval, one position per symbol, margin <=15% at <=20x, 0.24% round trip + funding, 5m-resolved exits."""
import sys,os,heapq,pickle,numpy as np
sys.path.insert(0,'/workspace/overhaul')
import wick1h as W1
from wick1h import *
os.chdir('/workspace/ahh-bt'); sys.path.insert(0,'/workspace/ahh-bt/fast'); sys.path.insert(0,'/workspace/ahh-bt')
from common import trades as ctrades, merge, OOS, IS
import engine
A15=pickle.load(open('/workspace/overhaul/wick_trades.pkl','rb'))  # merged A,B 15m trades (delay 0)
# 1h leg A signals
m=W1.MASKS['hot10']&OKCOL[None,:]
cnt=pd.DataFrame(np.isfinite(C).astype(float)).rolling(100).sum().values>=100
base=(VR>=4)&m&cnt
Ls=base&(LW>=2.5*ATR)&(RSI<=45)&(POS>=0.5); Ss=base&(UW>=2.5*ATR)&(RSI>=55)&(POS<=0.5)
sigs=[]
for d,M in ((1,Ls),(-1,Ss)):
    for t,j in zip(*np.nonzero(np.nan_to_num(M).astype(bool))):
        sigs.append((int(T[t]+Hms),SY[j],d,float(ATR[t,j]/C[t,j])))
sigs.sort()
EX=dict(ksl=3,rr=4,ta=0,td=0,hold=288)
def port(tr,risk,maxpos=6,cap={},lev=20,mm=0.15,dl=0.2,dd=0.4,start=None,end=None):
    eq=1000.0;peak=eq;mdd=0;op=[];syms=set();used=0;day=None;ds=eq;halt=False;killed=False;n=w=0;ntf={};months={}
    def cu(Tt):
        nonlocal eq,peak,mdd,used,n,w,halt,killed
        while op and op[0][0]<=Tt:
            Te,s,p,mg,tf=heapq.heappop(op); eq+=p;used-=mg;syms.discard(s);n+=1;w+=p>0;ntf[tf]-=1
            peak=max(peak,eq);mdd=max(mdd,1-eq/peak)
            if eq<=ds*(1-dl): halt=True
            if eq<=peak*(1-dd): killed=True
    for Ts,Te,s,d,r,sl,fund,why,tf in tr:
        if start and Ts<start: continue
        if end and Ts>=end: continue
        cu(Ts)
        if killed: break
        dd_=Ts//86400000
        if dd_!=day: day=dd_;ds=eq;halt=False
        ntf.setdefault(tf,0)
        if halt or len(op)>=maxpos or s in syms or ntf[tf]>=cap.get(tf,99): continue
        notional=min(eq*risk[tf]/sl,eq*mm*lev); mg=notional/lev
        if used+mg>eq: continue
        heapq.heappush(op,(Te,s,notional*(r-2*engine.FEE-2*engine.SLIP-fund),mg,tf));syms.add(s);used+=mg;ntf[tf]+=1
    cu(1<<62); return dict(ret=eq/1000-1,mdd=mdd,n=n,win=w/max(n,1),killed=killed)
def fmt(r,days): return f"ret {r['ret']*100:7.1f}%  mdd {r['mdd']*100:5.1f}%  n {r['n']:4d}  tpd {r['n']/days:.2f}  win {r['win']*100:4.1f}%  killed {r['killed']}"
P={'OOS Jul-Nov':(OOS,153),'IS Apr-Jun':(IS,91)}
for delay in (0,5,10,15):
    H1=ctrades(sigs,EX,delay)
    print(f"1h signals {len(sigs)}, simulated {len(H1)} (rest lack 5m data), delay {delay}m")
    tr=sorted([x+('15m',) for x in A15]+[x+('1h',) for x in H1],key=lambda x:(x[0],x[8]!='15m'))
    for nm,(per,days) in P.items():
        if delay==0:
            print(f"  [{nm}] OLD deployed 15m@3% max4         ",fmt(port([x for x in tr if x[8]=='15m'],{'15m':0.03},maxpos=4,start=per[0],end=per[1]),days))
            print(f"  [{nm}] 15m@1.5% alone                   ",fmt(port([x for x in tr if x[8]=='15m'],{'15m':0.015},start=per[0],end=per[1]),days))
            print(f"  [{nm}] 1h@1.0% alone                    ",fmt(port([x for x in tr if x[8]=='1h'],{'1h':0.01},start=per[0],end=per[1]),days))
        print(f"  [{nm}] PHASE1 15m@1.5%+1h@1.0% 6 slots cap4/4",fmt(port(tr,{'15m':0.015,'1h':0.01},cap={'15m':4,'1h':4},start=per[0],end=per[1]),days))
    if delay==0:
        for nm,(per,days) in P.items():
            print(f"  [{nm}] variant 15m@3%+1h@1.5% (plan doc)   ",fmt(port(tr,{'15m':0.03,'1h':0.015},cap={'15m':4,'1h':4},start=per[0],end=per[1]),days))
