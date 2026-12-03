# ahh paper desk (this box)

Checkout: /home/box/ahh  (PR #16, branch cursor/paper-geo-backtest-d853, 1690d57)
Config:   /home/box/ahh/server/paper.json
Ledger:   /home/box/ahh/server/data/paper.db
Logs:     /home/box/ahh-ops/logs/paper.err  paper.out  keep_alive.log
Keep-alive: /home/box/ahh-ops/keep_alive.sh

Paper only. Rules mode (no OpenRouter). No exchange keys. Do not export LIVE_TRADING=true.

## Commands (run from /home/box/ahh/server)

  ./bin/ahh status --config /home/box/ahh/server/paper.json
  /home/box/ahh-ops/keep_alive.sh          # start supervisor if missing (idempotent)
  /home/box/ahh-ops/keep_alive.sh stop     # stop supervisor and paper process
  ./bin/ahh kill                           # flatten next bar, refuse new entries
  ./bin/ahh unkill

Do not start or restart freqtrade / polybots from here.

# meme paper desk

Config:   /home/box/ahh/server/paper-meme.json
Ledger:   /home/box/ahh/server/data/paper-meme.db
Kill file:/home/box/ahh/server/data/KILL-meme
Logs:     /home/box/ahh-ops/logs/meme-paper.out  meme-paper.err  meme-keep_alive.log
Keep-alive: /home/box/ahh-ops/keep_alive_meme.sh

Paper only. Rules mode. No keys. Do not export LIVE_TRADING=true.
Does not share the main desk DB or kill file. Do not use this stop on the main desk.

  cd /home/box/ahh/server
  ./bin/ahh status --config /home/box/ahh/server/paper-meme.json
  /home/box/ahh-ops/keep_alive_meme.sh         # start meme supervisor if missing
  /home/box/ahh-ops/keep_alive_meme.sh stop    # stop meme supervisor and meme paper only


# meme scout

Scout:     /home/box/ahh-ops/scout_meme.py
Schedule:  every 4 hours from keep_alive_meme.sh (idempotent)
Logs:      /home/box/ahh-ops/logs/scout.jsonl
           /home/box/ahh-ops/logs/scout-latest.json
Manual:    /home/box/ahh-ops/keep_alive_meme.sh scout

# status JSON for both desks (works from any directory)

  /home/box/ahh/server/bin/ahh status --json --config /home/box/ahh/server/paper.json
  /home/box/ahh/server/bin/ahh status --json --config /home/box/ahh/server/paper-meme.json

  or: /home/box/ahh-ops/status_both.sh
