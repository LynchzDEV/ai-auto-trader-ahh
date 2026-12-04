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
ENT=[]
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
        heapq.heappush(op,(Te,s,notional*(r-2*engine.FEE-2*engine.SLIP-fund),mg,tf));syms.add(s);used+=mg;ntf[tf]+=1;ENT.append(Ts)
    cu(1<<62); return dict(ret=eq/1000-1,mdd=mdd,n=n,win=w/max(n,1),killed=killed)

H1=ctrades(sigs,EX,0)
tr=sorted([x+('15m',) for x in A15]+[x+('1h',) for x in H1],key=lambda x:(x[0],x[8]!='15m'))
for nm,(a,b) in (("Jul-Nov",OOS),("Apr-Jun",IS)):
    ENT.clear(); port(tr,{'15m':0.015,'1h':0.01},cap={'15m':4,'1h':4},start=a,end=b)
    e=np.array(sorted(ENT)); W=14.5*3600e3
    starts=np.arange(a,b-W,15*60e3)
    idx=np.searchsorted(e,starts); nxt=np.where(idx<len(e),e[np.minimum(idx,len(e)-1)],np.inf)
    p0=np.mean(nxt-starts>W)
    gaps=np.diff(np.r_[a,e,b])/3600e3
    print(f"{nm}: entries {len(e)}, P(no entry in a random 14.5h window) = {p0:.2f}; gaps >=14.5h: {int((gaps>=14.5).sum())}, longest gap {gaps.max():.0f}h, median gap {np.median(gaps):.1f}h")
