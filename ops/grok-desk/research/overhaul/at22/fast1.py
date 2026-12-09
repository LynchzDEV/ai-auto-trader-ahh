from fastlib import *
from multiprocessing import Pool
base=pd.read_pickle('/workspace/at15/trades_fast.pkl'); base=addf(base)
print(base.groupby('leg').size().to_dict(),len(base))
V=[]
def add(name,sel=None,w=None,**kw): V.append((name,sel,w,kw))
add('CURRENT W5+T5+T15')
add('W5 only',lambda d:d.leg=='W5'); add('T5 only',lambda d:d.leg=='T5'); add('T15 only',lambda d:d.leg=='T15')
add('T5+T15 (drop W5)',lambda d:d.leg!='W5'); add('W5+T15 (drop T5)',lambda d:d.leg!='T5'); add('W5+T5 (drop T15)',lambda d:d.leg!='T15')
add('shorts only (all legs)',lambda d:d.d==-1); add('longs only (all legs)',lambda d:d.d==1)
add('T5 shorts only',lambda d:(d.leg!='T5')|(d.d==-1)); add('T15 shorts only',lambda d:(d.leg!='T15')|(d.d==-1))
add('W5 + T5 shorts only (drop T15)',lambda d:(d.leg=='W5')|((d.leg=='T5')&(d.d==-1)))
add('trend with BTC24h (long b24>0, short b24<0)',lambda d:(d.leg=='W5')|((d.d==1)&(d.b24>0))|((d.d==-1)&(d.b24<0)))
add('trend against BTC24h',lambda d:(d.leg=='W5')|((d.d==1)&(d.b24<=0))|((d.d==-1)&(d.b24>=0)))
add('trend with BTC7d',lambda d:(d.leg=='W5')|((d.d==1)&(d.b7>0))|((d.d==-1)&(d.b7<0)))
add('trend against BTC7d',lambda d:(d.leg=='W5')|((d.d==1)&(d.b7<=0))|((d.d==-1)&(d.b7>=0)))
add('BTC7d size 1.5/0.5 all',w=lambda d:np.where(d.b7>0,1.5,0.5))
add('T5/T15 shorts when BTC7d>0 only',lambda d:(d.leg=='W5')|((d.d==-1)&(d.b7>0)))
for r in (0.0025,0.005,0.01): add(f'risk {100*r:.2f}%',risk=r)
for m in (5,20): add(f'slots {m}',maxpos=m)
add('W5 only risk 3%',lambda d:d.leg=='W5',risk=0.03)
add('shorts only risk 1%',lambda d:d.d==-1,risk=0.01)
def run(i):
    name,sel,w,kw=V[i]; d=base if sel is None else base[sel(base)].reset_index(drop=True)
    ww=None if w is None else w(d)
    o=ev(d,name,w=ww,**kw); o['nT']=len(d); return o
if __name__=='__main__':
    t=time.time()
    with Pool(6) as p: res=p.map(run,range(len(V)),chunksize=1)
    pickle.dump(res,open('fast1.pkl','wb'))
    for o in res: print(fm(o))
    print('secs',time.time()-t)
