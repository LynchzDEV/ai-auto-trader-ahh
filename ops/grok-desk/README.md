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
  ./ui.sh [--config desk.json] [--addr :8088]   read-only live UI in the browser (see below)
  /home/box/ahh/server/bin/grokdesk status --json --config /home/box/ahh-ops/grok-desk/desk.json
  /home/box/ahh/server/bin/grokdesk kill|unkill --config ...   (unkill also clears drawdown latch; restart desk after)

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
