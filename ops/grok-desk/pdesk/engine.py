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

BASE = "https://www.binance.com/fapi/v1/"
FEE, SLIP = 0.0004, 0.0008
M15 = 900_000
STABLE = {"USDCUSDT", "BTCDOMUSDT", "FDUSDUSDT", "USDEUSDT", "TUSDUSDT", "DEFIUSDT"}

def now_ms(): return int(time.time() * 1000)
def iso(ms=None): return dt.datetime.fromtimestamp((ms or now_ms()) / 1000, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")

BAN_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "binance_ban.json")
class BanError(Exception): pass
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
def get(path, **q):
    """Binance public GET. On 418/429 it records the ban/back-off in BAN_FILE and every pdesk desk stops calling
    Binance until then (requests during a ban extend it)."""
    if ban_until() > now_ms(): raise BanError(f"binance banned/backing off until {iso(ban_until())}")
    url = BASE + path + ("?" + urllib.parse.urlencode(q) if q else "")
    for a in range(3):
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
GATE = "https://api.gateio.ws/api/v4/futures/usdt/"
def gget(path):
    with urllib.request.urlopen(urllib.request.Request(GATE + path, headers={"User-Agent": "pdesk-paper/1.0"}), timeout=15) as r:
        return json.loads(r.read())
def gate_1m(sym, limit):
    """Fallback 1m candles from Gate.io USDT futures (only used to manage open paper positions during a Binance ban)."""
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
            if not s.endswith("USDT") or s in excl or last <= 0 or lo <= 0 or qv < 1e7: continue
            self.L["marks"][s] = float(t.get("mark_price") or last)
            sc = 0.5 * (hi - lo) / lo * 100 + 0.3 * abs(ch) + 3 * math.log10(qv / 1e6) if u.get("rank", "hot") == "hot" else qv
            rows.append((sc, s))
        rows.sort(reverse=True)
        return [s for _, s in rows[: int(u.get("top_n", 20))]], [s for _, s in rows]
    def _universe_binance(self):
        self.source = "binance"
        u = self.cfg["universe"]; excl = STABLE | set(u.get("exclude", [])) | set(strats.TRADFI)
        ticks = get("ticker/24hr"); prem = {p["symbol"]: p for p in get("premiumIndex")}
        rows = []
        for t in ticks:
            s = t["symbol"]
            try: last, hi, lo, qv, ch = float(t["lastPrice"]), float(t["highPrice"]), float(t["lowPrice"]), float(t["quoteVolume"]), float(t["priceChangePercent"])
            except Exception: continue
            if not s.endswith("USDT") or s in excl or s not in prem or last <= 0 or lo <= 0 or qv < 1e7: continue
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
            k = get("klines", symbol=sym, interval=interval, limit=limit)
            a = np.array([[float(x[0]), float(x[1]), float(x[2]), float(x[3]), float(x[4]), float(x[7])] for x in k])
        if not len(a): return a
        closed = a[:, 0] + (M15 if interval == "15m" else 60_000) <= now_ms()
        return a[closed]

    # ---------- trading ----------
    def open_pos(self, sym, sig, price, reason):
        L = self.L; eq = self.equity(); c = self.cfg
        sl = float(sig["sl_pct"]); d = sig["side"]
        risk = float(c["risk_pct"]) / 100 * float(sig.get("risk_mult", 1.0))   # AT-1: per-signal risk multiplier (desk8 stretch sizing)
        notional = min(eq * risk / sl, eq * float(c.get("max_notional_x", 5)))
        lev = max(1, min(int(c.get("max_leverage", 20)), int(0.6 / sl)))
        mg = notional / lev
        used = sum(p["margin"] for p in L["positions"])
        if used + mg > eq: return None
        e = price * (1 + d * SLIP); qty = notional / e; fee = notional * FEE
        tp = sig.get("tp_pct")
        p = dict(id=L["next_id"], symbol=sym, dir=d, side="long" if d == 1 else "short", qty=qty, entry=e, notional=notional, margin=mg, leverage=lev,
                 sl_pct=sl, stop=e * (1 - d * sl), take=(e * (1 + d * tp)) if tp else None, peak=e,
                 trail_act=sig.get("trail_act_pct"), trail_dist=sig.get("trail_dist_pct"), open_time=now_ms(),
                 max_hold_ms=int(sig.get("hold_mins", 1440) * 60_000), fee_in=fee, funding=0.0, reason=reason, exit_rule=sig.get("exit_rule"),
                 last_1m=(now_ms() // 60_000) * 60_000, next_funding=int(self.prem.get(sym, {}).get("nextFundingTime", 0) or 0),
                 liquidation=e * (1 - d * (1 / lev - 0.005)), meta=sig.get("meta"))
        L["next_id"] += 1; L["positions"].append(p); L["fees"] += fee
        self.log(f"OPEN #{p['id']} {p['side']} {sym} @ {e:.6g} notional {notional:.1f} lev {lev} sl {100*sl:.2f}% tp {('%.2f%%' % (100*tp)) if tp else '-'} | {reason}")
        self.jlog("trades.jsonl", dict(ev="open", at=iso(), **{k: p.get(k) for k in ("id", "symbol", "side", "entry", "notional", "stop", "take", "reason", "meta")}))
        return p
    def close_pos(self, p, px, why, slip=True):
        L = self.L; d = p["dir"]; x = px * (1 - d * SLIP) if slip else px
        fee = p["qty"] * x * FEE; gross = d * p["qty"] * (x - p["entry"])
        net = gross - p["fee_in"] - fee - p["funding"]
        L["realized"] += gross - fee - p["funding"] - 0  # fee_in was booked at open via realized below
        L["realized"] -= p["fee_in"]; L["fees"] += fee
        t = dict(id=p["id"], symbol=p["symbol"], side=p["side"], qty=p["qty"], entry=p["entry"], exit=x, open_time=p["open_time"], close_time=now_ms(),
                 net_pnl=net, fees=p["fee_in"] + fee, funding=p["funding"], reason=why, entry_reason=p["reason"], notional=p["notional"], leverage=p["leverage"],
                 r_multiple=round(net / (p["notional"] * p["sl_pct"]), 3) if p["sl_pct"] else None, meta=p.get("meta"))
        L["trades"].append(t); L["positions"] = [q for q in L["positions"] if q["id"] != p["id"]]
        self.log(f"CLOSE #{p['id']} {p['side']} {p['symbol']} @ {x:.6g} {why} net {net:+.2f}")
        self.jlog("trades.jsonl", dict(ev="close", at=iso(), **t))
        e = self.equity(); L["peak"] = max(L["peak"], e)
        L["curve"].append({"t": now_ms(), "equity": round(e, 4)}); L["curve"] = L["curve"][-5000:]
    def manage(self):
        """Every minute: stops/targets/trailing on closed 1m bars (stop first), max hold, funding."""
        L = self.L; t = now_ms()
        for p in list(L["positions"]):
            lim = min(1000, max(3, (t - p["last_1m"]) // 60_000 + 2))
            try:
                k = get("klines", symbol=p["symbol"], interval="1m", limit=lim)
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
                    if p["take"] and h >= p["take"]: self.close_pos(p, max(p["take"], o), "take_profit", slip=False); done = True; break
                    p["peak"] = max(p["peak"], h)
                else:
                    if o >= p["stop"]: self.close_pos(p, o, "stop_gap" if p["stop"] > p["entry"] else "trail_stop"); done = True; break
                    if h >= p["stop"]: self.close_pos(p, p["stop"], "stop_loss" if p["stop"] > p["entry"] else "trail_stop"); done = True; break
                    if p["take"] and l <= p["take"]: self.close_pos(p, min(p["take"], o), "take_profit", slip=False); done = True; break
                    p["peak"] = min(p["peak"], l)
                if p.get("trail_act"):
                    if d * (p["peak"] / p["entry"] - 1) >= p["trail_act"]:
                        ns = p["peak"] * (1 - d * p["trail_dist"])
                        if (d == 1 and ns > p["stop"]) or (d == -1 and ns < p["stop"]): p["stop"] = ns
                p["last_1m"] = ot + 60_000
                L["marks"][p["symbol"]] = c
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
            ctx0 = dict(bar_close=bar_close, top=top, prem=self.prem, prev_prem=prev, get=get, cfg=self.cfg["strategy"].get("params", {}))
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
            info.update(universe=top, signals=[dict(symbol=s["symbol"], side=s["side"], reason=s["reason"]) for s in sigs])
            opened = []
            killed = L["killed"] or os.path.exists(self.kill_path)
            if late > float(self.cfg.get("stale_secs", 330)): info["skipped"] = "stale"
            elif killed: info["skipped"] = "killed"
            elif L["halted"]: info["skipped"] = "halted"
            else:
                for s in sorted(sigs, key=lambda x: -x.get("rank_key", 0)):
                    if len(L["positions"]) >= int(self.cfg.get("max_positions", 6)): break
                    if any(p["symbol"] == s["symbol"] for p in L["positions"]): continue
                    px = L["marks"].get(s["symbol"]) or float(data[s["symbol"]][-1, 4])
                    try:
                        if self.source == "gate": px = float(gget(f"tickers?contract={s['symbol'][:-4]}_USDT")[0]["last"])
                        else: px = float(get("ticker/price", symbol=s["symbol"])["price"])
                    except Exception: pass
                    p = self.open_pos(s["symbol"], s, px, s["reason"])
                    if p: opened.append(s["symbol"])
            info["opened"] = opened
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
                        desk_stale=bool(last) and (t - last) > 20 * 60_000, started_at=iso(L["started_at"])),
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
                if (self.L["last_bar"] or 0) < bc and t - bc >= 4000:
                    self.manage(); self.cycle(bc); self.save(); self.snapshot()
                if t - last_manage >= 60_000 or (t % 60_000) < 2500 and t - last_manage > 30_000:
                    if self.L["positions"]: self.manage()
                    else: self.risk_checks()
                    last_manage = t
                    try:
                        if self.L["positions"] and ban_until() <= now_ms():
                            pi = {p["symbol"]: p for p in get("premiumIndex")}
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
