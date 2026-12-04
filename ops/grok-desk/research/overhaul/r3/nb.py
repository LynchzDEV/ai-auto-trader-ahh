import sys; sys.path.insert(0,'.')
import eng; from eng import *
eng.LAG=1
cache={}
def L(tf,leg,K):
    k=(tf,leg['name'],K)
    if k not in cache: cache[k]=leg_trades15(tf,leg,K,0,False)
    return cache[k]
print('KA KB KH | oos ret dd tpd cal | is ret dd tpd cal | months_pos | 5mo-walk')
for KA in (10,12):
  for KB in (15,18,20,22):
    for KH in (15,18,20,22):
        tr=merge_legs(L('15m',A15,KA),L('15m',B15,KB),L('1h',A1H,KH))
        risk={'15m':0.015,'1h':0.01}; cap={'15m':4,'1h':4}
        o=port(tr,risk,maxpos=6,cap=cap,start=OOS[0],end=OOS[1]); i=port(tr,risk,maxpos=6,cap=cap,start=IS[0],end=IS[1])
        mon=[port(tr,risk,maxpos=6,cap=cap,start=MON[j],end=MON[j+1])['ret'] for j in range(8)]
        print(KA,KB,KH,'|',round(o['ret'],3),round(o['mdd'],3),round(o['tpd'],2),round(o['cal'],2),'|',round(i['ret'],3),round(i['mdd'],3),round(i['tpd'],2),round(i['cal'],2),'|',sum(m>0 for m in mon),'/8',flush=True)
