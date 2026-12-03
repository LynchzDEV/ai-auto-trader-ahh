#!/usr/bin/env bash
# One-command setup for paper mode. No exchange API key is required.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT/server"
mkdir -p data/cache bin
if [[ ! -f paper.json ]]; then
  cp paper.example.json paper.json
  echo "wrote server/paper.json"
fi
go build -o bin/ahh .
echo
echo "Paper mode is ready: $ROOT/server/bin/ahh"
echo "Live Binance orders stay off unless you export LIVE_TRADING=true."
echo
echo "  cd server"
echo "  ./bin/ahh status"
echo "  ./bin/ahh backtest"
echo "  ./bin/ahh paper --once"
