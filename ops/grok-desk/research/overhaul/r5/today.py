import os,sys,time,requests,calendar; os.environ['NO_P5']='1'; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np,pandas as pd
import old
B='https://www.binance.com'
syms=['BTCUSDT','ETHUSDT','SOLUSDT','EVAAUSDT','STRKUSDT','KORUUSDT','AIAUSDT','FIGHTUSDT','ZECUSDT','MINIMAXUSDT','STABLEUSDT','MEMEUSDT','RIVERUSDT','AGTUSDT','PARTIUSDT','HYPEUSDT','XRPUSDT','NEARUSDT','1000PEPEUSDT','FHEUSDT']
st=calendar.timegm(time.strptime('2026-12-03 08:00','%Y-%m-%d %H:%M'))*1000  # warm-up before 16:15Z
def get(u,**kw):
    for _ in range(6):
        r=requests.get(B+u,params=kw,timeout=20)
        if r.status_code==200: return r.json()
        time.sleep(1.5)
    return []
K={};OI={}
for s in syms:
    rows=[]; t=st
    while True:
        x=get('/fapi/v1/klines',symbol=s,interval='5m',startTime=t,limit=1500)
        if not x: break
        rows+=x; t=x[-1][0]+300000
        if len(x)<1500: break
    d=pd.DataFrame([[r[0],float(r[1]),float(r[2]),float(r[3]),float(r[4]),float(r[7])] for r in rows],columns=list('tohlcq')).set_index('t')
    d=d[d.index+300000<=time.time()*1000]
    K[s]=d
    o=get('/futures/data/openInterestHist',symbol=s,period='5m',limit=500)
    OI[s]=pd.Series({r['timestamp']-300000:float(r['sumOpenInterestValue']) for r in o})
T=sorted(set().union(*[d.index for d in K.values()])); T=np.array(T)
P={c:pd.DataFrame({s:K[s][c] for s in syms}).reindex(T).to_numpy(copy=True) for c in 'ohlcq'}
oi=pd.DataFrame(OI).reindex(T)[syms].to_numpy(copy=True)
old.P5=P; old.OI5=oi; old.U=np.ones((len(T)//12+2,len(syms)),bool); old.SY5=syms
a=calendar.timegm(time.strptime('2026-12-03 16:15','%Y-%m-%d %H:%M'))*1000
for tf in ('5m','15m'):
    F=old.build(tf); f={'5m':1,'15m':3}[tf]; Tt=T[:len(T)//f*f:f]
    for oiflag in (True,False):
        for ty in ('b','p','s'):
            Ls,Ss=old.signals(F,dict(N=20,v=2.0,ext=3.0,mat=36,oi=oiflag,types=ty,side='both'))
            w=(Tt>=a)[:,None]
            sh=[(pd.Timestamp(Tt[i]+F['step'],unit='ms').strftime('%H:%M'),syms[j][:-4]) for i,j in zip(*np.nonzero(Ss&w))]
            lg=int((Ls&w).sum())
            print(tf,'OI' if oiflag else 'noOI',ty,'shorts',len(sh),'longs',lg,'first shorts (UTC):',sh[:12])
