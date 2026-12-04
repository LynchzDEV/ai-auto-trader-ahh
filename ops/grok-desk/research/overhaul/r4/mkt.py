import requests,time,json
B='https://www.binance.com/fapi/v1/'
st=int(time.mktime(time.strptime('2026-12-03 16:15','%Y-%m-%d %H:%M')))*1000 - time.timezone*0  # treat as UTC below
import calendar; st=calendar.timegm(time.strptime('2026-12-03 16:15','%Y-%m-%d %H:%M'))*1000
def k(s,iv='1h',lim=30):
    return requests.get(B+'klines',params=dict(symbol=s,interval=iv,startTime=st,limit=lim),timeout=20).json()
for s in ('BTCUSDT','ETHUSDT','SOLUSDT'):
    x=k(s,'15m',100); o=float(x[0][1]); c=float(x[-1][4]); lo=min(float(b[3]) for b in x); hi=max(float(b[2]) for b in x)
    print(s,'open',o,'last',c,f'chg {100*(c/o-1):.2f}% hi {100*(hi/o-1):.2f}% lo {100*(lo/o-1):.2f}% bars',len(x))
t=requests.get(B+'ticker/24hr',timeout=20).json()
t=[r for r in t if r['symbol'].endswith('USDT') and float(r['quoteVolume'])>=5e7]
import statistics
ch=[float(r['priceChangePercent']) for r in t]
print('perps qv>=50M:',len(t),'median 24h chg %.2f%%'%statistics.median(ch),'share down %.0f%%'%(100*sum(c<0 for c in ch)/len(ch)))
t.sort(key=lambda r:-float(r['quoteVolume']))
print('top20 by volume 24h chg:',[(r['symbol'][:-4],round(float(r['priceChangePercent']),1)) for r in t[:20]])
