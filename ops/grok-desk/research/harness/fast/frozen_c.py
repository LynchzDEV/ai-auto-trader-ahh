"""Frozen leg C (picked on Apr-Jun train only = the Jul walk-forward pick), run continuously Jul-Nov with stresses."""
import sys; sys.path.insert(0,"/workspace/ahh-bt/fast")
from common import *
A,B=base()
SP=dict(w=2.0,v=3,r=5,side="short"); EX=dict(ksl=2,rr=3,ta=0,td=0,hold=12)
sg=signals15("wickmr",SP)
def run(delay=0,slip=0.0008,risk=0.025,per=OOS,sp=SP,ex=EX,alone=False):
    engine.SLIP=slip
    s=sg if sp==SP else signals15("wickmr",sp)
    C=trades(s,ex,delay)
    if delay: a=trades(signals15("wickmr",dict(w=2.5,v=4,r=5,side="both")),dict(ksl=3,rr=4,ta=0,td=0,hold=288),delay); b=trades(signals15("wickmr",dict(w=1.5,v=2,r=10,side="long")),dict(ksl=3,rr=0,ta=1,td=0.7,hold=48),delay)
    else: a,b=A,B
    r=pf(C if alone else merge(a,b,C),per,risk=risk); engine.SLIP=0.0008; return r
print("base   OOS 2.5%     ",fmt(pf(merge(A,B),OOS)))
print("C alone IS (train)  ",fmt(run(per=IS,alone=True)))
print("C alone OOS         ",fmt(run(alone=True)))
print("combo+C IS          ",fmt(run(per=IS)))
for risk in (0.02,0.025,0.03): print(f"combo+C OOS {risk*100}%    ",fmt(run(risk=risk)))
print("combo+C 2x slip     ",fmt(run(slip=0.0016)))
for d in (5,10): print(f"combo+C delay {d}    ",fmt(run(delay=d)),"| base delay",d)
for m in range(5):
    print("month",["Jul","Aug","Sep","Oct","Nov"][m],"combo+C",fmt(run(per=TEST[m])),"| base",fmt(pf(merge(A,B),TEST[m])))
print("-- neighbours (combo+C OOS 2.5%)")
for w in (1.75,2.0,2.25):
    for v in (2.5,3,4):
        for r in (5,10): print(f"w{w} v{v} r{r} ",fmt(run(sp=dict(w=w,v=v,r=r,side="short"))))
for ex in (dict(ksl=2,rr=2,ta=0,td=0,hold=12),dict(ksl=2,rr=3,ta=0,td=0,hold=24),dict(ksl=3,rr=3,ta=0,td=0,hold=12),dict(ksl=2,rr=3,ta=0,td=0,hold=48),dict(ksl=1.5,rr=3,ta=0,td=0,hold=12)):
    print(ex,fmt(run(ex=ex)))
