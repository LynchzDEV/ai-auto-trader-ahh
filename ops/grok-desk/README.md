# Grok desk — file bridge, paper only

## Box snapshot: pass 43 reset and live-c realism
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
./ui.sh [--config desk.json] [--addr :8088]   # read-only live UI, see below
```

From `server/`, always pass `--config` (the flag's compiled default is a machine path that is not this repo):

```bash
./bin/grokdesk status --json --config ../ops/grok-desk/desk.json
./bin/grokdesk kill --config ../ops/grok-desk/desk.json
./bin/grokdesk unkill --config ../ops/grok-desk/desk.json
```

`unkill` clears the kill file, the ledger latch, and the drawdown peak. Restart the desk afterward. Full field list and safety rules: [AGENTS.md](../../AGENTS.md).

## Live UI (read-only)

`grokdesk serve` serves a browser view of a desk directory plus a small JSON API. It only reads:
the ledger is opened with SQLite `mode=ro`, the bridge and state files are read and never written,
every non-GET request gets 405, and it holds no keys. The only network call it makes is the public
mark-price endpoint (`<base_url>/fapi/v1/premiumIndex`, default `https://www.binance.com`, Gate.io
fallback), and only while positions are open. It can run next to `grokdesk run`, on the same box or
on another machine that sees the desk directory (for example a synced or copied folder).

One command, from the repo root (macOS or Linux; needs Go 1.24+ and Node 22):

```bash
./ops/grok-desk/ui.sh --config ~/ahh-ops/grok-desk/desk.json
# or: GROKDESK_DIR=~/ahh-ops/grok-desk ./ops/grok-desk/ui.sh
# or: export GROKDESK_CONFIG=~/ahh-ops/grok-desk/desk.json; ./ops/grok-desk/ui.sh
```

Then open <http://127.0.0.1:8088/grokdesk>. The script builds `client/dist` (runs `npm ci` the
first time, and rebuilds when `client/src` is newer than the build), builds
`server/bin/grokdesk-ui` (a separate binary name, so it never replaces the desk's `bin/grokdesk` or
matches `keep_alive.sh`'s `pgrep`), then runs:

```bash
server/bin/grokdesk-ui serve --config <desk.json> --addr 127.0.0.1:8088 --static client/dist
```

Config lookup: `--config`, then `$GROKDESK_CONFIG`, then `$GROKDESK_DIR/desk.json`, then
`ops/grok-desk/desk.json`. Paths inside desk.json (`db_path`, `kill_file`, `strategy_file`) are
relative to the config file's directory, so pointing at a copied or synced desk folder just works.

| Flag | Default | Meaning |
|------|---------|---------|
| `--addr` | `127.0.0.1:8088` | Listen address. Use `:8088` to reach it from other machines on the LAN (there is no auth; the data is paper-only). |
| `--static` | empty | Built client to host. Without it, only the API is served. |
| `--live-marks` | `true` | Mark open positions to public mark prices. `--live-marks=false` uses the ledger mark from the last cycle. |
| `--mark-interval` | `5s` | Minimum time between mark-price fetches. |
| `--rebuild` | (ui.sh only) | Force a client rebuild. |

API (GET only):

- `GET /api/grokdesk/snapshot`: one JSON document with `account` (equity at live marks, cash,
  realized, unrealized, net, fees, funding, day PnL, peak and drawdown, win/loss), `status`
  (ledger state, kill file / ledger latch and reason, halt until and reason, last cycle and its
  age, `desk_stale`), `positions` (live mark, uPnL, ROE, SL/TP/liq, trailing, entry reason),
  `pending_entries`, `trades` (newest first), `equity_curve` (desk equity from each archived
  `requests/<id>.json`, the desk keeps the last 300, plus samples taken while serving),
  `realized_curve` (initial equity plus cumulative closed-trade PnL), `latest_request`,
  `latest_decision` (with `consumed`, `expired`, `for_latest_request`), `results` (tail of
  `results/log.jsonl`, newest first) and `result_counts`, `settings`, `hard_caps`, `strategy`,
  `marks`, and `files` (modification time of each source file).
- `GET /api/grokdesk/health`

The page polls the snapshot every 3 seconds (paused while the tab is hidden) and shows how long
ago it refreshed, when the desk last cycled, and the age of every source file. Banners appear when
the kill switch is on, entries are halted, the desk has missed two cycles, or the last cycle errored.

Client dev mode (hot reload): run `grokdesk serve --config ...` (API on :8088), then
`cd client && npm run dev` and open <http://localhost:5173/grokdesk>. Vite proxies `/api/grokdesk`
to `http://127.0.0.1:8088`; set `GROKDESK_API_URL` to point it elsewhere. The `/grokdesk` route
does not use the main dashboard's passkey gate, because it never talks to the trading server.

Tests: `cd server && go test ./grokdesk/ ./paper/` (`grokdesk/serve_test.go` covers the API,
live marks, kill/halt, the missing-ledger case, static hosting, and that serving leaves the desk
directory byte-for-byte unchanged).

## Box snapshot (Palm's running desks)

The files below `ops/grok-desk/` beyond the ones above are a snapshot of the paper desks running on Palm's box. Paths inside them (`/home/box/...`) are that machine's. `desk.json` here is the live box profile (`cycle_delay_sec` 3); start from `desk.example.json` on a fresh setup.

- Strategy (since 2026-12-04 14:01 ICT): `wick_combo_v3_fresh_scan` rule engine inside the desk (15m + 1h wick fade, 50/50 risk split, 6 slots; scanner re-ranked at every 15m close; leg A top 10, leg B top 20, 1h leg top 18). See `STRATEGY.md` (the routine writes HOLD only) and `OVERHAUL_PLAN.md`.
- HF paper desk (since 2026-12-04 15:09 ICT): a separate high-volume paper desk in `hf/` (ledger `hf/state/paper-hf.db`, about 230+ trades/day in backtest, expected to lose slowly). See `hf/README.md`. It does not touch the main desk.
- Research and backtests: `research/BACKTEST_REPORT.md`. Diagnostics: `bin/grokdesk rules-scan --config desk.json`.
- Live read-only UI: a Cloudflare Worker `grokdesk-ui` behind Cloudflare Access serves the built UI and answers `/api/grokdesk/snapshot` from a SQLite Durable Object. `cf-worker/pusher.py` reads the local `grokdesk serve` UI (127.0.0.1:8088) every 20 seconds and posts change-only snapshots (plus a 10-minute heartbeat) to the Worker's write-only `/ingest` with a bearer secret kept outside git. Start/stop: `cf-worker/run.sh start|stop|status`.
- UI source: `ui-v2/` (React 19 + Vite + Tailwind v4, shadcn-style primitives, Magic UI NumberTicker/BorderBeam, Aceternity Spotlight, motion, TradingView lightweight-charts v5, Recharts). Chart-first: an overlaid % race chart of all desks with a +100% goal line, per-desk cards, and per-desk equity/drawdown/per-trade charts with touch scrub. Mobile app shell (bottom tabs, desk switcher, safe areas, PWA manifest) and a two-pane layout for foldables (CSS viewport segments), landscape and desktop. Build: `cd ui-v2 && npm ci && npm run build` (writes `../ui-v2-static`), then `ACCESS_AUD=... cf-worker/make_deploy.py` and run the generated JS with the Cloudflare execute tool, then delete `cf-worker/deploy-js/`. The Worker serves `index.html` for `/grokdesk/all`, `/grokdesk/<id>` and `/grokdesk/versions`; the app only reads `/api/grokdesk/desks`, so the pusher/ingest contract is unchanged. Design notes: `research/ui/RESEARCH.md`.
- R8 research desks (since 2026-12-04 17:52 ICT, paper only): `desk4/` (cascade fade, 3% risk) and `desk5/` (pump fade, 2% risk) run on the small Python engine `pdesk/`. Start/stop with each desk's `keep_alive.sh`; status with `status.sh`. Research: `research/overhaul/r8/IDEAS.md`.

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
