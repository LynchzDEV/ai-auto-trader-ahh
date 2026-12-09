#!/usr/bin/env python3
"""SHADOW signal router (Dec 9 2026). Never blocks or changes any trade: it only reads the desks and logs what it WOULD do.
Inputs (read-only): livec-twin requests/latest.json (5m scans of the same top-20 coins live-c scans, with wick/vol/ATR per coin),
live-c/snapshot.json (the REAL desk's own last scans, positions, trades; pulled by live-c/serve_snapshot.py),
livec-aiveto/state/ai_veto.jsonl (every new entry incl. mirror legs + the AI veto verdict), livec-twin ledger (paper outcomes).
Outputs: state/decisions.jsonl, state/outcomes.jsonl, state/view.json (pushed to the dashboard by cf-worker/pusher.py)."""
import datetime, json, os, re, sqlite3, sys, time, traceback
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
        M.setdefault("coins_by_bar", {})[str(bar)] = len(rows)
        M["coins_by_bar"] = {k: v for k, v in M["coins_by_bar"].items() if int(k) >= int(time.time() * 1000) - 3 * 86400000}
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
        rsi = r.get("rsi"); cpos = r.get("close_pos")
        short_c = dict(side="short (upper wick)", wick=uw, rsi_ok=(rsi is not None and rsi >= 60), close_ok=(cpos is not None and cpos <= 0.5))
        long_c = dict(side="long (lower wick)", wick=lw, rsi_ok=(rsi is not None and rsi <= 40), close_ok=(cpos is not None and cpos >= 0.5))
        c = short_c if uw >= lw else long_c
        close_pct = min(uw / 2.5, vr / 10, 1.0) if c is short_c else min(lw / 2.5, vr / 10, 1.0)
        coins.append(dict(symbol=r["symbol"], wick=round(max(lw, uw), 2), lower_wick=round(lw, 2), upper_wick=round(uw, 2), vr=round(vr, 2), atrp=r.get("atr_pct"),
                          rsi=rsi, close_pos=cpos, lean=c["side"], rsi_ok=c["rsi_ok"], close_ok=c["close_ok"], closeness=round(close_pct, 3),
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

WICK_MID = {"2-2.5": 2.2, "2.5-3": 2.7, "3-4": 3.5, "4-6": 5.0, "6+": 7.0}
LEVEL_NAME = {("side", "wick", "vol", "atr", "btc"): "side + wick + volume + volatility + BTC", ("side", "wick", "vol", "btc"): "side + wick + volume + BTC",
              ("side", "move24", "btc"): "side + 24h move + BTC", ("side", "wick"): "side + wick", ("side", "btc"): "side + BTC"}

def bucket_verdict(st):
    if st["n"] < P["n_min"]:
        return "split", f"only {st['n']} past setups (need {P['n_min']})"
    live_bad = st["live_n"] >= P["live_min"] and st["live_avgR"] is not None and st["live_avgR"] <= P["live_bad_r"]
    if st["win"] < P["win_skip"] and st["avgR"] <= P["r_skip"]:
        return "sharp skip", f"win {st['win']:.0%} and avg {st['avgR']:+.2f}R"
    if live_bad and st["avgR"] < P["r_take"]:
        return "sharp skip", "paper/real results bad"
    if st["avgR"] >= P["r_take"] and not live_bad:
        return "sharp take", f"avg {st['avgR']:+.2f}R"
    return "split", "borderline"

def buckets_table(now):
    out = []
    for lv in rc.LEVELS[P.get("levels", "fine")]:
        for k in sorted(H.idx):
            parts = k.split("|")
            if [x.split("=")[0] for x in parts] != list(lv): continue
            bk = dict(x.split("=", 1) for x in parts)
            if "?" in bk.values(): continue
            st = H.stats(bk, lv, now, P.get("window_days"))
            if st["n"] == 0: continue
            v, why = bucket_verdict(st)
            lab = {"wick": "wick", "vol": "vol", "atr": "volatility", "btc": "", "move24": "24h"}
            name = ", ".join((f"{lab[f]} {bk[f]}".strip() + (" ATR" if f == "wick" else "")) for f in lv if f != "side")
            out.append(dict(level=",".join(lv), level_name=LEVEL_NAME.get(tuple(lv), ",".join(lv)), side=bk.get("side"), pattern=name,
                            traded=not (bk.get("wick") == "2-2.5"), n=st["n"], win=st["win"], avgR=st["avgR"], live_n=st["live_n"], live_avgR=st["live_avgR"],
                            verdict=v, why=why))
    return out

def ict_day_start(now):
    d = datetime.datetime.fromtimestamp(now / 1000, ICT).replace(hour=0, minute=0, second=0, microsecond=0)
    return int(d.timestamp() * 1000)

def twin_open():
    try:
        c = sqlite3.connect(f"file:{TW_DB}?mode=ro", uri=True, timeout=2)
        r = [(s, json.loads(p).get("side")) for s, p in c.execute("select symbol,payload from positions")]; c.close(); return r
    except Exception:
        return []

def twin_result(d, opens):
    o = d.get("outcome") or {}
    t = o.get("paper") or o.get("real")
    if t: return t["result"], t["R"], ("twin" if o.get("paper") else "real")
    for s, side in opens:
        if s == d["symbol"] and side == d["side"]: return "open", None, "twin"
    return None, None, None

TW_LOG = f"{G}/livec-twin/logs/desk.log"
RE_SCAN = re.compile(r"^(\d{4}/\d\d/\d\d) (\d\d:\d\d:\d\d) rules\[5m\]: bar \S+ scanned (\d+) symbols, (\d+) signals")

def twin_scans_since(d0):
    """5m scans the twin (= live-c's scans) logged since d0 (ms). Box log stamps are UTC."""
    scans = coins = 0; seen = set()
    try:
        for l in open(TW_LOG, errors="replace"):
            m = RE_SCAN.match(l)
            if not m: continue
            t = int(datetime.datetime.strptime(m[1] + " " + m[2], "%Y/%m/%d %H:%M:%S").replace(tzinfo=datetime.timezone.utc).timestamp() * 1000)
            key = l.split("bar ")[1].split(" ")[0]
            if t < d0 or key in seen: continue
            seen.add(key); scans += 1; coins += int(m[3])
    except Exception:
        return None
    return scans, coins

def counters_today(now):
    d0 = ict_day_start(now)
    ts = twin_scans_since(d0)
    bars = [b for b in M["bars_seen"] if b >= d0]
    coins = M.get("coins_by_bar", {})
    sig = [d for d in DECS if d["ts_ms"] >= d0]
    skipped = [d for d in sig if d["verdict"] == "SKIP"]
    opens = twin_open(); sk = []
    for d in skipped:
        res, R, src = twin_result(d, opens)
        sk.append(dict(symbol=d["symbol"], side=d["side"], result=res or "not traded on twin", R=R))
    rs = [x["R"] for x in sk if x["R"] is not None]
    return dict(day=datetime.datetime.fromtimestamp(now / 1000, ICT).strftime("%b %d"), scans_today=ts[0] if ts else len(bars),
                coins_checked=ts[1] if ts else (sum(coins.get(str(b), 0) for b in bars) or M["counts"]["coins_checked"]),
                signals=len(sig), taken=sum(1 for d in sig if d["verdict"] == "TAKE"), skipped=len(skipped),
                sharp=sum(1 for d in sig if d["mode"] == "sharp"), split=sum(1 for d in sig if d["mode"] == "split"),
                skipped_twin=sk, skipped_twin_closed=len(rs), skipped_twin_sumR=round(sum(rs), 2) if rs else None,
                skipped_twin_wins=sum(1 for r in rs if r > 0))

def view(tw):
    now = int(time.time() * 1000); lc = jload(LIVEC) or {}; stt = lc.get("status") or {}
    real_scans = stt.get("last_scans") or []
    opens = twin_open()
    for d in DECS[-60:]:
        res, R, src = twin_result(d, opens)
        d["twin_status"] = dict(result=res, R=R, source=src) if res else None
    v = dict(generated_ms=now, mode="SHADOW: logs only, never blocks a real or paper trade", params={k: P[k] for k in ("n_min", "win_skip", "r_skip", "window_days", "levels")},
             counts=M["counts"], started_ms=M["started_ms"], history=dict(backtest=N_BT, live=N_LIVE + sum(1 for d in DECS for _ in (d.get("outcome") or {}))),
             twin=tw, real=dict(label="REAL MONEY: live-c", last_scan_at=stt.get("last_scan_at"), checked=[dict(symbol=s.get("symbol"), leg=s.get("leg"),
                  result=("checked, no setup yet" if s.get("result") == "no signal" else s.get("result"))) for s in real_scans[-20:]],
                  positions=[dict(symbol=p.get("symbol"), side=p.get("side")) for p in lc.get("positions") or []], env=stt.get("binance_env")),
             hist=hist_table(now), buckets=buckets_table(now), today=counters_today(now), decisions=[{**{k: d.get(k) for k in ("ts_ms", "at", "symbol", "side", "leg", "verdict", "mode", "match", "n", "win", "avgR", "why", "line", "ai", "outcome", "src")}, "wick": (d.get("features") or {}).get("wick"), "twin_status": d.get("twin_status")} for d in DECS[-40:]],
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
