#!/usr/bin/env bash
# Print JSON status for both paper desks. Safe from any cwd. Paper only, read-only.
# Overrides: AHH_SERVER, AHH_BIN, AHH_PAPER_CONFIG, AHH_MEME_CONFIG
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SRV="${AHH_SERVER:-$REPO_ROOT/server}"
AHH="${AHH_BIN:-$SRV/bin/ahh}"
echo '=== main ==='
"$AHH" status --json --config "${AHH_PAPER_CONFIG:-$SRV/paper.json}"
echo '=== meme ==='
"$AHH" status --json --config "${AHH_MEME_CONFIG:-$SRV/paper-meme.json}"
