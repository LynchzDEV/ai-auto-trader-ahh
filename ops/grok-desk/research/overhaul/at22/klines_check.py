import json,urllib.request,time,datetime as dt
def get(u):
    r=urllib.request.urlopen(urllib.request.Request(u,headers={'User-Agent':'paper-desk-research'}),timeout=15); return json.load(r)
st=1796425200
print(dt.datetime.utcfromtimestamp(st))
for s in ['LAB','BEAT','ZRO']:
    try:
        b=get(f'https://fapi.binance.com/fapi/v1/klines?symbol={s}USDT&interval=5m&startTime={(st-300)*1000}&limit=5')
        print(s,'BIN',[(dt.datetime.utcfromtimestamp(k[0]/1000).strftime('%H:%M'),k[1],k[2],k[3],k[4]) for k in b])
    except Exception as e: print(s,'BIN err',e)
    try:
        g=get(f'https://api.gateio.ws/api/v4/futures/usdt/candlesticks?contract={s}_USDT&interval=5m&from={st-300}&limit=5')
        print(s,'GATE',[(dt.datetime.utcfromtimestamp(k['t']).strftime('%H:%M'),k['o'],k['h'],k['l'],k['c']) for k in g])
    except Exception as e: print(s,'GATE err',e)
    time.sleep(1)
