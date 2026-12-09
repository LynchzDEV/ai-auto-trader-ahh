#!/usr/bin/env python3
"""pdesk minute-cadence engine (PAPER ONLY, no keys, no orders). Same Desk class as engine.py (ledger, stops, funding, snapshot,
versions, kill file) but the entry scan runs EVERY MINUTE on rolling bars built from 1m klines, and the hot ranking is refreshed
every `rerank_mins` (config) instead of only at 15m closes.
desk.json: "engine": "roll", "roll": {"bar_mins": 15, "rerank_mins": 5, "scan_top_n": 20, "min_bars": 120, "max_late_s": 25}.
Rate use (Binance): K one-minute kline calls (limit 3, weight 1) per minute + 1 ticker/premium call per re-rank + 1 call per open position per minute.
During a Binance ban (shared pdesk/binance_ban.json) everything comes from Gate.io; on a source change the 1m history is rebuilt (volume units differ)."""
import sys, os, time, json, traceback
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import engine as E
import strats
from engine import now_ms, iso, get, gget, BanError, ban_until
import feedc   # AT-14: local websocket cache; REST stays the fallback

def bars_from_1m(a, n):
    """a: [t,o,h,l,c,qv] closed 1m rows (oldest first). Returns n-minute rolling bars ending at the last row, as [open_t,o,h,l,c,qv]; only the
    gap-free suffix is used. Bar edges are aligned to the LAST minute (this is what the backtest's phase-offset bars do)."""
    if len(a) < n: return a[:0]
    gap = np.nonzero(np.diff(a[:, 0]) != 60_000)[0]
    if len(gap): a = a[gap[-1] + 1:]
    m = (len(a) // n) * n
    if m < n: return a[:0]
    a = a[len(a) - m:].reshape(-1, n, 6)
    return np.column_stack([a[:, 0, 0], a[:, 0, 1], a[:, :, 2].max(1), a[:, :, 3].min(1), a[:, -1, 4], a[:, :, 5].sum(1)])

_DVOL = {"t": 0, "chg": None, "v": None}
def dvol_chg24():
    """BTC DVOL (Deribit public index, hourly) and its 24h change; refreshed at most once per hour. Logging only (AT-12 finding 2)."""
    t = now_ms()
    if t - _DVOL["t"] < 3_600_000: return _DVOL["v"], _DVOL["chg"]
    _DVOL["t"] = t
    try:
        import urllib.request
        u = f"https://www.deribit.com/api/v2/public/get_volatility_index_data?currency=BTC&resolution=3600&start_timestamp={t - 26 * 3_600_000}&end_timestamp={t}"
        d = json.loads(urllib.request.urlopen(urllib.request.Request(u, headers={"User-Agent": "pdesk-paper/1.0"}), timeout=10).read())["result"]["data"]
        d.sort(key=lambda r: r[0]); last = d[-1]; old = min(d, key=lambda r: abs(r[0] - (last[0] - 86_400_000)))
        _DVOL["v"] = float(last[4]); _DVOL["chg"] = float(last[4]) - float(old[4])
    except Exception: pass
    return _DVOL["v"], _DVOL["chg"]
def stretch_of(h, side):
    """AT-12 stretch = -side x (close / close 1440 min earlier - 1), from the desk's 1m history (None if that minute is missing)."""
    try:
        t0 = h[-1, 0] - 1440 * 60_000; k = np.searchsorted(h[:, 0], t0)
        if k < len(h) and h[k, 0] == t0 and h[k, 4] > 0: return float(-side * (h[-1, 4] / h[k, 4] - 1))
    except Exception: pass
    return None

class RollDesk(E.Desk):
    prem = {}
    n_fill = 0
    import threading as _th; fill_lock = _th.Lock()
    source = "binance"
    def fetch1m(self, sym, limit, end=None):
        t = now_ms()
        if self.src == "gate" or ban_until() > t:
            self.src = "gate"
            if not E.in_universe(sym): raise ValueError(f"{sym} is not a TRADING USDT-M perpetual on Binance (universe guard)")
            q = f"candlesticks?contract={sym[:-4]}_USDT&interval=1m&limit={min(limit, 2000)}" + (f"&to={end // 1000}" if end else "")
            k = gget(q); a = np.array([[int(x["t"]) * 1000, float(x["o"]), float(x["h"]), float(x["l"]), float(x["c"]), float(x.get("sum") or 0)] for x in k])
        else:
            q = dict(symbol=sym, interval="1m", limit=min(limit, 1500));
            if end: q["endTime"] = end
            k = get("klines", **q); a = np.array([[float(x[0]), float(x[1]), float(x[2]), float(x[3]), float(x[4]), float(x[7])] for x in k])
        if not len(a): return a
        return a[a[:, 0] + 60_000 <= now_ms()]
    def update_hist(self, sym, need):
        h = self.h1.get(sym); last_closed = (now_ms() // 60_000) * 60_000 - 60_000
        if h is None or len(h) == 0 or h[-1, 0] < last_closed - 20 * 60_000:      # new symbol or big gap: (re)load
            a = self.fetch1m(sym, 1500)
            for _ in range(6):
                if not len(a) or len(a) >= need + 200: break
                b = self.fetch1m(sym, 1500, end=int(a[0, 0]) - 1)
                if not len(b): break
                a = np.vstack([b, a])
            self.h1[sym] = a; return
        if h[-1, 0] >= last_closed: return
        if self.src != "gate" and self.cfg.get("feed", True) and ban_until() <= now_ms():          # AT-14: new closed minutes from the websocket cache
            rows = feedc.klines_after(sym, int(h[-1, 0]) + 60_000)
            a = None if rows is None else np.array(rows, dtype=float).reshape(-1, 6)
            if a is not None: a = a[a[:, 0] > h[-1, 0]]
            if a is not None and (not len(a) or int(a[0, 0]) == int(h[-1, 0]) + 60_000):
                if len(a):
                    h = np.vstack([h, a])[-(need + 200):]; self.h1[sym] = h            # AT-33: keep contiguous feed rows even if the newest close is late
                    if int(a[-1, 0]) >= last_closed: self.n_feed += 1; return
                # Feed run reaches our last bar but the newest close is late: do not REST-fetch it. Three desks hitting REST for
                # the same late coins at the same second is what wrote the 418 at 01:16 ICT. The second pass in minute() waits for it.
                if feedc.healthy(): return
            elif feedc.healthy():
                # AT-33: the feed cannot reach back to our last bar (its run restarted after a reconnect / missed close). Before AT-33
                # this skipped the coin every minute until the history was 20 min stale and then reloaded ~6,000 bars (5 calls,
                # weight 10 each). Instead fetch only the missing minutes now: one small call (weight 1), capped per desk-minute.
                with self.fill_lock:
                    if self.n_fill >= int(self.cfg["roll"].get("max_fill_per_min", 8)): return
                    self.n_fill += 1
        self.n_rest += 1
        a = self.fetch1m(sym, min(1500, int((last_closed - h[-1, 0]) // 60_000) + 2))
        if len(a):
            a = a[a[:, 0] > h[-1, 0]]
            h = np.vstack([h, a]) if len(a) else h
        self.h1[sym] = h[-(need + 200):]
    def live_price(self, sym):
        """Current price at the moment of entry (not the minute-open the backtest assumes), so latency costs show up in the paper results."""
        last = float(self.h1[sym][-1, 4])
        try:
            if self.src == "gate" or ban_until() > now_ms():
                if not E.in_universe(sym): return last
                return float(gget(f"tickers?contract={sym[:-4]}_USDT")[0]["last"])
            px = feedc.price(sym) if self.cfg.get("feed", True) else None      # AT-14: last trade from the kline stream (<= 3 s old)
            if px: self.px_src = "feed"; return px
            self.px_src = "rest"; return float(get("ticker/price", symbol=sym)["price"])
        except Exception: return last
    def minute(self, m):
        R = self.cfg["roll"]; L = self.L; info = dict(at=iso(), minute=iso(m)); t0 = now_ms()
        self.n_feed = self.n_rest = self.n_fill = 0; rest0 = E.REST_N[0]; info["start_s"] = round((t0 - m) / 1000, 2)
        try:
            self.manage()
            if (m - self.last_rank) >= int(R.get("rerank_mins", 5)) * 60_000 or not self.top:
                prev = self.src; self.top, self.ranked = self.universe(); self.last_rank = m
                self.src = getattr(self, "source", "binance")
                if prev != self.src: self.log(f"data source {prev} -> {self.src}: rebuilding 1m history"); self.h1 = {}
            scan = self.top[: int(R.get("scan_top_n", 20))]
            legs = R.get("legs") or [dict(name="main", bar_mins=int(R.get("bar_mins", 15)), min_bars=int(R.get("min_bars", 120)), params=self.cfg["strategy"].get("params", {}))]
            need = max(int(l["min_bars"]) * int(l["bar_mins"]) for l in legs)
            data = {}
            syms = list(dict.fromkeys(scan + [p["symbol"] for p in L["positions"]]))
            from concurrent.futures import ThreadPoolExecutor
            with ThreadPoolExecutor(int(R.get("threads", 6))) as ex:
                futs = {s: ex.submit(self.update_hist, s, need) for s in syms}
            def collect(ss, first=True):
                out = []
                for s in ss:
                    try:
                        if first: futs[s].result()
                        h = self.h1.get(s)
                        if h is None or not len(h) or int(h[-1, 0]) + 60_000 != m: continue     # need the minute that just closed
                        L["marks"][s] = float(h[-1, 4]); out.append(s)
                    except BanError: raise
                    except Exception as e: self.log(f"hist {s} error {type(e).__name__}: {str(e)[:80]}")
                return out
            def scan_sigs(fresh):
                sigs = []; scanned = set()
                for lg in legs:
                    bm, minb = int(lg["bar_mins"]), int(lg["min_bars"]); data = {}
                    if lg.get("aligned") and m % (bm * 60_000) != 0: continue      # AT-1: judge this leg only at its aligned bar close
                    lscan = scan[: int(lg["top_n"])] if lg.get("top_n") else scan     # AT-1: per-leg top-N
                    for s in fresh:
                        if s not in lscan: continue
                        b = bars_from_1m(self.h1[s], bm)
                        if len(b) >= minb: data[s] = b
                    scanned |= set(data)
                    ctx = dict(top=[s for s in lscan if s in data], data=data, cfg=dict(lg["params"], min_bars=minb), ranked=self.ranked)
                    for g in self.strategy.signals(ctx):
                        st = stretch_of(self.h1[g["symbol"]], g["side"]); dv, dvc = dvol_chg24()
                        g["meta"] = dict(leg=lg["name"], stretch=None if st is None else round(st, 4), dvol=dv, dvol_chg24=None if dvc is None else round(dvc, 2))
                        ss = lg.get("stretch_size")      # AT-1/AT-12: risk multiplier by stretch, e.g. {"thr": 0.186, "hi": 1.5, "lo": 0.5}
                        if ss:
                            g["risk_mult"] = float(ss["hi"]) if (st is not None and st >= float(ss["thr"])) else float(ss["lo"]); g["meta"]["risk_mult"] = g["risk_mult"]
                        g["reason"] = f"{lg['name']}: " + g["reason"] + (f", stretch {100*st:+.1f}%" if st is not None else "") + (f", x{g['risk_mult']} risk" if ss else ""); sigs.append(g)
                return sigs, scanned
            def enter(sigs, sig_s, opened):
                late = (now_ms() - m) / 1000
                killed = L["killed"] or os.path.exists(self.kill_path)
                if late > float(R.get("max_late_s", 25)): return "late"
                if killed: return "killed"
                if L["halted"]: return "halted"
                if self.src == "gate" and not R.get("entries_on_gate", False): return "gate_source_no_entries"   # volume ratios are calibrated on Binance data
                for s in sorted(sigs, key=lambda x: -x.get("rank_key", 0)):
                    if len(L["positions"]) >= int(self.cfg.get("max_positions", 6)): break
                    if any(p["symbol"] == s["symbol"] for p in L["positions"]): continue
                    s["meta"] = dict(s.get("meta") or {}, signal_s=sig_s)
                    px = self.live_price(s["symbol"]); s["meta"]["fill_s"] = round((now_ms() - m) / 1000, 2); s["meta"]["px_src"] = getattr(self, "px_src", None)   # AT-14: bar close -> paper fill
                    p = self.open_pos(s["symbol"], s, px, s["reason"])
                    if p: opened.append(s["symbol"])
                return None
            fresh = collect(syms)
            sigs, scanned = scan_sigs(fresh)
            info.update(universe=len(scan), signals=[dict(symbol=s["symbol"], side=s["side"], reason=s["reason"]) for s in sigs])
            sig_s = round((now_ms() - m) / 1000, 2); info["signal_s"] = sig_s      # AT-14: bar close -> signals computed
            opened = []
            sk = enter(sigs, sig_s, opened)
            # AT-33: second pass for scan coins whose websocket close was late (pass 1 only waits <= 1 s). Wait for them on the
            # feed (no REST), then judge them at the same minute. Before AT-33 ~20% of coin-minutes were never judged.
            late_syms = [s for s in scan if s not in fresh]
            lw = float(R.get("late_wait_s", 6))
            if late_syms and lw > 0 and self.src != "gate" and self.cfg.get("feed", True) and ban_until() <= now_ms() and feedc.healthy():
                try: feedc.wait_minute(late_syms, m, lw)
                except Exception: pass
                for s in late_syms:
                    try: self.update_hist(s, need)
                    except BanError: raise
                    except Exception as e: self.log(f"hist2 {s} error {type(e).__name__}: {str(e)[:80]}")
                fresh2 = collect(late_syms, False)
                info["late_n"] = len(late_syms); info["late_ok"] = len(fresh2)
                if fresh2:
                    sigs2, scanned2 = scan_sigs(fresh2); scanned |= scanned2
                    if sigs2:
                        info["signals"] += [dict(symbol=s["symbol"], side=s["side"], reason=s["reason"], pass2=True) for s in sigs2]
                        sk2 = enter(sigs2, round((now_ms() - m) / 1000, 2), opened); sk = sk or sk2
            info["scanned"] = len(scanned); info["missed"] = len([s for s in scan if s not in fresh]) - info.get("late_ok", 0)
            if sk: info["skipped"] = sk
            info["opened"] = opened
        except BanError as e: info["skipped"] = "binance_ban"; info["error"] = str(e)
        except Exception as e: info["error"] = f"{type(e).__name__}: {e}"; self.log("minute error " + traceback.format_exc()[-600:])
        L["cycles"] += 1; L["last_cycle"] = now_ms(); L["last_bar"] = m
        info.update(equity=round(self.equity(), 2), open=len(L["positions"]), source=self.src, took_s=round((now_ms() - t0) / 1000, 1),
                    feed_n=self.n_feed, rest_hist_n=self.n_rest, fill_n=self.n_fill, rest_calls=E.REST_N[0] - rest0, uni_src=getattr(self, "uni_src", None), feed_err=feedc.STATS.pop("err", None))
        if info.get("signals") or info.get("error") or L["cycles"] % 15 == 0: self.jlog("cycles.jsonl", info)     # full detail only when something happens
        else: self.jlog("cycles.jsonl", dict(at=info["at"], minute=info["minute"], scanned=info.get("scanned"), signals=[], equity=info["equity"], open=info["open"], source=self.src, took_s=info["took_s"],
                                             start_s=info.get("start_s"), signal_s=info.get("signal_s"), feed_n=info["feed_n"], rest_calls=info["rest_calls"], skipped=info.get("skipped"),
                                             missed=info.get("missed"), late_ok=info.get("late_ok"), fill_n=info.get("fill_n")))
        if info.get("signals") or info.get("error"): self.log(f"minute {info['minute']} scanned {info.get('scanned')} signals {len(info.get('signals', []))} opened {info.get('opened')} eq {info['equity']}" + (f" skipped={info['skipped']}" if info.get("skipped") else "") + (f" ERROR {info['error']}" if info.get("error") else ""))
    def run(self):
        self.version_auto(); self.snapshot(); self.serve(); self.log(f"start {self.cfg['name']} strategy {self.cfg['strategy']['kind']} MINUTE-CADENCE (PAPER ONLY)")
        self.h1 = {}; self.top = []; self.ranked = []; self.last_rank = 0; self.src = "binance"; last = (now_ms() // 60_000) * 60_000   # do not scan the minute we started in half-way
        while True:
            try:
                t = now_ms(); m = (t // 60_000) * 60_000
                if m > last and t - m >= 3000:
                    self.minute(m); last = m; self.save(); self.snapshot()
                elif m > last and t - m >= 150 and self.cfg.get("feed", True) and self.src != "gate" and ban_until() <= t:
                    # AT-14: wake on the websocket bar close instead of a fixed 3 s; wait <= 1 s for the scan coins' closed bar
                    syms = list(dict.fromkeys(self.top[: int(self.cfg["roll"].get("scan_top_n", 20))] + [p["symbol"] for p in self.L["positions"]]))
                    try: w = feedc.wait_minute(syms, m, 1.0) if syms else None     # median close ~0.3 s; symbols still missing are skipped this minute (no REST while the feed is up)
                    except Exception: w = None
                    if w is not None:
                        self.minute(m); last = m; self.save(); self.snapshot()
            except Exception: self.log("loop error " + traceback.format_exc()[-800:])
            t = now_ms(); m = (t // 60_000) * 60_000
            time.sleep(0.1 if (m > last and t - m < 3000) or (60_000 - (t - m)) < 1100 else 1)

if __name__ == "__main__":
    import argparse
    p = argparse.ArgumentParser(); p.add_argument("--dir", required=True); p.add_argument("cmd", nargs="?", default="run"); p.add_argument("--note", default="")
    a = p.parse_args()
    if a.cmd == "run": RollDesk(a.dir).run()
    else: E.main()
