import sys,pickle,numpy as np; sys.path.insert(0,'.')
from wick1h import *
def show(name,r,ent,win,a=MI[3],b=N):
    st=stats(r,a=a,b=b); m=(ent>=a)&(ent<b)
    print(f"{name:55s} ret {st['ret']*100:7.1f}% mdd {st['mdd']*100:5.1f}% cal {st['cal']:5.2f} n {m.sum():4d} tpd {m.sum()/((b-a)/24):.2f} win {win[m].mean()*100:4.1f}% worst {st['worst']*100:6.1f}% months {[round(x*100,1) for x in st['months']]}")
P1=dict(w=1.5,v=2,r=10,side='both',ksl=1.5,rr=2,hold=12,U='hot10')
P4=dict(w=2.5,v=4,r=10,side='both',ksl=1.5,rr=3,hold=12,U='hot10')
for nm,P in (("P1 (picked on Apr-Jun)",P1),("P4 (picked on Aug-Oct)",P4)):
    r,e,w=run(P); show(nm+" IS Apr-Jun",r,e,w,a=0,b=MI[3]); show(nm+" Jul-Nov frozen",r,e,w)
    r,e,w=run(P,cost=0.004); show(nm+" Jul-Nov 2x slippage",r,e,w)
    for k,vals in (('w',[1.25,1.75,2.0]),('v',[1.5,3]),('ksl',[1,2,3]),('hold',[6,24]),('r',[5,15])):
        for x in vals:
            q=dict(P); q[k]=x; r,e,w=run(q); show(f"  {nm[:2]} {k}={x}",r,e,w)
# combined portfolio
wf=pickle.load(open('wf_wick1h.pkl','rb'))['rr']; wk=np.load('wick_r.npy')
show("wick15 combo 3% (deployed)",wk,np.array([0]),np.array([True]))
show("wick1h walk-forward 2%",wf,np.array([0]),np.array([True]))
for a_,b_ in ((0.5,0.5),(1,1),(0.6,0.4)):
    show(f"combined {a_}*wick15 + {b_}*wick1h",a_*wk+b_*wf,np.array([0]),np.array([True]))
print("daily corr wick15 vs wick1h:",np.corrcoef(wk[MI[3]:].reshape(-1,24).sum(1) if (N-MI[3])%24==0 else 0, wf[MI[3]:].reshape(-1,24).sum(1))[0,1])
