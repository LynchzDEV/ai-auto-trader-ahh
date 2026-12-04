import sys,pickle,time; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np
import feat as old
from feat import sim,t0,SY5,col15,FC
from lite import OOS,IS
COST=0.0024
def run(F,Ls,Ss,tf,mk_sl,ex,name,maxb):
    P=F['P']; o,h,l,c=P['o'],P['h'],P['l'],P['c']; step=F['step']; atrp=F['atr']/c
    out=[]
    for dd,Mk in ((1,Ls),(-1,Ss)):
        busy={}; ii,jjs=np.nonzero(Mk); order=np.lexsort((ii,jjs))
        for i,j in zip(ii[order],jjs[order]):
            jj=i+1
            if busy.get(j,-1)>=jj or jj>=len(c) or not np.isfinite(o[jj,j]): continue
            e=o[jj,j]; sl=mk_sl(i,j,dd,e); a=atrp[i,j] if np.isfinite(atrp[i,j]) else 0.01
            k_,v=ex['kind'],ex
            tp = v['tp']*sl if v.get('tp',0)>0 else 10.0
            if k_=='pct': act,trl=v.get('ta',0),v.get('td',0)
            elif k_=='atr': act,trl=v['ta']*a,v['td']*a
            elif k_=='r': act,trl=v['ta']*sl,v['td']*sl
            else: act,trl=0.0,0.0
            if v.get('tpmin'): tp=max(tp,v['tpmin'])
            k,r=sim(o[:,j],h[:,j],l[:,j],c[:,j],jj,dd,sl,tp,act,trl,maxb)
            if k<0: continue
            busy[j]=k; s=SY5[j]; fund=0.0
            if s in col15:
                ha=(jj*step)//3600000+1; hb=((k+1)*step)//3600000
                if hb>ha and ha>0: fund=(FC[hb-1,col15[s]]-FC[ha-1,col15[s]])*dd
            out.append((t0+jj*step,t0+(k+1)*step,s,dd,r,sl,fund,name,tf,float(np.nan_to_num(F['vr'][i,j]))))
    out.sort(key=lambda x:(x[0],-x[9])); return out
def stats(tr,lab):
    res=[]
    for nm,(a,b) in (('IS AprJun',IS),('OOS JulNov',OOS)):
        x=[t for t in tr if a<=t[0]<b]; d=(b-a)/86400000
        net=np.array([t[4]-COST-t[6] for t in x]); R=net/np.array([t[5] for t in x]); hold=np.array([(t[1]-t[0])/60000 for t in x])
        res.append(f"{nm} {len(x)/d:5.1f}/d net/tr {100*net.mean():+.3f}% R {R.mean():+.3f} win {np.mean(net>0):.2f} hold {np.median(hold):.0f}m")
    print(f'{lab:34s}',' | '.join(res),flush=True)
T5EX={'cur pct1.5/0.8 tp3R':dict(kind='pct',ta=0.015,td=0.008,tp=3,tpmin=0.035),
 'pct3/1.5 tp3R':dict(kind='pct',ta=0.03,td=0.015,tp=3,tpmin=0.035),
 'pct3/2 tp3R':dict(kind='pct',ta=0.03,td=0.02,tp=3,tpmin=0.035),
 'pct4/2 tp3R':dict(kind='pct',ta=0.04,td=0.02,tp=3,tpmin=0.035),
 'pct5/2.5 tp3R':dict(kind='pct',ta=0.05,td=0.025,tp=3,tpmin=0.035),
 'pct5/3 tp3R':dict(kind='pct',ta=0.05,td=0.03,tp=3,tpmin=0.035),
 'pct4/2 noTP':dict(kind='pct',ta=0.04,td=0.02,tp=0),
 'atr3/2 tp3R':dict(kind='atr',ta=3,td=2,tp=3,tpmin=0.035),
 'atr5/3 tp3R':dict(kind='atr',ta=5,td=3,tp=3,tpmin=0.035),
 'atr8/4 noTP':dict(kind='atr',ta=8,td=4,tp=0),
 'r1/0.7 tp3R':dict(kind='r',ta=1,td=0.7,tp=3,tpmin=0.035),
 'TP1R only':dict(kind='none',tp=1),'TP1.5R only':dict(kind='none',tp=1.5),
 'TP2R only':dict(kind='none',tp=2),'TP3R only':dict(kind='none',tp=3,tpmin=0.035)}
WEX={'cur r1/0.7 noTP':dict(kind='r',ta=1,td=0.7,tp=0),'r1.5/1':dict(kind='r',ta=1.5,td=1,tp=0),
 'r2/1':dict(kind='r',ta=2,td=1,tp=0),'atr5/3':dict(kind='atr',ta=5,td=3,tp=0),
 'TP1R':dict(kind='none',tp=1),'TP2R':dict(kind='none',tp=2),'TP3R':dict(kind='none',tp=3),'r1.5/1 tp3R':dict(kind='r',ta=1.5,td=1,tp=3)}
OUT={}
for tf in ('5m','15m'):
    F=old.build(tf); print(tf,'built',time.strftime('%H:%M'),flush=True)
    P=F['P']; c=P['c']; atrp=F['atr']/c
    if tf=='5m':
        Ls,Ss=F['TL'],F['TS']
        def msl(i,j,dd,e):
            sw=F['swl'][i,j] if dd==1 else F['swh'][i,j]
            s=abs(e-sw)/e if np.isfinite(sw) else 0.03
            return min(max(s,0.03),0.08)
        for nm,ex in T5EX.items():
            tr=run(F,Ls,Ss,tf,msl,ex,'T5',int(3*86400000//F['step'])); stats(tr,'T5 '+nm); OUT[('T5',nm)]=tr
    o,h,l=P['o'],P['h'],P['l']
    w,v=(2.5,4) if tf=='5m' else (1.5,2)
    with np.errstate(all='ignore'):
        lw=(np.fmin(o,c)-l)/F['atr']; uw=(h-np.fmax(o,c))/F['atr']; pos=(c-l)/np.maximum(h-l,1e-12)
        base=F['um']&(F['vr']>=v)
        Lw=base&(lw>=w)&(F['rsi']<=40)&(pos>=0.5); Sw=base&(uw>=w)&(F['rsi']>=60)&(pos<=0.5)
    def wsl(i,j,dd,e): return min(max(3*atrp[i,j],0.005),0.08)
    leg='W5' if tf=='5m' else 'W15'
    for nm,ex in WEX.items():
        tr=run(F,Lw,Sw,tf,wsl,ex,leg,int(240*60000//F['step'])); stats(tr,leg+' '+nm); OUT[(leg,nm)]=tr
    del F
pickle.dump(OUT,open('exits.pkl','wb')); print('done',flush=True)
