import pickle,sys,numpy as np
res=pickle.load(open(sys.argv[1],'rb')); desk=sys.argv[2]
rs=[o for o in res if o['desk']==desk]; b=[o for o in rs if o['name']=='BASE'][0]
def row(o):
    x,i=o['OOS'],o['IS']; bo=o['bootOOS']; bi=o['bootIS']
    return (o['name'],100*x['ret'],100*x['mdd'],x['n'],x['R'],100*o['OOS_JulSep']['ret'],100*o['OOS_OctNov']['ret'],100*i['ret'],100*i['mdd'],i['R'],bo['med'],100*bo['pblow'],bi['med'],100*bi['pblow'],100*bo['p60'])
print('BASE',[round(v,2) if not isinstance(v,str) else v for v in row(b)])
print(f"{'name':36s} {'OOSret':>6s} {'dd':>3s} {'n':>4s} {'R':>6s} {'JS':>5s} {'ON':>5s} | {'ISret':>5s} {'dd':>3s} {'R':>6s} | {'med2x':>5s} {'blow':>5s} {'p60':>4s}| {'IS med':>6s}")
out=[]
for o in rs:
    r=row(o); out.append(r)
out.sort(key=lambda r:(r[10] if np.isfinite(r[10]) else 1e9))
for r in out:
    flag=''
    bb=row(b)
    both=(r[1]>bb[1] and r[7]>bb[7])
    flag='BOTH+' if both else ('OOS+' if r[1]>bb[1] else '')
    print(f"{r[0][:36]:36s} {r[1]:6.0f} {r[2]:3.0f} {r[3]:4d} {r[4]:+6.3f} {r[5]:5.0f} {r[6]:5.0f} | {r[7]:5.0f} {r[8]:3.0f} {r[9]:+6.3f} | {r[10]:5.0f} {r[11]:5.1f} {r[14]:4.0f}| {r[12]:6.0f} {flag}")
