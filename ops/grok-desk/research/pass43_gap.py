import sqlite3,json,datetime as dt
G="/home/box/ahh-ops/grok-desk/"
LIVE_START=1796652000000  # 2026-12-07 14:00Z (go-live day)
def ts(ms): return dt.datetime.utcfromtimestamp(ms/1000+7*3600).strftime("%m-%d %H:%M")
def go(db):
    c=sqlite3.connect(f"file:{G+db}?mode=ro",uri=True)
    tr=[json.loads(r[0]) for r in c.execute("select payload from trades order by id")]
    po=[json.loads(r[0]) for r in c.execute("select payload from positions")]
    return tr,po
def py(d):
    L=json.load(open(G+d+"/state/ledger.json")); return L["trades"],L["positions"]
desks={"fast":go("fast/state/paper-fast.db"),"w5":go("w5/state/paper-w5.db"),
       "desk6":py("desk6"),"desk7":py("desk7"),"desk8":py("desk8")}
live=[json.loads(l) for l in open("trades.jsonl")]
lo=[json.loads(l) for l in open("live-orders.jsonl")]
rt=[o for o in lo if o["event"]=="round_trip"]
lv=json.load(open(G+"live-c/trade_levels.json"))
print("LIVE real round trips:")
for t in live:
    r=[o for o in rt if o["symbol"]==t["symbol"] and abs(int(dt.datetime.fromisoformat(o["at"].replace("Z","+00:00")).timestamp()*1000)-t["close_time"])<5000]
    o=r[0] if r else {}
    k=f'{t["symbol"]}|{t["open_time"]}'; L=lv.get(k,{})
    risk=abs(L.get("entry",o.get("entry_avg",0))-L.get("stop",0))*t["qty"] if L else None
    net=o.get("net",t["net_pnl"])
    print(f' {ts(t["open_time"])} {t["symbol"]:10} {t["side"]:5} entry {o.get("entry_avg")} exit {o.get("exit_avg")} stop {L.get("stop")} take {L.get("take")} net {net:+.2f} fee {o.get("fees")} R {net/risk if risk else 0:+.2f} notional {o.get("entry_avg",0)*t["qty"]:.1f}')
wins=sum(1 for o in rt if o["net"]>0); print(f" real: {len(rt)} closed, {wins} wins = {100*wins/len(rt):.0f}%  net {sum(o['net'] for o in rt):+.2f}")
for name,(tr,po) in desks.items():
    allw=sum(1 for t in tr if t["net_pnl"]>0)
    w=[t for t in tr if t["open_time"]>=LIVE_START]
    ww=sum(1 for t in w if t["net_pnl"]>0)
    print(f"\n{name}: all-time {len(tr)} closed, win {100*allw/max(1,len(tr)):.0f}%, net {sum(t['net_pnl'] for t in tr):+.1f}; since live start {len(w)} closed, win {100*ww/max(1,len(w)):.0f}%")
    reasons={}
    for t in tr: reasons[t["reason"]]=reasons.get(t["reason"],0)+1
    print("  reasons",reasons)
    for t in w:
        m=[x for x in live if x["symbol"]==t["symbol"] and abs(x["open_time"]-t["open_time"])<20*60000]
        notional=t.get("notional") or t["entry"]*t["qty"]
        print(f'  {ts(t["open_time"])} {t["symbol"]:12} {t["side"]:5} e {t["entry"]:.6g} x {t["exit"]:.6g} {t["reason"]:12} net {t["net_pnl"]:+8.2f} fee {t["fees"]:.3f} notl {notional:7.1f} {"LIVE:"+format(m[0]["net_pnl"],"+.2f") if m else "-- not in live"}')
    for p in po: print(f'  OPEN {ts(p["open_time"])} {p["symbol"]} {p["side"]}')
