#!/usr/bin/env python3
"""SHADOW signal router (Dec 9 2026). Never blocks or changes any trade: it only reads the desks and logs what it WOULD do.
Inputs (read-only): livec-twin requests/latest.json (5m scans of the same top-20 coins live-c scans, with wick/vol/ATR per coin),
live-c/snapshot.json (the REAL desk's own last scans, positions, trades; pulled by live-c/serve_snapshot.py),
livec-aiveto/state/ai_veto.jsonl (every new entry incl. mirror legs + the AI veto verdict), livec-twin ledger (paper outcomes).
Outputs: state/decisions.jsonl, state/outcomes.jsonl, state/view.json (pushed to the dashboard by cf-worker/pusher.py)."""
import datetime, json, os, sqlite3, sys, time, traceback
HERE = os.path.dirname(os.path.abspath(__file__)); sys.path.insert(0, HERE)
import router_core as rc, router_feed as rf, history_load
G = "/home/box/ahh-ops/grok-desk"; ST = os.path.join(HERE, "state")
TW_REQ = f"{G}/livec-twin/requests/latest.json"; TW_DB = f"{G}/livec-twin/state/paper-livec-twin.db"
LIVEC = f"{G}/live-c/snapshot.json"; AIV = f"{G}/livec-aiveto/state/ai_veto.jsonl"
DEC = os.path.join(ST, "decisions.jsonl"); OUT = os.path.join(ST, "outcomes.jsonl"); VIEW = os.path.join(ST, "view.json"); MEM = os.path.join(ST, "memory.json")
ICT = datetime.timezone(datetime.timedelta(hours=7))
P = json.load(open(os.path.join(HERE, "params.json")))
POLL = 20

def log(m): print(datetime.datetime.now(ICT).isoformat(timespec="seconds"), m, flush=True)
def jload(p, d=None):
    try: return json.load(open(p))
    except Exception: return d
def jdump(p, o):
    json.dump(o, open(p + ".tmp", "w"), separators=(",", ":")); os.replace(p + ".tmp", p)
def ict(ms): return datetime.datetime.fromtimestamp(ms / 1000, ICT).strftime("%H:%M")
def pct(x): return "?" if x is None else f"{x:.0%}"

M = jload(MEM) or {"started_ms": int(time.time() * 1000), "bars_seen": [], "aiv_off": 0, "counts": {"coins_checked": 0, "signals": 0, "taken": 0, "skipped": 0, "sharp": 0, "split": 0}}
H, N_BT, N_LIVE = history_load.load()
DECS = [json.loads(l) for l in open(DEC)] if os.path.exists(DEC) else []

def plain_line(d):
    f = d["features"]; w = f.get("wick"); v = f.get("vr")
    pat = (f"wick {w:.1f} ATR, vol {v:.0f}x" if w is not None and v is not None else d["leg"])
    hist = f"hist win {pct(d['win'])} avg {d['avgR']:+.2f}R n={d['n']}" if d.get("avgR") is not None else f"hist n={d.get('n', 0)}"
    return f"{d['symbol']} {d['side']} {d['leg']} -> {pat} -> match [{d['match']}] {hist} {d['mode']} -> {d['verdict']}"

def record(sym, side, leg, feats, ts_ms, src, extra=None):
    if rf.wick_family(leg):
        d = rc.decide(H, feats, ts_ms, P)
    else:
        d = dict(verdict="TAKE", mode="split", level="", match=f"{leg} (no history yet)", buckets=rc.buckets(feats), n=0, win=None, avgR=None, live_n=0, live_avgR=None,
                 why="no history for this pattern yet -> AI veto / default take")
    rec = dict(ts_ms=ts_ms, at=ict(ts_ms), symbol=sym, side=side, leg=leg, features=feats, src=src, shadow=True, **d, **(extra or {}))
    rec["line"] = plain_line(rec)
    DECS.append(rec); open(DEC, "a").write(json.dumps(rec) + "\n")
    c = M["counts"]; c["signals"] += 1; c["taken" if d["verdict"] == "TAKE" else "skipped"] += 1; c[d["mode"]] += 1
    log("shadow " + rec["line"])
    return rec

def scan_twin():
    req = jload(TW_REQ)
    if not req: return None
    tf = ((req.get("rule_engine") or {}).get("by_interval") or {}).get("5m") or {}
    bar = tf.get("last_bar_close_ms"); rows = tf.get("signals") or []
    cand = {c["symbol"]: c for c in req.get("candidates") or []}
    if bar and bar not in M["bars_seen"]:
        M["bars_seen"] = (M["bars_seen"] + [bar])[-50:]
        M["counts"]["coins_checked"] += len(rows)
        b7 = rf.btc7()
        for r in rows:
            sg = r.get("signal")
            if sg not in ("LONG", "SHORT"): continue
            side = sg.lower(); leg = r.get("leg") or ("W5_strict_x2" if max(r.get("lower_wick_atr") or 0, r.get("upper_wick_atr") or 0) >= 3 else "W5_wick_fade")
            feats = dict(side=side, wick=r.get("lower_wick_atr") if side == "long" else r.get("upper_wick_atr"), vr=r.get("vol_ratio"), atrp=r.get("atr_pct"),
                         btc7=b7, chg24=(cand.get(r["symbol"]) or {}).get("change_24h_pct"), hour=datetime.datetime.fromtimestamp(bar / 1000, datetime.timezone.utc).hour,
                         rsi=r.get("rsi"), sl_pct=r.get("sl_pct"))
            record(r["symbol"], side, leg, feats, bar, "livec-twin 5m scan", {"outcome_desk": r.get("outcome")})
    coins = []
    for r in rows:
        lw, uw, vr = r.get("lower_wick_atr") or 0, r.get("upper_wick_atr") or 0, r.get("vol_ratio") or 0
        sig = r.get("signal")
        coins.append(dict(symbol=r["symbol"], wick=round(max(lw, uw), 2), vr=round(vr, 2), atrp=r.get("atr_pct"), rsi=r.get("rsi"),
                          status=("signal " + sig.lower()) if sig in ("LONG", "SHORT") else "checked, no setup yet",
                          closest=f"wick {max(lw, uw):.1f}/2.5 ATR, vol {vr:.1f}/10x"))
    return dict(bar_close_ms=bar, bar_at=ict(bar) if bar else None, coins=coins, scanned_at=tf.get("scanned_at"))

def scan_aiveto():
    """Entries the twin-copy desk actually tried (incl. mirror legs) + the AI veto verdict, used for mirror signals and the split branch."""
    if not os.path.exists(AIV): return
    sz = os.path.getsize(AIV)
    if sz < M["aiv_off"]: M["aiv_off"] = 0
    with open(AIV) as f:
        f.seek(M["aiv_off"]); data = f.read(); M["aiv_off"] = f.tell()
    for line in data.splitlines():
        try: a = json.loads(line)
        except Exception: continue
        s = a.get("signal") or {}; sym = s.get("symbol"); side = (s.get("side") or "").lower()
        ts = int(datetime.datetime.fromisoformat(s["ts"].replace("Z", "+00:00")).timestamp() * 1000)
        leg = rf.leg_of(s.get("rule_reason"), s.get("mirror"))
        ai = dict(final=a.get("final"), reason=(a.get("reason") or a.get("error") or "")[:160])
        near = [d for d in DECS[-50:] if d["symbol"] == sym and d["side"] == side and abs(d["ts_ms"] - ts) < 15 * 60000]
        if near:
            near[-1]["ai"] = ai; continue
        if ts < M["started_ms"] - 3600000: continue  # no backfill of old veto lines
        f0 = rf.from_reason(s.get("rule_reason"), side) or {}
        feats = dict(side=side, wick=f0.get("wick"), vr=f0.get("vr"), atrp=None, btc7=rf.btc7(), chg24=None, hour=datetime.datetime.fromtimestamp(ts / 1000, datetime.timezone.utc).hour)
        record(sym, side, leg, feats, ts, "livec-aiveto entry", {"ai": ai})

def outcomes():
    """Attach closed paper (twin) and real (live-c) trades to logged decisions; feed them into History as live samples."""
    paper = []
    try:
        c = sqlite3.connect(f"file:{TW_DB}?mode=ro", uri=True, timeout=2)
        paper = [json.loads(p) for (p,) in c.execute("select payload from trades order by id desc limit 200")]; c.close()
    except Exception: pass
    real = ((jload(LIVEC) or {}).get("trades")) or []
    for d in DECS:
        for srcname, trades in (("paper", paper), ("real", real)):
            if (d.get("outcome") or {}).get(srcname): continue
            for t in trades:
                if t.get("symbol") != d["symbol"] or t.get("side") != d["side"] or (t.get("close_time") or 0) <= d["ts_ms"]: continue
                ot = t.get("open_time") or 0
                if ot and abs(ot - d["ts_ms"]) > 20 * 60000: continue
                if not ot and t["close_time"] - d["ts_ms"] > 9 * 3600000: continue
                sl = (d["features"].get("sl_pct") or max(0.5, min(8.0, 4 * (d["features"].get("atrp") or 2)))) / 100
                dd = 1 if d["side"] == "long" else -1
                R = dd * (t["exit"] / t["entry"] - 1) / sl
                words = {"stop_loss": "stop hit", "exchange_exit": "stop or target hit on Binance", "take_profit": "target hit", "rule_max_hold": "time exit (8h)"}.get(t.get("reason"), t.get("reason"))
                o = dict(R=round(R, 3), net=round(t.get("net_pnl", 0), 4), result=words, close_ms=t["close_time"])
                d.setdefault("outcome", {})[srcname] = o
                if rf.wick_family(d["leg"]):
                    rec = dict(close_ms=t["close_time"], buckets=d["buckets"], R=R, source=srcname, symbol=d["symbol"])
                    open(OUT, "a").write(json.dumps(rec) + "\n"); H.add(rec["close_ms"], rec["buckets"], R, srcname)
                break
    # rewrite decisions with outcomes/ai attached (small file)
    with open(DEC + ".tmp", "w") as f:
        for d in DECS[-2000:]: f.write(json.dumps(d) + "\n")
    os.replace(DEC + ".tmp", DEC)

def hist_table(now):
    rows = []
    for side in ("short", "long"):
        for wk in ("2.5-3", "3-4", "4-6", "6+"):
            st = H.stats({"side": side, "wick": wk}, ("side", "wick"), now, P.get("window_days"))
            rows.append(dict(pattern=f"{side} wick {wk} ATR", n=st["n"], win=st["win"], avgR=st["avgR"], live_n=st["live_n"], live_avgR=st["live_avgR"]))
    return rows

def view(tw):
    now = int(time.time() * 1000); lc = jload(LIVEC) or {}; stt = lc.get("status") or {}
    real_scans = stt.get("last_scans") or []
    v = dict(generated_ms=now, mode="SHADOW: logs only, never blocks a real or paper trade", params={k: P[k] for k in ("n_min", "win_skip", "r_skip", "window_days", "levels")},
             counts=M["counts"], started_ms=M["started_ms"], history=dict(backtest=N_BT, live=N_LIVE + sum(1 for d in DECS for _ in (d.get("outcome") or {}))),
             twin=tw, real=dict(label="REAL MONEY: live-c", last_scan_at=stt.get("last_scan_at"), checked=[dict(symbol=s.get("symbol"), leg=s.get("leg"),
                  result=("checked, no setup yet" if s.get("result") == "no signal" else s.get("result"))) for s in real_scans[-20:]],
                  positions=[dict(symbol=p.get("symbol"), side=p.get("side")) for p in lc.get("positions") or []], env=stt.get("binance_env")),
             hist=hist_table(now), decisions=[{**{k: d.get(k) for k in ("ts_ms", "at", "symbol", "side", "leg", "verdict", "mode", "match", "n", "win", "avgR", "why", "line", "ai", "outcome", "src")}, "wick": (d.get("features") or {}).get("wick")} for d in DECS[-40:]],
             trial=dict(id="livec-router", label="Paper trial: real desk + signal filter"))
    jdump(VIEW, v)

def main():
    os.makedirs(ST, exist_ok=True)
    log(f"router shadow start: history backtest {N_BT} + live {N_LIVE}, params {P}")
    while True:
        t0 = time.time()
        try:
            tw = scan_twin(); scan_aiveto(); outcomes(); view(tw); jdump(MEM, M)
        except Exception as e:
            log("error " + "".join(traceback.format_exception_only(type(e), e)).strip()[:300])
        time.sleep(max(2, POLL - (time.time() - t0)))

if __name__ == "__main__":
    main()
