# Active strategy: wick_combo_v3_fresh_scan (rule engine, paper only)

Adopted 2026-12-04 14:01 ICT (zero-trade investigation, Palm's mandate of 13:49 ICT). It is v2 (adopted 11:13 ICT) with a fresh scanner ranking at every 15m close and wider universes for leg B and the 1h leg. Backups: v2 in research/backup-20261204-fix2/, v1 in research/backup-20261204-phase1/.
Research and numbers: research/BACKTEST_REPORT.md, research/overhaul/ (deployed_bt.log = this exact config).

## In plain words
The desk fades big volume wicks on the hottest USDT perps (leg A: top 10, leg B: top 20, 1h leg: top 18; ranking refreshed at every 15m close) by itself, right after each bar close, on two timeframes. Capital is split 50/50 between them:
- **15m sleeve** (risk 1.5% per trade, up to 4 open). Runs at every 15m close:
  - Leg A fades a huge wick in either direction on a volume spike (stop 3 x ATR, target 4R, max 24h).
  - Leg B buys smaller lower wicks on a volume spike (stop 3 x ATR, trailing from +1R at 0.7R, max 4h).
- **1h sleeve** (risk 1.0% per trade, up to 4 open). Runs at every 1h close:
  - Leg A_wick_fade_1h uses the same rule as leg A on 1h bars, with ATR/RSI/volume on 1h (stop 3 x ATR1h, target 4R, max 24h).
  - Its parameters are leg A's, unchanged; nothing was re-fitted.
- At most 6 positions in total and one per symbol. If both sleeves fire on the same symbol, the 15m one goes first.

### v3 changes (2026-12-04 14:01 ICT)
- **Fresh universe (bug fix).** The scanner ranking used to refresh once an hour, so at a bar close the rules scanned coins that were hot up to 60 min ago. The backtest universe is the ranking at the close. With a 1h-stale ranking the backtest edge mostly disappears (Jul–Nov +54% → +9%, 2.2 → 1.4 trades/day; research/overhaul/r3/lag.log). Now `rules.scan_at_close: true` re-ranks (one Binance ticker call) right before the rules at every 15m close.
- **Tickers from Binance only when possible.** The ticker list retries Binance 4 times before falling back to Gate.io. One overnight scan used Gate's list (universe 159 instead of ~530), which ranks different coins.
- **Wider universes per leg** (`top_n` per leg): leg B 10 → 20, 1h leg 10 → 18, leg A stays at 10. Chosen from the middle of a smooth plateau (B 15–22 × 1h 15–22 all gave Jul–Nov +54% to +81%, DD 21–27%, 7 of 8 months positive). Leg A, looser thresholds, top 25+, liquid-majors lists and blends all lost money out of sample (research/overhaul/r3/grid.log, rob.log, nb.log).
- Stale-bar log lines now print the bar's open time.

### Phase-1 changes (2026-12-04)
- Desk wakes exactly at bar close + 3 s (was + 8 s, and up to 5 s polling slack). Rules run before the hourly scanner refresh.
  - Observed: the 15m scan finished about 5.4 s after the close.
- Stale windows: 15m entries are skipped if the desk wakes more than 330 s after the close; 1h entries if it wakes more than 600 s after.
  - Backtest: the 1h leg kept its edge at 5–10 min delay and weakened at 15 min.
- The box VM still pauses between agent runs, so bars can be missed. Only an external wake fixes that (see the decider section).

## Exact rule (Go: /home/box/ahh/server/grokdesk/rules.go, branch cursor/grokdesk-phase1-1h-leg; parameters: desk.json "rules")
The 15m legs run at every 15m bar close (desk cycle at :00/:15/:30/:45 + 3 s). The 1h leg runs at every :00 + 3 s. Each leg runs on scanner symbols with rank ≤ its `top_n` (A 10, B 20, 1h 18; default `rules.top_n` 10).
The 15m section below describes the 15m legs. The 1h leg is identical to A_wick_fade on 1h klines, with `min_bars` 100, `risk_pct` 1.0 and a stale window of 600 s.

**Data and indicators**
- Last 499 x 15m klines from Binance www fapi, with Gate.io as the fallback. Closed bars only.
- Needs ≥ 220 consecutive bars.
- ATR14 and RSI14 are Wilder.
- vol_ratio = bar quote volume / mean quote volume of the previous 20 bars.
- lower wick = min(open, close) - low. upper wick = high - max(open, close).

**Signals.** Legs are tried in order; the first leg that fires wins.

| leg | side | wick ≥ | vol_ratio ≥ | RSI | close position | SL | TP | trailing | max hold |
|---|---|---|---|---|---|---|---|---|---|
| A_wick_fade | LONG | lower 2.5·ATR | 4 | ≤ 45 | ≥ mid of bar | 3·ATR | 4·SL | none | 24h |
| A_wick_fade | SHORT | upper 2.5·ATR | 4 | ≥ 55 | ≤ mid of bar | 3·ATR | 4·SL | none | 24h |
| B_long_wick | LONG only | lower 1.5·ATR | 2 | ≤ 40 | ≥ mid of bar | 3·ATR | none | activates at +1·SL, distance 0.7·SL | 4h |

**Execution**
- SL % = 3 x ATR / close, clamped to [0.5, 8].
- Entry is immediate at the mark price. There is no confirmation wait and no safety penalty, and confidence is set to 99.
- Size: notional = equity x leg risk % (15m 1.5%, 1h 1.0%) / SL%. Leverage is the smallest that keeps margin ≤ 15% of equity, up to 20x.
- At most 6 positions (4 per interval), one per symbol. When more signals fire than there are slots, the highest vol_ratio goes first.
- Desk safety still applies:
  - A 20% daily loss halts new entries.
  - A 40% drawdown trips the kill switch, which flattens everything.
- Settings that are off so they don't fight the rule: guaranteed profit, profit-drawdown close, signal confirmation, entry safety and noise zone.
- Universe: scanner `score_mode: plain`, re-ranked at every 15m close right before the rules (`rules.scan_at_close`), plus the hourly refresh for the decider.
  - Score = 0.5 x range24h% + 0.3 x |chg24h%| + 3 x log10(qv/1e6).
  - Quote volume must be at least 10M.

## What the 15-min decider routine (ahh-desk-decider) must do
Schedule: run at **exact** timing on minutes 0, 15, 30 and 45 (Asia/Bangkok cron `0,15,30,45 * * * *`). Each run wakes the box, so the desk can catch the bar close. On flexible timing the box sleeps through closes, and those bars are skipped as stale.
1. Run `./brief.sh`. Read the RULE ENGINE block (signals on the last 15m bar and their outcomes) and the desk/position lines.
2. Write `./write_decision.py --hold --reason 'rule mode: <one-line status>'`. Both sleeves (15m and 1h) are mechanical. The 1h scan state is in state.json `rules.by_interval.1h`, and its log lines read `rules[1h]: ...`.
   - **Do NOT open discretionary LONG/SHORT.**
   - **Do NOT send --settings.**
   - The edge depends on fast, mechanical execution. Late or extra trades ruin it: a 10–15 min delay turned the backtest negative.
3. CLOSE (confidence 100) is allowed only for a clear data or desk fault, such as a delisted symbol or a broken mark price. Say why.
4. Put anomalies in the reason:
   - every signal shows ERROR
   - the request is older than 15 min
   - the kill switch is on or entries are halted
   - the desk process is not running (`./keep_alive.sh status`)
   Do not try to fix the desk from the routine.

## Switching off or rolling back
- Stop new rule entries: set `"rules": {"enabled": false, ...}` in desk.json, then run `./keep_alive.sh restart`. The ledger and positions are kept.
- Back to wick_combo_v2 (hourly ranking, top 10 for all legs): restore research/backup-20261204-fix2/desk.json, then restart.
- Back to wick_combo_v1 (15m only, 3%): restore research/backup-20261204-phase1/desk.json, then restart. The new binary runs v1 configs unchanged.
- Old discretionary mode: restore research/backup-20261203/{desk.json,palm-strategy.json}, then restart.

## Expectations for wick_combo_v3 (backtest, not live; same costs and funding; 15m-resolved exits with stop-first, which is more pessimistic than the 5m exits below; research/overhaul/r3/nb.log)
- Jul–Nov: +70.1%, max DD 23.2%, about 3.5 trades a day. v2 with a fresh ranking in the same engine: +54.4%, DD 21.8%, 2.2 a day. v2 as it actually ran live (1h-stale ranking): about +9%, 1.4 a day.
- Apr–Jun: +63.3%, DD 13.6%, 3.1 a day. 7 of 8 months positive.
- 4+ trades a day was not reachable without losing the edge: top 22–25 for every leg or looser wick/volume thresholds gave 4–5 a day but OOS fell to +34% or below, often hitting the 40% kill.
- The universe choice was made after seeing Jul–Nov, so treat these as optimistic. Judge after 4–6 weeks of paper trading.
- **Why not the old 5m EMA/MACD/OI strategy?** It traded every ~30 min, but a rule version of it loses about 0.2% per trade after fees and funding on both 5m and 15m, and hits the 40% kill in both test periods (research/BACKTEST_REPORT.md). Trading often is not the same as making money.
- **No trend-following shorts.** The only short is a fade of an up-spike (leg A and its 1h copy). In a steady sell-off like the night of 2026-12-03 (BTC −6%), the desk can sit flat. Short legs for downtrends were tested and none passed walk-forward (research/BACKTEST_REPORT.md).
- Zero trades for 14–15h happened in 32–47% of random windows in the v2 backtest; v3's higher rate makes it rarer, but quiet nights will still happen.

## Previous: expectations for wick_combo_v2 (backtest, not live; desk costs 0.24% round trip + real funding; 5m-resolved exits; research/overhaul/deployed_bt.log)
- Jul–Nov (OOS for the 1h leg): +97.9%, max DD 20.0%, 299 trades (about 2 a day), 43.5% win rate. No kill.
- Apr–Jun: +61.2%, DD 8.2%, 128 trades (1.4 a day).
- Each sleeve alone over Jul–Nov:
  - 15m at 1.5%: +54.2% / DD 18.6%
  - 1h at 1.0%: +46.3% / DD 6.1%
- For comparison, the old 15m-only at 3%: +116.6% / DD 34.3%. v2 gives up some backtest return for a much smaller drawdown and about 50% more trades.
- The 2x-size variant (15m at 3% + 1h at 1.5%) made +208.9% / DD 35.4% in the same backtest. It is not deployed.
- Caveats:
  - 8 months of data, one regime.
  - Leg B was partly fit on Jul–Nov.
  - Moving leg A to 1h was tried after 1h research had looked at Aug–Oct, so there is some researcher bias.
- Expect 0–4 trades on a typical day and quiet nights with none, plus losing streaks. Judge it after 4–6 weeks of paper trading.

---
Previous expectations (wick_combo_v1):
- Combo at 3% (deployed 2026-12-04 07:51 ICT; all other settings unchanged, including the 40% kill switch):
  - Apr–Jun: +111.5%, DD 14.6%
  - Jul–Nov: +116.6%, DD 34.3%, 197 trades, 44% win rate
- Combo at 2.5% (previous size):
  - Apr–Jun: +89%, DD 12%
  - Jul–Nov: +95%, DD 29%, 197 trades, 44% win rate
  - 7 of 8 months positive
- Clean walk-forward OOS for leg A alone at 3%: +52%, DD 31%, 89 trades.
- Leg B's parameters were partly fit on Jul–Nov.
- Expect drawdowns around 34%, and losing streaks. The 40% kill switch is close. Judge it after 4–6 weeks of paper trading, not days.
