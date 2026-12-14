#!/usr/bin/env python3
"""pdesk: small PAPER-ONLY futures desk engine for research desks (desk4/, desk5/, ...).

PAPER ONLY. No API keys, no order endpoints: it only reads public market data from
www.binance.com/fapi/v1 (klines, 24h tickers, premiumIndex, fundingRate) and books fills in a local
JSON ledger. Usage: engine.py --dir /home/box/ahh-ops/grok-desk/desk4 [run|status|kill|unkill|reset|snapshot]
Mirrors the backtest in research/overhaul/r8 (signal at 15m close -> fill at next price, stop/target on
1m highs/lows, stop first, 0.04% fee + 0.08% slippage per side, real funding).
"""
import argparse, urllib.error, datetime as dt, hashlib, json, math, os, shutil, sys, time, traceback, urllib.request, urllib.parse
import numpy as np
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import strats
import feedc   # AT-14: local websocket cache (pdesk/feed.py), REST is the fallback

BASE = "https://www.binance.com/fapi/v1/"
FEE, SLIP = 0.0004, 0.0008
M15 = 900_000
STABLE = {"USDCUSDT", "BTCDOMUSDT", "FDUSDUSDT", "USDEUSDT", "TUSDUSDT", "DEFIUSDT"}

def now_ms(): return int(time.time() * 1000)
def iso(ms=None): return dt.datetime.fromtimestamp((ms or now_ms()) / 1000, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")

BAN_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "binance_ban.json")
class BanError(Exception): pass
REST_N = [0]   # AT-14: Binance REST calls made by this process (logged per cycle)
def ban_until():
    try: return int(json.load(open(BAN_FILE)).get("until", 0))
    except Exception: return 0
def record_ban(until, code, body=""):
    """Write the shared ban file, only ever extending it. Read-compare-write runs under flock(BAN_FILE.lock), the
    same lock the Go desks take (server/grokdesk/banlock_unix.go), and goes through a unique temp file, so two
    writers can neither shorten a ban nor leave a half-written file (INV-B2, formal/banfile/BanFile.tla)."""
    import fcntl, tempfile
    with open(BAN_FILE + ".lock", "a") as lk:
        fcntl.flock(lk, fcntl.LOCK_EX)
        try:
            if until <= ban_until(): return
            fd, tmp = tempfile.mkstemp(prefix=".binance_ban.", suffix=".tmp", dir=os.path.dirname(BAN_FILE))
            try:
                with os.fdopen(fd, "w") as f:
                    json.dump({"until": until, "code": code, "at": iso(), "body": body[:200], "by": "pdesk"}, f)
                os.replace(tmp, BAN_FILE)
            except BaseException:
                try: os.remove(tmp)
                except OSError: pass
                raise
        finally:
            fcntl.flock(lk, fcntl.LOCK_UN)
def get(path, _once=0, _base=None, **q):
    """Binance public GET. On 418/429 it records the ban/back-off in BAN_FILE and every pdesk desk stops calling
    Binance until then (requests during a ban extend it)."""
    if ban_until() > now_ms(): raise BanError(f"binance banned/backing off until {iso(ban_until())}")
    REST_N[0] += 1
    url = (_base or BASE) + path + ("?" + urllib.parse.urlencode(q) if q else "")
    for a in range(1 if _once else 3):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "pdesk-paper/1.0"})
            with urllib.request.urlopen(req, timeout=15) as r:
                return json.loads(r.read())
        except urllib.error.HTTPError as e:
            if e.code in (418, 429):
                body = e.read().decode(errors="ignore"); until = now_ms() + (120_000 if e.code == 429 else 600_000)
                import re
                m = re.search(r"banned until (\d+)", body)
                if m:
                    v = int(m.group(1))
                    if len(m.group(1)) <= 10: v *= 1000      # Binance may state seconds; 10 digits read as ms would be 1970
                    until = max(v + 60_000, now_ms() + 120_000)
                record_ban(until, e.code, body)
                raise BanError(f"binance {e.code}, pausing until {iso(until)}")
            if a == 2: raise
            time.sleep(1 + 2 * a)
        except Exception:
            if a == 2: raise
            time.sleep(1 + 2 * a)

# ---- tradable universe guard (AT-20): only TRADING USDT-M perpetuals on Binance may be traded, whatever source supplies data ----
# Gate.io lists coins Binance does not (BVOL, MNT ...) at different prices; during the Dec 5 2026 Binance ban the Go desks traded them.
# List = Binance exchangeInfo cached in pdesk/binance_universe.json (shared with the Go desks), refreshed at most daily with ONE non-retried call
# (418/429 are final and recorded in the ban file); a failed refresh keeps the last cached copy; with no list the Gate path fails closed.
import scan_ring
UNI_FILE = os.environ.get("PDESK_UNIVERSE_FILE") or os.path.join(os.path.dirname(os.path.abspath(__file__)), "binance_universe.json")
UNI_MAX_AGE_MS, UNI_MIN_RETRY_MS = 3_600_000, 600_000   # pass 43: hourly, so delisted/halted coins drop out within the hour (was 24h)
_UNI = {"set": None, "rules": {}, "mtime": None, "size": None, "fetched": 0, "last_try": 0}
def universe_set():
    """Cached set of tradable symbols, or None when there is no usable list."""
    try:
        st = os.stat(UNI_FILE)
        if _UNI["set"] is not None and (st.st_mtime, st.st_size) == (_UNI["mtime"], _UNI["size"]): return _UNI["set"]
        d = json.load(open(UNI_FILE)); syms = d.get("symbols") or []
        if not syms: return _UNI["set"]
        _UNI.update(set=set(syms), rules=d.get("rules") or {}, mtime=st.st_mtime, size=st.st_size, fetched=int(d.get("fetched_ms", 0)))
    except Exception: pass          # missing/corrupt file: keep whatever good copy is in memory
    return _UNI["set"]
def sym_rules(sym):
    """Binance exchange filters of a listed symbol from the universe file (tick, step, min_qty, max_qty, min_notional) or None."""
    u = universe_set()
    if u is None or sym not in u: return None
    return _UNI["rules"].get(sym)
def parse_rules(info, syms):
    """Same filters as the Go live runner's parseRules (LOT_SIZE vs MARKET_LOT_SIZE: larger step/minQty, smaller maxQty)."""
    keep, out = set(syms), {}
    for x in info.get("symbols", []):
        if x.get("symbol") not in keep: continue
        r = dict(tick=0.0, step=0.0, min_qty=0.0, max_qty=0.0, min_notional=0.0); ms = mm = mx = 0.0
        for f in x.get("filters", []):
            t = f.get("filterType")
            if t == "LOT_SIZE": r.update(step=float(f.get("stepSize", 0)), min_qty=float(f.get("minQty", 0)), max_qty=float(f.get("maxQty", 0)))
            elif t == "MARKET_LOT_SIZE": ms, mm, mx = float(f.get("stepSize", 0)), float(f.get("minQty", 0)), float(f.get("maxQty", 0))
            elif t == "PRICE_FILTER": r["tick"] = float(f.get("tickSize", 0))
            elif t == "MIN_NOTIONAL": r["min_notional"] = float(f.get("notional") or f.get("minNotional") or 0)
        if ms > r["step"]: r["step"] = ms
        if mm > r["min_qty"]: r["min_qty"] = mm
        if mx > 0 and (r["max_qty"] == 0 or mx < r["max_qty"]): r["max_qty"] = mx
        out[x["symbol"]] = r
    return out
def in_universe(sym):
    """Strict (Gate path): no list -> nothing is tradable."""
    u = universe_set(); return u is not None and sym in u
def parse_exchange_info(info):
    return sorted(x["symbol"] for x in info.get("symbols", []) if x.get("status") == "TRADING" and x.get("quoteAsset") == "USDT"
                  and x.get("contractType") in ("PERPETUAL", "TRADIFI_PERPETUAL") and "_" not in x["symbol"])
def refresh_universe(getter=None):
    """Refresh the cached list when missing or >24h old. One attempt; returns True if a new list was written."""
    universe_set()
    if _UNI["set"] is not None and now_ms() - _UNI["fetched"] < UNI_MAX_AGE_MS: return False
    if now_ms() - _UNI["last_try"] < UNI_MIN_RETRY_MS: return False
    _UNI["last_try"] = now_ms()
    try:
        info = (getter or (lambda: get("exchangeInfo", _once=1)))()
        syms = parse_exchange_info(info)
        if len(syms) < 50: return False
        tmp = UNI_FILE + ".tmp"
        with open(tmp, "w") as f: json.dump(dict(fetched_ms=now_ms(), source=BASE + "exchangeInfo", filter="contractType in (PERPETUAL,TRADIFI_PERPETUAL), status=TRADING, quoteAsset=USDT", symbols=syms, rules=parse_rules(info, syms)), f)
        os.replace(tmp, UNI_FILE); universe_set(); return True
    except Exception: return False     # BanError, network, parse: keep the cached copy
# ---- pass 43 (Dec 8 2026): live-c execution model for paper desks, desk.json "realism" (off when absent) ----
# Measured on live-c's real Binance fills Dec 7-8: taker 5 bps (market entries, stop exits), maker 2 bps on the reduce-only
# post-only take-profit limit (fills exactly at the target, only after price trades through it), stops ~25 bps past the trigger
# (0/1/11/30/86 bps), entries ~at the signal price. Sizing like the live runner (server/grokdesk/live_margin.go): notional scaled
# to the capital cap above it, margin within cap x (1 - 15% free), leverage <= 10, qty floored to the lot step, min notional
# x1.02 or skip, stop/target rounded to the tick.
REAL_DEFAULTS = dict(taker_fee_bps=5.0, maker_fee_bps=2.0, entry_slip_bps=0.0, stop_slip_bps=25.0, exit_slip_bps=5.0, tp_through_bps=2.0,
                     exchange_rules=True, capital_cap_usdt=150.0, free_margin_pct=15.0, max_leverage=10, min_notional_buffer=1.02)
STOP_REASONS = ("stop_loss", "stop_gap", "trail_stop")
def real_cfg(cfg):
    r = cfg.get("realism")
    if not r or not r.get("enabled"): return None
    out = dict(REAL_DEFAULTS); out.update({k: v for k, v in r.items() if k in REAL_DEFAULTS})
    out["free_margin_pct"] = max(15.0, float(out["free_margin_pct"]))
    return out
def floor_step(v, step): return math.floor(v / step + 1e-9) * step if step and step > 0 else v
def round_tick(v, tick): return round(v / tick) * tick if tick and tick > 0 and v else v
def fit_margin(notional, mark, lev, max_lev, remain, rules, fee_rate, buf):
    """Port of the live runner's fitMargin: keep the notional if margin+fees fit, else raise leverage up to max_lev, else
    shrink. Returns (qty, notional, lev, note) or raises ValueError(reason) when live-c would skip."""
    step, mn, mq, mx = rules.get("step", 0), rules.get("min_notional", 0), rules.get("min_qty", 0), rules.get("max_qty", 0)
    lev = max(1, min(int(lev), int(max_lev)))
    def fq(n):
        q = floor_step(n / mark, step)
        if mx and q > mx: q = floor_step(mx, step)
        return q, q * mark
    need = lambda n, L: n / L + n * fee_rate * 2
    q, rn = fq(notional)
    if q <= 0 or q < mq: raise ValueError(f"qty {q:g} below minQty {mq:g} (notional {notional:.2f})")
    if rn < mn * buf: raise ValueError(f"notional {rn:.2f} below min notional {mn:g}")
    if need(rn, lev) <= remain + 1e-9: return q, rn, lev, ""
    for L in range(lev + 1, int(max_lev) + 1):
        if need(rn, L) <= remain + 1e-9: return q, rn, L, f"raised leverage {lev}x->{L}x to fit the margin budget"
    lev = int(max_lev); div = 1 / lev + 2 * fee_rate
    if remain <= 0: raise ValueError(f"no free margin left in the capital cap (remain {remain:.2f})")
    q, rn2 = fq(remain / div)
    if q <= 0 or q < mq or rn2 < mn * buf: raise ValueError(f"needs {need(rn, lev):.2f} margin, only {remain:.2f} free; smaller would be under min notional")
    return q, rn2, lev, f"scaled notional {rn:.2f}->{rn2:.2f} at {lev}x to fit the margin budget"

GATE = "https://api.gateio.ws/api/v4/futures/usdt/"
def gget(path):
    with urllib.request.urlopen(urllib.request.Request(GATE + path, headers={"User-Agent": "pdesk-paper/1.0"}), timeout=15) as r:
        return json.loads(r.read())
def gate_1m(sym, limit):
    """Fallback 1m candles from Gate.io USDT futures (only used to manage open paper positions during a Binance ban)."""
    if not in_universe(sym): raise ValueError(f"{sym} is not a TRADING USDT-M perpetual on Binance (universe guard)")
    c = sym[:-4] + "_USDT"
    url = f"https://api.gateio.ws/api/v4/futures/usdt/candlesticks?contract={c}&interval=1m&limit={min(limit, 500)}"
    with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "pdesk-paper/1.0"}), timeout=15) as r:
        k = json.loads(r.read())
    return [[int(x["t"]) * 1000, x["o"], x["h"], x["l"], x["c"]] for x in k]

class Desk:
    def __init__(self, d):
        self.d = os.path.abspath(d)
        self.cfg_path = os.path.join(self.d, "desk.json")
        self.cfg = json.load(open(self.cfg_path))
        for sub in ("state", "logs", "versions"): os.makedirs(os.path.join(self.d, sub), exist_ok=True)
        self.led_path = os.path.join(self.d, "state", "ledger.json")
        self.kill_path = os.path.join(self.d, "state", "KILL")
        self.snap_path = os.path.join(self.d, "state", "snapshot.json")
        self.vpath = os.path.join(self.d, "versions", "versions.json")
        self.strategy = strats.REGISTRY[self.cfg["strategy"]["kind"]]
        self.load()

    # ---------- ledger ----------
    def fresh(self):
        e = float(self.cfg.get("initial_equity", 1000))
        return dict(initial_equity=e, realized=0.0, fees=0.0, funding=0.0, peak=e, day=None, day_start=e,
                    killed=False, kill_reason="", halted=False, positions=[], trades=[], curve=[{"t": now_ms(), "equity": e}],
                    next_id=1, cycles=0, last_cycle=None, started_at=now_ms(), last_bar=None, marks={})
    def load(self):
        self.L = json.load(open(self.led_path)) if os.path.exists(self.led_path) else self.fresh()
    def save(self):
        tmp = self.led_path + ".tmp"; json.dump(self.L, open(tmp, "w")); os.replace(tmp, self.led_path)
    def log(self, m):
        line = f"{dt.datetime.now().astimezone().isoformat(timespec='seconds')} {m}"
        print(line, flush=True)
        with open(os.path.join(self.d, "logs", "desk.log"), "a") as f: f.write(line + "\n")
    def jlog(self, name, obj):
        with open(os.path.join(self.d, "logs", name), "a") as f: f.write(json.dumps(obj) + "\n")

    def equity(self):
        L = self.L; u = sum(self.upnl(p) for p in L["positions"])
        return L["initial_equity"] + L["realized"] + u
    def ledger_equity(self): return self.L["initial_equity"] + self.L["realized"]
    def upnl(self, p):
        m = self.L["marks"].get(p["symbol"], p["entry"])
        return p["dir"] * p["qty"] * (m - p["entry"]) - p["fee_in"] - p["funding"]

    # ---------- versions (like hf/version.py) ----------
    def cfg_hash(self):
        c = dict(self.cfg); c.pop("note", None)
        for k in ("meta_score", "kcache", "start_delay_s"): c.pop(k, None)     # AT-21: logging / data-sharing / timing switches are not a strategy change (no new version)
        return hashlib.sha1(json.dumps(c, sort_keys=True).encode()).hexdigest()[:12]
    def versions(self): return json.load(open(self.vpath)) if os.path.exists(self.vpath) else {"versions": []}
    def vstats(self, trades, start_eq):
        n = len(trades); w = sum(1 for t in trades if t["net_pnl"] > 0); pnl = sum(t["net_pnl"] for t in trades)
        return dict(trades=n, wins=w, win_rate_pct=round(100 * w / n, 1) if n else 0, realized_pnl=round(pnl, 2))
    def close_version(self, V, end_eq):
        cur = V["versions"][-1]; t = now_ms()
        mine = [x for x in self.L["trades"] if x["close_time"] >= cur["started_ms"]]
        cur.update(ended_ms=t, end_equity=round(end_eq, 2), **self.vstats(mine, cur["start_equity"]))
        vd = os.path.join(self.d, "versions", f"v{cur['n']}"); os.makedirs(vd, exist_ok=True)
        json.dump(mine, open(os.path.join(vd, "trades.json"), "w"))
    def open_version(self, V, note=""):
        n = V["versions"][-1]["n"] + 1 if V["versions"] else 1
        vd = os.path.join(self.d, "versions", f"v{n}"); os.makedirs(vd, exist_ok=True); shutil.copy(self.cfg_path, os.path.join(vd, "desk.json"))
        V["versions"].append(dict(n=n, name=self.cfg.get("name"), config_name=self.cfg["strategy"]["kind"], config_hash=self.cfg_hash(),
                                  started_ms=now_ms(), start_equity=round(self.equity(), 2), ended_ms=None, note=note))
        json.dump(V, open(self.vpath, "w"), indent=1); return n
    def version_auto(self):
        V = self.versions()
        if not V["versions"]:
            self.open_version(V, "first start"); return
        if V["versions"][-1]["config_hash"] != self.cfg_hash():
            self.close_version(V, self.equity()); self.open_version(V, "auto: desk.json changed")
    def reset(self, note="reset to initial equity"):
        V = self.versions()
        if V["versions"]:
            self.close_version(V, self.equity())
            arch = os.path.join(self.d, "versions", f"v{V['versions'][-1]['n']}", "ledger"); os.makedirs(arch, exist_ok=True)
            if os.path.exists(self.led_path): shutil.move(self.led_path, os.path.join(arch, "ledger.json"))
            V["versions"][-1]["archive"] = os.path.relpath(arch, self.d)
            json.dump(V, open(self.vpath, "w"), indent=1)
        self.L = self.fresh(); self.save(); self.open_version(V, note)

    # ---------- market ----------
    def universe(self):
        refresh_universe()
        try: return self._universe_binance()
        except BanError:
            self.source = "gate"; return self._universe_gate()
    def _universe_gate(self):
        """Fallback during a Binance ban: Gate.io USDT futures tickers (volume scaled x3 to approximate Binance's)."""
        u = self.cfg["universe"]; excl = STABLE | set(u.get("exclude", [])) | set(strats.TRADFI); rows = []; self.prem = {}
        for t in gget("tickers"):
            s = t["contract"].replace("_", "")
            try: last, hi, lo, qv, ch = float(t["last"]), float(t["high_24h"]), float(t["low_24h"]), 3 * float(t["volume_24h_quote"]), float(t["change_percentage"])
            except Exception: continue
            if not s.endswith("USDT") or s in excl or last <= 0 or lo <= 0 or qv < 1e7 or not in_universe(s): continue   # AT-20: Binance-listed only (fails closed with no list)
            self.L["marks"][s] = float(t.get("mark_price") or last)
            sc = 0.5 * (hi - lo) / lo * 100 + 0.3 * abs(ch) + 3 * math.log10(qv / 1e6) if u.get("rank", "hot") == "hot" else qv
            rows.append((sc, s))
        rows.sort(reverse=True)
        return [s for _, s in rows[: int(u.get("top_n", 20))]], [s for _, s in rows]
    def _universe_binance(self):
        self.source = "binance"
        u = self.cfg["universe"]; excl = STABLE | set(u.get("exclude", [])) | set(strats.TRADFI)
        fd = feedc.tickers() if self.cfg.get("feed", True) and ban_until() <= now_ms() else None
        if fd: ticks = [dict(v, symbol=k) for k, v in fd[0].items()]; prem = fd[1]; self.uni_src = "feed"     # AT-14: websocket tickers, no REST
        else: ticks = get("ticker/24hr"); prem = {p["symbol"]: p for p in get("premiumIndex")}; self.uni_src = "rest"
        rows = []; _U = universe_set(); self.last_ticks = ticks      # AT-21: kept for the logging-only ML score's breadth features (no extra call)
        for t in ticks:
            s = t["symbol"]
            try: last, hi, lo, qv, ch = float(t["lastPrice"]), float(t["highPrice"]), float(t["lowPrice"]), float(t["quoteVolume"]), float(t["priceChangePercent"])
            except Exception: continue
            if not s.endswith("USDT") or s in excl or s not in prem or last <= 0 or lo <= 0 or qv < 1e7: continue
            if _U is not None and s not in _U: continue     # AT-20: only TRADING perps from exchangeInfo
            if u.get("rank", "hot") == "hot": sc = 0.5 * (hi - lo) / lo * 100 + 0.3 * abs(ch) + 3 * math.log10(qv / 1e6)
            else: sc = qv
            rows.append((sc, s))
        rows.sort(reverse=True)
        for s, p in prem.items():
            try: self.L["marks"][s] = float(p["markPrice"])
            except Exception: pass
        self.prem = prem
        return [s for _, s in rows[: int(u.get("top_n", 20))]], [s for _, s in rows]
    def klines(self, sym, interval="15m", limit=499):
        if getattr(self, "source", "binance") == "gate" or ban_until() > now_ms():
            k = gget(f"candlesticks?contract={sym[:-4]}_USDT&interval={interval}&limit={limit}")
            a = np.array([[int(x["t"]) * 1000, float(x["o"]), float(x["h"]), float(x["l"]), float(x["c"]), float(x.get("sum") or 0)] for x in k])
        else:
            kc = self.cfg.get("kcache") and interval == "15m" and limit == 499 and self._kc_read(sym)       # AT-21: shared 15m cache (opt-in), same bar only
            if kc is not None and kc is not False: return kc
            k = get("klines", symbol=sym, interval=interval, limit=limit)
            a = np.array([[float(x[0]), float(x[1]), float(x[2]), float(x[3]), float(x[4]), float(x[7])] for x in k])
        if not len(a): return a
        closed = a[:, 0] + (M15 if interval == "15m" else 60_000) <= now_ms()
        a = a[closed]
        if self.cfg.get("kcache") and interval == "15m" and limit == 499 and getattr(self, "source", "binance") != "gate" and len(a): self._kc_write(sym, a)
        return a
    def _kc_path(self, sym): return os.path.join(os.path.dirname(os.path.abspath(__file__)), "mlcache", f"k15_{sym}.json")
    def _kc_read(self, sym):
        """AT-21: closed 15m bars another desk just fetched for the same latest bar (no REST). None when absent/stale."""
        try:
            d = json.load(open(self._kc_path(sym))); a = np.array(d["rows"], dtype=float)
            if len(a) >= 400 and int(a[-1, 0]) == (now_ms() // M15) * M15 - M15 and a[-1, 0] + M15 <= now_ms(): return a
        except Exception: pass
        return None
    def _kc_write(self, sym, a):
        try:
            p = self._kc_path(sym); os.makedirs(os.path.dirname(p), exist_ok=True); tmp = p + f".tmp{os.getpid()}"
            json.dump(dict(at=now_ms(), rows=a.tolist()), open(tmp, "w")); os.replace(tmp, p)
        except Exception: pass

    # ---------- AT-19: BTC 7-day trend sizing (config-driven, off unless desk.json has "btc_trend_size") ----------
    def btc_trend(self):
        """BTC return over `lookback_h` hours (default 168 = 7d) at the last CLOSED hour, from 1h klines, cached per hour (<= 1 REST call/hour).
        Same definition as research/overhaul/at19/feat.py (close of last closed hour / close lookback_h hours earlier - 1). Returns dict or None."""
        bt = self.cfg.get("btc_trend_size")
        if not bt: return None
        lb = int(bt.get("lookback_h", 168)); H = 3_600_000; t = now_ms(); hc = (t // H) * H     # hc = open time of the current (forming) hour
        c = getattr(self, "_btc_tr", None)
        if c and c["hc"] == hc and c.get("last_open") == hc - H: return c
        try:
            if getattr(self, "source", "binance") == "gate" or ban_until() > t:
                k = gget(f"candlesticks?contract=BTC_USDT&interval=1h&limit={lb + 4}")
                rows = [(int(x["t"]) * 1000, float(x["c"])) for x in k]; src = "gate"
            else:
                k = get("klines", symbol="BTCUSDT", interval="1h", limit=lb + 4)
                rows = [(int(x[0]), float(x[4])) for x in k]; src = "binance"
            rows = [r for r in rows if r[0] + H <= t]
            if len(rows) <= lb: raise ValueError(f"only {len(rows)} closed BTC 1h bars")
            r = rows[-1][1] / rows[-1 - lb][1] - 1
            self._btc_tr = dict(hc=hc, last_open=rows[-1][0], r=r, src=src, at=iso())
        except Exception as e:
            self.log(f"btc_trend error {e}")
            old = getattr(self, "_btc_tr", None)
            if old and t - old["hc"] < 3 * H: return dict(old, stale=True)          # keep the last value for up to 3h
            return None                                                              # unknown -> neutral size (x1) and logged as such
        return self._btc_tr
    def apply_btc_trend(self, sigs):
        bt = self.cfg.get("btc_trend_size")
        if not bt or not sigs: return None
        tr = self.btc_trend()
        for s in sigs:
            if tr is None: m = 1.0
            else: m = float(bt.get("hi", 1.5)) if tr["r"] > float(bt.get("thr", 0.0)) else float(bt.get("lo", 0.5))
            s["risk_mult"] = float(s.get("risk_mult", 1.0)) * m
            s["meta"] = dict(s.get("meta") or {}, btc_ret_7d=(round(tr["r"], 5) if tr else None), btc_mult=m, btc_src=(tr["src"] if tr else None), btc_bar_open=(tr["last_open"] if tr else None))
        return dict(btc_ret_7d=(round(tr["r"], 5) if tr else None), btc_mult=(s["meta"]["btc_mult"] if sigs else None))

    # ---------- AT-28: size by majors' open-interest 24h change (off unless desk.json has "oi_size") ----------
    # "oi_size": {"symbols": [10 majors], "lookback_h": 24, "thr": -0.0002, "hi": 1.5, "lo": 0.5}
    # Feature = log(sum of sumOpenInterestValue of the majors at the latest hourly point / same sum lookback_h hours earlier), the
    # research/overhaul/at19/feat_oi.py "oi_maj_chg24" definition (data.binance.vision metrics). Live source: Binance public
    # futures/data/openInterestHist (1h) via www.binance.com, cached per hour and fetched only when there is a signal
    # (<= len(symbols) calls/hour). Ban file respected (get() raises during a ban). Unknown -> neutral size x1, logged.
    OI_BASE = "https://www.binance.com/futures/data/"
    def oi_change(self, getter=None):
        cfgo = self.cfg.get("oi_size")
        if not cfgo: return None
        g = getter or get; H = 3_600_000; t = now_ms(); hc = (t // H) * H; lb = int(cfgo.get("lookback_h", 24))
        c = getattr(self, "_oi_ch", None)
        if c and c["hc"] == hc: return c
        try:
            if getattr(self, "source", "binance") == "gate" or ban_until() > t: raise BanError("binance unavailable (ban/gate)")
            tot_now = tot_then = 0.0; ts_now = None
            for sym in cfgo["symbols"]:
                rows = g("openInterestHist", _once=1, _base=self.OI_BASE, symbol=sym, period="1h", limit=lb + 3)
                v = {int(r["timestamp"]): float(r["sumOpenInterestValue"]) for r in rows if int(r["timestamp"]) <= t}
                if not v: raise ValueError(f"no OI rows for {sym}")
                tn = max(v) if ts_now is None else ts_now
                if tn not in v or (tn - lb * H) not in v: raise ValueError(f"{sym} missing OI point {iso(tn)} or {iso(tn - lb * H)}")
                ts_now = tn; tot_now += v[tn]; tot_then += v[tn - lb * H]
                time.sleep(0.1)
            if tot_then <= 0: raise ValueError("bad OI sum")
            self._oi_ch = dict(hc=hc, ts=ts_now, chg=math.log(tot_now / tot_then), src="binance", at=iso())
        except Exception as e:
            self.log(f"oi_size error {e}")
            old = getattr(self, "_oi_ch", None)
            if old and t - old["hc"] < 3 * H: return dict(old, stale=True)
            return None
        return self._oi_ch
    def apply_oi_size(self, sigs, getter=None):
        cfgo = self.cfg.get("oi_size")
        if not cfgo or not sigs: return None
        oc = self.oi_change(getter)
        if oc is None: m = 1.0
        else: m = float(cfgo.get("hi", 1.5)) if oc["chg"] >= float(cfgo.get("thr", 0.0)) else float(cfgo.get("lo", 0.5))
        for s in sigs:
            s["risk_mult"] = float(s.get("risk_mult", 1.0)) * m
            s["meta"] = dict(s.get("meta") or {}, oi_maj_chg24=(round(oc["chg"], 5) if oc else None), oi_mult=m, oi_ts=(oc["ts"] if oc else None))
        return dict(oi_maj_chg24=(round(oc["chg"], 5) if oc else None), oi_mult=m, oi_stale=bool(oc and oc.get("stale")))

    # ---------- trading ----------
    # ---------- AT-21: equity-curve risk rules (config-driven; off unless desk.json has "risk_rules"; same definitions as the AT-15 simulator) ----------
    # "risk_rules": {"throttle": [{"dd": 0.30, "mult": 0.5}, ...], "anti_martingale": {"mult": 1.5, "tol": 0.02}}.
    # Drawdown and peak are measured on REALIZED equity (ledger_equity = initial + realized), like the sim: the largest tier whose dd threshold is reached
    # applies (tiers sorted high->low, first hit wins); anti-martingale multiplies size when realized equity is within `tol` of its realized peak.
    def risk_rules_mult(self):
        rr = self.cfg.get("risk_rules")
        if not rr: return 1.0, None
        L = self.L; eq = self.ledger_equity(); pk = max(float(L.get("peak_real", L["initial_equity"])), eq); L["peak_real"] = pk
        dd = 1 - eq / pk if pk > 0 else 0.0; m = 1.0; tier = None
        for t in sorted(rr.get("throttle", []), key=lambda x: -float(x["dd"])):
            if dd >= float(t["dd"]): m *= float(t["mult"]); tier = float(t["dd"]); break
        am = rr.get("anti_martingale"); amm = 1.0
        if am and eq >= pk * (1 - float(am.get("tol", 0.02))): amm = float(am["mult"]); m *= amm
        return m, dict(rr_mult=round(m, 4), rr_dd_real=round(dd, 5), rr_tier=tier, rr_am=amm)

    # ---------- trading ----------
    def open_pos(self, sym, sig, price, reason):
        L = self.L; eq = self.equity(); c = self.cfg
        U = universe_set()
        if U is not None and sym not in U: self.log(f"REJECT entry {sym}: not a TRADING USDT-M perpetual on Binance (universe guard)"); return None
        sl = float(sig["sl_pct"]); d = sig["side"]
        rrm, rri = self.risk_rules_mult()          # AT-21: 1.0 / None unless desk.json has risk_rules
        risk = float(c["risk_pct"]) / 100 * float(sig.get("risk_mult", 1.0)) * rrm   # AT-1: per-signal risk multiplier (desk8 stretch sizing)
        R = real_cfg(c); real_note = ""
        if R:     # pass 43: live-c sizing (cap, margin budget, lot/min-notional, tick) and fills
            cap = float(R["capital_cap_usdt"] or 0); cap_eq = min(eq, cap) if cap > 0 else eq
            notional = min(cap_eq * risk / sl, cap_eq * float(c.get("max_notional_x", 5)))
            lev = max(1, min(int(c.get("max_leverage", 20)), int(R["max_leverage"]), int(0.6 / sl)))
            rules = sym_rules(sym) if R["exchange_rules"] else {}
            if rules is None: self.log(f"SKIP entry {sym}: no Binance exchange rules (live-c would skip)"); return None
            used = sum(p["margin"] for p in L["positions"]); remain = cap_eq * (1 - R["free_margin_pct"] / 100) - used
            try: qty0, notional, lev, real_note = fit_margin(notional, price, lev, int(R["max_leverage"]), remain, rules, R["taker_fee_bps"] / 1e4, R["min_notional_buffer"])
            except ValueError as ex: self.log(f"SKIP entry {sym}: {ex} (live-c would skip)"); return None
            mg = notional / lev
            e = price * (1 + d * R["entry_slip_bps"] / 1e4); qty = qty0; notional = qty * e; fee = notional * R["taker_fee_bps"] / 1e4
            tp = sig.get("tp_pct"); tick = rules.get("tick", 0)
            stop0, take0 = round_tick(e * (1 - d * sl), tick), (round_tick(e * (1 + d * tp), tick) if tp else None)
        else:
            notional = min(eq * risk / sl, eq * float(c.get("max_notional_x", 5)))
            lev = max(1, min(int(c.get("max_leverage", 20)), int(0.6 / sl)))
            mg = notional / lev
            used = sum(p["margin"] for p in L["positions"])
            if used + mg > eq: return None
            e = price * (1 + d * SLIP); qty = notional / e; fee = notional * FEE
            tp = sig.get("tp_pct")
            stop0, take0 = e * (1 - d * sl), ((e * (1 + d * tp)) if tp else None)
        p = dict(id=L["next_id"], symbol=sym, dir=d, side="long" if d == 1 else "short", qty=qty, entry=e, notional=notional, margin=mg, leverage=lev,
                 sl_pct=sl, stop=stop0, take=take0, peak=e,
                 trail_act=sig.get("trail_act_pct"), trail_dist=sig.get("trail_dist_pct"), open_time=now_ms(),
                 max_hold_ms=int(sig.get("hold_mins", 1440) * 60_000), fee_in=fee, funding=0.0, reason=reason, exit_rule=sig.get("exit_rule"),
                 last_1m=(now_ms() // 60_000) * 60_000, next_funding=int(self.prem.get(sym, {}).get("nextFundingTime", 0) or 0),
                 liquidation=e * (1 - d * (1 / lev - 0.005)), meta=(dict(sig.get("meta") or {}, **rri) if rri else sig.get("meta")))
        L["next_id"] += 1; L["positions"].append(p); L["fees"] += fee
        self.log(f"OPEN #{p['id']} {p['side']} {sym} @ {e:.6g} notional {notional:.1f} lev {lev} sl {100*sl:.2f}% tp {('%.2f%%' % (100*tp)) if tp else '-'} risk_mult {sig.get('risk_mult', 1.0):g}" + (f" rr_mult {rri['rr_mult']:g} (dd {100*rri['rr_dd_real']:.1f}%)" if rri else "") + f" | {reason}" + (f" | {real_note}" if real_note else ""))
        self.jlog("trades.jsonl", dict(ev="open", at=iso(), **{k: p.get(k) for k in ("id", "symbol", "side", "entry", "notional", "stop", "take", "reason", "meta")}))
        return p
    def close_pos(self, p, px, why, slip=True):
        L = self.L; d = p["dir"]; R = real_cfg(self.cfg)
        if R:     # pass 43: TP limit = exact target + maker; stops = trigger + measured slip + taker; other market exits = exit slip + taker
            if why == "take_profit": x, fr = px, R["maker_fee_bps"] / 1e4
            elif why in STOP_REASONS: x, fr = px * (1 - d * R["stop_slip_bps"] / 1e4), R["taker_fee_bps"] / 1e4
            else: x, fr = px * (1 - d * R["exit_slip_bps"] / 1e4), R["taker_fee_bps"] / 1e4
        else:
            x, fr = (px * (1 - d * SLIP) if slip else px), FEE
        fee = p["qty"] * x * fr; gross = d * p["qty"] * (x - p["entry"])
        net = gross - p["fee_in"] - fee - p["funding"]
        L["realized"] += gross - fee - p["funding"] - 0  # fee_in was booked at open via realized below
        L["realized"] -= p["fee_in"]; L["fees"] += fee
        t = dict(id=p["id"], symbol=p["symbol"], side=p["side"], qty=p["qty"], entry=p["entry"], exit=x, open_time=p["open_time"], close_time=now_ms(),
                 net_pnl=net, fees=p["fee_in"] + fee, funding=p["funding"], reason=why, entry_reason=p["reason"], notional=p["notional"], leverage=p["leverage"],
                 r_multiple=round(net / (p["notional"] * p["sl_pct"]), 3) if p["sl_pct"] else None, meta=p.get("meta"))
        L["trades"].append(t); L["positions"] = [q for q in L["positions"] if q["id"] != p["id"]]
        if self.cfg.get("loss_cooldown_mins") and net < 0:     # AT-26: per-coin cooldown after a losing trade (opt-in; matches the r8 backtest: blocked while signal bar close <= exit bar close + N min)
            ex15 = -(-t["close_time"] // 900_000) * 900_000
            L.setdefault("cooldown", {})[p["symbol"]] = ex15 + int(float(self.cfg["loss_cooldown_mins"]) * 60_000)
        self.log(f"CLOSE #{p['id']} {p['side']} {p['symbol']} @ {x:.6g} {why} net {net:+.2f}")
        self.jlog("trades.jsonl", dict(ev="close", at=iso(), **t))
        e = self.equity(); L["peak"] = max(L["peak"], e)
        if self.cfg.get("risk_rules"): L["peak_real"] = max(float(L.get("peak_real", L["initial_equity"])), self.ledger_equity())     # AT-21
        L["curve"].append({"t": now_ms(), "equity": round(e, 4)}); L["curve"] = L["curve"][-5000:]
    def markout_non_binance(self):
        """AT-20: close (reason non_binance_markout) any open position whose symbol is not a TRADING USDT-M perp on Binance, at the Binance mark
        if it has one, else the Gate mark, else the last held mark; flagged in state/ledger_notes.jsonl. History is never edited. No list -> no-op."""
        U = universe_set()
        if U is None: return
        for p in list(self.L["positions"]):
            if p["symbol"] in U: continue
            px, src = None, None
            try: px, src = float(get("premiumIndex", _once=1, symbol=p["symbol"])["markPrice"]), "binance_mark"
            except Exception: pass
            if not px:
                try: g = gget(f"tickers?contract={p['symbol'][:-4]}_USDT")[0]; px, src = float(g.get("mark_price") or g["last"]), "gate_mark"
                except Exception: pass
            if not px: px, src = self.L["marks"].get(p["symbol"]) or p["entry"], "last_held_mark"
            self.log(f"WARN {p['symbol']} is not a TRADING USDT-M perp on Binance: marking out at {px:.6g} ({src})")
            n0 = len(self.L["trades"]); self.close_pos(p, px, "non_binance_markout")
            note = dict(at=iso(), symbol=p["symbol"], side=p["side"], entry=p["entry"], exit_mid=px, price_source=src, net_pnl=(self.L["trades"][-1]["net_pnl"] if len(self.L["trades"]) > n0 else None),
                        note="opened on a non-Binance symbol during a Binance ban (Gate fallback); marked out by the universe guard")
            with open(os.path.join(self.d, "state", "ledger_notes.jsonl"), "a") as f: f.write(json.dumps(note) + "\n")
            self.save()
    def manage(self):
        """Every minute: stops/targets/trailing on closed 1m bars (stop first), optional adverse cut, max hold, funding."""
        L = self.L; t = now_ms()
        R = real_cfg(self.cfg); thr = (R["tp_through_bps"] / 1e4) if R else 0.0   # pass 43: TP limit needs a trade-through
        self.markout_non_binance()
        for p in list(L["positions"]):
            lim = min(1000, max(3, (t - p["last_1m"]) // 60_000 + 2))
            try:
                k = feedc.klines_after(p["symbol"], p["last_1m"]) if self.cfg.get("feed", True) and getattr(self, "source", "binance") != "gate" and ban_until() <= t else None   # AT-14
                if k is None: k = get("klines", symbol=p["symbol"], interval="1m", limit=lim)
            except BanError:
                try: k = gate_1m(p["symbol"], lim)
                except Exception as e: self.log(f"manage {p['symbol']} gate fallback error {e}"); continue
            except Exception as e:
                self.log(f"manage {p['symbol']} klines error {e}"); continue
            done = False
            for x in k:
                ot = int(x[0])
                if ot < p["last_1m"] or ot + 60_000 > t: continue
                o, h, l, c = float(x[1]), float(x[2]), float(x[3]), float(x[4]); d = p["dir"]
                if d == 1:
                    if o <= p["stop"]: self.close_pos(p, o, "stop_gap" if p["stop"] < p["entry"] else "trail_stop"); done = True; break
                    if l <= p["stop"]: self.close_pos(p, p["stop"], "stop_loss" if p["stop"] < p["entry"] else "trail_stop"); done = True; break
                    if p["take"] and h >= p["take"] * (1 + thr): self.close_pos(p, p["take"] if R else max(p["take"], o), "take_profit", slip=False); done = True; break
                    p["peak"] = max(p["peak"], h)
                else:
                    if o >= p["stop"]: self.close_pos(p, o, "stop_gap" if p["stop"] > p["entry"] else "trail_stop"); done = True; break
                    if h >= p["stop"]: self.close_pos(p, p["stop"], "stop_loss" if p["stop"] > p["entry"] else "trail_stop"); done = True; break
                    if p["take"] and l <= p["take"] * (1 - thr): self.close_pos(p, p["take"] if R else min(p["take"], o), "take_profit", slip=False); done = True; break
                    p["peak"] = min(p["peak"], l)
                if p.get("trail_act"):
                    if d * (p["peak"] / p["entry"] - 1) >= p["trail_act"]:
                        ns = p["peak"] * (1 - d * p["trail_dist"])
                        if (d == 1 and ns > p["stop"]) or (d == -1 and ns < p["stop"]): p["stop"] = ns
                p["last_1m"] = ot + 60_000
                L["marks"][p["symbol"]] = c
                acm = float(self.cfg.get("adverse_cut_mins", 0) or 0)   # Go roll's adverse cut (pass 48); off unless set in desk.json
                if acm > 0 and p.get("sl_pct") and ot + 60_000 - p["open_time"] >= acm * 60_000 and d * (p["entry"] - c) / p["entry"] >= float(self.cfg.get("adverse_cut_r", 0.5)) * p["sl_pct"]:
                    self.close_pos(p, c, "rule_adverse_cut"); done = True; break
                if ot + 60_000 - p["open_time"] >= p["max_hold_ms"]:
                    self.close_pos(p, c, "max_hold"); done = True; break
            if done: continue
            if not p.get("next_funding") and ban_until() <= t: p["next_funding"] = p["open_time"]   # opened during a ban: catch up from Binance
            if p.get("next_funding") and t >= p["next_funding"]:
                try:
                    fr = get("fundingRate", symbol=p["symbol"], startTime=p["next_funding"] - 60_000, limit=5)
                    paid = 0.0
                    for f in fr:
                        if int(f["fundingTime"]) >= p["open_time"]:
                            paid += p["dir"] * p["qty"] * float(f.get("markPrice") or L["marks"].get(p["symbol"], p["entry"])) * float(f["fundingRate"])
                    p["funding"] += paid; L["funding"] += paid
                    pi = get("premiumIndex", symbol=p["symbol"]); p["next_funding"] = int(pi["nextFundingTime"])
                    L["marks"][p["symbol"]] = float(pi["markPrice"])
                except Exception as e: self.log(f"funding {p['symbol']} error {e}")
        self.risk_checks()
    def risk_checks(self):
        L = self.L; e = self.equity(); L["peak"] = max(L["peak"], e)
        day = dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%d")
        if L["day"] != day: L["day"] = day; L["day_start"] = e; L["halted"] = False
        if e <= L["day_start"] * (1 - float(self.cfg.get("daily_loss_halt_pct", 20)) / 100) and not L["halted"]:
            L["halted"] = True; self.log(f"daily loss halt: equity {e:.2f} day start {L['day_start']:.2f}")
        if not L["killed"] and e <= L["peak"] * (1 - float(self.cfg.get("kill_drawdown_pct", 60)) / 100):
            L["killed"] = True; L["kill_reason"] = f"drawdown kill at {e:.2f} (peak {L['peak']:.2f})"; self.log(L["kill_reason"] + ", flattening")
            for p in list(L["positions"]): self.close_pos(p, L["marks"].get(p["symbol"], p["entry"]), "kill_flatten")
    def score_signals(self, sigs, opened_pos, bar_close, info):
        """AT-21: LOGGING ONLY. Adds the AT-18 cheap-ridge score (pdesk/mlscore.py) to every signal's meta, to the open position's meta (so it lands on the
        trade) and to logs/ml_scores.jsonl. Entries were already made, so it cannot change sizing, filtering or entry timing; any failure => ml_score null."""
        cfg = self.cfg["meta_score"]; t0 = time.time(); budget = float(cfg.get("budget_s", 90))
        try:
            if getattr(self, "_mls", None) is None:
                import mlscore; self._mls = mlscore.Scorer(cfg.get("model", mlscore.DEF_MODEL), cfg.get("scorer", mlscore.DEF_SCORER))
        except Exception as e:
            self.log(f"meta_score unavailable: {type(e).__name__} {e}"); return
        self.save()          # persist the new positions before the (rate-limited) data fetches
        for k, s in enumerate(sigs):
            try:
                if getattr(self, "source", "binance") == "gate" or ban_until() > now_ms(): res = dict(ml_score=None, ml_status="missing:binance_unavailable", ml_model=self._mls.name, ml_feats=None)
                elif time.time() - t0 > budget: res = dict(ml_score=None, ml_status="missing:time_budget", ml_model=self._mls.name, ml_feats=None)
                else: res = self._mls.live(get, s["symbol"], s["side"], s["sl_pct"], s.get("vr", float("nan")), bar_close, self.prem, getattr(self, "last_ticks", None))
            except Exception as e: res = dict(ml_score=None, ml_status=f"error:{type(e).__name__}", ml_model=getattr(self._mls, "name", None), ml_feats=None)
            feats = res.pop("ml_feats", None); tms = res.pop("ml_t_ms", None)
            s["meta"] = dict(s.get("meta") or {}, **res)
            p = opened_pos.get(s["symbol"])
            if p is not None: p["meta"] = dict(p.get("meta") or {}, **res)
            if k < len(info.get("signals", [])): info["signals"][k]["ml_score"] = res.get("ml_score"); info["signals"][k]["ml_status"] = res.get("ml_status")
            self.jlog("ml_scores.jsonl", dict(at=iso(), bar_close=iso(bar_close), symbol=s["symbol"], side=s["side"], opened=p is not None, t_ms=tms, **res, feats=feats))
            self.log(f"ML score {s['symbol']} {res.get('ml_score')} ({res.get('ml_status')})" + (f" tercile-mult {res.get('ml_mult_suggested')} keep {res.get('ml_would_keep')}" if res.get("ml_score") is not None else ""))
    def cycle(self, bar_close):
        L = self.L; t = now_ms(); late = (t - bar_close) / 1000
        info = dict(at=iso(), bar_close=iso(bar_close), late_s=round(late, 1))
        try:
            top, ranked = self.universe()
            prev = getattr(self, "prev_prem", None)
            if prev is None:
                pp = os.path.join(self.d, "state", "prem_prev.json")
                prev = json.load(open(pp)) if os.path.exists(pp) else {}
            if getattr(self, "source", "binance") == "gate" and getattr(self.strategy, "BINANCE_ONLY", False):
                raise BanError("strategy needs Binance data; Binance banned")
            ctx0 = dict(bar_close=bar_close, top=top, prem=self.prem, prev_prem=prev, get=get, cfg=self.cfg["strategy"].get("params", {}), dir=self.d, in_universe=in_universe)
            want = self.strategy.needs(ctx0) if hasattr(self.strategy, "needs") else top
            need = set(want) | {p["symbol"] for p in L["positions"]} | set(self.strategy.EXTRA)
            data = {}
            for s in need:
                try:
                    a = self.klines(s)
                    if len(a) and int(a[-1, 0]) + M15 == bar_close: data[s] = a
                except Exception as e: self.log(f"klines {s} error {e}")
                time.sleep(0.05)
            ctx = dict(ctx0, ranked=ranked, data=data)
            # signal exits first (at bar close price)
            for p in list(L["positions"]):
                if p.get("exit_rule") and p["symbol"] in data:
                    if self.strategy.exit_now(p, data[p["symbol"]], ctx):
                        self.close_pos(p, float(data[p["symbol"]][-1, 4]), "signal_exit")
            sigs = self.strategy.signals(ctx)
            bti = self.apply_btc_trend(sigs)   # AT-19: no-op unless desk.json has btc_trend_size
            info.update(universe=top, signals=[dict(symbol=s["symbol"], side=s["side"], reason=s["reason"], **({"risk_mult": s["risk_mult"]} if "risk_mult" in s else {})) for s in sigs])
            if bti: info.update(btc_trend=bti)
            oii = self.apply_oi_size(sigs)     # AT-28: no-op unless desk.json has oi_size
            if oii: info.update(oi_size=oii); info["signals"] = [dict(symbol=s["symbol"], side=s["side"], reason=s["reason"], **({"risk_mult": s["risk_mult"]} if "risk_mult" in s else {})) for s in sigs]
            opened = []; opened_pos = {}
            killed = L["killed"] or os.path.exists(self.kill_path)
            if late > float(self.cfg.get("stale_secs", 330)): info["skipped"] = "stale"
            elif killed: info["skipped"] = "killed"
            elif L["halted"]: info["skipped"] = "halted"
            else:
                for s in sorted(sigs, key=lambda x: -x.get("rank_key", 0)):
                    if len(L["positions"]) >= int(self.cfg.get("max_positions", 6)): break
                    if any(p["symbol"] == s["symbol"] for p in L["positions"]): continue
                    if self.cfg.get("loss_cooldown_mins") and bar_close <= int(L.get("cooldown", {}).get(s["symbol"], 0)):     # AT-26
                        s["skipped"] = "loss_cooldown"; self.log(f"SKIP {s['symbol']}: loss cooldown until {iso(L['cooldown'][s['symbol']])}"); continue
                    px = L["marks"].get(s["symbol"]) or float(data[s["symbol"]][-1, 4])
                    try:
                        if self.source == "gate": px = float(gget(f"tickers?contract={s['symbol'][:-4]}_USDT")[0]["last"])
                        else: px = (self.cfg.get("feed", True) and feedc.price(s["symbol"])) or float(get("ticker/price", symbol=s["symbol"])["price"])   # AT-14
                    except Exception: pass
                    p = self.open_pos(s["symbol"], s, px, s["reason"])
                    if p: opened.append(s["symbol"]); opened_pos[s["symbol"]] = p
            info["opened"] = opened
            try:
                at = info.get("at") or iso(); recs = []
                sig_map = {s["symbol"]: s for s in sigs if s.get("symbol")}
                opened_set = set(opened)
                cycle_skip = info.get("skipped")
                for s in list(top or []):
                    if s in sig_map:
                        g = sig_map[s]
                        recs.append(dict(at=at, symbol=s, leg="15m rules", result="signal" if s in opened_set else scan_ring.result_of(signal=g, skipped=g.get("skipped") or cycle_skip)))
                    elif cycle_skip:
                        recs.append(dict(at=at, symbol=s, leg="15m rules", result=scan_ring.result_of(skipped=cycle_skip)))
                    elif s not in data:
                        recs.append(dict(at=at, symbol=s, leg="15m rules", result="skipped: no closed bar"))
                    else:
                        recs.append(dict(at=at, symbol=s, leg="15m rules", result="no signal"))
                self.record_coin_scans(recs)
            except Exception:
                pass
            if sigs and self.cfg.get("meta_score") is not None: self.score_signals(sigs, opened_pos, bar_close, info)     # AT-21: logging only, after entries, never changes sizing/filtering
            self.prev_prem = {k: dict(nextFundingTime=v.get("nextFundingTime"), lastFundingRate=v.get("lastFundingRate")) for k, v in self.prem.items()}
            json.dump(self.prev_prem, open(os.path.join(self.d, "state", "prem_prev.json"), "w"))
        except BanError as e:
            info["skipped"] = "binance_ban"; info["error"] = str(e)
        except Exception as e:
            info["error"] = f"{type(e).__name__}: {e}"; self.log("cycle error " + traceback.format_exc()[-600:])
        L["cycles"] += 1; L["last_cycle"] = now_ms(); L["last_bar"] = bar_close
        info.update(equity=round(self.equity(), 2), open=len(L["positions"]), source=getattr(self, "source", None))
        self.jlog("cycles.jsonl", info)
        self.log(f"cycle {info['bar_close']} late {info['late_s']}s universe {len(info.get('universe', []))} signals {len(info.get('signals', []))} opened {info.get('opened')} eq {info['equity']}" + (f" skipped={info['skipped']}" if info.get("skipped") else "") + (f" ERROR {info['error']}" if info.get("error") else ""))

    def record_coin_scans(self, items):
        """Append evaluated coins to the last-20 ring (status.last_scans + state/last_scans.json)."""
        try:
            self._last_scans = scan_ring.append(self.d, items, now_iso=iso())
        except Exception:
            pass
    def last_scans(self):
        try:
            return getattr(self, "_last_scans", None) or scan_ring.load(self.d)
        except Exception:
            return []
    def snapshot(self):
        L = self.L; e = self.equity(); t = now_ms(); tr = L["trades"]; w = sum(1 for x in tr if x["net_pnl"] > 0)
        pos = []
        for p in L["positions"]:
            m = L["marks"].get(p["symbol"], p["entry"]); u = self.upnl(p)
            pos.append(dict(symbol=p["symbol"], side=p["side"], qty=p["qty"], entry=p["entry"], mark=m, mark_source="live", leverage=p["leverage"],
                            margin=p["margin"], notional=p["notional"], stop=p["stop"], take=p["take"], liquidation=p["liquidation"], unrealized_pnl=u,
                            pnl_price_pct=100 * p["dir"] * (m / p["entry"] - 1), roe_pct=100 * u / p["margin"] if p["margin"] else 0, funding=p["funding"],
                            entry_fee=p["fee_in"], open_time=p["open_time"], held_mins=(t - p["open_time"]) / 60000, reason=p["reason"]))
        last = L["last_cycle"] or 0
        V = self.versions(); vs = V["versions"]
        scans = self.last_scans(); last_scan_at = scans[-1]["at"] if scans else None
        snap = dict(generated_at=iso(), desk=self.cfg["name"], title=self.cfg.get("title"), engine="pdesk", paper_only=True, read_only=True, ops_dir=self.d,
            strategy=dict(kind=self.cfg["strategy"]["kind"], summary=self.cfg.get("summary"), params=self.cfg["strategy"].get("params")),
            account=dict(equity=e, ledger_equity=self.ledger_equity(), cash=self.ledger_equity() - sum(p["margin"] for p in L["positions"]),
                         initial_equity=L["initial_equity"], realized_pnl=L["realized"], unrealized_pnl=sum(self.upnl(p) for p in L["positions"]),
                         net_pnl=e - L["initial_equity"], net_pnl_pct=100 * (e / L["initial_equity"] - 1), fees_paid=L["fees"], funding_paid=L["funding"],
                         day_start_equity=L["day_start"], day_pnl=e - L["day_start"], day_pnl_pct=100 * (e / L["day_start"] - 1) if L["day_start"] else 0,
                         peak_equity=L["peak"], drawdown_pct=100 * (1 - e / L["peak"]) if L["peak"] else 0, margin_used=sum(p["margin"] for p in L["positions"]),
                         open_positions=len(L["positions"]), closed_trades=len(tr), wins=w, losses=len(tr) - w,
                         win_rate_pct=100 * w / len(tr) if tr else 0, liquidations=0, target_equity=2 * L["initial_equity"],
                         progress_to_target_pct=100 * (e - L["initial_equity"]) / L["initial_equity"]),
            status=dict(ledger="ok", ledger_updated_at=iso(), killed=L["killed"] or os.path.exists(self.kill_path), kill_file=os.path.exists(self.kill_path),
                        kill_ledger=L["killed"], kill_reason=L["kill_reason"], halted=L["halted"], last_cycle=iso(last) if last else None,
                        last_cycle_age_sec=(t - last) / 1000 if last else None, cycles=L["cycles"], cycle_minutes=15,
                        desk_stale=bool(last) and (t - last) > 20 * 60_000, started_at=iso(L["started_at"]),
                        last_scans=scans, last_scan_at=last_scan_at),
            positions=pos, trades=tr[-300:], equity_curve=(L["curve"] + [{"t": t, "equity": round(e, 4)}])[-600:],
            version=(dict(vs[-1], equity=round(e, 2), net_pnl=round(e - vs[-1]["start_equity"], 2), net_pnl_pct=round(100 * (e / vs[-1]["start_equity"] - 1), 2)) if vs else None),
            versions=[dict(v, trade_list=self._vtrades(v)) for v in reversed(vs[:-1])])
        tmp = self.snap_path + ".tmp"; json.dump(snap, open(tmp, "w")); os.replace(tmp, self.snap_path)
        return snap
    def _vtrades(self, v):
        try: return json.load(open(os.path.join(self.d, "versions", f"v{v['n']}", "trades.json")))[-200:]
        except Exception: return []
    def serve(self):
        """Read-only snapshot server on 127.0.0.1:<port> (same path the grokdesk-ui servers use, read by cf-worker/pusher.py)."""
        import http.server, threading
        port = int(self.cfg.get("port", 0))
        if not port: return
        snap = self.snap_path
        class H(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                if self.path.split("?")[0] not in ("/api/grokdesk/snapshot", "/snapshot"):
                    self.send_response(404); self.end_headers(); return
                try: body = open(snap, "rb").read()
                except Exception: body = b"{}"
                self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
            def log_message(self, *a): pass
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", port), H)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.log(f"snapshot server on 127.0.0.1:{port}")
    def run(self):
        self.version_auto(); self.snapshot(); self.serve(); self.log(f"start {self.cfg['name']} strategy {self.cfg['strategy']['kind']} (PAPER ONLY)")
        last_manage = 0
        while True:
            try:
                t = now_ms(); bc = (t // M15) * M15
                if (self.L["last_bar"] or 0) < bc and t - bc >= int(self.cfg.get("start_delay_s", 4)) * 1000:
                    self.manage(); self.cycle(bc); self.save(); self.snapshot()
                if t - last_manage >= 60_000 or (t % 60_000) < 2500 and t - last_manage > 30_000:
                    if self.L["positions"]: self.manage()
                    else: self.risk_checks()
                    last_manage = t
                    try:
                        if self.L["positions"] and ban_until() <= now_ms():
                            fd = feedc.tickers() if self.cfg.get("feed", True) else None   # AT-14: marks from the markPrice stream
                            pi = fd[1] if fd else {p["symbol"]: p for p in get("premiumIndex")}
                            for p in self.L["positions"]:
                                if p["symbol"] in pi: self.L["marks"][p["symbol"]] = float(pi[p["symbol"]]["markPrice"])
                        elif self.L["positions"]:
                            for p in self.L["positions"]:
                                try: self.L["marks"][p["symbol"]] = float(gget(f"tickers?contract={p['symbol'][:-4]}_USDT")[0]["mark_price"])
                                except Exception: pass
                    except Exception: pass
                    self.save(); self.snapshot()
            except Exception:
                self.log("loop error " + traceback.format_exc()[-800:])
            time.sleep(2)

def main():
    ap = argparse.ArgumentParser(); ap.add_argument("--dir", required=True); ap.add_argument("cmd", nargs="?", default="run"); ap.add_argument("--note", default="")
    a = ap.parse_args(); D = Desk(a.dir)
    if a.cmd == "run": D.run()
    elif a.cmd == "status":
        s = D.snapshot(); acc = s["account"]; st = s["status"]
        print(json.dumps(dict(desk=s["desk"], strategy=s["strategy"]["kind"], version=(s["version"] or {}).get("n"), equity=round(acc["equity"], 2),
              net_pnl=round(acc["net_pnl"], 2), net_pnl_pct=round(acc["net_pnl_pct"], 2), open_positions=acc["open_positions"], closed_trades=acc["closed_trades"],
              win_rate_pct=round(acc["win_rate_pct"], 1), drawdown_pct=round(acc["drawdown_pct"], 2), killed=st["killed"], halted=st["halted"],
              last_cycle=st["last_cycle"], last_cycle_age_sec=st["last_cycle_age_sec"], cycles=st["cycles"],
              positions=[dict(symbol=p["symbol"], side=p["side"], entry=round(p["entry"], 8), mark=p["mark"], upnl=round(p["unrealized_pnl"], 2)) for p in s["positions"]]), indent=1))
    elif a.cmd == "kill": open(D.kill_path, "w").write(iso()); print("kill file written (no new entries; open positions keep stops)")
    elif a.cmd == "unkill":
        if os.path.exists(D.kill_path): os.remove(D.kill_path)
        D.L["killed"] = False; D.L["kill_reason"] = ""; D.L["peak"] = D.equity(); D.save(); print("unkilled")
    elif a.cmd == "reset": D.reset(a.note or "reset to initial equity"); print("reset; new version opened")
    elif a.cmd == "snapshot": print(json.dumps(D.snapshot())[:2000])
if __name__ == "__main__": main()
