#!/usr/bin/env bash
# Supervisor for one pdesk paper desk. Usage: pdesk/keep_alive.sh <desk_dir> start|stop|restart|status
# PAPER ONLY. Only matches its own desk's processes; never touches main, hf, fast or other desks.
D=$(cd "$1" && pwd); CMD=$2; E=/home/box/ahh-ops/grok-desk/pdesk/engine.py
python3 -c "import json,sys;sys.exit(0 if json.load(open('$D/desk.json')).get('engine')=='roll' else 1)" 2>/dev/null && E=/home/box/ahh-ops/grok-desk/pdesk/engine_roll.py   # minute-cadence engine
PAT="pdesk/engine[_a-z]*.py --dir $D run"
sup() { while [ ! -f "$D/state/STOP" ]; do python3 $E --dir $D run >>$D/logs/engine.out 2>&1; echo "$(date -Is) engine exited, restarting in 10s" >>$D/logs/keep_alive.log; sleep 10; done; }
case "$CMD" in
  start) mkdir -p $D/logs $D/state; rm -f $D/state/STOP
         pgrep -f "$PAT" >/dev/null && { echo "already running"; exit 0; }
         nohup setsid bash -c "$(declare -f sup); D=$D; E=$E; sup" >>$D/logs/keep_alive.log 2>&1 &
         sleep 2; echo "$(date -Is) started" | tee -a $D/logs/keep_alive.log ;;
  stop) touch $D/state/STOP; pkill -f "$PAT"; sleep 1; pkill -f "D=$D; E=$E; sup" ; echo "$(date -Is) stopped" | tee -a $D/logs/keep_alive.log ;;
  restart) $0 $D stop; sleep 2; $0 $D start ;;
  status) pgrep -af "$PAT" || echo "not running" ;;
  *) echo "usage: $0 <desk_dir> start|stop|restart|status"; exit 2 ;;
esac
