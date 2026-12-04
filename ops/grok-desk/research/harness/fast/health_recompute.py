import json,time,urllib.request,datetime as dt,numpy as np,pandas as pd,sys
M15=900000
def get(url):
    for i in range(8):
        try:
            with urllib.request.urlopen(urllib.request.Request(url,headers={"User-Agent":"Mozilla/5.0"}),timeout=15) as r: return json.load(r)
        except Exception as e: last=e; time.sleep(0.5)
    raise last
def bin_k(s,end):
    raw=get(f"https://www.binance.com/fapi/v1/klines?symbol={s}&interval=15m&limit=499&endTime={end}")
    return pd.DataFrame([(int(r[0]),float(r[1]),float(r[2]),float(r[3]),float(r[4]),float(r[7])) for r in raw],columns="t o h l c qv".split())
def gate_k(s,end):
    raw=get(f"https://api.gateio.ws/api/v4/futures/usdt/candlesticks?contract={s[:-4]}_USDT&interval=15m&to={end//1000}&limit=499" if False else f"https://api.gateio.ws/api/v4/futures/usdt/candlesticks?contract={s[:-4]}_USDT&interval=15m&from={(end-498*M15)//1000}&to={end//1000}")
    return pd.DataFrame([(int(r["t"])*1000,float(r["o"]),float(r["h"]),float(r["l"]),float(r["c"]),float(r.get("sum",0))) for r in raw],columns="t o h l c qv".split())
def wilder(x,n): 
    out=np.zeros(len(x)); out[n]=x[1:n+1].mean()
    for i in range(n+1,len(x)): out[i]=(out[i-1]*(n-1)+x[i])/n
    return out
def feats(df):
    c,h,l,o,qv=[df[k].values for k in "c h l o qv".split()]
    pc=np.r_[c[0],c[:-1]]; tr=np.maximum(h-l,np.maximum(abs(h-pc),abs(l-pc)))
    atr=wilder(tr,14); d=np.diff(c,prepend=c[0]); au=wilder(np.maximum(d,0),14); ad=wilder(np.maximum(-d,0),14)
    rsi=100-100/(1+au/np.maximum(ad,1e-12))
    vma=pd.Series(qv).rolling(20).mean().shift(1).values
    lw=np.minimum(o,c)-l; uw=h-np.maximum(o,c); pos=(c-l)/np.maximum(h-l,1e-12)
    return dict(atr=atr,rsi=rsi,vr=qv/np.maximum(vma,1),lw=lw/atr,uw=uw/atr,pos=pos)
LEGS=[("A",2.5,4,5,"both"),("B",1.5,2,10,"long")]
def sig(f,i):
    for n,w,v,r,sd in LEGS:
        L=f["lw"][i]>=w and f["vr"][i]>=v and f["rsi"][i]<=50-r and f["pos"][i]>=0.5
        S=sd=="both" and f["uw"][i]>=w and f["vr"][i]>=v and f["rsi"][i]>=50+r and f["pos"][i]<=0.5
        if L: return n+"_LONG"
        if S: return n+"_SHORT"
    return ""
# top-10 by time from scanner log lines (first 10 of selected, seeds excluded)
sel=[]
for ln in open("/home/box/ahh-ops/grok-desk/logs/desk.log"):
    if "scanner: universe" in ln:
        t=int(dt.datetime.strptime(ln[:19],"%Y/%m/%d %H:%M:%S").replace(tzinfo=dt.timezone.utc).timestamp()*1000)
        syms=ln.split("selected=[")[1].split("]")[0].split()
        sel.append((t,[s for s in syms if s!="FHEUSDT"][:10]))
start=int(dt.datetime(2026,12,3,16,30,tzinfo=dt.timezone.utc).timestamp()*1000)
end=int(time.time()*1000)//M15*M15
allsyms=sorted({s for _,v in sel for s in v})
rows=[]
for s in allsyms:
    for src,fn in (("binance",bin_k),("gate",gate_k)):
        try: df=fn(s,end-1)
        except Exception as e: print("ERR",s,src,e); continue
        df=df[df.t+M15<=end].reset_index(drop=True); f=feats(df)
        for i in range(len(df)):
            bc=int(df.t[i])+M15
            if bc<start: continue
            top=[v for t,v in sel if t<=bc]; top=top[-1] if top else sel[0][1]
            rows.append(dict(sym=s,src=src,bar_close=pd.to_datetime(bc,unit="ms"),intop=s in top,sig=sig(f,i),lw=round(f["lw"][i],2),uw=round(f["uw"][i],2),vr=round(f["vr"][i],2),rsi=round(f["rsi"][i],1),pos=round(f["pos"][i],2)))
        time.sleep(0.1)
R=pd.DataFrame(rows); R.to_csv("recompute.csv",index=False)
print("bars per src:",R.groupby("src").size().to_dict())
print("SIGNALS (any symbol):"); print(R[R.sig!=""].to_string())
print("near-misses in top10 (lw or uw>=1.5 & vr>=1.5):"); print(R[R.intop&((R.lw>=1.5)|(R.uw>=1.5))&(R.vr>=1.5)].to_string())
