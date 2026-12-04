import sys,os,pickle,itertools,numpy as np,pandas as pd,numba
sys.path.insert(0,'/workspace/overhaul/r8'); os.chdir('/workspace/overhaul/r8')
from lib8 import *
import lib8
np.seterr(all='ignore')
EMA200=ema(C,200); EMA50=ema(C,50); EMA800=ema(C,800)
R1=ret(1); R2=ret(2); R3=ret(3); R16=ret(16); R96=ret(96); R192=ret(192)
MA20=roll(C,20,'mean'); SD20=roll(C,20,'std')
HH={n:np.vstack([np.full((1,S),np.nan,np.float32),roll(H,n,'max')[:-1]]) for n in (20,48,96)}
LL={n:np.vstack([np.full((1,S),np.nan,np.float32),roll(L,n,'min')[:-1]]) for n in (20,48,96)}
TP=(H+L+C)/3; VW=(roll(np.nan_to_num(TP*Q),96,'sum')/roll(np.nan_to_num(Q),96,'sum')).astype(np.float32)
OK=(RUN>=220)&np.isfinite(ATR)
bar=np.arange(NB); hod=((bar*M15+t0)//H1)%24; mod=(bar%4)  # bar index within hour: 3 = last 15m of hour
U={k:umask('hot',k) for k in (10,20,30)}; UL={k:umask('liq',k) for k in (10,30)}
@numba.njit(cache=True)
def supertrend(h,l,c,atr,m):
    n,s=c.shape; d=np.zeros((n,s),np.int8)
    for j in range(s):
        ub=np.nan; lb=np.nan; dr=0
        for i in range(n):
            if not (c[i,j]>0) or not (atr[i,j]>0): dr=0; ub=np.nan; lb=np.nan; continue
            mid=(h[i,j]+l[i,j])/2; nu=mid+m*atr[i,j]; nl=mid-m*atr[i,j]
            if ub!=ub: ub=nu; lb=nl; dr=1
            pc=c[i-1,j] if i>0 else c[i,j]
            ub=nu if (nu<ub or pc>ub) else ub
            lb=nl if (nl>lb or pc<lb) else lb
            if dr==1 and c[i,j]<lb: dr=-1
            elif dr==-1 and c[i,j]>ub: dr=1
            d[i,j]=dr
    return d
RES={}; RESF=os.environ.get('RESF','res8.pkl')
def grid(name,fn,space,minn=60):
    """fn(**params)->trades. select on IS R*sqrt(n) (min trades), report OOS for pick and all."""
    rows=[]
    keys=list(space); 
    for vals in itertools.product(*[space[k] for k in keys]):
        p=dict(zip(keys,vals))
        try: tr=fn(**p)
        except Exception as e: print(name,p,'ERR',e,flush=True); continue
        a=tstats(tr,*IS); b=tstats(tr,*OOS); rows.append((p,a,b,tr))
    ok=[r for r in rows if r[1]['n']>=minn] or rows
    best=max(ok,key=lambda r:r[1]['R']*np.sqrt(max(r[1]['n'],1)))
    p,a,b,tr=best
    pos=np.mean([r[2]['R']>0 for r in rows if r[2]['n']>=20]) if rows else 0
    print(f'== {name:16s} pick {p}\n   IS {fmt(a)}\n   OOS {fmt(b)}   | grid OOS>0 share {pos:.2f} ({len(rows)} cfgs)',flush=True)
    RES[name]=dict(pick=p,IS=a,OOS=b,rows=[(r[0],r[1],r[2]) for r in rows]); pickle.dump(RES,open(RESF,'wb'))
    pickle.dump(tr,open(f'tr_{name}.pkl','wb'))
    return best
# 0 control: main desk leg A wick fade (15m, hot10)
LW=(np.fmin(O,C)-L)/ATR; UW=(H-np.fmax(O,C))/ATR
def s_wick(K=10,w=2.5,v=4,r=5,ksl=3,rr=4,hold=1440):
    b=U[K]&OK&(VR>=v); return trades(b&(LW>=w)&(RSI<=50-r)&(POS>=0.5),b&(UW>=w)&(RSI>=50+r)&(POS<=0.5),ksl=ksl,rr=rr,hold=hold,name='wick')
# 1 pump fade short (top-gainer reversal)
def s_pump(K=20,p=0.2,rsi=70,ksl=3,rr=2,hold=1440):
    b=U[K]&OK&(R96>=p)&(RSI.__array__()>=0)
    sig=b&(C<O)&(POS<=0.35)&(np.vstack([RSI[:1],RSI[:-1]])>=rsi)
    return trades(None,sig,ksl=ksl,rr=rr,hold=hold,name='pump')
# 2 dump bounce long (capitulation)
def s_dump(K=20,p=0.08,v=3,ksl=3,rr=2,hold=720):
    sig=U[K]&OK&(R16<=-p)&(VR>=v)&(POS>=0.5); return trades(sig,None,ksl=ksl,rr=rr,hold=hold,name='dump')
# 3 Bollinger/RSI mean reversion, exit at mid band, regime filter = price near EMA200 (|C/EMA200-1|<f)
def s_bb(K=20,k=2.5,rl=25,f=0.05,ksl=3,hold=480):
    lo=MA20-k*SD20; hi=MA20+k*SD20; reg=np.abs(C/EMA200-1)<f
    b=U[K]&OK&reg
    return trades(b&(C<lo)&(RSI<=rl),b&(C>hi)&(RSI>=100-rl),ksl=ksl,rr=0,hold=hold,name='bb',exL=C>=MA20,exS=C<=MA20)
# 4 24h-VWAP reversion
def s_vwap(K=20,k=5,v=2,ksl=3,hold=720):
    dev=(C-VW)/ATR; b=U[K]&OK&(VR>=v)
    return trades(b&(dev<=-k)&(POS>=0.5),b&(dev>=k)&(POS<=0.5),ksl=ksl,rr=0,hold=hold,name='vwap',exL=C>=VW,exS=C<=VW)
# 5 Donchian breakout with volume, ATR trailing
def s_don(K=20,n=48,v=3,ksl=2,ta=1,td=1,hold=1440):
    b=U[K]&OK&(VR>=v); return trades(b&(C>HH[n]),b&(C<LL[n]),ksl=ksl,rr=0,ta=ta,td=td,hold=hold,name='don')
# 6 Supertrend flip (15m), exit on opposite flip
ST={}
def s_st(K=20,per=40,m=3,ksl=4,hold=2880,side='both'):
    key=(per,m)
    if key not in ST: ST[key]=supertrend(H,L,C,wilder(TR,per),float(m))
    d=ST[key]; pd_=np.vstack([d[:1],d[:-1]]); b=U[K]&OK
    Ls=b&(d==1)&(pd_==-1); Ss=b&(d==-1)&(pd_==1)
    if side=='long': Ss=None
    if side=='short': Ls=None
    return trades(Ls,Ss,ksl=ksl,rr=0,hold=hold,name='st',exL=d==-1,exS=d==1)
# 7 opening range breakout (session start hour h0 UTC, range = first hour), stop at range other side, exit EOD
def s_orb(K=10,uni='liq',h0=0,v=1.5,rr=2,hold=480):
    um=(UL if uni=='liq' else U)[K]
    day=((bar*M15+t0)//86400000); start=(hod==h0)&(mod==0)
    rh=np.full((NB,S),np.nan,np.float32); rl=rh.copy()
    idx=np.nonzero(start)[0]
    for i in idx:
        if i+4>=NB: break
        hi_=np.nanmax(H[i:i+4],0); lo_=np.nanmin(L[i:i+4],0); e=min(i+4+16,NB)  # window: 4h after range
        rh[i+4:e]=hi_; rl[i+4:e]=lo_
    pc_=np.vstack([C[:1],C[:-1]]); b=um&OK&(VR>=v)
    Ls=b&(C>rh)&(pc_<=rh); Ss=b&(C<rl)&(pc_>=rl)
    out=[]
    # stop = range width / price, via ksl on ATR approx: use custom sl through ATR scaling
    rw=(rh-rl)/C; a=ATRP.copy(); 
    lib8.ATRP=np.where(np.isfinite(rw),rw,a)   # ksl=1 -> stop = full range
    try: out=trades(Ls,Ss,ksl=1,rr=rr,hold=hold,name='orb',slmax=0.06)
    finally: lib8.ATRP=a
    return out
# 8 dual thrust (daily open + k*prior range), once per day per side, exit EOD
D96=None
def s_dt(K=10,uni='liq',k=0.5,nd=2,ksl=2,hold=720):
    um=(UL if uni=='liq' else U)[K]
    day=((bar*M15+t0)//86400000)-((t0)//86400000); nd_=day.max()+1
    dO=np.full((nd_,S),np.nan,np.float32); dH=dO.copy(); dL=dO.copy(); dC=dO.copy()
    for d_ in range(nd_):
        m=day==d_; 
        if m.sum()==0: continue
        dO[d_]=O[m][0]; dH[d_]=np.nanmax(H[m],0); dL[d_]=np.nanmin(L[m],0); dC[d_]=C[m][-1]
    HHd=pd.DataFrame(dH).rolling(nd).max().shift(1).values; LLd=pd.DataFrame(dL).rolling(nd).min().shift(1).values
    HCd=pd.DataFrame(dC).rolling(nd).max().shift(1).values; LCd=pd.DataFrame(dC).rolling(nd).min().shift(1).values
    rng=np.fmax(HHd-LCd,HCd-LLd)
    up=(dO+k*rng)[day]; dn=(dO-k*rng)[day]; pc_=np.vstack([C[:1],C[:-1]]); b=um&OK
    return trades(b&(C>up)&(pc_<=up),b&(C<dn)&(pc_>=dn),ksl=ksl,rr=0,ta=1.5,td=1,hold=hold,name='dt')
# 9 squeeze breakout (BB inside Keltner for >=n bars then break)
def s_sq(K=20,n=8,v=2,ksl=2,rr=3,hold=720):
    kc=1.5*ATR; inside=(2*SD20<kc); cnt=pd.DataFrame(inside.astype(np.int8)).rolling(n).sum().shift(1).values>=n
    b=U[K]&OK&cnt&(VR>=v)
    return trades(b&(C>MA20+2*SD20),b&(C<MA20-2*SD20),ksl=ksl,rr=rr,hold=hold,name='sq')
# 10 velocity / cascade fade: 2-bar move <= -k ATR on volume spike, fade it
def s_vel(K=20,k=4,v=3,ksl=2,rr=1.5,hold=240):
    mv=(C-np.vstack([np.full((2,S),np.nan,np.float32),C[:-2]]))/ATR; b=U[K]&OK&(VR>=v)
    return trades(b&(mv<=-k),b&(mv>=k),ksl=ksl,rr=rr,hold=hold,name='vel')
# 11 funding extreme with price stall (fade) / follow
def s_fund(K=30,f=0.001,mode='fade',ksl=3,rr=2,hold=1440):
    fr=FR8[np.clip((bar+1)//4-1,0,FR8.shape[0]-1)]; b=U[K]&OK&(mod==3)[:,None]
    hiF=b&(fr>=f); loF=b&(fr<=-f)
    if mode=='fade': Ls,Ss=loF&(R16<0),hiF&(R16>0)
    else: Ls,Ss=hiF&(R16>0),loF&(R16<0)
    return trades(Ls,Ss,ksl=ksl,rr=rr,hold=hold,name='fund')
# 12 BTC cascade -> long hardest-hit liquid alts
def s_btcc(p=0.02,v=2,nalt=5,hold=1440,ksl=4,rr=0):
    b4=R16[:,BTC]; trig=(R16[:,BTC]<=-p)&(VR[:,BTC]>=v)&(np.vstack([R16[:1],R16[:-1]])[:,BTC]>-p)
    Ls=np.zeros((NB,S),bool); um=UL[30]&OK
    for i in np.nonzero(trig)[0]:
        x=np.where(um[i],R16[i],np.nan); x[BTC]=np.nan
        if np.isfinite(x).sum()<nalt: continue
        Ls[i,np.argsort(np.nan_to_num(x,nan=9))[:nalt]]=True
    return trades(Ls,None,ksl=ksl,rr=rr,hold=hold,name='btcc')
# 13 new-listing short: coin <N days of data (after Apr 15), hot, bearish bar
def s_newl(K=20,nd=14,ksl=3,rr=2,hold=1440):
    young=(RUN<nd*96)&(RUN>=96)&(bar>=15*96)[:,None]
    sig=U[K]&young&(C<O)&(POS<=0.3)&(RSI<50)&(np.vstack([RSI[:1],RSI[:-1]])>=50)&np.isfinite(ATR)
    return trades(None,sig,ksl=ksl,rr=rr,hold=hold,name='newl')
# 14 multi-timeframe trend pullback: EMA200>EMA800 (~50h>200h), RSI dips <rl then re-crosses
def s_mtf(K=20,rl=35,ksl=2,rr=2,hold=1440):
    up=(EMA200>EMA800)&(C>EMA200); dn=(EMA200<EMA800)&(C<EMA200); pr=np.vstack([RSI[:1],RSI[:-1]]); b=U[K]&OK
    return trades(b&up&(pr<rl)&(RSI>=rl),b&dn&(pr>100-rl)&(RSI<=100-rl),ksl=ksl,rr=rr,hold=hold,name='mtf')
# 15 hourly cross-sectional reversal in hot universe (fade the single biggest 1h mover if > x)
def s_xsr(K=20,x=0.06,hold=240,ksl=3,rr=1.5):
    r4=ret(4); um=U[K]&OK&(mod==3)[:,None]; Ls=np.zeros((NB,S),bool); Ss=Ls.copy()
    a=np.where(um,r4,np.nan)
    for i in np.nonzero(mod==3)[0]:
        row=a[i]
        if not np.isfinite(row).any(): continue
        j=np.nanargmax(row); 
        if row[j]>=x: Ss[i,j]=True
        j=np.nanargmin(row)
        if row[j]<=-x: Ls[i,j]=True
    return trades(Ls,Ss,ksl=ksl,rr=rr,hold=hold,name='xsr')
# 16 consecutive-candle exhaustion: n same-colour bars, total move >= k ATR -> fade
def s_seq(K=20,n=4,k=4,ksl=2,rr=1.5,hold=360):
    g=(C>O).astype(np.int8); r_=(C<O).astype(np.int8)
    ug=pd.DataFrame(g).rolling(n).sum().values>=n; dr=pd.DataFrame(r_).rolling(n).sum().values>=n
    mv=(C-np.vstack([np.full((n,S),np.nan,np.float32),C[:-n]]))/ATR; b=U[K]&OK
    return trades(b&dr&(mv<=-k),b&ug&(mv>=k),ksl=ksl,rr=rr,hold=hold,name='seq')
# 17 OI divergence (1h OI from Binance metrics): price up + OI down = short-covering rally -> fade; price down + OI up -> trapped shorts? test fade both
import importlib
def load_oi():
    cwd=os.getcwd(); os.chdir('/workspace/overhaul'); sys.path.insert(0,'/workspace/overhaul')
    import lib as LB; os.chdir(cwd)
    z=np.load('/workspace/overhaul/oi.npz'); oi=z['OI']; ls=z['LS']; cmap={s:i for i,s in enumerate(LB.SY)}
    OI15=np.full((NB,S),np.nan,np.float32); LS15=OI15.copy(); hi=np.clip((bar+1)//4-1,0,oi.shape[0]-1)
    for j,s in enumerate(SY):
        if s in cmap: OI15[:,j]=oi[hi,cmap[s]]; LS15[:,j]=ls[hi,cmap[s]]
    return OI15,LS15
OI15,LS15=load_oi()
def s_oi(K=20,p=0.05,q=0.05,mode='fade',ksl=3,rr=2,hold=1440):
    o4=OI15/np.vstack([np.full((16,S),np.nan,np.float32),OI15[:-16]])-1; b=U[K]&OK&(mod==3)[:,None]
    up_cover=b&(R16>=p)&(o4<=-q); dn_flush=b&(R16<=-p)&(o4<=-q)
    if mode=='fade': return trades(dn_flush,up_cover,ksl=ksl,rr=rr,hold=hold,name='oi')
    return trades(up_cover,dn_flush,ksl=ksl,rr=rr,hold=hold,name='oi')
# 18 retail long/short-ratio extreme fade (count_long_short_ratio)
def s_ls(K=30,hi=3.0,ksl=3,rr=2,hold=1440):
    b=U[K]&OK&(mod==3)[:,None]; return trades(b&(LS15<=1/hi)&(R16<0),b&(LS15>=hi)&(R16>0),ksl=ksl,rr=rr,hold=hold,name='ls')
if __name__=='__main__':
    which=sys.argv[1:] or None
    G={
     'wick_ctrl':(s_wick,dict(K=[10],w=[2.5],v=[4],r=[5],ksl=[3],rr=[4],hold=[1440])),
     'pump_fade':(s_pump,dict(K=[10,30],p=[0.15,0.3],rsi=[65,75],ksl=[2,3],rr=[1.5,3],hold=[720])),
     'dump_bounce':(s_dump,dict(K=[10,30],p=[0.06,0.12],v=[2,4],ksl=[2,3],rr=[1.5,3],hold=[720])),
     'bb_mr':(s_bb,dict(K=[10,30],k=[2.5,3],rl=[20,30],f=[0.03,0.08],ksl=[2,3],hold=[480])),
     'vwap_rev':(s_vwap,dict(K=[10,30],k=[4,6,8],v=[1.5,3],ksl=[2,3],hold=[720])),
     'donchian':(s_don,dict(K=[10,30],n=[20,96],v=[2,4],ksl=[2,3],ta=[1],td=[1,2],hold=[1440])),
     'supertrend':(s_st,dict(K=[10,30],per=[10,40],m=[3,4],ksl=[3,5],side=['both','short'])),
     'orb':(s_orb,dict(K=[10],uni=['liq','hot'],h0=[0,8,13],v=[1,2],rr=[1.5,3])),
     'dual_thrust':(s_dt,dict(K=[10],uni=['liq','hot'],k=[0.4,0.7],nd=[1,3],ksl=[2,3])),
     'squeeze':(s_sq,dict(K=[10,30],n=[8,16],v=[1.5,3],ksl=[2],rr=[2,4])),
     'vel_fade':(s_vel,dict(K=[10,30],k=[3,5],v=[2,4],ksl=[1.5,3],rr=[1,2],hold=[240])),
     'funding_ext':(s_fund,dict(K=[30],f=[0.0005,0.0015],mode=['fade','follow'],ksl=[2,4],rr=[1.5,3])),
     'btc_cascade':(s_btcc,dict(p=[0.015,0.025],v=[1.5,3],nalt=[3,8],hold=[720,2880],ksl=[3,6])),
     'new_listing':(s_newl,dict(K=[10,30],nd=[7,21],ksl=[2,4],rr=[1.5,3])),
     'mtf_pullback':(s_mtf,dict(K=[10,30],rl=[30,40],ksl=[2,3],rr=[1.5,3])),
     'xs_reversal':(s_xsr,dict(K=[10,30],x=[0.04,0.08],hold=[120,480],ksl=[2,3],rr=[1,2])),
     'seq_exhaust':(s_seq,dict(K=[10,30],n=[3,5],k=[3,5],ksl=[1.5,3],rr=[1,2])),
     'oi_diverge':(s_oi,dict(K=[10,30],p=[0.04,0.08],q=[0.03,0.08],mode=['fade','follow'],ksl=[3],rr=[2])),
     'ls_ratio':(s_ls,dict(K=[30],hi=[2.5,3.5],ksl=[2,4],rr=[1.5,3])),
    }
    for nm,(fn,sp) in G.items():
        if which and nm not in which: continue
        grid(nm,fn,sp,minn=40)
