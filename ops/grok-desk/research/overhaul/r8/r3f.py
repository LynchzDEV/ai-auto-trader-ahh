# funding-settlement trades with exact funding accounting (all settlements held during the trade)
import sys,os; sys.path.insert(0,'/workspace/overhaul/r8')
from strat8 import *
import strat8,glob,collections
EVS=collections.defaultdict(list)   # col -> list of (bar, rate)
EV=[]
for f in glob.glob('/workspace/overhaul/funding/*.csv'):
    s=os.path.basename(f).rsplit('-',2)[0]
    if s not in SY: continue
    j=SY.index(s); d=pd.read_csv(f)
    for ct,iv,r in d.values:
        b=int((ct-t0)//M15)
        if 0<b<NB-80: EV.append((b,j,float(r),int(iv))); EVS[j].append((b,float(r)))
for j in EVS: EVS[j].sort()
EVB={j:np.array([x[0] for x in v]) for j,v in EVS.items()}; EVR={j:np.array([x[1] for x in v]) for j,v in EVS.items()}
def fpaid(j,d,e_i,x_i,incl_end):
    b=EVB[j]; r=EVR[j]; m=(b>e_i)&((b<=x_i) if incl_end else (b<x_i)); return float(d*r[m].sum())   # cost for position dir d (long pays positive rate)
def fund_trades(x=0.005,m=4,n=8,mode='dip',K=30,ksl=3,rr=0,iv=None):
    out=[]; um=U[K]
    for b,j,r,ivl in EV:
        if abs(r)<x or (iv and ivl!=iv): continue
        if mode=='harvest': d=1 if r<0 else -1; e_i=b-m; x_i=b+n
        elif mode=='dip': d=-1 if r<0 else 1; e_i=b; x_i=b+n
        else: d=1 if r<0 else -1; e_i=b; x_i=b+n   # 'bounce' opposite of dip
        sig_i=e_i-1
        if sig_i<0 or x_i>=NB or not um[sig_i,j] or not OK[sig_i,j]: continue
        e=O[e_i,j]
        if not (e>0): continue
        sl=min(max(ksl*float(ATRP[sig_i,j]),0.005),0.15); stop=e*(1-d*sl); tgt=e*(1+d*sl*rr) if rr>0 else None; g=None; k=e_i
        while k<x_i:
            if (d==1 and L[k,j]<=stop) or (d==-1 and H[k,j]>=stop): g=-sl; break
            if tgt is not None and ((d==1 and H[k,j]>=tgt) or (d==-1 and L[k,j]<=tgt)): g=sl*rr; break
            k+=1
        if g is None:
            xp=O[x_i,j]
            if not (xp>0): continue
            g=d*(xp/e-1); k=x_i
            fund=fpaid(j,d,e_i if mode!='harvest' else e_i,x_i,incl_end=(mode!='harvest'))
        else:
            fund=fpaid(j,d,e_i,k+1,True)
        out.append((t0+e_i*M15,t0+(k if g is not None and k<x_i else x_i)*M15+M15,SY[j],d,g,sl,fund,'15m','fund_'+mode,abs(r)))
    out.sort(key=lambda x:(x[0],-x[9])); return out
if __name__=='__main__' and not os.environ.get('NOGRID'):
    grid('f_dip',fund_trades,dict(x=[0.003,0.005,0.01,0.02],n=[2,4,8,16],mode=['dip'],K=[30,100],ksl=[2,4],rr=[0]),minn=40)
    grid('f_dip_tp',fund_trades,dict(x=[0.005,0.01],n=[8,16],mode=['dip'],K=[30],ksl=[2,4],rr=[1,2]),minn=40)
    grid('f_harvest',fund_trades,dict(x=[0.003,0.005,0.01],m=[1,4],n=[1,2],mode=['harvest'],K=[30,100],ksl=[3]),minn=40)
    grid('f_bounce',fund_trades,dict(x=[0.005,0.01],n=[4,8],mode=['bounce'],K=[30],ksl=[3]),minn=40)
    import pickle
    for nm in ('f_dip',):
        p=strat8.RES[nm]['pick']
        for row in sorted(strat8.RES[nm]['rows'],key=lambda r:-r[2]['R'])[:40]:
            print('  ',row[0],'IS',fmt(row[1]),'| OOS',fmt(row[2]))
