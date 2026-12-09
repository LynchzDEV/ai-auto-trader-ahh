#!/usr/bin/env python3
"""Rebuild livec-router/desk.json from livec-twin/desk.json so the trial stays identical to the twin except: name, db_path,
mirror.file (reads the twin's mirror book) and the ai_veto hook pointed at router/router_gate.py (the signal filter, ENFORCED on paper).
Run after any livec-twin config change, then ./keep_alive.sh restart (ledger persists). PAPER ONLY."""
import json, os
H = os.path.dirname(os.path.abspath(__file__)); TW = os.path.join(H, "..", "livec-twin", "desk.json"); ME = os.path.join(H, "desk.json")
tw = json.load(open(TW)); old = json.load(open(ME)) if os.path.exists(ME) else None
new = json.loads(json.dumps(tw))
new["name"], new["db_path"] = "livec-router", "state/paper-livec-router.db"
new["mirror"]["file"] = "/home/box/ahh-ops/grok-desk/livec-twin/state/mirror.json"
new["ai_veto"] = {"enabled": True, "cmd": ["python3", "/home/box/ahh-ops/grok-desk/router/router_gate.py"], "timeout_secs": 40, "log": "state/router_gate.jsonl",
    "_doc": "PAPER TRIAL (Dec 9 2026): the signal router filter ENFORCED. Each new entry goes to router/router_gate.py: SHARP skip (>=30 similar past setups in the last 60d, win < 30% and avg <= -0.15R) -> SKIP; everything else, mirror legs and any error -> APPROVE. Thresholds IS-picked (research/overhaul/router/bt_router.py, BACKTEST only, not live). Uses grokdesk's ai_veto hook (server/grokdesk/aiveto.go; never active on a live runner)."}
new["_doc"] = "PAPER TRIAL livec-router: livec-twin + ONE change: signal router filter enforced (see ai_veto._doc). " + tw.get("_doc", "")
if json.dumps(old, sort_keys=True) != json.dumps(new, sort_keys=True):
    json.dump(new, open(ME + ".tmp", "w"), indent=2); os.replace(ME + ".tmp", ME); print("desk.json written (restart needed)")
else:
    print("desk.json already identical to livec-twin + router filter")
