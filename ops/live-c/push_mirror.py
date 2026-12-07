#!/usr/bin/env python3
"""Push the paper fast desk's open book (High Risk + Frequent) to the live-c runner as state/mirror.json.
Since 2026-12-06 17:3x ICT (pass 16) the book also carries the paper desk10 (Cascade Short, AT-13 cascade continuation)
positions, scaled to EXTRA_RISK_SCALE of desk10's share (desk10 risks 3.5%; 3/3.5 -> 3% on the runner) and expressed in
fast-equity terms, because the runner sizes each copy as notional / book equity. Since 2026-12-07 (pass 25) every
position carries src ("fast" | "desk10") so the runner's mirror.btc_long_gate can scale only fast (H+F) longs. If either ledger cannot be read the whole
push is skipped (a partial book would make the runner close live copies).

Runs on the box. Reads the fast desk's SQLite ledger read-only and writes positions + equity over SSH
(desk user, identity file path only; no keys or tokens are sent). The runner copies new source positions
and closes mirrored ones when they leave a fresh book; a stale file (box or SSH down) changes nothing.
"""
import json, os, sqlite3, subprocess, time, datetime

DB = os.environ.get("MIRROR_DB", "/home/box/ahh-ops/grok-desk/fast/state/paper-fast.db")
HOST = os.environ.get("LIVE_C_SSH_HOST", "desk@202.182.127.100")
KEY = os.environ.get("LIVE_C_SSH_KEY", os.path.expanduser("~/.ssh/vultr_desk"))
DEST = os.environ.get("MIRROR_DEST", "/home/desk/grokdesk/state/mirror.json")
POLL = int(os.environ.get("MIRROR_POLL", "15"))
EXTRA = os.environ.get("MIRROR_EXTRA_LEDGER", "/home/box/ahh-ops/grok-desk/desk10/state/ledger.json")  # "" = fast only
EXTRA_SCALE = float(os.environ.get("EXTRA_RISK_SCALE", str(3.0 / 3.5)))


def log(m):
    print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"), m, flush=True)


def book():
    c = sqlite3.connect(f"file:{DB}?mode=ro", uri=True, timeout=5)
    try:
        cash = c.execute("select cash from account where id=1").fetchone()[0]
        pos, eq = [], cash
        for (payload,) in c.execute("select payload from positions"):
            p = json.loads(payload)
            sgn = 1 if p["side"] == "long" else -1
            mark = p.get("mark") or p["entry"]
            eq += p.get("margin", 0) + sgn * p["qty"] * (mark - p["entry"])
            pos.append(dict(symbol=p["symbol"], side=p["side"], entry=p["entry"], stop=p.get("stop", 0), take=p.get("take", 0),
                            open_time=int(p["open_time"]), notional=p["qty"] * p["entry"], src="fast"))
    finally:
        c.close()
    src = "fast"
    if EXTRA:
        with open(EXTRA) as f:
            L = json.load(f)
        eq10 = float(L["initial_equity"]) + float(L["realized"])
        if eq10 <= 0 or eq <= 0:
            raise RuntimeError(f"bad equity fast={eq} extra={eq10}")
        for p in L.get("positions") or []:
            if not p.get("stop"):
                continue
            share = float(p["notional"]) / eq10 * EXTRA_SCALE
            pos.append(dict(symbol=p["symbol"], side=p["side"], entry=p["entry"], stop=p["stop"], take=p.get("take") or 0,
                            open_time=int(p["open_time"]), notional=share * eq, src="desk10"))
        src = "fast+desk10"
    return dict(updated_ms=int(time.time() * 1000), source=src, equity=round(eq, 4), positions=pos)


def push(b):
    body = json.dumps(b).encode()
    r = subprocess.run(["ssh", "-i", KEY, "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "IdentitiesOnly=yes", HOST,
                        f"cat > {DEST}.tmp && mv -f {DEST}.tmp {DEST}"], input=body, capture_output=True, timeout=25)
    if r.returncode != 0:
        raise RuntimeError((r.stderr or r.stdout).decode("utf-8", "replace").strip()[:200])


def main():
    last, fails = None, 0
    while True:
        try:
            b = book()
            push(b)
            sig = sorted((p["symbol"], p["open_time"]) for p in b["positions"])
            if sig != last:
                log(f"pushed {len(sig)} positions eq={b['equity']:.2f}: {[s for s, _ in sig]}")
                last = sig
            fails = 0
        except Exception as e:
            fails += 1
            if fails <= 3 or fails % 20 == 0:
                log(f"push failed ({fails}): {e}")
        time.sleep(POLL)


if __name__ == "__main__":
    main()
