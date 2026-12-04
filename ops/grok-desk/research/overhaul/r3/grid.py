import sys,itertools,pickle; sys.path.insert(0,'.')
import eng; from eng import *
eng.LAG=1
A_L=dict(A15,w=2.0,v=3,name='A'); B_L=dict(B15,w=1.25,v=1.5,name='B'); H_L=dict(A1H,w=2.0,v=3,name='A1h')
LEGS={'A':(A15,A_L),'B':(B15,B_L),'H':(A1H,H_L)}
UNIS=[('hot15',K,x) for K in (10,15,20,30,50) for x in (False,True)]+[('liq',20,None),('liq',30,None),('blend',20,None)]
def legs(U,tf,p):
    if U[0]=='hot15': return leg_trades15(tf,p,U[1],0,U[2])
    return leg_trades(tf,p,(U[0],U[1]))
rows=[]
for U in UNIS:
    for ia,ib,ih in itertools.product((0,1),(0,1),(0,1)):
        tr=merge_legs(legs(U,'15m',LEGS['A'][ia]),legs(U,'15m',LEGS['B'][ib]),legs(U,'1h',LEGS['H'][ih]))
        for mp,cap in ((6,4),(10,6)):
            for rs in (1.0,0.75,0.5):
                risk={'15m':0.015*rs,'1h':0.01*rs}
                res={nm:port(tr,risk,maxpos=mp,cap={'15m':cap,'1h':cap},start=a,end=b) for nm,(a,b) in (('oos',OOS),('is',IS))}
                mon=[port(tr,risk,maxpos=mp,cap={'15m':cap,'1h':cap},start=MON[i],end=MON[i+1]) for i in range(8)]
                rows.append(dict(U=U,A=ia,B=ib,H=ih,mp=mp,rs=rs,**{f'{k}_{nm}':v for nm,r in res.items() for k,v in r.items() if k!='months'},months_oos=res['oos']['months'],mon=mon))
    print(U,'done',len(rows),flush=True)
pickle.dump(rows,open('grid.pkl','wb'))
