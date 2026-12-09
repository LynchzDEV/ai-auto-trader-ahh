#!/usr/bin/env python3
"""Pass 41 reset (Palm, Dec 8 2026 19:23 ICT: "reset every desk", "start with 150"). PAPER ONLY.
Archives every paper desk (config, ledger, state, logs, versions) to grok-desk/archive/reset-<ts>/, then resets each to a fresh
150 USDT ledger with the live-c realism model. Never touches live-c, paper.json, paper-meme.json, freqtrade or polybots."""
import json, os, shutil, sqlite3, subprocess, sys, time, hashlib, datetime as dt, glob
G = "/home/box/ahh-ops/grok-desk"; BIN = "/home/box/ahh/server/bin"; NEWBIN = "/workspace/paper-realism/bin-grokdesk"
TS = dt.datetime.now().strftime("%Y%m%d-%H%M"); ARCH = f"{G}/archive/reset-{TS}"; NOW = int(time.time() * 1000)
SINCE = dt.datetime.now().astimezone().strftime("%Y-%m-%d %H:%M ICT")
REAL = dict(enabled=True, taker_fee_bps=5, maker_fee_bps=2, entry_slip_bps=0, stop_slip_bps=25, exit_slip_bps=5, tp_through_bps=2,
            exchange_rules=True, capital_cap_usdt=150, free_margin_pct=15, max_leverage=10, min_notional_buffer=1.02, since=SINCE)
MIRROR_SOURCES = {"fast", "desk10"}   # live-c copies these books as notional/equity shares: no cap, so real copies keep their size
GO = [("main", G, "keep_alive.sh", "grokdesk", None), ("hf", G+"/hf", "keep_alive.sh", "grokdesk-hf", "versions"),
      ("hf20x", G+"/hf20x", "keep_alive.sh", "grokdesk-hf20x", "versions"), ("fast", G+"/fast", "keep_alive.sh", "grokdesk-fast", "versions"),
      ("w5", G+"/w5", "keep_alive.sh", "grokdesk-w5", "versions"), ("livec-twin", G+"/livec-twin", "keep_alive.sh", "grokdesk-livec-twin", "versions")]
PD = ["desk4", "desk5", "desk6", "desk7", "desk8", "desk9", "desk10"]
def sh(*a, **k): return subprocess.run(list(a), capture_output=True, text=True, timeout=k.get("t", 120))
def log(m): print(dt.datetime.now().strftime("%H:%M:%S"), m, flush=True)
def realism_for(i):
    r = dict(REAL)
    if i in MIRROR_SOURCES: r["capital_cap_usdt"] = 0; r["_cap_note"] = "no capital cap: live-c mirrors this book as notional/equity shares"
    if i == "hf20x": r["max_leverage"] = 20; r["_lev_note"] = "hf20x keeps its 10-20x design (live-c itself is capped at 10x)"
    return r
def cfg_hash(path):
    return hashlib.sha1(json.dumps(json.load(open(path)), sort_keys=True).encode()).hexdigest()[:12]
def mirror_sources_flat():
    c = sqlite3.connect(f"file:{G}/fast/state/paper-fast.db?mode=ro", uri=True); n = c.execute("select count(*) from positions").fetchone()[0]; c.close()
    n10 = len(json.load(open(f"{G}/desk10/state/ledger.json"))["positions"]); return n, n10
def mv(src, dst_dir):
    if os.path.exists(src): os.makedirs(dst_dir, exist_ok=True); shutil.move(src, os.path.join(dst_dir, os.path.basename(src)))
def main():
    n, n10 = mirror_sources_flat()
    if n or n10: sys.exit(f"ABORT: fast has {n} / desk10 has {n10} open positions; live-c mirrors them (would close real copies). Retry later.")
    os.makedirs(ARCH)
    log(f"archive {ARCH}")
    # stop the guardian watch loop so it does not restart a desk half-way (restarted with guardian.sh ensure at the end)
    sh("pkill", "-f", "ops/guardian.py watch")
    # 1) full copy of every desk before touching anything
    for i, d, *_ in GO:
        if i == "main":
            for sub in ("desk.json", "state", "logs", "results", "requests", "decisions"):
                p = f"{G}/{sub}"
                if os.path.isdir(p): shutil.copytree(p, f"{ARCH}/main/{sub}", symlinks=True)
                elif os.path.exists(p): os.makedirs(f"{ARCH}/main", exist_ok=True); shutil.copy2(p, f"{ARCH}/main/")
        elif os.path.exists(d): shutil.copytree(d, f"{ARCH}/{i}", symlinks=True)
    for i in PD: shutil.copytree(f"{G}/{i}", f"{ARCH}/{i}", symlinks=True)
    os.makedirs(f"{ARCH}/cf-worker-state", exist_ok=True)
    for f in glob.glob(f"{G}/cf-worker/state/mtm-desk*.json"): shutil.move(f, f"{ARCH}/cf-worker-state/")
    log("copied all desks")
    out = {}
    # 2) Go desks
    for i, d, ka, b, vdir in GO:
        if os.path.exists(f"{d}/{ka}"): sh(f"{d}/{ka}", "stop", t=90)
        cp = f"{d}/desk.json"; c = json.load(open(cp)); c["initial_equity"] = 150; c["realism"] = realism_for(i)
        json.dump(c, open(cp + ".tmp", "w"), indent=2 if i == "livec-twin" else 2); os.replace(cp + ".tmp", cp)
        gone = f"{ARCH}/{i}/_moved"
        db = os.path.join(d, c["db_path"])
        for f in (db, db + "-wal", db + "-shm", f"{d}/state/state.json", f"{d}/state/ledger_notes.jsonl", f"{d}/logs/trades.jsonl", f"{d}/state/KILL"): mv(f, gone)
        if vdir:
            mv(f"{d}/{vdir}", gone); os.makedirs(f"{d}/{vdir}/v1", exist_ok=True); shutil.copy2(cp, f"{d}/{vdir}/v1/desk.json")
            json.dump({"versions": [dict(n=1, name=(c.get("rules") or {}).get("name", i), config_name=(c.get("rules") or {}).get("name", "?"), config_hash=cfg_hash(cp),
                       started_ms=NOW, start_equity=150.0, ended_ms=None, note=f"pass 43 reset {SINCE}: fresh 150 USDT, live-c realism fills/sizing; old history in archive/reset-{TS}")]},
                      open(f"{d}/{vdir}/versions.json", "w"), indent=1)
        shutil.copy2(NEWBIN, f"{BIN}/{b}.new"); os.replace(f"{BIN}/{b}.new", f"{BIN}/{b}")
        r = sh(f"{d}/{ka}", "start"); out[i] = r.stdout.strip()[-80:]
        log(f"{i}: reset + started ({out[i]})")
    # 3) pdesk desks
    for i in PD:
        d = f"{G}/{i}"; sh(f"{G}/pdesk/keep_alive.sh", d, "stop", t=60); time.sleep(1)
        cp = f"{d}/desk.json"; c = json.load(open(cp)); c["initial_equity"] = 150; c["realism"] = realism_for(i)
        json.dump(c, open(cp + ".tmp", "w"), indent=2); os.replace(cp + ".tmp", cp)
        gone = f"{ARCH}/{i}/_moved"
        for f in (f"{d}/state/ledger.json", f"{d}/state/snapshot.json", f"{d}/state/KILL", f"{d}/logs/trades.jsonl", f"{d}/versions"): mv(f, gone)
        os.makedirs(f"{d}/versions", exist_ok=True)
        r = sh(f"{G}/pdesk/keep_alive.sh", d, "start", t=60); log(f"{i}: reset + started ({r.stdout.strip()[-60:]})")
    r = sh(f"{G}/ops/guardian.sh", "ensure"); log("guardian: " + r.stdout.strip().replace("\n", " | "))
    json.dump(dict(at=SINCE, archive=ARCH, realism=REAL), open(f"{ARCH}/RESET.json", "w"), indent=1)
    print(ARCH)
if __name__ == "__main__": main()
