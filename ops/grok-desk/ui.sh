#!/usr/bin/env bash
# Read-only live UI for the grok paper desk. Builds the client (when stale) and a grokdesk
# binary, then serves both from one process. No keys, no trading actions.
#
#   ops/grok-desk/ui.sh [--config /path/to/desk.json] [--addr 127.0.0.1:8088] [--rebuild] [grokdesk serve flags...]
#
# Desk config, first match wins: --config, $GROKDESK_CONFIG, $GROKDESK_DIR/desk.json, ./desk.json next to this script.
# Extra flags go to `grokdesk serve`, e.g. --live-marks=false or --mark-interval 10s.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)

CFG=${GROKDESK_CONFIG:-}
if [ -z "$CFG" ] && [ -n "${GROKDESK_DIR:-}" ]; then CFG="$GROKDESK_DIR/desk.json"; fi
if [ -z "$CFG" ]; then CFG="$HERE/desk.json"; fi
ADDR=${GROKDESK_ADDR:-127.0.0.1:8088}
REBUILD=0
EXTRA=()
while [ $# -gt 0 ]; do
  case "$1" in
    --config) CFG=$2; shift 2 ;;
    --config=*) CFG=${1#--config=}; shift ;;
    --addr) ADDR=$2; shift 2 ;;
    --addr=*) ADDR=${1#--addr=}; shift ;;
    --rebuild) REBUILD=1; shift ;;
    -h|--help) sed -n '2,8p' "$0"; exit 0 ;;
    *) EXTRA+=("$1"); shift ;;
  esac
done
if [ ! -f "$CFG" ]; then
  echo "desk config not found: $CFG (pass --config or set GROKDESK_CONFIG / GROKDESK_DIR)" >&2
  exit 1
fi
CFG="$(cd "$(dirname "$CFG")" && pwd)/$(basename "$CFG")"

DIST="$ROOT/client/dist"
if [ "$REBUILD" = 1 ] || [ ! -f "$DIST/index.html" ] || [ -n "$(find "$ROOT/client/src" "$ROOT/client/index.html" -newer "$DIST/index.html" 2>/dev/null | head -n 1)" ]; then
  command -v npm >/dev/null || { echo "npm not found (install Node.js 22)" >&2; exit 1; }
  echo "building client..."
  BUILD_LOG=$(mktemp)
  if ! ( cd "$ROOT/client" && { [ -d node_modules ] || npm ci --no-audit --no-fund; } && npm run build ) >"$BUILD_LOG" 2>&1; then
    cat "$BUILD_LOG" >&2
    exit 1
  fi
  rm -f "$BUILD_LOG"
fi

# A separate binary name so this never replaces or matches the running desk's bin/grokdesk.
BIN="$ROOT/server/bin/grokdesk-ui"
( cd "$ROOT/server" && go build -o "$BIN" ./cmd/grokdesk )

unset LIVE_TRADING BINANCE_API_KEY BINANCE_SECRET_KEY OPENROUTER_API_KEY
exec "$BIN" serve --config "$CFG" --addr "$ADDR" --static "$DIST" ${EXTRA[@]+"${EXTRA[@]}"}
