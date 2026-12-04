import pandas as pd, numpy as np, glob, os, json
cols=["open_time","open","high","low","close","volume","close_time","quote_volume","count","tbv","tbqv","ignore"]
frames={}
for f in sorted(glob.glob("data/1h/*.csv")):
    sym=os.path.basename(f).rsplit("-",2)[0]
    first=open(f).readline()
    d=pd.read_csv(f,header=0 if first.startswith("open_time") else None,names=cols if not first.startswith("open_time") else None)
    d.columns=cols
    frames.setdefault(sym,[]).append(d[["open_time","high","low","close","quote_volume"]])
qv={};hi={};lo={};cl={}
for s,l in frames.items():
    d=pd.concat(l).drop_duplicates("open_time").set_index("open_time").sort_index()
    qv[s]=d.quote_volume;hi[s]=d.high;lo[s]=d.low;cl[s]=d.close
QV=pd.DataFrame(qv);H=pd.DataFrame(hi);L=pd.DataFrame(lo);C=pd.DataFrame(cl)
q24=QV.rolling(24,min_periods=24).sum(); h24=H.rolling(24,min_periods=24).max(); l24=L.rolling(24,min_periods=24).min()
rng=(h24/l24-1)*100; chg=(C/C.shift(24)-1)*100
score=0.5*rng+0.3*chg.abs()+3*np.log10((q24/1e6).clip(lower=1e-3))
score=score.where(q24>=10e6)
# exclude stable-ish
for s in ["USDCUSDT","BTCDOMUSDT","FDUSDUSDT"]:
    if s in score: score[s]=np.nan
top=score.apply(lambda r:list(r.nlargest(10).index),axis=1)
# universe at hour t (bar open_time t) is decided from bars closed by t+1h -> applies from t+1h
uni={int(k)+3600000:v for k,v in top.items() if len(v)}
json.dump(uni,open("data/universe_1h.json","w"))
from collections import Counter
c=Counter(s for v in uni.values() for s in v)
print(len(uni),"hours",len(c),"symbols"); print(c.most_common(25))
# symbol-months needed
need=set()
for k,v in uni.items():
    ym=pd.to_datetime(k,unit="ms").strftime("%Y-%m")
    for s in v: need.add((s,ym))
json.dump(sorted(need),open("data/need_5m.json","w")); print(len(need),"sym-months")
