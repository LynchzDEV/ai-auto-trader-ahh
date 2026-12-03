# AI desk (desk 3) — decider is Grok Bot via files. PAPER ONLY, 1,000 USDT, no keys, no live path.

Code:      /home/box/ahh/server/grokdesk/ + cmd/grokdesk (new files only; binary bin/grokdesk). Not pushed.
Config:    desk.json (desk) + palm-strategy.json (Palm's export, read by the desk)
Ledger:    state/paper-grok.db   State: state/state.json   Kill file: state/KILL
Logs:      logs/desk.log  logs/keep_alive.log  logs/trades.jsonl  results/log.jsonl
Bridge:    requests/latest.json (+ requests/<id>.json)  <-  desk every 5 min (bar close + 8s)
           decisions/latest.json (+ decisions/archive/)  ->  desk polls every 5 s
           results/latest.json   outcome of each decision

Commands
  ./keep_alive.sh [start|stop|restart|status]   idempotent supervisor (restart rebuilds the binary)
  ./brief.sh [--sym X|--rules|--json]           compact brief
  ./write_decision.py --hold | --dec '...' [--settings '{}'] [--watch A,B] [--wait 60] [--dry]
  ./status.sh                                   JSON status (equity, realized/unrealized, positions, settings, last results)
  /home/box/ahh/server/bin/grokdesk status --json --config /home/box/ahh-ops/grok-desk/desk.json
  /home/box/ahh/server/bin/grokdesk kill|unkill --config ...   (unkill also clears drawdown latch; restart desk after)
