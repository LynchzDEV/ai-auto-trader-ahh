#!/usr/bin/env python3
"""Pass 88 (Dec 13 2026, paper only): trial-wick1h-rr3 = trial-wick1h-h480 with the 1h short wick leg changed to target 3R, hold 24h (stop still 2 ATR).
Picked on Apr-Jul 2026 (in-sample avgR +0.338 vs +0.237 for hold 8h / 2R), out-of-sample Aug-Nov +0.47R PF 2.02 (backtest, NOT live), research/ATTEMPTS.md pass 88.
Appends itself to p73_desks.json so guardian.py and the pusher pick it up, and to cf-worker/desks.json for the dashboard."""
import json, os, copy, shutil
G = "/home/box/ahh-ops/grok-desk"; SRC = "trial-wick1h-h480"; TID = "trial-wick1h-rr3"; PORT = 8123
LABEL = "TRIAL: 1h wick shorts, 3R target, hold 24h (pass 88)"; COLOR = "#65a30d"
c = json.load(open(f"{G}/{SRC}/desk.json"))
lg = c["rules"]["legs"][0]; lg.update(name="C_1h_short_rr3_h1440", rr=3, hold_mins=1440, sl_atr=2,
    _doc="Pass 88: picked in-sample Apr-Jul (+0.338R PF 1.62, 73 trades), OOS Aug-Nov +0.47R PF 2.02 (103 trades), Dec 1-12 -0.03R (5 trades). Backtest, not live.")
c["rules"]["name"] = lg["name"]
c["name"], c["db_path"], c["initial_equity"] = TID, f"state/paper-{TID}.db", 150
c["_doc"] = f"PAPER TRIAL {TID} (pass 88, Dec 13 2026): {LABEL}. 150 USDT paper, hub market data, built by livec-trials/make_trials_p88.py."
d = f"{G}/{TID}"; os.makedirs(d + "/state", exist_ok=True); os.makedirs(d + "/logs", exist_ok=True)
if not os.path.exists(d + "/desk.json"): json.dump(c, open(d + "/desk.json", "w"), indent=2)
shutil.copy(f"{G}/{SRC}/palm-strategy.json", d + "/palm-strategy.json")
open(d + "/keep_alive.sh", "w").write(open(f"{G}/{SRC}/keep_alive.sh").read().replace(SRC, TID)); os.chmod(d + "/keep_alive.sh", 0o755)
open(d + "/status.sh", "w").write(open(f"{G}/{SRC}/status.sh").read().replace(SRC, TID)); os.chmod(d + "/status.sh", 0o755)
p = f"{G}/livec-trials/p73_desks.json"; L = json.load(open(p))
if not any(x["id"] == TID for x in L): L.append(dict(id=TID, port=PORT, label=LABEL, color=COLOR)); json.dump(L, open(p, "w"), indent=1)
p = f"{G}/cf-worker/desks.json"; D = json.load(open(p))
arr = D["desks"] if isinstance(D, dict) else D
if not any(x.get("id") == TID for x in arr):
    i = next(k for k, x in enumerate(arr) if x.get("id") == SRC)
    arr.insert(i + 1, dict(id=TID, label=LABEL, config=f"{TID}/desk.json", port=PORT, versions=None, color=COLOR,
        last_changed="Started Dec 13 ICT (pass 88): paper trial, 150 USDT"))
    json.dump(D, open(p, "w"), indent=2)
print("ok", TID)
