# Grok desk — file bridge, paper only

The decider is an external process. The desk writes requests and reads decisions. It has no exchange keys and no live order path. Equity, fees, and caps come from `desk.json`. A copy of a known-safe profile is `desk.example.json`.

Code: `server/grokdesk/` and `server/cmd/grokdesk`. Binary: `server/bin/grokdesk` (build with `go build -o bin/grokdesk ./cmd/grokdesk` from `server/`).

| Path | Role |
|------|------|
| `desk.json` | Desk config. `strategy_file` is `palm-strategy.json`. |
| `state/paper-grok.db` | Paper ledger. |
| `state/state.json` | Settings, scanner, pending entries. |
| `state/KILL` | Refuses new entries while present. |
| `requests/latest.json` | Desk writes this every `cycle_minutes` plus `cycle_delay_sec` (5 minutes + 8 seconds in the sample). |
| `decisions/latest.json` | Decider writes this. The desk polls every 5 seconds. |
| `results/latest.json` | Outcome of each decision. |
| `logs/desk.log`, `logs/keep_alive.log` | Keep-alive script output. |

```bash
./keep_alive.sh [start|stop|restart|status]
./brief.sh [--sym SYMBOL|--rules|--json]
./write_decision.py --hold --dry
./write_decision.py --dec 'SYM|LONG|conf=80|lev=5|size=10|sl=2|tp=6|reason=text'
./status.sh
```

From `server/`, always pass `--config` (the flag's compiled default is a machine path that is not this repo):

```bash
./bin/grokdesk status --json --config ../ops/grok-desk/desk.json
./bin/grokdesk kill --config ../ops/grok-desk/desk.json
./bin/grokdesk unkill --config ../ops/grok-desk/desk.json
```

`unkill` clears the kill file, the ledger latch, and the drawdown peak. Restart the desk afterward. Full field list and safety rules: [AGENTS.md](../../AGENTS.md).
