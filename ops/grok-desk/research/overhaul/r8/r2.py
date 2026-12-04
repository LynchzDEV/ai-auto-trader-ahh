import sys,os; sys.path.insert(0,'/workspace/overhaul/r8')
from strat8 import *
import strat8
RES=strat8.RES
import glob
# per-settlement events: (bar index of settlement, col, rate)
EV=[]
for f in glob.glob('/workspace/overhaul/funding/*.csv'):
    s=os.path.basename(f).rsplit('-',2)[0]
    if s not in SY: continue
    j=SY.index(s); d=pd.read_csv(f)
    for ct,iv,r in d.values:
        b=int((ct-t0)//M15)
        if 0<b<NB-40: EV.append((b,j,float(r),int(iv)))
EV=np.array(EV); print('events',len(EV),flush=True)
def fund_trades(x=0.003,m=4,n=0,mode='harvest',K=30,ksl=3,stopper=True):
    """harvest: hold across settlement on the receiving side (long if rate<0), enter m bars before, exit n bars after.
       dip: enter at settlement, side = paying side's exit (short if rate<0), hold n bars."""
    out=[]; um=U[K]
    for b,j,r,iv in EV:
        b=int(b); j=int(j)
        if abs(r)<x: continue
        if mode=='harvest': d=1 if r<0 else -1; e_i=b-m; x_i=b+n; fund=-abs(r)   # received (negative cost)
        else: d=-1 if r<0 else 1; e_i=b; x_i=b+n; fund=0.0
        sig_i=e_i-1
        if sig_i<0 or not um[sig_i,j] or not OK[sig_i,j]: continue
        e=O[e_i,j]
        if not (e>0): continue
        sl=min(max(ksl*float(ATRP[sig_i,j]),0.005),0.08); stop=e*(1-d*sl); g=None; k=e_i
        while k<x_i:
            if stopper and ((d==1 and L[k,j]<=stop) or (d==-1 and H[k,j]>=stop)): g=-sl; break
            k+=1
        if g is None:
            xp=O[x_i,j]
            if not (xp>0): continue
            g=d*(xp/e-1); k=x_i
        out.append((t0+e_i*M15,t0+k*M15,SY[j],d,g,sl,fund,'15m','fund_'+mode,abs(r)))
    out.sort(key=lambda x:(x[0],-x[9])); return out
def s_pump2(K=10,p=0.15,rsi=75,uw=1.0,ksl=3,rr=3,hold=720):
    b=U[K]&OK&(R96>=p); pr=np.vstack([RSI[:1],RSI[:-1]])
    sig=b&(C<O)&(POS<=0.35)&(pr>=rsi)&(UW>=uw)
    return trades(None,sig,ksl=ksl,rr=rr,hold=hold,name='pump2')
def s_climax(K=20,v=6,rng=3,ksl=2,rr=2,hold=480):
    """volume-climax reversal: huge volume bar with range>=rng ATR that closes in the opposite third"""
    rg=(H-L)/ATR; b=U[K]&OK&(VR>=v)&(rg>=rng)
    up=(C>np.vstack([C[:1],C[:-1]])); 
    return trades(b&(POS>=0.6)&(R16<0),b&(POS<=0.4)&(R16>0),ksl=ksl,rr=rr,hold=hold,name='climax')
def s_wick2(K=20,w=2.0,v=3,r=5,ksl=3,rr=3,hold=1440,side='both'):
    b=U[K]&OK&(VR>=v); Ls=b&(LW>=w)&(RSI<=50-r)&(POS>=0.5); Ss=b&(UW>=w)&(RSI>=50+r)&(POS<=0.5)
    if side=='short': Ls=None
    if side=='long': Ss=None
    return trades(Ls,Ss,ksl=ksl,rr=rr,hold=hold,name='wick2')
# 1h wick fade on wider universe with 1h bars evaluated at hour close using 4-bar aggregates
H4=pd.DataFrame(H).rolling(4).max().values.astype(np.float32); L4=pd.DataFrame(L).rolling(4).min().values.astype(np.float32)
O4=np.vstack([np.full((3,S),np.nan,np.float32),O[:-3]]); Q4=pd.DataFrame(np.nan_to_num(Q)).rolling(4).sum().values.astype(np.float32)
if __name__=='__main__' and not os.environ.get('NOGRID'):
    G={
     'fund_harvest':(fund_trades,dict(x=[0.002,0.005,0.01],m=[1,4],n=[0,1],mode=['harvest'],K=[30,200],ksl=[3])),
     'fund_dip':(fund_trades,dict(x=[0.002,0.005,0.01],n=[2,4,8],mode=['dip'],K=[30,200],ksl=[3])),
     'pump2':(s_pump2,dict(K=[10,20],p=[0.1,0.2],rsi=[70,80],uw=[0.5,1.5],ksl=[3,4],rr=[2,4])),
     'climax':(s_climax,dict(K=[10,30],v=[5,8],rng=[2.5,4],ksl=[2,3],rr=[1.5,3])),
     'wick2':(s_wick2,dict(K=[10,20],w=[1.8,2.5],v=[3,5],r=[0,10],ksl=[3],rr=[3,5],side=['both','short'])),
    }
    for nm,(fn,sp) in G.items(): grid(nm,fn,sp,minn=40)
