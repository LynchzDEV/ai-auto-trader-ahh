# Grok desk strategy research: walk-forward report (2026-12-03)

The harness started from เปี๊ยก's REDESIGN_HANDOFF.md and data. Code is in harness/ (copied from /workspace/ahh-bt and /home/box/ahh/research/grokdesk-bt). Logs are in logs/.

## Setup
- Data: Binance USDT-M perps from data.binance.vision, 2026-04-01 to 2026-12-01.
  - 935 symbols, delisted ones included.
  - 5m bars, funding and OI for every symbol-month in the universe.
- Universe: point-in-time top 10 each hour.
  - Score = 0.5·range24% + 0.3·|chg24%| + 3·log10(qv24/1e6), with qv24 ≥ 10M.
  - Built from trailing data only, so there is no survivorship bias.
  - It matches the desk scanner's new `score_mode: plain`.
- Signals form on a closed 15m bar. Entry is at the open of the 5m bar that starts `delay` minutes after the close.
  - Default delay is 5 min. delay=0 means "at the bar close", which is what the desk rule engine now does.
- Exits are simulated on 5m bars:
  - The stop is checked before the target. A gap open fills at the open.
  - The trailing stop ratchets from the bar extreme.
  - Max-hold exit.
- Costs:
  - Fee 4 bps plus slippage 8 bps per side (the desk's own settings), so 0.24% round trip.
  - Real funding from the fundingRate files.
- Portfolio:
  - Risk-% sizing: notional = equity·risk/SL. Capped at 20x and 50% margin.
  - At most 4 positions, one per symbol.
  - A 20% daily loss halts trading for the rest of the day.
  - A 40% drawdown kills the run. This is measured on realized equity; the live desk measures it mark-to-market, which is stricter.

## 1. Walk-forward, all families
- Method:
  - Train on 3 months, test on the next 1, rolling: Apr–Jun→Jul, May–Jul→Aug, Jun–Aug→Sep, Jul–Sep→Oct, Aug–Oct→Nov.
  - On each train window, pick the config with the best Calmar (return / maxDD). It needs at least 30 trades and must not be killed.
  - Risk is 2% per trade. Each test month starts fresh, and the monthly results are chained.

| family | grid | OOS Jul–Nov chained | OOS trades | win | worst test-month DD |
|---|---|---|---|---|---|
| wick reversal (any side) | 8,960 | **+20.5%** | 76 | 42% | 16.6% |
| wick reversal, side=both only | 3,072 | **+62.0%** (top-5 avg +37.5%, top-20 avg +21.7%) | 106 | — | 21.4% |
| wick reversal, side=long only | 2,816 | +2.4% (top-5 +4.8%) | 95 | — | 16.6% |
| breakout (16/48/96 bars, vol filter) | 2,304 | **−67.5%** | 587 | 39% | 39.5% |
| trend pullback | 768 | −7.4% (no config passed train in 3 of 5 windows) | 465 | 47% | 43.2% |
| funding squeeze | 512 | −45.9% | 243 | 33% | 25.3% |
| pump fade | 576 | −19.7% | 74 | 34% | 17.3% |

- Breakout had the largest in-sample result in the handoff (+193%), and it is the worst out of sample. It is curve-fit.
- The median config of every family loses out of sample.
- Only wick reversal holds up.
- The side=both wick config `w 2.5, vol 4, rsi±5, SL 3·ATR, TP 4R, hold 24h` won the train window in 4 of 5 rolls. It is stable.

## 2. Frozen-config test (leg A, the clean OOS number)
- Leg A: wick fade, both sides. Params chosen on Apr–Jun only, then run continuously on Jul–Nov.

| run | return | maxDD | trades | win |
|---|---|---|---|---|
| Apr–Jun (train) 2%, delay 5 | +56.7% | 9.9% | 34 | 47% |
| **OOS Jul–Nov 2%, delay 0** | **+36.3%** | 21.5% | 89 | 34.8% |
| **OOS Jul–Nov 3%, delay 0** | **+52.0%** | 30.7% | 89 | 34.8% |
| OOS 3%, delay 0, 2x slippage | +43.8% | 31.7% | 89 | 34.8% |
| OOS 2%, delay 5 | +31.5% | 23.5% | 90 | 33.3% |
| OOS 3%, delay 5, 2x slippage | +36.6% | 35.2% | 90 | 33.3% |
| OOS 3%, delay 10 | −32.0% (killed) | 41.8% | 67 | 29.9% |
| OOS 3%, delay 15 | +3.5% | 32.2% | 88 | 33.0% |
| OOS 4% / 5%, delay 5 | +61.8% / +93.1% (both hit the 40% kill) | 40%+ | | |

- Monthly (3%, delay 0):

  | month | return |
  |---|---|
  | Jul | +0.8% |
  | Aug | −2.0% |
  | Sep | +10.5% |
  | Oct | +41.1% |
  | Nov | −1.3% |

  The gain is concentrated in October.
- Bootstrap of OOS per-trade R: mean +0.24R, median −1.03R. P(mean ≤ 0) ≈ 11%.
- Neighbours (3%, delay 0, wick w / vol v):
  - w 2.5–3.0 is positive at every vol threshold tried (+26% to +66%).
  - w 2.0 fails (−36% to −42%, killed).
  - Do not loosen the wick threshold below 2.5.
- **Latency matters.** Entering 10–15 min late wipes the edge. That is why the rule now runs inside the desk at bar close + 8 s and not through the 15-min Grok routine.

## 3. Leg B (the handoff's in-sample lead) and the combo
- Leg B: buy lower wicks of 1.5·ATR on 2x volume with RSI ≤ 40 and the close in the upper half.
  - SL 3·ATR, no TP, trailing stop from +1R at a 0.7R distance, 4h max hold.
- Caveat: these params came from the handoff's grid over the full Apr–Nov period, so its Jul–Nov numbers are **not** clean OOS. The walk-forward selector restricted to long-only did not find it (+2.4%).
- Checks in its favour:
  - On Apr–Jun alone it ranks 76/8,960 by Calmar: +17.5%, 9.0% DD, 48 trades.
  - It is positive in all 8 months at 2% risk: +8.6, +14.3, +5.1, +4.7, +1.5, +6.0, +5.4, +16.0%.
  - Jul–Nov at 2%:
    - delay 0: +37.8% / 11.8% DD / 121 trades / 54% win
    - delay 5: +47.9% / 9.2% DD
    - delay 10: +9.4%
    - delay 15: +13.0%
    - 2x slippage: +30.6%
  - It is more latency-tolerant than A.
- Combo A+B: A has priority on the same symbol and bar. Shared slot pool of 4, delay 0.

| risk/trade | Apr–Jun | Jul–Nov |
|---|---|---|
| 2% | +67.9% / DD 9.8% / 73 tr | +74.4% / DD 24.1% / 197 tr / 44% win |
| **2.5% (deployed)** | +88.8% / DD 12.2% | **+95.3% / DD 29.4% / 197 tr / 44% win** |
| 3% | +111.5% / DD 14.6% | +116.6% / DD 34.3% |
| 2% with 2x slippage | +62.5% | +60.3% / DD 25.5% |
| 2% with delay 10 / 15 | +63.9% / +58.6% | −23.4% / +12.7% |

- Combo by month at 2.5%: Apr +23.7, May +18.5, Jun +28.7, Jul +9.6, Aug −1.2, Sep +14.5, Oct +34.6, Nov +17.1%. 7 of 8 months are positive. The worst monthly DD is 24%.

## Decision
- Deployed `wick_combo_v1` = leg A + leg B, 2.5% risk per trade, max 4 positions. The rule engine runs inside the desk at each 15m close.
- Why the combo and not A alone:
  - A is the only strictly walk-forward-validated rule, but its OOS P&L is lumpy (one big month).
  - B adds frequent, small, high-win-rate trades that were positive in every month, including the half it was not picked on.
  - Together they gave the best return/DD and the smoothest months.
- 2.5% and not 3%: the live desk's 40% kill is mark-to-market. At 3% the combo's realized DD (34%) leaves too little room.
- Honest expectations:
  - These are 8 months of data from one market regime.
  - Leg B's Jul–Nov numbers are partly in-sample.
  - The OOS edge of leg A has about an 11% chance of being zero or negative.
  - Plan on 25–35% drawdowns. Paper-trade at least 4–6 weeks before trusting it.

## Not modelled
- Drawdown kill on unrealized equity (the desk is stricter than the backtest).
- Gate.io fallback data when Binance rate-limits this IP. During a ban the scanner volumes and candles come from Gate, so the universe and signals can differ.
- Partial fills and depth on thin names. A flat 8 bps slippage is assumed, and the 2x slippage test covers part of this.

---

# 2026-12-04: health check and search for faster legs

## Health check (live desk, 2026-12-03 23:15 to 2026-12-04 07:30 ICT)
- **0 trades is real.** I recomputed every closed 15m bar on all 15 symbols the scanner put in its top 10, using both Binance (www.binance.com/fapi) and Gate candles (harness/fast/health_recompute.py, logs/fast/health_recompute_20261204.csv). That was about 33 bars per symbol per source, and it found 0 signals on either source.
  - The largest wick in the top 10 was 1.10·ATR on Binance (PARTIUSDT, 07:30 ICT) and 1.34·ATR on Gate. Leg B needs 1.5 and leg A needs 2.5.
  - The night was quiet. The desk did not miss any trade.
- **Box pauses → skipped bars.** The box VM gets paused between agent activity. The process clock (/proc uptime against wall time) shows about 3.4 h paused in 8.4 h.
  - As a result, 10 of the ~33 bars were skipped as "stale" (the desk woke 317–715 s after the close).
  - Several other bars were evaluated 2–4 min late.
  - This is not a code bug. Fix it outside the desk by having something wake the box at each 15m close (for example, run the decider routine on exact timing at */15).
- **Fixed: Gate fallback.** One HTTP 418 from Binance's rotating IPs made the rule fetch candles from Gate for the whole scan, because the klines call used a single try and a 90 s cooldown. Every scan in state.json had source=gate.
  - Gate volume differs from Binance: vol_ratio correlation was 0.79 over the night.
  - Change: the rule now always tries Binance 4 times before it falls back.
  - Change: the stale window went from 4 min to 5.5 min, which the backtest supports (delay-5 entries keep the edge, delay-10 entries lose it).
  - Commit 31f57c6 (local). I rebuilt and restarted the desk. rules-scan now shows source=binance, and the ledger integrity check is ok.
- `updated_at` in status.sh is the ledger's last trade event, not a heartbeat, so it stays at 14:27Z until the first trade. Use `last_cycle` for liveness.

## Faster legs (walk-forward, same data, costs and portfolio rules as above, 2.5% risk)
- Method:
  - Rolling train is 3 months, test is the next month (Jul..Nov), chained.
  - Selection is by train Calmar, with at least 60 trades.
  - "+combo" means the deployed A+B legs are fixed and the walk-forward-selected candidate leg is added (A > B > new leg priority, shared 4 slots).
  - Code: harness/fast/. Logs: logs/fast/.

| candidate | grid | leg alone OOS | +combo OOS | trades/day (+combo) | win | worst test-month DD |
|---|---|---|---|---|---|---|
| **wick_combo_v1 (deployed)** | — | — | **+95.3%** | 1.3 | 44% | 24.1% |
| 5m wick fade | 1,890 | −27.0% | +68.4% | 2.4 | 44% | 34.8% |
| 5m Bollinger/RSI mean reversion | 1,080 | −52.6% | −30.2% | 2.5 | 38% | 41.5% |
| 5m breakout/momentum | 810 | −20.7% | −30.6% | 2.5 | 42% | 40.3% |
| 15m short wick (w 1.5–2, vol 2–3) | 360 | +12.3% | +111.3% | 1.8 | 45% | 25.7% |
| 15m both-side smaller wick | 540 | +43.6% | +107.1% | 1.8 | 45% | 25.7% |
| combo at 3% risk (no new leg) | — | — | +116.6% (continuous DD 34.3%) | 1.3 | 44% | 28.3% |
| combo at 4% risk | — | — | chained +158.9%, but **the continuous run hits the 40% kill** | 1.3 | — | 36.1% |

- The median config of every 5m family loses in most test months. Faster 5m trading does not survive 0.24% round-trip costs plus funding on these names.
- The best extra leg, frozen as picked on Apr–Jun (fast/frozen_c.log), is a 15m short wick: w 2.0, vol 3, RSI ≥ 55, SL 2·ATR, TP 3R, 1h hold.
  - Combo+C Jul–Nov: +106.4%, DD 25.7%, 274 trades (1.8/day), compared with +95.3%, DD 29.4%, 197 trades for the base.
  - Leg C alone lost −13.3% on its own train window and made only +4.0% OOS.
  - Combo+C in-sample (Apr–Jun) is worse than the base: +77.6% vs +88.8%.
  - Changing the hold from 1h to 2h or 4h cuts it to +63% to +71%.
  - With 2x slippage it falls to +77.5%. With delay 5 it is +75.5%. With delay 10 it is killed.
- **Verdict: no clear winner, nothing deployed.**
  - No candidate trades several times a day and also holds up out of sample.
  - The short-wick leg C is a marginal, fragile improvement, and its gain is mostly in Aug and Oct. It goes on the paper watch list only.
  - Higher risk (3%) is the only lever that raised OOS return without curve-fitting, at a ~34% drawdown against the 40% kill. 4% gets killed.
- Not tested: a top-20 universe, because 5m data was only downloaded for top-10 symbol-months.

---

# 2026-12-04: phase 1 deployed config (wick_combo_v2_15m_1h)
- Broader research (cross-sectional momentum/reversal, funding carry, basket mean reversion, breakout, OI flow; all fail walk-forward) is in OVERHAUL_PLAN.md and research/overhaul/.
- Exact config, in one portfolio with 5m-resolved exits (research/overhaul/deployed_bt.py):
  - 15m legs A and B at 1.5% risk; 1h leg A at 1.0% risk
  - 6 slots, at most 4 per interval, one per symbol
  - margin ≤ 15% at ≤ 20x
  - 0.24% round trip plus real funding
  - 20% daily halt and 40% drawdown kill

| run | return | maxDD | trades | per day | win |
|---|---|---|---|---|---|
| Jul–Nov, delay 0 | +97.9% | 20.0% | 299 | 1.95 | 43.5% |
| Apr–Jun, delay 0 | +61.2% | 8.2% | 128 | 1.41 | 46.9% |
| Jul–Nov, 1h leg delayed 5 / 10 / 15 min | +103.3% / +121.1% / +72.3% | 18.6% / 14.3% / 18.8% | ~299 | | |
| 15m sleeve alone, Jul–Nov | +54.2% | 18.6% | 197 | 1.29 | 44.2% |
| 1h sleeve alone, Jul–Nov | +46.3% | 6.1% | 114 | 0.75 | 43.9% |
| v1 as before (15m at 3%, 4 slots), Jul–Nov | +116.6% | 34.3% | 197 | 1.29 | 44.2% |
| 2x variant (15m at 3% + 1h at 1.5%), Jul–Nov | +208.9% | 35.4% | 299 | 1.95 | 43.5% |

- Caveats:
  - Backtest, not live.
  - The 1h backtest universe excluded TradFi/stock perps; the live scanner does not.
  - Leg B is partly in-sample.
  - The 1h leg was chosen after looking at 1h research that covered Aug–Oct.

# 2026-12-04 14:00 ICT: why zero trades, and more trades without losing the edge (v3)
Engine: research/overhaul/r3/eng.py. 684 Binance USDT-M perps, 15m klines Apr 1 to Dec 1 2026, real funding, 0.24% round trip, exits on 15m bars with stop-first, so it is more pessimistic than the 5m-exit numbers above. Portfolio: 15m legs 1.5% risk, 1h leg 1.0%, 6 slots, 4 per interval, one per symbol, 20% daily halt, 40% kill. Universe = hot plain score ranked from rolling-24h 15m data. Backtest, not live.

## Universe staleness (lag.log), v2 config
| ranking used at the close | Jul–Nov ret | DD | trades/day | Apr–Jun ret |
|---|---|---|---|---|
| fresh at the close | +54.4% | 21.8% | 2.20 | +57.0% |
| 2 bars (30 min) stale | +59.5% | 21.1% | 1.78 | +46.4% |
| 4 bars (1h) stale, like live v2 | +8.9% | 25.0% | 1.37 | +35.6% |
| 8 bars (2h) stale | +14.0% | 25.1% | 1.24 | +27.8% |

## Trade-more grid (grid.log, 624 runs; rob.log; nb.log)
- Wider hot universes, same top_n for all legs (6 slots, 1.0x risk): top 12 +59.9%/25.4%/2.6 a day; top 16 +56.2%/26.7%/3.3; top 18 +63.4%/29.2%/3.6; top 20 +74.9%/29.0%/3.9; top 22 +43.8%/36.3%/4.2; top 25 −13%, killed. That's a cliff past 20.
- Excluding TradFi perps (MSTU, SNXX, ...) made Jul–Nov worse in every size (top 10: +44% vs +54%).
- Liquid-majors lists (top 20/30 by volume) and a hot10 + liq20 blend lost 19–40% in both periods. The edge lives in hot coins.
- Looser thresholds (leg A wick 2.0/vol 3; leg B wick 1.25/vol 1.5; 1h wick 2.0/vol 3), alone or combined, more trades but OOS mostly negative and often killed.
- Per-leg universes (nb.log), leg A at top 10 or 12, leg B and 1h at 15–22: every one of the 32 cells made Jul–Nov +52% to +81%, DD 21–27%, 2.9–4.0 a day; Apr–Jun +39% to +75%; 6–7 of 8 months positive.
- **No variant met the 4+/day target with the edge intact** (deploy rule: OOS ≥ 85% of +54.4%, DD < 30%). The best 4+/day runs were top 22 (+43.8%, DD 36%) and leg A 12/B 22/1h 22 at 3.95 a day.
- **Deployed: leg A top 10, leg B top 20, 1h top 18**, the middle of the plateau and not the peak:
  - Jul–Nov +70.1%, DD 23.2%, 3.54 a day, Calmar 3.02 (v2 fresh: 2.49)
  - Apr–Jun +63.3%, DD 13.6%, 3.12 a day
  - 7 of 8 months positive
  - Chosen after seeing Jul–Nov, so treat it as optimistic.

# 2026-12-04 14:10 ICT: market since v1 went live, and trend/regime short legs (Palm, 14:03 ICT)
## What the market did (Binance 1h klines, 2026-12-03 23:00 → 2026-12-04 ~14:00 ICT; research/overhaul/r4/mkt.py)
- BTC −6.2% (54,645 → 51,263): a −6.1% leg by 03:00 ICT, a bounce to −1.7%, then a steady bleed to the low. ETH −3.7%, SOL −0.8%.
- The top 30 perps by volume: median −4.3%, 28 of 30 down. Scanner names fell hardest: EVAA −26%, STRK −17%, KORU −17%.
- Why no shorts fired: the only short rule is leg A's (and the 1h copy's) **fade of an up-spike**, needing an upper wick ≥ 2.5 ATR on ≥ 4x volume with RSI ≥ 55. A steady bleed makes no up-spikes. Leg B is long only. The closest call of the night was a short: STABLEUSDT, upper wick 2.3 ATR on 5.7x volume (13:15 ICT). By design the desk has no trend-following short.

## Short legs tested (research/overhaul/r4/short.py, short_summary.log, comb.log)
Same engine as above (15m-bar exits, 0.24% round trip, real funding, shorts collect positive funding). 348 configs, each leg alone at 1% risk, 3 slots:
- Universes: hot top 10/20 and liquid top 20/40.
- Regime filters: none, BTC below its 200h EMA, BTC 50h < 200h EMA, BTC down over 24h.
- Exits: fast (2 ATR, 3R, trailing), trail (3 ATR, trailing at 1R), or tp (2.5 ATR, 2R).
- Families:
  - **Breakdown:** 1h close below the prior 24/48h low, volume filter.
  - **Trend pullback:** the coin's 50h EMA is below its 200h EMA, the bar pokes above the 20h EMA and closes back under it, RSI 45–62.
  - **Cross-sectional:** in a down regime, short the 2–3 weakest coins by 24h return every 4h or 24h.

Results:
| family | configs positive Apr–Jun | configs positive Jul–Nov |
|---|---|---|
| breakdown | 7% | 51% |
| pullback | 23% | 19% |
| cross-sectional | 19% | 6% |

- **Walk-forward (pick by Apr–Jun Calmar, then look at Jul–Nov):** the pick was cross-sectional hot top 20, BTC 24h down, tp exits. It made +12% in Apr–Jun but +0.5% in Jul–Nov. Added to v3 it gave 4.4 trades a day, Jul–Nov +66% but DD 32.1%. **Fails the DD bar.**
- Picked in hindsight on Jul–Nov, added to v3 (6 slots, short cap 2):
  - Breakdown hot 20, BTC < 200h EMA, 48h low, trail: Jul–Nov +92.2% / DD 21.3% / 3.9 a day; Apr–Jun +54.6%. The leg alone lost 2.7% in Apr–Jun.
  - Same with no ATR cap: Jul–Nov +117% / DD 28.4% / 5.5 a day; but Apr–Jun drops to +34.9%.
  - Pullback hot 10, BTC 50h < 200h EMA, trail: Jul–Nov +81.8% / DD 24.4% / 4.3 a day; Apr–Jun +55.6%. The leg alone was flat in Apr–Jun (0.0%, DD 10%).
- **Decision: no short leg deployed.**
  - No short config passed a walk-forward selection.
  - The ones that look good were picked after seeing Jul–Nov, from families where most configs lose. That is the pattern of a lucky pick, not an edge.
  - Jul–Nov contained the downtrends, so any short looks good there.
  - Best candidate to paper-test next, with more data (e.g. 2024–2025 bear legs): breakdown below the 48h low on the hot top 20 with a BTC-below-200h-EMA gate.

# 2026-12-04 14:35 ICT: Palm's old "main" strategy as a deterministic benchmark (research/palm-old/main-strategy.json)
Data: Binance 5m klines plus 5m open interest from data.binance.vision metrics (99.6% coverage) for the hourly hot top-10 universe, Apr 1 to Dec 1 2026. 15m bars are built from the 5m bars. Costs are 0.24% round trip plus real funding. Scripts and logs: research/overhaul/r5/ (old.py, old_summary.log, expct.log, feb.log, today.log). Backtest, not live.

## Rule translation of the prompt
Every rule fires at the bar close; entry is at the next bar's open.
- **Breakout:**
  - close above the prior 20-bar high (or below the low for shorts), volume ≥ 2x the 20-bar mean, MACD histogram in the same direction
  - RSI < 82 for longs (> 18 for shorts)
  - not exhausted: |close − EMA21| ≤ 3 or 5 ATR
  - OI confirming: price up with OI up for longs, price down with OI up for shorts
  - trend-aligned with EMA9 vs EMA21, or counter-trend with 2x volume and OI.
- **Pullback:**
  - EMA9/21 aligned with a spread ≥ 0.3%; close within −4% to +0.5% of EMA9 and on the right side of EMA21
  - volume ≤ 1.5x; EMA cross ≤ 36 bars ago (early/mid)
  - no OI reversal against the trade.
- **"Score 4/4" trend entry** (the setup in Palm's logs):
  - EMA9 > EMA21 and close > EMA9, RSI 50–75, MACD histogram > 0, early move
  - OI up 4h with price up 4h; shorts are the mirror.
- **Exits:**
  - SL at the 10-bar swing, clamped to 3–8%; TP at 3R (≥ 3.5%)
  - trailing from +1.5% at 0.8%; no max hold beyond 3 days.
  - The smart loss cut (−8%) and guaranteed profit are not modelled: −8% is outside the 8% max SL anyway.
- **Sizing:**
  - original: 20% margin × 10x (2x equity notional per position), max 3
  - or 1.5% risk with 3 or 6 slots.
- **Kill switch:** 40% DD, same as the desk.
- Variants: 245 in all, for each of 5m and 15m. They cover the entry types, OI on or off, both sides vs short only, and exhaustion at 3 or 5 ATR.

## Results
- **Every variant loses money per trade after costs, on both timeframes and in both periods** (expct.log).
  - The gross edge is about zero: −0.05% to +0.07% per trade before costs. Costs plus funding are about 0.24%.
  - So it nets −0.17% to −0.28% per trade, −0.04 to −0.08 R.
  - The win rate of ~65% comes from the tight 1.5%/0.8% trailing stop: many small wins, fewer but full-size losses.
- The benchmark (breakout + pullback, both sides, OI on):
  - 5m at 1.5% risk: Apr–Jun −36.7%, Jul–Nov −28.5%; about 7–9 trades a day, then it hits the 40% kill.
  - 15m: −36.6% / −34.4%, killed.
  - With the original 2x-equity sizing: −20% (5m) and −34% (15m) in Apr–Jun, killed.
- 98% of all variants hit the 40% kill in Jul–Nov, and 97% in Apr–Jun.
  - The few positive totals are all 2x-equity sizing, with DD > 40% and killed. One period positive means the other is negative, so it's coin-flip variance.
  - The walk-forward pick (best Apr–Jun Calmar) lost 30% in Jul–Nov.
- Trend-short logic: short-only variants were the worst, from −0.2% to −2.4% per trade.
- **Decision: not deployed.** It fails every part of the bar.
- **Today's down move** (today.log, 20 scanner/major coins, 2026-12-03 23:15 ICT onward):
  - The rule version would have shorted:
    - 5m, OI on: 85 trend-score short signals (HYPE, SOL first, from 02:20 ICT) and 237 pullback shorts (STABLE, PARTI, NEAR... from 00:10 ICT)
    - 15m: 0 to 278 short signals, depending on entry type and OI
  - But it would also have fired 2–566 longs in the same window. Over 8 months the short side of this logic lost money.
- **Sanity check against Palm's logs** (feb.log; 14 BUY/SELL entries, 2026-01-16 and 2026-02-03):
  - On 5m, 11 of 14 logged entries had the same-side rule signal within the prior 30 minutes:
    - "score 4/4" or pullback for the ZIL, AUCTION, BTR and FHE longs and the RIVER short (01:22Z)
    - and the HYPE long at 02:32Z.
  - Three later HYPE longs (04:17–04:58Z) did not match. RSI was near or above 75 and the move had aged.
  - On 15m, 6 of 14 matched.
  - So the translation captures what the old AI actually took. The sample is tiny and its +24.03 HYPE win is not evidence of an edge.

## Old app's guards and the TradFi coins (research/overhaul/r5/guards.py, guards_clean.log)
Setup: Palm's app log for 2026-12-04 07:12–07:17 UTC showed 0 trades from 6 AI proposals, all blocked by the app's own guards. So I ran the rule version (breakout + pullback + score-4/4, both sides, 1.5% risk, 3 slots) with each guard switched on alone and all together, on 5m and 15m, OI on and off, with tokenized stocks and metals included or excluded.

Guards modelled:
- EMA spread ≥ 0.3% ("weak trend")
- volume ≥ 1x average ("volume unhealthy")
- not within 1% of the 48-bar high or low ("support/resistance FOMO")
- the R:R gate: the natural target (48-bar high or low) must be ≥ 3x a stop floored at 3%. This reproduces the conflict in the log, where the SL floor of 3% against a fixed TP makes R:R < 3.
- Fib and liquidation blocks were not modelled (no data).

Results:
- **No guard adds out-of-sample value.** Every guard combination still loses 0.19–0.52% per trade in Jul–Nov, and all hit the 40% kill.
  - The FOMO guard is the only one that helps at all, by 0.01–0.03% per trade, still negative.
  - The R:R gate cuts 80–95% of trades and makes the per-trade loss worse. It blocks every breakout by construction, because a breakout's natural target is above the old high.
  - All guards together on 5m with OI made Apr–Jun +12.9% (DD 17%) but Jul–Nov −37%, killed. That's an in-sample fluke.
- **Tokenized stocks and metals** (SOXS, NVDA, MU, XAU, ... flagged TradFi): excluding them changed the per-trade result by only ±0.02%, in no consistent direction.
  - In the wick strategy, excluding TradFi made Jul–Nov worse (top 10: +44% vs +54%), so v3 keeps them.
- So the old stack is self-contradictory and over-filters, as the log shows. But taking the guards off does not uncover an edge either: the core entries have about zero gross edge on these coins.
