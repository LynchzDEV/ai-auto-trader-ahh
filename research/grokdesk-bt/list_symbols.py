import urllib.request, re, json
syms=[]; marker=''
while True:
    u="https://s3-ap-northeast-1.amazonaws.com/data.binance.vision?delimiter=/&prefix=data/futures/um/monthly/klines/"+("&marker="+marker if marker else "")
    x=urllib.request.urlopen(u,timeout=30).read().decode()
    ps=re.findall(r"<Prefix>data/futures/um/monthly/klines/([^/<]+)/</Prefix>",x)
    syms+=ps
    m=re.search(r"<NextMarker>([^<]+)</NextMarker>",x)
    if not m: break
    marker=m.group(1)
syms=sorted(set(s for s in syms if s.endswith("USDT")))
json.dump(syms,open("data/symbols.json","w")); print(len(syms))
