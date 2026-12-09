"""Signal router core (shared by the backtest and the live shadow sidecar).
Pattern = a signal's bucketed features; history = past closed setups of the same family (backtest list + paper/real ledgers).
Decision: SHARP when the most specific matching pattern has >= n_min closed samples and a clear verdict
(skip if win rate < win_skip AND avg R <= r_skip; take if avg R >= r_take), otherwise SPLIT (-> AI veto or default take)."""
import bisect, math

DAY = 86400000

def _b(x, edges, labels):
    if x is None or (isinstance(x, float) and math.isnan(x)):
        return "?"
    for e, lab in zip(edges, labels):
        if x < e:
            return lab
    return labels[-1]

def buckets(s):
    """s: dict with side ('long'/'short'), wick (ATR), vr (x avg vol), atrp (5m ATR % of price), btc7 (%), chg24 (%), hour (UTC)."""
    return {
        "side": s.get("side", "?"),
        "wick": _b(s.get("wick"), [2.5, 3, 4, 6], ["2-2.5", "2.5-3", "3-4", "4-6", "6+"]),
        "vol": _b(s.get("vr"), [10, 20, 40], ["5-10x", "10-20x", "20-40x", "40x+"]),
        "atr": _b(s.get("atrp"), [0.8, 1.2, 2.0], ["calm", "normal", "wild", "extreme"]),
        "btc": "?" if s.get("btc7") is None or (isinstance(s.get("btc7"), float) and math.isnan(s["btc7"])) else ("btc up" if s["btc7"] > 0 else "btc down"),
        "move24": _b(s.get("chg24"), [-10, 10, 30], ["dumped", "flat", "pumped", "pumped 30%+"]),
        "hour": _b(s.get("hour"), [4, 8, 12, 16, 20, 24], ["00-04", "04-08", "08-12", "12-16", "16-20", "20-24"]),
    }

# most specific first
LEVELS = {
    "fine": [("side", "wick", "vol", "atr", "btc"), ("side", "wick", "vol", "btc"), ("side", "move24", "btc"), ("side", "wick"), ("side", "btc")],
    "coarse": [("side", "move24", "btc"), ("side", "wick"), ("side", "btc")],
}

def key(bk, lv):
    return "|".join(f"{f}={bk[f]}" for f in lv)

def label(bk, lv):
    return ", ".join(bk[f] for f in lv if f != "side")

class History:
    """records: (t_close_ms, bucket dict, R, source). Lookup only sees records closed before `now`."""
    def __init__(self):
        self.idx = {}  # key -> sorted list of (t_close, R, source)
    def add(self, t_close, bk, R, source="backtest"):
        for lvs in LEVELS.values():
            for lv in lvs:
                L = self.idx.setdefault(key(bk, lv), [])
                bisect.insort(L, (t_close, R, source))
        return self
    def stats(self, bk, lv, now, window_days=None):
        L = self.idx.get(key(bk, lv), [])
        hi = bisect.bisect_left(L, (now, -1e18, ""))
        lo = 0 if not window_days else bisect.bisect_left(L, (now - window_days * DAY, -1e18, ""))
        sel = L[lo:hi]
        n = len(sel)
        if not n:
            return dict(n=0, win=None, avgR=None, live_n=0, live_avgR=None)
        live = [r for _, r, src in sel if src != "backtest"]
        return dict(n=n, win=sum(1 for _, r, _s in sel if r > 0) / n, avgR=sum(r for _, r, _s in sel) / n,
                    live_n=len(live), live_avgR=(sum(live) / len(live)) if live else None)
    def dedupe(self):
        for L in self.idx.values():
            L.sort()

DEFAULT = dict(levels="fine", n_min=20, win_skip=0.35, r_skip=-0.15, r_take=0.15, window_days=None, live_bad_r=-0.3, live_min=3)

def decide(hist, sig, now, p=None):
    """Returns dict(verdict TAKE|SKIP, mode sharp|split, level, match, n, win, avgR, why)."""
    p = {**DEFAULT, **(p or {})}
    bk = buckets(sig)
    best = None
    for lv in LEVELS[p["levels"]]:
        st = hist.stats(bk, lv, now, p["window_days"])
        if st["n"] >= p["n_min"]:
            best = (lv, st)
            break
    if best is None:
        lv = LEVELS[p["levels"]][-1]
        st = hist.stats(bk, lv, now, p["window_days"])
        return dict(verdict="TAKE", mode="split", level=",".join(lv), match=label(bk, lv), buckets=bk, **st,
                    why=f"only {st['n']} similar past setups (need {p['n_min']}) -> default take")
    lv, st = best
    live_bad = st["live_n"] >= p["live_min"] and st["live_avgR"] is not None and st["live_avgR"] <= p["live_bad_r"]
    if st["win"] < p["win_skip"] and st["avgR"] <= p["r_skip"]:
        v, m, why = "SKIP", "sharp", f"history win {st['win']:.0%} avg {st['avgR']:+.2f}R over {st['n']} -> skip"
    elif live_bad and st["avgR"] < p["r_take"]:
        v, m, why = "SKIP", "sharp", f"paper/real {st['live_n']} trades avg {st['live_avgR']:+.2f}R and history only {st['avgR']:+.2f}R -> skip"
    elif st["avgR"] >= p["r_take"] and not live_bad:
        v, m, why = "TAKE", "sharp", f"history win {st['win']:.0%} avg {st['avgR']:+.2f}R over {st['n']} -> take"
    else:
        v, m, why = "TAKE", "split", f"history win {st['win']:.0%} avg {st['avgR']:+.2f}R over {st['n']}: borderline -> default take"
    return dict(verdict=v, mode=m, level=",".join(lv), match=label(bk, lv), buckets=bk, **st, why=why)
