from h22 import *
d=feats(build()); d['R']=R(d); d['per']=np.where(d.Ts<OOS[0],'IS','OOS')
d['mon']=[int((Ts-MON[0])//(30.4*DAY)) for Ts in d.Ts]
import datetime as dt
d['m']=[dt.datetime.fromtimestamp(t/1000,dt.timezone.utc).strftime('%m') for t in d.Ts]
print('b7>0 share of trades',d.groupby('per').apply(lambda x:(x.b7>0).mean()))
for nm,key in (('all',d.R==d.R),('long',d.d==1),('short',d.d==-1)):
    x=d[key]
    print(nm); print(x.groupby(['per',x.b7>0]).R.agg(['count','mean']).round(3).to_string())
print('by month, b7>0 vs <=0 (all legs)'); print(d.groupby(['m',d.b7>0]).R.agg(['count','mean']).round(3).unstack().to_string())
print('by leg x b7'); print(d.groupby(['leg',d.b7>0,'per']).R.agg(['count','mean']).round(3).unstack().to_string())
print('b24 (24h btc) by side'); 
for s in (1,-1):
    x=d[d.d==s]; print(s, x.groupby(['per',pd.cut(x.b24,[-1,-0.02,0.02,1])]).R.agg(['count','mean']).round(3).to_string())
