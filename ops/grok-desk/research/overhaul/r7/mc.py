exec(open('/workspace/overhaul/r7/goal.py').read().split("SETS=")[0])
rng=np.random.default_rng(7)
tr=merge_legs(L['A'],L['B'],L['A1h'])
DAY=86400000
byday={}
for t in tr:
    if MON[0]<=t[0]<MON[8]: byday.setdefault(t[0]//DAY,[]).append(t)
alld=list(range(min(byday),max(byday)+1))
def path(ndays=150,blk=7):
    out=[]; cur=0; base=alld[0]
    while cur<ndays:
        s=int(rng.integers(0,len(alld)-blk))
        for k in range(blk):
            d=alld[s+k]
            for t in byday.get(d,[]):
                off=(base+cur-d)*DAY
                out.append((t[0]+off,t[1]+off)+t[2:])
            cur+=1
    out.sort(key=lambda x:(x[0],x[7]!='15m',-x[9])); return out
P=[path() for _ in range(400)]
for mm in (0.15,0.25):
  for r15 in (0.02,0.03,0.04,0.05,0.06):
    risk={'15m':r15,'1h':r15*2/3}; R=[run(p,risk,alld[0]*DAY,1<<62,mm=mm) for p in P]
    hit=[x['days_to_2x'] for x in R if x['days_to_2x'] is not None and (x['killed_day'] is None or x['killed_day']>x['days_to_2x'])]
    ruin=np.mean([x['killed_day'] is not None and (x['days_to_2x'] is None or x['killed_day']<x['days_to_2x']) for x in R])
    k40=np.mean([x['mdd']>=0.4 for x in R])
    print(f'mm{mm} risk15 {100*r15:.0f}% 1h {100*r15*2/3:.1f}% | 150d bootstrap (7d blocks, n=400): reach +100% {100*len(hit)/len(R):.0f}% median {np.median(hit):.0f}d p75 {np.percentile(hit,75):.0f}d | ruin(60%DD before +100%) {100*ruin:.1f}% | DD>=40% {100*k40:.0f}% | median 150d ret {100*np.median([x["ret"] for x in R]):+.0f}%',flush=True)
