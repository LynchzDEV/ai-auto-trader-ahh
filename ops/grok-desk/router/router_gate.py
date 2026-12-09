#!/usr/bin/env python3
"""PAPER-ONLY enforced signal router for the trial desk livec-router (Dec 9 2026). Plugged into grokdesk's ai_veto hook:
stdin = one signal JSON (server/grokdesk/aiveto.go), stdout = ONE JSON line {"decision":"APPROVE"|"SKIP","reason":...}.
SHARP skip -> SKIP; everything else (sharp take, split, mirror legs with no history, any error) -> APPROVE.
Never used by live-c. No keys read."""
import json, os, sys, time, datetime
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import router_core as rc, router_feed as rf, history_load

def main():
    sig = json.loads(sys.stdin.read())
    side = sig.get("side", "").lower(); leg = rf.leg_of(sig.get("rule_reason"), sig.get("mirror"))
    if not rf.wick_family(leg):
        print(json.dumps({"decision": "APPROVE", "mode": "split", "reason": f"{leg}: no history for this pattern yet -> default take"})); return
    f = rf.from_reason(sig.get("rule_reason"), side) or {}
    sym = sig["symbol"]
    try:
        b = rf.bar5m(sym); atrp = b["atrp"]
    except Exception:
        atrp = None
    ts = datetime.datetime.fromisoformat(sig["ts"].replace("Z", "+00:00"))
    s = dict(side=side, wick=f.get("wick"), vr=f.get("vr"), atrp=atrp, btc7=rf.btc7(), chg24=rf.chg24(sym), hour=ts.hour)
    H, _, _ = history_load.load()
    P = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "params.json")))
    d = rc.decide(H, s, int(ts.timestamp() * 1000), P)
    print(json.dumps({"decision": "SKIP" if d["verdict"] == "SKIP" else "APPROVE", "mode": d["mode"], "match": d["match"], "n": d["n"],
                      "win": d["win"], "avgR": d["avgR"], "features": s, "reason": f"router {d['mode']}: {d['match']}: {d['why']}"}))

if __name__ == "__main__":
    try:
        main()
    except Exception as e:
        print(json.dumps({"decision": "APPROVE", "reason": f"router error -> default take: {type(e).__name__}: {str(e)[:120]}"}))
