import sys; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np, old
from lite import OOS,IS,port,sim,t0
def wick_trades(F,tf,w,v,r,side,ex,name):
    P=F['P']; o,h,l,c=P['o'],P['h'],P['l'],P['c']; atr=F['atr']; step=F['step']
    with np.errstate(all='ignore'):
        lw=(np.fmin(o,c)-l)/atr; uw=(h-np.fmax(o,c))/atr; pos=(c-l)/np.maximum(h-l,1e-12); atrp=atr/c
        base=F['um']&(F['vr']>=v)
        Ls=base&(lw>=w)&(F['rsi']<=50-r)&(pos>=0.5); Ss=base&(uw>=w)&(F['rsi']>=50+r)&(pos<=0.5)
    if side=='long': Ss[:]=False
    out=[]; maxb=int(ex['hold']*60000//step)
    for dd,Mk in ((1,Ls),(-1,Ss)):
        busy={}; ii,jj_=np.nonzero(Mk); order=np.lexsort((ii,jj_))
        for i,j in zip(ii[order],jj_[order]):
            jj=i+1
            if jj>=len(c) or busy.get(j,-1)>=jj or not np.isfinite(o[jj,j]): continue
            sl=min(max(3*atrp[i,j],0.005),0.08); tp=sl*ex['rr'] if ex['rr']>0 else 10.0
            k,rr=sim(o[:,j],h[:,j],l[:,j],c[:,j],jj,dd,sl,tp,sl*ex['ta'] if ex['ta']>0 else 0.0,sl*ex['td'],maxb)
            if k<0: continue
            busy[j]=k; s=old.SY5[j]; fund=0.0
            if s in old.col15:
                ha=(jj*step)//3600000+1; hb=((k+1)*step)//3600000
                if hb>ha and ha>0: fund=(old.FC[hb-1,old.col15[s]]-old.FC[ha-1,old.col15[s]])*dd
            out.append((t0+jj*step,t0+(k+1)*step,s,dd,rr,sl,fund,name,tf,float(np.nan_to_num(F['vr'][i,j]))))
    out.sort(key=lambda x:(x[0],-x[9])); return out
EXA=dict(rr=4,ta=0,td=0,hold=1440); EXB=dict(rr=0,ta=1,td=0.7,hold=240)
def stats(tr,lab):
    res=[]
    for nm,(a,b) in (('AJ',IS),('JN',OOS)):
        x=[t for t in tr if a<=t[0]<b]; d=(b-a)/86400000
        if not x: res.append(f'{nm} none'); continue
        net=np.array([t[4]-0.0024-t[6] for t in x]); R=net/np.array([t[5] for t in x])
        res.append(f"{nm} n/day {len(x)/d:6.1f} net/trade {100*net.mean():+.3f}% R {R.mean():+.3f} shorts {np.mean([t[3]<0 for t in x]):.2f}")
    print(f'{lab:40s}',' | '.join(res),flush=True)
LEGS={}
for tf in ('5m','15m'):
    F=old.build(tf)
    for w,v in ((1.5,2),(2.0,2),(2.0,3),(2.5,4)):
        for ex,exn in ((EXA,'A'),(EXB,'B')):
            tr=wick_trades(F,tf,w,v,5 if exn=='A' else 10,'both',ex,f'wick{exn}'); stats(tr,f'{tf} wick{exn} both w{w} v{v}'); LEGS[(tf,'wick',exn,w,v)]=tr
    for ty in ('p','s','b'):
        p=dict(N=20,v=2.0,ext=5.0,mat=36,oi=False,types=ty,side='both',ta=0.015,td=0.008)
        tr=old.trades(F,p,tf); stats(tr,f'{tf} old-{ty} noOI both'); LEGS[(tf,'old',ty)]=tr
    del F
import pickle; pickle.dump(LEGS,open('/workspace/overhaul/r5/hf_legs.pkl','wb'))
