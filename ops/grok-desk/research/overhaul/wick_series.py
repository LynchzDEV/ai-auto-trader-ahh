import pickle,heapq,numpy as np,sys; sys.path.insert(0,'.')
from lib import T,N,MI,stats,Hms
tr=pickle.load(open('wick_trades.pkl','rb')); DAY=86400000; FEE=0.0004; SLIP=0.0008
def port(tr,risk=0.03,maxpos=4,lev=20,maxmargin=0.5,dl=0.2,dd=0.4,start=None):
    eq=1000.0; open_=[]; syms=set(); used=0.0; day=None; dstart=eq; halted=False; log=[]; n=0
    def close_until(Tt):
        nonlocal eq,used,halted
        while open_ and open_[0][0]<=Tt:
            Te,s,p,marg,_=heapq.heappop(open_); eq+=p; used-=marg; syms.discard(s); log.append((Te,p,eq))
            if eq<=dstart*(1-dl): halted=True
    for Ts,Te,s,d,r,sl,fund,why in tr:
        if start and Ts<start: continue
        close_until(Ts); dd_=Ts//DAY
        if dd_!=day: day=dd_; dstart=eq; halted=False
        if halted or len(open_)>=maxpos or s in syms: continue
        notional=min(eq*risk/sl,eq*maxmargin*lev); marg=notional/lev
        if used+marg>eq: continue
        heapq.heappush(open_,(Te,s,notional*(r-2*FEE-2*SLIP-fund),marg,Ts)); syms.add(s); used+=marg
    close_until(1<<62); return log
for risk in (0.03,):
    lg=port(tr,risk,start=T[MI[3]])
    eqh=np.full(N,np.nan); eqh[MI[3]-1]=1000
    for Te,p,e in lg:
        t=min(int((Te-T[0])//Hms),N-1); eqh[t]=e
    eqh=pd_ffill=None
import pandas as pd
lg=port(tr,0.03,start=T[MI[3]])
e=pd.Series(np.nan,index=range(N)); e[MI[3]-1]=1000.0
for Te,p,q in lg: e[min(int((Te-T[0])//Hms),N-1)]=q
e=e.ffill().fillna(1000.0).values; r=np.zeros(N); r[1:]=e[1:]/e[:-1]-1
np.save('wick_r.npy',r)
ent=[x for x in tr if x[0]>=T[MI[3]]]
st=stats(r); print("wick combo 3% Jul-Nov realized:",{k:(round(v,3) if not isinstance(v,list) else [round(x*100,1) for x in v]) for k,v in st.items()}, "trades",len(lg),"win",np.mean([p>0 for _,p,_ in lg]))
