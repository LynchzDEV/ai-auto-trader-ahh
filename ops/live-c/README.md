# Desk C live runner (`grokdesk-live`)

> **REAL MONEY since 2026-12-07 17:26 ICT (10:26 UTC).** Palm ordered it in chat ("yes" to go live, "use all the 153 ish usdt"). `BINANCE_ENV=live`, orders on `fapi.binance.com`, `LIVE_GO` present, capital cap 153.6 USDT (whole real futures wallet, 153.63 at switch), hard kill 107.52 USDT (105/150 × cap), drawdown kill 45% from peak, strategy unchanged from the testnet run. The testnet keys are kept in `.env.testnet` (chmod 600); `.env` holds the live key. Backup before the switch: `archive/bak-20261207T1026-golive`.

Runs the paper **fast** desk's rules (High Risk + Frequent (wide): 5m wick-fade, 3% risk, 10 slots) against a real
Binance USDT-M futures account, capped at **153.6 USDT** (code hard ceiling `LiveHardCapitalCapUSDT` = 160; was 150 until Dec 7 2026). Code: `server/grokdesk/live_*.go`, `server/cmd/grokdesk-live`.
The paper binary (`cmd/grokdesk`) is untouched: it still has no key and no order path.

## How it works
The desk runs exactly like paper (signals, sizing, stops, holds, daily halt, drawdown) on a *shadow* paper ledger.
The live layer mirrors that book on the exchange: market entry, exchange-side STOP_MARKET and TAKE_PROFIT_MARKET
(close-position, last-price trigger), reduce-only market close on every paper exit, and reconciliation (an exchange
stop that fired is booked on the shadow ledger at the real exit price). Real fills, fees and realized PnL go to
`logs/live-orders.jsonl`; `state/live-status.json` is the monitor file.

## Hard limits (code, not just config)
- capital = min(futures margin balance at first start, live.capital_cap_usdt ≤ 160); sizes scale down if shadow equity is above the cap
- margin budget: sum of initial margins of open positions must stay inside capital × (1 − free_margin_pct), with free_margin_pct at least 15. Enforced against the capital cap (and current runner equity if lower), never against the exchange wallet (a 4,624 USDT testnet balance does not loosen it). A new entry that does not fit first raises leverage up to min(10, exchange bracket max) to cut margin, then scales qty down (still above min notional × 1.02); otherwise it is skipped (`skipped_margin`) and the shadow ledger does not book it. Other skip codes: `skipped_min_notional`, `skipped_testnet_symbol`. Logged per desk to the runner log and `logs/live-orders.jsonl`.
- hard kill when runner equity (capital + account margin-balance change) <= 70% of capital (107.52 USDT on the 153.6 live cap; 105 on the old 150 testnet cap): flatten, cancel, write `state/KILL` and `state/LIVE_STOPPED`, exit 0 (stays down)
- ISOLATED margin set per symbol, leverage <= min(paper leverage, 10, exchange bracket)
- order qty floored to LOT_SIZE step, skipped (never upsized) below minQty / MIN_NOTIONAL (x1.02) / above max market qty
- entry stop failure => position closed at once; take-profit failure => warning only (desk closes at target itself)
- 418/429 = final: shared ban file written, runner stops (`LIVE_STOPPED`), no retries; no request is sent while the ban file is active
- all mutating requests pass `LiveGate` in the HTTP client: `DRY_RUN` must be exactly `0`; on `BINANCE_ENV=live` entries/stops/leverage also need `/home/desk/LIVE_GO`. Reduce-only closes and stop cancels need only `DRY_RUN=0` so removing LIVE_GO pauses entries without stranding a position. On `testnet` (fake money) LIVE_GO is not required.
- one-way mode, single-asset mode and "no foreign positions" are checked at start; trailing/trend legs are refused
- `state/KILL` file: closes everything and stops within ~15s. Never reads/prints keys; errors are scrubbed of signed URLs.

## Modes
| mode | how | orders |
|---|---|---|
| DRY_RUN (default) | `runtime.env` `DRY_RUN=1` | none; logs would-be orders to `logs/live-orders.jsonl`; no key read |
| TESTNET | `ctl.sh testnet` (`DRY_RUN=0`, `BINANCE_ENV=testnet`) | real orders on Binance futures demo (`demo-fapi.binance.com`), fake money |
| LIVE | `ctl.sh golive I-UNDERSTAND-REAL-MONEY` (`DRY_RUN=0`, `BINANCE_ENV=live`, `LIVE_GO`) | REAL MONEY |

Signals always come from real production market data (`fapi.binance.com`). On testnet the entry is sized from the testnet
mark and the stop/target keep their relative distances (testnet prices differ; symbols missing there are skipped).

## Server layout (`/home/desk/grokdesk`)
`grokdesk-live` binary, `live-c.json`, `palm-strategy.json`, `runtime.env` (DRY_RUN etc.), `.env` (keys, chmod 600, not in git),
`.env.example`, `ctl.sh`, `state/`, `logs/`; unit `/etc/systemd/system/grokdesk-live.service` (user `desk`).
Build: `cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o grokdesk-live ./cmd/grokdesk-live`.

## ctl.sh (as root)
`status | logs [n] | orders [n] | check | testorder [SYMBOL] | testnet | golive <phrase> | pause | resume | flatten | stop | restart | dryrun | clear-stop | reset-state`

Switch to testnet and verify: fill `.env` (BINANCE_ENV=testnet + demo key from demo.binance.com), `chmod 600 .env`, then
`ctl.sh testorder` (one tiny order through entry, stop, take-profit, close, cancel; ends with `TESTNET SMOKE OK`), then `ctl.sh testnet`.

## Dashboard
The box pulls `ctl.sh snapshot` over SSH (no keys leave the server; no ingest token is stored on Vultr) and serves it at `127.0.0.1:8100` for the existing pusher. It appears on grokdesk.lynchz.dev as **REAL: High Risk + Frequent (testnet)** or **(LIVE)** when `BINANCE_ENV=live`, in a separate "Real-money test" section that is not part of the paper standings or the combined paper total. Read-only; no controls.
