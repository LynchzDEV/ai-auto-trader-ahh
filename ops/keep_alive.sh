#!/usr/bin/env bash
# Idempotent keep-alive for ai-auto-trader-ahh PAPER mode (rules only, no keys, no live path).
#   keep_alive.sh            start supervisor if missing
#   keep_alive.sh stop       stop supervisor and paper bot
#   keep_alive.sh supervise  internal
#
# Overrides: AHH_OPS, AHH_SERVER, AHH_PAPER_CONFIG, AHH_BIN, AHH_LOG, AHH_KEEPALIVE
set -uo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
OPS="${AHH_OPS:-$SCRIPT_DIR}"
SRV="${AHH_SERVER:-$REPO_ROOT/server}"
CFG="${AHH_PAPER_CONFIG:-$SRV/paper.json}"
BIN="${AHH_BIN:-$SRV/bin/ahh}"
LOG="${AHH_LOG:-$OPS/logs}"
SELF="${AHH_KEEPALIVE:-$SCRIPT_DIR/keep_alive.sh}"
mkdir -p "$LOG"
RUN_PAT="bin/ahh paper --config $CFG"
SUP_PAT="$SELF supervise"
case "${1:-start}" in
  supervise)
    while true; do
      if ! pgrep -f "$RUN_PAT" >/dev/null; then
        echo "$(date '+%F %T %Z') starting paper bot" >>"$LOG/keep_alive.log"
        ( cd "$SRV" && unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY OPENROUTER_API_KEY; \
          nohup "$BIN" paper --config "$CFG" >>"$LOG/paper.out" 2>>"$LOG/paper.err" & )
      fi
      sleep 60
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
    echo stopped
    ;;
  *) echo "usage: $0 [start|stop]"; exit 2;;
esac
