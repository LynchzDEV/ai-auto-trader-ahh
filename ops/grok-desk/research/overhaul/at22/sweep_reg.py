from sweep_main import *
import sweep_main as SM
def wspec2(d,spec):
    k,*a=spec; b7=d.b7.values; s=d.d.values; lg=d.leg.values
    if k=='gen':   # thr, wup, wdn, legs(str of leg names or 'all'), side(0/1/-1)
        thr,wu,wd,lgs,side=a
        w=np.where(b7>thr,wu,wd).astype(float)
        m=np.ones(len(d),bool)
        if lgs!='all': m&=np.isin(lg,lgs.split(','))
        if side: m&=(s==side)
        return np.where(m,w,1.0)
    return SM.wspec(d,spec)
V2=[]
def add2(name,spec): V2.append((name,{},spec,None,6,None,None,None))
add2('BASE',None)
add2('b7 0 1.5/0.5 all',('gen',0,1.5,.5,'all',0))
add2('b7 0 1.25/0.75 all',('gen',0,1.25,.75,'all',0))
add2('b7 0 1.5/1.0 all',('gen',0,1.5,1.0,'all',0))
add2('b7 0 1.0/0.5 all',('gen',0,1.0,.5,'all',0))
add2('b7 0 2.0/0.5 all',('gen',0,2.0,.5,'all',0))
add2('b7 0 1.5/0.5 A15+A1h only',('gen',0,1.5,.5,'A15,A1h',0))
add2('b7 0 1.5/0.5 B only',('gen',0,1.5,.5,'B',0))
add2('b7 0 1.5/0.5 shorts only',('gen',0,1.5,.5,'all',-1))
add2('b7 0 1.5/0.5 shorts A15+A1h',('gen',0,1.5,.5,'A15,A1h',-1))
add2('b7 0 1.0/0.0 (skip when BTC7d<=0)',('gen',0,1.0,0.0,'all',0))
add2('b7 0 1.0/0.0 A15+A1h',('gen',0,1.0,0.0,'A15,A1h',0))
for th in (-0.05,-0.03,-0.02,0.02,0.03,0.05): add2(f'b7 thr {th:+.2f} 1.5/0.5 all',('gen',th,1.5,.5,'all',0))
DESK=SM.DESK
def run2(args):
    v,desk=args; name,build_,wsp,rm,mp,dds,thr,am=v; r0,kill=DESK[desk]
    d=feats(build()); w=wspec2(d,wsp) if wsp else None
    o=evalcfg(d,name,risk=r0,kill=kill,maxpos=mp,w=w); o['desk']=desk; return o
if __name__=='__main__':
    jobs=[(v,dk) for v in V2 for dk in ('main','hf')]
    with Pool(6) as p: res=p.map(run2,jobs,chunksize=2)
    pickle.dump(res,open('sweep_reg.pkl','wb'))
    for dk in ('main','hf'):
        print('=====',dk)
        for o in res:
            if o['desk']==dk: print(fm(o))
