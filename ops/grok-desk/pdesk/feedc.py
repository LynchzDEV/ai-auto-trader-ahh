"""Client for the local pdesk feed (pdesk/feed.py, AT-14). Every call is short-timeout and returns None on any problem so the
caller falls back to its REST path. Set "feed": false in a desk.json (or PDESK_FEED=0) to disable. PAPER ONLY."""
import json, os, time, urllib.request, urllib.parse
URL = "http://127.0.0.1:8099/"
STATS = {"feed": 0, "miss": 0}
_down_until = [0.0]
def _get(path, _t=1.0, **q):
    if os.environ.get("PDESK_FEED") == "0" or time.time() < _down_until[0]: return None
    try:
        with urllib.request.urlopen(URL + path + ("?" + urllib.parse.urlencode(q) if q else ""), timeout=_t) as r: return json.loads(r.read())
    except Exception as e:
        STATS["err"] = f"{path}: {type(e).__name__} {getattr(e, 'reason', '')}"[:120]
        if isinstance(getattr(e, "reason", None), ConnectionRefusedError): _down_until[0] = time.time() + 10   # feed process down: skip it for 10 s
        return None
def status():
    return _get("status", 0.5)
def healthy(max_age_ms=5000):
    s = status()
    return bool(s and s.get("connected") and s.get("last_msg_age_ms") is not None and s["last_msg_age_ms"] < max_age_ms)
def klines_after(sym, after):
    """Closed 1m rows [t,o,h,l,c,qv] with t >= after, only if the feed's contiguous run reaches back to `after`; else None."""
    j = _get("klines", 1.0, symbol=sym, after=int(after))
    if j and j.get("ok"): STATS["feed"] += 1; return j["rows"]
    STATS["miss"] += 1; return None
def wait_minute(syms, minute, timeout=4.0):
    """Block until every symbol's 1m bar that closed at `minute` is cached (or timeout). Returns the reply or None."""
    return _get("wait", timeout + 1.5, symbols=",".join(syms), minute=int(minute), timeout=timeout)
def price(sym, max_age_ms=3000):
    j = _get("price", 0.5, symbol=sym)
    return float(j["price"]) if j and j.get("ok") and j.get("age_ms", 1e9) <= max_age_ms else None
def tickers(max_age_ms=10000):
    """(tickers, marks) from the 24h ticker / markPrice streams in REST-like field names, or None when stale or thin."""
    j = _get("tickers", 2.0)
    if not j or not j.get("connected"): return None
    t = int(time.time() * 1000); mk = {s: m for s, m in j["marks"].items() if t - int(m["E"]) < max_age_ms}
    if len(j["tickers"]) < 200 or len(mk) < 200: return None
    return j["tickers"], mk
