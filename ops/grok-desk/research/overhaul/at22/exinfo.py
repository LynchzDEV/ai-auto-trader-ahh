import json,urllib.request
r=json.load(urllib.request.urlopen(urllib.request.Request('https://fapi.binance.com/fapi/v1/exchangeInfo',headers={'User-Agent':'paper-desk-research'}),timeout=20))
s={x['symbol']:x for x in r['symbols']}
json.dump(sorted(k for k,v in s.items() if v['status']=='TRADING' and v['contractType']=='PERPETUAL' and v['quoteAsset']=='USDT'),open('binance_perps.json','w'))
for k in 'BTW HANA BEAT LAB ZRO XPL AGT MARSCOIN FARTCOIN BVOL MNT SOXL SOXS IDOL BIGTIME EVAA HUSDT'.split():
    k=k if k.endswith('USDT') else k+'USDT'; print(k, s.get(k,{}).get('status'), s.get(k,{}).get('onboardDate'))
