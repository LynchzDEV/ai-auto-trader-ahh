# Paper desks
# RESET + LIVE-C REALISM (pass 43, 2026-12-08 19:37 ICT; Palm: "make those paper as close as real desk", "reset every desk", "start with 150")
- ALL paper desks were reset at 2026-12-08 19:37 ICT to a fresh 150 USDT ledger (no positions, 0 closed trades, versions restarted at v1).
  Everything before that is archived in archive/reset-20261208-1937/<desk>/ (full copy: config, ledger/db, state, logs, versions;
  desk5 and desk9 each had 5 open paper positions, dropped with the old ledger). Numbers after 19:37 are NOT comparable with older ones.
- New paper desk livec-twin/ ("Paper: live-c twin (real fills)", port 8102, grokdesk-livec-twin, ledger state/paper-livec-twin.db):
  the exact server live-c.json strategy (rules legs, pass 40 risk weights, roll W15/W60, btc_trend_size, scanner, fast+desk10 mirror via
  livec-twin/mirror_local.py) on paper, 150 USDT (live-c started at 153.60: USDT x0.977, % and R comparable). No keys, no live block.
- Every desk now uses the live-c execution model ("realism" block in each desk.json; Go: server/grokdesk/paper_real.go + paper/broker.go;
  pdesk: engine.py real_cfg/fit_margin): taker 5 bps on entries/stops/market exits, maker 2 bps on the TP limit which fills exactly at the
  target only after a 2 bps trade-through, stop exits 25 bps past the trigger (live mean of 5 stops), other market exits 5 bps, entries at the
  signal price (live mean was 5.5 bps better), stop-first when stop and target share a bar (unchanged), lot step / tick / min notional from
  Binance exchangeInfo (live skips are paper skips), live-style sizing: notional sized on min(equity, 150 cap) (no compounding above 150),
  margin within 85% of the cap, leverage <= 10 (hf20x keeps 20). fast and desk10 have no cap (capital_cap_usdt 0) because live-c mirrors
  their books as notional/equity shares. Funding unchanged (real Binance funding).
- Tradable universe: pdesk/binance_universe.json (shared Go + pdesk) now refreshes hourly (was daily) and carries each symbol's exchange
  filters; filter = live-c's own: status TRADING, USDT, contractType PERPETUAL or TRADIFI_PERPETUAL (776 symbols at 19:33 ICT).
- Go paper binaries are built from /workspace/paper-realism/wt/server (branch cursor/paper-live-realism); every keep_alive.sh restart builds there.
- Gap analysis + numbers: research/ATTEMPTS.md pass 43. Backups of edited ops files: ops/backups/pass43-20261208-1932/.

Display names (ids, ports, ledgers and process names are unchanged):
- main: Wick Fade 1.5%
- hf: Wick Fade 3%
- fast: 5m Wick Fade Wide (was Trend + 5m Wick until 2026-12-05 13:22 ICT, AT-25)
- w5: 5m Wick Fade
- desk4: Cascade Fade
- desk5: Pump Fade
- desk6: Minute Wick Fade
- desk7: Minute Wick + Long Wick
- desk8: Minute Wick Stretch 2.75%
- desk9: Pump Fade BTC-Sized
- desk10: Cascade Short

STRATEGY (since 2026-12-04 14:01 ICT): wick_combo_v3_fresh_scan rule engine inside the desk (15m + 1h wick fade, 50/50 risk split, 6 slots; scanner re-ranked at every 15m close; leg A top 10, leg B top 20, 1h leg top 18), see STRATEGY.md (routine writes HOLD only). Overhaul plan: OVERHAUL_PLAN.md.
HF PAPER DESK (since 2026-12-04 15:09 ICT): a separate high-volume paper desk in hf/ (grokdesk-hf, ledger hf/state/paper-hf.db, ~230+ trades/day in backtest, expected to lose slowly). See hf/README.md. Start/stop with hf/keep_alive.sh; status with hf/status.sh; web tab https://grokdesk.lynchz.dev/grokdesk/hf. It does not touch the main desk.
AT-22 UPDATE (2026-12-05 09:16 ICT main, 09:18 hf; analysis in research/overhaul/at22/RESULTS.md): main and hf run wick_combo_v4_at22 / wick_v4_aggr_3pct_at22: A_wick_fade_1h top_n 18->10, B_long_wick top_n 20->10, plus `rules.btc_trend_size` (server/grokdesk/btctrend.go): on SHORT entries risk x1.5 if BTC 7-day return > 0 else x0.5 (last closed 1h BTCUSDT close vs 168 bars earlier, cached 10 min, x1 if data unavailable, config key removable to switch off; `bin/grokdesk btc-trend --config desk.json` is the read-only dry run). Open positions and ledgers carried over restarts unchanged.
W5 DESK (since 2026-12-05 09:20 ICT): w5/ (grokdesk-w5, ledger w5/state/paper-w5.db, UI port 8098): W5-only desk beside fast, trend legs off; 5m wick fade >=3 ATR wick, volume >=10x, 4 ATR stop, 2R target, 3% risk, up to 10 slots, 1,000 USDT paper. See w5/README.md. Start/stop with w5/keep_alive.sh, status with w5/status.sh.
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
Read-only live UI: https://grokdesk.lynchz.dev/grokdesk . It sits behind Cloudflare Access (one-time PIN, only jinnawatvilai@gmail.com and naronkrach@gmail.com, 24h session) and the Worker re-checks the Access JWT against that allow-list.
How it works: the box cannot run a Cloudflare Tunnel (only outbound 443 is allowed), so a Worker `grokdesk-ui` serves the built UI (static assets) and answers `/api/grokdesk/snapshot` from a SQLite Durable Object class `SnapshotDO` (binding `SNAP`, object name `desk`). A sticky banner on the page shows when the snapshot was last pushed.
`cf-worker/pusher.py` reads the local UI (127.0.0.1:8088) every 20s and POSTs the snapshot to the Worker `/ingest` on the workers.dev host with a bearer secret (`cf-worker/ingest-secret`, chmod 600). Writes are change-only, plus a 10-minute heartbeat so the banner stays fresh while the desk is quiet. Ingest is write-only and returns no desk data; the workers.dev host serves nothing else.
Start/stop/status: `cf-worker/run.sh start|stop|status` (supervises grokdesk-ui from `ui-bin/` + `ui-static/` and the pusher; logs in `cf-worker/logs/`).
Data is up to about 20 seconds behind (or up to 10 minutes if nothing in the desk has changed). This uses the Workers Free Durable Object limits: 100,000 requests/day and 100,000 SQL rows written/day (a 20s interval is at most ~4,320 writes/day), plus 13,000 GB-s duration/day and 5 GB stored. Daily limits reset at 00:00 UTC. R2 is not enabled on this account; KV is no longer used for the snapshot (its free 1,000 writes/day quota was too small).
Redeploy after a UI rebuild: copy the new dist to `ui-static/`, run `cf-worker/.venv-tools/bin/python cf-worker/make_deploy.py`, and deploy the generated JS with the Cloudflare execute tool, then delete it.
R8 RESEARCH DESKS (since 2026-12-04 17:52 ICT, paper only): desk4/ (cascade fade, 3% risk) and desk5/ (pump fade, frequent, 2% risk) run on the small Python engine pdesk/ (own ledgers state/ledger.json, versions/, kill files). Start/stop: desk4/keep_alive.sh, desk5/keep_alive.sh; status: desk4/status.sh, desk5/status.sh. Web: /grokdesk/desk4, /grokdesk/desk5 and All desks. Research: research/overhaul/r8/IDEAS.md.
AT-1 (2026-12-05 00:0x ICT, paper only): desk7/ (desk6 + long-wick leg B, 2.5%) and desk8/ (desk6 with stretch-sized W15, 2.0%) on pdesk/engine_roll.py; research/overhaul/at1/RESULTS.md.
AT-19 (2026-12-05 00:4x ICT, paper only): desk9/ = desk5's pump fade with risk x1.5/x0.5 by BTC 7d return (pdesk/engine.py `btc_trend_size`, generic, off by default), port 8096; research/overhaul/at19/RESULTS.md.
AT-10 (2026-12-04 21:xx ICT, paper only): desk6/ (minute-scan wick fade, 15m + 1h rolling bars, 2.5% risk, engine pdesk/engine_roll.py) added. ops/guardian.sh ensure starts/repairs every desk + UI + pusher and writes ops/health.json (read this from the update routine); backups in ops/backups/. Shared Binance ban file pdesk/binance_ban.json is honoured by all desks (Go desks since the AT-10 rebuild). Research: research/overhaul/at10/RESULTS.md.
AT-21 (2026-12-05 09:xx ICT, paper only): desk10/ = AT-13 down-cascade continuation short (pdesk `casc_cont`, port 8097, 2.5%, 3 slots; research/overhaul/at13/RESULTS.md 'Desk spec'); desk8 now 2.75% risk + T30 drawdown throttle (engine.py `risk_rules`, config-driven, off by default); desk5/desk9 log the AT-18 cheap-ridge ML score on every signal/position/trade (engine.py `meta_score`, logging only, pdesk/mlscore.py). Details: research/overhaul/at21/RESULTS.md.
AT-26 (2026-12-05 15:21 ICT, paper only): desk4 Cascade Fade now skips a coin for 8h after a losing trade on it (pdesk/engine.py `loss_cooldown_mins`, opt-in, only desk4 sets it). research/overhaul/at26/, research/ATTEMPTS.md pass 4.
