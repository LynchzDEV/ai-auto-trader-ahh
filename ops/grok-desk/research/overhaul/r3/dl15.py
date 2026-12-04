import json,os,urllib.request,io,zipfile,concurrent.futures as cf,shutil
from collections import Counter
B="https://data.binance.vision/data/futures/um/monthly"
os.makedirs("k15",exist_ok=True); os.makedirs("/workspace/overhaul/funding",exist_ok=True)
def get(url,out):
    if os.path.exists(out) or os.path.exists(out+".none"): return 0
    for a in range(3):
        try:
            b=urllib.request.urlopen(url,timeout=60).read()
            z=zipfile.ZipFile(io.BytesIO(b)); open(out,"wb").write(z.read(z.namelist()[0])); return 1
        except urllib.error.HTTPError as e:
            if e.code==404: open(out+".none","w").close(); return 0
        except Exception: pass
    return -1
def job(j):
    s,ym=j
    a=get(f"{B}/klines/{s}/15m/{s}-15m-{ym}.zip",f"k15/{s}-{ym}.csv")
    fo=f"/workspace/overhaul/funding/{s}-{ym}.csv"; src=f"/workspace/ahh-bt/data/funding/{s}-{ym}.csv"
    if not os.path.exists(fo) and os.path.exists(src): shutil.copy(src,fo)
    b=get(f"{B}/fundingRate/{s}/{s}-fundingRate-{ym}.zip",fo)
    return (a,b)
with cf.ThreadPoolExecutor(24) as ex: print(Counter(ex.map(job,json.load(open("need.json")))))
