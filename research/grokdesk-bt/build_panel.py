import pandas as pd, numpy as np, glob, os, collections
cols=["open_time","open","high","low","close","volume","close_time","quote_volume","count","tbv","tbqv","ignore"]
os.makedirs("data/panel",exist_ok=True)
by=collections.defaultdict(list)
for f in glob.glob("data/5m/*.csv"): by[os.path.basename(f).rsplit("-",2)[0]].append(f)
for s,fs in by.items():
    ds=[]
    for f in sorted(fs):
        first=open(f).readline()
        d=pd.read_csv(f,header=0 if first.startswith("open_time") else None); d.columns=cols; ds.append(d)
    d=pd.concat(ds).drop_duplicates("open_time").sort_values("open_time")
    fu=[]
    for f in sorted(glob.glob(f"data/funding/{s}-*.csv")):
        x=pd.read_csv(f); fu.append(x)
    fr=pd.concat(fu) if fu else pd.DataFrame({"calc_time":[],"last_funding_rate":[]})
    np.savez(f"data/panel/{s}.npz",t=d.open_time.values.astype(np.int64),o=d.open.values,h=d.high.values,l=d.low.values,c=d.close.values,qv=d.quote_volume.values,tb=d.tbqv.values,
             ft=fr.calc_time.values.astype(np.int64),fr=fr.last_funding_rate.values.astype(float))
print(len(by))
