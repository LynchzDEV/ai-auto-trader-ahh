#!/usr/bin/env bash
# Idempotent keep-alive for ai-auto-trader-ahh PAPER mode (rules only, no keys, no live path).
#   keep_alive.sh            start supervisor if missing
#   keep_alive.sh stop       stop supervisor and paper bot
#   keep_alive.sh supervise  internal
set -uo pipefail
OPS=/home/box/ahh-ops
SRV=/home/box/ahh/server
LOG=$OPS/logs
SELF=$OPS/keep_alive.sh
mkdir -p "$LOG"
case "${1:-start}" in
  supervise)
    while true; do
      if ! pgrep -f "bin/ahh paper --config $SRV/paper.json" >/dev/null; then
        echo "$(date '+%F %T %Z') starting paper bot" >>"$LOG/keep_alive.log"
        ( cd "$SRV" && unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY OPENROUTER_API_KEY; \
          nohup ./bin/ahh paper --config "$SRV/paper.json" >>"$LOG/paper.out" 2>>"$LOG/paper.err" & )
      fi
      sleep 60
    done
    ;;
  start)
    if pgrep -f "ahh-ops/keep_alive.sh supervise" >/dev/null; then echo "supervisor already running"; exit 0; fi
    nohup "$SELF" supervise >>"$LOG/keep_alive.log" 2>&1 &
    echo "started supervisor pid $!"
    ;;
  stop)
    pkill -f "ahh-ops/keep_alive.sh supervise" || true
    pkill -f "bin/ahh paper --config $SRV/paper.json" || true
    echo stopped
    ;;
  *) echo "usage: $0 [start|stop]"; exit 2;;
esac
