import sys,os,pickle,time
sys.path.insert(0,'/workspace/at1'); sys.path.insert(0,'/workspace/at10'); sys.path.insert(0,'/workspace/at15code')
from lib1 import *
import port2 as PT
import sim as S15
os.chdir('/workspace/at22')
DAY=86400000
jb=SY.index('BTCUSDT'); BC=np.asarray(P[3,jb]).astype(float)
def addf(df):
    e=((df.Ts.values-T0)//60000).astype(int)-2
    df=df.copy()
    df['b7']=np.where(e>=10080,BC[e]/BC[np.maximum(e-10080,0)]-1,0.0); df['b24']=np.where(e>=1440,BC[e]/BC[np.maximum(e-1440,0)]-1,0.0)
    return df
def R(d): return (d.g-0.0024-d.fund)/d.sl
RISK,KILL,MAXP,LEV,CAP,DL=0.02,0.6,10,10.0,1.5,0.3
def chrono(d,start,end,risk=RISK,maxpos=MAXP,w=None,ddscale=None):
    tr=[(r.Ts,r.Te,r.sym,r.d,r.g,r.sl,r.fund,'',r.leg,0.0) for r in d.itertuples()]
    ww=list(d.w.values*(1 if w is None else w))
    return PT.port2(tr,risk,start,end,w=ww,maxpos=maxpos,lev=LEV,mm=0.15,dl=DL,kill=KILL,ddscale=ddscale)
_seq={}
def boot(d,start,end,risk=RISK,maxpos=MAXP,w=None,thr=((9,1),(9,1)),am=(1.0,0.02),paths=3000,H=180):
    dd=d if w is None else d.assign(w=d.w.values*w)
    D=S15.Data(dd,start,end)
    key=(D.nd,paths,H)
    if key not in _seq: _seq[key]=S15.make_seq(D.nd,paths,H,1,seed=7)
    p=S15.params(risk,maxpos,cap=CAP,lev=LEV,dl=DL,kill=KILL,target=2.0,thr=thr,am=am)
    return S15.evaluate(D,_seq[key],p)
def ev(d,name,**kw):
    o=dict(name=name)
    w=kw.pop('w',None)
    for tag,(a,b) in (('IS',IS),('OOS',OOS),('OOS_JulSep',(MON[3],MON[6])),('OOS_OctNov',(MON[6],MON[8]))):
        c=chrono(d,a,b,w=w,**kw); x=d[(d.Ts>=a)&(d.Ts<b)]
        o[tag]=dict(ret=c['ret'],mdd=c['mdd'],n=c['n'],R=float(R(x).mean()) if len(x) else 0.0,win=float((R(x)>0).mean()) if len(x) else 0.0,kill=c['kill'])
    o['bootOOS']=boot(d,*OOS,w=w,**kw); o['bootIS']=boot(d,*IS,w=w,**kw)
    return o
def fm(o):
    i,x=o['IS'],o['OOS']; b=o['bootOOS']; bi=o['bootIS']
    kl=lambda t:('%3.0fd'%t if t else ' -- ')
    return (f"{o['name'][:44]:44s} | OOS ret {100*x['ret']:+6.0f}% dd {100*x['mdd']:3.0f}% kill {kl(x['kill'])} n {x['n']:5d} R {x['R']:+.3f} win {100*x['win']:3.0f}% | IS ret {100*i['ret']:+5.0f}% dd {100*i['mdd']:3.0f}% kill {kl(i['kill'])} R {i['R']:+.3f} | P(2x<=180d) OOS {100*b['p90']*0+100*float(np.mean([1])) if False else 100*b['phit']:4.0f}% pkill {100*b['pblow']:4.0f}% | IS P2x {100*bi['phit']:3.0f}% pkill {100*bi['pblow']:3.0f}%")
