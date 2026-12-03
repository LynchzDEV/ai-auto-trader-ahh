# Local-only fix (do not push from this box)

Paper `LoadRecent` used only spot `data-api.binance.vision` klines, then OKX, then Bybit.
Futures-only names like `1000PEPEUSDT` fail on the spot API (HTTP 400). OKX wants
`PEPE-USDT-SWAP` (different price units), and Bybit is HTTP 403 here. `fapi.binance.com`
is HTTP 451.

This box can read public USDT-M klines from `https://www.binance.com/fapi/v1/klines`.
Local changes in `server/feed/`:
- add `FapiWWW` recent source, after VisionREST so BTC/ETH paper still uses spot vision
- retry HTTP 418 in `getBytes` (intermittent bot check on that host)

Please port this in the cloud agent PR if meme paper should stay on 1000-prefixed perps.

## Added during the parameter search (local only, not pushed)
- server/cli/config.go: new config keys rsi_long_reclaim / rsi_short_reclaim (were hard-wired defaults 45/55).
- server/sim/report.go + walk.go: worst_trade_pnl / worst_trade_pct / worst_trade_symbol / worst_trade_reason in backtest reports.
- server/cmd/ahhsearch/: parameter-search harness (fixed-param replays over 9x40d windows + full span).
- server/cli: `status --json` accepted; relative db/cache/kill paths resolve against the config file directory.
- server/feed: FapiWWW recent source (www.binance.com/fapi) + retry on HTTP 418.
Search outputs: /home/box/ahh-ops/search/ (configs, results, analyze.py).

## Paper bar-close poll + decision logs (local only)
- server/cli/cli.go: `sleepUntilNext` now wakes at least every 60s and re-checks
  the next bar close+5s. A single multi-hour Timer can miss a close if the box
  is paused, rebooted, or restored mid-wait. Also logs tick start/done times.
- server/sim/session.go: paper mode writes one `decision` line per decided bar
  (symbol, bar time, ready/regime/signal, ADX/RSI/EMA/ATR/px, action, reason).
  Backtests leave DecisionLog nil, so they stay quiet.
- server/cli/cli.go: a LoadRecent failure on one symbol no longer aborts the
  whole paper tick; that symbol keeps its last_bars and is retried next tick.
- server/feed/http.go: 418/429/5xx retries increased (6 attempts, longer backoff).
