import json,sqlite3,sys
def snap(db):
    c=sqlite3.connect('file:'+db+'?mode=ro',uri=True)
    a=c.execute('select cash,realized from account').fetchone()
    pos={s:json.loads(p) for s,p in c.execute('select symbol,payload from positions')}
    n=c.execute('select count(*) from trades').fetchone()[0]
    return dict(cash=round(a[0],4),realized=round(a[1],4),trades=n,pos={s:(p['side'],round(p['entry'],8),round(p['qty'],4),round(p['stop'],8),p.get('take')) for s,p in pos.items()})
if __name__=='__main__':
    print(json.dumps(snap(sys.argv[1]),sort_keys=True))
