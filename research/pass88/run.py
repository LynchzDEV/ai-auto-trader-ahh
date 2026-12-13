from bt import *
import datetime
ms=lambda s:int(datetime.datetime.strptime(s,'%Y-%m-%d').replace(tzinfo=datetime.timezone.utc).timestamp()*1000)
F,U=build(P); bt=btc_of(F)
FD,UD=build(D); btd=btc_of(FD)
IS=(ms('2026-04-10'),ms('2026-08-01')); OOS=(ms('2026-08-01'),ms('2026-12-01')); DEC=(ms('2026-12-01'),ms('2026-12-14'))
def ev(name,cand,sl,rr,hold):
    out={}
    for lab,(FF,UU,bb,(a,b)) in {'IS':(F,U,bt,IS),'OOS':(F,U,bt,OOS),'DEC':(FD,UD,btd,DEC)}.items():
        out[lab]=sim(FF,signals(FF,UU,cand,a,b,bb),sl,rr,hold)
    print(name,json.dumps(out),flush=True); return out
grid=[]
ev('A wick1h short h16 (trial-wick1h)',wickfade(3,3,10,'short'),2,2,16)
ev('A wick1h short h8 (trial-wick1h-h480)',wickfade(3,3,10,'short'),2,2,8)
for cf in (0.2,0.4):
    ev(f'A1 wick1h short h8 skip coin 72h>+{int(cf*100)}%',wickfade(3,3,10,'short',coinf=cf),2,2,8)
ev('A2 wick1h short h8 skip BTC 24h>+1%',wickfade(3,3,10,'short',btcf=0.01),2,2,8)
for sl,rr,hold in ((3,2,8),(3,2,24),(2,3,24)):
    ev(f'A3 wick1h short sl{sl} rr{rr} h{hold}',wickfade(3,3,10,'short'),sl,rr,hold)
ev('A4 wick1h both h8',wickfade(3,3,10,'both'),2,2,8)
for b,v in ((2,3),(2,5),(3,3)):
    for side in ('long','both'):
        for sl,rr,hold in ((1.5,2,8),(2,3,24)):
            ev(f'B momo body{b}ATR vol{v}x {side} sl{sl} rr{rr} h{hold}',momo(b,v,side),sl,rr,hold)
