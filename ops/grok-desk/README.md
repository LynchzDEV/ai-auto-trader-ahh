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
