#!/usr/bin/env bash
# Idempotent keep-alive for the AI desk (paper only, no keys, no live path).
#   keep_alive.sh            start supervisor if missing
#   keep_alive.sh stop       stop supervisor and desk
#   keep_alive.sh restart    stop, rebuild binary, start
#   keep_alive.sh status     show processes
#   keep_alive.sh supervise  internal loop
#
# Paths default to this repo. Override when the checkout or config lives elsewhere:
#   AHH_SERVER          directory that contains cmd/grokdesk (default: <repo>/server)
#   GROKDESK_OPS        directory that contains desk.json (default: this script's directory)
#   GROKDESK_CONFIG     desk.json path
#   GROKDESK_BIN        grokdesk binary
#   GROKDESK_LOG        log directory
#   GROKDESK_KEEPALIVE  this script, if it is launched through another path
set -uo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
OPS="${GROKDESK_OPS:-$SCRIPT_DIR}"
SRV="${AHH_SERVER:-$REPO_ROOT/server}"
CFG="${GROKDESK_CONFIG:-$OPS/desk.json}"
BIN="${GROKDESK_BIN:-$SRV/bin/grokdesk}"
LOG="${GROKDESK_LOG:-$OPS/logs}"
SELF="${GROKDESK_KEEPALIVE:-$SCRIPT_DIR/keep_alive.sh}"
mkdir -p "$LOG" "$(dirname "$BIN")"
RUN_PAT="bin/grokdesk run --config $CFG"
SUP_PAT="$SELF supervise"
case "${1:-start}" in
  supervise)
    while true; do
      if ! pgrep -f "$RUN_PAT" >/dev/null; then
        echo "$(date '+%F %T %Z') starting grokdesk" >>"$LOG/keep_alive.log"
        ( cd "$SRV" && unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY OPENROUTER_API_KEY; \
          nohup "$BIN" run --config "$CFG" >>"$LOG/desk.log" 2>&1 & )
      fi
      sleep 30
    done
    ;;
  start)
    if pgrep -f "$SUP_PAT" >/dev/null; then echo "supervisor already running"; exit 0; fi
    nohup "$SELF" supervise >>"$LOG/keep_alive.log" 2>&1 &
    echo "started supervisor pid $!"
    ;;
  stop)
    pkill -f "$SUP_PAT" || true
    pkill -f "$RUN_PAT" || true
    for i in $(seq 1 60); do pgrep -f "$RUN_PAT" >/dev/null || break; sleep 1; done
    echo stopped
    ;;
  restart)
    "$SELF" stop; sleep 2
    ( cd "$SRV" && go build -o "$BIN" ./cmd/grokdesk ) || exit 1
    "$SELF" start
    ;;
  status)
    pgrep -af "$SUP_PAT|$RUN_PAT" || echo "not running"
    ;;
  *) echo "usage: $0 [start|stop|restart|status]"; exit 2;;
esac
