#!/usr/bin/env python3
"""Guardian for the PAPER desks (no keys, no orders, no live path).
  guardian.py ensure   start every missing supervisor + the watch loop (idempotent; safe to run from cron/boot/routines)
  guardian.py watch    loop: every 60 s ensure + health.json + stuck-cycle restarts; every 30 min ledger backups
  guardian.py health   print health.json after refreshing it
  guardian.py backup   take a backup now
Health file: ops/health.json (read it from the update routine). Alerts: ops/alerts.log. Backups: ops/backups/<desk>/<ts>/
Rules: a desk whose last cycle is older than STUCK_S is killed so its supervisor respawns it (max once per 30 min per desk).
Binance bans are never poked: only the shared pdesk/binance_ban.json is read here."""
import json, os, sys, time, glob, shutil, sqlite3, subprocess, urllib.request, fcntl, datetime as dt
OPS = "/home/box/ahh-ops/grok-desk"; G = OPS + "/ops"; HEALTH = G + "/health.json"; ALERTS = G + "/alerts.log"
BAN = OPS + "/pdesk/binance_ban.json"
# id, dir, port, kind, supervisor-pattern, process-pattern, cycle seconds, stuck seconds
DESKS = [
 dict(id="main", dir=OPS,           port=8088, kind="go",    sup="grok-desk/keep_alive.sh supervise",      proc="bin/grokdesk run --config "+OPS+"/desk.json",            cyc=300, stuck=900,  start=[OPS+"/keep_alive.sh","start"], db="state/paper-grok.db"),
 dict(id="hf",   dir=OPS+"/hf",     port=8089, kind="go",    sup="grok-desk/hf/keep_alive.sh supervise",   proc="bin/grokdesk-hf run --config "+OPS+"/hf/desk.json",     cyc=300, stuck=900,  start=[OPS+"/hf/keep_alive.sh","start"], db="state/paper-hf.db"),
 dict(id="fast", dir=OPS+"/fast",   port=8090, kind="go",    sup="grok-desk/fast/keep_alive.sh supervise", proc="bin/grokdesk-fast run --config "+OPS+"/fast/desk.json", cyc=300, stuck=900,  start=[OPS+"/fast/keep_alive.sh","start"], db="state/paper-fast.db"),
 dict(id="w5",   dir=OPS+"/w5",     port=8098, kind="go",    sup="grok-desk/w5/keep_alive.sh supervise",   proc="bin/grokdesk-w5 run --config "+OPS+"/w5/desk.json",     cyc=300, stuck=900,  start=[OPS+"/w5/keep_alive.sh","start"], db="state/paper-w5.db"),
 dict(id="livec-twin", dir=OPS+"/livec-twin", port=8102, kind="go", sup="grok-desk/livec-twin/keep_alive.sh supervise", proc="bin/grokdesk-livec-twin run --config "+OPS+"/livec-twin/desk.json", cyc=300, stuck=900, start=[OPS+"/livec-twin/keep_alive.sh","start"], db="state/paper-livec-twin.db"),   # pass 43: paper twin of real-money live-c
 dict(id="hf20x", dir=OPS+"/hf20x", port=8101, kind="go",    sup="grok-desk/hf20x/keep_alive.sh supervise", proc="bin/grokdesk-hf20x run --config "+OPS+"/hf20x/desk.json", cyc=300, stuck=900,  start=[OPS+"/hf20x/keep_alive.sh","start"], db="state/paper-hf20x.db"),
]
def pdesks():
    for p in sorted(glob.glob(OPS+"/desk[0-9]*/desk.json")):
        d = os.path.dirname(p); c = json.load(open(p)); n = os.path.basename(d)
        DESKS.append(dict(id=n, dir=d, port=c.get("port"), kind="pdesk", sup=None, proc="pdesk/engine[_a-z]*.py --dir "+d+" run", cyc=60 if c.get("engine")=="roll" else 900, stuck=300 if c.get("engine")=="roll" else 1500,
                          start=[OPS+"/pdesk/keep_alive.sh", d, "start"]))
pdesks()
WORKER = dict(start=[OPS+"/cf-worker/run.sh","start"], sup="cf-worker/run.sh supervise")
FEED = dict(start=[OPS+"/pdesk/feed_keep_alive.sh","start"], sup="pdesk-feed-sup", proc="pdesk/feed.py", status=OPS+"/pdesk/feed/status.json")   # AT-14 websocket market-data cache
def sh(cmd, t=20):
    try: return subprocess.run(cmd, capture_output=True, text=True, timeout=t)
    except Exception as e: return None
def alive(pat): r = sh(["pgrep","-f",pat]); return bool(r and r.stdout.strip())
def pids(pat): r = sh(["pgrep","-f",pat]); return [int(x) for x in r.stdout.split()] if r and r.stdout.strip() else []
def log(msg):
    with open(ALERTS,"a") as f: f.write(f"{dt.datetime.now().astimezone().isoformat(timespec='seconds')} {msg}\n")
def start_detached(cmd):
    subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
def ensure():
    out = []
    for d in DESKS:
        if not alive(d["proc"]):
            log(f"{d['id']}: process missing -> starting"); start_detached(d["start"]); out.append(d["id"])
    if not alive(FEED["proc"]):
        log("pdesk feed missing -> starting"); start_detached(FEED["start"]); out.append("feed")
    if not alive(WORKER["sup"]) or not alive("cf-worker/pusher.py"):
        log("cf-worker (ui+pusher) missing -> starting"); start_detached(WORKER["start"]); out.append("cf-worker")
    return out
def snap(port):
    try: return json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/api/grokdesk/snapshot", timeout=8))
    except Exception: return None
def last_cycle_ms(d):
    try:
        if d["kind"] == "go": return json.load(open(d["dir"]+"/state/state.json")).get("last_cycle_ms")
        L = open(d["dir"]+"/logs/cycles.jsonl","rb").read().splitlines()[-1]; j = json.loads(L)
        return int(dt.datetime.fromisoformat(j["at"].replace("Z","+00:00")).timestamp()*1000)
    except Exception: return None
def ban():
    try: j = json.load(open(BAN)); u = j.get("until", 0)
    except Exception: return dict(active=False)
    return dict(active=u > time.time()*1000, until=dt.datetime.fromtimestamp(u/1000).astimezone().isoformat(timespec="minutes") if u else None, code=j.get("code"))
_last_kill = {}
def health(restart=True):
    now = time.time()*1000; H = dict(generated_at=dt.datetime.now().astimezone().isoformat(timespec="seconds"), ok=True, desks={}, binance_ban=ban(), problems=[])
    for d in DESKS:
        h = dict(process=alive(d["proc"]), supervisor=alive(d["sup"]) if d["sup"] else None)
        lc = last_cycle_ms(d); h["last_cycle_age_s"] = round((now-lc)/1000) if lc else None
        s = snap(d["port"]) if d["port"] else None
        if s:
            a = s.get("account", {}); h.update(equity=round(a.get("equity", 0), 2), open_positions=a.get("open_positions"), closed_trades=a.get("closed_trades"), drawdown_pct=round(a.get("drawdown_pct", 0) or 0, 2))
            st = s.get("status", {}); h["killed"] = st.get("killed"); h["halted"] = st.get("halted")
        else: h["snapshot"] = "unreachable"
        prob = []
        if not h["process"]: prob.append("process down")
        if h["last_cycle_age_s"] is None: prob.append("no cycle record")
        elif h["last_cycle_age_s"] > d["stuck"]:
            prob.append(f"stuck: last cycle {h['last_cycle_age_s']}s ago")
            if restart and h["process"] and now/1000 - _last_kill.get(d["id"], 0) > 1800:
                for p in pids(d["proc"]):
                    try: os.kill(p, 15)
                    except Exception: pass
                _last_kill[d["id"]] = now/1000; log(f"{d['id']}: stuck {h['last_cycle_age_s']}s -> killed process so supervisor restarts it")
        if s is None: prob.append("snapshot unreachable")
        h["problems"] = prob; H["desks"][d["id"]] = h
        if prob: H["ok"] = False; H["problems"] += [f"{d['id']}: {x}" for x in prob]
    try: fs = json.load(urllib.request.urlopen("http://127.0.0.1:8099/status", timeout=3))
    except Exception: fs = None
    H["feed"] = dict(process=alive(FEED["proc"]), supervisor=alive(FEED["sup"]), connected=bool(fs and fs.get("connected")), host=(fs or {}).get("host"),
                     last_msg_age_ms=(fs or {}).get("last_msg_age_ms"), kline_symbols=(fs or {}).get("kline_symbols"), reconnects=(fs or {}).get("reconnects"), last_error=(fs or {}).get("last_error"))
    if not H["feed"]["process"]: H["problems"].append("feed: process down (desks fall back to REST)"); H["ok"] = False
    elif not H["feed"]["connected"] and not H["binance_ban"].get("active"): H["problems"].append("feed: websocket not connected (desks fall back to REST)"); H["ok"] = False
    H["cf_worker"] = dict(supervisor=alive(WORKER["sup"]), pusher=alive("cf-worker/pusher.py"))
    try:
        t = open(OPS+"/cf-worker/logs/pusher.log","rb").read().splitlines()[-1].decode(); H["cf_worker"]["last_push_line"] = t[:80]
        if "push ok" not in t: H["problems"].append("pusher last line is not 'push ok'"); H["ok"] = False
    except Exception: pass
    bk = sorted(glob.glob(G+"/backups/*/*"));
    H["last_backup"] = os.path.basename(bk[-1]) if bk else None
    tmp = HEALTH+".tmp"; json.dump(H, open(tmp,"w"), indent=1); os.replace(tmp, HEALTH); return H
def backup():
    ts = dt.datetime.now().strftime("%Y%m%d-%H%M%S"); n = 0
    for d in DESKS:
        out = f"{G}/backups/{d['id']}/{ts}"; os.makedirs(out, exist_ok=True)
        try:
            if d["kind"] == "go":
                src = sqlite3.connect("file:"+d["dir"]+"/"+d["db"]+"?mode=ro", uri=True, timeout=20); dst = sqlite3.connect(out+"/"+os.path.basename(d["db"]))
                # Take the read lock first (honours timeout=20, raises if the desk holds a write lock);
                # Python's backup() alone retries SQLITE_BUSY forever and hung the watch loop (2026-12-06 08:52).
                try:
                    src.execute("BEGIN"); src.execute("SELECT count(*) FROM sqlite_master").fetchone()
                    src.backup(dst)
                finally:
                    dst.close(); src.close()
                shutil.copy2(d["dir"]+"/state/state.json", out)
            else:
                for f in ("state/ledger.json","desk.json"): shutil.copy2(d["dir"]+"/"+f, out)
            n += 1
        except Exception as e: log(f"{d['id']}: backup failed {e}"); shutil.rmtree(out, ignore_errors=True)
        runs = sorted(glob.glob(f"{G}/backups/{d['id']}/*"))
        keep = set(runs[-48:]); day = {}
        for r in runs: day[os.path.basename(r)[:8]] = r      # newest backup of each day is kept for 14 days
        keep |= set(list(day.values())[-14:])
        for r in runs:
            if r not in keep: shutil.rmtree(r, ignore_errors=True)
    return n
def watch():
    lk = open(G+"/watch.lock","w")
    try: fcntl.flock(lk, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except OSError: print("watch already running"); return
    lastb = 0
    log("guardian watch started")
    while True:
        try:
            ensure(); health()
            if time.time()-lastb > 1800: backup(); lastb = time.time()
        except Exception as e: log(f"guardian loop error {e!r}")
        time.sleep(60)
if __name__ == "__main__":
    c = sys.argv[1] if len(sys.argv) > 1 else "ensure"
    if c == "ensure":
        s = ensure(); print("started:", s or "nothing (all running)")
        lk = G+"/watch.lock"; r = sh(["pgrep","-f","ops/guardian.py watch"])
        if not (r and r.stdout.strip()): start_detached(["python3", G+"/guardian.py", "watch"]); print("watch loop started")
    elif c == "watch": watch()
    elif c == "health": print(json.dumps(health(restart=False), indent=1))
    elif c == "backup": print("backups:", backup())
