#!/usr/bin/env python3
"""Desk versions (paper only). Each run of the desk is a numbered version with its name, config,
start/end time, start/end equity and trades. Archived versions stay viewable on the web page.

  version.py status                     show versions
  version.py new --name NAME --reset    stop desk, archive ledger+logs to versions/vN, fresh 1000 USDT ledger, start desk
  version.py new --name NAME            close the current version at the current equity and open a new one
                                        on the same ledger (used for redeploys / config changes)
  version.py auto                       called by keep_alive.sh start: if desk.json changed since the
                                        current version started, open a new version (no reset)
"""
import json, os, sys, time, sqlite3, hashlib, shutil, subprocess, argparse
HF = os.path.dirname(os.path.abspath(__file__)); VD = os.path.join(HF, "versions"); VJ = os.path.join(VD, "versions.json")
CFG = os.path.join(HF, "desk.json"); DB = os.path.join(HF, json.load(open(os.path.join(HF, "desk.json")))["db_path"])
PORT = {"hf": 8089, "fast": 8090, "w5": 8098, "hf20x": 8101}.get(os.path.basename(HF), 8090)
def now_ms(): return int(time.time() * 1000)
def load():
    return json.load(open(VJ)) if os.path.exists(VJ) else {"versions": []}
def save(v):
    tmp = VJ + ".tmp"; json.dump(v, open(tmp, "w"), indent=1); os.replace(tmp, VJ)
def cfg_hash(path=CFG):
    c = json.load(open(path)); return hashlib.sha1(json.dumps(c, sort_keys=True).encode()).hexdigest()[:12]
def cfg_name(path=CFG):
    c = json.load(open(path)); return (c.get("rules") or {}).get("name", "?")
def ledger_trades(db=DB):
    if not os.path.exists(db): return []
    c = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
    return [json.loads(p) for (p,) in c.execute("select payload from trades order by id")]
def live_equity():
    try:
        import urllib.request
        d = json.load(urllib.request.urlopen(f"http://127.0.0.1:{PORT}/api/grokdesk/snapshot", timeout=5))
        return float(d["account"]["equity"])
    except Exception:
        return None
def ledger_equity_realized(db=DB):
    """realized equity (cash + margin of open positions + unrealized is not known offline; use initial+realized)."""
    if not os.path.exists(db): return None
    c = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
    r = c.execute("select initial, realized from account").fetchone()
    return None if r is None else r[0] + r[1]
def stats(trades, start_eq):
    net = sum(t["net_pnl"] for t in trades); w = sum(1 for t in trades if t["net_pnl"] > 0)
    eq = start_eq; peak = eq; mdd = 0.0
    for t in sorted(trades, key=lambda t: t["close_time"]):
        eq += t["net_pnl"]; peak = max(peak, eq); mdd = max(mdd, 1 - eq / peak)
    return dict(trades=len(trades), net_pnl=round(net, 2), win_rate_pct=round(100 * w / len(trades), 1) if trades else None,
                fees=round(sum(t.get("fees", 0) for t in trades), 2), max_drawdown_pct=round(100 * mdd, 2))
def close_version(v, end_ms, end_eq, trades, archive_db=None):
    cur = v["versions"][-1]
    mine = [t for t in trades if cur["started_ms"] <= t["close_time"] < end_ms]
    cur.update(ended_ms=end_ms, end_equity=round(end_eq, 2), **stats(mine, cur["start_equity"]))
    d = os.path.join(VD, f"v{cur['n']}"); os.makedirs(d, exist_ok=True)
    json.dump(mine, open(os.path.join(d, "trades.json"), "w"))
    if archive_db: cur["archive"] = os.path.relpath(archive_db, HF)
def open_version(v, name, start_ms, start_eq, note=""):
    n = (v["versions"][-1]["n"] + 1) if v["versions"] else 1
    d = os.path.join(VD, f"v{n}"); os.makedirs(d, exist_ok=True); shutil.copy(CFG, os.path.join(d, "desk.json"))
    v["versions"].append(dict(n=n, name=name, config_name=cfg_name(), config_hash=cfg_hash(), started_ms=start_ms,
                              start_equity=round(start_eq, 2), ended_ms=None, note=note))
    return n
def ks(*a): subprocess.run([os.path.join(HF, "keep_alive.sh"), *a], check=True, env=dict(os.environ, HF_VERSION_SKIP="1"))
def main():
    ap = argparse.ArgumentParser(); ap.add_argument("cmd"); ap.add_argument("--name"); ap.add_argument("--reset", action="store_true"); ap.add_argument("--note", default="")
    a = ap.parse_args(); v = load()
    if a.cmd == "status":
        for x in v["versions"]: print(json.dumps(x))
        return
    if a.cmd == "auto":
        if not v["versions"] or v["versions"][-1]["config_hash"] == cfg_hash(): return
        a.cmd, a.name, a.reset, a.note = "new", cfg_name(), False, "auto: desk.json changed"
    if a.cmd != "new": sys.exit(__doc__)
    name = a.name or cfg_name(); t = now_ms()
    if a.reset:
        ks("stop")
        n_old = v["versions"][-1]["n"] if v["versions"] else 0
        arch = os.path.join(VD, f"v{n_old}", "ledger") if n_old else os.path.join(VD, "v0", "ledger")
        os.makedirs(arch, exist_ok=True)
        trades = ledger_trades(); eq = ledger_equity_realized() or 1000.0
        for sub in ("state", "results", "requests", "decisions", "logs"):
            p = os.path.join(HF, sub)
            if os.path.exists(p): shutil.move(p, os.path.join(arch, sub))
            os.makedirs(p, exist_ok=True)
        if v["versions"]: close_version(v, t, eq, trades, os.path.join(arch, "state", os.path.basename(DB)))
        n = open_version(v, name, t, 1000.0, a.note or "reset to 1000 USDT, empty history"); save(v)
        ks("start")
    else:
        trades = ledger_trades(); eq = live_equity() or ledger_equity_realized() or 1000.0
        if v["versions"]: close_version(v, t, eq, trades)
        n = open_version(v, name, t, eq, a.note or "redeploy on the same ledger"); save(v)
    print(f"version {n} '{name}' started")
if __name__ == "__main__": main()
