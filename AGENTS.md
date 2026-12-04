# AGENTS.md

This file is for a human or a coding agent setting the project up from a fresh clone. Commands and flags below are the ones in this tree. Paper trading is the default. Live Binance orders stay off unless someone sets `LIVE_TRADING=true` and supplies real API keys. Never commit secrets.

## What this is

Passive Income Ahh is a Go backend plus a React client for Binance USDT-M futures. Two different loops live in the same module (`server/go.mod`, module `auto-trader-ahh`):

1. **HTTP server** (`server/main.go`). With no arguments, or with `serve`, it listens for the dashboard, stores traders and strategies in SQLite, and can call OpenRouter and the Binance futures API. Order and leverage mutations are refused unless `LIVE_TRADING=true`.
2. **Paper desks** (no exchange keys). `server/bin/ahh` replays a rules strategy (EMA, RSI reclaim, ADX, ATR stop and target) against public candles and writes a SQLite ledger. `server/bin/grokdesk` is a separate paper desk: it writes a market request file and waits for an external decider to write a decision file. It has no order path. On startup it unsets `LIVE_TRADING`, `BINANCE_API_KEY`, `BINANCE_SECRET_KEY`, and `OPENROUTER_API_KEY`.

The client (`client/`) is a Vite + React + TypeScript dashboard. It is not required to run a paper desk.

## Safety

- Paper is the default. `setup.sh` and `ahh setup` do not ask for an exchange key.
- `LIVE_TRADING` must be the exact string `true` before `server/exchange` will send an order, a cancel, or a leverage change. Any other value, including unset, keeps those calls refused. See `liveOrdersEnabled` in `server/exchange/binance.go`.
- Do not export `LIVE_TRADING`, `BINANCE_API_KEY`, or `BINANCE_SECRET_KEY` when starting a paper desk. The ops scripts `unset` those variables before launching the process. `grokdesk` unsets them again in its own process.
- `BINANCE_TESTNET` defaults to `true` in `server/config/config.go`. Setting it to `false` makes the HTTP server require `ACCESS_PASSKEY` of at least 32 characters and is the production-mode switch for that server. It is not a substitute for `LIVE_TRADING`.
- Config files in git (`server/paper.example.json`, `server/paper-meme.json`, `ops/grok-desk/desk.json`, `ops/grok-desk/desk.example.json`, `ops/grok-desk/palm-strategy.json`) contain no API keys. Do not add keys to them. Keys belong in an untracked `.env`.
- Do not commit `server/paper.json`, `server/.env`, `.env`, SQLite ledgers, `server/bin/`, or grok-desk runtime files (`requests/`, `decisions/`, `results/`, `state/`, `logs/`).
- A `KILL` file stops new entries. For `ahh`, the next paper tick also flattens. For `grokdesk`, `kill` writes the file and the desk refuses entries until `unkill` and a restart. Unkill on grokdesk also clears the ledger latch and resets the drawdown peak.

## Prerequisites

| Tool | Version in this repo | Notes |
|------|----------------------|--------|
| Go | 1.24.0 (`server/go.mod`) | CI uses `1.24.x` (`.github/workflows/test.yml`). `server/Dockerfile` uses `golang:1.24-alpine`. Go 1.22 or newer can download 1.24 with `GOTOOLCHAIN=auto` (verified on this host: local `go1.22.2` fetched `go1.24.0`). |
| Python | 3 | Ops helpers (`ops/grok-desk/brief.py`, `write_decision.py`, `ops/scout_meme.py`). No extra packages. |
| Node.js | 22 | `client/Dockerfile` uses `node:22-alpine`. `client/package.json` does not set `engines`. `npm run dev` is Vite 7. |
| Docker | optional | Not required for paper mode. `docker` was not installed on the host that checked the Go commands. |

SQLite is `modernc.org/sqlite`. The server image builds with `CGO_ENABLED=0`. A C compiler is not required.

## Clone and build

```bash
git clone https://github.com/LynchzDEV/ai-auto-trader-ahh.git
cd ai-auto-trader-ahh
./setup.sh
```

`setup.sh` creates `server/data/cache`, copies `server/paper.example.json` to `server/paper.json` when that file is missing, and builds `server/bin/ahh` with `go build -o bin/ahh .` from `server/`.

The same binaries, built and run from `server/` on this host:

```bash
cd server
go build -o bin/ahh .
go build -o bin/grokdesk ./cmd/grokdesk
go build -o bin/ahhsearch ./cmd/ahhsearch
go build -o bin/inspectbars ./cmd/inspectbars
```

`./bin/ahh help` prints `usage: ahh <setup|status|paper|backtest|kill|unkill|serve>`. `grokdesk` with no arguments prints `usage: grokdesk <run|once|status|rules-scan|serve|kill|unkill> --config desk.json` and exits 2.

`go test ./...` from `server/` is the CI test command. It passed on this host after the toolchain download (see Tests).

## Run a paper desk

From `server/`, after `./setup.sh` or `./bin/ahh setup`:

```bash
./bin/ahh status
./bin/ahh paper --once
./bin/ahh paper
./bin/ahh kill
./bin/ahh unkill
```

`status` always prints JSON (`equity`, `realized_pnl`, `unrealized_pnl`, `positions`, `killed`, `halted`, `kill_switch_file`, and the other fields on `paper.Status` in `server/paper/store.go`). `--json` is accepted and changes nothing.

`paper` loops on the config interval. Each wait is capped at 60 seconds so a suspended host still notices a bar close. A decision is made 5 seconds after the bar close. The first tick only anchors `last_bars`; the next closed bar is the first decision. `--once` processes at most one new closed bar and exits. `--mode` is `rules` (default), `llm`, `debate`, or `replay`. `--debate` sets mode to `debate`.

Rules mode does not call a model. `llm` and `debate` need `OPENROUTER_API_KEY` in the environment. Debate also needs at least two entries in `models` in the config file. The model is called only after a rules trigger (a rules entry or a regime change) and only while today's estimated spend is under `llm_daily_budget_usd`.

Default config file is `paper.json` in the current working directory when `--config` is omitted and that file exists. Otherwise built-in defaults from `DefaultConfig` in `server/cli/config.go` are used (BTCUSDT and ETHUSDT, 1h, 10000 equity, rules mode). Relative `db_path`, `cache_dir`, and `kill_file` are resolved against the config file's directory.

```bash
./bin/ahh status --config paper.json
./bin/ahh paper --config paper-meme.json
./bin/ahh status --config paper-meme.json
```

`paper-meme.json` is a second rules desk (its own `db_path` `data/paper-meme.db` and `kill_file` `data/KILL-meme`). It does not share the main ledger. `kill` / `unkill` take the same `--config`.

`./bin/ahh serve` (or `./bin/ahh` with no subcommand, or `go run .` from `server/`) starts the HTTP API on `API_PORT` (default `8080`). That process loads `server/.env` via `godotenv` because the working directory is `server/`. It still will not place Binance orders unless `LIVE_TRADING=true`.

`paper --once` on a fresh `paper.json` was run on this host. It reached public market data (details under Market data). The first tick anchors and does not open a trade.

## Configuration

### Paper file (`server/paper.example.json`)

Copy the example. `server/paper.json` is gitignored.

| Field | Role |
|-------|------|
| `symbols` | USDT-M symbols. Default `BTCUSDT`, `ETHUSDT`. |
| `interval` | Candle interval passed to the feed (`1h` in the example, `4h` in `paper-meme.json`). |
| `initial_equity` | Starting paper cash. |
| `leverage`, `position_pct` | Rules-entry size. `max_leverage` is the cap. |
| `fee_bps`, `slippage_bps` | Taker fee and adverse slippage, in basis points, charged by the paper broker. |
| `max_position_pct`, `max_open_positions`, `daily_loss_pct`, `min_risk_reward`, `min_notional` | Risk limits. Daily loss blocks new entries for the UTC day. |
| `decision_mode` | `rules`, `llm`, `debate`, or `replay`. |
| `llm_daily_budget_usd`, `llm_cost_per_call_usd` | Budget gate. Ignored for spend when mode is `rules`. |
| `model`, `models` | OpenRouter model ids. Debate needs two or more `models`. |
| `db_path`, `cache_dir`, `kill_file` | Ledger, candle cache, kill switch. |
| `ema_fast`, `ema_slow`, `adx_min`, `atr_stop_mult`, `atr_take_mult` | Rules parameters. |
| `rsi_long_reclaim`, `rsi_short_reclaim` | Optional. Zero uses the rules package defaults. |

### Environment variables (HTTP server only)

`config.Load` reads the process environment and a `.env` in the process working directory. The checked-in template is the repo-root `.env.example`, not `server/.env.example` (that file does not exist). For `cd server && ./bin/ahh serve`, copy it to `server/.env`. Docker Compose reads a `.env` next to `docker-compose.yml` for `${...}` substitution. Neither file should be committed.

| Variable | Default in `config.Load` | Used by |
|----------|--------------------------|---------|
| `OPENROUTER_API_KEY` | empty | HTTP traders, and paper modes `llm` / `debate`. Not required for `rules` or grokdesk. |
| `OPENROUTER_MODEL` | `deepseek/deepseek-v3.2` | HTTP server AI default. |
| `BINANCE_API_KEY`, `BINANCE_SECRET_KEY` | empty | Signed Binance calls from the HTTP server. Paper desks do not read them. |
| `BINANCE_TESTNET` | `true` | HTTP server endpoint selection. `false` requires a long `ACCESS_PASSKEY`. |
| `LIVE_TRADING` | unset (treated as off) | Must be `true` or order placement stays disabled. |
| `API_PORT` | `8080` | HTTP listen port. |
| `ACCESS_PASSKEY` | empty | Dashboard gate. Minimum 32 characters when set. Required when `BINANCE_TESTNET=false`. |
| `ALLOWED_ORIGINS` | `http://localhost:3000` | CORS, comma-separated. |
| `LEVERAGE` | `5` | HTTP server default leverage. |
| `MAX_POSITION_PCT` | `10` | HTTP server default. |
| `TRADING_INTERVAL` | `5` | HTTP server cycle, minutes. |
| `COINANK_API_KEY` | empty | Optional OI ranking. |
| `LUNARCRUSH_API_KEY` | empty | Optional. Read in `server/trader/engine.go` only when set. |

Client dev reads `client/.env` (`client/.env.example`). `npm run dev` calls `http://localhost:8080/api`. A production build uses relative `/api` (`client/src/lib/api.ts`). Vite's dev port is the tool default (5173); `vite.config.ts` does not set `server.port`.

### Docker Compose

`docker-compose.yml` runs two prebuilt images, `lynchz/trader-ahh-server:latest` and `lynchz/trader-ahh-client:latest`. It has no `build:` key, so `docker compose up --build` does not compile this checkout. The client service publishes host port **80**. The server service only `expose`s 8080 on the compose network. `client/nginx.conf` proxies `/api` to `http://server:8080`. Open `http://localhost/` for the dashboard image, not port 5173. Port 5173 is `npm run dev`.

Local image build is `server/Dockerfile` and `client/Dockerfile`. Those files were not executed here because Docker is not installed on the verification host.

## Grok desk (file bridge)

Code: `server/grokdesk/` and `server/cmd/grokdesk`. The process never calls an LLM API and never holds exchange keys.

Config: `ops/grok-desk/desk.json` (the scripts' default) or a copy of `ops/grok-desk/desk.example.json`. `strategy_file` points at `palm-strategy.json` in the same directory. The desk reads that file's `config.coin_source`, `config.indicators`, `config.risk_control`, `config.custom_prompt`, and smart-find fields. Other keys in the strategy file are ignored. `settings_defaults` is merged on every load and **rejects unknown keys**. Unknown keys at the top level of `desk.json` are ignored by `encoding/json`.

Optional `rules` (`grokdesk.RulesConfig` in `server/grokdesk/rules.go`) is a mechanical entry engine inside the desk. With `rules.enabled` true it scans the scanner's top symbols at each rule bar close (`5m`, `15m`, or `1h` per leg) and opens paper positions itself. Leg kinds are `wick` (wick fade, the default) and `trend`. Per-leg `risk_pct`, `top_n`, and `interval`, plus `max_open` and `stale_secs` per interval, are optional. `scanner.score_mode` `plain` ranks by range, change, and volume only. `desk.example.json` has no `rules` block, so the example desk stays decider-only. `ops/grok-desk/desk.json` is the box profile and enables rules.

Paths in the config are relative to the config file's directory (`ops_dir` overrides that). Defaults if omitted: `state/paper-grok.db`, `state/KILL`, equity 1000, fee 4 bps, slippage 8 bps, cycle 5 minutes, delay 8 seconds, decision TTL 12 minutes, `base_url` `https://www.binance.com`.

Hard caps in `caps` cannot be raised by a decision file. The example uses max leverage 20, max position 50% of equity as margin, 4 positions, 25% risk per trade, 20% daily loss, 40% max drawdown.

The compiled default for `--config` is `/home/box/ahh-ops/grok-desk/desk.json`. That path does not exist on a fresh clone. Always pass `--config`.

```bash
cd server
./bin/grokdesk status --config ../ops/grok-desk/desk.json
./bin/grokdesk once --config ../ops/grok-desk/desk.json
./bin/grokdesk run --config ../ops/grok-desk/desk.json
./bin/grokdesk rules-scan --config ../ops/grok-desk/desk.json
./bin/grokdesk kill --config ../ops/grok-desk/desk.json
./bin/grokdesk unkill --config ../ops/grok-desk/desk.json
```

`status` is always JSON. `run` loops. `once` runs a single cycle. `rules-scan` opens the desk read-only and prints the current rule signals as JSON. `serve` is a read-only browser UI and JSON API over the desk directory (`ops/grok-desk/ui.sh` builds and starts it; see `ops/grok-desk/README.md`). `unkill` prints that the kill file, ledger latch, and drawdown peak were cleared and that a running desk must be restarted.

### Files the desk and the decider share

All of these live under the desk directory (`ops_dir`):

| Path | Who writes it | Cadence |
|------|----------------|---------|
| `requests/latest.json` and `requests/<id>.json` | desk | every cycle: next boundary of `cycle_minutes`, plus `cycle_delay_sec` (5 minutes + 8 seconds in the example) |
| `decisions/latest.json` | external decider | desk polls every 5 seconds |
| `results/latest.json` | desk | one object per decision (`executed`, `rejected`, `ignored`, `pending`, `noop`) |
| `state/state.json` | desk | settings, scanner, pending entries, recent results |
| `state/paper-grok.db` | desk | paper ledger (positions, trades, equity) |
| `state/KILL` | `grokdesk kill` or a human | presence refuses entries |
| `logs/` | created on open | the keep-alive script writes `logs/desk.log` and `logs/keep_alive.log` |

`requests/latest.json` uses schema `grokdesk.request.v1`. It includes `request_id`, `created_at`, `expires_at`, `paper_only: true`, account `desk`, live `settings`, `hard_caps`, open `positions`, `candidates` (5m and 15m indicators, funding, open interest, entry-safety notes), the scanner ranking, recent trades, and a `response_schema` example. The human-readable rules are inside that JSON (`rules`), generated in `server/grokdesk/request.go`. Read them from the request. Do not trust a copy in this document over the file the desk just wrote.

A decision file (`decisions/latest.json`):

```json
{
  "request_id": "the id from requests/latest.json",
  "decided_at": "2026-12-03T16:00:00Z",
  "expires_at": "2026-12-03T16:10:00Z",
  "decisions": [
    {
      "symbol": "BTCUSDT",
      "action": "LONG",
      "confidence": 80,
      "leverage": 5,
      "size_pct": 10,
      "sl_pct": 2,
      "tp_pct": 6,
      "reason": "why"
    }
  ]
}
```

Actions are `LONG`, `SHORT`, `CLOSE`, and `HOLD`. `size_pct` is margin as a percent of equity, not notional. Stop loss is mandatory (`sl_pct` or absolute `sl`). Take profit is mandatory unless `trailing` is set (`activate_pct`, `distance_pct`). The desk accepts the decision only when `request_id` is the latest request, or one of the previous `accept_prev_requests` ids (1 in the example), and `expires_at` is still in the future. TTL is clamped to `caps.max_decision_ttl_mins` (30). Optional top-level `settings` retunes knobs inside the caps. Optional `watch` (up to 4 symbols) adds symbols to later requests for 6 hours.

`write_decision.py` checks those constraints before it replaces `decisions/latest.json` and archives a copy. Use it instead of hand-writing JSON.

## Ops scripts

Scripts resolve paths from their own location. A checkout of this repo works without `/home/box/...`. Override with environment variables when the binary or the config lives somewhere else.

| Script | What it does | Overrides |
|--------|----------------|-----------|
| `ops/grok-desk/keep_alive.sh` | `start` (default), `stop`, `restart`, `status`. `restart` runs `go build -o "$BIN" ./cmd/grokdesk` in the server directory. The supervisor restarts the desk if the process is gone. It unsets live-trading variables before launch. | `AHH_SERVER`, `GROKDESK_OPS`, `GROKDESK_CONFIG`, `GROKDESK_BIN`, `GROKDESK_LOG`, `GROKDESK_KEEPALIVE` |
| `ops/grok-desk/brief.sh` | Runs `brief.py` in the same directory. Args: `--sym SYMBOL`, `--rules`, `--json`. | none (reads `requests/latest.json` beside the script) |
| `ops/grok-desk/status.sh` | `grokdesk status --json --config ...` | `AHH_SERVER`, `GROKDESK_BIN`, `GROKDESK_OPS`, `GROKDESK_CONFIG` |
| `ops/grok-desk/write_decision.py` | Validates and writes `decisions/latest.json`. | none (directory of the script) |
| `ops/keep_alive.sh` | Supervisor for `ahh paper` on `server/paper.json`. `start` or `stop` only. | `AHH_OPS`, `AHH_SERVER`, `AHH_PAPER_CONFIG`, `AHH_BIN`, `AHH_LOG`, `AHH_KEEPALIVE` |
| `ops/keep_alive_meme.sh` | Same for `paper-meme.json`, plus a scout every 4 hours. `start`, `stop`, or `scout`. Does not signal the main desk's process. | `AHH_OPS`, `AHH_SERVER`, `AHH_MEME_CONFIG`, `AHH_BIN`, `AHH_LOG` |
| `ops/status_both.sh` | JSON status of the main paper config and the meme config. | `AHH_SERVER`, `AHH_BIN`, `AHH_PAPER_CONFIG`, `AHH_MEME_CONFIG` |
| `ops/scout_meme.py` | Reads public futures tickers, picks symbols, and writes `paper-meme.json` unless `--dry-run` is set. `--apply` is accepted and does not change that behavior. It never changes `db_path`. It writes `meme.reload` when the symbol list changes; the meme supervisor restarts only the meme process. | `AHH_OPS`, `AHH_SERVER`, `AHH_FAPI_BASE` (default `https://www.binance.com`) |

```bash
# grok desk, from anywhere
./ops/grok-desk/keep_alive.sh start
./ops/grok-desk/brief.sh
./ops/grok-desk/write_decision.py --hold --dry
./ops/grok-desk/status.sh
./ops/grok-desk/keep_alive.sh stop

# rules desks (build bin/ahh first)
./ops/keep_alive.sh start
./ops/status_both.sh
./ops/keep_alive_meme.sh scout
./ops/keep_alive.sh stop
./ops/keep_alive_meme.sh stop
```

`write_decision.py` needs `requests/latest.json`, which appears after a `grokdesk` cycle. `--hold` writes a `HOLD` decision. `--dec` takes `SYM|LONG|conf=80|lev=10|size=20|sl=3|tp=12|trail=2/1|reason=text` (also `SHORT`, `CLOSE`). `--json FILE` or `--json -` loads a full file. `--settings` and `--watch` match the decision schema. `--ttl` is minutes from now (default 10, clamped to 1..30 by the script). `--wait SEC` polls `results/latest.json`. `--dry` validates and does not write.

`server/cmd/inspectbars` prints the latest closed bars for a paper config. With no arguments its default paths are `/home/box/ahh/server/paper.json` and `paper-meme.json`. Pass real paths: `go run ./cmd/inspectbars paper.json`.

`server/cmd/ahhsearch` reads a JSON array of parameter objects on stdin and replays them. Flags: `--symbols` (default `BTCUSDT,ETHUSDT`), `--start` (`YYYY-MM-DD`, default `2025-12-01`), `--fee`, `--slip`, `--workers`, `--cache`, `--windows`, `--window-days`. It only downloads public candle history.

## Market data

`fapi.binance.com` is the signed futures host in `server/exchange/binance.go` (`BinanceMainnetURL`). From some regions that host returns **HTTP 451**. Paper mode and grokdesk do not use it.

Historical candles (`server/feed/history.go`, `DefaultCandleSources`), first success wins per month:

1. `https://data.binance.vision/data/futures/um/monthly/klines/...` (USDT-M archive)
2. `https://data.binance.vision/data/spot/monthly/klines/...`
3. `https://data-api.binance.vision/api/v3/klines`
4. OKX public swap candles (`https://www.okx.com`)
5. Bybit public linear klines (often HTTP 403 from CloudFront in blocked regions; still last in the list)

Recent bars for `ahh paper` (`DefaultRecentSources`): vision REST, then `https://www.binance.com/fapi/v1/klines` (`FapiWWW`), then OKX, then Bybit. Futures-only names such as `1000PEPEUSDT` fail on the spot vision API and are expected to come from `www.binance.com/fapi/v1`.

Funding history uses the vision futures funding zip, then OKX.

Grokdesk's `base_url` (default `https://www.binance.com`) is prefixed onto `/fapi/v1/klines`, `/fapi/v1/premiumIndex`, `/fapi/v1/ticker/24hr`, and `/futures/data/openInterestHist`. HTTP 418 and 429 are retried. After retries are exhausted, klines and tickers fall back to Gate.io USDT futures at `https://api.gateio.ws/api/v4` for 90 seconds. The meme scout uses the same `www.binance.com/fapi/v1` host plus CoinGecko's meme-token category.

On this host:

- `./bin/ahh paper --once` loaded BTCUSDT and ETHUSDT recent bars from `binance-vision-rest`. The funding window used `binance-vision-futures` for the complete month and `binance-vision-rest` for the partial current month. The first tick anchored and did not open a trade. Equity stayed at 10000.
- `./bin/grokdesk once --config ../ops/grok-desk/desk.example.json` finished one cycle (scanner selected 11 symbols, equity 1000) and wrote `requests/latest.json`. `desk.example.json` and `desk.json` sit in the same directory and both use `state/paper-grok.db`, so they share one ledger.
- `./bin/ahh backtest --from 2024-12-01 --to 2024-12-31 --symbols BTCUSDT` printed JSON. Candles and funding were `binance-vision-futures`.
- `GET https://fapi.binance.com/fapi/v1/ping` returned **HTTP 451**. `GET https://www.binance.com/fapi/v1/ping` returned **HTTP 200**. A `data.binance.vision` monthly kline zip URL returned **HTTP 200**.

## Tests and backtests

```bash
cd server
go test ./...
```

That is the only test step in `.github/workflows/test.yml`. Packages that printed `ok` on this host: `cli`, `debate`, `decision`, `exchange`, `feed`, `gate`, `grokdesk`, `intel`, `market`, `paper`, `provider/coinank`, `rules`, `sim`, and `trader`. No API keys are required.

Backtests use the same rules loop as paper mode. They download history into `cache_dir` and print JSON (net PnL, drawdown, win rate, trades, Sharpe, buy-and-hold). Open positions are flattened at the last close. If a bar hits both stop and target, the stop is used. Default window is the previous 24 complete months. A losing JSON result is still a successful command.

```bash
cd server
./bin/ahh backtest --config paper.json
./bin/ahh backtest --from 2024-12-01 --to 2024-12-31 --symbols BTCUSDT
./bin/ahh backtest --from 2024-12-01 --to 2025-06-01 --walk-forward --train-days 180 --test-days 60
```

`--mode rules` does not call an LLM. Walk-forward selects ADX and ATR-stop settings on the train window and locks them for the next test window. The full default window is a large download. The command above with `--from` / `--to` is the shape that was checked: `./bin/ahh backtest --from 2024-12-01 --to 2024-12-31 --symbols BTCUSDT` completed and printed a JSON report, using `binance-vision-futures` for candles and funding.

The in-process backtest API (`POST /api/backtest/start`) is a different engine (`server/backtest`) used by the dashboard. It is not `ahh backtest`.

Client checks, when Node dependencies are installed:

```bash
cd client
npm install
npm run lint
npm run build
```

On this host `npm install` succeeded, `npm run lint` exited 1 with 63 existing eslint errors and 15 warnings (unused vars, `any`, react-hooks, react-refresh), and `npm run build` (`tsc -b && vite build`) completed. Lint is not part of `.github/workflows/test.yml`.

## Repository layout

```
AGENTS.md                 this file
setup.sh                  paper-mode build and paper.json copy
docker-compose.yml        prebuilt server + client images
.env.example              HTTP server env template (no secrets)
server/
  main.go                 HTTP server, or a paper subcommand
  cmd/grokdesk            file-bridge paper desk
  cmd/ahhsearch           parameter search over public history
  cmd/inspectbars         print recent closed bars for a paper config
  cli/                    ahh setup|status|paper|backtest|kill|unkill
  paper/                  paper broker, risk limits, SQLite ledger
  feed/                   vision, www.binance.com/fapi, OKX, Bybit
  rules/                  EMA / RSI / ADX / ATR strategy
  sim/                    paper and backtest session
  gate/                   LLM trigger and daily budget
  grokdesk/               request, decision, scanner, safety
  exchange/               Binance client; live orders behind LIVE_TRADING
  api/ trader/ decision/ debate/ market/ store/   dashboard backend
  paper.example.json      safe paper profile
  paper-meme.json         second rules desk
  Dockerfile              golang:1.24-alpine, CGO_ENABLED=0
client/                   Vite React dashboard (React 19)
ops/                      keep-alive, status, meme scout
ops/grok-desk/            desk.json, strategy export, brief, write_decision
```

`server/bin/` is gitignored build output. The HTTP stack is `net/http` in `server/api`. The image build sets `CGO_ENABLED=0`.

## Conventions for agents

- Change behavior only when the task asks for it. For a docs-only task, do not retune strategy numbers or caps.
- Read the flag set in `server/cli/cli.go` and `server/cmd/grokdesk/main.go` before telling someone to run a command. Do not add flags those files do not parse.
- Paper and backtests must stay runnable with no API keys. Do not make `OPENROUTER_API_KEY` or Binance keys required on the `rules` path.
- Do not set `LIVE_TRADING` in scripts, examples, or tests. Tests that need the guard use `t.Setenv` locally (`server/exchange/live_guard_test.go`).
- Keep sample JSON free of credentials. `settings_defaults` must use keys on `grokdesk.Settings`. A typo there makes `grokdesk` refuse to start.
- Format Go with `gofmt`. The module path is `auto-trader-ahh`.
- New runtime files under `ops/grok-desk/` (`requests`, `decisions`, `results`, `state`, `logs`) are gitignored. Do not force-add them.
- The HTTP API and the paper CLI are separate. Dashboard endpoints are registered in `server/api`. `ahh backtest` does not go through that API.
- When market data fails, record the HTTP status and which source in `server/feed` or `server/grokdesk` failed. Do not switch paper mode onto `fapi.binance.com` without a fallback. That host is geo-blocked for some cloud regions.
