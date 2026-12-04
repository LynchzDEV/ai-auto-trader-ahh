import numpy as np,pandas as pd,numba,heapq,glob,os,datetime as dt
t0=1775001600000; M15=900000; H1=3600000
MON=[int(dt.datetime(2026,mm,1,tzinfo=dt.timezone.utc).timestamp()*1000) for mm in range(4,13)]
OOS=(MON[3],MON[8]); IS=(MON[0],MON[3])
@numba.njit(cache=True)
def sim(o,h,l,c,j,d,sl,tp,act,trl,maxb):
    n=len(o); e=o[j]
    if not (e>0): return -1,0.0
    stop=e*(1-d*sl); tgt=e*(1+d*tp); peak=e; k=j
    while k<n and k<j+maxb:
        if not (c[k]>0): return k-1,(c[k-1]/e-1)*d
        if d==1:
            if o[k]<=stop: return k,o[k]/e-1
            if l[k]<=stop: return k,stop/e-1
            if h[k]>=tgt: return k,max(tgt,o[k])/e-1
            if h[k]>peak: peak=h[k]
            if act>0 and peak>=e*(1+act):
                ns=peak*(1-trl)
                if ns>stop: stop=ns
        else:
            if o[k]>=stop: return k,1-o[k]/e
            if h[k]>=stop: return k,1-stop/e
            if l[k]<=tgt: return k,1-min(tgt,o[k])/e
            if l[k]<peak: peak=l[k]
            if act>0 and peak<=e*(1-act):
                ns=peak*(1+trl)
                if ns<stop: stop=ns
        k+=1
    k=min(k,n-1); return k,(c[k]/e-1)*d
FEE,SLIP=0.0004,0.0008
def port(tr,risk,maxpos=6,cap={},lev=20,mm=0.15,dl=0.2,dd=0.4,start=None,end=None,cost=None):
    c2=2*(FEE+SLIP) if cost is None else cost
    eq=1000.0;peak=eq;mdd=0;op=[];syms=set();used=0;day=None;ds=eq;halt=False;killed=False;n=w=0;ntf={}
    curve=[]
    def cu(Tt):
        nonlocal eq,peak,mdd,used,n,w,halt,killed
        while op and op[0][0]<=Tt:
            Te,s,p,mg,tf=heapq.heappop(op); eq+=p;used-=mg;syms.discard(s);n+=1;w+=p>0;ntf[tf]-=1
            peak=max(peak,eq);mdd=max(mdd,1-eq/peak); curve.append((Te,eq))
            if eq<=ds*(1-dl): halt=True
            if eq<=peak*(1-dd): killed=True
    for Ts,Te,s,d,r,sl,fund,tf,leg,vr in tr:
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
        heapq.heappush(op,(Te,s,notional*(r-c2-fund),mg,tf));syms.add(s);used+=mg;ntf[tf]+=1
    cu(1<<62)
    days=((end or MON[-1])-(start or MON[0]))/86400000
    months=[]
    e0=1000.0; ci=0
    for a,b in zip(MON[:-1],MON[1:]):
        if start and b<=start: continue
        if end and a>=end: continue
        e1=e0
        while ci<len(curve) and curve[ci][0]<b: e1=curve[ci][1]; ci+=1
        months.append(e1/e0-1); e0=e1
    return dict(ret=eq/1000-1,mdd=mdd,n=n,tpd=n/days,win=w/max(n,1),killed=killed,cal=(eq/1000-1)/max(mdd,1e-3),worst=min(months) if months else 0,months=months)
