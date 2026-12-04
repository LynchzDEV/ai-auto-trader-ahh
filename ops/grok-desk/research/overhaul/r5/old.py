import sys,os,glob; sys.path.insert(0,'/workspace/overhaul/r5')
import numpy as np,pandas as pd,itertools,pickle
from lite import sim,port,MON,OOS,IS,t0
def load_fc(syms,nh):
    col={s:i for i,s in enumerate(syms)}; F=np.zeros((nh+2,len(syms)))
    for f in glob.glob('/workspace/overhaul/funding/*.csv'):
        s=os.path.basename(f).rsplit('-',2)[0]
        if s not in col: continue
        d=pd.read_csv(f); ti=((d.iloc[:,0].values-t0)//3600000).astype(int); ok=(ti>=0)&(ti<nh)
        np.add.at(F[:,col[s]],ti[ok],d.iloc[:,-1].values[ok])
    return np.cumsum(F,0),col
if not os.environ.get('NO_P5'):
    z=np.load('/workspace/overhaul/r5/p5.npz'); SY5=[str(s) for s in z['syms']]
    P5={k:z[k] for k in 'ohlcq'}; OI5=z['OI']; U=z['U']; FC,col15=load_fc(SY5,len(U))
def agg(P,OI,f):
    if f==1: return P,OI
    n=P['c'].shape[0]//f; r=lambda x:x[:n*f].reshape(n,f,-1)
    with np.errstate(all='ignore'):
        o=r(P['o'])[:,0]; c=r(P['c'])[:,-1]; h=np.nanmax(r(P['h']),1); l=np.nanmin(r(P['l']),1); q=np.nansum(r(P['q']),1)
    bad=~np.isfinite(r(P['c'])).all(1); 
    for a in (o,c,h,l,q): a[bad]=np.nan
    return dict(o=o,h=h,l=l,c=c,q=q), r(OI)[:,-1]
def ema(x,n): return pd.DataFrame(x).ewm(span=n,adjust=False,ignore_na=True).mean().values
def wilder(x,n): return pd.DataFrame(x).ewm(alpha=1/n,adjust=False).mean().values
def build(tf):
    f={'5m':1,'15m':3}[tf]; P,OI=agg(P5,OI5,f); step=300000*f
    o,h,l,c,q=P['o'],P['h'],P['l'],P['c'],P['q']
    e9,e21=ema(c,9),ema(c,21); macd=ema(c,12)-ema(c,26); hist=macd-ema(macd,9)
    pc=np.vstack([c[:1],c[:-1]]); tr=np.fmax(h-l,np.fmax(np.abs(h-pc),np.abs(l-pc))); atr=wilder(tr,14)
    d=np.nan_to_num(np.diff(c,axis=0,prepend=c[:1])); rsi=100-100/(1+wilder(np.maximum(d,0),14)/np.maximum(wilder(np.maximum(-d,0),14),1e-12))
    vr=q/pd.DataFrame(q).rolling(20).mean().shift(1).values
    k=3  # OI/price window: 3 bars
    oich=OI/np.vstack([np.full((k,OI.shape[1]),np.nan),OI[:-k]])-1; pch=c/np.vstack([np.full((k,c.shape[1]),np.nan),c[:-k]])-1
    k4=int(4*3600000//step)
    oich4=OI/np.vstack([np.full((k4,OI.shape[1]),np.nan),OI[:-k4]])-1; pch4=c/np.vstack([np.full((k4,c.shape[1]),np.nan),c[:-k4]])-1
    hi={n:pd.DataFrame(h).rolling(n).max().shift(1).values for n in (20,48)}
    lo={n:pd.DataFrame(l).rolling(n).min().shift(1).values for n in (20,48)}
    swl=pd.DataFrame(l).rolling(10).min().values; swh=pd.DataFrame(h).rolling(10).max().values
    up=(e9>e21).astype(np.int8); cross=np.zeros(c.shape,np.int32)  # bars since last EMA cross
    for i in range(1,len(c)): cross[i]=np.where(up[i]!=up[i-1],0,cross[i-1]+1)
    hr=(np.arange(len(c))*step)//3600000; um=U[np.clip(hr,0,len(U)-1)]
    fin=np.isfinite(c)
    run=np.zeros(c.shape,np.int32)
    for i in range(1,len(c)): run[i]=np.where(fin[i],run[i-1]+1,0)
    with np.errstate(all='ignore'):
        spread=np.abs(e9/e21-1); dist9=c/e9-1; ext=np.abs(c-e21)/atr
    return dict(P=P,step=step,oich4=oich4,pch4=pch4,e9=e9,e21=e21,hist=hist,atr=atr,rsi=rsi,vr=vr,oich=oich,pch=pch,hi=hi,lo=lo,swl=swl,swh=swh,cross=cross,um=um&(run>=60),spread=spread,dist9=dist9,ext=ext)
def signals(F,p):
    """deterministic version of the old prompt. returns (L,S) bool arrays."""
    c=F['P']['c']; v=F['vr']; up=F['e9']>F['e21']; dn=~up
    with np.errstate(all='ignore'):
        oiB=(F['pch']>0)&(F['oich']>0); oiBe=(F['pch']<0)&(F['oich']>0)
        oiRU=(F['pch']>0)&(F['oich']<0); oiRD=(F['pch']<0)&(F['oich']<0)
        notex=F['ext']<=p['ext']  # move not EXHAUSTED
        base=F['um']&notex&(v>=0.4)
        N=p['N']
        bL=(c>F['hi'][N])&(v>=p['v'])&(F['rsi']<82)&(F['hist']>0)
        bS=(c<F['lo'][N])&(v>=p['v'])&(F['rsi']>18)&(F['hist']<0)
        pL=up&(F['spread']>=0.003)&(F['dist9']>=-0.04)&(F['dist9']<=0.005)&(c>F['e21'])&(v<=1.5)&(F['cross']<=p['mat'])&(F['rsi']>40)&(F['rsi']<82)
        pS=dn&(F['spread']>=0.003)&(F['dist9']<=0.04)&(F['dist9']>=-0.005)&(c<F['e21'])&(v<=1.5)&(F['cross']<=p['mat'])&(F['rsi']<60)&(F['rsi']>18)
        if p['oi']:
            bL&=oiB; bS&=oiBe; pL&=~oiRU; pS&=~oiRD
        else:
            pass
        # trend alignment: counter-trend breakouts need OI confirmation even when OI is off elsewhere
        bL&=up|(oiB&(F['vr']>=2*p['v'])); bS&=dn|(oiBe&(F['vr']>=2*p['v']))
        # 'score 4/4' trend entry seen in Palm's logs: EMA9>EMA21, price>EMA9, RSI>50, MACD hist>0, early move, OI 4h rising with price
        sL=up&(c>F['e9'])&(F['rsi']>50)&(F['rsi']<75)&(F['hist']>0)&(F['cross']<=p['mat'])
        sS=dn&(c<F['e9'])&(F['rsi']<50)&(F['rsi']>25)&(F['hist']<0)&(F['cross']<=p['mat'])
        if p['oi']:
            sL&=(F['pch4']>0)&(F['oich4']>0); sS&=(F['pch4']<0)&(F['oich4']>0)
        L=np.zeros_like(bL); S=np.zeros_like(bS)
        if 'b' in p['types']: L|=bL; S|=bS
        if 'p' in p['types']: L|=pL; S|=pS
        if 's' in p['types']: L|=sL; S|=sS
        if p['side']=='long': S[:]=False
        if p['side']=='short': L[:]=False
    return L&base,S&base
def trades(F,p,tf):
    P=F['P']; o,h,l,c=P['o'],P['h'],P['l'],P['c']; step=F['step']; Ls,Ss=signals(F,p)
    out=[]; maxb=int(3*86400000//step)
    for dd,Mk in ((1,Ls),(-1,Ss)):
        busy={}
        ii,jjs=np.nonzero(Mk); order=np.lexsort((ii,jjs))
        for i,j in zip(ii[order],jjs[order]):
            jj=i+1
            if busy.get(j,-1)>=jj: continue
            if jj>=len(c) or not np.isfinite(o[jj,j]): continue
            e=o[jj,j]
            sw=F['swl'][i,j] if dd==1 else F['swh'][i,j]
            sl=abs(e-sw)/e if np.isfinite(sw) else 0.03
            sl=min(max(sl,0.03),0.08); tp=max(3*sl,0.035)
            k,r=sim(o[:,j],h[:,j],l[:,j],c[:,j],jj,dd,sl,tp,p['ta'],p['td'],maxb)
            if k<0: continue
            busy[j]=k
            Ts=t0+jj*step; Te=t0+(k+1)*step; s=SY5[j]; fund=0.0
            if s in col15:
                ha=(jj*step)//3600000+1; hb=((k+1)*step)//3600000
                if hb>ha and ha>0: fund=(FC[hb-1,col15[s]]-FC[ha-1,col15[s]])*dd
            out.append((Ts,Te,s,dd,r,sl,fund,'old',tf,float(np.nan_to_num(F['vr'][i,j]))))
    out.sort(key=lambda x:(x[0],-x[9])); return out
SIZING={'orig_2x':dict(risk={'old':99.0},mm=0.20,lev=10,maxpos=3),'risk1.5':dict(risk={'old':0.015},mm=0.15,lev=20,maxpos=3),'risk1.5_6':dict(risk={'old':0.015},mm=0.15,lev=20,maxpos=6)}
if __name__=='__main__':
    rows=[]
    BASE=dict(N=20,v=2.0,ext=3.0,mat=36,oi=True,types='bp',side='both',ta=0.015,td=0.008)
    grid=[dict(BASE)]
    for oi,types,side,ext in itertools.product((True,False),('b','p','s','bp','bps'),('both','short'),(3.0,5.0)):
        grid.append(dict(BASE,oi=oi,types=types,side=side,ext=ext))
    for tf in ('5m','15m'):
        F=build(tf); print(tf,'built',flush=True)
        for gi,p in enumerate(grid):
            tr=trades(F,p,tf)
            for sz,S in SIZING.items():
                kw=dict(maxpos=S['maxpos'],mm=S['mm'],lev=S['lev'],dd=0.4)
                ri=port(tr,S['risk'],start=IS[0],end=IS[1],**kw); ro=port(tr,S['risk'],start=OOS[0],end=OOS[1],**kw)
                rows.append(dict(tf=tf,gi=gi,sz=sz,**{k:p[k] for k in p},**{k+'_is':v for k,v in ri.items() if k!='months'},**{k+'_oos':v for k,v in ro.items() if k!='months'},mon_oos=ro['months']))
            if gi%10==0: print(tf,gi,flush=True)
        pd.DataFrame(rows).to_pickle('/workspace/overhaul/r5/old_df.pkl')
