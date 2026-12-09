from sweep_reg import *
V3=[]
def a3(name,build=None,w=None,risk=None,thr=None,am=None,dds=None): V3.append((name,build or {},w,risk,6,dds,thr,am))
G=lambda lg,side: ('gen',0,1.5,.5,lg,side)
a3('BASE')
a3('C1 A1h top10',dict(H=dict(K=10)))
a3('C2 A1h top10 + B top10',dict(H=dict(K=10),B=dict(K=10)))
a3('C3 A1h top10 + BTC7d shorts 1.5/.5',dict(H=dict(K=10)),w=G('all',-1))
a3('C4 = C2 + BTC7d shorts',dict(H=dict(K=10),B=dict(K=10)),w=G('all',-1))
a3('C5 A1h top10 + BTC7d soft 1.25/.75 all',dict(H=dict(K=10)),w=('gen',0,1.25,.75,'all',0))
a3('C6 A1h top10 + BTC7d 1.5/.5 all',dict(H=dict(K=10)),w=('gen',0,1.5,.5,'all',0))
a3('C7 A1h top8',dict(H=dict(K=8)))
a3('C3 @ risk x1.33 + T25 + AM2',dict(H=dict(K=10)),w=G('all',-1),risk=1.333,thr=((0.25,0.5),(9,1)),am=(2.0,0.02))
a3('C3 @ risk x1.33 + tier + AM1.5',dict(H=dict(K=10)),w=G('all',-1),risk=1.333,thr=((0.15,0.75),(0.30,0.5)),am=(1.5,0.02))
a3('C1 @ risk x1.33 + T25 + AM2',dict(H=dict(K=10)),risk=1.333,thr=((0.25,0.5),(9,1)),am=(2.0,0.02))
a3('C1 @ risk x1.5 + T25 + AM2',dict(H=dict(K=10)),risk=1.5,thr=((0.25,0.5),(9,1)),am=(2.0,0.02))
a3('BASE @ risk x1.33 + T25 + AM2',risk=1.333,thr=((0.25,0.5),(9,1)),am=(2.0,0.02))
a3('BASE + T25 + AM2',thr=((0.25,0.5),(9,1)),am=(2.0,0.02))
def run3(args):
    v,desk=args; name,build_,wsp,rm,mp,dds,thr,am=v; r0,kill=DESK[desk]
    d=feats(build(**build_)); w=wspec2(d,wsp) if wsp else None
    o=evalcfg(d,name,risk=r0*(rm or 1.0),kill=kill,maxpos=mp,w=w,thr=thr or ((9,1),(9,1)),am=am or (1.0,0.02),ddscale=dds); o['desk']=desk; o['nT']=len(d); return o
if __name__=='__main__':
    jobs=[(v,dk) for v in V3 for dk in ('main','hf')]
    with Pool(6) as p: res=p.map(run3,jobs,chunksize=2)
    pickle.dump(res,open('sweep_combo.pkl','wb'))
    for dk in ('main','hf'):
        print('=====',dk)
        for o in res:
            if o['desk']==dk: print(fm(o))
