#!/usr/bin/env bash
# Idempotent keep-alive for the MEME paper desk only, including the scout loop.
# Does not start, stop, or restart the main paper desk or freqtrade/polybots.
#   keep_alive_meme.sh          start supervisor if missing
#   keep_alive_meme.sh stop     stop meme supervisor and meme paper process
#   keep_alive_meme.sh scout    run one scout now (may request a meme-only reload)
# Overrides: AHH_OPS, AHH_SERVER, AHH_MEME_CONFIG, AHH_BIN, AHH_LOG
set -uo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
OPS="${AHH_OPS:-$SCRIPT_DIR}"
SRV="${AHH_SERVER:-$REPO_ROOT/server}"
CFG="${AHH_MEME_CONFIG:-$SRV/paper-meme.json}"
BIN="${AHH_BIN:-$SRV/bin/ahh}"
LOG="${AHH_LOG:-$OPS/logs}"
SELF="${AHH_KEEPALIVE_MEME:-$SCRIPT_DIR/keep_alive_meme.sh}"
PATTERN="bin/ahh paper --config $CFG"
SCOUT_EVERY_SEC=14400   # 4 hours
STAMP=$OPS/scout.last_ok
RELOAD=$OPS/meme.reload
mkdir -p "$LOG"

run_scout() {
  if python3 "$OPS/scout_meme.py" --apply >>"$LOG/scout.out" 2>>"$LOG/scout.err"; then
    date +%s >"$STAMP"
    echo "$(date '+%F %T %Z') scout ok" >>"$LOG/meme-keep_alive.log"
    return 0
  fi
  echo "$(date '+%F %T %Z') scout failed" >>"$LOG/meme-keep_alive.log"
  return 1
}

reload_meme_if_needed() {
  if [[ ! -f "$RELOAD" ]]; then
    return 0
  fi
  echo "$(date '+%F %T %Z') reloading meme paper (ledger kept)" >>"$LOG/meme-keep_alive.log"
  # SIGTERM so the process can flush; do not delete the sqlite ledger
  pkill -TERM -f "$PATTERN" || true
  for i in 1 2 3 4 5 6 7 8 9 10; do
    pgrep -f "$PATTERN" >/dev/null || break
    sleep 0.5
  done
  pkill -KILL -f "$PATTERN" 2>/dev/null || true
  rm -f "$RELOAD"
}

start_paper() {
  echo "$(date '+%F %T %Z') starting meme paper bot" >>"$LOG/meme-keep_alive.log"
  ( cd "$SRV" && unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY OPENROUTER_API_KEY; \
    nohup "$BIN" paper --config "$CFG" >>"$LOG/meme-paper.out" 2>>"$LOG/meme-paper.err" & )
}

case "${1:-start}" in
  supervise)
    while true; do
      now=$(date +%s)
      last=0
      [[ -f "$STAMP" ]] && last=$(cat "$STAMP" 2>/dev/null || echo 0)
      if (( now - last >= SCOUT_EVERY_SEC )); then
        run_scout || true
      fi
      reload_meme_if_needed
      if ! pgrep -f "$PATTERN" >/dev/null; then
        start_paper
      fi
      sleep 60
    done
    ;;
  start)
    if pgrep -f "$SELF supervise" >/dev/null; then echo "meme supervisor already running"; exit 0; fi
    nohup "$SELF" supervise >>"$LOG/meme-keep_alive.log" 2>&1 &
    echo "started meme supervisor pid $!"
    ;;
  scout)
    run_scout
    # If a supervisor is running it will reload within 60s; if not, reload now
    if pgrep -f "$SELF supervise" >/dev/null; then
      exit 0
    fi
    reload_meme_if_needed
    if ! pgrep -f "$PATTERN" >/dev/null; then
      start_paper
    fi
    ;;
  stop)
    pkill -f "$SELF supervise" || true
    pkill -f "$PATTERN" || true
    echo "meme desk stopped"
    ;;
  *) echo "usage: $0 [start|stop|scout]"; exit 2;;
esac
