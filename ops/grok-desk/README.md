# AI desk (desk 3)
STRATEGY (since 2026-12-04 14:01 ICT): wick_combo_v3_fresh_scan rule engine inside the desk (15m + 1h wick fade, 50/50 risk split, 6 slots; scanner re-ranked at every 15m close; leg A top 10, leg B top 20, 1h leg top 18), see STRATEGY.md (routine writes HOLD only). Overhaul plan: OVERHAUL_PLAN.md.
HF PAPER DESK (since 2026-12-04 15:09 ICT): a separate high-volume paper desk in hf/ (grokdesk-hf, ledger hf/state/paper-hf.db, ~230+ trades/day in backtest, expected to lose slowly). See hf/README.md. Start/stop with hf/keep_alive.sh; status with hf/status.sh; web tab https://grokdesk.lynchz.dev/grokdesk/hf. It does not touch the main desk.
Research/backtests: research/BACKTEST_REPORT.md   Diagnostics: bin/grokdesk rules-scan --config desk.json

# (original notes) — decider is Grok Bot via files. PAPER ONLY, 1,000 USDT, no keys, no live path.

Code:      /home/box/ahh/server/grokdesk/ + cmd/grokdesk (new files only; binary bin/grokdesk). Not pushed.
Config:    desk.json (desk) + palm-strategy.json (Palm's export, read by the desk)
Ledger:    state/paper-grok.db   State: state/state.json   Kill file: state/KILL
Logs:      logs/desk.log  logs/keep_alive.log  logs/trades.jsonl  results/log.jsonl
Bridge:    requests/latest.json (+ requests/<id>.json)  <-  desk every 5 min (bar close + 3s)
           decisions/latest.json (+ decisions/archive/)  ->  desk polls every 5 s
           results/latest.json   outcome of each decision

Commands
  ./keep_alive.sh [start|stop|restart|status]   idempotent supervisor (restart rebuilds the binary)
  ./brief.sh [--sym X|--rules|--json]           compact brief
  ./write_decision.py --hold | --dec '...' [--settings '{}'] [--watch A,B] [--wait 60] [--dry]
  ./status.sh                                   JSON status (equity, realized/unrealized, positions, settings, last results)
  /home/box/ahh/server/bin/grokdesk status --json --config /home/box/ahh-ops/grok-desk/desk.json
  /home/box/ahh/server/bin/grokdesk kill|unkill --config ...   (unkill also clears drawdown latch; restart desk after)

## Live UI on Cloudflare (Worker + pusher)
Read-only live UI: https://grokdesk.lynchz.dev/grokdesk . It sits behind Cloudflare Access (one-time PIN, only jinnawatvilai@gmail.com, 24h session) and the Worker re-checks the Access JWT.
How it works: the box cannot run a Cloudflare Tunnel (only outbound 443 is allowed), so a Worker `grokdesk-ui` serves the built UI (static assets) and answers `/api/grokdesk/snapshot` from a SQLite Durable Object class `SnapshotDO` (binding `SNAP`, object name `desk`). A sticky banner on the page shows when the snapshot was last pushed.
`cf-worker/pusher.py` reads the local UI (127.0.0.1:8088) every 20s and POSTs the snapshot to the Worker `/ingest` on the workers.dev host with a bearer secret (`cf-worker/ingest-secret`, chmod 600). Writes are change-only, plus a 10-minute heartbeat so the banner stays fresh while the desk is quiet. Ingest is write-only and returns no desk data; the workers.dev host serves nothing else.
Start/stop/status: `cf-worker/run.sh start|stop|status` (supervises grokdesk-ui from `ui-bin/` + `ui-static/` and the pusher; logs in `cf-worker/logs/`).
Data is up to about 20 seconds behind (or up to 10 minutes if nothing in the desk has changed). This uses the Workers Free Durable Object limits: 100,000 requests/day and 100,000 SQL rows written/day (a 20s interval is at most ~4,320 writes/day), plus 13,000 GB-s duration/day and 5 GB stored. Daily limits reset at 00:00 UTC. R2 is not enabled on this account; KV is no longer used for the snapshot (its free 1,000 writes/day quota was too small).
Redeploy after a UI rebuild: copy the new dist to `ui-static/`, run `cf-worker/.venv-tools/bin/python cf-worker/make_deploy.py`, and deploy the generated JS with the Cloudflare execute tool, then delete it.
R8 RESEARCH DESKS (since 2026-12-04 17:52 ICT, paper only): desk4/ (cascade fade, 3% risk) and desk5/ (pump fade, frequent, 2% risk) run on the small Python engine pdesk/ (own ledgers state/ledger.json, versions/, kill files). Start/stop: desk4/keep_alive.sh, desk5/keep_alive.sh; status: desk4/status.sh, desk5/status.sh. Web: /grokdesk/desk4, /grokdesk/desk5 and All desks. Research: research/overhaul/r8/IDEAS.md.
