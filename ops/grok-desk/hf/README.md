# HF paper desk (grok-hf): high-volume test desk, PAPER ONLY

Started 2026-12-04 15:09 ICT at Palm's request ("its a paper money ... fire like 1000 trade"). It is separate from the main grok desk (`../desk.json`, `state/paper-grok.db`, wick_combo_v3_fresh_scan), which it does not touch. No API keys, no live exchange path: same paper ledger engine, own binary copy `server/bin/grokdesk-hf`.

## Files (all under grok-desk/hf/)
- `desk.json`: config. Ledger is `state/paper-hf.db`, kill file is `state/KILL`, logs are in `logs/desk.log` and `logs/keep_alive.log`.
- `keep_alive.sh start|stop|restart|status`: its own supervisor. It never touches the main desk.
- `status.sh`: JSON status (equity, positions, trades).
- The Worker page banner shows an "HF paper desk" line (pushed by `cf-worker/pusher.py`).

## What it trades (strategy hf_trend_wick_v1)
Universe: the hottest 20 USDT perps by the desk's plain hot score, re-ranked at every 15m close. Longs and shorts.
1. **T5_trend (5m, both sides):** a rule version of Palm's old 5m strategy, the "score 4/4" entry.
   - Entry: EMA9 vs EMA21 trend, close on the trend side of EMA9, RSI 50–75 for longs or 25–50 for shorts, MACD histogram in the trend direction, EMA cross ≤ 36 bars ago, not more than 5 ATR from EMA21, volume ≥ 0.4x.
   - Exits: stop beyond the 10-bar swing, clamped to 3–8%; target 3R (at least 3.5%); trailing from +1.5% at 0.8%; max hold 3 days.
   - In a downtrend it shorts.
2. **W5_wick_fade (5m, both):** wick ≥ 2.5 ATR, volume ≥ 4x, RSI ±10; stop 3 ATR, trailing at 1R/0.7R, max 4h.
3. **W15_wick_fade (15m, both):** the near-miss loose wick fade: wick ≥ 1.5 ATR, volume ≥ 2x, RSI ±10; same exits.

Sizing and limits:
- Risk is **0.10% of equity per trade**. With 1000 USDT that is about 1 USDT lost at the stop, a ~30–60 USDT position at 1x.
- Up to 20 positions: 16 on 5m and 4 on 15m. One per symbol.
- Fees 4 bps + slippage 8 bps per side; real funding.
- Daily loss halt 20%. **Kill switch at 60% drawdown**, which flattens and stops entries.

## Backtest (not live; research/overhaul/r5/hf.log, hfport2.log)
Setup: Apr–Nov 2026, hourly hot top-10 universe (the live desk uses the top 20, so expect more trades), 0.24% round-trip costs plus funding, per-symbol one position.
- About **230–285 trades a day**, roughly half shorts.
- **It loses money:**
  - −24% to −34% per month at 0.10% risk.
  - Both Apr–Jun and Jul–Nov run into the 60% kill within about 2–3 months.
  - The per-trade edge after costs is about −0.05 R for T5.
- Best and worst pieces:
  - The 15m loose wick fade was about break-even in Jul–Nov (−0.004 R).
  - The pure old-strategy breakout and pullback legs were worse, so they are not included.
- This desk is for volume and live behaviour, not for profit. The main desk is the money-making attempt.

## Stop, reset
- Stop new entries: `/home/box/ahh/server/bin/grokdesk-hf kill --config /home/box/ahh-ops/grok-desk/hf/desk.json` (writes hf/state/KILL). Open positions keep their stops and targets. Undo with `... unkill ...`.
- Stop the process entirely: `hf/keep_alive.sh stop` (open paper positions are then not managed until it starts again).
- Reset to 1000 USDT: run `hf/keep_alive.sh stop`, move `hf/state/paper-hf.db` and `hf/state/state.json` into a dated folder, then `hf/keep_alive.sh start`. Nothing resets automatically: after the 60% kill it stays stopped until reset.
- Do NOT use the main `../keep_alive.sh` for this desk. The two scripts only match their own processes.

Web: https://grokdesk.lynchz.dev/grokdesk/hf (behind Cloudflare Access, refreshes every 5 s).

## v2 (2026-12-04 16:14 ICT): hf_v2_sized
- Legs: T15_trend (15m EMA/RSI/MACD trend, stop 2×ATR clamped 1–8%, target 2R, no trailing, 3-day max hold) and W5_wick_fade (5m wick ≥2.5 ATR on ≥4× volume, stop 3 ATR, target 2R, no trailing, 8h max hold).
- Risk 0.5% of equity per trade (about $5 lost at the stop), max 5 open positions, auto leverage (usually 1–2x).
- Exit labels: trailing_stop, stop_loss, take_profit, rule_max_hold.
- Backtest, not live: OOS Jul–Nov −10.3% / DD 34%, about 16–20 trades a day. No high-count setup with a positive edge has been found. See research/CHANGELOG.md.

## v3 (2026-12-04 16:46 ICT): wick_v3_aggr_3pct
The HF desk now runs the main desk's wick v3 legs at 2× the risk: 3% per 15m trade, 2% per 1h trade, kill at 60% drawdown. Goal: +100% on the $1000 pool. Backtest, not live: OOS Jul–Nov +141%, DD 42%, +100% reached on day 42. Bootstrap: 85% chance of doubling within 150 days (median 64 days), 2.5% ruin. About 3–4 trades a day. Rollback: restore research/backup-20261204-hfv3/desk.json.v2.bak and run ./keep_alive.sh stop && ./keep_alive.sh start.

## Versions (since 2026-12-04 17:03 ICT)
Every run of the HF desk is a numbered version, recorded in `hf/versions/versions.json`. Each version stores its name, config (`versions/vN/desk.json`), start and end time, start and end equity, stats and trades (`versions/vN/trades.json`).
- Reset to 1000 USDT as a new version: `./version.py new --name "NAME" --reset`. This stops the desk, moves state/results/requests/decisions/logs into `versions/v<old>/ledger/`, starts a fresh ledger and starts the desk again.
- Redeploy: edit desk.json, then run `./keep_alive.sh stop && ./keep_alive.sh start` (or `restart`). `start` runs `version.py auto`, so a changed desk.json opens a new version on the same ledger. Open positions are kept.
- `./version.py status` lists all versions.
- The web page (/grokdesk/hf) shows the current version in a blue banner and a "Past versions" table with each version's trades.
