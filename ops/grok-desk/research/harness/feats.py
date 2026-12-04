import numpy as np, pandas as pd, glob, os, json, pickle
M5=300000; M15=900000
def ema(x,n):
    a=2/(n+1); out=np.empty_like(x); out[0]=x[0]
    for i in range(1,len(x)): out[i]=a*x[i]+(1-a)*out[i-1]
    return out
def rsi(c,n=14):
    d=np.diff(c,prepend=c[0]); up=np.maximum(d,0); dn=np.maximum(-d,0)
    au=pd.Series(up).ewm(alpha=1/n,adjust=False).mean().values; ad=pd.Series(dn).ewm(alpha=1/n,adjust=False).mean().values
    return 100-100/(1+au/np.maximum(ad,1e-12))
def atr(h,l,c,n=14):
    pc=np.roll(c,1); pc[0]=c[0]
    tr=np.maximum(h-l,np.maximum(abs(h-pc),abs(l-pc)))
    return pd.Series(tr).ewm(alpha=1/n,adjust=False).mean().values
def load_oi(s):
    fs=sorted(glob.glob(f"data/metrics/{s}-*.csv"))
    if not fs: return None
    d=pd.concat([pd.read_csv(f,usecols=["create_time","sum_open_interest_value"]) for f in fs])
    d["t"]=pd.to_datetime(d.create_time).astype("int64")//10**6
    return d.drop_duplicates("t").set_index("t").sum_open_interest_value.sort_index()
def build(s):
    z=np.load(f"data/panel/{s}.npz")
    df=pd.DataFrame({k:z[k] for k in ["t","o","h","l","c","qv","tb"]})
    # 15m aggregate on boundaries; require 3 bars
    df["g"]=df.t//M15*M15
    a=df.groupby("g").agg(o=("o","first"),h=("h","max"),l=("l","min"),c=("c","last"),qv=("qv","sum"),tb=("tb","sum"),n=("t","count"))
    a=a[a.n==3]
    t=a.index.values.astype(np.int64)
    gap=np.r_[True,np.diff(t)!=M15]; seg=np.cumsum(gap)
    run=np.zeros(len(t),int)
    for i in range(1,len(t)): run[i]=0 if gap[i] else run[i-1]+1
    o,h,l,c,qv,tb=[a[k].values.astype(float) for k in ["o","h","l","c","qv","tb"]]
    F=dict(t=t,o=o,h=h,l=l,c=c,qv=qv,tbr=tb/np.maximum(qv,1e-9),run=run)
    F["e20"]=ema(c,20);F["e50"]=ema(c,50);F["e200"]=ema(c,200);F["rsi"]=rsi(c);F["atr"]=atr(h,l,c)
    F["vma"]=pd.Series(qv).rolling(20).mean().shift(1).values
    for N in (16,32,48,96): F[f"hh{N}"]=pd.Series(h).rolling(N).max().shift(1).values; F[f"ll{N}"]=pd.Series(l).rolling(N).min().shift(1).values
    F["chg24"]=c/pd.Series(c).shift(96).values-1
    F["chg4"]=c/pd.Series(c).shift(4).values-1
    oi=load_oi(s)
    if oi is not None:
        tc=t+M15  # value at bar close
        oiv=oi.reindex(tc,method="ffill",tolerance=M15).values
        F["oi"]=oiv; F["oich4"]=oiv/pd.Series(oiv).shift(4).values-1; F["oich16"]=oiv/pd.Series(oiv).shift(16).values-1
    else:
        F["oi"]=F["oich4"]=F["oich16"]=np.full(len(t),np.nan)
    ft,fr=z["ft"],z["fr"]
    if len(ft):
        idx=np.searchsorted(ft,t+M15,side="right")-1
        F["fund"]=np.where(idx>=0,fr[np.clip(idx,0,None)],0.0)
    else: F["fund"]=np.zeros(len(t))
    P=dict(t=z["t"],o=z["o"],h=z["h"],l=z["l"],c=z["c"],ft=ft,fr=fr)
    return F,P
if __name__=="__main__":
    import multiprocessing as mp
    syms=[os.path.basename(f)[:-4] for f in glob.glob("data/panel/*.npz")]
    with mp.Pool(8) as p: res=p.map(build,syms)
    pickle.dump(dict(zip(syms,res)),open("data/feats.pkl","wb"),protocol=5)
    print(len(syms))
