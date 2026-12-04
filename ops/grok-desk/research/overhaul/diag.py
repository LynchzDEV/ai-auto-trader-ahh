import sys; sys.path.insert(0,'.')
from strats import *
a=MI[3]
for p in [dict(L=48,H=24,k=5,N=20,volw=0),dict(L=168,H=24,k=10,N=40,volw=0),dict(L=8,H=8,k=5,N=20,volw=0)]:
    for nm,fn in (("mom",f_xsmom),("rev",f_xsrev)):
        W=fn(p); Wn=np.nan_to_num(W)
        g=np.zeros(N); g[1:]=(Wn[:-1]*R1[1:]).sum(1)
        fu=np.zeros(N); fu[1:]=-(Wn[:-1]*F[1:]).sum(1)
        to=np.abs(np.diff(np.vstack([np.zeros((1,S)),Wn]),axis=0)).sum(1)*0.0012
        print(nm,p,"JulNov sum: gross %.3f funding %.3f cost %.3f | gross Apr-Jun %.3f | maxabs hourly gross %.3f"%(g[a:].sum(),fu[a:].sum(),-to[a:].sum(),g[:a].sum(),np.abs(g).max()))
        i=np.argsort(np.abs(g))[-3:]; print("   worst hours",[(int(t),round(g[t],3),[(SY[j],round(Wn[t-1,j],2),round(R1[t,j],3)) for j in np.nonzero(Wn[t-1])[0] if abs(R1[t,j])>0.1]) for t in i])
