#!/usr/bin/env python3
"""Pull the live runner's read-only snapshot over SSH and serve it for the grokdesk pusher.

Runs on the box (not the Vultr server). No ingest token is copied to the server; no API key leaves it.
The HTTP server is 127.0.0.1 only and has no controls.
"""
import json, os, subprocess, threading, time, datetime, urllib.request, urllib.error
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
# Runtime dir on the box. The repo copy of this script lives in ops/live-c/; on the box we install it next to the snapshot.
BOX_DIR = os.environ.get("LIVE_C_DIR", "/home/box/ahh-ops/grok-desk/live-c")
SNAP = os.path.join(BOX_DIR, "snapshot.json")
HOST = os.environ.get("LIVE_C_SSH_HOST", "desk@202.182.127.100")
KEY = os.environ.get("LIVE_C_SSH_KEY", os.path.expanduser("~/.ssh/vultr_desk"))
CMD = os.environ.get("LIVE_C_SSH_CMD", "/home/desk/grokdesk/ctl.sh snapshot")
ADDR = os.environ.get("LIVE_C_ADDR", "127.0.0.1")
PORT = int(os.environ.get("LIVE_C_PORT", "8100"))
POLL = int(os.environ.get("LIVE_C_POLL", "15"))

lock = threading.Lock()
state = {"body": b"", "pulled_at": 0.0, "error": None}


def log(m):
    print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"), m, flush=True)


def pull_once():
    env = os.environ.copy()
    # never pass a key file's contents; ssh uses the identity file path only
    r = subprocess.run(
        ["ssh", "-i", KEY, "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "IdentitiesOnly=yes", HOST, CMD],
        capture_output=True, timeout=25,
    )
    if r.returncode != 0:
        err = (r.stderr or r.stdout).decode("utf-8", "replace").strip().replace("\n", " ")[:200]
        raise RuntimeError(f"ssh exit {r.returncode}: {err}")
    raw = r.stdout
    o = json.loads(raw)
    if not isinstance(o, dict) or "account" not in o:
        raise RuntimeError("snapshot missing account")
    # strip anything that could have been a secret field (belt and braces)
    for k in list(o):
        if any(s in k.lower() for s in ("secret", "api_key", "apikey", "token", "password")):
            raise RuntimeError("refusing snapshot field " + k)
    o["pulled_at"] = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    try:
        remember_open_positions(o)
    except Exception as e:
        log(f"levels remember error: {type(e).__name__}")
    body = json.dumps(o, indent=2).encode()
    os.makedirs(BOX_DIR, exist_ok=True)
    tmp = SNAP + ".tmp"
    with open(tmp, "wb") as f:
        f.write(body)
    os.replace(tmp, SNAP)
    with lock:
        state["body"], state["pulled_at"], state["error"] = body, time.time(), None
    return o.get("live_mode"), o.get("label")


def load_cached():
    try:
        body = open(SNAP, "rb").read()
        json.loads(body)
        with lock:
            if not state["body"]:
                state["body"] = body
                state["pulled_at"] = os.path.getmtime(SNAP)
    except Exception:
        pass


def loop():
    fails = 0
    while True:
        try:
            mode, label = pull_once()
            fails = 0
            log(f"pull ok mode={mode} label={label}")
        except Exception as e:
            fails += 1
            if fails <= 3 or fails % 10 == 0:
                log(f"pull error: {type(e).__name__}: {str(e)[:160]}")
            with lock:
                state["error"] = str(e)[:200]
        time.sleep(POLL if fails == 0 else min(60, 5 * fails))


# ---- Mark-to-market for the dashboard (box side only; the Vultr runner is not touched) ----
# The runner's snapshot writes "mark": entry for every live position (live_snapshot.go), so the dashboard showed
# Mark == Entry and no P/L. Here we replace it with Binance's current mark price (public premiumIndex on
# www.binance.com; the box gets 451 from fapi.binance.com) and compute the unrealized P/L per position.
MARK_URL = os.environ.get("LIVE_C_MARK_URL", "https://www.binance.com/fapi/v1/premiumIndex")
MARK_TTL = float(os.environ.get("LIVE_C_MARK_TTL", "10"))        # seconds a fetched mark is reused
MARK_MAX_AGE = float(os.environ.get("LIVE_C_MARK_MAX_AGE", "90"))  # older than this = unavailable -> "—"
BAN_FILE = os.environ.get("LIVE_C_BAN_FILE", "/home/box/ahh-ops/grok-desk/pdesk/binance_ban.json")
marks_lock = threading.Lock()
marks_cache = {}   # symbol -> (mark, fetched_at)
marks_state = {"blocked_until": 0.0, "last_try": 0.0, "last_error": None}


def _num(x):
    try:
        v = float(x)
        return v if v == v else None
    except Exception:
        return None


def _ban_until():
    try:
        return float(json.load(open(BAN_FILE)).get("until") or 0) / 1000.0
    except Exception:
        return 0.0


def _fetch_marks(symbols):
    """One public premiumIndex call for all open symbols. 418/429 are final: stop calling for a while."""
    now = time.time()
    if now < marks_state["blocked_until"] or now < _ban_until():
        marks_state["last_error"] = "binance ban/backoff active"
        return
    if now - marks_state["last_try"] < 5:
        return
    marks_state["last_try"] = now
    url = MARK_URL
    if len(symbols) == 1:
        url += "?symbol=" + urllib.request.quote(symbols[0])
    try:
        req = urllib.request.Request(url, headers={"User-Agent": "grokdesk-dashboard/1.0"})
        with urllib.request.urlopen(req, timeout=6) as r:
            data = json.loads(r.read())
        rows = data if isinstance(data, list) else [data]
        got = 0
        for row in rows:
            sym, mp = row.get("symbol"), _num(row.get("markPrice"))
            if sym and mp and mp > 0:
                marks_cache[sym] = (mp, time.time())
                got += 1
        marks_state["last_error"] = None if got else "no markPrice in response"
    except urllib.error.HTTPError as e:
        marks_state["last_error"] = f"HTTP {e.code}"
        if e.code in (418, 429):
            marks_state["blocked_until"] = time.time() + 3600
            log(f"mark fetch {e.code}: backing off 1h (final)")
    except Exception as e:
        marks_state["last_error"] = f"{type(e).__name__}"


def live_marks(symbols):
    with marks_lock:
        now = time.time()
        need = [s for s in symbols if s not in marks_cache or now - marks_cache[s][1] >= MARK_TTL]
        if need:
            _fetch_marks(need)
        out = {}
        for s in symbols:
            if s in marks_cache and time.time() - marks_cache[s][1] <= MARK_MAX_AGE:
                out[s] = marks_cache[s]
        return out, marks_state["last_error"]


def enrich_marks(o):
    """Set each open position's mark to the real Binance mark price and compute unrealized P/L.
    short P/L = (entry - mark) * qty ; long P/L = (mark - entry) * qty. No mark -> mark/P/L = null (UI shows —)."""
    positions = o.get("positions")
    if not isinstance(positions, list):
        return o
    syms = sorted({p.get("symbol") for p in positions if isinstance(p, dict) and p.get("symbol")})
    marks, err = live_marks(syms) if syms else ({}, None)
    total, all_known = 0.0, True
    for p in positions:
        if not isinstance(p, dict):
            continue
        entry, qty = _num(p.get("entry")), _num(p.get("qty"))
        m = marks.get(p.get("symbol"))
        if not m or not entry or entry <= 0 or qty is None:
            p["runner_mark"] = p.get("mark")  # what the runner sent (its entry fallback)
            p["mark"] = None
            p["mark_source"] = "unavailable"
            p["unrealized_pnl"] = None
            p["pnl_price_pct"] = None
            p["roe_pct"] = None
            all_known = False
            continue
        mark, at = m
        short = str(p.get("side", "")).lower() == "short"
        pnl = (entry - mark) * qty if short else (mark - entry) * qty
        notional = abs(qty) * entry
        lev = _num(p.get("leverage")) or 1.0
        margin = _num(p.get("margin")) or (notional / lev if lev > 0 else notional)
        p["runner_mark"] = p.get("mark")
        p["mark"] = mark
        p["mark_source"] = "binance_mark"
        p["mark_at"] = datetime.datetime.fromtimestamp(at, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
        p["unrealized_pnl"] = round(pnl, 4)
        p["pnl_price_pct"] = round(100 * pnl / notional, 4) if notional > 0 else None
        p["roe_pct"] = round(100 * pnl / margin, 4) if margin > 0 else None
        total += pnl
    acct = o.get("account")
    if isinstance(acct, dict):
        if not positions:
            acct["unrealized_pnl"] = 0.0
        else:
            acct["unrealized_pnl"] = round(total, 4) if all_known else None
    if syms:
        o["marks"] = {s: marks[s][0] for s in marks}
        st = o.get("status")
        if isinstance(st, dict):
            st["marks_source"] = "binance premiumIndex (www.binance.com)" if marks else "unavailable"
            if err and not marks:
                st["marks_error"] = err
    return o


# ---- Stop/take/open time for closed round trips (box side only; the Vultr runner is not touched) ----
# The runner's closed-trade list has no stop/take and open_time 0. While a position is open, the snapshot does carry
# stop/take/open_time, so remember them per symbol+open in a small box-side file and attach them to the matching
# closed trade later. Past trades were seeded from the server's read-only logs (entry-time sl/tp %, trades.jsonl open time).
LEVELS = os.environ.get("LIVE_C_LEVELS", os.path.join(BOX_DIR, "trade_levels.json"))
levels_lock = threading.Lock()


def _pos_num(x):
    v = _num(x)
    return v if v is not None and v > 0 else None


def load_levels():
    try:
        o = json.load(open(LEVELS))
        return o if isinstance(o, dict) else {}
    except Exception:
        return {}


def remember_open_positions(o):
    """Record stop/take/open_time of every open position (key symbol|open_time)."""
    positions = o.get("positions")
    if not isinstance(positions, list):
        return
    with levels_lock:
        lv = load_levels()
        changed = False
        for p in positions:
            if not isinstance(p, dict) or not p.get("symbol"):
                continue
            ot = _pos_num(p.get("open_time")) or _pos_num(p.get("opened_ms"))
            if not ot:
                continue
            key = f"{p['symbol']}|{int(ot)}"
            rec = {"symbol": p["symbol"], "side": p.get("side"), "open_time": int(ot), "entry": _pos_num(p.get("entry")),
                   "stop": _pos_num(p.get("stop")), "take": _pos_num(p.get("take")), "source": "snapshot open position"}
            old = lv.get(key)
            if old is None or any(old.get(k) != rec[k] for k in ("stop", "take", "entry", "side")):
                if old is not None:  # keep a previously known level if the snapshot drops it
                    for k in ("stop", "take"):
                        if rec[k] is None and old.get(k) is not None:
                            rec[k] = old[k]
                lv[key] = rec
                changed = True
        if changed:
            tmp = LEVELS + ".tmp"
            with open(tmp, "w") as f:
                json.dump(lv, f, indent=1, sort_keys=True)
            os.replace(tmp, LEVELS)


def enrich_trades(o):
    """Attach stop/take/open_time from the remembered levels to closed trades that lack them."""
    trades = o.get("trades")
    if not isinstance(trades, list):
        return o
    with levels_lock:
        recs = [r for r in load_levels().values() if isinstance(r, dict)]
    for t in trades:
        if not isinstance(t, dict) or not t.get("symbol"):
            continue
        ct = _pos_num(t.get("close_time"))
        side = str(t.get("side") or "").lower()
        cands = [r for r in recs if r.get("symbol") == t["symbol"] and (not side or not r.get("side") or str(r.get("side")).lower() == side)]
        best = None
        t_open = _pos_num(t.get("open_time"))
        if t_open:
            m = [r for r in cands if _pos_num(r.get("open_time")) and abs(r["open_time"] - t_open) <= 10000]
            best = m[0] if m else None
        if best is None and ct:
            m = [r for r in cands if _pos_num(r.get("close_time")) and abs(r["close_time"] - ct) <= 15000]
            if m:
                best = min(m, key=lambda r: abs(r["close_time"] - ct))
        if best is None and ct:
            # latest remembered open of this symbol that started before this close (and is not tied to a later close)
            m = [r for r in cands if _pos_num(r.get("open_time")) and r["open_time"] <= ct
                 and not (_pos_num(r.get("close_time")) and r["close_time"] < ct - 15000)]
            if m:
                best = max(m, key=lambda r: r["open_time"])
        if best is None:
            continue
        if not t_open and _pos_num(best.get("open_time")):
            t["open_time"] = int(best["open_time"])
        for k in ("stop", "take"):
            if not _pos_num(t.get(k)) and _pos_num(best.get(k)):
                t[k] = best[k]
    return o


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        return

    def do_GET(self):
        if self.path.split("?")[0] not in ("/api/grokdesk/snapshot", "/snapshot", "/"):
            self.send_error(404)
            return
        load_cached()
        with lock:
            body, pulled, err = state["body"], state["pulled_at"], state["error"]
        if not body:
            msg = json.dumps({"error": "no live snapshot yet", "detail": err or ""}).encode()
            self.send_response(503)
            self.send_header("content-type", "application/json")
            self.send_header("content-length", str(len(msg)))
            self.end_headers()
            self.wfile.write(msg)
            return
        # mark stale if the last successful pull is older than 2 minutes
        try:
            o = json.loads(body)
            if "status" not in o or not isinstance(o["status"], dict):
                o["status"] = {}
            if pulled and time.time() - pulled > 120:
                o["status"]["desk_stale"] = True
            try:
                enrich_marks(o)
            except Exception as e:
                log(f"mark enrich error: {type(e).__name__}")
            try:
                remember_open_positions(o)
                enrich_trades(o)
            except Exception as e:
                log(f"trade levels enrich error: {type(e).__name__}")
            body = json.dumps(o).encode()
        except Exception:
            pass
        self.send_response(200)
        self.send_header("content-type", "application/json")
        self.send_header("cache-control", "no-store")
        self.send_header("content-length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def main():
    os.makedirs(BOX_DIR, exist_ok=True)
    load_cached()
    threading.Thread(target=loop, daemon=True).start()
    httpd = ThreadingHTTPServer((ADDR, PORT), Handler)
    log(f"serving {ADDR}:{PORT} (ssh {HOST})")
    httpd.serve_forever()


if __name__ == "__main__":
    main()
