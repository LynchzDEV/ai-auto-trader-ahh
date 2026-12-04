exec(open('/workspace/overhaul/r4/short.py').read().split("rows=[]")[0])
v3=merge_legs(leg_trades15('15m',A15,10,0),leg_trades15('15m',B15,20,0),leg_trades15('1h',A1H,18,0))
def run(extra,lab):
    tr=sorted(v3+extra,key=lambda x:(x[0],x[7]!='15m',-x[9]))
    risk={'15m':0.015,'1h':0.01,'S':0.01}; cap={'15m':4,'1h':4,'S':2}
    for mp in (6,8):
        o=port(tr,risk,maxpos=mp,cap=cap,start=OOS[0],end=OOS[1]); i=port(tr,risk,maxpos=mp,cap=cap,start=IS[0],end=IS[1])
        print(lab,mp,'| OOS %.3f dd %.3f tpd %.2f cal %.2f | IS %.3f dd %.3f tpd %.2f cal %.2f'%(o['ret'],o['mdd'],o['tpd'],o['cal'],i['ret'],i['mdd'],i['tpd'],i['cal']),flush=True)
run([], 'v3 alone')
run(trades(breakdown(('hot',20),48,1.0,'btc200',0.03),EX['trail'],'brk'),'v3+brk hot20 btc200 N48 (hindsight best)')
run(trades(breakdown(('hot',20),48,1.0,'btc200',1.0),EX['trail'],'brk'),'v3+brk same, no ATR cap')
run(trades(xsec(('hot',20),'btc24',2,-0.05,24),EX['tp'],'xs'),'v3+xs hot20 btc24 (walk-forward pick)')
run(trades(pullback(('hot',10),'btc50_200'),EX['trail'],'pb'),'v3+pullback hot10')
