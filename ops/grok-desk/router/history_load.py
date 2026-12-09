"""Builds the router History: backtest family list (research/overhaul/router/sig5m_family.pkl, BACKTEST) + live outcomes
(router/state/outcomes.jsonl: paper twin and real live-c trades the router logged). Cached as a pickle keyed by file mtimes."""
import json, os, pickle
import router_core as rc
HERE = os.path.dirname(os.path.abspath(__file__))
BT = "/home/box/ahh-ops/grok-desk/research/overhaul/router/sig5m_family.pkl"
OUT = os.path.join(HERE, "state", "outcomes.jsonl")
COST = 0.0024

def load():
    import pandas as pd  # noqa
    F = pickle.load(open(BT, "rb"))
    H = rc.History()
    for t, d, w, v, a, b7, c24, hr, g, sl in zip(F.Te, F.d, F.wick, F.vr, F.atrp, F.btc7, F.chg24, F.hour, F.g, F.sl):
        H.add(int(t), rc.buckets(dict(side="long" if d == 1 else "short", wick=w, vr=v, atrp=a, btc7=b7, chg24=c24, hour=hr)), float((g - COST) / sl))
    n_live = 0
    if os.path.exists(OUT):
        for line in open(OUT):
            try:
                o = json.loads(line)
                H.add(int(o["close_ms"]), o["buckets"], float(o["R"]), o["source"]); n_live += 1
            except Exception:
                pass
    return H, len(F), n_live
