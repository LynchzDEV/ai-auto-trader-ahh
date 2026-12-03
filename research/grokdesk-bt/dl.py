import urllib.request, json, os, sys, io, zipfile, concurrent.futures as cf
B="https://data.binance.vision/data/futures/um/monthly"
def get(kind, sym, tf, ym):
    if kind=="klines":
        url=f"{B}/klines/{sym}/{tf}/{sym}-{tf}-{ym}.zip"; out=f"data/{tf}/{sym}-{ym}.csv"
    else:
        url=f"{B}/fundingRate/{sym}/{sym}-fundingRate-{ym}.zip"; out=f"data/funding/{sym}-{ym}.csv"
    if os.path.exists(out) or os.path.exists(out+".none"): return 0
    os.makedirs(os.path.dirname(out),exist_ok=True)
    for a in range(3):
        try:
            b=urllib.request.urlopen(url,timeout=60).read()
            z=zipfile.ZipFile(io.BytesIO(b)); open(out,"wb").write(z.read(z.namelist()[0])); return 1
        except urllib.error.HTTPError as e:
            if e.code==404: open(out+".none","w").close(); return 0
        except Exception as e: pass
    return -1
def run(jobs, workers=24):
    n=ok=fail=0
    with cf.ThreadPoolExecutor(workers) as ex:
        for r in ex.map(lambda j:get(*j), jobs):
            n+=1; ok+=r==1; fail+=r==-1
    print("jobs",n,"downloaded",ok,"failed",fail)
if __name__=="__main__":
    kind=sys.argv[1]; tf=sys.argv[2]; months=sys.argv[3].split(","); syms=json.load(open(sys.argv[4]))
    run([(kind,s,tf,m) for s in syms for m in months])
