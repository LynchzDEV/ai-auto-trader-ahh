import json,os,io,zipfile,urllib.request,concurrent.futures as cf,pandas as pd
uni=json.load(open("data/universe_1h.json"))
need=set()
for k,v in uni.items():
    for dt in (int(k), int(k)-86400000):
        d=pd.to_datetime(dt,unit="ms").strftime("%Y-%m-%d")
        for s in v: need.add((s,d))
print(len(need))
def get(j):
    s,d=j; out=f"data/metrics/{s}-{d}.csv"
    if os.path.exists(out) or os.path.exists(out+".none"): return 0
    url=f"https://data.binance.vision/data/futures/um/daily/metrics/{s}/{s}-metrics-{d}.zip"
    for a in range(3):
        try:
            b=urllib.request.urlopen(url,timeout=60).read(); z=zipfile.ZipFile(io.BytesIO(b)); open(out,"wb").write(z.read(z.namelist()[0])); return 1
        except urllib.error.HTTPError as e:
            if e.code==404: open(out+".none","w").close(); return 0
        except Exception: pass
    return -1
os.makedirs("data/metrics",exist_ok=True)
with cf.ThreadPoolExecutor(48) as ex: r=list(ex.map(get,sorted(need)))
print("ok",r.count(1),"fail",r.count(-1))
