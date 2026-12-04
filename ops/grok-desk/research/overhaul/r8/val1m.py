# validate funding-dip entry timing on 1m klines (Binance public), OOS Oct-Nov sample
import pickle,json,urllib.request,time,random,numpy as np,concurrent.futures as cf
tr=pickle.load(open('/workspace/overhaul/r8/tr_fdip_x03_n2_k2.pkl','rb'))
oct1=1790812800000
ev=[t for t in tr if t[0]>=oct1]; random.seed(1); ev=random.sample(ev,min(400,len(ev)))
def k1(t):
    Ts,Te,s,d,g,sl,fund,_,_,rate=t
    u=f'https://www.binance.com/fapi/v1/klines?symbol={s}&interval=1m&startTime={Ts-60000}&limit=40'
    for a in range(3):
        try:
            with urllib.request.urlopen(urllib.request.Request(u,headers={'User-Agent':'r8'}),timeout=15) as r: return t,json.loads(r.read())
        except Exception: time.sleep(2)
    return t,None
res=[]
with cf.ThreadPoolExecutor(6) as ex:
    for t,k in ex.map(k1,ev):
        if not k or len(k)<33: continue
        Ts,Te,s,d,g,sl,fund,_,_,rate=t
        o={int(x[0]):x for x in k}
        if Ts not in o: continue
        i=[int(x[0]) for x in k].index(Ts)
        O=[float(x[1]) for x in k]; H=[float(x[2]) for x in k]; L=[float(x[3]) for x in k]; C=[float(x[4]) for x in k]
        def run(ei,xi,px):
            stop=px*(1-d*sl)
            for j in range(ei,xi):
                if (d==1 and L[j]<=stop) or (d==-1 and H[j]>=stop): return -sl
            return d*(O[xi]/px-1)
        pre=C[i-1]   # last price before settlement
        r0=run(i,i+30,O[i]); r_pre=d*(O[i]/pre-1)
        r1=run(i+1,i+30,C[i])          # enter at close of first minute (60s late)
        r_half=run(i,i+30,(O[i]+C[i])/2) # approx 30s late
        res.append((r0,r1,r_half,r_pre,g,sl,fund,rate))
R=np.array(res); c=0.0024
print('n',len(R))
for nm,col in (('entry at settlement-minute open',0),('entry ~30s late (mid of 1st minute)',2),('entry 60s late (close of 1st minute)',1),('15m-panel result',4)):
    net=R[:,col]-c-R[:,6]; print(f'{nm:40s} net/trade {100*net.mean():+.3f}%  R {np.mean(net/R[:,5]):+.3f}  win {np.mean(net>0):.2f}')
print('move from last pre-settlement close to settlement-minute open (in trade dir):',f'{100*R[:,3].mean():+.3f}%')
