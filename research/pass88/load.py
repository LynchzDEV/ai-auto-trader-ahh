# build 1h panel cache from /workspace/ahh-bt/data/1h (data.binance.vision monthly CSVs, Apr-Nov 2026)
import numpy as np, glob, os, collections, pickle
cols=None
by=collections.defaultdict(list)
for f in sorted(glob.glob('/workspace/ahh-bt/data/1h/*.csv')):
    sym=os.path.basename(f).rsplit('-',2)[0]
    by[sym].append(f)
P={}
for s,fs in by.items():
    arrs=[]
    for f in fs:
        first=open(f).readline()
        a=np.loadtxt(f,delimiter=',',skiprows=1 if first.startswith('open_time') else 0,usecols=(0,1,2,3,4,7),ndmin=2)
        if len(a): arrs.append(a)
    if not arrs: continue
    a=np.concatenate(arrs); a=a[np.argsort(a[:,0])]
    _,ix=np.unique(a[:,0],return_index=True); a=a[ix]
    P[s]=a
pickle.dump(P,open('/workspace/optpass-1213/p1h.pkl','wb'))
print(len(P))
