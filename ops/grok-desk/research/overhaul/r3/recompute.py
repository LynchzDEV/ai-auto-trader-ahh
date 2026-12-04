import json,urllib.request,re,datetime as dt,numpy as np,pandas as pd,time,sys
B="https://www.binance.com/fapi/v1/klines"
def kl(sym,iv,limit):
    for a in range(4):
        try:
            r=json.load(urllib.request.urlopen(f"{B}?symbol={sym}&interval={iv}&limit={limit}",timeout=20))
            d=pd.DataFrame(r).iloc[:,[0,1,2,3,4,7]].astype(float); d.columns=["t","o","h","l","c","qv"]; return d
        except Exception as e: time.sleep(2)
    raise RuntimeError(sym)
# scanner history from desk log: (time, top10)
scans=[]
for line in open("/home/box/ahh-ops/grok-desk/logs/desk.log"):
    m=re.match(r"(\S+ \S+) scanner: universe=\d+ selected=\[(.*)\]",line)
    if m:
        t=dt.datetime.strptime(m.group(1),"%Y/%m/%d %H:%M:%S").replace(tzinfo=dt.timezone.utc).timestamp()*1000
        scans.append((t,m.group(2).split()[:10]))
START=dt.datetime(2026,12,3,16,15,tzinfo=dt.timezone.utc).timestamp()*1000
NOW=time.time()*1000
def top_at(T):
    cur=None
    for t,s in scans:
        if t<=T: cur=s
    return cur or []
syms=sorted(set(x for _,s in scans if _>=START-4*3600e3 for x in s))
def wilder(x,n): return pd.Series(x).ewm(alpha=1/n,adjust=False).mean().values
LEGS={"15m":[("A",2.5,4,5,"both"),("B",1.5,2,10,"long")],"1h":[("A1h",2.5,4,5,"both")]}
rows=[]
for iv,step,lim in (("15m",900e3,1500),("1h",3600e3,1000)):
    for s in syms:
        d=kl(s,iv,lim); d=d[d.t+step<=NOW]
        h,l,c,o,qv=d.h.values,d.l.values,d.c.values,d.o.values,d.qv.values
        pc=np.r_[c[0],c[:-1]]; tr=np.maximum(h-l,np.maximum(abs(h-pc),abs(l-pc))); atr=wilder(tr,14)
        dd=np.diff(c,prepend=c[0]); rsi=100-100/(1+wilder(np.maximum(dd,0),14)/np.maximum(wilder(np.maximum(-dd,0),14),1e-12))
        vma=pd.Series(qv).rolling(20).mean().shift(1).values
        for i in range(len(d)):
            close=d.t.values[i]+step
            if close<START: continue
            if s not in top_at(close): continue
            lw=(min(o[i],c[i])-l[i])/atr[i]; uw=(h[i]-max(o[i],c[i]))/atr[i]; vr=qv[i]/vma[i]; pos=(c[i]-l[i])/max(h[i]-l[i],1e-12)
            for nm,w,v,r,side in LEGS[iv]:
                for sd in (("L",) if side=="long" else ("L","S")):
                    wk=lw if sd=="L" else uw
                    rsi_ok=rsi[i]<=50-r if sd=="L" else rsi[i]>=50+r
                    pos_ok=pos>=0.5 if sd=="L" else pos<=0.5
                    score=min(wk/w,vr/v)
                    rows.append(dict(iv=iv,leg=nm,side=sd,sym=s,close=dt.datetime.fromtimestamp(close/1000,dt.timezone.utc).strftime("%m-%d %H:%M"),
                        wick_atr=round(wk,2),wick_need=w,vol_ratio=round(vr,2),vol_need=v,rsi=round(rsi[i],1),rsi_ok=rsi_ok,pos_ok=pos_ok,
                        fire=bool(wk>=w and vr>=v and rsi_ok and pos_ok),closeness=round(score,2),atr_pct=round(atr[i]/c[i]*100,3)))
        time.sleep(0.15)
R=pd.DataFrame(rows); R.to_csv("recompute.csv",index=False)
print("symbols",syms)
print("bars evaluated per interval (symbol-bars):",R.groupby("iv").apply(lambda x:len(x[["sym","close"]].drop_duplicates())).to_dict())
print("closes covered:",R.groupby("iv").close.nunique().to_dict(),"fires:",R.fire.sum())
for (iv,leg),g in R.groupby(["iv","leg"]):
    print(f"\n== {iv} leg {leg}: max wick/ATR {g.wick_atr.max()} (need {g.wick_need.iloc[0]}), max vol ratio {g.vol_ratio.max()} (need {g.vol_need.iloc[0]}); bars with wick ok {int((g.wick_atr>=g.wick_need).sum())}, vol ok {int((g.vol_ratio>=g.vol_need).sum())}")
    print(g.sort_values("closeness",ascending=False).head(5)[["close","sym","side","wick_atr","vol_ratio","rsi","rsi_ok","pos_ok","closeness"]].to_string(index=False))
med=R.drop_duplicates(["iv","sym","close"]).groupby("iv")[["atr_pct","vol_ratio"]].median(); print("\nmedian ATR%/vol ratio live:\n",med)
