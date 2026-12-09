#!/usr/bin/env python3
"""PAPER live-c twin: writes the same mirror book push_mirror.py sends to the real runner (paper fast + desk10 open
positions, same scaling) to livec-twin/state/mirror.json every 15 s, locally. No SSH, no keys, read-only on the ledgers."""
import json, os, sys, time, datetime
sys.path.insert(0, "/home/box/ahh-ops/grok-desk/live-c")
import push_mirror as PM          # module import only defines functions/constants; its push loop runs only as __main__
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "state", "mirror.json")
def main():
    last = None
    while True:
        try:
            b = PM.book(); tmp = OUT + ".tmp"
            with open(tmp, "w") as f: json.dump(b, f)
            os.replace(tmp, OUT)
            sig = sorted((p["symbol"], p["open_time"]) for p in b["positions"])
            if sig != last:
                print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"), f"book {len(sig)} positions eq={b['equity']:.2f}: {[s for s, _ in sig]}", flush=True); last = sig
        except Exception as e:
            print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"), "book failed:", e, flush=True)
        time.sleep(15)
if __name__ == "__main__": main()
