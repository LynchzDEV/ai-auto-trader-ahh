# grok desk changelog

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
