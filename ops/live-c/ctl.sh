#!/usr/bin/env bash
# Control script for the grokdesk live runner (desk C). Run as root (service control) on the server:
#   /home/desk/grokdesk/ctl.sh status|logs|orders|restart|stop|dryrun|check|leftovers|flatten-leftovers|snapshot|testorder|testnet|flatten|pause|resume|clear-stop|reset-state|golive <phrase>
# Nothing here ever prints the API key or secret.
set -euo pipefail
H=/home/desk/grokdesk
SVC=grokdesk-live
cd "$H"
need_root() { [ "$(id -u)" = 0 ] || { echo "run as root"; exit 1; }; }
asdesk() { if [ "$(id -u)" = 0 ]; then runuser -u desk -- "$@"; else "$@"; fi; }
mode() { grep -E '^DRY_RUN=' runtime.env | tail -1; }
envname() { local v; v=$(grep -E '^BINANCE_ENV=' .env 2>/dev/null | tail -1 | cut -d= -f2- | tr -d ' "'"'"'' || true); echo "${v:-testnet}"; }
haskeys() { grep -Eq '^BINANCE_API_KEY=.+' .env 2>/dev/null && grep -Eq '^BINANCE_API_SECRET=.+' .env 2>/dev/null; }

case "${1:-status}" in
status)
  echo "service: $(systemctl is-active $SVC 2>/dev/null || true)   $(mode)   BINANCE_ENV=$(envname)   LIVE_GO: $([ -e /home/desk/LIVE_GO ] && echo PRESENT || echo absent)   KILL: $([ -e state/KILL ] && echo PRESENT || echo absent)   STOPPED: $([ -e state/LIVE_STOPPED ] && echo "yes: $(cat state/LIVE_STOPPED)" || echo no)"
  [ -f state/live-status.json ] && cat state/live-status.json || echo "(no live-status.json yet)" ;;
logs)    journalctl -u $SVC -n "${2:-60}" --no-pager -o cat ;;
orders)  tail -n "${2:-30}" logs/live-orders.jsonl 2>/dev/null || echo "(no orders logged yet)" ;;
restart) need_root; systemctl restart $SVC; sleep 2; systemctl is-active $SVC ;;
stop)    need_root; systemctl stop $SVC; echo "stopped (exchange stop orders, if any, stay in place)" ;;
check)   # read-only signed account check (needs .env). Prints no secret.
  [ -s .env ] || { echo ".env is missing or empty"; exit 1; }
  asdesk bash -c 'set -a; . ./.env; set +a; exec ./grokdesk-live check --config live-c.json' ;;
leftovers) # list open testnet/live positions and orders (signed GETs only). Prints no secrets.
  haskeys || { echo ".env has no key/secret"; exit 1; }
  asdesk bash -c 'set -a; . ./.env; set +a; exec ./grokdesk-live leftovers --config live-c.json' ;;
flatten-leftovers) # close leftover TESTNET positions/orders from a failed smoke. Refuses unless BINANCE_ENV=testnet.
  [ "$(envname)" = testnet ] || { echo "BINANCE_ENV is not testnet: refusing"; exit 1; }
  haskeys || { echo ".env has no key/secret"; exit 1; }
  asdesk bash -c 'set -a; . ./.env; set +a; DRY_RUN=0 BINANCE_ENV=testnet exec ./grokdesk-live flatten-leftovers --config live-c.json' ;;
snapshot) asdesk ./grokdesk-live snapshot --config live-c.json ;;
testorder) # one tiny REAL order on the TESTNET (fake money) through entry, stop, take-profit, close, cancel
  [ "$(envname)" = testnet ] || { echo "BINANCE_ENV is not testnet: refusing"; exit 1; }
  haskeys || { echo ".env has no key/secret"; exit 1; }
  asdesk bash -c "set -a; . ./.env; set +a; DRY_RUN=0 BINANCE_ENV=testnet exec ./grokdesk-live testorder --config live-c.json --symbol ${2:-BTCUSDT}" ;;
testnet) # switch the runner to TESTNET order placement (fake money): DRY_RUN=0, BINANCE_ENV=testnet, no LIVE_GO needed
  need_root
  [ "$(envname)" = testnet ] || { echo "BINANCE_ENV in .env is not testnet: refusing"; exit 1; }
  haskeys || { echo ".env has no key/secret"; exit 1; }
  [ "$(stat -c %a .env)" = 600 ] || { echo ".env must be chmod 600"; exit 1; }
  systemctl stop $SVC || true
  rm -f /home/desk/LIVE_GO
  "$0" check
  "$0" reset-state
  sed -i 's/^DRY_RUN=.*/DRY_RUN=0/' runtime.env
  systemctl start $SVC; sleep 3; systemctl is-active $SVC
  echo "TESTNET orders on: fake money. Watch: $0 logs; $0 orders; $0 status" ;;
pause)   rm -f /home/desk/LIVE_GO; echo "LIVE_GO removed: no new entries; open positions keep their exchange stops and are still managed" ;;
resume)  touch /home/desk/LIVE_GO; chown desk:desk /home/desk/LIVE_GO; echo "LIVE_GO created" ;;
flatten) touch state/KILL; chown desk:desk state/KILL; echo "KILL written: the runner closes every position, cancels stop orders and stops (within ~15s)" ;;
clear-stop) rm -f state/LIVE_STOPPED state/KILL; echo "cleared LIVE_STOPPED and KILL (reset-state first if live positions may exist)" ;;
dryrun)  need_root; rm -f /home/desk/LIVE_GO; sed -i 's/^DRY_RUN=.*/DRY_RUN=1/' runtime.env; systemctl restart $SVC; echo "back to DRY_RUN" ;;
reset-state)
  need_root
  if [ -f state/live-state.json ] && ! jq -e '(.ours // {}) | length == 0' state/live-state.json >/dev/null; then
    echo "refusing: live-state.json lists open positions; flatten first"; exit 1; fi
  systemctl stop $SVC || true
  ts=$(date +%Y%m%d-%H%M%S)
  mkdir -p archive; mv state "archive/state-$ts"; [ -d logs ] && mv logs "archive/logs-$ts" || true
  mkdir -p state logs; cp "archive/state-$ts/binance_universe.json" state/ 2>/dev/null || true
  chown -R desk:desk state logs archive; echo "state archived to archive/*-$ts" ;;
golive)
  need_root
  [ "${2:-}" = "I-UNDERSTAND-REAL-MONEY" ] || { echo "usage: ctl.sh golive I-UNDERSTAND-REAL-MONEY"; exit 1; }
  [ "$(envname)" = live ] || { echo "golive needs BINANCE_ENV=live in .env (it is $(envname))"; exit 1; }
  haskeys || { echo ".env has no key/secret"; exit 1; }
  [ "$(stat -c %a .env)" = 600 ] || { echo ".env must be chmod 600"; exit 1; }
  systemctl stop $SVC || true
  "$0" check
  "$0" reset-state
  sed -i 's/^DRY_RUN=.*/DRY_RUN=0/' runtime.env
  touch /home/desk/LIVE_GO; chown desk:desk /home/desk/LIVE_GO
  systemctl start $SVC; sleep 3; systemctl is-active $SVC
  echo "LIVE: DRY_RUN=0 and LIVE_GO present. Watch: $0 logs; $0 status" ;;
*) sed -n 2,3p "$0"; exit 2 ;;
esac
