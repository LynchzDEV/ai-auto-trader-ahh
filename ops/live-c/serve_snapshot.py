#!/usr/bin/env python3
"""Pull the live runner's read-only snapshot over SSH and serve it for the grokdesk pusher.

Runs on the box (not the Vultr server). No ingest token is copied to the server; no API key leaves it.
The HTTP server is 127.0.0.1 only and has no controls.
"""
import json, os, subprocess, threading, time, datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HERE = os.path.dirname(os.path.abspath(__file__))
# Runtime dir on the box. The repo copy of this script lives in ops/live-c/; on the box we install it next to the snapshot.
BOX_DIR = os.environ.get("LIVE_C_DIR", "/home/box/ahh-ops/grok-desk/live-c")
SNAP = os.path.join(BOX_DIR, "snapshot.json")
HOST = os.environ.get("LIVE_C_SSH_HOST", "desk@202.182.127.100")
KEY = os.environ.get("LIVE_C_SSH_KEY", os.path.expanduser("~/.ssh/vultr_desk"))
CMD = os.environ.get("LIVE_C_SSH_CMD", "/home/desk/grokdesk/ctl.sh snapshot")
ADDR = os.environ.get("LIVE_C_ADDR", "127.0.0.1")
PORT = int(os.environ.get("LIVE_C_PORT", "8100"))
POLL = int(os.environ.get("LIVE_C_POLL", "15"))

lock = threading.Lock()
state = {"body": b"", "pulled_at": 0.0, "error": None}


def log(m):
    print(datetime.datetime.now().astimezone().isoformat(timespec="seconds"), m, flush=True)


def pull_once():
    env = os.environ.copy()
    # never pass a key file's contents; ssh uses the identity file path only
    r = subprocess.run(
        ["ssh", "-i", KEY, "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-o", "IdentitiesOnly=yes", HOST, CMD],
        capture_output=True, timeout=25,
    )
    if r.returncode != 0:
        err = (r.stderr or r.stdout).decode("utf-8", "replace").strip().replace("\n", " ")[:200]
        raise RuntimeError(f"ssh exit {r.returncode}: {err}")
    raw = r.stdout
    o = json.loads(raw)
    if not isinstance(o, dict) or "account" not in o:
        raise RuntimeError("snapshot missing account")
    # strip anything that could have been a secret field (belt and braces)
    for k in list(o):
        if any(s in k.lower() for s in ("secret", "api_key", "apikey", "token", "password")):
            raise RuntimeError("refusing snapshot field " + k)
    o["pulled_at"] = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    body = json.dumps(o, indent=2).encode()
    os.makedirs(BOX_DIR, exist_ok=True)
    tmp = SNAP + ".tmp"
    with open(tmp, "wb") as f:
        f.write(body)
    os.replace(tmp, SNAP)
    with lock:
        state["body"], state["pulled_at"], state["error"] = body, time.time(), None
    return o.get("live_mode"), o.get("label")


def load_cached():
    try:
        body = open(SNAP, "rb").read()
        json.loads(body)
        with lock:
            if not state["body"]:
                state["body"] = body
                state["pulled_at"] = os.path.getmtime(SNAP)
    except Exception:
        pass


def loop():
    fails = 0
    while True:
        try:
            mode, label = pull_once()
            fails = 0
            log(f"pull ok mode={mode} label={label}")
        except Exception as e:
            fails += 1
            if fails <= 3 or fails % 10 == 0:
                log(f"pull error: {type(e).__name__}: {str(e)[:160]}")
            with lock:
                state["error"] = str(e)[:200]
        time.sleep(POLL if fails == 0 else min(60, 5 * fails))


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        return

    def do_GET(self):
        if self.path.split("?")[0] not in ("/api/grokdesk/snapshot", "/snapshot", "/"):
            self.send_error(404)
            return
        load_cached()
        with lock:
            body, pulled, err = state["body"], state["pulled_at"], state["error"]
        if not body:
            msg = json.dumps({"error": "no live snapshot yet", "detail": err or ""}).encode()
            self.send_response(503)
            self.send_header("content-type", "application/json")
            self.send_header("content-length", str(len(msg)))
            self.end_headers()
            self.wfile.write(msg)
            return
        # mark stale if the last successful pull is older than 2 minutes
        try:
            o = json.loads(body)
            if "status" not in o or not isinstance(o["status"], dict):
                o["status"] = {}
            if pulled and time.time() - pulled > 120:
                o["status"]["desk_stale"] = True
                body = json.dumps(o).encode()
        except Exception:
            pass
        self.send_response(200)
        self.send_header("content-type", "application/json")
        self.send_header("cache-control", "no-store")
        self.send_header("content-length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def main():
    os.makedirs(BOX_DIR, exist_ok=True)
    load_cached()
    threading.Thread(target=loop, daemon=True).start()
    httpd = ThreadingHTTPServer((ADDR, PORT), Handler)
    log(f"serving {ADDR}:{PORT} (ssh {HOST})")
    httpd.serve_forever()


if __name__ == "__main__":
    main()
