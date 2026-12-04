import os,sys,glob; os.environ['NO_P5']='1'; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np,pandas as pd
import old
D='/workspace/overhaul/r5/feb/'
syms=sorted({os.path.basename(f).split('-5m-')[0] for f in glob.glob(D+'*-5m-*.csv')})
def panel(days):
    idx=None; A={k:{} for k in 'ohlcq'}; OI={}
    for s in syms:
        k=pd.concat([pd.read_csv(f) if open(f).readline().startswith('open') else pd.read_csv(f,header=None) for f in sorted(glob.glob(D+f'{s}-5m-*.csv')) if any(d in f for d in days)])
        k=k.iloc[:,[0,1,2,3,4,7]]; k.columns=['t','o','h','l','c','q']; k=k.set_index('t').sort_index()
        for c_ in 'ohlcq': A[c_][s]=k[c_]
        m=pd.concat([pd.read_csv(f) for f in sorted(glob.glob(D+f'{s}-metrics-*.csv')) if any(d in f for d in days)])
        ts=pd.to_datetime(m.create_time).values.astype('datetime64[ms]').astype(np.int64)-300000
        OI[s]=pd.Series(m.sum_open_interest_value.values,index=ts)
    df={c_:pd.DataFrame(A[c_]).astype(float) for c_ in 'ohlcq'}; T=df['c'].index.values
    oi=pd.DataFrame(OI).reindex(T).astype(float)
    return T,{c_:df[c_].to_numpy(copy=True) for c_ in 'ohlcq'},oi.to_numpy(copy=True)
import csv
LOG=[(r['Date'],r['Symbol'],r['Action']) for f in ('history-1.csv','history-2.csv') for r in csv.DictReader(open('/home/box/ahh-ops/grok-desk/research/palm-old/'+f)) if r['Action'] in ('BUY','SELL')]
for days in (['2026-02-01','2026-02-02','2026-02-03'],['2026-01-15','2026-01-16']):
    T,P,OI=panel(days)
    old.P5=P; old.OI5=OI; old.U=np.ones((len(T)//12+2,len(syms)),bool); old.SY5=syms
    for tf in ('5m','15m'):
        F=old.build(tf); f={'5m':1,'15m':3}[tf]; Tt=T[:len(T)//f*f:f]
        fires={}
        for types in ('b','p','s'):
            Ls,Ss=old.signals(F,dict(N=20,v=2.0,ext=3.0,mat=36,oi=True,types=types,side='both'))
            fires[types]=(Ls,Ss)
        for d,sym,act in LOG:
            t=int(pd.Timestamp(d).timestamp()*1000)
            if sym not in syms or not (Tt[0]<t<Tt[-1]+86400000) or d[:10] not in days: continue
            j=syms.index(sym); out=[]
            for ty,(Ls,Ss) in fires.items():
                M=Ls if act=='BUY' else Ss
                cl=Tt+F['step']; w=(cl<=t)&(cl>t-30*60000)
                if M[w,j].any(): out.append(ty)
            print(tf,d[:16],sym,act,'rule types firing same side in prior 30 min:',out or 'none')
