"""AT-22 research harness (PAPER research only, BACKTEST not live). main/hf = wick_combo_v3 reconstruction (A15 top10 + B long-wick top20 + A1h top18)
on the AT-10 398-coin 1m data; portfolio sim = at1/port2.port2 (chronological) + at15 day-block bootstrap for median days to 2x."""
import sys,os,pickle,functools,time
sys.path.insert(0,'/workspace/at1'); sys.path.insert(0,'/workspace/at10'); sys.path.insert(0,'/workspace/at15code')
from lib1 import *   # chdir /workspace/at1; E15,E60 (fam W); trades2, sel, arr, P, SY, T0, MON, IS, OOS
import port2 as PT
import sim as S15
os.chdir('/workspace/at22')
a15=E15[E15.ph==0]; a60=E60[E60.ph==0]
Bev=E15[(E15.d==1)&(E15.ph==0)]
SYI={s:i for i,s in enumerate(SY)}
jb=SY.index('BTCUSDT'); BC=np.asarray(P[3,jb]).astype(float)
DAY=86400000
def legA15(K=10,w=2.5,v=4,r=5,k=3,rr=4,hold=1440,ta=0.,tb=0.,side=0,rank='rk15'):
    return trades2(sel(a15,w,v,r,side),k,hold,rr,K=K,rank_col=rank,ta=ta,tb=tb,delay=1,leg='A15')
def legB(K=20,w=1.5,v=2,r=10,k=3,ta=1.,tb=0.7,hold=240,rank='rk15'):
    return trades2(Bev[(Bev.x>=w)&(Bev.vr>=v)&(Bev.rsi<=50-r)],k,hold,100.0,K=K,rank_col=rank,ta=ta,tb=tb,delay=1,leg='B')
def legA1h(K=18,w=2.5,v=4,r=5,k=3,rr=4,hold=1440,ta=0.,tb=0.,side=0):
    return trades2(sel(a60,w,v,r,side),k,hold,rr,K=K,rank_col='rk15',ta=ta,tb=tb,delay=1,leg='A1h')
_c={}
def L(name,**kw):
    key=(name,tuple(sorted(kw.items())))
    if key not in _c: _c[key]={'A15':legA15,'B':legB,'A1h':legA1h}[name](**kw)
    return _c[key]
def todf(tr,w=1.0):
    d=pd.DataFrame(tr,columns=['Ts','Te','sym','d','g','sl','fund','leg','x','vr']).drop(columns=['x','vr']); d['w']=w; return d
_cl={}
def closes(sym):
    j=SYI[sym]
    if j not in _cl:
        if len(_cl)>80: _cl.clear()
        _cl[j]=np.asarray(P[3,j]).astype(float)
    return _cl[j]
def feats(df):
    """per-trade regime features at the entry minute: btc 7d/24h return, stretch (coin 24h move in the faded direction)"""
    e=((df.Ts.values-T0)//60000).astype(int)-2
    df=df.copy(); df['b7']=[BC[k]/BC[k-10080]-1 if k>=10080 and BC[k]>0 and BC[k-10080]>0 else 0.0 for k in e]
    df['b24']=[BC[k]/BC[k-1440]-1 if k>=1440 and BC[k]>0 and BC[k-1440]>0 else 0.0 for k in e]
    st=[]
    for s,k,d in zip(df.sym.values,e,df.d.values):
        c=closes(s); st.append(-d*(c[k]/c[k-1440]-1) if k>=1440 and c[k]>0 and c[k-1440]>0 else np.nan)
    df['st']=st; return df
def build(A=dict(),B=dict(),H=dict(),wA=1.0,wB=1.0,wH=2/3,legs='ABH'):
    parts=[]
    if 'A' in legs: parts.append(todf(L('A15',**A),wA))
    if 'B' in legs: parts.append(todf(L('B',**B),wB))
    if 'H' in legs: parts.append(todf(L('A1h',**H),wH))
    d=pd.concat(parts).sort_values('Ts',kind='stable').reset_index(drop=True); return d
def R(d): return (d.g-0.0024-d.fund)/d.sl
def chrono(d,risk,kill,start,end,maxpos=6,ddscale=None,w=None):
    tr=[(r.Ts,r.Te,r.sym,r.d,r.g,r.sl,r.fund,'', r.leg,0.0) for r in d.itertuples()]
    ww=list(d.w.values*(1 if w is None else w))
    return PT.port2(tr,risk,start,end,w=ww,maxpos=maxpos,lev=20,mm=0.15,dl=0.2,kill=kill,ddscale=ddscale)
_seq={}
def boot(d,risk,kill,start,end,maxpos=6,thr=((9,1),(9,1)),am=(1.0,0.02),paths=6000,H=300,w=None):
    dd=d if w is None else d.assign(w=d.w.values*w)
    D=S15.Data(dd,start,end)
    if D.n==0: return dict(med=np.inf,p60=0,pblow=0,p90=0)
    key=(D.nd,paths,H)
    if key not in _seq: _seq[key]=S15.make_seq(D.nd,paths,H,1,seed=7)
    p=S15.params(risk,maxpos,cap=3.0,lev=20.0,dl=0.2,kill=kill,target=2.0,thr=thr,am=am)
    return S15.evaluate(D,_seq[key],p)
def evalcfg(d,name,risk=0.015,kill=0.4,maxpos=6,ddscale=None,w=None,thr=((9,1),(9,1)),am=(1.0,0.02),bootp=True):
    out=dict(name=name)
    for tag,(a,b) in (('IS',IS),('OOS',OOS),('OOS_JulSep',(MON[3],MON[6])),('OOS_OctNov',(MON[6],MON[8]))):
        c=chrono(d,risk,kill,a,b,maxpos,ddscale,w); x=d[(d.Ts>=a)&(d.Ts<b)]
        out[tag]=dict(ret=c['ret'],mdd=c['mdd'],n=c['n'],R=float(R(x).mean()) if len(x) else 0.0,win=float((R(x)>0).mean()) if len(x) else 0.0,kill=c['kill'])
    if bootp:
        out['bootOOS']=boot(d,risk,kill,*OOS,maxpos=maxpos,thr=thr,am=am,w=w); out['bootIS']=boot(d,risk,kill,*IS,maxpos=maxpos,thr=thr,am=am,w=w)
    return out
def fm(o):
    i,x=o['IS'],o['OOS']; b=o.get('bootOOS',{}); bi=o.get('bootIS',{})
    md=b.get('med',float('nan')); mi=bi.get('med',float('nan'))
    return (f"{o['name'][:46]:46s} | OOS ret {100*x['ret']:+6.0f}% dd {100*x['mdd']:3.0f}% n {x['n']:4d} R {x['R']:+.3f} win {100*x['win']:3.0f}% | Jul-Sep {100*o['OOS_JulSep']['ret']:+4.0f}% Oct-Nov {100*o['OOS_OctNov']['ret']:+4.0f}% | "
            f"IS ret {100*i['ret']:+5.0f}% dd {100*i['mdd']:3.0f}% R {i['R']:+.3f} | 2x med OOS {md:5.0f}d pblow {100*b.get('pblow',0):4.1f}% | 2x med IS {mi:5.0f}d")
