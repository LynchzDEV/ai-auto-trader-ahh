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

## Box snapshot (Palm's running desks)

The files below `ops/grok-desk/` beyond the ones above are a snapshot of the paper desks running on Palm's box. Paths inside them (`/home/box/...`) are that machine's. `desk.json` here is the live box profile (`cycle_delay_sec` 3); start from `desk.example.json` on a fresh setup.

- Strategy (since 2026-12-04 14:01 ICT): `wick_combo_v3_fresh_scan` rule engine inside the desk (15m + 1h wick fade, 50/50 risk split, 6 slots; scanner re-ranked at every 15m close; leg A top 10, leg B top 20, 1h leg top 18). See `STRATEGY.md` (the routine writes HOLD only) and `OVERHAUL_PLAN.md`.
- HF paper desk (since 2026-12-04 15:09 ICT): a separate high-volume paper desk in `hf/` (ledger `hf/state/paper-hf.db`, about 230+ trades/day in backtest, expected to lose slowly). See `hf/README.md`. It does not touch the main desk.
- Research and backtests: `research/BACKTEST_REPORT.md`. Diagnostics: `bin/grokdesk rules-scan --config desk.json`.
- Live read-only UI: a Cloudflare Worker `grokdesk-ui` behind Cloudflare Access serves the built UI and answers `/api/grokdesk/snapshot` from a SQLite Durable Object. `cf-worker/pusher.py` reads the local UI (127.0.0.1:8088) every 20 seconds and posts change-only snapshots (plus a 10-minute heartbeat) to the Worker's write-only `/ingest` with a bearer secret kept outside git. Start/stop: `cf-worker/run.sh start|stop|status`.
- R8 research desks (since 2026-12-04 17:52 ICT, paper only): `desk4/` (cascade fade, 3% risk) and `desk5/` (pump fade, 2% risk) run on the small Python engine `pdesk/`. Start/stop with each desk's `keep_alive.sh`; status with `status.sh`. Research: `research/overhaul/r8/IDEAS.md`.
