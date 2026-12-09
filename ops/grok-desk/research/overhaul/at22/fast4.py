from fastlib import *
import tr as TR
e=pd.read_pickle('/workspace/at10/ev_N5.pkl'); E5=e[(e.fam=='W')&(e.ph==0)]; del e
def mk(w,v,K,rr,k,r=10):
    ev=E5[(E5.x>=w)&(E5.vr>=v)&(((E5.d==1)&(E5.rsi<=50-r))|((E5.d==-1)&(E5.rsi>=50+r)))]
    t=TR.make_trades(ev,lambda df:np.clip(k*df.atrp.values,0.005,0.08),480,rr,'rk15',K,'W5s')
    d=pd.DataFrame(t,columns=['Ts','Te','sym','d','g','sl','fund','leg','x','vr']).drop(columns=['x','vr']); d['w']=1.0; return addf(d)
cells={'W5s w3 v10 top10 rr2 sl4':(3,10,10,2,4),'W5s w3 v10 top20 rr2 sl4':(3,10,20,2,4),'W5s w3 v10 top10 rr3 sl3':(3,10,10,3,3),'W5s w3 v4 top10 rr2 sl4':(3,4,10,2,4),'W5 current (2.5/4x top20 rr2 sl3)':(2.5,4,20,2,3)}
for nm,c in cells.items():
    d=mk(*c)
    d['m']=pd.to_datetime(d.Ts,unit='ms',utc=True).dt.month
    mon=d.groupby('m').apply(lambda x:(len(x),round(R(x).mean(),2))).to_dict()
    print(nm,'n',len(d),'monthly (n,R):',mon)
    for r in (0.02,0.03,0.04):
        o=ev(d,f'{nm} @{100*r:.0f}%',risk=r); print(fm(o).replace('P(2x<=180d)','P2x'))
