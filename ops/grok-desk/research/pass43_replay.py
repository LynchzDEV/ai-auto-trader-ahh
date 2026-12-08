"""Replay live-c's real roll trades through the pass 43 paper realism model (pdesk engine) on real Binance 1m bars.
Entry = live's real average fill (isolates exits/fees/sizing); stop 8% / target 16% like the live W60 trades; risk 1.125% (pass 29 risk at the time)."""
import json, os, sys, shutil, tempfile, urllib.request
sys.path.insert(0, "/home/box/ahh-ops/grok-desk/pdesk")
import engine as E
real_get = E.get
lo = [json.loads(l) for l in open("live-orders.jsonl")]
lv = json.load(open("/home/box/ahh-ops/grok-desk/live-c/trade_levels.json"))
opens = [o for o in lo if o["event"] == "open"]; rts = [o for o in lo if o["event"] == "round_trip"]
TMP = tempfile.mkdtemp(prefix="replay-")
cfg = json.load(open("/home/box/ahh-ops/grok-desk/desk6/desk.json")); cfg.pop("port", None)
cfg.update(initial_equity=153.6, risk_pct=1.125, feed=False); cfg["realism"]["capital_cap_usdt"] = 153.6
os.makedirs(TMP + "/d"); json.dump(cfg, open(TMP + "/d/desk.json", "w"))
rows = []
for key, L in sorted(lv.items(), key=lambda kv: kv[1]["open_time"]):
    sym = L["symbol"]; rt = [r for r in rts if r["symbol"] == sym and abs(r["entry_avg"] / L["entry"] - 1) < 1e-6]
    if not rt or sym == "AGTUSDT": continue      # AGT is the 5m leg (lev 6), skip; open TAKE has no round trip
    rt = rt[0]; d = 1 if L["side"] == "long" else -1
    D = E.Desk(TMP + "/d"); D.prem = {}
    sl = abs(L["stop"] / L["entry"] - 1); tp = abs(L["take"] / L["entry"] - 1)
    p = D.open_pos(sym, dict(symbol=sym, side=d, sl_pct=sl, tp_pct=tp, hold_mins=480), L["entry"], "replay")
    if not p: rows.append((sym, "SKIPPED")); continue
    p["stop"], p["take"] = L["stop"], L["take"]      # live's exact tick-rounded levels
    t0 = L["open_time"]; p["open_time"] = t0; p["last_1m"] = (t0 // 60000) * 60000
    end = t0 + 481 * 60000
    k = real_get("klines", symbol=sym, interval="1m", startTime=p["last_1m"], endTime=end, limit=500)
    E.get = lambda path, **q: k if path == "klines" else (_ for _ in ()).throw(RuntimeError("offline"))
    E.now_ms = lambda: end + 60000
    D.manage(); E.get = real_get
    t = D.L["trades"][-1] if D.L["trades"] else None
    rows.append((sym, L["side"], round(p["qty"], 4), rt.get("reason"), rt["exit_avg"], rt["net"], rt["fees"], t and t["reason"], t and round(t["exit"], 8), t and round(t["net_pnl"], 4), t and round(t["fees"], 4)))
print("symbol side paper_qty | live: reason exit net fees | paper(realism): reason exit net fees")
for r in rows: print(*r)
