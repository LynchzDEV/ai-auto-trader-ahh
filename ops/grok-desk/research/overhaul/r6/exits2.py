from xlib import *
import feat
EX={'TP1.5R':dict(kind='none',tp=1.5),'TP2R':dict(kind='none',tp=2),'TP3R':dict(kind='none',tp=3),
 'atr5/3':dict(kind='atr',ta=5,td=3,tp=0),'atr5/3 tp3R':dict(kind='atr',ta=5,td=3,tp=3),'atr3/2 tp2R':dict(kind='atr',ta=3,td=2,tp=2),
 'r1.5/1 tp3R':dict(kind='r',ta=1.5,td=1,tp=3),'pct3/1.5 tp3R':dict(kind='pct',ta=0.03,td=0.015,tp=3)}
OUT={}
for tf in ('15m','5m'):
    F=feat.build(tf); print(tf,'built',time.strftime('%H:%M'),flush=True)
    P=F['P']; c=P['c']; o,h,l=P['o'],P['h'],P['l']; atrp=F['atr']/c
    maxb=int(3*86400000//F['step'])
    if tf=='15m':
        def msl(i,j,dd,e):
            sw=F['swl'][i,j] if dd==1 else F['swh'][i,j]
            s=abs(e-sw)/e if np.isfinite(sw) else 0.03
            return min(max(s,0.03),0.08)
        for slk in ('swing',2,3):
            f_=msl if slk=='swing' else (lambda i,j,dd,e,k=slk: min(max(k*atrp[i,j],0.01),0.08))
            for nm,ex in EX.items():
                tr=run(F,F['TL'],F['TS'],tf,f_,ex,'T15',maxb); stats(tr,f'T15 sl{slk} {nm}'); OUT[('T15',slk,nm)]=tr
    for w,v in ((2.0,2),(2.0,3),(2.5,4)) if tf=='5m' else ((1.5,2),(2.0,2),(2.0,3)):
        with np.errstate(all='ignore'):
            lw=(np.fmin(o,c)-l)/F['atr']; uw=(h-np.fmax(o,c))/F['atr']; pos=(c-l)/np.maximum(h-l,1e-12)
            base=F['um']&(F['vr']>=v)
            Lw=base&(lw>=w)&(F['rsi']<=40)&(pos>=0.5); Sw=base&(uw>=w)&(F['rsi']>=60)&(pos<=0.5)
        del lw,uw,pos,base
        for nm in ('atr5/3','TP2R','TP3R','atr5/3 tp3R'):
            tr=run(F,Lw,Sw,tf,lambda i,j,dd,e: min(max(3*atrp[i,j],0.005),0.08),EX[nm],'W'+tf,int(240*60000//F['step'])*2); stats(tr,f'W{tf} w{w}v{v} {nm}'); OUT[('W'+tf,w,v,nm)]=tr
    del F
pickle.dump(OUT,open('exits2.pkl','wb')); print('done',flush=True)
