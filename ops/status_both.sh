#!/usr/bin/env bash
# Print JSON status for both paper desks. Safe from any cwd. Paper only, read-only.
set -euo pipefail
AHH=/home/box/ahh/server/bin/ahh
echo '=== main ==='
"$AHH" status --json --config /home/box/ahh/server/paper.json
echo '=== meme ==='
"$AHH" status --json --config /home/box/ahh/server/paper-meme.json
