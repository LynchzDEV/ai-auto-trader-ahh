# grok desk changelog

## 2026-12-07 19:31 ICT: last-5-coins scan ticker on every desk card and focus page (Palm asked to see the desk working)
- Each desk now keeps a last-20 ring of scanned coins (`status.last_scans` / `state/last_scans.json`): UTC time, symbol, leg (`1m roll` / `5m rules` / `15m rules`), and result (`no signal` / `signal` / `skipped: …`). The pusher forwards it and includes it in the change hash so the page updates on the existing 20s poll.
- live-c runner (Go): rules + 1m roll record each coin; the UI snapshot includes the ring. Paper Go desks (main, hf, fast, w5): same ring from the rules scan. Paper pdesk desks (desk4–desk10): engine.py 15m cycle and engine_roll.py minute scan record the same shape.
- Dashboard: scrolling last-5 ticker and a “last scan X s ago” line with a pulsing green dot (amber if over 2 min, red if over 6) on the real-money box, every paper desk card, standings rows, and each desk focus/detail page (card immediately above Open positions). Times shown in Asia/Bangkok.
- After a runner restart the last 5 coins in the ring were often “skipped: no closed minute” (history still backfilling, lower-ranked coins last in the list). The ticker now prefers signals and evaluated “no signal” coins from the latest scan so a warmup skip is not what you see first. This is what looked like “the test failed” on the live-c focus page; it was not a failed order test (testorder was not run on the real account).
- Built on top of pass 29 (ea21405): ALL-leg risk x0.75 and mirror.size_mult 0.75 are kept. No live-c restart for this UI deploy (desk already LIVE with that config).
- Does not place or cancel orders, flatten, or touch `.env`, keys, LIVE_GO, KILL or STOPPED.


## 2026-12-07 17:26 ICT: live-c switched from TESTNET to REAL MONEY (Palm ordered it in chat)
- Palm, 17:21 ICT: "yes" to "say go live with real money", then "use all the 153 ish usdt". Live key (futures only, withdrawals OFF, checked via apiRestrictions) moved to the Vultr server's `.env` over ssh stdin; testnet key kept in `.env.testnet`.
- Read-only check before switching: auth OK, USDT-M futures wallet 153.63 USDT, one-way mode, 0 positions. The account was in Multi-Assets mode; switched to single-asset mode (the runner requires it; isolated margin does not work in Multi-Assets mode). Wallet holds only USDT.
- Testnet book flattened first with `ctl.sh flatten` (B2 +0.07, GUSDT +1.19, SAPIEN +1.64 fake USDT; testnet runner equity 172.37 at the end, from 150 on Dec 6). Testnet state archived by `ctl.sh golive` (reset-state); nothing carried over to real.
- Config: initial_equity / live.capital_cap_usdt 153.6, live.kill_equity_usdt 107.52 (105/150 × cap), caps.max_drawdown_pct 45, strict 2x, BTC-7d half-size longs, roll W15/W60 (w6), H+F mirror + desk10 legs all unchanged. Code: `LiveHardCapitalCapUSDT` 150 -> 160. Real exchangeInfo is the order host now, so listing checks use real Binance; the testnet price-divergence check only runs on testnet.
- Started via `ctl.sh golive I-UNDERSTAND-REAL-MONEY` at 10:26:52 UTC: "LIVE REAL MONEY ... base https://fapi.binance.com", capital 153.60, kill 107.52. No real test order (testorder is testnet-only by design).
- Backup: Vultr `/home/desk/grokdesk/archive/bak-20261207T1026-golive` (config, runtime.env, testnet .env, binary, state, logs).

## AT-22 applied (2026-12-05, Palm approved)
- main (09:16 ICT) and hf (09:18 ICT): A_wick_fade_1h top_n 18->10, B_long_wick top_n 20->10; new `rules.btc_trend_size` (shorts x1.5 when BTC 7d return > 0 else x0.5; BTC 7d is -27.9% now so shorts are x0.5). Rules names wick_combo_v4_at22 / wick_v4_aggr_3pct_at22 (hf opened version 5 on the same ledger).
- Code: server/grokdesk/btctrend.go, btctrend_test.go, rules.go hook, `grokdesk btc-trend` dry run; universe guard (universe.go, universe_test.go) and banfile.go committed with it.
- Restart check: main equity 1067.68 -> 1067.85, hf 1119.97 -> 1117.26 (market moves); positions (FARTCOIN, MARSCOIN) and cash identical before and after each restart.
- New W5-only desk w5/ (port 8098, 1,000 USDT) added to guardian, health.json and cf-worker/desks.json. fast untouched.
- Backups: research/backup-20261205-at22/.

## 2026-12-05 09:05–09:20 ICT: AT-21 three paper-only updates (Palm t89u "want to update anything?"): desk8 2.75% + T30 throttle, new desk10 (AT-13 cascade continuation short), ML score logging on desk5/desk9
- **desk8 (port 8095, restarted 09:09:52 via keep_alive.sh)**: base risk 2.0% -> 2.75% and `risk_rules` {"throttle":[{"dd":0.30,"mult":0.5}]} = AT-15 "T30" (risk x0.5 while REALIZED equity is >= 30% below its realized peak). Anti-martingale x1.5 (part of AT-15's headline "recommended" row) is implemented but NOT switched on: it would size every trade at 1.5x while at a new high (4.1% risk at the start) and Palm was told "2.75% with a cut-back during drawdowns". AT-15 sim re-run with the exact config (research/overhaul/at21/RESULTS.md): headline row reproduced exactly (2.75%+T30+AM1.5: median 28.5 d, P(60d) 77.8%, kill 0.40%/1.0% at 1.5x/2.2% Oct-Nov); the config actually set (2.75%+T30, no AM): median 30.8 d, P(2x<=60d) 77.4%, P(DD>60% before 2x) 0.39% (0.89% at 1.5x costs, 2.15% Oct-Nov) vs current 2.0% no rules 39.9 d / 74.0% / 0.88%. desk8 had 1 open position (COMPUSDT long, 2% sizing, W60) at restart; ledger reloaded identical (id, entry, stop, qty, realized, next_id), position keeps its original size; new sizing applies to new entries. A new version (v2, "auto: desk.json changed") was opened by the engine.
- **pdesk/engine.py** (only engine file changed; desks without the new keys behave as before): `risk_rules_mult()` + `risk_rules` config (throttle tiers and anti_martingale, realized-equity basis like the sim, `peak_real` kept in the ledger only when configured; rr_mult/rr_dd_real/rr_tier/rr_am written to position/trade meta), `meta_score` hook `score_signals()` (logging only, after entries, see below), opt-in shared 15m kline cache `kcache`, `start_delay_s`, ctx gets `dir` and `in_universe`, `cfg_hash` ignores meta_score/kcache/start_delay_s (no spurious versions). **pdesk/strats.py**: `CascadeCont` (kind "casc_cont"), PumpFade signals carry `vr` (used only by the ML logger). **pdesk/mlscore.py** (new).
- **desk10 (NEW, port 8097, color #e879f9, own ledger, 1000 USDT, started 09:07:42)**: AT-13 down-cascade continuation short per "Desk spec": hot top-20 re-ranked every 15m close, tradfi/stables out, Binance USDT-M universe guard (AT-20), >= 220 bars; event close[i]-close[i-2] <= -4 ATR14 and quote vol >= 3x the 20-bar mean; at bar i+6's close short if close[i+6] < close[i]; fill right after that close; stop 3 ATR14 clamped 0.5-8%, 2R, 24h, one position per coin, risk 2.5%, notional <= 5x equity, 3 slots. The 30-minute-delay variant is logged to logs/casc_variant.jsonl, never traded. Files: desk10/{desk.json,keep_alive.sh,status.sh,README.md}, cf-worker/desks.json entry (self_served), guardian watch loop restarted 09:12 so ops/health.json lists desk10, README.md line. Replay of the live signal code against the AT-13 trade list (r8 15m panel, hot-20 by backtest rank, same needs()/signals() as the engine, persisted pending events): Apr 6-Jun 30 40/40 trades reproduced, Jul 1-Nov 30 100/100 (stop distance max diff 5.5e-9); extra live signals 31 all explained (25 coin already in a position, 6 where the coin's previous trade exited on that very bar: the backtest busy rule blocks them, the live engine is already flat). Backtest (NOT live; AT-13): IS +0.51R, OOS +0.15R (t 1.2), 0.65 trades/day; alone it does not double the pool.
- **ML score logging (desk5 restarted 09:11:51 + again 09:16, desk9 restarted 09:13:59; both had 0 open positions, ledgers reloaded identical)**: `desk.json` "meta_score": {} turns on the AT-18 `pump_ridge_cheap` ridge score (unchanged research/overhaul/at18/model/meta_score.py) for each pump signal: score, `ml_mult_suggested` (terciles 0.5/1/1.5), `ml_would_keep`, status, written to the signal meta, the position meta (so the trade record) and logs/ml_scores.jsonl (with the 33 features) AFTER entries were made, so sizing, filtering and entry timing are unchanged (checked: identical notionals with/without it on a scratch desk). Inputs missing (ban, feed/ticker down, < 7 days of 1m history, no fundingInfo...) => ml_score null with ml_status "missing:...". Replay (offline, archive): live feature builder vs research features on 300 pump trades: 26/33 features exact, the other 7 (ag_w/5/24/1h/3, cntspike, tsize) differ only by the research's float32 cumsums (<1e-3 abs), score vs meta_score(research row) max |diff| 7.3e-4 (score std 0.058), tercile and keep/skip agreement 100%, Scorer wrapper vs meta_score.score exact on 1000 rows. Breadth/dispersion/median-24h use the feed's 24h ticker changes now (research used hour-aligned closes of its 398-coin set); their ridge weights are <= 0.0066, so the effect is tiny but it is an approximation. REST cost: per new signal symbol 7-8 klines(1m,1500) + 1 premiumIndexKlines + BTC tail, cached in pdesk/mlcache and shared by the two desks, plus 1 fundingInfo/day; all with one non-retried attempt, ban file honoured, 418/429 final.
- Shared 15m kline cache (`kcache`, pdesk/mlcache/k15_<SYM>.json) is on for desk5, desk9, desk10 only: a desk reuses the closed 15m bars another desk fetched in the same bar instead of calling REST; desk10 starts its cycle 15 s after the close so desk5/desk9 (top-10) have filled it first.
- Not touched: main, hf, fast, desk4, desk6, desk7 (no restart), old desks, freqtrade, polybots. desk4/6/7 keep running the code they loaded; they will pick up the engine changes only at their next restart (all new behaviour is opt-in via desk.json keys they do not have).
- Backup before changes: research/backup-20261205-at21/ (pdesk code, desk5/8/9 desk.json + ledgers, cf-worker/desks.json, README, CHANGELOG, ledgers_before.json). Code/logs: research/overhaul/at21/.

## 2026-12-05 09:05 ICT: AT-22 main/hf/fast review (analysis only; no desk, config, ledger or process changed)
- research/overhaul/at22/RESULTS.md. main/hf closed-trade breakdown since 02:00 ICT by leg and data source (all entries opened inside the Binance ban window, so Gate-fed): the 06:09 loss (BEAT/LAB/ZRO, −48.8 main / −101.3 hf) was a real 8–15% flush that Binance and Gate candles both show, post-ban longs were net positive (+28 / +60), so it is normal variance; main/hf are back to +5.5% / +9.6%. fast live per-leg (ex BVOL −62.38): T5 +171.15 (36 trades, 47% wins), T15 −27.43 (2), W5 no trades; trend legs net positive live, fast left unchanged.
- BACKTEST ideas for later (not applied): A1h top_n 18→10 (both halves, settings only); BTC-7d short sizing ×1.5/×0.5 (needs code, threshold-sensitive); B top_n 20→10 (OOS-only); fast W5-strict as its only leg (small sample).

## 2026-12-05 08:30 ICT: AT-20 tradable-universe guard (Gate fallback traded BVOL/MNT, which are not Binance USDT-M perps)
- Root cause: during the Binance 418 ban (01:16–07:36 ICT) the Go desks (main/hf/fast) and pdesk desk4/5/9 fell back to Gate.io tickers/candles and ranked/traded every Gate contract; BVOL and MNT exist only on Gate. Fix: only TRADING USDT-M perps from Binance exchangeInfo (pdesk/binance_universe.json, shared, refreshed at most daily, 1 non-retried call, stale copy kept on failure, Gate path fails closed with no list). Go: server/grokdesk/universe.go (+gate.go, market.go, decide.go, desk.go, universe_test.go); Python: pdesk/engine.py, engine_roll.py, test_universe.py. Open positions on non-Binance symbols are marked out (reason non_binance_markout) at Binance mark, else Gate mark, and flagged in state/ledger_notes.jsonl. Backup: research/backup-20261205-at20/. Paper only.

## 2026-12-05 00:27–01:55 ICT: AT-15 risk-sizing / Monte Carlo (Palm t85u "burn more usage"; research only, no desk/ledger/process changed, no Binance API calls)
- research/overhaul/at15/RESULTS.md. Day-block bootstrap (20,000 paths of 180 days, Jul–Nov trade sequences, real costs, block length 1 day) for every desk, plus desk9 (AT-19 BTC 7d sizing) and the unwired AT-18 cheap-ridge pump filter. All numbers are BACKTEST / SIMULATION, not live.
- Recommended (also required to hold at 1.5× costs and in Oct–Nov): desk8 2.0%→2.75% with a −30% throttle and anti-martingale ×1.5 (median 40→29 days, P(kill) 0.9%→0.4%); desk6 2.5%→3.25% and desk7 2.5%→3.5% with a tier throttle + AM ×1.5 (a few days faster, P(kill) down); main 1.5%→2.25% with the same throttle+AM (180→121 days, P(kill) 0.2%→0.1%); hf (same trades as main, currently 11.3% kill at 3%) onto the same 2.25% settings, or run only one of main/hf; desk4 3%→5.25% with a hard −20%×0.25 throttle (still no median 2×, but P(kill) 31%→3% — it is the hedge); desk9 *cut* 2.0%→1.75% + throttle (the live 2% blows 25% of reshuffled paths despite a +277% chronological path); desk5 has no sizing path to 2× (keep as control, or 1.75%+hard throttle if the goal is not to blow). fast has no 2× path (95.5% kill at 2%).
- Best unwired pump path: desk9 + AT-18 cheap-ridge filter at 2.75% + throttle, median 44 days, P(kill) 5.7% (0.1% in Oct–Nov). Confirm the score live first (no May–Jun lift).
- Confirms AT-19: desk6/7/8 daily correlation 0.94–0.97 (one bet); desk4 is up on their worst days; main is nearly independent; desk9 correlates 0.91 with desk5, only 0.17 with desk6. A 9-desk book: P(at least one blown) 99%→22% if the safety changes are applied, almost all of the drop from fast/desk5/desk4; the wick cluster still lives or dies together (P(at least one of 6/7/8 blown) stays ~8%).

## 2026-12-04 02:05 ICT — review, no change
- Since wick_combo_v1 went live (2026-12-03 23:15 ICT): 0 signals, 0 trades, equity 1000.00 (status.sh, desk.log "rules: ... 0 signals").
- No change: under 4h of live data and zero trades is no evidence to tune on; the backtest-chosen rule stays as is.
- Watch item: desk.log shows cycle gaps up to ~16 min and one "skip stale bar" (18:56:50 ICT-log time); check if this repeats and costs signals.

## 2026-12-04 07:40 ICT — health check + faster-leg research
- 0 trades since go-live is genuine: an independent recompute on Binance and Gate candles found 0 signals; the max wick was 1.1·ATR against the 1.5 needed.
- Found: the box VM pauses between agent runs, so 10 of ~33 bars were skipped as stale. This needs a wake at each 15m close and cannot be fixed in code.
- Fixed (commit 31f57c6, rebuilt + restarted): the rule always retries Binance 4x before falling back to Gate (every scan had been on Gate); the stale window is now 5.5 min instead of 4.
- Research (BACKTEST_REPORT.md, 2026-12-04 section): every 5m family (wick, mean reversion, breakout) loses OOS. The best add-on (a 15m short wick) gives +106% vs +95% OOS but is fragile, so nothing was deployed.

## 2026-12-04 07:51 ICT — risk per trade 2.5% → 3%
- Palm approved raising wick_combo_v1 risk_pct from 2.5 to 3.0 in desk.json. All other settings, including the 40% drawdown kill, stay the same.
- Restarted with ./keep_alive.sh restart. Ledger intact, equity still 1,000.00 USDT, 0 positions.

## 2026-12-04 08:05 ICT — scheduled review, no change
- Desk running (keep_alive status: supervisor + grokdesk up; last cycle 00:55Z, 114 cycles). Equity 1000.00, 0 closed trades, 0 positions.
- No change: risk was raised to 3% only 14 min earlier and there are still 0 live trades, so there is nothing new to tune on. Wick-size gate stays as backtested.

## 2026-12-04 11:13–11:17 ICT: phase 1 of OVERHAUL_PLAN.md (approved by Palm 11:08 ICT)
- Strategy wick_combo_v1 → **wick_combo_v2_15m_1h**: a 50/50 capital split.
  - 15m legs A and B at 1.5% risk (was 3%).
  - New 1h leg `A_wick_fade_1h` at 1.0% risk. It is leg A's rule on 1h bars, nothing re-fitted, min_bars 100.
- Slots 4 → 6 (caps and settings_defaults), with a cap of 4 per interval (`rules.max_open`). Still one position per symbol.
- Latency: `cycle_delay_sec` 8 → 3. The loop now sleeps exactly until the next cycle, not 5 s polls, and rules run before the scanner refresh. The first 15m scan finished 5.4 s after the close.
- Stale windows (`rules.stale_secs`): 15m 330 s, 1h 600 s. The backtest held for the 1h leg at a 5–10 min delay.
- Code: local branch `cursor/grokdesk-phase1-1h-leg` in /home/box/ahh, commits 81cf9bd, f43c1b3 and 759bc60. Not pushed. Tests pass. brief.py now also shows the 1h scan.
- Backups: research/backup-20261204-phase1/ (desk.json, palm-strategy.json, state.json, paper-grok.db, STRATEGY.md).
  - Ledger integrity is ok. Equity is 1000.00, with 0 trades and 0 positions before and after.
- Sanity backtest of this exact config (research/overhaul/deployed_bt.log; backtest, not live):
  - Jul–Nov: +97.9%, DD 20.0%, 299 trades (2.0/day)
  - Apr–Jun: +61.2%, DD 8.2%
  - The old v1 at 3% made +116.6% with DD 34.3%.
- Known issues, not caused by this change:
  - The box VM pauses, so bars get missed (10 of 47 stale overnight). This needs an external wake at :00/:15/:30/:45.
  - The Cloudflare pusher has gotten HTTP 503 since 11:09:49 ICT because KV is over its free daily write limit (resets 07:00 ICT). It also retries every 3 s instead of every 90 s.

## 2026-12-04 12:01 ICT: scheduled review, no change
- Desk running (keep_alive status: supervisor + grokdesk up; last cycle 05:00Z, 166 cycles). Equity 1000.00, 0 closed trades, 0 positions.
- No change: wick_combo_v2_15m_1h went live at 11:17 ICT, under an hour ago, and has 0 live trades, so there is no new evidence to tune on yet.

## 2026-12-04 12:00 ICT — Cloudflare pusher no longer hammers KV
- The free-plan KV daily write limit was already exhausted (pusher logged HTTP 503 from 11:09 ICT and then retried every 3s because a 120s fallback still fired after failed writes).
- pusher.py now writes only when the snapshot changes (or every 30 minutes), at most once per 120s, with a hard cap of 500 writes/UTC day. On 503/429 it backs off, then waits until 00:05 UTC.
- Restarted the pusher only (UI server left running). After the restart it made one 503 and went quiet (5-minute backoff, then wait until the quota resets).
- Worker grokdesk-ui script was updated in place (content only; assets and the ingest secret were left as they were): the page now has a sticky banner with the snapshot's pushed-at time (UTC), and `/api/grokdesk/snapshot` includes `pushed_at`.

## 2026-12-04 14:01 ICT: zero-trade investigation and v3 (Palm, 13:49 ICT: "still no trade. why? and how do we fix that")
- **Why zero trades** (research/overhaul/r3/recompute.csv, gap.log, lag.log):
  - Recomputed every closed bar since 2026-12-03 23:15 ICT on the 17 symbols the desk scanned: 590 15m symbol-bars and 140 1h symbol-bars, 0 signals. That matches the desk.
  - Closest misses: 15m leg A wick 2.3 ATR vs 2.5 needed (STABLEUSDT, 13:15 ICT, vol 5.7x); leg B wick 1.40 vs 1.5 (AGTUSDT, RSI 59 also failed); 1h leg wick 2.31 vs 2.5 (STABLEUSDT 13:00 ICT bar, vol 31x). No missed signal on the stale-skipped bars.
  - Bad luck is part of it: in the v2 backtest, a random 14.5h window had no entry 32% (Jul–Nov) to 47% (Apr–Jun) of the time.
  - **Real mismatch:** the scanner ranking refreshed hourly, while the backtest ranks at the bar close. A 1h-stale ranking cut the backtest to Jul–Nov +9% (vs +54%) and 1.4 trades/day (vs 2.2).
  - Smaller issue: one overnight scan fell back to Gate's ticker list (universe 159), which ranks different coins.
- **Fixed (code, branch cursor/grokdesk-phase1-1h-leg, not pushed):** `rules.scan_at_close` re-ranks right before the rules at each 15m close. Binance tickers retry 4x before Gate. Per-leg `top_n`. Stale-bar log prints the bar's open time.
- **Strategy v2 → wick_combo_v3_fresh_scan:** leg B top_n 20, 1h leg top_n 18, leg A unchanged at 10. Risk, caps and thresholds unchanged.
  - Backtest, not live (15m-exit engine): Jul–Nov +70.1% / DD 23.2% / 3.5 trades a day; Apr–Jun +63.3% / DD 13.6%.
  - Target of 4+/day was not met by any variant that kept the edge, see BACKTEST_REPORT.md.
- Backups: research/backup-20261204-fix2/ (desk.json, state.json, paper-grok.db, STRATEGY.md). Restarted with ./keep_alive.sh restart at 14:01 ICT.
- Still open: the box pauses between agent runs. The ahh-desk-decider routine should run at exact timing 0,15,30,45 (Palm edits routines).
- 14:10 ICT addendum (Palm 14:03: "crypto is down and no shorts were placed"): BTC −6.2% and 28 of the top 30 perps down since 23:00 ICT. No short fired because the only short rule fades up-spikes (upper wick ≥ 2.5 ATR, vol ≥ 4x). The closest was STABLEUSDT at 2.3 ATR. Tested 348 trend/regime short configs (breakdown, trend pullback, cross-sectional weakest). None passed walk-forward, so none is deployed. Details in BACKTEST_REPORT.md.
- 14:35 ICT addendum (Palm's old "main" 5m strategy and decision logs): built a deterministic rule version (breakout, pullback-to-EMA9, and "score 4/4" trend entries, long and short, OI from data.binance.vision). Backtested 5m and 15m, Apr–Nov. It loses about 0.2% per trade after costs in every variant and hits the 40% kill. Not deployed. It matched 11 of 14 of the old AI's logged entries on 5m. It would have shorted today's drop, but it also fires as many longs. Details in BACKTEST_REPORT.md.
- 14:58 ICT addendum: tested the old app's guards (EMA spread, volume, FOMO, SL-floor-vs-R:R) one by one and together, and TradFi coins in or out. None adds OOS value. The R:R gate blocks all breakouts by construction. Excluding TradFi changes nothing material. Nothing deployed from this.

## 2026-12-04 15:09 ICT: separate high-volume paper desk (hf/), Palm 15:04 ICT "its a paper money ... fire like 1000 trade"
- New desk grok-hf in hf/ with its own config, ledger (hf/state/paper-hf.db), kill file, logs, binary (server/bin/grokdesk-hf), keep_alive.sh and status.sh. The main desk was not restarted or changed.
- Strategy hf_trend_wick_v1, longs and shorts on the hot top 20:
  - T5_trend: 5m EMA9/21 + RSI + MACD trend entry from Palm's old strategy, swing stop 3–8%, 3R target, trailing 1.5%/0.8%
  - W5 wick fade on 5m (2.5 ATR, 4x volume)
  - W15 loose wick fade on 15m (1.5 ATR, 2x volume)
  - Risk 0.10% per trade, 20 slots, 20% daily halt, 60% kill.
- Backtest, not live (research/overhaul/r5/hfport2.log): about 230–285 trades a day, −24% to −34% a month. It reaches the 60% kill in about 2–3 months. Chosen as the least-bad high-count mix; trade count was the priority.
- Code: Go rule engine gained a 5m interval and a "trend" leg kind (commit 63d20d1, local branch, not pushed). Unit test added.
- UI: pusher.py adds an "hf" summary to the snapshot. The Worker banner shows an HF line (Worker content updated in place; backups of worker.js and pusher.py in research/backup-20261204-fix2/).
- First fills at 15:10:22 ICT: T5_trend shorts on ZEC, MSTU, MAGMA and STABLE.

## 2026-12-04 15:48 ICT: HF desk gets its own web tab (Palm 15:45: "i see nothing on screen update")
- Worker (grokdesk-ui) now serves **/grokdesk/hf**, a full HF desk page behind the same Access check. It shows equity, net/realized/unrealized PnL, today, fees, open/closed, win rate, drawdown, an equity curve, open positions (symbol, side, leg, entry, mark, stop, target, notional, uPnL, uPnL %, age) and the last 100 closed trades in Bangkok time. It refreshes every 5 s from **/api/grokdesk/hf**.
- Both pages have a tab bar at the top: "Main desk (wick v3)" | "HF desk (high-volume)".
- Data path: a second read-only UI server for hf/desk.json on 127.0.0.1:8089 (added to cf-worker/run.sh). pusher.py embeds a trimmed HF snapshot (last 300 trades, ≤600 curve points) in the same Durable Object push. /api/grokdesk/snapshot strips it so the main page is unchanged. At most one write per 20 s, well inside the free plan.
- Verified with a local harness running the exact worker.js (signed Access JWT, mocked DO and assets) and headless Chrome screenshots of both pages. Without Access the live host still answers 302 to the login.
- Main page check: it renders and polls every 3 s. It looks static because the main desk has had 0 trades and is flat at 1000.00.
- HF page source: cf-worker/src/hf.html. Rebuild worker.js with cf-worker/build_worker.py.

## 2026-12-04 16:14 ICT: HF desk v2 (hf_v2_sized). Exits and sizing re-fit for a $1000 pool (Palm 15:53 / 15:55)
- **Why.** Palm saw closed trades with <1% profit labelled stop_loss. They were the 1.5%/0.8% trailing stop carried over from the old big-account config. The ledger called every stop exit "stop_loss".
- **Labels (code 1343880, local only).** A stop exit is now `trailing_stop` once the trail has moved the stop, otherwise `stop_loss`. `take_profit` and `rule_max_hold` are unchanged. 5 past trades that closed in profit on a stop were relabelled `trailing_stop` in hf/state/paper-hf.db (backup first). The HF web page shows plain names: "trailing stop (locked profit)", "stop loss", "take profit", "max hold time".
- **Exit and sizing research (backtest, not live).** Scripts and logs are in research/overhaul/r6. IS = Apr–Jun, OOS = Jul–Nov 2026, costs 0.24% round trip plus funding.
  - The T5 trend leg loses in every exit tried: −0.15% to −0.42% per trade OOS. That covers fixed-% trails 1.5/0.8 up to 5/3, ATR trails 3/2 to 8/4, R trails, and plain TP 1R/1.5R/2R/3R. The entries have about zero gross edge, so the costs are the loss. Bigger size only loses faster.
  - The old config (T5+W5+W15 at 0.1% risk, 20 slots) hit the 60% kill in IS and OOS at every risk level from 0.1% to 1%.
  - The best survivor is T15 trend (15m, stop 2×ATR clamped 1–8%, TP 2R, no trail) plus W5 wick fade (2.5 ATR wick, 4× vol, stop 3 ATR, TP 2R, no trail, 8h hold). At 0.5% risk and 5 slots: IS −34.5% DD 40%, OOS −10.3% DD 34%, about 16–20 trades a day, no kill. At 0.35% risk: IS −25% / OOS −6%. Still negative: no high-count setup with a positive edge was found.
- **Deployed 16:14 ICT** (hf/desk.json, backup in research/backup-20261204-hfv2): legs W5_wick_fade and T15_trend as above, risk 0.5%/trade, max 5 positions. Per-trade notional is about $60–190 (was $15–33). Loss at the stop is about $5 and a TP win about $10, against about $0.15–0.45 in fees. I closed the 10 old-config positions at market (shown as "max hold time", net −1.1 USDT in total).

## 2026-12-04 16:46 ICT: HF desk v3 = aggressive wick v3 at 3% risk (Palm 16:24 / 16:28 / 16:30: "only goal is make this 1000$ +100%")
- **Research (backtest, not live).** Scripts and logs in research/overhaul/r7. IS = Apr–Jun, OOS = Jul–Nov 2026, 0.24% round-trip costs plus funding.
  - grid.log: 15m/1h wick-fade grid on the fresh hot-coin ranking (w 1–2.5 ATR, vol 1.5–4×, RSI offset 0–10, top 10–80, 3 exit sets). Positive in both periods only with big wicks (≥2–2.5 ATR) on the top 10–20 hottest coins, at ≤2–3 trades a day per leg. Wider universes and lower thresholds turn negative. No 10+/day net-positive setup exists here. Earlier XS momentum, carry, OI flow, regime-short and the 5m trend all lost.
  - goal.log (main desk's v3 legs, risk scaled; 15m risk / 1h risk):
    - 1.5/1.0: IS +63% DD 14%; OOS +70% DD 23%, +100% at day 113.
    - 3/2: IS +142% DD 26%; OOS +141% DD 42%, +100% at day 42.
    - 4/2.7: IS +200% DD 34%; OOS +165% DD 53%, +100% at day 41.
    - 5/3.3: OOS DD 61%, so the 60% kill trips (day 138, after doubling).
    - 8% and up: IS killed.
    - Adding a 1h w1.5 leg (H1b) raised ruin, so it was dropped.
  - mc.log (400 bootstrap 150-day paths from 7-day blocks of Apr–Nov trades):
    - 2%: reach +100% 70%, median 86 days, ruin 0%.
    - **3%: reach +100% 85%, median 64 days, ruin 2.5%.**
    - 4%: 84%, median 50 days, ruin 11%.
    - 5%: 75%, ruin 24%.
    - 6%: 65%, ruin 35%.
    - Ruin = 60% drawdown before +100%.
  - Picked 3%: the highest chance of doubling with low ruin. 4% doubles in the same 41–42 days in the OOS history but has 4× the ruin.
- **Deployed on the HF desk 16:46 ICT** (backup research/backup-20261204-hfv3). Exact main-desk v3 legs (A 15m top 10, B 15m long top 20, A 1h top 18), risk 3% per 15m trade and 2% per 1h trade, 6 slots (4 per interval), kill at 60% drawdown, 20% daily-loss halt. Expected about 3–4 trades a day, not 10+. The 5 v2 positions were closed at market (net about −2.9 USDT). HF equity at the switch: 991.20.
- The main desk is unchanged (v3 at 1.5% / 1.0%, kill 40%) as the control.
- **FIGHT 15:50 ICT exit explained.** The short (entry about 0.019484 at 15:40) saw the 15:45–15:50 5m bar's low hit 0.019118 (−1.9%), activating the 1.5% trail and moving the stop to 0.019271. In the same bar price bounced to 0.019764 and closed at 0.019537. The desk only sees bars after they close. At 15:50:15 it moved the stop and found the mark already above it, so it closed at the mark (0.01955 + slippage, −0.35%) instead of the +1.1% trail level. Cause: trailing evaluated on 5m bar extremes without the intrabar order. The current setups have no fixed-% trailing on 5m. Leg B still trails on 15m and can see the same effect. Fix idea, not done: resolve trailing on 1m klines.
- 16:52 ICT (Palm: "max hold time really kill the trading"). The rule_max_hold closes at 16:14 (ids 229–238) and 16:46 (ids 240–244) were my redeploys flattening positions, not a strategy rule. They are relabelled `redeploy_close` in the ledger (backup in research/backup-20261204-hfv3/paper-hf.db.before-relabel), and the web page shows them as "closed by redeploy". From now on, redeploys keep open positions and let them exit by their own stop or target. The only real max holds are the strategy's: 24h for the A and 1h legs, 4h for leg B.

## 2026-12-04 17:03 ICT: HF desk reset to 1000 USDT, and numbered versions (Palm 17:02, 17:04)
- With 0 open positions, the HF desk was stopped. Its ledger, state, results, requests, decisions and logs were archived to research/backup-20261204-hf-reset/, and the desk started on a fresh 1000 USDT ledger with the same wick_v3_aggr_3pct config. Verified: 0 trades, cash 1000, peak 1000, not killed or halted, no open positions.
- Versioning: hf/version.py, hf/versions/, a hook in hf/keep_alive.sh start, pusher.py (current version + past versions with trades) and the HF web page (version banner and "Past versions" table with expandable trades). Backups of keep_alive.sh, pusher.py and hf.html are in research/backup-20261204-hf-reset/.
  - v1 hf_trend_wick_v1: 15:09–16:14, 1000 → 999.23, 17 trades.
  - v2 hf_v2_sized: 16:14–16:46, → 991.20, 6 trades.
  - v3 wick_v3_aggr_3pct (first start): 16:46–17:03, 0 trades.
  - **v4 wick_v3_aggr_3pct run 1: from 17:03:16 at 1000 USDT (the doubling run).**
  - v1–v3 were split by time from the archived ledger.
- The main desk was not touched.

## 2026-12-04 17:15-17:22 Bangkok - fast desk + all-desks page
- New third paper desk fast/ (fast_trend_wick_2pct, 2% risk, up to 10x, 10 slots, 60% kill, 30% daily halt), v1 at 1000 USDT. First fills 17:15:35-17:15:40.
  Backtest, not live: every frequent setup eventually hits the kill; 33% of rolling starts reached +100% first.
- cf-worker/desks.json registry; run.sh starts one UI server per entry; pusher sends all desks in one snapshot.
- Worker: /grokdesk/all (comparison table, overlaid % chart, per-desk positions/trades), /grokdesk/versions, / redirects to /grokdesk/all. Access unchanged.
- Add desk4-6: append to cf-worker/desks.json, then cf-worker/run.sh stop && run.sh start.
## 2026-12-04 17:24 Bangkok - generic per-desk pages
- Every desk in cf-worker/desks.json now has a full detail page at /grokdesk/<id> (version banner, cards, equity curve, open positions, all current-version trades, past versions). Fast: /grokdesk/fast. Main: /grokdesk/main (also /grokdesk). HF: /grokdesk/hf.
- Tab bar and in-page nav list every desk from the latest snapshot, so desk4-6 appear automatically. /grokdesk/all names and "full page" links go to the detail page.
- API: GET /api/grokdesk/desk/<id>. /api/grokdesk/hf kept. Access unchanged.

## 2026-12-04 17:15–18:05 ICT: r8 research round and two new paper desks (Palm 17:12: "search, do every technique, boot ~5 desks")
- Researched X, Reddit, GitHub (freqtrade NFI, Jesse examples), quant blogs (Keel, Stratmill, edgeornot, squeeze-labs, curupira, albustudio, functorfund) and papers (arXiv 2608.21888, 2607.09426, Wen et al.). 24 ideas, 22 backtested on the 15m panel with 0.24% RT + funding, picked on Apr–Jun, checked on Jul–Nov. Table with sources: research/overhaul/r8/IDEAS.md. Code and logs: research/overhaul/r8/.
- Nearly everything failed out of sample (breakouts, Supertrend, ORB, Dual Thrust, squeeze, BB/VWAP reversion, funding fades, OI/LS-ratio, BTC-cascade alt longs, new-listing shorts, cross-sectional reversal, trend pullbacks). The main desk's wick fade is still the best edge.
- The post-funding-settlement dip looked excellent on 15m bars (OOS +0.05R at 12.7 trades/day, portfolio +166% at 1% risk), but a 1m/tick check showed the whole move happens in the first second after settlement; entering 1–60 s late loses money. Rejected.
- Deployed two experiments on a new small Python paper engine (pdesk/, new files only): desk4 cascade fade (positive in both halves, ~1.6 trades/day, 3% risk) and desk5 pump fade (frequent, ~9 trades/day, break-even in backtest, 2% risk). 1000 USDT each, own ledger, kill file, keep_alive, versions. Registered in cf-worker/desks.json with self_served=true; cf-worker/run.sh skips self-served entries when it starts grokdesk-ui servers (one-line change). Backups: research/backup-20261204-r8-desks/. Verified with a local copy of the Worker (screenshots in /workspace/r8-uitest).
- Incident: at about 17:30 ICT my tick-data test (aggTrades API, weight 20 per call) got the box's egress IPs banned by Binance fapi (HTTP 418, "banned until" about 23:15–23:40 ICT, and each request during the ban extends it). The Go desks fall back to Gate.io after 418s; pdesk desks record the ban in pdesk/binance_ban.json and use Gate.io data until it ends. Later tick data came from data.binance.vision (not rate limited).
- Main, hf and fast desks were not touched.

## 2026-12-04 21:05–21:50 ICT: AT-10 faster scanning, reliability hardening, new desk6 (Palm 20:5x: "is it possible to scan/judge and find new coins more often?", then "do all possible ways to make it success and reliable")
- **Cadence today** (code + desk.json): main/hf wake every 5 min, judge 15m and 1h legs once per bar close, re-rank hot coins at each 15m close + hourly. fast judges 5m legs every 5 min but re-ranks only at 15m closes (up to 14 min stale). desk4/5 run at each 15m close. Table in research/overhaul/at10/RESULTS.md.
- **Backtest (not live)**: downloaded 8 months of 1m klines (data.binance.vision only, 398 coins, 5.6 GB in /workspace/at10), re-ranked every 1/3/5/15/60 min, rules on 1m/3m/5m/15m/30m/60m bars, entries checked every minute on rolling bars. 0.24% RT + funding, picked on Apr–Jun, checked on Jul–Nov. Results:
  - Faster re-ranking alone does not add edge (15m wick OOS +0.14..+0.16R at 1/5/15-min ranking; a 60-min-old rank was better per trade).
  - Judging the 15m wick every minute (rolling bar) keeps the edge per trade (IS +0.26R, OOS +0.15R, all 243 neighbouring settings positive OOS) and gives 4x the trades (2.9/day vs 0.7/day). 1h wick checked every minute: +0.09R / +0.07R, 5.9 trades/day.
  - Shorter bars (5m/3m/1m) lose after costs; fast desk's W5 is flat (+0.00R OOS) and its trend legs T5/T15 are negative OOS (−0.03..−0.07R), confirming the earlier hf/fast research. Not changed (fast is left running as is). Entering 2 minutes late kills the minute-scan edge (+0.15R → +0.03R).
  - Parity: live signal code reproduced 117/117 (15m) and 162/162 (1h) backtest signals.
- **Deployed desk6** (new desk, own ledger, port 8093, registered in cf-worker/desks.json with self_served): rolling 15m wick (w3 v6 r10) + rolling 1h wick (w2.5 v4 r10), stop 3 ATR, 2R, 8h, hot top-20 re-ranked every 5 min, risk 2.5%, 6 positions. New minute-cadence engine pdesk/engine_roll.py (1m history per coin, 6 threads, ~3-5 s per minute, ~25 Binance calls/min). Backtest 2.5%: OOS +641% DD 45%, 61/61 rolling starts reached 2x (median 32 days). It opens positions only on Binance data (Gate.io volume ratios disagree: not trusted for entries), so it starts trading when the Binance ban ends (~23:56 ICT).
- **Reliability** (all paper desks): ops/guardian.py (+guardian.sh, README in ops/): watchdog loop every 60 s restarts missing processes, kills stuck desks (no cycle for 15 min / 5 min for desk6 / 25 min for 15m desks) so supervisors respawn them, 30-min ledger backups (sqlite .backup) with retention, ops/health.json for the update routine, ops/alerts.log. Boot hook in ~/.bashrc and ~/.profile (box has no cron/systemd). Tested by killing desk6: back in 25 s.
- **Binance ban protection**: the Go desks used to retry Binance every 90 s during a 418 (which can extend a ban). New grokdesk/banfile.go: all desks share pdesk/binance_ban.json; a 418/429 is final (no retry), parsed "banned until", every desk then uses Gate.io until the time passes. Go binaries rebuilt (main/hf/fast restarted 21:12, their SQLite state and 10 open fast positions carried over). Backups of old binaries, sources, engine.py, keep_alive.sh, desks.json, shell rc files: research/backup-20261204-at10/. engine.py now only ever extends the ban file.

## 2026-12-04 23:30–23:51 ICT: AT-12 data research (Palm: "research a bunch of data that will be useful"; research only, no desk changed)
- Collected (data.binance.vision only, no Binance API): 1m taker-buy/trade counts, 1m premium index, 1m spot, 5-min metrics, ~30 s bookDepth, plus F&G, stablecoin supply, Deribit DVOL, Coinbase and Upbit premiums. About 55 pre-entry features per trade, tested on the deployed desk signals with IS Apr–Jun / OOS Jul–Nov, monthly walk-forward, 0.24% RT + funding. Results: research/overhaul/at12/RESULTS.md.
- Main finding: the coin's 24h move in the faded direction ("stretch") drives desk6 W15. OOS R is -0.04 / +0.03 / +0.22 / +0.38 for stretch <5% / 5–15% / 15–30% / >=30% (IS shows the same pattern). Sizing W15 by stretch at 2% risk: OOS +911% (pure IS rule) to +1260% (tiers), max DD 39%, vs +445% / 38% today. Proposed, not wired.
- No reliable edge from taker flow, OI, L/S ratios, funding, book depth, spot share, or macro sentiment. A drop in BTC DVOL hurting fades shows up OOS only; log it, don't trade it yet.

## 2026-12-04 23:30 – 12-05 00:10 ICT: AT-1 (Palm 23:2x: "burn the usage in a good way ... you know what, do it"), paper only
- **Ban end verified**: Binance ban file expired 23:56:57; desk6 switched gate -> binance at 00:00:04 and rebuilt its 1m history with no 418/429 (the 23:46 "HTTP 429" lines in desk6/desk.log were Gate.io rate limits on the fallback, not Binance; the ban file was never extended). desk4/desk5 00:00 cycles ran on Binance. main/hf/fast cycling normally.
- **Research (backtest, not live; research/overhaul/at1/RESULTS.md)**: desk6 exit variants (breakeven, trailing, partial TP, other stop/target/hold) and sizing/filters (drawdown de-risking, loss-count stops, per-side caps, BTC regime) did not beat the current config in both halves: nothing changed on desk6. Long-lower-wick lead (REDESIGN_HANDOFF, = main leg B): edge holds OOS only on top-10 at the 15m close (+0.135R OOS, 96% of neighbours positive); top-20 (as main/hf run it) +0.043R; minute-checked fails.
- **New desk7** (port 8094, desks.json, own ledger): desk6 legs + leg B (long wick, top 10, aligned 15m close, 3 ATR, trail 1R/0.7R, 4h), risk 2.5%. Backtest IS +375% DD 41% / OOS +963% DD 47% vs desk6 +283%/+641%. Parity 19/19.
- **New desk8** (port 8095, desks.json, own ledger; AT-12 finding 1): desk6 with base risk 2.0% and W15 risk x1.5 if stretch >= 18.6% else x0.5; W60 unchanged. Backtest (AT-12): IS +368%, OOS +911% DD 39%.
- **pdesk code** (backward compatible; desk6/desk4/desk5 processes were NOT restarted and keep running the code they loaded): engine_roll.py legs accept "aligned" (judge only at aligned bar close), "top_n" (per-leg rank cut) and "stretch_size" ({thr, hi, lo} risk multiplier); every roll-desk signal gets meta {leg, stretch, BTC DVOL, DVOL 24h change (Deribit public index, <= 1 call/hour), risk_mult}, stored on positions and trades. engine.py open_pos multiplies risk by sig risk_mult (default 1) and keeps meta. strats.Wick accepts ta/tb (trailing as multiples of the stop).
- Guardian watch loop restarted (00:05) so it discovers desk7/desk8 (it auto-discovers desk[0-9]*/desk.json); health.json now lists all 8 desks, ok=true.
- Backups before changes: research/backup-20261204-at1/ (all desk.json, desks.json, engine.py, engine_roll.py, strats.py, main/hf/fast sqlite backups, desk4-6 ledgers).
- Not changed (flagged): main/hf leg B top_n 20 -> 10 (better OOS, tie IS); dropping desk6 W60 longs (better OOS, worse IS return).
- Harness branch push: not done. 54bc6b2 is already on origin via cursor/grokdesk-phase1-1h-leg; local cursor/paper-geo-backtest-d853 has diverged from origin (ahead 5, behind 3), so a plain push would be rejected and would need a force push.

## 2026-12-05 00:15–00:45 ICT: AT-19 market-regime research (Palm 00:2x: "the rest in parallel go for better trade, data training research and everything"; research only, no desk/ledger/process changed)
- Backtest, not live (research/overhaul/at19/RESULTS.md). Regenerated per-desk trade lists (match earlier reports). Built ~50 hourly regime features known in advance: BTC trend/vol/vol-of-vol, alt breadth/dispersion/altseason, funding, majors OI (data.binance.vision metrics only), DVOL, calendar, desk's own trailing R. Also k-means/HMM regimes fitted on past hours only. Expanding monthly walk-forward of ~600 rules per desk (pick on Apr–Jun, Jul–Nov untouched).
- desk6/7/8: no reliable regime rule. The monthly pick changes every fold, 5–6/20 top IS rules hold OOS, and the static pick halves OOS return. Keep them always on.
- desk5: BTC 7d return >0 → x1.5, <0 → x0.5 adds R in 7/8 months (OOS +277% vs +20%, DD 49% vs 55%, robust to threshold and 2x cost). Suggested as a paper A/B, not wired. main: half size when BTC DVOL is in its top third helps in both halves (small).
- Correlation: desk6/7/8 0.94–0.97 (one bet). main, desk4, desk5, fast ≤0.25 with everything. desk4 is up on the worst days of desk6/7/8 and main (a real hedge).

## 2026-12-05 00:40–00:50 ICT: desk9 (AT-19 recommendation 2; Palm t88u "go ahead with everything"), paper only
- **New desk9** (port 8096, own ledger, 1000 USDT, self_served in cf-worker/desks.json, color #fb923c): desk5's r8 pump fade (hot top-10, 24h >= +15%, RSI >= 75, bearish close; stop 3 ATR, 3R, 12h, 2% base risk, 6 slots) with risk x1.5 when BTC's 7-day return at the last closed hour is > 0, x0.5 when <= 0. desk5 untouched (control). Backtest (NOT live, AT-19): Apr-Jun -35% vs -38%; Jul-Nov +277% DD 49% vs +20% DD 55%; adds R in 7/8 months; holds at 2x costs; rule was found after seeing both halves, so it is an A/B.
- **pdesk/engine.py** (only code file changed): generic `btc_trend_size` {lookback_h, thr, hi, lo} in desk.json. `btc_trend()` = 1 Binance 1h-klines call per hour for BTCUSDT (Gate.io BTC_USDT during a ban; last value kept up to 3 h, then x1), `apply_btc_trend()` multiplies each signal's `risk_mult` (the AT-1 hook in open_pos) and adds btc_ret_7d / btc_mult / btc_src / btc_bar_open to the signal meta, which is stored on the position and trade; cycles.jsonl logs per-signal risk_mult and `btc_trend`; the OPEN log line shows risk_mult. No-op for every desk without the key (desk4-8 behaviour unchanged; their running processes were NOT restarted and keep the code they loaded).
- **Replay check** (research/overhaul/at19/code/replay9.py, real engine code with mocked time and mocked Binance 1h klines on archived data, no network): multiplier equals the AT-19 weight on 1389/1389 Jul-Nov desk5 trades (0 mismatches; the 55 Apr 2-8 trades differ only because there is no 7-day history yet, engine gives x1 where the backtest's NaN gave x1.5); live PumpFade code reproduced 149/150 sampled AT-19 desk5 signals; open_pos notional = equity x 2% x mult / stop (cap 5x) on 149/149; replayed multipliers through the AT-19 portfolio sim give OOS +277% DD 49% (desk5 +20% DD 55%), IS -35%.
- Registered like desk7/8: desk9/{desk.json,keep_alive.sh,status.sh,README.md}, cf-worker/desks.json (pusher re-reads it, no restart), README.md line. Guardian watch loop restarted 00:44 so it discovers desk9 (health.json now lists 9 desks). Backup before changes: research/backup-20261205-at19-desk9/.
- First live BTC read: BTC 7d return -15.4% (Binance 1h klines), so desk9 sizes x0.5 right now.
- Not done (optional item): the main-desk DVOL x0.5 flag. main runs on the Go binary, so it would need a Go change plus a Deribit fetch and a main restart; not small or clean, and old desks are not to be restarted.

## 2026-12-05 00:25–00:50 ICT: AT-13 new strategy families (Palm: "burn more usage"; research only, no desk/ledger/process touched, no Binance API calls)
- Tested 18 families not derived from the wick/cascade-fade/pump-fade desks. ~1,820 tests in total (1,762 logged configs). Families:
  - cross-sectional momentum and reversal (1h/4h/24h)
  - TS momentum, volume-confirmed range breakouts, impulse bars
  - funding sums, premium/basis extremes
  - BTC/ETH-to-alt lead-lag on 1m
  - new listings, delistings
  - session/hour/weekday and quarter-hour effects
  - post-cascade continuation vs reversal
  - liquidity sweeps, BTC-regime relative strength, hot-list attention, hot-basket reversal, ETH/BTC ratio
- Method: IS Apr–Jun pick, OOS Jul–Nov untouched, monthly walk-forward, 0.24% RT + funding. Results: research/overhaul/at13/RESULTS.md.
- Result: nothing clears the bar on its own; no config has IS t>2 and OOS t>2.
- Only candidate: delayed down-cascade CONTINUATION short (4 ATR / 30-min drop on 3x volume; short 90 min later if still below; 3 ATR stop, 2R, 24h):
  - IS +0.51R, OOS +0.15R, 0.65 trades/day; 60% of 384 neighbours OOS-positive; not latency sensitive.
  - Correlation with existing desks ≤ 0.19.
  - Alone at 3% risk: OOS +45%. Added to the desk6 W15 list at 2% risk: OOS +202% → +277%, median days to 2x 79 → 65.
  - Proposed as a paper leg, not wired.

## 2026-12-05 00:28–01:01 ICT: AT-18 meta-labeling research (paper, research only, nothing wired)
- research/overhaul/at18/RESULTS.md. Ridge/logit/LightGBM/XGBoost scorers on about 70 pre-entry features were tested with a purged monthly walk-forward (24h embargo, exits before the fold start), 216 configs, and label-permutation controls (BACKTEST). desk6/desk8: the stretch rule beats every model, so desk8 stays. W60, main/hf, fast: no model helps. desk5 pump: the only clear win (10/10 models positive; ridge and ensemble beat 20/20 shuffles; skipping the worst tercile turns Jul–Nov +20% DD 55% into +145..240% DD 38–40%, and +399% DD 44% on top of the desk9 BTC rule), but there is no lift in May–Jun. Saved model/pump_ridge_cheap.json + pure-Python model/meta_score.py (not wired). Fixed a feature-coverage leak for fast-desk trades (daily OI/book archives existed only on AT-12 trade days).

## 2026-12-05 00:25–01:18 ICT: AT-14 shared market-data feed (Palm t85u: "burn more usage"; cut desk6 entry delay)
- **Why:** AT-10 showed desk6's edge falls from +0.15R to +0.03R when entry is 2 minutes late. The roll desks were waiting a fixed 3 s after each 1m close, then spending ~0.7 s on REST (median 3.70 s bar-close → signal, p90 4.40 s, max 8.70 s; ~25 Binance kline calls/min/desk).
- **Host probe (this box):** `wss://fstream.binance.com/stream` and `/ws` time out (same geo-block pattern as fapi.binance.com 451). **`wss://fstream.binance.com/market/stream` works** (~1.1 s handshake, kline close events ~40 ms after exchange time; median close-event lag 0.25–0.32 s, a few illiquid coins up to ~3 s). `fstream.binancefuture.com/stream` also works. `fstream-auth` redirects to binance.com. Spot `data-stream.binance.vision` works but is not USDT-M. Gate.io futures WS works (kept as a documented fallback, not used as the primary).
- **New service** `pdesk/feed.py` (supervisor `pdesk/feed_keep_alive.sh`, status `pdesk/feed/status.json`, localhost HTTP `127.0.0.1:8099`): public streams only, no keys. Subscribes to `!ticker@arr`, `!markPrice@arr@1s`, `!forceOrder@arr`, and `kline_1m` for the hot top 40 + every open pdesk position + symbols desks ask for. Desks read it through `pdesk/feedc.py` and fall back to their old REST path per call (`"feed": false` in a desk.json turns it off).
- **Ban rule:** the feed never connects while `pdesk/binance_ban.json` is active, disconnects if the file becomes active, and an HTTP 418/429 on the handshake extends the file (final, no retry). Reconnect back-off 5 s → 120 s.
- **Desks:** roll desks (desk6/7/8) take new closed 1m bars, the hot ranking and the entry price from the feed, and wake on the websocket bar close (wait ≤ 1 s). 15m desks (desk4/5/9) take the ranking, 1m bars for open positions, marks and entry price from it; 15m klines are still REST. desk.json / desks.json / btc_trend_size (AT-19) were not overwritten. Restarts only via each desk's keep_alive.sh; ledgers and positions kept. Feed added to `ops/guardian.py` ensure + `ops/health.json`.
- **Measured latency** (desk6/7/8, Binance source, from cycles.jsonl; bar close → signals computed):
  - Before (17:01–17:33 UTC, n=92): **median 3.70 s, mean 3.98 s, p90 4.40 s, max 8.70 s**.
  - After, steady (18:00–18:16 UTC, n=49, first history-reload minutes excluded): **median 1.38 s, mean 1.20 s, p90 1.46 s, max 1.58 s**. About 2.3 s faster. REST kline calls/desk-minute: mean 1.08, median 1, max 3 (was ~25).
- **Incident at 01:16 ICT:** a new Binance 418 (`-1003 Way too many requests`, IP 94.192.72.1) was written by pdesk (not the feed) at 18:16:01Z, until **07:36 ICT / 00:36:26Z**. Cause: each roll desk still REST-fetched the 2–3 coins whose websocket close arrived after the 1 s wait, and three desks did that at the same second; the 18:15 15m cycles also still fetch 15m klines over REST; other jobs on the box may have added load. The feed disconnected as soon as the ban file appeared and is not reconnecting. desk7/8 recorded the 418 and switched to Gate with `rest_calls=0` (no Binance retry); desk6 finished its 18:16 scan just before the 418, then rebuilt 1m history from Gate (29.5 s, one Gate 429 on MMTUSDT) and kept cycling with `rest_calls=0`. Roll desks do not open entries on Gate. Ban file is only ever extended; 418/429 stays final.
- **Follow-up on disk, not yet loaded** (no desk restart during the ban): if the feed is healthy, a late 1m close is skipped that minute instead of REST-fetched. Compact cycle logs now keep `skipped`. Will take effect on the next keep_alive restart after the ban ends.
- Backups before changes: `research/backup-20261205-at14/`. Old desks (paper.json, paper-meme.json, freqtrade, polybots, main/hf/fast processes) were not restarted.

## 2026-12-05 02:10 ICT: post-ban reload of the AT-14 follow-up (reliability, desk6/7/8)
- **Why:** the 18:16Z Binance 418 (until 07:36 ICT) came from roll desks REST-fetching late 1m closes at the same second. The fix (skip a late close that minute when the feed is healthy) is on disk in pdesk/engine_roll.py (01:17 ICT, compiles) but the running desk6/7/8 processes started 00:52–00:56 ICT and still run the old code; nothing was set to load it after the ban.
- **Change:** ops/post_ban_reload.sh, one-shot background job: waits until binance_ban.json "until" + 10 min, checks engine_roll.py compiles, then runs keep_alive.sh restart on desk6, desk7, desk8, 90 s apart (no burst), logging to ops/alerts.log. No Binance call is made during the ban. desk6/7/8 have 0 open positions, so nothing is flattened; ledgers stay in state/.
- **Evidence:** incident analysis in the AT-14 entry above (reliability change, no strategy/backtest impact).
