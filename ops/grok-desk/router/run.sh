#!/usr/bin/env bash
# Signal router SHADOW sidecar (read-only; never blocks trades).  run.sh start|stop|restart|status
cd /home/box/ahh-ops/grok-desk/router
case "${1:-status}" in
  start) pgrep -f "router/router_live.py" >/dev/null && { echo running; exit 0; }
         nohup python3 /home/box/ahh-ops/grok-desk/router/router_live.py >>logs/router.log 2>&1 & echo "started $!";;
  stop) pkill -f "router/router_live.py"; echo stopped;;
  restart) /home/box/ahh-ops/grok-desk/router/run.sh stop; sleep 1; /home/box/ahh-ops/grok-desk/router/run.sh start;;
  status) pgrep -af "router/router_live.py" || echo "not running";;
esac
