#!/usr/bin/env bash
# Idempotent keep-alive for the FAST (high-freq, high-risk) paper desk (paper only, no keys, no live path).
#   keep_alive.sh            start supervisor if missing
#   keep_alive.sh stop       stop supervisor and desk
#   keep_alive.sh restart    stop, rebuild binary, start
#   keep_alive.sh status     show processes
#   reset to 1000 USDT as a new version:  ./version.py new --name NAME --reset
#   keep_alive.sh supervise  internal loop
set -uo pipefail
OPS=/home/box/ahh-ops/grok-desk/fast
SRV=/home/box/ahh/server
CFG=$OPS/desk.json
BIN=$SRV/bin/grokdesk-fast
LOG=$OPS/logs
SELF=$OPS/keep_alive.sh
mkdir -p "$LOG"
case "${1:-start}" in
  supervise)
    while true; do
      if ! pgrep -f "bin/grokdesk-fast run --config $CFG" >/dev/null; then
        echo "$(date '+%F %T %Z') starting grokdesk-fast" >>"$LOG/keep_alive.log"
        ( cd "$SRV" && unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY OPENROUTER_API_KEY; \
          nohup "$BIN" run --config "$CFG" >>"$LOG/desk.log" 2>&1 & )
      fi
      sleep 30
    done
    ;;
  start)
    if pgrep -f "grok-desk/fast/keep_alive.sh supervise" >/dev/null; then echo "supervisor already running"; exit 0; fi
    # versioning: a changed desk.json opens a new numbered version (see version.py; resets use version.py new --reset)
    [ -z "${HF_VERSION_SKIP:-}" ] && python3 "$OPS/version.py" auto
    nohup "$SELF" supervise >>"$LOG/keep_alive.log" 2>&1 &
    echo "started supervisor pid $!"
    ;;
  stop)
    pkill -f "grok-desk/fast/keep_alive.sh supervise" || true
    pkill -f "bin/grokdesk-fast run --config $CFG" || true
    for i in $(seq 1 60); do pgrep -f "bin/grokdesk-fast run --config $CFG" >/dev/null || break; sleep 1; done
    echo stopped
    ;;
  restart)
    "$SELF" stop; sleep 2
    ( cd /workspace/paper-realism/wt/server && go build -o /home/box/ahh/server/bin/grokdesk-fast ./cmd/grokdesk ) || exit 1   # pass 43: realism build (branch cursor/paper-live-realism)
    "$SELF" start
    ;;
  status)
    pgrep -af "grok-desk/fast/keep_alive.sh supervise|bin/grokdesk-fast run" || echo "not running"
    ;;
  *) echo "usage: $0 [start|stop|restart|status]"; exit 2;;
esac
