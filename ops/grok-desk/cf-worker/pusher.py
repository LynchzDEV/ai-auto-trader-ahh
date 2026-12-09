#!/usr/bin/env python3
"""Reads the local read-only grokdesk UI snapshot and POSTs it to the grokdesk-ui Worker /ingest,
which stores it in a SQLite Durable Object.

Polls every 20s. Writes only when the snapshot changes (generated_at ignored), plus a 10-minute
heartbeat so the freshness banner stays current while the desk is quiet. Well under the Workers
Free Durable Object limits (100,000 requests/day and 100,000 SQL rows written/day; 20s interval
is at most ~4,320 writes/day). Secret is read from ingest-secret (chmod 600) and never printed.
"""
import hashlib, json, os, time, urllib.request, urllib.error, datetime

HERE = os.path.dirname(os.path.abspath(__file__))
SRC = "http://127.0.0.1:8088/api/grokdesk/snapshot"
DST = "https://grokdesk-ui.shikidan-com.workers.dev/ingest"
SECRET = open(os.path.join(HERE, "ingest-secret")).read().strip()
POLL = 20
HEARTBEAT = 10 * 60


def log(m):
    print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"), m, flush=True)


def fetch():
    with urllib.request.urlopen(SRC, timeout=10) as r:
        return r.read()


REG = os.path.join(HERE, "desks.json")
GD = os.path.dirname(HERE)


def registry():
    try:
        return json.load(open(REG))["desks"]
    except Exception:
        return [{"id": "main", "label": "Main desk", "config": "desk.json", "port": 8088, "versions": None}]


STATE = os.path.join(HERE, "state")  # git-ignored (**/state/)
SAMPLE_MS = 5 * 60 * 1000


def downsample(pts, n=300):
    if len(pts) <= n + 1:
        return pts
    step = len(pts) / n
    return [pts[int(i * step)] for i in range(n)] + [pts[-1]]


def mtm_merge(did, curve, eq, started_ms=0):
    """Persist a rolling mark-to-market sample (t, equity) per desk and merge it into the desk's equity_curve.
    started_ms is the desk's original start (not the current version), so older samples are kept."""
    try:
        os.makedirs(STATE, exist_ok=True)
        fp = os.path.join(STATE, f"mtm-{did}.json")
        try:
            S = json.load(open(fp))
        except Exception:
            S = []
        now = int(time.time() * 1000)
        if isinstance(eq, (int, float)) and (not S or now - S[-1]["t"] >= SAMPLE_MS):
            S.append({"t": now, "equity": round(eq, 4)})
            S = S[-3000:]
            json.dump(S, open(fp + ".tmp", "w")); os.replace(fp + ".tmp", fp)
        seen, out = set(), []
        for p in sorted([x for x in curve + S if isinstance(x.get("t"), (int, float)) and isinstance(x.get("equity"), (int, float)) and x["t"] >= (started_ms or 0)], key=lambda x: x["t"]):
            if p["t"] in seen:
                continue
            seen.add(p["t"]); out.append(p)
        return out or curve
    except Exception:
        return curve


def realized_curve(trades, start_eq, started_ms):
    """Realized-only equity: start equity plus cumulative net PnL of closed trades (one point per close)."""
    out = [{"t": started_ms, "equity": round(start_eq, 4)}] if started_ms else []
    run = start_eq
    for t in trades:
        run += t.get("net_pnl", 0)
        out.append({"t": t.get("close_time"), "equity": round(run, 4)})
    return downsample(out)



def load_last_scans(e, o):
    """Ring of last scanned coins: from the desk snapshot if present, else state/last_scans.json."""
    st = o.get("status") or {}
    scans = st.get("last_scans") or o.get("last_scans")
    if isinstance(scans, list) and scans:
        return scans[-20:]
    ops = o.get("ops_dir")
    cfg = e.get("config") or ""
    base = os.path.join(GD, os.path.dirname(cfg)) if os.path.dirname(cfg) else GD
    candidates = []
    if ops:
        candidates.append(os.path.join(ops, "state", "last_scans.json"))
    candidates.append(os.path.join(base, "state", "last_scans.json"))
    for path in candidates:
        try:
            raw = json.load(open(path))
            if isinstance(raw, dict):
                raw = raw.get("scans") or []
            if isinstance(raw, list) and raw:
                return raw[-20:]
        except Exception:
            pass
    return []


def desk_snapshot(e):
    """Trimmed snapshot of one desk (its read-only UI server) + its numbered versions, for /grokdesk/all."""
    try:
        with urllib.request.urlopen(f"http://127.0.0.1:{e['port']}/api/grokdesk/snapshot", timeout=10) as r:
            o = json.loads(r.read())
    except Exception as ex:
        return {"id": e["id"], "label": e.get("label", e["id"]), "color": e.get("color"), "error": f"{type(ex).__name__}"}
    acct = o.get("account") or {}
    trades = sorted(o.get("trades") or [], key=lambda t: t.get("close_time", 0))
    curve = o.get("equity_curve") or []
    cfg = {}
    try:
        cfg = json.load(open(os.path.join(GD, e["config"])))
    except Exception:
        pass
    vs = []
    if e.get("versions"):
        try:
            vs = json.load(open(os.path.join(GD, e["versions"], "versions.json")))["versions"]
        except Exception:
            vs = []
    if vs:
        cur = dict(vs[-1])
    else:
        cur = {"n": 1, "name": (cfg.get("rules") or {}).get("name", e["id"]), "started_ms": (curve[0].get("t") if curve else None) or (trades[0]["open_time"] if trades else None),
               "start_equity": acct.get("initial_equity") or 1000.0, "note": "no versioning on this desk (single run)"}
    st = cur.get("started_ms") or 0
    init = acct.get("initial_equity") or 1000.0
    # Full-run start (v1 / first curve point), not the current version. Charts are "% vs 1,000 start".
    desk_start = (vs[0].get("started_ms") if vs else None) or (curve[0].get("t") if curve else None) or (trades[0].get("open_time") if trades else None)
    # Version stats stay scoped to the current version; curves and the trade tape stay the full run.
    vtrades = [t for t in trades if t.get("close_time", 0) >= st]
    if e.get("self_served"):
        # pdesk curves only get a point when a trade closes (plus the live point), so sample mark-to-market equity here every 5 min
        curve = mtm_merge(e["id"], curve, acct.get("equity"), desk_start or 0)
    if desk_start and (not curve or (curve[0].get("t") or 0) > desk_start):
        curve = [{"t": desk_start, "equity": round(init, 4)}] + list(curve)
    curve = downsample(curve)
    eq = acct.get("equity")
    if isinstance(eq, (int, float)) and cur.get("start_equity"):
        cur["equity"] = eq; cur["net_pnl"] = round(eq - cur["start_equity"], 2)
        cur["net_pnl_pct"] = round(100 * (eq / cur["start_equity"] - 1), 2)
        cur["progress_to_2x_pct"] = round(100 * (eq / cur["start_equity"] - 1), 1)
    eqs = [cur.get("start_equity") or init]
    for t in vtrades:
        eqs.append(eqs[-1] + t.get("net_pnl", 0))
    pk, mdd = eqs[0], 0.0
    for x in eqs + [p.get("equity") for p in curve if isinstance(p.get("equity"), (int, float))]:
        pk = max(pk, x); mdd = max(mdd, 1 - x / pk)
    rcurve = realized_curve(trades, init, desk_start or (curve[0].get("t") if curve else None))
    wins = sum(1 for t in vtrades if t.get("net_pnl", 0) > 0)
    cur.update(trades=len(vtrades), win_rate_pct=round(100 * wins / len(vtrades), 1) if vtrades else None, max_drawdown_pct=round(100 * mdd, 2))
    past = []
    for v in reversed(vs[:-1]):
        v = dict(v)
        try:
            v["trade_list"] = sorted(json.load(open(os.path.join(GD, e["versions"], f"v{v['n']}", "trades.json"))), key=lambda t: t.get("close_time", 0))[-150:]
        except Exception:
            v["trade_list"] = []
        past.append(v)
    rules = cfg.get("rules") or {}
    scans = load_last_scans(e, o)
    status = dict(o.get("status") or {})
    if scans:
        status["last_scans"] = scans
        if not status.get("last_scan_at"):
            status["last_scan_at"] = (scans[-1] or {}).get("at")
    return {"id": e["id"], "label": o.get("label") or e.get("label", e["id"]), "color": e.get("color"), "desk": o.get("desk"), "generated_at": o.get("generated_at"),
            "kind": o.get("kind") or e.get("kind") or "paper", "live_mode": o.get("live_mode") or (o.get("status") or {}).get("live_mode"),
            "binance_env": o.get("binance_env") or (o.get("status") or {}).get("binance_env"),
            "strategy": rules.get("name"), "legs": [l.get("name") for l in rules.get("legs") or []],
            "account": acct, "status": status, "last_scans": scans, "positions": o.get("positions") or [], "trades": trades[-100:], "closed_trades_version": len(trades),
            "equity_curve": curve, "realized_curve": rcurve, "version": cur, "versions": past}


def push(body):
    req = urllib.request.Request(
        DST, data=body, method="POST",
        headers={"Authorization": "Bearer " + SECRET, "Content-Type": "application/json", "User-Agent": "grokdesk-pusher/2.0"},
    )
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code


last_hash, last_push, fails = None, 0.0, 0
log("pusher start (poll 20s, change-only + 10m heartbeat, Durable Object SQLite)")
while True:
    t0 = time.time()
    try:
        d = json.loads(fetch())
        d["desks"] = [desk_snapshot(e) for e in registry()]
        body = json.dumps(d).encode()
        d = json.loads(body)
        d.pop("generated_at", None)
        d.pop("pushed_at", None)
        d["desks"] = [{k: v for k, v in x.items() if k not in ("generated_at", "status")} for x in d["desks"]]
        h = hashlib.sha256(json.dumps(d, sort_keys=True).encode()).hexdigest()
        age = t0 - last_push if last_push else 1e9
        changed = h != last_hash
        due = changed or last_hash is None or age >= HEARTBEAT
        if due:
            st = push(body)
            if st == 200:
                last_hash, last_push, fails = h, t0, 0
                log(f"push ok changed={changed}")
            elif st in (429, 503):
                fails += 1
                wait = min(60 * (2 ** (fails - 1)), 900)
                log(f"push status {st}, backing off {wait:.0f}s (fail #{fails})")
                time.sleep(wait)
                continue
            else:
                fails += 1
                wait = min(30 * fails, 300)
                log(f"push status {st}, backing off {wait:.0f}s (fail #{fails})")
                time.sleep(wait)
                continue
    except Exception as e:
        fails += 1
        if fails <= 3 or fails % 10 == 0:
            log(f"error: {type(e).__name__}: {str(e)[:120]}")
        time.sleep(min(60, 5 * fails))
        continue
    time.sleep(max(1, POLL - (time.time() - t0)))
