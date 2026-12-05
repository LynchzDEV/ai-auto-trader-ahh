# AT-28 robustness (backtest, not live): lag, cost x1.5, milder sizes, circular-shift null for m2.
exec(open('oi4.py').read().split("tr=trades_cd(8)")[0])
tr=trades_cd(8); FV0=FV.copy()
def run(label,w):
    pO=portw(tr,w,RISK,*OOS); pI=portw(tr,w,RISK,*IS); print(f"{label:28s} IS ret{100*pI['ret']:+.0f}% R{Rw(tr,w,*IS)[1]:+.3f} | OOS ret{100*pO['ret']:+.0f}% dd{100*pO['mdd']:.0f}% R{Rw(tr,w,*OOS)[1]:+.3f}",flush=True)
run('base',weights(tr,'base'))
for lag in (1,2,4):
    FV[:]=np.r_[np.full(lag,np.nan),FV0[:-lag]]; run(f'm2 WF lag+{lag}h',weights(tr,'m2'))
FV[:]=FV0
# sign rule (no threshold): OI 24h up -> x1.5 else x0.5
w=np.array([1.5 if feat_at(t[0])>=0 else 0.5 for t in tr]); run('sign rule 1.5/0.5',w)
w=np.array([1.25 if feat_at(t[0])>=0 else 0.75 for t in tr]); run('sign rule 1.25/0.75',w)
wm=weights(tr,'m2'); run('m2 WF',wm)
import lib8; c0=lib8.COST
globals()['COST']=c0*1.5; run('base cost x1.5',weights(tr,'base')); run('m2 WF cost x1.5',wm); globals()['COST']=c0
# null: circularly shift the feature by random offsets (>=7 days), recompute m2 WF OOS R
rng=np.random.default_rng(1); base_R=Rw(tr,wm,*OOS)[1]; nulls=[]
for k in range(60):
    sh=int(rng.integers(24*7,len(FV0)-24*7)); FV[:]=np.roll(FV0,sh); nulls.append(Rw(tr,weights(tr,'m2'),*OOS)[1])
FV[:]=FV0
print('null OOS R: real %+.3f, null mean %+.3f p95 %+.3f, share null>=real %.2f'%(base_R,np.mean(nulls),np.quantile(nulls,.95),np.mean(np.array(nulls)>=base_R)))
