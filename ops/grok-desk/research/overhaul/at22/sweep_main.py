from h22 import *
from multiprocessing import Pool
import h22
def wspec(d,spec):
    if spec is None: return None
    k,*a=spec; b7=d.b7.values; b24=d.b24.values; st=d.st.values; s=d.d.values
    if k=='b7size': return np.where(b7>0,1.5,0.5)                      # desk9 rule for all trades
    if k=='b7size_long': return np.where(s==1,np.where(b7>0,1.5,0.5),1.0)
    if k=='b7size_short': return np.where(s==-1,np.where(b7>0,1.5,0.5),1.0)
    if k=='b7size_rev': return np.where(b7>0,0.5,1.5)
    if k=='b7align': return np.where((s==1)&(b7>0)|(s==-1)&(b7<=0),1.5,0.5)   # trade with BTC 7d trend
    if k=='b7counter': return np.where((s==1)&(b7>0)|(s==-1)&(b7<=0),0.5,1.5)
    if k=='b7longoff': return np.where((s==1)&(b7<=0),0.0,1.0)
    if k=='b7longhalf': return np.where((s==1)&(b7<=0),0.5,1.0)
    if k=='b24longoff': return np.where((s==1)&(b24<-0.02),0.0,1.0)
    if k=='b24shortoff': return np.where((s==-1)&(b24>0.02),0.0,1.0)
    if k=='b24both': return np.where(((s==1)&(b24<-0.02))|((s==-1)&(b24>0.02)),0.0,1.0)
    if k=='stretch': return np.where(np.nan_to_num(st,nan=-1)>=0.186,1.5,0.5)
    if k=='stretch_A15': return np.where((d.leg.values=='A15'),np.where(np.nan_to_num(st,nan=-1)>=0.186,1.5,0.5),1.0)
    if k=='stretch_B': return np.where((d.leg.values=='B'),np.where(np.nan_to_num(st,nan=-1)>=0.186,1.5,0.5),1.0)
    if k=='stretchlow_off': return np.where(np.nan_to_num(st,nan=0)<0.0,0.0,1.0)
    if k=='stretch_B_hi': return np.where((d.leg.values=='B')&(np.nan_to_num(st,nan=0)>=0.10),1.5,1.0)
    if k=='stretch_B_lo': return np.where((d.leg.values=='B')&(np.nan_to_num(st,nan=0)>=0.10),1.0,0.5)
    raise KeyError(k)
V=[]
def add(name,build=None,w=None,risk=None,maxpos=6,dds=None,thr=None,am=None): V.append((name,build or {},w,risk,maxpos,dds,thr,am))
add('BASE')
# --- leg ablation
for nm,lg in (('drop B','AH'),('drop A15','BH'),('drop A1h','AB'),('A15 only','A'),('B only','B'),('A1h only','H')): add(nm,dict(legs=lg))
# --- B leg
for K in (5,10,15,30): add(f'B top{K}',dict(B=dict(K=K)))
for ta,tb in ((1,.5),(1.5,1),(.75,.5),(2,1),(0,0)): add(f'B trail {ta}/{tb}',dict(B=dict(ta=ta,tb=tb)))
for h in (120,480): add(f'B hold {h}m',dict(B=dict(hold=h)))
for k in (2,4): add(f'B sl {k}ATR',dict(B=dict(k=k)))
for w in (1.25,2.0,2.5): add(f'B wick>={w}ATR',dict(B=dict(w=w)))
for v in (3,4): add(f'B vol>={v}x',dict(B=dict(v=v)))
for r in (5,15): add(f'B rsi<={50-r}',dict(B=dict(r=r)))
add('B rank rk5',dict(B=dict(rank='rk5'))); add('B rank rk60',dict(B=dict(rank='rk60')))
# --- A15
for K in (5,15,20): add(f'A15 top{K}',dict(A=dict(K=K)))
for rr in (2,3,6): add(f'A15 rr{rr}',dict(A=dict(rr=rr)))
for k in (2,4): add(f'A15 sl {k}ATR',dict(A=dict(k=k)))
for h in (480,720): add(f'A15 hold {h}m',dict(A=dict(hold=h)))
add('A15 trail 1/0.7',dict(A=dict(ta=1,tb=.7)))
for w in (2,3): add(f'A15 wick>={w}ATR',dict(A=dict(w=w)))
for v in (3,6): add(f'A15 vol>={v}x',dict(A=dict(v=v)))
for r in (0,10,15): add(f'A15 rsi off {r}',dict(A=dict(r=r)))
add('A15 long only',dict(A=dict(side=1))); add('A15 short only',dict(A=dict(side=-1)))
add('A15 rank rk5',dict(A=dict(rank='rk5')))
# --- A1h
for K in (10,30): add(f'A1h top{K}',dict(H=dict(K=K)))
for rr in (3,6): add(f'A1h rr{rr}',dict(H=dict(rr=rr)))
for k in (2,4): add(f'A1h sl {k}ATR',dict(H=dict(k=k)))
for v in (3,6): add(f'A1h vol>={v}x',dict(H=dict(v=v)))
for w in (2,3): add(f'A1h wick>={w}ATR',dict(H=dict(w=w)))
add('A1h hold 720m',dict(H=dict(hold=720)))
add('A1h long only',dict(H=dict(side=1))); add('A1h short only',dict(H=dict(side=-1)))
# --- leg weights
for nm,kw in (('wB 0.5',dict(wB=.5)),('wB 1.5',dict(wB=1.5)),('wB 2',dict(wB=2.)),('wH 1.0',dict(wH=1.)),('wH 0.33',dict(wH=1/3)),('wA 1.5',dict(wA=1.5))): add(nm,kw)
# --- combos worth testing
add('B top10 + A15 top10 (desk7-like)',dict(B=dict(K=10)))
add('B top10 + drop A1h',dict(B=dict(K=10),legs='AB'))
# --- slots
for mp in (4,8,10,12): add(f'slots {mp}',maxpos=mp)
# --- risk / throttle (applies to both; risk set per desk below)
for m in (0.67,1.0,1.5,1.67): add(f'risk x{m}',risk=m)
add('throttle -15%->x0.5',dds=(0.15,0.5)); add('throttle -25%->x0.5',dds=(0.25,0.5)); add('throttle -30%->x0.6',dds=(0.30,0.6))
add('AT-15 T25+AM2',thr=((0.25,0.5),(9,1)),am=(2.0,0.02)); add('AT-15 tier+AM1.5',thr=((0.15,0.75),(0.30,0.5)),am=(1.5,0.02))
add('AT-15 T25+AM2 @x1.5',risk=1.5,thr=((0.25,0.5),(9,1)),am=(2.0,0.02))
# --- regime / stretch (weights)
for k in ('b7size','b7size_long','b7size_short','b7size_rev','b7align','b7counter','b7longoff','b7longhalf','b24longoff','b24shortoff','b24both','stretch','stretch_A15','stretch_B','stretchlow_off','stretch_B_hi','stretch_B_lo'): add('REG '+k,w=(k,))
DESK={'main':(0.015,0.4),'hf':(0.03,0.6)}
def run(args):
    v,desk=args; name,build,wsp,rm,mp,dds,thr,am=v; r0,kill=DESK[desk]
    d=feats(build_(build)); w=wspec(d,wsp)
    o=evalcfg(d,name,risk=r0*(rm or 1.0),kill=kill,maxpos=mp,ddscale=dds,w=w,thr=thr or ((9,1),(9,1)),am=am or (1.0,0.02))
    o['desk']=desk; o['nT']=len(d); return o
def build_(b): return build(**b)
if __name__=='__main__':
    t=time.time()
    jobs=[(v,dk) for v in V for dk in ('main','hf')]
    with Pool(6) as p: res=p.map(run,jobs,chunksize=2)
    pickle.dump(res,open('sweep_main.pkl','wb'))
    for dk in ('main','hf'):
        print('=====',dk)
        for o in res:
            if o['desk']==dk: print(fm(o))
    print('secs',time.time()-t)
