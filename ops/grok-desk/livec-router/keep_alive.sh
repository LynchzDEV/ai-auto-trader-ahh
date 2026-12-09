#!/usr/bin/env bash
# PAPER TRIAL livec-twin + signal router filter (router/router_gate.py via the ai_veto hook) (Dec 9 2026). Paper only: no keys, no live path, no orders.
#   keep_alive.sh [start|stop|restart|status]   restart rebuilds the binary from the pass 43 worktree
set -uo pipefail
OPS=/home/box/ahh-ops/grok-desk/livec-router
SRC=/workspace/livec-aiveto/wt/server   # branch paper-aiveto (twin code + ai_veto hook, used by the router gate)
BIN=/home/box/ahh/server/bin/grokdesk-livec-router
CFG=$OPS/desk.json
LOG=$OPS/logs
SELF=$OPS/keep_alive.sh
mkdir -p "$LOG" "$OPS/state"
case "${1:-start}" in
  supervise)
    while true; do
      if ! pgrep -f "bin/grokdesk-livec-router run --config $CFG" >/dev/null; then
        echo "$(date '+%F %T %Z') starting grokdesk-livec-router" >>"$LOG/keep_alive.log"
        ( cd "$OPS" && unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY BINANCE_API_SECRET BINANCE_LIVE_API_KEY BINANCE_LIVE_API_SECRET BINANCE_TESTNET_API_KEY BINANCE_TESTNET_API_SECRET OPENROUTER_API_KEY; \
          nohup "$BIN" run --config "$CFG" >>"$LOG/desk.log" 2>&1 & )
      fi
      sleep 30
    done
    ;;
  start)
    if pgrep -f "grok-desk/livec-router/keep_alive.sh supervise" >/dev/null; then echo "supervisor already running"; exit 0; fi
    nohup "$SELF" supervise >>"$LOG/keep_alive.log" 2>&1 &
    echo "started supervisor pid $!"
    ;;
  stop)
    pkill -f "grok-desk/livec-router/keep_alive.sh supervise" || true
    pkill -f "bin/grokdesk-livec-router run --config $CFG" || true
    for i in $(seq 1 60); do pgrep -f "bin/grokdesk-livec-router run --config $CFG" >/dev/null || break; sleep 1; done
    echo stopped
    ;;
  restart)
    "$SELF" stop; sleep 2
    ( cd "$SRC" && go build -o "$BIN" ./cmd/grokdesk ) || exit 1
    "$SELF" start
    ;;
  status)
    pgrep -af "grok-desk/livec-router/keep_alive.sh supervise|bin/grokdesk-livec-router run" || echo "not running"
    ;;
  *) echo "usage: $0 [start|stop|restart|status]"; exit 2;;
esac
