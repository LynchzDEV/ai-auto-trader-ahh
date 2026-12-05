import sys,collections,datetime as dt
from attrib import *
for desk in ['main','hf','fast']:
    tr,pos,acct,ex=load(desk)
    since=dt.datetime(2026,12,4,19,0,tzinfo=dt.timezone.utc) if desk!='fast' else dt.datetime(2000,1,1,tzinfo=dt.timezone.utc)
    agg=collections.defaultdict(lambda:[0,0,0.0,0.0])
    for x in tr:
        if t(x['close_time'])<since: continue
        if x['symbol']=='BVOLUSDT' and desk=='fast': continue
        o=t(x['open_time']); lg=leg(o,ex,x['symbol'],x['side'])
        a=agg[lg]; a[0]+=1; a[1]+= x['net_pnl']>0; a[2]+=x['net_pnl']
    up=collections.defaultdict(float);un=collections.Counter()
    for p in pos:
        lg=leg(t(p['open_time']),ex,p['symbol'],p['side'])
        up[lg]+=(p['mark']-p['entry'])*p['qty']*(1 if p['side']=='long' else -1); un[lg]+=1
    print('==',desk)
    for lg in sorted(set(agg)|set(up)):
        n,w,pn,_=agg[lg]; print(f'  {lg:16s} closed {n:3d} wins {w:3d} wr {100*w/max(n,1):5.1f}% net {pn:8.2f} | open {un[lg]} uPnL {up[lg]:7.2f}')
    print('  TOTAL closed', sum(a[0] for a in agg.values()), 'net %.2f'%sum(a[2] for a in agg.values()),'uPnL %.2f'%sum(up.values()))
