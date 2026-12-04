import numpy as np, pandas as pd, json, glob, os, numba, datetime as dt
Hms=3600000
z=np.load('p1h.npz'); T=z['T']; SY=[str(x) for x in z['syms']]
U=np.load('U.npy')
# keep columns: ever top-60 liquid or ever in hot universe
hot=json.load(open('/workspace/ahh-bt/data/universe_1h.json'))
hotset=set(x for v in hot.values() for x in v)
keep=[j for j,s in enumerate(SY) if ((U[:,j]>0)&(U[:,j]<=60)).any() or s in hotset]
SY=[SY[j] for j in keep]; U=U[:,keep]
O,Hh,L,C,QV=[z[k][:,keep] for k in ("O","H","L","C","QV")]
N,S=C.shape; col={s:i for i,s in enumerate(SY)}
with np.errstate(all='ignore'):
    R=C/np.vstack([np.full((1,S),np.nan),C[:-1]])-1
R1=np.nan_to_num(R)              # return of hour t (close t-1 -> close t)
LC=np.log(C)
# funding matrix: rate charged at start of hour t
F=np.zeros((N,S))
for f in glob.glob('funding/*.csv'):
    s=os.path.basename(f).rsplit('-',2)[0]
    if s not in col: continue
    d=pd.read_csv(f); ct=d.iloc[:,0].values; fr=d.iloc[:,-1].values
    ti=((ct-T[0])//Hms).astype(int); ok=(ti>=0)&(ti<N)
    np.add.at(F[:,col[s]],ti[ok],fr[ok])
HOT=np.zeros((N,S),bool)   # hot top-10 universe usable for a signal at close of hour t
for k,v in hot.items():
    t=(int(k)-T[0])//Hms-1
    if 0<=t<N:
        for s in v:
            if s in col: HOT[t,col[s]]=True
MON=[int(dt.datetime(2026,m,1,tzinfo=dt.timezone.utc).timestamp()*1000) if m<13 else 0 for m in range(4,13)]
MI=[int((m-T[0])//Hms) for m in MON]  # month start indices Apr..Dec
MI[-1]=N
FEE=0.0004; SLIP=0.0008
def pnl(W,cost=None):
    """W[t] = weights held from close t to close t+1. returns hourly portfolio return series r[t+1]."""
    c=(FEE+SLIP) if cost is None else cost
    W=np.nan_to_num(W)
    dW=np.abs(np.diff(np.vstack([np.zeros((1,S)),W]),axis=0)).sum(1)
    r=np.zeros(N)
    r[1:]=(W[:-1]*R1[1:]).sum(1)-(W[:-1]*F[1:]).sum(1)
    r-=dW*c   # cost charged when trade happens at close t (booked in hour t)
    return r
@numba.njit(cache=True)
def _trades(W,R1,F,c):
    n,s=W.shape; out=[]
    for j in range(s):
        cur=0.0; acc=0.0; start=-1
        for t in range(n):
            w=W[t,j]
            if t>0:
                wp=W[t-1,j]
                if wp!=0 and t<n: acc+=wp*R1[t,j]-wp*F[t,j]
            sg=0.0 if w==0 else (1.0 if w>0 else -1.0)
            if sg!=cur:
                if cur!=0: acc-=abs(W[t-1,j])*c; out.append((start,t,acc))
                if sg!=0: start=t; acc=-abs(w)*c
                cur=sg
    return out
def trades(W,cost=None):
    c=(FEE+SLIP) if cost is None else cost
    return _trades(np.nan_to_num(W),R1,F,c)
def stats(r,W=None,a=None,b=None,cost=None):
    a=MI[3] if a is None else a; b=N if b is None else b
    x=r[a:b]; eq=np.cumprod(1+x); pk=np.maximum.accumulate(np.r_[1,eq])[1:]
    mdd=(1-eq/pk).max(); ret=eq[-1]-1
    sh=x.mean()/max(x.std(),1e-12)*np.sqrt(8760)
    months=[]; 
    for i in range(len(MI)-1):
        lo,hi=max(MI[i],a),min(MI[i+1],b)
        if hi>lo: months.append(np.prod(1+r[lo:hi])-1)
    d=dict(ret=ret,mdd=mdd,sh=sh,cal=ret/max(mdd,1e-6),worst=min(months),months=months)
    if W is not None:
        tr=[x for x in trades(W,cost) if a<=x[0]<b]
        d["n"]=len(tr); d["tpd"]=len(tr)/((b-a)/24); d["win"]=np.mean([x[2]>0 for x in tr]) if tr else 0
    return d
import datetime as _dt
_wd=np.array([_dt.datetime.fromtimestamp(t/1000,_dt.timezone.utc).weekday() for t in T])
with np.errstate(all='ignore'):
    _r=np.nanmean(QV[_wd>=5],0)/np.nanmean(QV[_wd<5],0)
OKCOL=np.nan_to_num(_r)>=0.35
HOT=HOT&OKCOL[None,:]
