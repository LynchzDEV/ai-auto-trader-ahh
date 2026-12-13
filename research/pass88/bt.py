# 1h backtest, not live. Entry next bar open, fee 0.05%/side + 0.05%/side slippage, stop/target intrabar (stop first if both), SL clamp 0.5-8%.
import numpy as np, pickle, sys, json, itertools
P=pickle.load(open('p1h.pkl','rb')); D=pickle.load(open('pdec.pkl','rb'))
H=3600000; COST=0.002
def wilder(x,n):
    o=np.full(len(x),np.nan); 
    if len(x)<=n: return o
    o[n]=np.nanmean(x[1:n+1]); 
    for i in range(n+1,len(x)): o[i]=(o[i-1]*(n-1)+x[i])/n
    return o
def feats(a):
    t,o,h,l,c,qv=a.T
    pc=np.r_[c[0],c[:-1]]
    tr=np.maximum(h-l,np.maximum(abs(h-pc),abs(l-pc)))
    atr=wilder(tr,14)
    d=np.diff(c,prepend=c[0]); up=wilder(np.maximum(d,0),14); dn=wilder(np.maximum(-d,0),14)
    rsi=100-100/(1+up/np.maximum(dn,1e-12))
    vma=np.convolve(qv,np.ones(20)/20,'full')[:len(qv)]; vma=np.r_[np.nan,vma[:-1]]  # prior 20 bars
    q24=np.convolve(qv,np.ones(24),'full')[:len(qv)]
    r24=c/np.r_[np.full(24,np.nan),c[:-24]]-1
    r72=c/np.r_[np.full(72,np.nan),c[:-72]]-1
    return dict(t=t,o=o,h=h,l=l,c=c,qv=qv,atr=atr,rsi=rsi,vr=qv/np.maximum(vma,1),q24=q24,r24=r24,r72=r72)
def build(src):
    F={s:feats(a) for s,a in src.items() if len(a)>250}
    # hot top20 universe per hour, score like the desks' scanner (range24 + |chg24| + log vol), q24>=10M
    tt=sorted(set(int(x) for f in F.values() for x in f['t']))
    idx={t:i for i,t in enumerate(tt)}
    S=np.full((len(tt),len(F)),np.nan); names=list(F)
    for j,s in enumerate(names):
        f=F[s]; h24=np.array([f['h'][max(0,i-23):i+1].max() for i in range(len(f['h']))]); l24=np.array([f['l'][max(0,i-23):i+1].min() for i in range(len(f['l']))])
        sc=0.5*(h24/l24-1)*100+0.3*abs(f['r24']*100)+3*np.log10(np.maximum(f['q24']/1e6,1e-3))
        sc[f['q24']<10e6]=np.nan; sc[:24]=np.nan
        S[[idx[int(x)] for x in f['t']],j]=sc
    for s in ('USDCUSDT','BTCDOMUSDT','FDUSDUSDT'):
        if s in names: S[:,names.index(s)]=np.nan
    rank=np.argsort(-np.nan_to_num(S,nan=-1e9),axis=1)[:,:20]
    U={tt[i]:set(names[j] for j in rank[i] if not np.isnan(S[i,j])) for i in range(len(tt))}
    return F,U
def btc_of(F):
    b=F.get('BTCUSDT'); return {int(t):r for t,r in zip(b['t'],b['r24'])} if b else {}
def signals(F,U,cand,t0,t1,btc):
    out=[]
    for s,f in F.items():
        n=len(f['t'])
        for i in range(220,n-1):
            T=int(f['t'][i])
            if T<t0 or T>=t1 or s not in U.get(T,()): continue
            atr=f['atr'][i]
            if not atr>0: continue
            o,h,l,c=f['o'][i],f['h'][i],f['l'][i],f['c'][i]
            d=cand(f,i,atr,o,h,l,c,btc.get(T,0.0))
            if d: out.append((T+H,s,i+1,d,atr/c))
    out.sort(); return out
def sim(F,sigs,sl_atr,rr,hold,risk=0.015,maxopen=10):
    res=[];eq=1.0;peak=1.0;mdd=0;opn=[]
    for T,s,j,d,atrp in sigs:
        opn=[x for x in opn if x>T]
        if len(opn)>=maxopen: continue
        f=F[s]; e=f['o'][j]; sl=min(max(sl_atr*atrp,0.005),0.08)
        stop=e*(1-d*sl); tgt=e*(1+d*sl*rr); r=None
        for k in range(j,min(j+hold,len(f['t']))):
            if d==1:
                if f['l'][k]<=stop: r=-sl;break
                if f['h'][k]>=tgt: r=sl*rr;break
            else:
                if f['h'][k]>=stop: r=-sl;break
                if f['l'][k]<=tgt: r=sl*rr;break
        if r is None: k=min(j+hold,len(f['t']))-1; r=d*(f['c'][k]/e-1)
        net=r-COST; R=net/sl; res.append(R); opn.append(f['t'][k]+H)
        eq*=1+risk*R; peak=max(peak,eq); mdd=max(mdd,1-eq/peak)
    a=np.array(res) if res else np.zeros(0)
    gp=a[a>0].sum(); gl=-a[a<0].sum()
    return dict(n=len(a),win=round(float((a>0).mean()*100),1) if len(a) else 0,avgR=round(float(a.mean()),3) if len(a) else 0,pf=round(gp/gl,2) if gl>0 else 99,ret=round((eq-1)*100,1),mdd=round(mdd*100,1))
# candidates
def wickfade(w,v,ro,side,coinf=None,btcf=None):
    def c(f,i,atr,o,h,l,cl,b):
        uw=h-max(o,cl); lw=min(o,cl)-l; vr=f['vr'][i]; rsi=f['rsi'][i]
        if side!='long' and uw>=w*atr and vr>=v and rsi>=50+ro and cl<=h-0.5*(h-l):
            if coinf is not None and f['r72'][i]>coinf: return 0
            if btcf is not None and b>btcf: return 0
            return -1
        if side!='short' and lw>=w*atr and vr>=v and rsi<=50-ro and cl>=l+0.5*(h-l): return 1
        return 0
    return c
def momo(bodyatr,v,side,ro=15):
    # continuation: big body bar on volume, close near the extreme -> go WITH it
    def c(f,i,atr,o,h,l,cl,b):
        vr=f['vr'][i]; rsi=f['rsi'][i]; rng=max(h-l,1e-12)
        if side!='short' and cl-o>=bodyatr*atr and vr>=v and (h-cl)<=0.25*rng and rsi>=50+ro: return 1
        if side!='long' and o-cl>=bodyatr*atr and vr>=v and (cl-l)<=0.25*rng and rsi<=50-ro: return -1
        return 0
    return c
