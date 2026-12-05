from fastlib import *
import tr as TR
from multiprocessing import Pool
def evt(N): 
    e=pd.read_pickle(f'/workspace/at10/ev_N{N}.pkl'); return e[(e.fam=='T')&(e.ph==0)]
E5=evt(5); E15t=evt(15)
def gen(leg,K,rr,hold,slmode):
    if leg=='T5':
        e=E5; fn={'cur':lambda df:np.clip(df.x.values,0.03,0.08),'tight':lambda df:np.clip(df.x.values,0.015,0.04),'wide':lambda df:np.clip(df.x.values*1.5,0.04,0.12)}[slmode]
    else:
        e=E15t; fn={'cur':lambda df:np.clip(2*df.atrp.values,0.01,0.08),'tight':lambda df:np.clip(1.5*df.atrp.values,0.01,0.05),'wide':lambda df:np.clip(3*df.atrp.values,0.015,0.12)}[slmode]
    t=TR.make_trades(e,fn,hold,rr,'rk15',K,leg)
    d=pd.DataFrame(t,columns=['Ts','Te','sym','d','g','sl','fund','leg','x','vr']).drop(columns=['x','vr']); d['w']=1.0; return d
V=[]
for leg in ('T5','T15'):
    V.append((leg,20,2,4320,'cur'))
    for K in (5,10): V.append((leg,K,2,4320,'cur'))
    for rr in (1,1.5,3): V.append((leg,20,rr,4320,'cur'))
    for h in (360,1440): V.append((leg,20,2,h,'cur'))
    for sm in ('tight','wide'): V.append((leg,20,2,4320,sm))
    V.append((leg,10,1.5,1440,'cur'))
def run(i):
    leg,K,rr,hold,sm=V[i]
    t=time.time(); d=addf(gen(leg,K,rr,hold,sm))
    lr=lambda a,b:(lambda x:(len(x),R(x).mean(),(R(x)>0).mean()))(d[(d.Ts>=a)&(d.Ts<b)])
    return (V[i],lr(*IS),lr(*OOS),lr(MON[3],MON[6]),lr(MON[6],MON[8]),time.time()-t)
if __name__=='__main__':
    with Pool(5) as p: res=p.map(run,range(len(V)),chunksize=1)
    pickle.dump(res,open('fast2.pkl','wb'))
    for (v,a,b,c,d_,t) in res:
        print(f"{str(v):34s} IS n{a[0]:6d} R {a[1]:+.3f} w{100*a[2]:3.0f}% | OOS n{b[0]:6d} R {b[1]:+.3f} w{100*b[2]:3.0f}% | JulSep {c[1]:+.3f} OctNov {d_[1]:+.3f} | {t:.0f}s")
