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
