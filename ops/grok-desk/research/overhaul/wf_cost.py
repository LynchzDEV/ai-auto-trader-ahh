import sys,pickle,numpy as np; sys.path.insert(0,'.')
from strats import *
fam=sys.argv[1]; fn,G=FAMS[fam]; COST=float(sys.argv[2]); TAG=sys.argv[3]
rows=[]
for i,p in enumerate(G):
    W=fn(p).astype(np.float32); r=pnl(W,COST); tr=trades(W,COST)
    ent=np.array([x[0] for x in tr],dtype=np.int64); win=np.array([x[2]>0 for x in tr])
    rows.append((p,r,ent,win))
pickle.dump(rows,open(f'res_{fam}{TAG}.pkl','wb'))
# walk-forward: train 3 months -> test next, months idx 3..7 (Jul..Nov)
def sh(x): return x.mean()/max(x.std(),1e-12)*np.sqrt(8760)
pick=[]; rr=np.zeros(N)
for m in range(3,8):
    a,b=MI[m-3],MI[m]; best=None
    for i,(p,r,ent,win) in enumerate(rows):
        n=((ent>=a)&(ent<b)).sum(); ret=np.prod(1+r[a:b])-1
        if n<30 or ret<=0: continue
        s=sh(r[a:b])
        if best is None or s>best[0]: best=(s,i)
    pick.append(None if best is None else best[1])
    if best is not None: rr[MI[m]:MI[m+1]]=rows[best[1]][1][MI[m]:MI[m+1]]
# NB: config switch turnover at month boundary not charged (small); stitched series
pickle.dump(dict(pick=pick,rr=rr),open(f'wf_{fam}{TAG}.pkl','wb'))
st=stats(rr)
ntr=sum(((rows[i][2]>=MI[m])&(rows[i][2]<MI[m+1])).sum() for m,i in zip(range(3,8),pick) if i is not None)
wins=sum(rows[i][3][(rows[i][2]>=MI[m])&(rows[i][2]<MI[m+1])].sum() for m,i in zip(range(3,8),pick) if i is not None)
oos=np.array([np.prod(1+r[MI[3]:])-1 for p,r,_,_ in rows])
print(f"{fam}: grid {len(rows)} | WF OOS ret {st['ret']*100:.1f}% mdd {st['mdd']*100:.1f}% sharpe {st['sh']:.2f} cal {st['cal']:.2f} trades {ntr} tpd {ntr/(sum(MI[m+1]-MI[m] for m in range(3,8))/24):.1f} win {wins/max(ntr,1)*100:.0f}% worst month {st['worst']*100:.1f}% months {[round(x*100,1) for x in st['months']]}")
print("  picks:",[None if i is None else rows[i][0] for i in pick])
print(f"  all-config Jul-Nov ret: median {np.median(oos)*100:.1f}%  share>0 {np.mean(oos>0)*100:.0f}%  best {oos.max()*100:.1f}%")
