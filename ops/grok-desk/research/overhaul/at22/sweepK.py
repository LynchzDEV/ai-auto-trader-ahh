from h22 import *
def st(tr,a,b):
    d=todf(tr); d=d[(d.Ts>=a)&(d.Ts<b)]; r=R(d); return len(d),r.mean(),(r>0).mean()
print('A1h K sweep (per-trade R, n | win)  IS Apr-Jun | OOS Jul-Nov | Jul-Sep | Oct-Nov')
for K in (3,5,8,10,14,18,25,30):
    t=L('A1h',K=K); print(f'A1h top{K:2d}',*[ '%4d %+.3f %2.0f%%'%(n,r,100*w) for n,r,w in (st(t,*IS),st(t,*OOS),st(t,MON[3],MON[6]),st(t,MON[6],MON[8]))],sep=' | ')
print('A15 K sweep')
for K in (3,5,8,10,14,20):
    t=L('A15',K=K); print(f'A15 top{K:2d}',*[ '%4d %+.3f %2.0f%%'%(n,r,100*w) for n,r,w in (st(t,*IS),st(t,*OOS),st(t,MON[3],MON[6]),st(t,MON[6],MON[8]))],sep=' | ')
print('B K sweep')
for K in (3,5,8,10,14,20,30):
    t=L('B',K=K); print(f'B   top{K:2d}',*[ '%4d %+.3f %2.0f%%'%(n,r,100*w) for n,r,w in (st(t,*IS),st(t,*OOS),st(t,MON[3],MON[6]),st(t,MON[6],MON[8]))],sep=' | ')
# significance of BTC 7d effect
d=feats(build()); d['R']=R(d); d['up']=d.b7>0; d['per']=np.where(d.Ts<OOS[0],'IS','OOS')
rng=np.random.default_rng(1)
def diff(x): 
    u=x[x.up].R.values; v=x[~x.up].R.values; return u.mean()-v.mean(),u,v
for nm,x in (('IS',d[d.per=='IS']),('OOS',d[d.per=='OOS']),('ALL',d),('ALL shorts',d[d.d==-1]),('ALL longs',d[d.d==1]),('ALL A15+A1h',d[d.leg!='B']),('ALL B',d[d.leg=='B'])):
    df_,u,v=diff(x); bs=[]
    for _ in range(4000):
        bs.append(rng.choice(u,len(u)).mean()-rng.choice(v,len(v)).mean())
    # drop top-5 winners in up group
    u2=np.sort(u)[:-5]; 
    print(f'{nm:12s} n_up {len(u):4d} n_dn {len(v):4d} R_up {u.mean():+.3f} R_dn {v.mean():+.3f} diff {df_:+.3f} 95% CI [{np.percentile(bs,2.5):+.3f},{np.percentile(bs,97.5):+.3f}] P(diff<=0) {np.mean(np.array(bs)<=0):.3f} | up ex-top5 {u2.mean():+.3f}')
