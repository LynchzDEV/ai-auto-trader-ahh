from h22 import *
d=feats(build()); d['R']=R(d); d['per']=np.where(d.Ts<OOS[0],'IS','OOS')
d['bar']=(d.Ts//(15*60000))
cnt=d.groupby('bar').sym.transform('count'); d['clus']=cnt
d['clus_long']=d[d.d==1].groupby('bar').sym.transform('count'); 
for c in (1,2,3,4):
    m=(d.clus>=c) if c<4 else (d.clus>=4)
    print('cluster size>=%d'%c, d[m].groupby('per').R.agg(['count','mean']).round(3).to_dict())
print('cluster size ==1',d[d.clus==1].groupby('per').R.agg(['count','mean']).round(3).to_dict())
print('cluster>=3 vs <3 portfolio OOS/IS (skip clustered entries >2th in a bar)')
# simple filter: skip trade if its bar already has >=3 earlier signals ranked by vr order -> approximate by dropping clus>=4
for k in (3,4,5):
    x=d[d.clus<k].reset_index(drop=True)
    for nm,(r0,kl) in (('main',(0.015,0.4)),('hf',(0.03,0.6))):
        o=evalcfg(x,f'skip bars with >={k} signals',risk=r0,kill=kl); print(nm,fm(o)[:230])
