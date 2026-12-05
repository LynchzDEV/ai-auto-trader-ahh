from h22 import *
def mo(Ts): return int((pd.Timestamp(Ts,unit='ms',tz='UTC').month))
def wf(leg,Ks,fixed,key='R'):
    tr={K:todf(L(leg,K=K)) for K in Ks}
    for K in Ks: tr[K]['R']=R(tr[K]); tr[K]['m']=[mo(t) for t in tr[K].Ts]
    tot={K:0 for K in Ks}; out=[]; chain=[];fix=[]
    for m in range(7,12):
        # pick on all data before month m, from Apr-2 (embargo: only trades closed before month start)
        best=None
        for K in Ks:
            x=tr[K]; pr=x[(x.Te<MON[m-4])&(x.Ts>=IS[0])]
            if len(pr)<25: continue
            sc=pr.R.mean()
            if best is None or sc>best[0]: best=(sc,K)
        K=best[1]; x=tr[K]; cur=x[(x.m==m)]; chain+=list(cur.R.values); fx=tr[fixed]; fix+=list(fx[fx.m==m].R.values)
        out.append((m,K,len(cur),cur.R.mean() if len(cur) else float('nan')))
    print(leg,'WF picks (month,K,n,R):',[(a,b,c,round(d,3)) for a,b,c,d in out])
    print(f'  chained WF R {np.mean(chain):+.3f} n {len(chain)} | fixed K{fixed} R {np.mean(fix):+.3f} n {len(fix)}')
wf('A1h',(5,8,10,14,18,25),18); wf('B',(5,8,10,14,20,30),20); wf('A15',(5,8,10,14,20),10)
