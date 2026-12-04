import sys,pickle,numpy as np,pandas as pd,numba,itertools; sys.path.insert(0,'.')
from lib import *
def wilder(x,n): return pd.DataFrame(x).ewm(alpha=1/n,adjust=False).mean().values
pc=np.vstack([C[:1],C[:-1]]); TR=np.fmax(Hh-L,np.fmax(np.abs(Hh-pc),np.abs(L-pc)))
ATR=wilder(TR,14); d=np.nan_to_num(np.diff(C,axis=0,prepend=C[:1]))
au=wilder(np.maximum(d,0),14); ad=wilder(np.maximum(-d,0),14); RSI=100-100/(1+au/np.maximum(ad,1e-12))
VR=QV/pd.DataFrame(QV).rolling(20).mean().shift(1).values
LW=np.minimum(O,C)-L; UW=Hh-np.maximum(O,C); POS=(C-L)/np.maximum(Hh-L,1e-12)
MASKS={'hot10':HOT,'liq20':(U>0)&(U<=20),'liq40':(U>0)&(U<=40)}
@numba.njit(cache=True)
def sim(O,Hh,L,C,ATR,Ls,Ss,F,ksl,rr,hold,risk,maxpos,cost):
    n,s=C.shape; ev=[]  # (entry t, exit t, pnl fraction of equity at entry)
    busy=np.zeros(s,np.int64)-1; openexit=np.zeros(n+hold+2,np.int64)
    # sequential: positions tracked by exit time
    ex_t=np.zeros(s,np.int64)-1
    for t in range(n-1):
        npos=0
        for j in range(s):
            if ex_t[j]>t: npos+=1
        for j in range(s):
            if npos>=maxpos: break
            if ex_t[j]>t: continue
            sd=0
            if Ls[t,j]: sd=1
            elif Ss[t,j]: sd=-1
            if sd==0: continue
            e=C[t,j]; a=ATR[t,j]
            if not (e>0) or not (a>0): continue
            sl=min(max(ksl*a/e,0.005),0.08); tp=sl*rr if rr>0 else 10.0
            f=min(risk/sl,3.0)
            stop=e*(1-sd*sl); tgt=e*(1+sd*tp); k=t+1; xr=0.0; done=False
            while k<n and k<=t+hold:
                o=O[k,j]; h=Hh[k,j]; l=L[k,j]; c=C[k,j]
                if not (c>0): xr=(C[k-1,j]/e-1)*sd; done=True; break
                if sd==1:
                    if o<=stop: xr=o/e-1; done=True; break
                    if l<=stop: xr=-sl; done=True; break
                    if h>=tgt: xr=max(tgt,o)/e-1; done=True; break
                else:
                    if o>=stop: xr=1-o/e; done=True; break
                    if h>=stop: xr=-sl; done=True; break
                    if l<=tgt: xr=1-min(tgt,o)/e; done=True; break
                k+=1
            if not done:
                k=min(k,n-1,t+hold); xr=(C[k,j]/e-1)*sd
            fu=0.0
            for q in range(t+1,k+1): fu+=F[q,j]
            ev.append((t,k,f*(xr-cost-sd*fu)))
            ex_t[j]=k; npos+=1
    return ev
def run(p,cost=0.0024):
    m=MASKS[p['U']]&OKCOL[None,:]
    base=(VR>=p['v'])&m
    Ls=base&(LW>=p['w']*ATR)&(RSI<=50-p['r'])&(POS>=0.5)
    Ss=base&(UW>=p['w']*ATR)&(RSI>=50+p['r'])&(POS<=0.5)
    if p['side']=='long': Ss[:]=False
    ev=sim(O,Hh,L,C,np.nan_to_num(ATR),np.nan_to_num(Ls).astype(bool),np.nan_to_num(Ss).astype(bool),F,p['ksl'],p['rr'],p['hold'],0.02,4,cost)
    r=np.zeros(N); ent=np.array([x[0] for x in ev],dtype=np.int64); pn=np.array([x[2] for x in ev])
    # realized equity: book at exit, compounding on equity at exit (approx)
    for (t,k,x) in ev: r[k]+=x
    return r,ent,pn>0
if __name__=="__main__":
    G=[dict(zip(k,v)) for k in [('w','v','r','side','ksl','rr','hold','U')] for v in itertools.product([1.5,2,2.5,3],[2,3,4],[5,10],['both','long'],[1.5,2,3],[0,2,3],[6,12,24],['hot10','liq20','liq40'])]
    rows=[(p,)+run(p) for p in G]
    pickle.dump(rows,open('res_wick1h.pkl','wb'))
    def sh(x): return x.mean()/max(x.std(),1e-12)*np.sqrt(8760)
    pick=[]; rr=np.zeros(N)
    for m in range(3,8):
        a,b=MI[m-3],MI[m]; best=None
        for i,(p,r,ent,win) in enumerate(rows):
            n=((ent>=a)&(ent<b)).sum(); ret=np.prod(1+r[a:b])-1
            if n<30 or ret<=0: continue
            s=sh(r[a:b]); 
            if best is None or s>best[0]: best=(s,i)
        pick.append(None if best is None else best[1])
        if best is not None: rr[MI[m]:MI[m+1]]=rows[best[1]][1][MI[m]:MI[m+1]]
    pickle.dump(dict(pick=pick,rr=rr),open('wf_wick1h.pkl','wb'))
    st=stats(rr); sel=[(m,i) for m,i in zip(range(3,8),pick) if i is not None]
    ntr=sum(((rows[i][2]>=MI[m])&(rows[i][2]<MI[m+1])).sum() for m,i in sel)
    wins=sum(rows[i][3][(rows[i][2]>=MI[m])&(rows[i][2]<MI[m+1])].sum() for m,i in sel)
    oos=np.array([np.prod(1+r[MI[3]:])-1 for p,r,_,_ in rows])
    print(f"wick1h: grid {len(rows)} | WF OOS ret {st['ret']*100:.1f}% mdd {st['mdd']*100:.1f}% sharpe {st['sh']:.2f} cal {st['cal']:.2f} trades {ntr} tpd {ntr/153:.1f} win {wins/max(ntr,1)*100:.0f}% worst month {st['worst']*100:.1f}% months {[round(x*100,1) for x in st['months']]}")
    print("  picks:",[None if i is None else rows[i][0] for i in pick])
    print(f"  all-config Jul-Nov ret: median {np.median(oos)*100:.1f}%  share>0 {np.mean(oos>0)*100:.0f}%  best {oos.max()*100:.1f}%")
    for u in MASKS:
        o=np.array([x for (p,_,_,_),x in zip(rows,oos) if p['U']==u]); print("   universe",u,"median",round(np.median(o)*100,1),"share>0",round(np.mean(o>0)*100))
