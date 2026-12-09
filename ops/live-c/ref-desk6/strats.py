"""Live signal code for pdesk desks. Each strategy mirrors research/overhaul/r8 (strat8.py / r2.py) on closed 15m bars.
A strategy is a class with EXTRA (extra symbols to fetch), signals(ctx) -> [sig], exit_now(pos, bars, ctx) -> bool.
sig = dict(symbol, side=+1/-1, sl_pct, tp_pct|None, trail_act_pct, trail_dist_pct, hold_mins, reason, rank_key, exit_rule)."""
import json, os
import numpy as np
TRADFI = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "tradfi.json")))

def wilder(x, n):
    a = 1.0 / n; out = np.empty_like(x); m = x[0]
    for i, v in enumerate(x):
        m = v if i == 0 else m + a * (v - m); out[i] = m
    return out
def feats(b):
    """b: array [open_time, o, h, l, c, quote_vol] of closed 15m bars, oldest first."""
    o, h, l, c, q = b[:, 1], b[:, 2], b[:, 3], b[:, 4], b[:, 5]
    pc = np.r_[c[0], c[:-1]]; tr = np.fmax(h - l, np.fmax(abs(h - pc), abs(l - pc))); atr = wilder(tr, 14)
    d = np.diff(c, prepend=c[0]); up = wilder(np.maximum(d, 0), 14); dn = wilder(np.maximum(-d, 0), 14)
    rsi = 100 - 100 / (1 + up / np.maximum(dn, 1e-12))
    vma = np.convolve(q, np.ones(20) / 20, "valid")  # vma[k] = mean q[k..k+19]
    i = len(c) - 1
    vr = q[i] / vma[i - 20] if i - 20 >= 0 and vma[i - 20] > 0 else np.nan   # mean of the 20 bars before the signal bar
    rng = h[i] - l[i]
    return dict(o=o[i], h=h[i], l=l[i], c=c[i], atr=atr[i], atrp=atr[i] / c[i], rsi=rsi[i], rsi_prev=rsi[i - 1], vr=vr,
                lw=(min(o[i], c[i]) - l[i]) / atr[i], uw=(h[i] - max(o[i], c[i])) / atr[i], pos=(c[i] - l[i]) / max(rng, 1e-12),
                n=len(c), c_all=c, atr_all=atr)
def clamp_sl(x, lo=0.005, hi=0.08): return min(max(x, lo), hi)
def ret(c, n): return c[-1] / c[-1 - n] - 1 if len(c) > n and c[-1 - n] > 0 else np.nan

class Base:
    EXTRA = []
    def exit_now(self, p, bars, ctx): return False

class Wick(Base):
    """Volume wick fade (main-desk leg A family). params: w, v, r, side, ksl, rr, hold_mins, min_bars."""
    def signals(self, ctx):
        P = ctx["cfg"]; out = []
        for s in ctx["top"]:
            b = ctx["data"].get(s)
            if b is None or len(b) < P.get("min_bars", 220): continue
            f = feats(b)
            if not (f["vr"] >= P["v"]) or not np.isfinite(f["atr"]): continue
            side = 0
            if P.get("side", "both") in ("both", "long") and f["lw"] >= P["w"] and f["rsi"] <= 50 - P["r"] and f["pos"] >= 0.5: side = 1
            if P.get("side", "both") in ("both", "short") and f["uw"] >= P["w"] and f["rsi"] >= 50 + P["r"] and f["pos"] <= 0.5: side = -1
            if not side: continue
            sl = clamp_sl(P["ksl"] * f["atrp"])
            out.append(dict(symbol=s, side=side, sl_pct=sl, tp_pct=sl * P["rr"] if P.get("rr") else None, hold_mins=P["hold_mins"],
                            reason=f"wick fade: {'lower' if side == 1 else 'upper'} wick {max(f['lw'], f['uw']):.2f} ATR, vol {f['vr']:.1f}x, RSI {f['rsi']:.0f}",
                            rank_key=f["vr"], **({"trail_act_pct": sl * P["ta"], "trail_dist_pct": sl * P["tb"]} if P.get("ta") else {})))
        return out

class PumpFade(Base):
    """Short hot coins up >= p over 24h when a bearish 15m bar closes in its lower third after RSI >= rsi (optional upper wick >= uw ATR)."""
    def signals(self, ctx):
        P = ctx["cfg"]; out = []
        for s in ctx["top"]:
            b = ctx["data"].get(s)
            if b is None or len(b) < P.get("min_bars", 220): continue
            f = feats(b); r96 = ret(f["c_all"], 96)
            if not (r96 >= P["p"]): continue
            if not (f["c"] < f["o"] and f["pos"] <= 0.35 and f["rsi_prev"] >= P["rsi"] and f["uw"] >= P.get("uw", 0)): continue
            sl = clamp_sl(P["ksl"] * f["atrp"])
            out.append(dict(symbol=s, side=-1, sl_pct=sl, tp_pct=sl * P["rr"], hold_mins=P["hold_mins"],
                            reason=f"pump fade: 24h {100*r96:+.0f}%, RSI {f['rsi_prev']:.0f}->{f['rsi']:.0f}, bearish close pos {f['pos']:.2f}",
                            rank_key=r96, vr=float(f["vr"])))     # AT-21: vr is only read by the logging-only ML score
        return out

class VelFade(Base):
    """Cascade fade: 2-bar move of >= k ATR on >= v x volume, fade it. params k, v, ksl, rr, hold_mins."""
    def signals(self, ctx):
        P = ctx["cfg"]; out = []
        for s in ctx["top"]:
            b = ctx["data"].get(s)
            if b is None or len(b) < P.get("min_bars", 220): continue
            f = feats(b)
            if not (f["vr"] >= P["v"]): continue
            mv = (f["c"] - f["c_all"][-3]) / f["atr"]
            side = 1 if mv <= -P["k"] else (-1 if mv >= P["k"] else 0)
            if not side: continue
            sl = clamp_sl(P["ksl"] * f["atrp"])
            out.append(dict(symbol=s, side=side, sl_pct=sl, tp_pct=sl * P["rr"], hold_mins=P["hold_mins"],
                            reason=f"cascade fade: 30m move {mv:+.1f} ATR on {f['vr']:.1f}x volume", rank_key=f["vr"]))
        return out

REGISTRY = {"wick": Wick(), "pump_fade": PumpFade(), "vel_fade": VelFade()}

class FundDip(Base):
    BINANCE_ONLY = True
    """Post-funding-settlement dip (r8 'f_dip'): right after a settlement with |rate| >= x on a hot top-K coin,
    take the side that just stopped paying-attractive: SHORT if the settled rate was negative (longs collected and sell),
    LONG if it was positive. Stop ksl x ATR(15m), exit after hold_mins (backtest n bars), no target unless rr."""
    def needs(self, ctx):
        P = ctx["cfg"]; prev = ctx["prev_prem"]; bc = ctx["bar_close"]; x = P["x"]
        out = []
        for s in ctx["top"]:
            pv = prev.get(s) or {}
            try: nft = int(pv.get("nextFundingTime") or 0); r = float(pv.get("lastFundingRate") or 0)
            except Exception: continue
            if bc - 15 * 60_000 < nft <= bc + 5_000 and abs(r) >= 0.5 * x: out.append(s)
        self._cand = out
        return out
    def signals(self, ctx):
        P = ctx["cfg"]; out = []; bc = ctx["bar_close"]
        for s in getattr(self, "_cand", []):
            b = ctx["data"].get(s)
            if b is None or len(b) < P.get("min_bars", 220): continue
            try:
                fr = ctx["get"]("fundingRate", symbol=s, limit=1)[-1]
                ft, rate = int(fr["fundingTime"]), float(fr["fundingRate"])
            except Exception: continue
            if not (bc - 15 * 60_000 < ft <= bc + 5_000) or abs(rate) < P["x"]: continue
            f = feats(b); side = -1 if rate < 0 else 1
            sl = clamp_sl(P["ksl"] * f["atrp"], 0.005, P.get("slmax", 0.15))
            out.append(dict(symbol=s, side=side, sl_pct=sl, tp_pct=(sl * P["rr"]) if P.get("rr") else None, hold_mins=P["hold_mins"],
                            reason=f"funding dip: settled {100*rate:+.3f}% at {ft}, {'short' if side < 0 else 'long'} for {P['hold_mins']}m", rank_key=abs(rate)))
        return out
REGISTRY["fund_dip"] = FundDip()


class CascadeCont(Base):
    """AT-13 delayed down-cascade CONTINUATION short (research/overhaul/at13/RESULTS.md 'Desk spec'; code: at13/f4.py s_cc, lib8.trades). PAPER ONLY.
    Event at the close of 15m bar i for a coin in the hot top-K (the engine's universe: tradfi/stables excluded, Binance USDT-M only): >= `min_bars` bars,
    (close[i]-close[i-2]) <= -k*ATR14[i] (Wilder) and quote vol[i] >= v * mean(quote vol[i-20..i-1]). At the close of bar i+delay, if close[i+delay] < close[i]:
    SHORT (entry at the engine's fill right after that close ~ the next 15m open), stop ksl*ATR14[i+delay]/close clamped 0.5-8%, target rr R, hold hold_mins.
    The variant delay (`variant_delay`, 2 bars = 30 min) is evaluated and LOGGED ONLY to logs/casc_variant.jsonl (never returned as a signal).
    Pending events survive restarts in state/casc_pending.json; every event/signal is appended to logs/casc_events.jsonl.
    params: k, v, delay, variant_delay, ksl, rr, hold_mins, min_bars."""
    BINANCE_ONLY = True
    M = 900_000
    def _paths(self, ctx):
        d = ctx.get("dir"); return (os.path.join(d, "state", "casc_pending.json"), os.path.join(d, "logs")) if d else (None, None)
    def _load(self, ctx):
        pf, _ = self._paths(ctx)
        if pf is None: return getattr(self, "_mem", {})
        try: return json.load(open(pf))
        except Exception: return {}
    def _save(self, ctx, pend):
        pf, _ = self._paths(ctx)
        if pf is None: self._mem = pend; return
        tmp = pf + ".tmp"; json.dump(pend, open(tmp, "w")); os.replace(tmp, pf)
    def _log(self, ctx, name, obj):
        _, ld = self._paths(ctx)
        if ld is None: return
        try:
            os.makedirs(ld, exist_ok=True)
            with open(os.path.join(ld, name), "a") as f: f.write(json.dumps(obj) + "\n")
        except Exception: pass
    def needs(self, ctx):
        P = ctx["cfg"]; bc = ctx["bar_close"]; D = int(P.get("delay", 6)); V = int(P.get("variant_delay", 2)); pend = self._load(ctx)
        keep = {s: [e for e in evs if bc <= e["t"] + D * self.M] for s, evs in pend.items()}; keep = {s: e for s, e in keep.items() if e}
        if keep != pend: self._save(ctx, keep)
        due = [s for s, evs in keep.items() if any(bc in (e["t"] + D * self.M, e["t"] + V * self.M) for e in evs)]
        self._due = due
        return list(dict.fromkeys(list(ctx["top"]) + due))
    def signals(self, ctx):
        P = ctx["cfg"]; bc = ctx["bar_close"]; D = int(P.get("delay", 6)); V = int(P.get("variant_delay", 2)); out = []
        pend = self._load(ctx); inu = ctx.get("in_universe")
        # 1) pending events whose delay ends at this bar close
        for s, evs in list(pend.items()):
            b = ctx["data"].get(s)
            for e in evs:
                for dl, trade in ((D, True), (V, False)):
                    if bc != e["t"] + dl * self.M: continue
                    if b is None or len(b) < 1: self._log(ctx, "casc_events.jsonl", dict(ev="due_no_data", sym=s, bar_close=bc, event_t=e["t"], delay=dl)); continue
                    c = float(b[-1, 4]); below = c < e["c"]
                    rec = dict(ev="check", sym=s, bar_close=bc, event_t=e["t"], delay=dl, event_close=e["c"], close=c, below=below, trade=trade)
                    self._log(ctx, "casc_events.jsonl" if trade else "casc_variant.jsonl", rec)
                    if not below: continue
                    f = feats(b); sl = clamp_sl(P["ksl"] * f["atrp"])
                    if not trade: continue
                    if inu is not None and not inu(s): continue
                    out.append(dict(symbol=s, side=-1, sl_pct=sl, tp_pct=sl * P["rr"], hold_mins=P["hold_mins"], rank_key=e["vr"],
                                    reason=f"cascade continuation: 30m move {e['mv']:+.1f} ATR on {e['vr']:.1f}x volume {dl*15} min ago, still below ({c:.6g} < {e['c']:.6g})",
                                    meta=dict(leg="casc_cont", event_t=e["t"], event_close=e["c"], ev_mv_atr=round(e["mv"], 3), ev_vr=round(e["vr"], 2), delay_bars=dl)))
        # 2) new events at this bar (coins in the hot top-K at this close)
        for s in ctx["top"]:
            b = ctx["data"].get(s)
            if b is None or len(b) < P.get("min_bars", 220): continue
            f = feats(b)
            if not (f["vr"] >= P["v"]) or not np.isfinite(f["atr"]) or len(b) < 3: continue
            mv = (f["c"] - f["c_all"][-3]) / f["atr"]
            if not (mv <= -P["k"]): continue
            if any(e["t"] == bc for e in pend.get(s, [])): continue
            e = dict(t=bc, c=float(f["c"]), mv=float(mv), vr=float(f["vr"]), atr=float(f["atr"]))
            pend.setdefault(s, []).append(e); self._log(ctx, "casc_events.jsonl", dict(ev="event", sym=s, bar_close=bc, **e))
        self._save(ctx, pend)
        return out
REGISTRY["casc_cont"] = CascadeCont()
