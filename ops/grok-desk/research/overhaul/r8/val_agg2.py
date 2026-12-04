# entry latency test with data.binance.vision daily aggTrades (not the rate-limited API)
import pickle,random,os,io,zipfile,urllib.request,datetime as dt,numpy as np,pandas as pd,sys
x=float(sys.argv[1]); N=int(sys.argv[2])
tr=pickle.load(open('/workspace/overhaul/r8/tr_fdip_x03_n2_k2.pkl','rb'))
oct1=1790812800000
ev=[t for t in tr if t[0]>=oct1 and t[9]>=x]; random.seed(3); ev=random.sample(ev,min(N,len(ev)))
D='/workspace/overhaul/r8/agg'; os.makedirs(D,exist_ok=True)
def load(s,day):
    f=f'{D}/{s}-{day}.npz'
    if os.path.exists(f): z=np.load(f); return z['T'],z['P']
    u=f'https://data.binance.vision/data/futures/um/daily/aggTrades/{s}/{s}-aggTrades-{day}.zip'
    try: b=urllib.request.urlopen(urllib.request.Request(u,headers={'User-Agent':'r8'}),timeout=120).read()
    except Exception as e: print('miss',s,day,e,flush=True); return None
    z=zipfile.ZipFile(io.BytesIO(b)); n=z.namelist()[0]
    df=pd.read_csv(z.open(n),header=None)
    if not str(df.iloc[0,0]).isdigit(): df=df.iloc[1:]
    P=df.iloc[:,1].astype(float).values; T=df.iloc[:,5].astype(np.int64).values
    np.savez(f,T=T,P=P); return T,P
DL=[0,1,2,3,5,10,20,30,60]; rows=[]
for t in ev:
    Ts,Te,s,d,g,sl,fund,_,_,rate=t
    day=dt.datetime.fromtimestamp(Ts/1000,dt.timezone.utc).strftime('%Y-%m-%d')
    r=load(s,day)
    if r is None: continue
    T,P=r; i0=np.searchsorted(T,Ts)
    if i0==0 or i0>=len(T): continue
    px=[P[min(np.searchsorted(T,Ts+dl*1000),len(P)-1)] for dl in DL]
    xp=P[min(np.searchsorted(T,Ts+30*60000),len(P)-1)]
    rows.append([d,sl,P[i0-1]]+px+[xp])
R=np.array(rows,float); c=0.0024; d=R[:,0]
print(f'x>={x}: n={len(R)} events (Oct-Nov), exit at +30m, no stop, costs 0.24% RT')
print(f' last trade before settlement -> +30m: {100*np.mean(d*(R[:,-1]/R[:,2]-1)-c):+.3f}% (not tradable: would pay the funding)')
for i,dl in enumerate(DL):
    e=R[:,3+i]; n_=d*(R[:,-1]/e-1)-c; print(f' entry +{dl:2d}s: net {100*n_.mean():+.3f}%  median {100*np.median(n_):+.3f}%  win {np.mean(n_>0):.2f}')
