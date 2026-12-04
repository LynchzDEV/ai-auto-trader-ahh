import numpy as np,datetime as dt,json
z=np.load('p1h.npz'); s=z['syms']; qv=z['QV']; T=z['T']; C=z['C']
wd=np.array([dt.datetime.utcfromtimestamp(t/1000).weekday() for t in T])
with np.errstate(all='ignore'):
    r=np.nanmean(qv[wd>=5],0)/np.nanmean(qv[wd<5],0)
bad=set(["USDCUSDT","BTCDOMUSDT","FDUSDUSDT","USDEUSDT","TUSDUSDT","DEFIUSDT"])
ok=np.array([(r[i]>=0.35) and (s[i] not in bad) for i in range(len(s))])
q=np.nan_to_num(qv); cs=np.cumsum(q,0); cnt=np.cumsum(~np.isnan(qv),0)
N=len(T); U=np.zeros((N,len(s)),np.int16)  # rank (1..) in universe of top 100, 0=out
for t in range(N):
    if t<168: continue
    if t%24!=0: U[t]=U[t-1]; continue
    v=(cs[t-1]-cs[t-169]); full=(cnt[t-1]-cnt[t-169])>=160
    v=np.where(ok&full&~np.isnan(C[t-1]),v,-1)
    o=np.argsort(-v)[:100]
    U[t,o]=np.arange(1,101)
np.save("U.npy",U)
need=set()
for t in range(168,N,24):
    ym=dt.datetime.utcfromtimestamp(T[t]/1000).strftime("%Y-%m")
    for j in np.nonzero((U[t]>0)&(U[t]<=60))[0]: need.add((str(s[j]),ym))
json.dump(sorted(need),open("need_funding.json","w")); print(len(need), "excluded tradfi/stable:",(~ok).sum())
print("top20 at last day:",[str(s[j]) for j in np.argsort(np.where(U[-1]>0,U[-1],999))[:20]])
