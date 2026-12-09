"""Market helpers for the signal router. Binance public www.binance.com/fapi/v1 only (box rule); honours pdesk/binance_ban.json.
No keys are read. Small caches in router/state/ keep request weight tiny."""
import json, math, os, re, time, urllib.request

BASE = "https://www.binance.com/fapi/v1"
BAN = "/home/box/ahh-ops/grok-desk/pdesk/binance_ban.json"
HERE = os.path.dirname(os.path.abspath(__file__))
STATE = os.path.join(HERE, "state")

def banned():
    try:
        return int(json.load(open(BAN)).get("until", 0)) > time.time() * 1000
    except Exception:
        return False

def get(path, **q):
    if banned():
        raise RuntimeError("binance ban file active")
    url = BASE + path + ("?" + "&".join(f"{k}={v}" for k, v in q.items()) if q else "")
    req = urllib.request.Request(url, headers={"User-Agent": "grokdesk-router/1"})
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return json.loads(r.read())
    except urllib.error.HTTPError as e:
        if e.code in (418, 429):  # final: never retry here; the desks own the ban file
            raise RuntimeError(f"binance {e.code}")
        raise

def btc7(max_age=600):
    """BTC 7-day return % (last closed 1h close vs 168 bars earlier), cached."""
    fp = os.path.join(STATE, "btc7.json")
    try:
        c = json.load(open(fp))
        if time.time() - c["at"] < max_age:
            return c["v"]
    except Exception:
        pass
    try:
        k = get("/klines", symbol="BTCUSDT", interval="1h", limit=170)
        closed = [x for x in k if int(x[6]) < time.time() * 1000]
        v = (float(closed[-1][4]) / float(closed[-169][4]) - 1) * 100
        os.makedirs(STATE, exist_ok=True)
        json.dump({"at": time.time(), "v": v}, open(fp + ".tmp", "w")); os.replace(fp + ".tmp", fp)
        return v
    except Exception:
        return None

def wilder(x, n):
    out, a = [], None
    for v in x:
        a = v if a is None else a + (v - a) / n
        out.append(a)
    return out

def bar5m(sym):
    """Last CLOSED 5m bar features like grokdesk evalWick: atrp %, wicks in ATR, vol ratio, rsi."""
    k = [x for x in get("/klines", symbol=sym, interval="5m", limit=300) if int(x[6]) < time.time() * 1000]
    o = [float(x[1]) for x in k]; h = [float(x[2]) for x in k]; l = [float(x[3]) for x in k]; c = [float(x[4]) for x in k]; q = [float(x[7]) for x in k]
    tr = [h[0] - l[0]] + [max(h[i] - l[i], abs(h[i] - c[i - 1]), abs(l[i] - c[i - 1])) for i in range(1, len(c))]
    atr = wilder(tr, 14)[-1]
    vma = sum(q[-21:-1]) / 20
    return dict(atrp=atr / c[-1] * 100, lower_wick_atr=(min(o[-1], c[-1]) - l[-1]) / atr, upper_wick_atr=(h[-1] - max(o[-1], c[-1])) / atr,
                vr=q[-1] / max(vma, 1), close_ms=int(k[-1][6]) + 1)

def chg24(sym):
    try:
        return float(get("/ticker/24hr", symbol=sym)["priceChangePercent"])
    except Exception:
        return None

RE_WICK = re.compile(r"wick ([0-9.]+)/([0-9.]+) ATR, vol ([0-9.]+)x, rsi ([0-9.]+)")

def from_reason(reason, side):
    """Parse 'leg: wick L/U ATR, vol Vx, rsi R' from a grokdesk rule reason."""
    m = RE_WICK.search(reason or "")
    if not m:
        return None
    lw, uw, vr, rsi = map(float, m.groups())
    return dict(wick=lw if side == "long" else uw, vr=vr, rsi=rsi)

def leg_of(reason, mirror=False):
    if mirror or (reason or "").startswith("mirror"):
        return "mirror"
    m = re.search(r"/([A-Za-z0-9_]+):", reason or "")
    return m.group(1) if m else "?"

def wick_family(leg):
    return leg.startswith("W5")
