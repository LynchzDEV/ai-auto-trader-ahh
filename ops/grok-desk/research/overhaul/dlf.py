import json,os,urllib.request,io,zipfile,concurrent.futures as cf,shutil
B="https://data.binance.vision/data/futures/um/monthly/fundingRate"
os.makedirs("funding",exist_ok=True)
def get(j):
    s,ym=j; out=f"funding/{s}-{ym}.csv"; src=f"/workspace/ahh-bt/data/funding/{s}-{ym}.csv"
    if os.path.exists(out) or os.path.exists(out+".none"): return 0
    if os.path.exists(src): shutil.copy(src,out); return 2
    for a in range(3):
        try:
            b=urllib.request.urlopen(f"{B}/{s}/{s}-fundingRate-{ym}.zip",timeout=60).read()
            z=zipfile.ZipFile(io.BytesIO(b)); open(out,"wb").write(z.read(z.namelist()[0])); return 1
        except urllib.error.HTTPError as e:
            if e.code==404: open(out+".none","w").close(); return 0
        except Exception: pass
    return -1
from collections import Counter
with cf.ThreadPoolExecutor(16) as ex: print(Counter(ex.map(get,json.load(open("need_funding.json")))))
