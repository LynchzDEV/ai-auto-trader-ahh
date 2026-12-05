from fastlib import *
import tr as TR, itertools
from multiprocessing import Pool
e=pd.read_pickle('/workspace/at10/ev_N5.pkl'); E5=e[(e.fam=='W')&(e.ph==0)]; del e
print(len(E5),flush=True)
def cell(c):
    w,v,r,K,rr,k=c
    ev=E5[(E5.x>=w)&(E5.vr>=v)&(((E5.d==1)&(E5.rsi<=50-r))|((E5.d==-1)&(E5.rsi>=50+r)))]
    if len(ev)==0: return c,None
    t=TR.make_trades(ev,lambda df:np.clip(k*df.atrp.values,0.005,0.08),480,rr,'rk15',K,'W5')
    d=pd.DataFrame(t,columns=['Ts','Te','sym','d','g','sl','fund','leg','x','vr'])
    out=[]
    for a,b in (IS,OOS,(MON[3],MON[6]),(MON[6],MON[8])):
        x=d[(d.Ts>=a)&(d.Ts<b)]
        out.append((len(x),float(((x.g-0.0024-x.fund)/x.sl).mean()) if len(x) else 0.0))
    return c,out
if __name__=='__main__':
    grid=list(itertools.product((2.5,3,4),(4,6,10),(10,),(10,20),(1.5,2,3),(2,3,4)))
    with Pool(6) as p: res=p.map(cell,grid,chunksize=2)
    res=[(c,o) for c,o in res if o and o[0][0]>=40 and o[1][0]>=80]
    pickle.dump(res,open('fast3.pkl','wb'))
    res.sort(key=lambda x:-x[1][0][1])
    print('cells',len(res),'| frac OOS R>0 overall',np.mean([o[1][1]>0 for c,o in res]),'| frac IS>0',np.mean([o[0][1]>0 for c,o in res]))
    print('top-8 by IS R -> their OOS R:')
    for c,o in res[:8]: print(c,'IS n%d R%+.3f | OOS n%d R%+.3f | JS %+.3f ON %+.3f'%(o[0][0],o[0][1],o[1][0],o[1][1],o[2][1],o[3][1]))
    print('best cells by OOS R (flag: IS-also>0):')
    for c,o in sorted(res,key=lambda x:-x[1][1][1])[:6]: print(c,'IS n%d R%+.3f | OOS n%d R%+.3f | JS %+.3f ON %+.3f'%(o[0][0],o[0][1],o[1][0],o[1][1],o[2][1],o[3][1]))
    both=[(c,o) for c,o in res if o[0][1]>0.05 and o[1][1]>0.05]
    print('cells with IS>+0.05 and OOS>+0.05:',len(both)); 
    for c,o in both[:8]: print(c,'IS n%d R%+.3f | OOS n%d R%+.3f'%(o[0][0],o[0][1],o[1][0],o[1][1]))
    print('median IS R %+.3f median OOS R %+.3f'%(np.median([o[0][1] for c,o in res]),np.median([o[1][1] for c,o in res])))
