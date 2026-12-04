import sys; sys.path.insert(0,'.')
import eng; from eng import *
eng.LAG=1
cache={}
def L(tf,leg,K):
    k=(tf,leg['name'],K)
    if k not in cache: cache[k]=leg_trades15(tf,leg,K,0,False)
    return cache[k]
print('KA KB KH mp rs | oos ret dd tpd cal | is ret dd tpd | months_pos')
for KA,KB,KH in [(10,10,10),(12,12,12),(16,16,16),(18,18,18),(20,20,20),(22,22,22),(25,25,25),(20,20,10),(20,10,20),(10,20,20),(20,10,10),(10,20,10),(10,10,20)]:
    tr=merge_legs(L('15m',A15,KA),L('15m',B15,KB),L('1h',A1H,KH))
    for mp in (6,8):
        for rs in (0.75,1.0):
            risk={'15m':0.015*rs,'1h':0.01*rs}; cap={'15m':4,'1h':4}
            o=port(tr,risk,maxpos=mp,cap=cap,start=OOS[0],end=OOS[1]); i=port(tr,risk,maxpos=mp,cap=cap,start=IS[0],end=IS[1])
            mon=[port(tr,risk,maxpos=mp,cap=cap,start=MON[j],end=MON[j+1])['ret'] for j in range(8)]
            print(KA,KB,KH,mp,rs,'|',round(o['ret'],3),round(o['mdd'],3),round(o['tpd'],2),round(o['cal'],2),'|',round(i['ret'],3),round(i['mdd'],3),round(i['tpd'],2),'|',sum(m>0 for m in mon),'/8',flush=True)
