import sqlite3,json,re,datetime as dt,sys
ICT=dt.timezone(dt.timedelta(hours=7))
BAN_START=dt.datetime(2026,12,4,18,16,1,tzinfo=dt.timezone.utc)
BAN_END=dt.datetime(2026,12,5,0,36,27,tzinfo=dt.timezone.utc)
def t(ms): return dt.datetime.fromtimestamp(ms/1000,dt.timezone.utc)
def f(d): return d.astimezone(ICT).strftime('%m-%d %H:%M')
def load(desk):
    base='/home/box/ahh-ops/grok-desk/'+(desk+'/' if desk!='main' else '')
    c=sqlite3.connect('file:'+base+'state/paper-%s.db'%('grok' if desk=='main' else desk)+'?mode=ro',uri=True)
    tr=[json.loads(p)|{'id':i} for i,p in c.execute('select id,payload from trades order by id')]
    pos=[json.loads(p) for (p,) in c.execute('select payload from positions')]
    acct=c.execute('select initial,cash,realized,fees,funding from account').fetchone()
    # exec lines
    ex=[]
    for l in open(base+'logs/desk.log',errors='ignore'):
        m=re.match(r'(\d{4}/\d\d/\d\d \d\d:\d\d:\d\d) rules\[(\w+)\]: (\w+) (LONG|SHORT) (\w+) .*-> executed (\S+)',l)
        if m:
            ts=dt.datetime.strptime(m.group(1),'%Y/%m/%d %H:%M:%S').replace(tzinfo=dt.timezone.utc)
            ex.append((ts,m.group(3),m.group(4).lower(),m.group(6)))
    return tr,pos,acct,ex
def leg(o,ex,sym,side):
    best=None
    for ts,s,sd,lg in ex:
        if s==sym and sd==side:
            d=abs((ts-o).total_seconds())
            if d<600 and (best is None or d<best[0]): best=(d,lg)
    return best[1] if best else '?'
if __name__=='__main__':
    desk=sys.argv[1]; since=dt.datetime(2026,12,4,19,0,tzinfo=dt.timezone.utc)
    tr,pos,acct,ex=load(desk)
    print(desk,'acct',acct,'n trades',len(tr))
    for x in tr:
        o=t(x['open_time']);c=t(x['close_time'])
        if c<since and '-a' not in sys.argv: continue
        dur=(c-o).total_seconds()/3600
        win='BAN' if BAN_START<=o<=BAN_END else ('pre' if o<BAN_START else 'post')
        print(x['id'],x['symbol'],x['side'],'open',f(o),'close',f(c),'%.1fh'%dur,'leg',leg(o,ex,x['symbol'],x['side']),'open-in',win,'pnl %.2f'%x['net_pnl'],x['reason'])
    print('OPEN')
    for p in pos:
        o=t(p['open_time']); print(p['symbol'],p['side'],f(o),leg(o,ex,p['symbol'],p['side']),'entry',p['entry'],'mark',p.get('mark'),'stop',p['stop'],'uPnL %.2f'%((p['mark']-p['entry'])*p['qty']*(1 if p['side']=='long' else -1)))
