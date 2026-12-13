# fetch recent 1h klines (to Dec 13) for liquid USDT perps from www.binance.com/fapi/v1 ; stops on 418/429
import json, urllib.request, urllib.error, time, pickle, numpy as np, sys
B='https://www.binance.com/fapi/v1'
def get(u):
    req=urllib.request.Request(u,headers={'User-Agent':'Mozilla/5.0'})
    try: return json.load(urllib.request.urlopen(req,timeout=20))
    except urllib.error.HTTPError as e:
        if e.code in (418,429): print('BAN/RATE',e.code); sys.exit(2)
        raise
tk=get(B+'/ticker/24hr')
syms=[t['symbol'] for t in tk if t['symbol'].endswith('USDT') and t['symbol'].isascii() and float(t['quoteVolume'])>=8e6]
print('syms',len(syms))
D={}
for i,s in enumerate(syms):
    k=get(B+f'/klines?symbol={s}&interval=1h&limit=500')
    a=np.array([[float(x[0]),float(x[1]),float(x[2]),float(x[3]),float(x[4]),float(x[7])] for x in k])
    D[s]=a[:-1]  # drop open bar
    time.sleep(0.25)
pickle.dump(D,open('/workspace/optpass-1213/pdec.pkl','wb'))
print('ok',len(D))
