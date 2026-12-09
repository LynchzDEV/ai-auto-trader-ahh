#!/usr/bin/env bash
# Supervises the read-only UI servers (one per desk in desks.json) and the snapshot pusher to the Cloudflare Worker.
# Usage: run.sh start|stop|status|supervise
D=/home/box/ahh-ops/grok-desk
W=$D/cf-worker
loop() { local n=$1 l=$2; shift 2; while true; do "$@" >>"$l" 2>&1; echo "$(date -Is) $n exited, restarting in 5s" >>"$l"; sleep 5; done; }
case "$1" in
  supervise)
    mkdir -p $W/logs
    # one read-only UI server per desk in desks.json (main keeps logs/ui.log, others logs/ui-<id>.log)
    while read -r id port cfg; do
      lg=$W/logs/ui-$id.log; [ "$id" = main ] && lg=$W/logs/ui.log
      loop ui-$id $lg $D/ui-bin/grokdesk-ui serve --config $D/$cfg --addr 127.0.0.1:$port --static $D/ui-static &
    done < <(python3 -c 'import json;[print(d["id"],d["port"],d["config"]) for d in json.load(open("'$W'/desks.json"))["desks"] if not d.get("self_served")]')
    loop pusher $W/logs/pusher.log python3 $W/pusher.py &
    # live-c snapshot: SSH-pulled from the Vultr runner, served on 127.0.0.1:8100 for the pusher only
    mkdir -p $D/live-c
    loop live-c $W/logs/ui-live-c.log python3 $D/live-c/serve_snapshot.py &
    wait ;;
  start)
    pgrep -f "cf-worker/run.sh supervise" >/dev/null && { echo already running; exit 0; }
    mkdir -p $W/logs
    nohup setsid $W/run.sh supervise >>$W/logs/supervise.log 2>&1 &
    echo started ;;
  stop) pkill -f "cf-worker/run.sh supervise"; pkill -f "ui-bin/grokdesk-ui serve"; pkill -f "cf-worker/pusher.py"; pkill -f "live-c/serve_snapshot.py"; echo stopped ;;
  status) pgrep -af "cf-worker/run.sh supervise|ui-bin/grokdesk-ui serve|cf-worker/pusher.py|live-c/serve_snapshot.py" || echo "not running" ;;
  *) echo "usage: $0 start|stop|status"; exit 2 ;;
esac
