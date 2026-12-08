# Desk improvement attempts (paper only). Every pass is logged here; applied ones also go in research/CHANGELOG.md.

## 2026-12-05 09:15-09:35 ICT: pass 1 (desk-improve-loop), target: desk6/7/8 entries lost during Binance outages
- **Health at start:** all desks up, no problems; ban file expired 07:36 ICT.
- **Target and why:** from real ledgers desk6/7/8 had 0 closed trades in 11.8 h; 102 of 112 signal-minutes on desk6 were skipped because the desk was on Gate data (`entries_on_gate` false) for 6.4 h.
- **Idea:** allow entries on Gate-fed signals during a Binance outage (`roll.entries_on_gate: true`).
- **Backtest (not live):** 4.25-day window, 343 coins, same signal code. Binance W15 86 trades -0.165R, Gate W15 187 trades -0.248R; W60 Binance 73 -0.020R vs Gate 91 -0.125R. Only ~70% of Binance signals reproduce on Gate; Gate-only signals -0.29R (W15, n=128) / -0.34R (W60, n=40). 8 real missed live signals simulated: -0.15R mean. The rank-filtered samples (4-22 trades) are too small to say anything. No out-of-sample win.
- **Result: DROPPED. Nothing changed, no restarts.** Details: research/overhaul/at23/RESULTS.md.
- **Side finding:** desk6 and desk7 identical equity is expected (same single COMPUSDT W60 long, same size, opened by the same minute scan).

## 2026-12-05 11:13 ICT: pass 2 (desk-improve-loop), target: fast desk giveback (realized 1,273 -> 1,075)
- **Health at start:** all 11 desks up, no problems; ban expired 07:36 ICT; feed connected. fast 1,130.5 (realized 1,074.7 + 56.3 open uPnL, 10 open, day -2.8%).
- **Target and why:** biggest live leak. Real ledger (42 closed): the giveback is 10 trades 06:00-08:25 ICT with 9 stops (-198 USDT): 5 T5 longs (incl. BVOL -62.4 Gate artifact), 3 T5 shorts, 1 T15 short. All 42: T5 short +200.5 (22 trades), T5 long -98.5 (18), T15 -27.4 (2), W5 0 trades. A cluster of stops after a short-side streak, not one bad exit.
- **Idea:** realized-equity drawdown throttle (AT-15 style T30 / T15 / tier / T20q) and, same family, a loss brake (no new entries rest of UTC day after 3/5/8 losses). Side/BTC filters, exits, risk, slots were already tested in AT-22 and not repeated.
- **Backtest (not live), AT-22 fast harness, IS Apr-Jun / OOS Jul-Nov:** current IS -47% DD 62% n423, OOS -37% DD 61% n526 (killed d16), bootstrap OOS P(2x in 180d) 4%, kill 96%. T30: IS -48%, OOS -36% DD 60%, P2x 4%, kill 96% (flat). T15: OOS -47%; tier: -44%; T20q: -53%. Brake N=3/5/8: IS -16%/-20%/+5% but OOS -48%/-42%/-39%; rolling OOS starts 0/45 reach 2x in every case (44-45/45 killed). Median days to 2x: n/a (no OOS rolling start doubles). Details: research/overhaul/at24/RESULTS.md.
- **Result: DROPPED. Nothing changed, no restarts.** Wins only IS; the trend legs have negative per-trade R OOS, so sizing/brakes only change how fast it loses. Desk5 ridge (option b) left for a later pass (score logging from AT-21 is under a day old).

## 2026-12-05 13:10 ICT: pass 3 (desk-improve-loop), target: fast desk structural leak (trend legs lose out of sample)
- **Health at start:** all desks up, no problems; ban expired; feed connected. fast 1,117.7 at swap (realized +69.3, 43 closed, 10 open T5/T15 positions, DD 17%).
- **Target and why:** AT-22/AT-24 showed fast's T5/T15 trend legs have negative per-trade R OOS (T5 -0.054R, T15 -0.034R); sizing/brakes cannot fix that. Current fast config backtest OOS Jul-Nov -37%, DD 61%, killed day 16.
- **Idea:** replace the whole leg mix with a single OOS-positive 5m wick-fade leg (W5-strict family from AT-22), choosing among W5 cells on IS only, and preferring a cell that is not a pure copy of the w5 desk.
- **Backtest (not live), AT-22/24 fast harness (AT-10 ev_N5 events, 0.24% cost + funding, 10 slots, 60% kill, 30% day halt), IS Apr 2-Jun 30, OOS Jul-Nov; bootstrap P(2x in 180 d); rolling 3-day starts, 120 d horizon. research/overhaul/at25/fast_swap.log:**
  | config | IS ret/DD | OOS ret/DD/n | OOS R | boot OOS P2x / med 2x / pkill | roll OOS 2x / med / kill |
  |---|---|---|---|---|---|
  | current fast @2% | -47%/62% (kill d11) | -37%/61%/526 (kill d16) | -0.044 | 4% / never / 96% | 0/45 / n/a / 45/45 |
  | C1 w3 v10 top20 sl4 @3% (= w5 desk, 100% same trades) | +69%/18% | +128%/28%/177 | +0.178 | 78% / 116 d / 0% | 4/45 / 30 d / 0 |
  | C6 = C1 @4% (same trades) | +97%/22% | +181%/36%/177 | +0.178 | 85% / 89 d / 2% | 6/45 / 23 d / 0 |
  | C2 w3 v10 top10 rr3 sl3 @3% | +64%/12% | +48%/30%/82 | +0.203 | 40% / >180 d / 0% | 0/45 |
  | C3 w3 v6 top20 sl4 @3% | +85%/19% | +61%/46%/236 | +0.087 | 51% / 176 d / 3% | 1/45 / 34 d / 0 |
  | C4 w4 v10 top20 sl4 @3% | +31%/12% | -8%/27%/71 | -0.016 | 2% / never / 1% | 0/45 |
  | **C5 w2.5 v10 top20 rr2 sl4 @3% (picked)** | **+110%/23%** | **+65%/50%/265** | **+0.085** | **55% / 160 d / 5%** | **6/45 / 28 d / 0/45** |
- **Pick:** C5 = best IS return and IS P2x (95%) of the non-copy cells; only 68% of its trades overlap the w5 desk. C1/C6 do better OOS but are the w5 desk's exact trades. C5 beats current fast OOS on every measure (return, DD, P2x, kill rate, rolling starts). Risk: OOS DD 50% is close to the 60% kill.
- **Result: APPLIED** 13:21 ICT (fast only, settings-only). See research/CHANGELOG.md.

## 2026-12-05 15:13 ICT: pass 4 (desk-improve-loop), target: w5 0-trade bug check, then desk4 Cascade Fade
- **Health at start:** all desks up, no problems; ban expired; feed connected. desk4 948.4 (4 closed: BTW -47.7, COMP +56.8, BULLA -30.8, BULLA -29.9), 0 open.
- **1) w5 bug check: no bug.** The log has a 5m scan of the top-20 every bar 09:20-15:10 ICT (69/69 bars, 22-55 s after close, none stale), 0 signals. An independent recheck on Binance 5m klines (22 scanned coins, 71-72 bars each since 09:15 ICT) found 0 bars meeting wick >=3 ATR + vol >=10x + RSI + close-position; the only bar with wick and vol (IDOL 09:50, upper wick 3.0 ATR, 10.2x) had RSI 47.7 < 60, so it was correctly rejected. Backtest rate for the w5 config (AT-25 C1) is 177 OOS trades / 153 d ≈ 1.2/day, so 0 in ~6 h has a ~75% chance. It is just quiet.
- **desk4 ledger findings:** (a) the shown DD 26.4% is a display artifact: `peak` 1288.85 comes from one cycle where the new BULLA long was marked at a feed mark (0.0206) that lagged a 60% crash; realized peak is 1009.2, real DD ~6%. (b) Live vs backtest on Binance 15m/1m bars (research/overhaul/at26/drift.log): all 4 live signals fire in the backtest rule on the same bars. BTW short (01:30 ICT, entered during the 429/ban window) was stopped by the entry minute's OPEN (3.677), a price printed ~18 s before the fill (3.126); afterwards the price never reached the stop and fell to 2.64. That is engine drift: manage() checks the whole entry minute, including prices before the fill. Replaying every backtest trade on 1m (entrymin.log) shows it affects 4/379 trades (all IS, 0 OOS); a close-only entry-minute check would turn them into wins but relies on an intra-minute ordering guess, OOS unchanged (+27% both). Not applied, logged for later.
- **Idea tested (one):** per-coin cooldown after a losing trade (BULLA was re-faded 15 min after a stop in the same crash and lost again). Code research/overhaul/at26/cool.py, r8 harness (15m panel, hot-10, 0.24% RT + funding, 3% risk, 6 slots, 5x notional cap, 20% day halt, 60% kill), IS Apr-Jun / OOS Jul-Nov, bootstrap P(2x in 180 d), rolling 3-day OOS starts over 120 d. **Backtest, not live:**
  | config | IS n / R / ret / DD / P2x | OOS n / R / ret / DD | boot OOS P2x / med 2x / pkill | roll OOS 2x / kill / median ret |
  |---|---|---|---|---|
  | current | 138 / +0.052 / +12% / 35% / 40% | 251 / +0.041 / +13% / 38% | 42% / 81 d / 30% | 0/42 / 0/42 / -7% |
  | cooldown 2h or 4h | 136 / +0.046 / +9% / 35% / 38% | 246 / +0.051 / +21% / 36% | 45% / 85 d / 24% | 0/42 / 0 / -2% |
  | **cooldown 8h (picked)** | **133 / +0.070 / +20% / 33% / 47%** | **246 / +0.051 / +21% / 36%** | **45% / 85 d / 24%** | **0/42 / 0 / -2%** |
  | cooldown 24h | 133 / +0.070 / +20% / 33% / 47% | 241 / +0.061 / +30% / 36% | 49% / 84 d / 21% | 0/42 / 0 / +3% |
- **Pick:** 8h (ties 24h on IS; the smaller change). Every cooldown length beats current OOS (return, DD, P2x, kill odds, rolling median). Caveat: it only removes 5-10 OOS trades, so the gain is small and noisy; no rolling start reaches 2x either way, so desk4 still does not double on its own.
- **Result: APPLIED** 15:21 ICT (desk4 only). See research/CHANGELOG.md.

## 2026-12-05 17:05 ICT: pass 5 (desk-improve-loop), target: desk5 Pump Fade (976.6) and desk9 Pump Fade BTC-Sized (959.8), both below 1000
- **Health at start (17:02 ICT):** all 11 desks up, no problems; ban expired; feed connected. desk5 976.6 (5 closed, 0 open), desk9 959.8 (4 closed, 0 open). No desk config changed in the last 60 min (last: desk4 15:21).
- **Target and why:** the two pump-fade desks are the only ones under start. Real ledgers: desk5 closed = 2 stops before UAI + 3 UAI stops (-1.02R each) + 1 BLESS target (+2.99R).
- **Idea (one, queued since pass 2 as "desk5 ridge option b"):** act on the AT-18 `pump_ridge_cheap` score (already logged live since 09:11 ICT): skip the worst tercile, or size 0.5/1/1.5 by tercile; alone on desk5 and on top of desk9's BTC-7d rule. Test = purged monthly walk-forward (model trained only on pump trades exited before month start - 24h), May-Nov, scores from AT-18 (wf_cheap.pkl). Code research/overhaul/at27/wf27.py, log wf27.log (after the AT-18 noise at the top of the file is trimmed).
- **Backtest (NOT live), AT-10 port (2% risk, 6 slots, 5x notional cap, 20% day halt, 60% kill, 0.24% RT + funding). IS = May-Jun (WF, trained on 1-2 months), OOS = Jul-Nov. Bootstrap P(2x in 180 d), rolling 3-day starts (120 d):**
  | variant | IS n / R / ret / DD | OOS n / R / ret / DD | boot P2x IS / OOS, med 2x (OOS), pkill OOS | roll OOS 2x / kill / median ret |
  |---|---|---|---|---|
  | desk5 current | 376 / -0.030 / -46% / 60% | 1370 / +0.030 / +20% / 55% | 9% / 48%, 53 d, 48% | 1/42 / 0 / -32% |
  | desk5 + skip worst tercile | 254 / -0.071 / -59% / 61% | 948 / +0.066 / +145% / 40% | 2% / 75%, 65 d, 15% | 5/42 / 0 / +37% |
  | desk5 + size .5/1/1.5 | 371 / -0.052 / -57% / 61% | 1367 / +0.048 / +74% / 50% | 3% / 60%, 49 d, 38% | 3/42 / 0 / +4% |
  | desk9 BTC rule (current) | 470 / -0.001 / -57% / 61% | 1359 / +0.076 / +277% / 49% | 17% / 73%, 41 d, 26% | 13/42 / 0 / +28% |
  | desk9 + skip worst tercile | 425 / -0.044 / -40% / 59% | 948 / +0.114 / +399% / 44% | 6% / 90%, 47 d, 8% | 20/42 / 0 / +90% |
  | desk9 + size .5/1/1.5 | 475 / -0.025 / -55% / 63% | 1359 / +0.090 / +355% / 52% | 8% / 79%, 37 d, 21% | 17/42 / 0 / +65% |
  Per-month return (fresh 1000 each month), May/Jun/Jul/Aug/Sep/Oct/Nov: desk5 current -33/-22/+81/+5/+9/-28/-19; desk5 filter -50/-10/+33/+44/-4/+12/+20; desk5 size -43/-25/+51/+29/-6/-16/+13; desk9 current -21/-30/+114/+26/+46/-19/+17; desk9 filter -38/-3/+41/+80/+11/+27/+40; desk9 size -23/-27/+67/+59/+19/-3/+49.
  Folds beaten (return and R): desk5 filter 4/7 (Jun, Aug, Oct, Nov), desk5 size 3/7, desk9 filter 4/7, desk9 size 4/7. IS (May-Jun) is worse than current for desk5 filter (-0.071R vs -0.030R, -59% vs -46%) and desk5 size, and worse in R for both desk9 variants (-0.044R / -0.025R vs -0.001R). Rolling IS starts: 0/11 reach 2x for every variant.
- **Live sanity (tiny sample, not fitted):** desk5 and desk9 each logged 3 scored UAI shorts (04:31, 05:15, 07:30 UTC), all scored in the bottom tercile (-0.034, -0.064, -0.034; would skip / x0.5) and all hit the stop (-1.02R). Same coin, same pump, so effectively one observation; consistent with the filter, proves nothing. Earlier BTW and BLESS trades pre-date the score.
- **Pick / Result: DROPPED. Nothing changed, no restarts.** OOS Jul-Nov is a big win (desk5 +20% -> +145% filter, P2x 48% -> 75%; desk9 +277% -> +399%, P2x 73% -> 90%, pkill 26% -> 8%), but the rule fails the robustness gate: May-Jun is worse for desk5 (filter -59% vs -46%, R -0.071 vs -0.030) and for desk9 in R, May is the worst fold in every filter/size variant (the model had only Apr + a few days to train on), and the filter beats the base in only 4 of 7 folds (3 of 7 for desk5 size). The edge is concentrated in Jul-Nov, which is also where AT-18 found it, so this pass adds no independent evidence. Revisit once live ml_scores.jsonl has ~100+ scored trades with an ordering check by tercile, or when a regime like May-Jun can be tested out of sample with a model trained on more months.

## 2026-12-05 19:11-19:40 ICT: pass 6 (desk-improve-loop), target: desk4 Cascade Fade (948.4, lowest equity; 0/42 rolling backtest starts reach 2x)
- **Health at start (19:11 ICT):** all 11 desks up, no problems, none killed/halted; ban file expired (07:36 ICT); feed connected; Cloudflare push ok. No desk config changed in the last 60 min (last change desk4 15:21).
- **Target and why:** desk4 has the lowest equity (948.4, 4 closed, 0 open) and even after AT-26 the backtest says it never doubles on its own (rolling OOS 0/42, boot P2x 45%, pkill 24%). desk5/desk9 were pass 5; fast/w5 pass 3-4.
- **Idea (one, new; lead from AT-19 "stable spread" table, never tested as a desk rule):** size desk4 by the 10 majors' open-interest 24h change (`oi_maj_chg24`, data.binance.vision metrics): x1.5 when at/above the median, x0.5 below (also tried terciles x1.5/x0.5 and "bottom tercile off"). Thresholds walk-forward: hourly feature from Apr 2 to each month start, no look-ahead. Code research/overhaul/at28/oi4.py, rob.py; logs oi4.log, rob.log. **Backtest, not live** (r8 harness incl. AT-26 8h cooldown, 0.24% RT + funding, 3% risk, 6 slots, 60% kill):
  | config | IS n / R / ret / DD / P2x | OOS n / R / ret / DD | boot OOS P2x / med 2x / pkill | roll OOS 2x / kill / med ret | folds won |
  |---|---|---|---|---|---|
  | current | 133 / +0.070 / +20% / 33% / 47% | 246 / +0.051 / +21% / 36% | 45% / 85 d / 24% | 0/42 / 0 / -2% | - |
  | terciles 1.5/1/0.5 | 133 / +0.218 / +110% / 30% / 91% | 246 / +0.111 / +82% / 40% | 67% / 77 d / 14% | 5/42 / 0 / +55% | 5/7 |
  | **median 1.5/0.5 (picked)** | **133 / +0.200 / +93% / 34% / 87%** | **246 / +0.192 / +219% / 41%** | **87% / 64 d / 5%** | **32/42 (med 71 d) / 0 / +123%** | **6/7** |
  | bottom tercile off | 86 / +0.308 / +106% / 20% / 94% | 177 / +0.134 / +78% / 34% | 63% / 95 d / 5% | 2/42 / 0 / +61% | 5/7 |
  Monthly (fresh 1000) May..Nov, current vs picked: +3/+21, +27/+39, +26/+27, +19/+55, -26/-28 (Sep, the only loss), +20/+97, -10/+14 %.
  Robustness (rob.log): feature lagged +1/+2/+4 h OOS +75/+113/+84%; sign rule (threshold 0) +184%; milder 1.25/0.75 +87%; 1.5x costs current +8% vs picked +184%; circular-shift null (60 shifts of the feature) OOS R mean +0.045, p95 +0.109, 0/60 >= real +0.192.
- **Caveat:** AT-19 first saw this spread looking at both halves, so OOS is not fully virgin; the fold, lag, cost and null checks are why it is still taken. OOS DD rises 36% -> 41%. Live today the feature is -0.177 (majors' OI value fell ~18% in 24h, mostly price), so new desk4 entries are currently sized x0.5.
- **Result: APPLIED** 19:16 ICT (desk4 only, code + config). PR https://github.com/LynchzDEV/ai-auto-trader-ahh/pull/27 (not merged). See research/CHANGELOG.md.

## 2026-12-05 21:09-21:13 ICT: pass 7 (desk-improve-loop), target: desk9 Pump Fade BTC-Sized (959.8) and desk5 Pump Fade (976.6)
- **Health at start (21:09 ICT):** all 11 desks up (process true, none killed/halted, no problems); pdesk/binance_ban.json expired (until 07:36 ICT); feed connected; Cloudflare push ok. Nothing restarted. desk4 skipped (AT-28 applied 19:16, needs live time); no other desk changed in the last 60 min (configs: fast 13:17, others <= 10:43).
- **Target and why:** after desk4, desk9 (959.8, 4 closed) and desk5 (976.6, 5 closed, 20% win rate) are the only desks below 1,000. The ridge filter (pass 5) is dropped, so a different, non-ML lever was tested.
- **Idea (one, new for these desks):** size pump-fade risk by the 10 majors' OI 24h change (`oi_maj_chg24`), the AT-19 Apr-Jun-only pick for desk5 (never tested as a desk rule; engine already supports it as `oi_size`, so it would have been settings-only). Variants: median x1.5/x0.5 (m2), terciles x1.5/1/x0.5 (t3), bottom tercile off (off0), inverted median (m2inv, sanity). desk9 variants stack on its BTC-7d multiplier. Thresholds walk-forward (hourly feature from Apr 2 to each month start), IS uses Apr-Jun static thresholds. Code research/overhaul/at29/oi29.py, log oi29.log (AT-27 AT-10 port: 2% risk, 6 slots, 5x cap, 20% day halt, 60% kill, 0.24% RT + funding; bootstrap P(2x in 180 d); rolling 3-day starts, 120 d).
- **Backtest, NOT live. IS Apr 2-Jun 30 / OOS Jul-Nov:**
  | variant | IS n / R / ret / DD / P2x / roll 2x | OOS n / R / ret / DD | boot OOS P2x / med 2x / pkill | roll OOS 2x / kill / med ret | folds won (ret and R), all / OOS |
  |---|---|---|---|---|---|
  | desk5 current | 721 / +0.000 / -38% / 60% / 27% / 2/21 | 1370 / +0.030 / +20% / 55% | 48% / 53 d / 48% | 1/42 / 0 / -32% | - |
  | desk5 m2 | 780 / +0.030 / -31% / 61% / 42% / 5/21 | 1021 / +0.018 / +20% / 61% (killed d113) | 37% / 41 d / 63% | 2/42 / 35 / -43% | 5/8 / 2/5 |
  | desk5 t3 | 843 / +0.037 / -33% / 63% / 49% / 6/21 | 1025 / +0.016 / +21% / 60% (killed d112) | 39% / 43 d / 61% | 4/42 / 30 / -42% | 4/8 / 1/5 |
  | desk5 off0 | 708 / +0.017 / -7% / 59% / 38% / 3/21 | 796 / -0.007 / -14% / 60% (killed d112) | 23% / 65 d / 72% | 2/42 / 31 / -45% | 3/8 / 1/5 |
  | desk9 current (BTC rule) | 807 / +0.024 / -40% / 61% / 40% / 5/21 | 1359 / +0.076 / +277% / 49% | 73% / 41 d / 26% | 13/42 / 0 / +28% | - |
  | desk9 + m2 | 104 / +0.052 / -63% / 63% (killed Apr) / 62% / 8/21 | 1350 / +0.063 / +221% / 55% | 62% / 33 d / 38% | 16/42 / 0 / +12% | 3/8 / 1/5 |
  | desk9 + t3 | 112 / +0.061 / -58% / 60% / 67% / 8/21 | 1350 / +0.065 / +218% / 57% | 63% / 34 d / 37% | 18/42 / 0 / +13% | 4/8 / 1/5 |
  | desk9 + off0 | 700 / +0.055 / +34% / 54% / 56% / 5/21 | 1022 / +0.038 / +44% / 58% | 51% / 54 d / 45% | 12/42 / 0 / -12% | 4/8 / 1/5 |
  Raw R by OI tercile (IS thresholds), lo/mid/hi: IS -0.049 / -0.151 / +0.172; OOS +0.081 / +0.013 / +0.019. The IS spread flips out of sample (low OI change is the best OOS bucket); the inverted rule (m2inv) is worse IS (desk5 -53%, desk9 -60%) but better OOS (desk9 +263% DD 47%, P2x 80%), i.e. no stable sign.
- **Result: DROPPED. Nothing changed, no restarts.** Every variant loses out of sample against its own current config (lower OOS R, higher DD, lower bootstrap P2x, higher pkill; desk5 variants get killed around day 112) and wins only 1-2 of 5 OOS monthly folds (Oct is a -46..-59% month for all of them). The IS gain is the AT-19 data-mined pick that does not carry over. Unlike desk4's cascade fade (AT-28), OI change is not a usable sizing signal for pump fades.

## 2026-12-05 23:08-23:20 ICT: pass 8 (desk-improve-loop), target: desk5/desk9 Pump Fade EXITS (never re-tuned since r8)
- **Health at start (23:08 ICT):** all 11 desks up (process true, none killed/halted, no problems); pdesk/binance_ban.json expired (until 07:36 ICT); feed connected; all pdesk desks on `source: binance`; Cloudflare push ok. Nothing restarted. desk4 skipped (AT-28 19:16, needs live time); no desk config changed in the last 60 min.
- **Target and why:** desk9 (959.8) and desk5 (976.6) are still the only desks under 1,000 apart from desk4; their real losses are all full stops (3x UAI -1.02R). Passes 5/7 tried filters/sizing on them; their exits (stop 3 ATR, 3R, 12h) were only gridded in r8 over rr 1.5/3, hold 12h, and never with trailing stops, breakeven or other holds. main/hf exits (AT-22) and roll-desk exits (AT-1) were already swept, so this is the untested exit leak.
- **Idea (one, exits only, entries unchanged):** replace the 3R/12h exit with a trailing stop / breakeven / other target or hold. Variants: rr 2/4/6; hold 4/6/8/10/24h; breakeven at 1R (trail 1/1); trail 1/0.5, 1.5/1, 2/1, 0.5/0.5; no-TP trail 1/0.7 or 1.5/1 with 24h; rr4+BE 24h; 6h+rr2. Code research/overhaul/at30/ex30.py (r8 15m panel, s_pump K=10 p=0.15 RSI 75, stop first, 0.24% RT + funding; AT-27/29 port 2% risk, 6 slots, 5x cap, 20% day halt, 60% kill; bootstrap P(2x in 180 d); rolling 3-day starts 120 d; monthly folds). Logs ex30_main.log, ex30_hold.log. Base reproduces AT-29 exactly.
- **Backtest, NOT live. IS Apr 2-Jun 30 / OOS Jul-Nov (desk9 = BTC-7d sized):**
  | variant | IS n / R / ret / DD / P2x | OOS R / ret / DD | boot OOS P2x / med 2x / pkill | roll OOS 2x / kill / med ret |
  |---|---|---|---|---|
  | desk5 current (3R, 12h) | 721 / +0.000 / -38% / 60% / 27% | +0.030 / +20% / 55% | 48% / 53 d / 48% | 1/42 / 0 / -32% |
  | desk5 hold 6h (best IS ret) | 957 / -0.002 / -24% / 59% / 30% | +0.020 / +8% / 60% (killed) | 45% / 57 d / 50% | 2/42 / 14 / -38% |
  | desk5 hold 24h | 175 / -0.022 / -57% (killed) | +0.045 / +75% / 53% | 55% / 51 d / 42% | 3/42 / 0 / -20% |
  | desk5 trail 2/1 | 569 / -0.038 / -58% (killed) | +0.031 / +35% / 60% | 52% / 60 d / 42% | 10/42 / 18 / -41% |
  | desk5 no-TP trail 1/0.7 24h | 473 / -0.065 / -57% (killed) | +0.031 / +69% / 59% | 61% / 68 d / 28% | 12/42 / 0 / -37% |
  | desk9 current | 809 / +0.000 / -35% / 61% / 44% | +0.030 / +277% / 49% | 73% / 41 d / 26% | 13/42 / 0 / +28% |
  | desk9 hold 6h | 951 / -0.002 / +7% / 48% / 46% | +0.020 / +328% / 42% | 83% / 44 d / 16% | 16/42 / 0 / +41% |
  | desk9 hold 10h (best IS ret) | 943 / +0.006 / +18% / 60% / 50% | +0.023 / +223% / 46% | 76% / 45 d / 23% | 10/42 / 0 / +52% |
  | desk9 hold 24h | 166 / -0.022 / -57% (killed) | +0.045 / +486% / 48% | 78% / 39 d / 22% | 14/42 / 0 / +51% |
  | desk9 no-TP trail 1/0.7 24h | 405 / -0.065 / -61% (killed) | +0.031 / +375% / 44% | 90% / 50 d / 8% | 24/42 / 0 / +54% |
  Every trailing/breakeven variant: IS R -0.038..-0.086 (vs +0.000), IS killed. rr2/4/6: IS R -0.013/-0.022/-0.016. Hold sweep desk9 OOS ret 4/6/8/10/12/24h: +243/+328/+155/+223/+277/+486% (no smooth trend); desk5: +13/+8/-7/+5/+20/+75%.
  Folds (fresh 1000 each month, Apr..Nov) for hold 6h: desk9 5/8 (OOS 3/5: wins Aug, Sep, Oct; loses Jul, Nov); desk5 5/8 but OOS total worse and killed.
- **Result: DROPPED. Nothing changed, no restarts.** Only hold 4h (+0.005) and 10h (+0.006) beat the current 3R/12h in-sample per-trade R (+0.000), and both lose OOS (desk9 +243% / +223% vs +277%; desk5 +13% / +5% vs +20%; desk9 10h wins 5/8 folds but only 2/5 OOS, Nov tie); every trail/breakeven cuts the winners that make the pump fade work and is killed in-sample. Hold 6h looks better on desk9 portfolio numbers (IS +7% vs -35%, OOS +328% vs +277%) but its per-trade R is lower in both halves, it hurts desk5 OOS (+8% vs +20%, killed), wins only 3/5 OOS folds, and the neighbouring holds (4h, 8h, 10h) all do worse than current OOS on desk9: a path/sizing artefact, not an exit edge. Hold 24h has the best OOS R (+0.045) but is killed in-sample. Exits are not the pump-fade leak; do not re-test these cells.

## 2026-12-06 01:10-01:25 ICT: pass 9 (desk-improve-loop), target: w5 5m Wick Fade (1,059, 1 closed trade since 09:17 Dec 5)
- **Health at start:** all 11 desks up, no problems; ban expired. w5 equity 1,059.2 (realized +59.2, 0 open).
- **Target and why:** w5 is the only desk whose per-trade edge is positive in both halves (R +0.257 IS / +0.178 OOS) yet it runs at only 3% risk and sits idle (~1.2 trades/day; pass 4 showed no bug, just quiet). Not starving: loosening the entry (w2.5/v6) was already tested in AT-25 (C3/C5, worse OOS R). So the untested lever is size.
- **Idea:** w5 risk 3 -> 4/5/6%, and BTC-7d side sizing (AT-22 rule) on top. Code research/overhaul/at31/w5_size.py (AT-25 harness, w5 trades = C1, 0.24% RT + funding, 10 slots, 15% margin, 30% day halt, 60% kill; IS Apr-Jun / OOS Jul-Nov; bootstrap P(2x in 180 d); rolling 3-day starts, 120 d). **Backtest, NOT live:**
  | variant | IS ret/DD | OOS ret/DD (n177, R +0.178) | boot OOS P2x / med 2x / pkill | OOS roll 2x / kill | monthly folds Apr..Nov % |
  |---|---|---|---|---|---|
  | 3% current | +69/18 | +128/28 | 78% / 98 d / 0% | 4/45 / 0 | +39 -7 +32 +79 -5 +2 +22 +8 |
  | 4% | +97/22 | +181/36 | 85% / 78 d / 2% | 6/45 / 0 | +52 -10 +44 +114 -8 +1 +28 +10 |
  | **5%** | **+123/26** | **+230/43** | **88% / 64 d / 4%** | **7/45 / 0** | +65 -13 +56 +156 -10 0 +30 +9 |
  | 6% | +143/31 | +285/47 | 88% / 54 d / 8% | 7/45 / 0 | +78 -18 +67 +204 -11 +1 +31 +8 |
  | 3% + btc7 short x1.5/.5 | +75/19 | +178/32 | 88% / 89 d / 0% | 6/45 / 0 | +46 +7 +12 +108 -16 +20 +24 +7 |
  | 4% + btc7 short | +99/24 | +266/41 | 93% / 69 d / 0% | 7/45 / 0 | +60 +7 +16 +159 -22 +26 +32 +9 |
  | 4% + btc7 both sides | +61/29 | +269/38 | 94% / 69 d / 0% | 8/45 / 0 | mixed; IS P2x 77% (worse) |
- **Decision: APPLIED 5% flat** (w5 only, settings-only). Same trades, same sign in every month and in both halves, so it is a plain scale-up, not a tuned threshold; OOS DD 43% stays under the 60% kill, pkill 4% (6% doubles it to 8% for no P2x gain). The btc7 variants look better OOS but only because the IS/OOS split of one 3-month-regime rule (folds Jun/Aug/Sep flip sign, "both" is worse IS); left for later. Not tested: live slippage on bigger size.

## 2026-12-06 03:12-03:20 ICT: pass 10 (desk-improve-loop), target: desk10 Cascade Short (1,051; never targeted by the loop)
- **Health at start (03:11 ICT):** all 11 desks up, no problems, ban expired, feed connected. desk10 equity 1,050.69 (1 closed trade, +50.69; 0 open). No desk10 change in the last 60 min (desk.json last changed 10:43 Dec 5; no desk10 backup or CHANGELOG entry since).
- **Target and why:** desk10 runs AT-13's casc_cont at only ~0.65 trades/day and 2.5% risk; alone it does not double. Leak = too few trades / too little size.
- **Idea (one):** widen the opportunity set (hot top-30/40/60, liquid top-20/40; tradfi/stables still out) and k 4 -> 3.5, rest of the rule unchanged; then risk 2.5 -> 3/3.5/4% on the winning universe only if per-trade R stays positive in both halves. (AT-13's grid had only shown hot-40 / k=3 averages over 384 configs, never this exact rule with wider universes or k 3.5.) Code research/overhaul/at32/u32.py (AT-13 harness = r8 lib8 15m panel, data.binance.vision only, no API calls; 0.24% RT + real funding; desk10 port: 3 slots, 5x notional cap, 20% day halt, 60% kill; day-block bootstrap P(2x in 180 d), 2000 paths; rolling 3-day starts; fresh-1000 monthly folds). Logs uni.log, risk.log. Base reproduces AT-13 exactly (40 / 100 trades, +0.513 / +0.153R). hot-60 is approximate (panel only keeps coins ever in hot/liquid top 40).
- **Backtest, NOT live, risk 2.5%. IS Apr-Jun / OOS Jul-Nov:**
  | variant | IS n / R / ret / DD | OOS n / R / ret / DD | boot OOS P2x / med 2x / pkill | OOS folds R>0 (Jul..Nov) |
  |---|---|---|---|---|
  | **current hot-20 k4** | 40 / +0.513 / +63% / 6% | 100 / +0.153 / +38% / 21% | 25% / 139 d / 0% | 4/5 (+0.03 +0.35 +0.06 +0.47 -0.06) |
  | hot-30 k4 | 60 / +0.341 / +61% / 11% | 129 / +0.096 / +27% / 23% | 19% / 136 d / 0% | 3/5 |
  | hot-40 k4 | 74 / +0.260 / +56% / 13% | 161 / +0.037 / +23% / 19% | 15% / 136 d / 0.4% | 3/5 |
  | hot-60 k4 (approx) | 104 / +0.318 / +118% / 11% | 208 / -0.047 / -4% / 30% | 9% / 124 d / 12% | 2/5 |
  | liq-20 k4 | 25 / -0.067 / -1% / 12% | 56 / -0.228 / -22% / 30% | 0% / - / 8% | 2/5 |
  | liq-40 k4 | 54 / +0.180 / +21% / 13% | 112 / -0.321 / -47% / 52% | 0% / - / 45% | 1/5 |
  | hot-20 k3.5 | 83 / +0.200 / +44% / 23% | 187 / -0.007 / -11% / 36% | 8% / 116 d / 12% | 2/5 |
  | hot-30 k3.5 | 109 / +0.179 / +52% / 23% | 236 / +0.019 / -7% / 43% | 16% / 118 d / 13% | 3/5 |
  | hot-40 k3.5 | 129 / +0.112 / +34% / 26% | 285 / -0.021 / -20% / 38% | 13% / 108 d / 23% | 2/5 |
  | hot-60 k3.5 | 184 / +0.226 / +123% / 22% | 370 / -0.097 / -58% / 61% (killed d118) | 7% / 94 d / 58% | 2/5 |
  Every wider universe and k 3.5 lowers OOS R monotonically with breadth (extra trades are the weaker, less-hot coins); liquid ranking is negative. Universe/k idea **dropped**; the winning universe is the current hot-20 k4.
- **Risk on hot-20 k4 (same 140 trades, R +0.513 IS / +0.153 OOS at every risk):**
  | risk | IS ret / DD / boot P2x | OOS ret / DD | boot OOS P2x / med 2x / pkill | roll Apr-Sep->Nov 2x | roll OOS 120 d 2x |
  |---|---|---|---|---|---|
  | 2.5% current | +63% / 6% / 84% | +38% / 21% | 25% / 139 d / 0.0% | 25/55 (med 156 d) | 0/45 |
  | 3.0% | +79% / 7% / 91% | +45% / 25% | 36% / 124 d / 0.1% | 27/55 (141 d) | 0/45 |
  | **3.5%** | **+96% / 9% / 94%** | **+52% / 28%** | **45% / 113 d / 0.9%** | **31/55 (100 d)** | **4/45** |
  | 4.0% | +115% / 10% / 96% | +58% / 32% | 52% / 105 d / 1.8% | 41/55 (93 d) | 11/45 |
- **Decision: APPLIED risk 3.5%** (desk10 only, settings-only, hot-20 / k 4 unchanged). Plain scale-up of a rule positive in both halves and in 4/5 OOS folds (Nov -0.06R on 27 trades); OOS DD 28% far under the 60% kill. Took 3.5% not 4% because OOS t is only 1.2 after ~1,820 AT-13 tests and the latest fold (Nov) is the weakest; 4% doubles pkill for +7 pt P2x. Still does not double alone (OOS P2x 45%). Not tested: live slippage on bigger size.
- **Verification:** desk10/keep_alive.sh restart 03:18:33 ICT (only desk10); version 2 opened on the same ledger; first new cycle 03:30:37 ICT (bar 20:30Z, universe 20, 0 signals); equity 1,050.69 and 0 open positions, same as before; ops/health.json ok (desk10 cycle age 24 s, no problems); Cloudflare push ok every 20 s.

## 2026-12-06 05:07-05:47 ICT: pass 11 (desk-improve-loop), target: desk6/7/8 live trade frequency
- **Health at start (05:06 ICT):** all 11 desks up, no problems; ban inactive (expired 07:36 ICT Dec 5); feed connected. desk6 1,102 / 2 closed, desk7 1,125 / 5, desk8 1,125 / 2; all 0 open. No desk6/7/8 change in the prior 60 min (CHANGELOG, backups, mtimes).
- **Question:** backtests promise ~7 trades/day; live had 2/5/2 since the Dec 5 08:32-09:10 ICT restarts. Bug/gating, or quiet market?
- **Live measurement (cycles.jsonl, Dec 5 01:35Z-22:07Z = 08:35 ICT Dec 5 to 05:07 ICT Dec 6, ~1,196 minutes per desk, all on Binance source):**
  - coins judged per minute: mean 15.4 of 20 (coverage 77.1% / 76.3% / 77.0% desk6/7/8). Only 215-253 minutes per desk had all 20.
  - cause 1, late closes: the 1 s feed wait leaves 3-5 coins per minute without their close; they are skipped that minute (AT-14 design, no REST). Local probe 05:35-05:38 ICT: 15-17 of 22 closes present at +1 s, 18-19 at +3 s, 22/22 at +6 s.
  - cause 2, dark runs after feed reconnects (157 reconnects since Dec 5 00:49 ICT, every ~5-20 min, mostly `TimeoutError`): when a close is lost the feed cannot reach back to the desk's last bar, so the coin is skipped every minute until its history is 20 min stale, then reloaded (~6,000 bars, 5 REST calls each). 24/26/24 runs per desk, 75/97/81 minutes with <=2 coins judged; REST bursts up to 100 calls/minute.
  - `late` (>25 s) skipped minutes: 70/73/74, all at REST reloads; Gate source 0 minutes; no errors.
  - signal-minutes: desk6 6, desk7 9, desk8 6 = COMP W60 long 01:43Z (opened), TAKE W15 short 09:06Z (opened; 09:07/08/13/14 repeats rejected as same coin), desk7 leg B RIVER 10:45Z, VELVET + 龙虾 13:15Z (opened). No signal rejected for slots or notional cap.
- **Backtest replay (NOT live), research/overhaul/at33/replay.py:** live code (`bars_from_1m` + `strats.Wick`) on Binance 1m (vision Nov 28-Dec 4, www.binance.com/fapi/v1/klines for Dec 5, 87 candidates x 2 light calls, no 418/429), hot top-20 re-ranked every 5 min (rolling 24h, engine formula, ranked among the 87 = Dec 4 top-60 U current top-60). Live window: **9 signal-minutes, 5 trades, exactly the live set** (TAKE W15 +1.97R, COMP W60 +1.97R, B RIVER +0.37R, 龙虾 +0.29R, VELVET +0.25R). **Missed by live: 0.** So the low count on Dec 5 is a quiet market, not lost signals.
  - Context, same replay Dec 2-4 (all 379 coins): 7 / 6 / 31 trades per day (Dec 4 crash night); W15 13 trades -0.12R, W60 25 +0.10R, B 6 -0.77R. Frequency is very regime-dependent.
- **Decision: APPLIED a verified coverage bug fix (not a strategy change).** The replay found no missed trade on Dec 5, but 23% of coin-minutes were never judged while the backtest judges every coin every minute, so in active hours live would miss about 1 in 4-5 signals. Fix in pdesk/engine_roll.py (no config change, defaults `late_wait_s` 6, `max_fill_per_min` 8): second pass on the feed for late closes (no REST), and small missing-minute REST fill (weight 1) instead of the 20-minute dark run + 6,000-bar reload. Net REST goes down. Tests pdesk/test_roll_at33.py 7 OK (old engine fails 4), test_universe/test_oisize OK.
- **Verification:** keep_alive restarts desk6 05:38:51, desk7 05:41:39, desk8 05:44:08 ICT (one at a time, >=90 s apart). Each: process up, first minute is the usual 100-call history reload (`late`, as on every restart), then 20/20 coins every minute, `missed` 0, 1-6 coins picked up by pass 2, cycle 1.9-2.0 s; equity 1,101.98 / 1,124.95 / 1,125.17 and 0 open positions unchanged; ops/health.json ok (no problems, cycle age 22 s); Cloudflare push ok (05:46:21). Ban file not touched.
- **PR:** https://github.com/LynchzDEV/ai-auto-trader-ahh/pull/28 (not merged). **Side finding, not touched:** the shared feed reconnects every ~5-20 min (`TimeoutError` after 30 s silence); worth a separate look since other desks use it.

## 2026-12-06 08:04-08:50 ICT: live-c testnet runner (Palm: "make this testnet trade and +100%"), TESTNET only
- **Step 1 (applied 08:04 ICT):** scanner can rank only coins TRADING on the order exchange (demo-fapi exchangeInfo: 455 of 522 prod USDT perps; 59 of ~170 liquid coins missing, e.g. EVAA, UAI, BTW, O, ARX, SNXX, FRHC). Testnet last prices of the top-45 listed coins were within 0.8% of production; added a guard that skips a testnet entry when its mark is >2% off production. Later made optional (`scanner.order_exchange_only`, now false) once Palm asked for H+F parity.
- **Step 2 research (BACKTEST, NOT live), research/overhaul/livec1:** W events on 5m/15m clock-aligned bars, Kmax 60, rank recomputed among testnet coins only; 6,480 cells (wick 1.5-3, vol 2-10x, rsi 5-15, sl 2-4 ATR, rr 1.5-3, hold 4/8h, top 10/20/30). Monthly expanding walk-forward (pick on Apr..M-1, trade M, Jul-Nov): max total R picks -56.4R on 544 trades (3.6/day, -0.10R/trade); max t picks -17.6R/101; R>=0.1 filter -42.6R/316. Every looser, more frequent cell is negative OOS; the only OOS-positive region is the strict wick (>=3 ATR, vol >=8-10x): ~1.2-1.5 trades/day, +0.14-0.18R. No higher-frequency wick variant with positive OOS expectancy exists in this family.
- **H+F cell on testnet coins (tier.log):** full production rank: OOS 213 trades (1.39/day); strict part (wick>=3) +0.141R (n143), the 2.5-3 ATR part -0.080R (n70). Testnet-only rank: 279 trades (1.82/day), strict +0.131R, rest -0.133R. Sizing (150 USDT, 10 slots, 15% margin, 30% day halt, abs kill 105): 3%/3% ddkill 30%: OOS +38% (killed d90 after 2x on d44), boot P2x 180d 28%, pkill 65%. **3% + strict 6%, ddkill 45%: OOS 2x on day 20, ret +80% at kill d91, folds Apr..Nov +111 -20 +32 +129 -3 -21 +5 -32%, boot P2x 90d 39% / 180d 51%, pkill 47%, median 58 d.** 3%/8% ddkill 45%: P2x 49%, pkill 51%. Full rank kept (better P2x than testnet rank, and Palm wants H+F's universe).
- **Applied 08:48-08:50 ICT (TESTNET):** (1) mirror of the paper fast desk's open book: box `push_mirror.py` writes fast's positions + equity to the server every 15 s; the runner copies each new source position at the same notional share of equity with the same absolute stop/target, closes it when it leaves a fresh book, ignores a stale (>90 s) book. (2) legs: W5_strict_x2 (same rule, wick>=3 ATR, 6% risk) before the H+F leg (3%). (3) caps.max_drawdown_pct 30 -> 45 (live hard kill <=105 unchanged). (4) full prod ranking. Dashboard label "REAL: H+F mirror + strict 2x (testnet)". PR #26.
- **Verification:** first testnet trade 08:49:47 ICT: HUSDT long (mirror of fast's H long) qty 6613 @ 0.00373, 2x, margin 12.30, exchange stop 0.00345 and take 0.00422 placed (5 orders sent). FRHC (liquidity < 3M, not on testnet) and SNXX (not on testnet) skipped. Status TESTNET, runner equity 149.86, budget 127.5.

## 2026-12-06 09:07-09:35 ICT: pass 12 (desk-improve-loop), target: live-c drawdown kill (TESTNET)
- **Health (09:07 ICT):** grokdesk-live active, TESTNET, LIVE_GO/KILL absent, cycle 199 at 02:05Z, runner equity 150.09-150.24, 1 position HUSDT long (mirror of fast), 5 orders sent. Mirror fresh (state/mirror.json 02:07:23Z), push_mirror.py + mirror_watchdog.sh running, poller 127.0.0.1:8100 listening. Fast book FRHC/H/SNXX: H mirrored; FRHC (24h vol 1.18M < 3M, not on testnet) and SNXX (not in testnet exchangeInfo) correctly skipped, no gap. ops/health.json ok, all 11 paper desks up, none killed.
- **No redeploy:** live-c config changed 08:48-08:50 ICT (<60 min), research only.
- **Idea (new):** raise the runner's drawdown-from-peak kill (caps.max_drawdown_pct 45). The 105 abs floor only covers the start; the dd kill bites after gains and was the main source of pkill in livec1.
- **BACKTEST, NOT live** (livec1/ddk.py, log ddk.log; H+F full rank, testnet coins, OOS Jul-Nov n=213):
  | sizing | ddkill | OOS ret / DD | boot P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | 3%/strict 6% (current) | 45% | +80% / 48% (kill d91) | 39% / 51% | 47% | 58 d |
  | 3%/6% | 55% | +53% / 56% (kill d95) | 40% / 60% | 31% | 67 d |
  | 3%/6% | 65% | +73% / 65% | 41% / 64% | 16% | 72 d |
  | 3%/8% | 55% | +109% / 56% (kill d91) | 49% / 60% | 38% | 49 d |
  | 3%/8% | 65% | +65% / 65% (kill d98) | 50% / 67% | 25% | 54 d |
  | 3%/8% | off | +89% / 74% | 50% / 71% | 0% | 57 d |
  Folds unchanged by dd kill (Apr..Nov +111 -20 +32 +129 -3 -21 +5 -32% for 3/6).
- **Decision: DEFERRED, not applied.** Higher P2x(180d) in the bootstrap, but the chronological OOS return is lower or similar with much deeper DD, and the bootstrap (S15) appears not to model the 105 USDT abs floor (pkill 0% at ddkill off), so its P2x is optimistic. Next pass: add the abs floor to the bootstrap and recheck 3%/6% and 3%/8% at ddkill 55-65% before touching live-c.


## 2026-12-06 11:04-11:25 ICT: pass 13 (desk-improve-loop), follow-up on pass 12 drawdown kill (TESTNET)
- **Health (11:06 ICT):** grokdesk-live active, TESTNET, LIVE_GO/KILL absent, cycle 223 at 04:05Z, runner equity 149.6-149.95, 2 positions: HUSDT long (mirror) and STABLEUSDT short (own rules5m leg, opened 03:50Z, 4x, margin 20.37); fast's STABLE pushed 10:51 ICT, same coin already held, so no gap. Mirror fresh (04:06:37Z); one push timeout at 10:41 ICT, recovered on its own. Poller 8100 up; ops/health.json ok, 11 paper desks up, none killed (note: health.json mtime 08:52 ICT, desk equities unchanged since).
- **Test (BACKTEST, NOT live), livec1/ddk2.py, ddk2.log:** same OOS Jul-Nov bootstrap as pass 12, but sim_floor.py adds the 105 USDT (70%) hard floor that the original S15 sim ignored.
  | sizing | ddkill | P2x 90d / 180d (floor) | pkill | med 2x |
  |---|---|---|---|---|
  | 3%/strict 6% (current) | 45% | 37% / 45% | 54% | 54 d |
  | 3%/6% | 55% | 38% / 49% | 47% | 58 d |
  | 3%/6% | 65% / off | 38% / 50% | 46% | 59 d |
  | 3%/8% | 45% | 40% / 43% | 57% | 38 d |
  | 3%/8% | 55% | 42% / 47% | 52% | 41 d |
  | 3%/8% | 65% / off | 42% / 48% | 51% | 42 d |
- **Decision: DROPPED.** With the floor modelled, raising the dd kill adds only +1 pt P2x at 90 d and +4-5 pts at 180 d, and the chronological OOS run was worse (pass 12: +53% / DD 56% at 55% vs +80% / DD 48% at 45%). Within noise; not worth deeper drawdowns. The 105 floor itself is the binding kill (pkill ~46-57%), so the next idea is entry quality or the floor level, not the dd kill.

## 2026-12-06 13:12-13:20 ICT: pass 14 (desk-improve-loop), live-c entry quality: smaller size on loose H+F entries (TESTNET)
- **Health:** checked by parent at 13:11 ICT (grokdesk-live active, TESTNET, equity 154.41, HUSDT long mirror + STABLEUSDT short own leg, 10 orders, mirror fresh, paper desks up).
- **Idea (new):** keep every H+F entry (mirror parity) but size the loose ones (wick 2.5-3 ATR) at 0.5-2% risk instead of 3%; strict (>=3 ATR) stays 6%, dd kill 45%, 105 floor. Loose risk picked monthly walk-forward (expanding Apr..M-1, best chrono return), traded M. Code overhaul/livec1/loose.py, log loose.log (sim_floor bootstrap, floor modelled).
- R/trade: loose IS +0.203 (n31) but OOS -0.080 (n70); strict IS +0.218 (n67), OOS +0.141 (n143).
- **BACKTEST, NOT live** (OOS Jul-Nov, chrono run stops at kill):
  | loose risk | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | 3% (current) | +80% / 48% (kill d91, 2x d20) | 0.84 | 37% / 45% | 54% | 54 d |
  | 2% | +82% / 46% (kill d91) | 0.84 | 39% / 50% | 49% | 57 d |
  | 1.5% | +74% / 47% (kill d92) | 0.85 | 39% / 51% | 46% | 58 d |
  | 1% | +66% / 48% (kill d95) | 0.86 | 41% / 53% | 45% | 58 d |
  | 0.5% | +69% / 46% (kill d95) | 0.86 | 42% / 55% | 43% | 59 d |
  | walk-forward pick (3,3,3,3,0.5%) | +80% / 48% (kill d91) | 0.84 | 37% / 46% | 52% | 56 d |
- **Decision: DROPPED, nothing changed, no restart.** Walk-forward picks 3% for Jul-Oct (loose entries were positive in Apr-Jun), so the honest OOS result is the same as current. Lower loose risk only looks better in hindsight (P2x 180d +5-10 pts, but chrono return lower and still killed ~d91-95). The 105 floor still binds at ~45-54% pkill whatever the loose size is. Next idea: the floor level itself, or a filter on strict entries (time of day / coin vol), not the loose entries.


## 2026-12-06 15:10-15:25 ICT: pass 15 (desk-improve-loop), live-c strict-entry filter by sizing (TESTNET)
- **Health (15:12 ICT):** grokdesk-live active, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent, runner equity 152.59 (shadow 153.18), 10 orders sent, 0 would-be; positions HUSDT long (mirror) + STABLEUSDT short. Mirror file fresh (08:12:51Z); fast holds HUSDT, STABLEUSDT, SNXXUSDT, FRHCUSDT; SNXX/FRHC opened Dec 5 before the mirror went live, so no gap. push_mirror.py + mirror_watchdog.sh running (push timeouts at 12:26 and 14:32 ICT, recovered). Paper desks responding (status.sh). No restarts needed.
- **Idea (new):** keep every H+F entry (mirror parity) but drop strict (>=3 ATR) entries in a weak bucket from 6% to 3% risk; buckets = low volume ratio (vr<15/20/30/50) or one 6h UTC block. Rule picked monthly walk-forward (expanding Apr..M-1). Code overhaul/livec1/strictf.py, log strictf.log.
- Strict R by 6h UTC block: IS b0 +0.28 b1 +0.32 b2 +0.60 b3 -0.15; OOS b0 +0.00 b1 +0.24 b2 +0.33 b3 +0.11 (block effect not stable).
- **BACKTEST, NOT live** (OOS Jul-Nov): current +80% / DD 48% (kill d91), P2x 90d 37% / 180d 45%, med 54 d. Best fixed rule vr<20: +76% / DD 40% no kill, 1.39 trades/d, P2x 30% / 54%, med 83 d. hb0: +64% / 46%, P2x 39% / 54%. **Walk-forward pick (hb3,none,hb3,hb3,hb3): +65% / DD 45% (kill d91), P2x 36% / 47%, pkill 51%, med 62 d.**
- **Decision: DROPPED, nothing changed, no restart.** Walk-forward OOS return is lower than current (+65% vs +80%) with slower doubling; the fixed-rule wins (vr<20, hb0) are hindsight picks. Next idea: the 105 floor level / re-arm after kill, or adding a second independent signal family to raise trade count.

## 2026-12-06 17:11-17:30 ICT: pass 16 (desk-improve-loop), live-c second signal family: desk10 cascade continuation via the mirror (TESTNET)
- **Health (17:13 ICT):** grokdesk-live active, TESTNET, KILL/LIVE_STOPPED absent, runner equity 157.14 (shadow 157.44), 10 orders sent, 0 would-be; positions HUSDT long (mirror) + STABLEUSDT short. Mirror fresh (10:13:18Z), push_mirror.py + mirror_watchdog.sh running (push timeout 16:05 ICT, recovered). Fast book FRHC/H/SNXX/STABLE, no gap (SNXX/FRHC predate the mirror). Poller 8100 up.
- **Bug found + fixed (no backtest needed):** w5 ledger had not saved since 01:46 ICT (`ERROR save ledger: database is locked`, then `cannot start a transaction within a transaction` every cycle, 90 times; hot journal left open). Cause: paper/store.go had no busy_timeout, and a COMMIT that fails with SQLITE_BUSY (reader holding a lock: UI, guardian backup, push_mirror) leaves SQLite's transaction open while database/sql thinks it ended. Knock-on: ops/guardian.py's watch loop hung inside Python `backup()` on w5 (retries BUSY forever) from 08:52 ICT, so ops/health.json and auto-repair were frozen for 8.4 h. Fix: busy_timeout 15 s + ROLLBACK after a failed commit (regression test store_busy_test.go fails on old code, passes now), guardian takes the read lock with its 20 s timeout before backup. w5 committed ledger had both trades (1,163.94, 0 positions), so the restart lost nothing. Restarted w5, fast (4 positions kept), main, hf via keep_alive.sh to load it; health.json fresh again 17:16 ICT, all 11 desks ok. Commit ebad524 (local /home/box/ahh). Backups research/backup-20261206-ledger-busy/. Guardian process still runs the old in-memory code until its next restart (file fixed).
- **Idea (new; not in any earlier pass for live-c):** add AT-13's delayed down-cascade continuation short (desk10's rule, picked on Apr-Jun in AT-13) as a second, independent family beside H+F 3% + strict 6%, testnet coins only. Code overhaul/livec1/cc.py, log cc.log.
- cc trades 140, 113 on testnet coins. R: IS +0.569 (n33, 0.37/d), OOS +0.122 (n80, 0.52/d). Daily R corr with H+F: IS -0.21, OOS -0.13.
- **BACKTEST, NOT live** (150 USDT runner sim, dd kill 45%, 105 floor; OOS Jul-Nov):
  | cc risk | OOS ret / DD | trades/day | folds Jul..Nov | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | none (current) | +80% / 48% (kill d91) | 0.84 | +129 -3 -21 +5 -32% | 37% / 45% | 54% | 54 d |
  | 1.5% | +104% / 46% (kill d91) | 1.11 | +121 +9 -16 +15 -30% | 39% / 48% | 51% | 53 d |
  | 2% | +102% / 48% (kill d92) | 1.12 | +120 +14 -14 +17 -30% | 41% / 48% | 51% | 53 d |
  | **3% (applied)** | **+125% / 46% (kill d92)** | 1.12 | +118 +22 -10 +21 -30% | 43% / 51% | 49% | 51 d |
  | 4.5% | +143% / 46% (kill d95) | 1.12 | +113 +36 -4 -31 -29% | 46% / 50% | 50% | 45 d |
  | walk-forward pick (4.5% every month) | +143% / 46% (kill d95) | 1.12 | as 4.5% | 46% / 50% | 50% | 45 d |
- **Decision: APPLIED at 3%.** Every cc size beats current OOS on return, DD and P2x; WF picks 4.5% (grid edge, Oct fold -31%), so 3% (= AT-13's max, smoother folds) is the deliberate shrink. Caveat: cc OOS t ~1.2, n80; correlation negative is the main value. IS cc numbers are selection-biased (rule picked on Apr-Jun).
- **How:** no runner code change. push_mirror.py now adds desk10's open positions to state/mirror.json, notional = desk10 share x 3/3.5 expressed on fast equity (runner sizes copies as notional / book equity); if either ledger is unreadable the whole push is skipped (no false closes). Unit test ops/live-c/test_push_mirror.py ok. Commit 13d80e5 on cursor/live-c-runner (PR #26), pushed. Server not restarted (no server change); mirror.json source now "fast+desk10" (10:26Z), runner TESTNET, equity 157.16, HUSDT + STABLEUSDT intact. Backups research/backup-20261206-cc-mirror/ and server archive/20261206-cc-mirror/. Dashboard label still says "H+F mirror + strict 2x" (hardcoded; update on next runner rebuild).

## 2026-12-06 19:12-19:35 ICT: pass 17 (desk-improve-loop), live-c third signal family: desk6 Minute Wick Fade via the mirror (TESTNET)
- **Health (19:12 ICT):** grokdesk-live active, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent, runner equity 157.27 (shadow 157.65), 13 orders sent, 0 would-be. STABLEUSDT short closed 18:55 ICT (rule_max_hold, +5.75 net); fast closed its STABLE at 18:56. Open: HUSDT long (mirror). Mirror fresh (12:12Z, source fast+desk10), push_mirror.py + mirror_watchdog.sh running, no push errors since 16:05. Fast book FRHC/H/SNXX (FRHC/SNXX predate the mirror, not on testnet); desk10 0 positions, so no gap. guardian health.json fresh (19:11, ok, no problems), all 11 paper desks up, none killed; poller 8100 up. No restarts.
- **Idea (new; no earlier pass mirrored desk6 or tested rolling-bar legs on live-c; the 08:04 study used clock-aligned bars only):** add desk6's AT-10 rolling W15 + W60 wick fade (top-20 hot, 3 ATR stop, 2R, 8h) as a third family beside H+F 3% + strict 6% + cascade 3%, testnet coins only. Mirror latency (push 15 s + runner sync 15 s) modelled as entry delay 0 and 1 min. Code overhaul/livec1/w6.py, w6b.py; logs w6.log, w6b.log.
- w6 R on testnet coins: delay 0: IS +0.149 (6.8/d), OOS +0.106 (7.4/d); delay 1 min: IS +0.126, OOS +0.058 (monthly OOS +0.14 +0.05 +0.11 +0.02 after Jun). Daily R corr with current book OOS ~0.
- **BACKTEST, NOT live** (150 USDT runner sim, dd kill 45%, 105 floor; OOS Jul-Nov):
  | variant | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | current (H+F + strict + cc 3%) | +125% / 46% (kill d92) | 1.12 | 43% / 51% | 49% | 51 d |
  | w6 1% delay 0 | +185% / 46% (kill d95) | 4.59 | 51% / 56% | 44% | 45 d |
  | w6 1.5% delay 0 | +269% / 45% (kill d93) | 4.54 | 57% / 59% | 41% | 37 d |
  | WF pick delay 0 (2.5% every month) | +494% / 46% (kill d79) | 3.93 | 58% / 57% | 43% | 23 d |
  | w6 0.5% delay 1m | +159% / 46% (kill d80) | 3.82 | 43% / 49% | 50% | 49 d |
  | w6 1% delay 1m | +168% / 46% (kill d80) | 3.82 | 45% / 48% | 52% | 43 d |
  | **WF pick delay 1m (2.5% every month)** | +257% / 45% (kill d77) | 3.63 | 39% / 39% | 61% | 24 d |
- **Decision: DROPPED (mirror version), nothing changed, no restart.** With realistic mirror lag (up to ~30-45 s, modelled as 1 min) the walk-forward pick lowers P2x (39% vs 51% at 180 d) and raises pkill (61% vs 49%); small sizes are neutral. The edge only survives with near-zero latency (AT-10: 2 min late kills it). Next idea: a NATIVE rolling W15/W60 leg inside the runner on the server (desk6-like ~1.4 s latency, no mirror hop); at delay 0, 1-1.5% risk looks clearly better (P2x 180 d 56-59%, pkill 41-44%), but needs Go roll-leg code, parity test vs desk6, and a server 1m-data rate budget check first.

## 2026-12-06 21:07-21:35 ICT: pass 18 (desk-improve-loop), live-c NATIVE desk6 Minute Wick Fade leg in the Go runner (TESTNET)
- **Health (21:10 ICT):** grokdesk-live active, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent, runner equity 158.21 (shadow 158.52), 15 orders sent, 0 would-be, no positions (HUSDT long closed by the exchange at 19:35 ICT, net +2.75). Mirror fresh (fast holds FRHC/SNXX, opened before the mirror went live, no gap; desk10 flat). push_mirror.py + mirror_watchdog.sh running (one push timeout 21:00, recovered). All 11 paper desks up, health.json ok (21:10), poller 127.0.0.1:8100 up. No restarts needed.
- **Idea (pass 17's follow-up, new code):** desk6's AT-10 rolling W15 + W60 wick fade judged natively inside the runner every minute (no mirror hop), testnet coins, beside H+F 3% + strict 6% + cascade 3%. Cloud agent launch failed (out of credits), built on the box: server/grokdesk/roll.go (rules.roll), commits a772ae7 (reference copy of desk6 code) + b9fec9c on cursor/live-c-native-w6, fast-forwarded to cursor/live-c-runner.
- **Parity:** Go vs Python strats.Wick/bars_from_1m on a 16-case fixture: equal to 1e-9 (unit test); replay of real Binance 1m klines at all 5 desk6 paper entries (Dec 5-6): 5/5 same leg, side, wick, vol, RSI and stop.
- **Rate budget (server IP):** used weight 131/2400 before; backfill <= 4 coins/min (5 calls x weight 10) -> ~210 during the first 5 min, then ~20/min (one limit<=3 call per coin). Minute skipped if X-MBX-USED-WEIGHT-1M > 1200; 418/429 go to the ban file (final).
- **BACKTEST, NOT live** (code overhaul/livec1/w6n.py, log w6n.log; delay 0, floor + 45% dd kill modelled). w6 R/trade OOS +0.106 (rk5) / +0.101 (rk15 = runner's ranking cadence), IS +0.149/+0.156.
  | setup (rk15) | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | current | +125% / 46% (kill d92) | 1.12 | 43% / 51% | 49% | 51 d |
  | + w6 1.0% | +187% / 46% (kill d95) | 4.44 | 51% / 56% | 43% | 46 d |
  | + w6 1.5% | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | + w6 2.0% | +374% / 46% (kill d80; IS killed d61) | 3.90 | 61% / 61% | 39% | 31 d |
  | WF pick (2.5% every fold) | +474% / 48% (kill d80) | 3.84 | 60% / 60% | 40% | 26 d |
- **Decision: APPLIED at 1.5%.** Every size >= 1% beats current OOS (P2x, pkill, med days). WF picks 2.5% (grid edge), but 2-2.5% gets killed in IS (d61) and kills earlier in the OOS chrono run (d80 vs d95), so 1.5% is the deliberate shrink (best P2x 180d with no IS kill). Caveats: edge is latency sensitive (1 min late: R +0.058); live desk6 has fired ~3/day vs ~7/day in the backtest (all coins), so trade count may be lower live.

## 2026-12-06 23:04-23:15 ICT: pass 19 (desk-improve-loop), live-c exits on the native w6 leg (TESTNET)
- **Health:** checked by parent at 23:03 ICT (grokdesk-live active, TESTNET, runner equity 159.34, WOOUSDT short open from the w6 leg at 15:36Z, mirror fresh, paper desks ok). Not redone.
- **Idea (new; pass 17/18 only varied w6 risk and latency, never its exits):** grid take-profit R {1, 1.5, 2, 3} x max hold {240, 480, 960 min} on the w6 leg (3 ATR stop kept, 1.5% risk, rk15, delay 0, testnet coins), beside H+F 3% + strict 6% + cc 3%. (rr, hold) picked monthly walk-forward (expanding Apr..M-1, best chrono return). Code overhaul/livec1/w6x.py, log w6x.log.
- w6 R/trade OOS: 2R/480 (current) +0.101; 2R/960 +0.108; 2R/240 +0.090; 3R +0.082..0.093; 1.5R +0.073..0.080; 1R +0.057..0.063. IS best 3R/960 +0.182.
- **BACKTEST, NOT live** (150 USDT runner sim, dd kill 45%, 105 floor; OOS Jul-Nov):
  | w6 exit | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | **2R / 8h (current)** | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | 2R / 4h | +306% / 46% (kill d95) | 4.46 | 60% / 63% | 37% | 39 d |
  | 2R / 16h | +293% / 45% (kill d96; IS killed d60) | 4.45 | 59% / 62% | 38% | 38 d |
  | 1.5R / 4h | +240% / 45% (kill d93) | 4.58 | 59% / 63% | 37% | 39 d |
  | 1R / 4h | +206% / 46% (kill d93) | 4.91 | 61% / 65% | 35% | 42 d |
  | 3R / 4h | +257% / 47% (kill d80) | 3.68 | 53% / 55% | 45% | 37 d |
  | 3R / 8h | +179% / 48% (kill d80) | 3.65 | 47% / 48% | 52% | 38 d |
  | **WF pick (2R/8h, 2R/8h, 3R/4h, 2R/8h, 2R/16h)** | +238% / 47% (kill d80) | 3.84 | 54% / 56% | 44% | 40 d |
- **Decision: DROPPED, nothing changed, no restart.** Walk-forward keeps the current 2R/8h in 3 of 5 months and the honest OOS run is worse (+238% vs +264%, P2x 180d 56% vs 61%, pkill 44% vs 39%). 2R/4h and 1R/4h look slightly better only in hindsight (+2-4 pts P2x, within noise; IS picks 3R). Current w6 exits stay. Next idea: coin-list expansion of the w6/H+F legs to more testnet-tradable coins, or a different uncorrelated family.

## 2026-12-07 01:11-01:25 ICT: pass 20 (desk-improve-loop), live-c coin-list expansion (ranking width) on H+F and native w6 legs (TESTNET)
- **Health (01:12 ICT):** grokdesk-live active since 21:31 ICT, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent, last 5m rules bar 18:05Z scanned 4.5 s after close, roll scan every minute, errors []. Runner equity 158.05 (shadow 158.80), 2 open shorts from the w6 leg (WOOUSDT 15:36Z, ESPORTSUSDT 17:39Z), 0 rejects. Mirror fresh (server mirror.json 9 s old); push_mirror.py + mirror_watchdog.sh running (5 single push timeouts since 22:21 ICT, all recovered). fast holds FRHC/SNXX (opened before mirror went live, no gap), desk10 flat. All 11 paper desks up (health.json ok 01:11), poller 127.0.0.1:8100 200. No restarts needed. Last testnet change 21:31 ICT (>60 min).
- **Why testnet is slow:** +5% in ~17 h; ~1 trade every few hours, 1.5% risk w6 positions use only ~14 USDT margin each (free margin 99/127).
- **Idea (new; queued by pass 19, never tested on live-c):** widen the testnet-coin ranking from top-20 to top-30/40/60 for the H+F legs and/or the native w6 leg (16 combos), rest unchanged; (K_hf, K_w6) picked monthly walk-forward. Code overhaul/livec1/kx.py, log kx.log.
- Per-trade R (IS / OOS): H+F K20 +0.213/+0.069, K30 +0.111/-0.006, K40 +0.133/-0.054, K60 +0.002/-0.084. w6 K20 +0.156/+0.101, K30 +0.142/+0.097, K40 +0.136/+0.108, K60 +0.135/+0.103 (w6 trade count barely changes: +3%).
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov):
  | setup | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | **current K20/K20** | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | H+F K20 / w6 K40 | +307% / 45% (kill d80) | 4.00 | 59% / 61% | 39% | 37 d |
  | H+F K30 / w6 K20 | +392% / 48% (kill d79; IS killed d61) | 4.23 | 39% / 40% | 60% | 29 d |
  | H+F K40 / w6 K40 | +325% / 46% (kill d62) | 3.37 | 28% / 28% | 72% | 24 d |
  | H+F K60 / any | -0% / 45% (kill d19; IS killed d7) | 0.91 | 18% / 18% | 82% | 19 d |
  | WF pick (40/30, 40/30, 20/20, 40/40, 20/20) | +272% / 46% (kill d61) | 3.33 | 34% / 34% | 66% | 28 d |
- **Decision: DROPPED, nothing changed, no restart.** Wider H+F ranking adds OOS-negative trades (R goes below 0 from K30) and nearly doubles the kill chance; the walk-forward pick is much worse (P2x 180d 34% vs 61%). Wider w6 ranking is a wash (same P2x/pkill, within noise). Top-20 stays for both legs.

## 2026-12-07 03:08-03:25 ICT: pass 21 (desk-improve-loop), live-c conviction sizing on the native w6 leg (TESTNET)
- **Health (03:12 ICT):** grokdesk-live active since 21:31 ICT, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent; live-status.json 11 s old, mirror.json 15 s old, roll scan every minute (errors []), 5m rules bar 4.5 s after close. Runner equity 156.99 (shadow 157.31), 26 orders sent, 0 would-be, 1 open short WOOUSDT (w6 leg, 15:36Z, margin 14.06). Since pass 20: ESPORTSUSDT short closed by exchange 02:14 ICT net +1.53; AVAAIUSDT short (w6) stopped twice: 01:36 ICT entry -> stop in 84 s net -2.60, re-entry 01:59 ICT -> stop 02:24 ICT net -2.32 (both 1.5% risk, no bug). 0 order rejects in 24 h (only old FRHC 24h-volume reject Dec 6 08:50 ICT). push_mirror.py + mirror_watchdog.sh running (single push timeouts 23:22, 00:22, 01:02, 02:23, 02:59 ICT, all recovered). fast holds FRHC/SNXX (opened before mirror went live, no gap), desk10 flat. All 11 paper desks up (health.json ok 03:11), poller 127.0.0.1:8100 200. No restarts needed. Last testnet change 21:31 ICT (>60 min).
- **Why testnet is slow:** +4.7% in ~19 h; w6 is the only leg firing (4 entries since 22:36 ICT), each 1.5% risk (~14-17 USDT margin); H+F/cc mirror quiet.
- **Idea (new; passes 17-20 varied w6 risk, latency, exits and ranking width, never per-signal size):** conviction sizing on the w6 leg. "Strong" w6 signals get x1.5 or x2 of the 1.5% risk, rest unchanged. Strong by wick (W15 wick >= 4 ATR, W60 >= 3.5 ATR; gate 3/2.5) or by volume (W15 vol >= 12x, W60 >= 8x; gate 6x/4x). Variant picked monthly walk-forward (expanding Apr..M-1). Code overhaul/livec1/w6c.py, log w6c.log.
- Per-trade R (IS / OOS): strong-wick +0.087 (n163) / +0.177 (n343) vs rest +0.183 / +0.065 (sign flips IS vs OOS); strong-vol +0.168 (n452) / +0.080 (n796) vs rest +0.120 / +0.165 (also flips).
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov):
  | setup | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | **current (w6 flat 1.5%)** | +256% / 46% (kill d95) | 4.46 | 57% / 60% | 40% | 39 d |
  | strong-wick x1.5 | +375% / 45% (kill d98) | 4.62 | 61% / 62% | 38% | 34 d |
  | strong-wick x2 | +421% / 46% (kill d80) | 3.88 | 63% / 62% | 38% | 29 d |
  | strong-vol x1.5 | +354% / 46% (kill d80; IS killed d61) | 3.91 | 58% / 57% | 43% | 30 d |
  | strong-vol x2 | +444% / 47% (kill d80; IS killed d60) | 3.85 | 54% / 53% | 47% | 23 d |
  | **WF pick (vol x2 every month)** | +444% / 47% (kill d80) | 3.85 | 54% / 53% | 47% | 23 d |
- **Decision: DROPPED, nothing changed, no restart.** The edge of "strong" signals flips sign between IS and OOS for both definitions, so the walk-forward picks strong-vol x2, which is worse OOS on doubling odds (P2x 180d 53% vs 60%) and kill chance (47% vs 40%). Strong-wick looks better only in hindsight (IS said the opposite). w6 stays flat 1.5%. Next idea: something that cuts the pkill (floor/dd kill binds ~40%), e.g. a same-coin re-entry cooldown after a w6 stop (AVAAI was stopped twice in 50 min), or a new uncorrelated family.

## 2026-12-07 05:08-05:13 ICT: pass 22 (desk-improve-loop), live-c per-coin cooldown after a losing w6 trade (TESTNET)
- **Health (05:08 ICT):** grokdesk-live active since 21:31 ICT Dec 6, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent; live-status.json and mirror.json fresh (<10 s), 5m cycles every 5 min (cycle 441), roll scan every minute. Runner equity 154.63 (shadow 154.69), 34 orders sent (26 at 03:12), 0 would-be, 0 rejects, 1 open short WOOUSDT (w6, 15:36Z Dec 6, margin 14.06, free margin 113.44). Since pass 21: AVAAIUSDT short (w6 W60) a 3rd time: entry 04:09 ICT -> stop 04:30 ICT net -2.14 (no bug). Mirror: one stale spell 03:23-03:25 ICT (156 s, recovered), push timeouts 03:49, 04:39 ICT (recovered); push_mirror.py + mirror_watchdog.sh running. fast holds FRHC/SNXX (pre-mirror, no gap). All 11 paper desks up (health.json ok 05:08), poller 127.0.0.1:8100 200. No restarts. Last testnet change 21:31 ICT (>60 min).
- **Why testnet is slow:** -1.5% since 03:12 (AVAAI stop); w6 is the only leg firing, AVAAI accounts for 3 of the last 4 w6 losses.
- **Idea (new; queued by pass 21; AT-26 cooldown was desk4 15m only, never live-c w6):** after a w6 trade on a coin closes with a net loss, block new w6 entries (W15 or W60) on that coin for C in {60, 120, 240, 480, 1440} min. C picked monthly walk-forward. Code overhaul/livec1/w6cd.py, log w6cd.log (C0 reproduces current exactly: +264% / P2x 61%).
- w6 R/trade IS / OOS: C0 +0.156/+0.101; C60 +0.158/+0.108; C240 +0.172/+0.102; C1440 +0.172/+0.108. The trades the cooldown removes are profitable: removed R OOS +0.072..+0.109 (n167-239), IS +0.089..+0.127.
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov):
  | setup | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | **current (no cooldown)** | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | cooldown 60m | +230% / 46% (kill d80) | 3.39 | 56% / 58% | 41% | 39 d |
  | cooldown 2h | +229% / 45% (kill d93) | 3.76 | 55% / 58% | 42% | 41 d |
  | cooldown 4h | +211% / 46% (kill d95) | 3.77 | 53% / 57% | 43% | 42 d |
  | cooldown 8h | +209% / 46% (kill d93) | 3.67 | 53% / 57% | 43% | 42 d |
  | cooldown 24h | +187% / 45% (kill d93) | 3.59 | 51% / 54% | 46% | 41 d |
  | WF pick (0, 60, 0, 0, 0) | +201% / 46% (kill d95) | 4.26 | 53% / 55% | 45% | 39 d |
- **Decision: DROPPED, nothing changed, no restart.** Every cooldown length is worse OOS on return, P2x and kill odds; re-entries after a w6 loss still earn +0.07-0.11R on average (a repeat wick on a coin that just squeezed is still a good fade). AVAAI's 3 stops are bad luck, not a pattern. Next idea: something not on w6 entries (e.g. a new uncorrelated family, or the H+F/cc mirror legs being quiet).

## 2026-12-07 07:06-07:35 ICT: pass 23 (desk-improve-loop), live-c equity drawdown throttle / anti-martingale sizing (TESTNET)
- **Health (07:06 ICT):** grokdesk-live active, TESTNET, LIVE_GO/KILL/LIVE_STOPPED absent, roll scan every minute (errors []). Runner equity 156.70 (shadow 156.35), 47 orders sent (34 at 05:08), 0 would-be, 2 open: CKBUSDT long (fast mirror) and JCTUSDT short (native w6). push_mirror.py + mirror_watchdog.sh running, last push 07:06:05 (two 25 s ssh timeouts at 06:22 and 07:03, recovered alone). Fast holds CKB/FRHC/SNXX: CKB mirrored; FRHC and SNXX are rejected by the runner as "not a tradable USDT perpetual on the data source" (known since pass 12), so no gap. All 11 paper desks process up, none killed, no problems in ops/health.json.
- **Idea (new for live-c; AT-15 throttle was paper-only):** scale ALL legs' risk by m while realized equity is >= t below its peak (dd15/20/25 x0.5, two-tier 10/20 and 15/30), plus anti-martingale x1.5 while within 2% of peak. Code livec1/ddt.py (ddt.log), stitched walk-forward livec1/ddt_wf.py (ddt_wf.log).
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov; bootstrap = sim_floor with throttle):
  | setup | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|
  | **current (no throttle)** | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | dd15 x0.5 | +232% / 43% | 7.20 | 50% / 71% | 20% | 61 d |
  | dd20 x0.5 | +328% / 44% | 7.20 | 53% / 69% | 25% | 52 d |
  | dd25 x0.5 | +349% / 44% | 7.20 | 56% / 67% | 30% | 46 d |
  | dd10 x0.67 / dd20 x0.33 | +243% / 37% | 7.20 | 44% / 67% | 11% | 66 d |
  | dd15 x0.5 / dd30 x0.25 | +199% / 37% | 7.20 | 48% / 69% | 13% | 60 d |
  | dd20 x0.5 + near-peak x1.5 | +273% / 45% (kill d106) | 4.95 | 52% / 68% | 27% | 50 d |
  | near-peak x1.5 only | +318% / 46% (kill d95) | 4.46 | 57% / 59% | 41% | 35 d |
  Stitched monthly walk-forward (equity carried): by return over all 8 -> near-peak x1.5 every month, +318% / 46% kill d95 (P2x 180d 59%, pkill 41%: worse odds than current); by return over throttles only -> current every month (+264%); by ret/maxDD over throttles -> dd20,dd20,dd20,current,dd25 = +219% / 46% kill d104 (worse than current).
- **Decision: DROPPED, nothing changed, no restart.** Fixed throttles look better OOS (dd20: P2x 180d 69% vs 61%, pkill 25% vs 39%) but no honest walk-forward picks them into a better stitched OOS run, and they trade faster doubling (P2x 90d 53% vs 58%, median 52 d vs 39 d) for survival. Hindsight-only, so not applied. Worth noting: starting fresh on Sep 1 / Oct 1 / Nov 1 every config ends -17% to -31% (Oct fold -31%, Nov -28%): the current mix has been losing for 2 months in backtest. Next idea: find which leg (H+F, cc, w6) drives the Oct-Nov loss and whether a regime filter (e.g. BTC trend/vol) fixes it OOS.


## 2026-12-07 09:07-09:40 ICT: pass 24 (desk-improve-loop), live-c long-side weight (TESTNET)
- **Health (09:07 ICT):** grokdesk-live active, TESTNET, KILL/LIVE_GO/LIVE_STOPPED absent, config/binary untouched in last 60 min. Runner equity 170.74 (shadow 173.02; 156.70 at 07:06), 55 orders sent, 0 would-be. CKBUSDT closed take_profit net +17.50 at 09:00 ICT. Open: AVAAIUSDT short (fast mirror), JCTUSDT short (w6). Mirror fresh (push 09:05:53; one ssh timeout 08:59, recovered alone); fast's FRHC/SNXX not on testnet (known). All 11 paper desks up, none killed, no problems; poller 8100 listening.
- **Target:** pass 23 found fresh Sep/Oct/Nov starts all end -17..-31%. Leg/side breakdown (livec1/regime0.py): per-trade R stays positive for every leg in Oct (sum weighted R +24) so the monthly folds die from path (floor at 105), and the edge is almost all shorts: weighted R by month, shorts +52 -1 +36 +28 +29 +6 +24 +10, longs +18 -3 -2 +5 -1 +9 0 -11.
- **Idea (new for live-c; AT-22 side filters were paper desks only):** scale long entries by m (all legs, w6 only, hf only), and longs x0.5 + shorts x1.25. Code livec1/side.py (side.log), livec1/side_hf.py (side_hf.log).
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov):
  | setup | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **current (longs x1)** | +490% | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | longs x0.5 | +418% | +213% / 45% (kill d106) | 4.95 | 64% / 70% | 30% | 45 d |
  | shorts only | +68% (kill d61) | +372% / 40% | 5.89 | 69% / 76% | 24% | 45 d |
  | hf longs x0.5 | +452% | +210% / 48% (kill d115) | 5.41 | 66% / 72% | 28% | 44 d |
  | hf longs off | +97% (kill d61) | +427% / 37% | 6.75 | 72% / 79% | 20% | 44 d |
  | longs x0.5 + shorts x1.25 | +127% (kill d60) | +357% / 45% (kill d80) | 3.87 | 61% / 63% | 37% | 32 d |
  | WF all 7 cfgs (picks longs x0.5+shorts x1.25 every month) | | +357% / 45% (kill d80) | 3.87 | 61% / 63% | 37% | 32 d |
  | WF hf-long weight (picks current x4, hf longs off Nov) | | +264% / 46% (kill d95) | 4.46 | 61% / 64% | 36% | 38 d |
- **Decision: DROPPED, nothing changed, no restart.** Cutting longs looks strong OOS (hf longs off: P2x 180d 79% vs 61%) but in-sample it was killed at day 61 (Apr longs were the best month), so it is hindsight. The honest walk-forwards land within noise of current (+2-3 pts P2x, earlier kill d80 for the all-config pick) and need runner code for per-side weights. Watch: if hf longs keep losing on paper fast/testnet through December, re-run side_hf.py with Dec as a new OOS fold. Next idea: a BTC trend/vol regime gate on long entries (conditional, not a blanket cut), so Apr-style long months still trade.

## 2026-12-07 11:10-11:27 ICT: pass 25 (desk-improve-loop), live-c BTC regime gate on longs (TESTNET)
- **Health (11:10 ICT):** grokdesk-live active, TESTNET. Runner equity 169.59, 59 orders sent, 0 open positions. Mirror fresh. All 11 paper desks up. Nothing touched this pass (research only).
- **Target:** pass 24 found the edge is almost all shorts, and cutting longs outright died in-sample (Apr longs were the best month). Goal: skip or shrink longs only when BTC's regime is bearish.
- **Idea (new for live-c):** when the regime at entry is bearish, long entries are skipped or scaled x0.5 (all legs, or hf only). Signals use only bars closed before entry: BTC last closed 1h close below 1d EMA20 / 1d EMA50 (completed UTC days) / 4h EMA50; BTC 7d return < 0; BTC 24h ATR% above or below its 30d median; alt breadth < 50% (testnet coins above their own 1d EMA20); EMA20 combined with high vol. That is 32 gated configs. BTC warm-up Jan-Mar came from data.binance.vision. Code livec1/regime_gate.py (regime_gate.log), extra walk-forwards livec1/regime_gate_wf.py (regime_gate_wf.log).
- Long R per trade, bear vs bull regime: the only signals that point the same way in IS and OOS are hf longs on BTC 7d<0 (IS +0.07 vs +0.22, OOS -0.10 vs +0.02, n23/43) and on BTC<1dEMA50 (IS -0.02 vs +0.26, OOS -0.13 vs +0.02). The vol gates flip sign: high-vol longs were IS +0.47 and OOS -0.11. Both "vol high" and the opposite "vol low" pass the bootstrap rule, so the bootstrap gaps here are mostly noise.
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov; same bootstrap as pass 24):
  | setup | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **current** | +490% | +264% / 46% (kill d95) | 4.46 | 58% / 61% | 39% | 39 d |
  | BTC 7d<0 -> hf longs x0.5 | +484% | +272% / 45% (kill d106) | 4.95 | 64% / 68% | 32% | 40 d |
  | BTC 7d<0 -> hf longs skip | +125% (kill d61) | +465% / 43% | 6.98 | 69% / 73% | 27% | 39 d |
  | BTC 7d<0 -> all longs skip | +115% (kill d60) | +493% / 43% | 6.63 | 71% / 76% | 24% | 39 d |
  | BTC<1dEMA50 -> hf longs skip | +528% | +239% / 46% (kill d95) | 4.37 | 62% / 66% | 34% | 39 d |
  | BTC<1dEMA50 -> all longs x0.5 | +470% | +257% / 46% (kill d95) | 4.46 | 62% / 65% | 34% | 39 d |
  | BTC<1dEMA20 -> hf longs x0.5 | +484% | +264% / 46% (kill d95) | 4.46 | 60% / 64% | 36% | 40 d |
  | BTC<4hEMA50 -> hf longs x0.5 | +485% | +259% / 47% (kill d104) | 4.90 | 63% / 65% | 34% | 39 d |
  | vol high -> hf longs skip | +374% | +295% / 45% (kill d104) | 4.79 | 69% / 74% | 26% | 41 d |
  | vol high -> hf longs x0.5 | +421% | +337% / 45% (kill d98) | 4.58 | 64% / 68% | 32% | 41 d |
  | vol low -> all longs skip | +614% | +141% / 46% (kill d115) | 4.82 | 59% / 62% | 38% | 42 d |
  | breadth<50% -> hf longs x0.5 | +503% | +223% / 45% (kill d105) | 4.93 | 63% / 67% | 33% | 42 d |
  | EMA20 & vol high -> hf longs skip | +453% | +272% / 46% (kill d95) | 4.44 | 62% / 65% | 35% | 39 d |
  | WF all 33 cfgs by return (vol-low skip, vol-low x0.5, 7d hf skip x3) | | +309% / 43% | 6.86 | 62% / 68% | 32% | 43 d |
  | WF all 33 by ret/maxDD | | +174% / 46% (kill d95) | 4.30 | 57% / 62% | 38% | 43 d |
  | WF hf-only gates by return (vol-low hf skip, current, 7d hf skip x3) | | +348% / 43% | 6.95 | 64% / 70% | 30% | 41 d |
  | WF IS-unkilled cfgs only by return | | +177% / 45% (kill d106) | 4.79 | 55% / 59% | 41% | 44 d |
  | WF IS-unkilled hf-only by return | | +219% / 45% (kill d106) | 4.89 | 58% / 62% | 38% | 42 d |
  | **WF current vs BTC 7d<0 hf x0.5 (current, current, gate x3)** | | +268% / 45% (kill d106) | 4.95 | 64% / 67% | 33% | 40 d |
  | WF current vs vol high hf skip (current x4, gate Nov) | | +264% / 46% (kill d95) | 4.46 | 57% / 59% | 40% | 39 d |
  | WF current vs BTC<1dEMA50 hf skip (gate Jul, current x4) | | +215% / 46% (kill d95) | 4.40 | 56% / 59% | 41% | 40 d |
  Full 33-config output in livec1/regime_gate.log.
- **Decision: APPLIED 11:34 ICT (2026-12-07, TESTNET live-c, commit f831d13 on cursor/live-c-runner; mirror.btc_long_gate, H+F mirror longs only; see CHANGELOG): "BTC 7d return < 0 -> hf (H+F mirror) longs x0.5".** Originally CANDIDATE. It is the only gate that meets the rule. It survives IS (+484% vs +490%). OOS it beats current on P2x 180d (68% vs 61%) and pkill (32% vs 39%) with about the same return (+272% vs +264%); the kill comes later (d106 vs d95) but still happens. Its honest walk-forward against current (picked Sep-Nov) is +268%, kill d106, P2x 67% vs 61%, pkill 33% vs 39%. Its regime split points the same way IS and OOS. Caveats: the edge is modest and n is small (43 bear hf longs OOS). It is barely different from pass 24's blanket "hf longs x0.5" (72%/28% bootstrap, lower return). The broad walk-forwards limited to IS-unkilled configs are worse than current, and the stronger-looking skip versions were killed IS. Runner code: needed. btc_trend_size (btctrend.go, side long, 7d, up 1 / down 0.5) already computes exactly this feature, but only rules.go native entries call it. The mirror path (mirror.go mirrorSync) needs a per-source/side multiplier hooked to btcTrendMult, and a skip variant would need down=0, which norm() currently turns into 0.5. Next: re-test with December as a new OOS fold before applying; until then watch hf longs on testnet.


## 2026-12-07 13:12-13:28 ICT: pass 26 (desk-improve-loop), live-c H+F long gate parity + mirror push reliability (TESTNET)
- **Health (13:12 ICT, from parent check):** grokdesk-live active, TESTNET, runner equity 169.59, 0 positions, last testnet fill 02:59Z (JCT short TP). Mirror fresh. All 11 paper desks up. desk6/7/8's JCT short (opened 23:37Z) re-enters the same move testnet traded 23:31-02:59Z, so it is not a gap.
- **A: parity (no new backtest).** regime_gate.py gates the `hf` leg. In w6.py that leg is the H+F wick-fade signal stream (wick>=2.5 ATR at 3%, x>=3 ATR at 2x = strict 6%), one trade per signal, one position per coin. It is not split by "native vs mirror". On the runner the same H+F signals arrive two ways: the native rule legs W5_strict_x2 / W5_wick_fade (rules.go) and the paper-fast mirror. Both trade, and whichever comes first takes the coin (mirror.go marks the other "already held"). Example: CKBUSDT LONG at 00:05Z was a native W5_strict_x2 entry at 6% with no gate. Pass 25 gated only the mirror path, so the native H+F longs ran at x1 and live did not match the backtest. `btc_trend_size` (side long, up 1, down 0.5) could not be turned on with config alone. Three reasons: (1) roll W15/W60 (w6) entries also go through ruleEntry, so the gate would have halved w6 longs too; (2) its 10-minute cache could read the previous hour's bar for up to 10 min after the hour; (3) it accepted Gate.io fallback candles. Small code change: an optional `legs` filter; a BTC 1h refetch once per new closed hour (2 s after the close; on failure, at most one retry per minute) with the 7d return read on the last bar closed at the entry; Binance-only candles on the live runner; a start/hourly log line. On-the-boundary note: btc_trend_size treats exactly 0 as down and the backtest treats it as bull. This was left as is because an exact 0 is practically impossible and the paper AT-22 test covers that behaviour.
- **B: mirror ssh timeouts.** Every push opened a new ssh connection (about 2.1 s each, 4 per minute). Each connection left the box from a different NAT IP (sshd shows 98.86.x, 100.51.x, 32.192.x, ...). The server logged 4 box-IP "Timeout before authentication" handshakes between 11:00 and 13:10 ICT (12:18:34, 12:23:34, 12:23:35, 12:53:09). push_mirror.log has 27 "push failed" lines since Dec 6 10:41 ICT, and every one recovered on the next try. The ~3.5 min stale mirror (runner 05:17:46-05:19:41Z) was not ssh. The whole box paused: desk6, desk7 and desk8 have no cycle for 05:17 or 05:18Z, and all three logged a late cycle at 05:19:33Z, the same second push_mirror woke and logged its 25 s timeout. Box-side ssh changes cannot fix a box pause. The runner's 90 s stale threshold stayed as it is (a stale file changes nothing on the runner). The runner also logged stale at 01:20Z and 02:23-02:25Z today.
- **Decision: APPLIED (TESTNET).** A: commits c1aaf0f + aa39908 on cursor/live-c-runner, live-c.json `rules.btc_trend_size` {side long, 7d, up 1, down 0.5, legs [W5_strict_x2, W5_wick_fade]}, grokdesk-live restarted 13:20:32 and 13:22:29 ICT. B: push_mirror.py now uses one persistent ssh ControlMaster (a push takes 0.52 s instead of 2.1 s, with no new handshake per push), a 6 s timeout, and on failure drops the master and retries at once on a fresh connection (12 s). In a test with a frozen (SIGSTOP) master, that push still landed after 20.2 s, using the earlier 10 s timeout. Restarted 13:23:54 ICT. See CHANGELOG.

## 2026-12-07 15:09-15:25 ICT: pass 27 (desk-improve-loop), live-c exits on the H+F legs (TESTNET)
- **Health (15:10 ICT, from parent check):** grokdesk-live active, TESTNET, runner equity 170.15. Open: GUSDT short (06:46Z) + SAPIENUSDT short (07:53Z), both from native w6 (desk6 holds the same two, parity OK). Paper fast desk was cycling very slowly (cycle 785 took ~15 min, box under load), so it was restarted at 15:10 ICT via keep_alive.sh; its 2 positions (FRHC, SNXX) survived. Last server change 13:22 ICT (pass 26). Nothing touched this pass (research only).
- **Idea (new; pass 19 only tuned the native w6 exits):** exits on the H+F legs (W5_strict_x2 6%, W5_wick_fade 3%; current 4 ATR SL, 2R TP, 480 min hold, no trail). Grid TP {1.5,2,2.5,3}R x hold {4,8,12,24}h, breakeven after +1R, trailing 1R/1R and 1.5R/1R (with 2R/3R TP or no TP/24h). The baseline is the pass 25/26 live setup (BTC 7d<0 -> H+F longs x0.5, w6 1.5% 2R/8h, cc 3%) and reproduces pass 25 exactly (+484% IS, +272% OOS, 68%/32%). **Desync model:** mirror.go marks a coin "already held" whichever path opens first, and a mirror-first copy keeps paper fast's 2R/8h exits (exchange stop/TP from the source plus mirror_close). So a native exit change only reaches native-first trades. Runs at native share p=1.0 (upper bound) and p=0.5 (testnet log since Dec 5: 2 native W5 entries, 2 mirror opens), deterministic hash split, plus 3 other split salts at p=0.5. BE/trail stops move at 1m bar close (no intrabar lookahead). Code overhaul/livec1/hfx.py, logs hfx_p1.log, hfx_p05b.log, hfx_p05_salt{a,b,c}.log.
- Per-trade hf R (IS / OOS, p=1): current +0.213/+0.069; 1.5R/24h +0.170/+0.099; BE@1R +0.163/+0.081; trail 1R/1R no TP +0.206/+0.061; 2.5-3R all worse OOS (+0.007..+0.038).
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov):
  | setup (native share) | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **current 2R/8h** | +484% | +272% / 45% (kill d106) | 4.95 | 64% / 68% | 32% | 40 d |
  | 1.5R/24h (p=1) | +491% | +535% / 47% (kill d115) | 5.41 | 75% / 77% | 23% | 35 d |
  | 1.5R/24h (p=0.5) | +366% | +281% / 49% (kill d115) | 5.42 | 66% / 69% | 31% | 39 d |
  | 2R/4h (p=1) | +335% | +371% / 38% | 7.20 | 68% / 74% | 25% | 44 d |
  | 2R/4h (p=0.5) | +62% (kill d61) | +226% / 48% (kill d115) | 5.41 | 66% / 71% | 29% | 42 d |
  | 2R/24h (p=1) | +542% | +268% / 47% (kill d115) | 5.40 | 56% / 59% | 41% | 36 d |
  | 3R/8h (p=1) | +193% (kill d61) | +137% / 45% (kill d81) | 3.90 | 45% / 47% | 53% | 40 d |
  | 2R/8h + BE@1R (p=1) * | +461% | +468% / 41% | 7.24 | 70% / 74% | 26% | 38 d |
  | 2R/8h + BE@1R (p=0.5) * | +377% | +417% / 43% | 7.22 | 68% / 72% | 28% | 39 d |
  | no TP/24h + trail 1R/1R (p=1) * | +659% | +396% / 43% | 7.22 | 67% / 73% | 27% | 40 d |
  | no TP/24h + trail 1R/1R (p=0.5) * | +606% | +291% / 47% (kill d115) | 5.42 | 65% / 70% | 30% | 41 d |
  | WF rr/hold-only, live-supported (p=1): 3R/12h, 2R/12h, 1.5R/24h x3 | | +263% / 47% (kill d115) | 5.37 | 58% / 61% | 39% | 35 d |
  | WF rr/hold-only (p=0.5): 3R/12h, 2R/12h x4 | | +237% / 45% (kill d106) | 4.93 | 58% / 62% | 38% | 37 d |
  | WF all 23 cfgs (p=1): trail1.5/0.75, 2R/12h, 1.5R/24h x3 | | +310% / 47% (kill d115) | 5.39 | 65% / 68% | 32% | 38 d |
  | WF all 23 cfgs (p=0.5): trail 1R/1R no TP x5 | | +291% / 47% (kill d115) | 5.42 | 65% / 70% | 30% | 41 d |
  | WF current vs 1.5R/24h (p=0.5): current x5 | | +272% / 45% (kill d106) | 4.95 | 64% / 68% | 32% | 40 d |
  \* needs runner code: live_desk.go ValidateLive refuses trailing legs; the exchange STOP_MARKET would have to be cancelled and replaced.
  Split salts at p=0.5 (P2x 180d / pkill; current 68%/32%): 1.5R/24h 72/28, 68/32, 74/26; BE@1R 68/31, 76/24, 69/31; trail no TP 67/33, 70/30, 68/32.
- **Decision: DROPPED, nothing changed, no restart.** Of the exits the config supports (rr/hold), 1.5R/24h looks great only if every H+F trade is native (p=1: 77%/23%). With the honest mirror split it is within noise (p=0.5 69%/31%, head-to-head WF keeps current every month). The broad live-supported walk-forward is worse than current under both splits (61-62% vs 68%, pkill 38-39% vs 32%). 2R/4h was killed IS at p=0.5. Trailing 1R/1R without TP passes the rule at p=0.5 by 2 pts (WF +291% / 70% / 30% vs +272% / 68% / 32%). But its per-trade R is not better (+0.061 vs +0.069 OOS), the other split salts show 67-70%, and it needs new exchange stop-replace code on the live path. Not worth it. BE@1R is the most consistent (P2x 68-76% across splits, OOS R +0.081). Still, both head-to-head WFs keep current, and it needs the same stop-replace code. Next idea: once there is a cheap, safe stop-move path, re-test BE@1R with December as a new OOS fold. Until then, consider putting fast's own exits and the native legs on one exit set, so a future change applies to both paths (removes the p<1 dilution).

## 2026-12-07 17:04-17:25 ICT: pass 28 (desk-improve-loop), live-c global risk scale (TESTNET)
- **Health (17:05 ICT, from parent check):** grokdesk-live active, TESTNET, runner equity 171.27, 3 open shorts (B2USDT, GUSDT, SAPIENUSDT, same as paper desk6). Mirror fresh. All 11 paper desks up. Last server change 13:22 ICT (pass 26). Nothing touched this pass (research only).
- **Idea (new for live-c):** one GLOBAL risk scale s on every live-c leg (H+F strict 6% / loose 3%, native w6 1.5%, cc 3%; BTC-7d long gate x0.5 kept), s in {0.75, 1.0, 1.25, 1.5, 2.0}; 45% dd kill + 105 floor. Two reach variants: **ALL** = every leg scaled. This needs runner code, because mirror.go copies paper fast / desk10 at their own notional share and live-c.json has no mirror size knob. **NATIVE** = config only (rules/roll risk_pct x s): w6 plus native-first H+F (p=0.5 hash split as pass 27) are scaled; mirror-first H+F and cc stay x1. Two margin models: STD (pass 25-27 harness) and RUN (live_margin.go: budget 85% of min(eq, 150 cap), qty scaled down to the remaining budget, skip below ~5.1 USDT notional). Baseline reproduces pass 25/27 exactly. Code livec1/gscale.py (gscale.log), extra WF livec1/gscale_wf.py (gscale_wf.log).
- **Margin (RUN model, OOS entries):** x1.0 skip 7.4% / scaled down 5.2%; x1.25 14.5% / 11.4%; x1.5 22.1% / 17.1%; x2.0 40.6% / 27.5% (ALL). The 127.5 USDT margin budget at the 150 cap eats much of the bigger book once equity grows. The bootstrap P2x/pkill barely changes between STD and RUN (most paths end at 2x or the kill before the cap binds).
- **BACKTEST, NOT live** (150 USDT runner sim, 45% dd kill, 105 floor; IS Apr-Jun, OOS Jul-Nov; STD margin unless noted):
  | setup | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **current x1.0** | +484% | +272% / 45% (kill d106) | 4.95 | 64% / 68% | 32% | 40 d |
  | ALL x0.75 | +303% | +267% / 41% | 7.20 | 63% / 79% | 20% | 58 d |
  | ALL x1.25 | +172% (kill d60) | +439% / 47% (kill d80) | 3.90 | 58% / 58% | 42% | 28 d |
  | ALL x1.5 | +198% (kill d60) | +638% / 48% (kill d80) | 3.84 | 52% / 52% | 48% | 21 d |
  | ALL x2.0 | +411% (kill d54) | +978% / 46% (kill d61) | 2.75 | 43% / 42% | 58% | 14 d |
  | NATIVE x0.75 (config-only) | +304% | +167% / 47% (kill d115) | 5.41 | 60% / 70% | 29% | 51 d |
  | NATIVE x1.25 | +162% (kill d61) | +408% / 46% (kill d104) | 4.91 | 64% / 65% | 35% | 31 d |
  | NATIVE x1.5 | +202% (kill d60) | +599% / 46% (kill d80) | 3.90 | 62% / 61% | 39% | 25 d |
  | NATIVE x2.0 | +277% (kill d60) | +1022% / 47% (kill d79) | 3.82 | 56% / 55% | 45% | 17 d |
  | RUN current x1.0 | +431% | +279% / 50% (kill d115) | 5.15 | 64% / 68% | 32% | 40 d |
  | RUN ALL x1.5 / x2.0 | +170% (kill d61) / +1456% | +861% / 45% (kill d106) / +1845% / 42% | 4.05 / 4.65 | 53%/52% / 43%/43% | 48% / 57% | 21 / 14 d |
  | WF chrono return or ret/maxDD (ALL, NATIVE; STD and RUN): picks x2.0 every month | | +978% / 46% (kill d61) [ALL] / +1022% (kill d79) [NAT] | 2.75 / 3.82 | 43%/42% / 56%/55% | 58% / 45% | 14 / 17 d |
  | WF prior-window bootstrap P2x180 (and P2x180-pkill), ALL: x0.75 every month | | +267% / 41% | 7.20 | 63% / 79% | 20% | 58 d |
  | WF prior-window bootstrap, NATIVE: x0.75 every month | | +167% / 47% (kill d115) | 5.41 | 60% / 70% | 29% | 51 d |
- **Decision: DROPPED, nothing changed, no restart.** A bigger book does the opposite of the hope. Every scale >1 is killed in-sample (d54-61). OOS it reaches 2x faster when it does (med 14-31 d), but P2x 180d falls to 42-65% and pkill rises to 35-58%. The Sep-Nov folds turn into -30% months, and the margin budget skips 15-40% of entries. Chrono-return walk-forwards always pick x2.0 and lose badly. The only winner points the other way: **ALL x0.75** (P2x 180d 79% vs 68%, pkill 20% vs 32%, same OOS return and lower DD, but P2x 90d flat and med 2x 58 d vs 40 d). The prior-window-bootstrap walk-forward picks it every month. However, it cannot be applied by config: the config-only NATIVE x0.75 is within noise (70%/29% vs 68%/32%, OOS return +167% vs +272%). The full version needs a mirror size multiplier in mirror.go (paper fast and desk10 copies x0.75). Next idea: add an optional `mirror.size_mult` (default 1, per source) to the runner and re-test ALL x0.75 with December as a new OOS fold (and 2 more split salts) before applying. Note it trades speed for safety (median 58 d to 2x).

## 2026-12-07 19:10-19:28 ICT: pass 29 (desk-improve-loop), live-c ALL-leg risk x0.75 re-test (REAL MONEY desk)
- **Health (19:08 ICT, from parent check):** grokdesk-live active, LIVE (real money), equity 153.60, 0 positions, 0 orders since go-live 17:26 ICT. Mirror fresh. All 11 paper desks up; none opened anything since go-live (no missed signals). Not redone.
- **Idea (queued by pass 28):** ALL x0.75 global risk scale (every leg, including mirrored paper fast and desk10 copies). Re-tested with (a) the real cap 153.60 and the runner margin model (RUN: budget 85% of min(eq, cap) = 130.56 at start, qty scaled down to the remaining budget, skip below ~5.1 USDT notional), (b) x0.85 middle point and x0.65 for context, (c) 2 more split salts (a, b) next to the pass 28 salt, and 3 bootstrap block seeds (7, 11, 23). ALL scales every leg, so its trades do not depend on the split salt (identical across salts, checked). Only NATIVE (config-only reach) moves with the salt. **December 2026 OOS fold: not possible.** The 1m panel (at10/P.npy, 398 coins) and every event/rank file end 2026-12-01; a December fold needs the whole panel/event/rank pipeline rebuilt. Not attempted. Code livec1/gscale29.py, logs gscale29_salt{0,a,b}.log.
- **BACKTEST, NOT live** (153.60 USDT runner sim, RUN margin, 45% dd kill + 105/150 floor; IS Apr-Jun, OOS Jul-Nov; P2x/pkill = range over 3 bootstrap seeds):
  | setup | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **current x1.0** | +431% | +279% / 50% (kill d115) | 5.15 | 64% / 67-68% | 32% | 39-40 d |
  | **ALL x0.75** | +303% | +318% / 40% | 7.07 | 62-64% / 78-80% | 19-21% | 57-59 d |
  | ALL x0.85 | +360% | +398% / 44% | 7.04 | 64-66% / 74-75% | 25-26% | 49-50 d |
  | ALL x0.65 | +243% | +230% / 35% | 7.20 | 57-58% / 83-84% | 12-14% | 68-70 d |
  | NATIVE x0.75 (config-only), salts 0/a/b | +302/+363/+310% | +177/+331/+218% | 5.2-7.0 | 59-64% / 69-74% | 26-30% | 49-52 d |
  | NATIVE x0.85, salts 0/a/b | +352/+392/+357% | +234/+259/+264% | 5.2 | 62-65% / 69-72% | 28-31% | 44-46 d |
  | WF prior-window bootstrap P2x180 (and P2x180-pkill), ALL {0.65,0.75,0.85,1.0}: x0.65 every month | | +230% / 35% | 7.20 | 58% / 83% | 13% | 68 d |
  Monthly folds Apr..Nov (current / ALL x0.75): +182/+125, -13/-7, +137/+93, +150/+105, +77/+56, +8/+6, +16/+19, -16/-9%. Margin skips (OOS entries): current 7.4%, x0.75 2.9%, x0.85 3.8%.
- **Decision: APPLIED ALL x0.75** (restart 19:25:51 ICT). With the real cap and runner margin it beats current on every OOS measure except speed: return +318% vs +279%, maxDD 40% vs 50%, no chrono kill (current is killed d115), P2x 180d 78-80% vs 67-68%, pkill 19-21% vs 32%, steady across 3 bootstrap seeds and salt-independent. P2x 90d is flat (62-64% vs 64%) and median 2x is slower (58 d vs 40 d). The walk-forward picks a lower scale every month, all the way down to x0.65. x0.65 was not taken: it gives up P2x 90d (58%) and OOS return (+230% < current), and Palm's appetite is high. x0.85 is a weaker middle point (74%/25%). Config-only NATIVE x0.75 stays within noise for 2 of 3 salts, so the runner change was needed. Caveat: no December fold, and the gain comes mostly from staying clear of the 45% dd kill (smaller losing months), not from better trades.
- **Change:** new optional `mirror.size_mult` (per src tag, "*" fallback, default/<=0 = x1, stacks with btc_long_gate) in server/grokdesk/mirror.go. live-c.json: mirror.size_mult fast/desk10/* 0.75, rules.risk_pct 3 -> 2.25, W5_strict_x2 6 -> 4.5, W5_wick_fade 3 -> 2.25, roll risk_pct 1.5 -> 1.125. Commits 88a3a44, 47bb8c7, ea21405 on cursor/live-c-runner (PR #26). See CHANGELOG.
- **Next idea:** build a December 2026 fold (extend the 1m panel and events past Dec 1) and re-check x0.75 against x0.65/x0.85 once ~3-4 weeks of December data exist. Also watch live: mirrored copies now show `size_mult x0.75` in the open log line.

## 2026-12-07 21:08-21:13 ICT: pass 30 (desk-improve-loop), live-c mirror staleness check + desk9/desk5 Pump Fade as a 4th family (REAL MONEY desk)
- **Health (parent, 21:08 ICT):** grokdesk-live active, LIVE, equity 153.60, 0 positions, 0 orders since go-live 17:26 ICT; 11 paper desks up; fast/desk6/desk10 opened nothing since go-live. Server state/mirror.json age 13 s at 21:09 ICT (fresh).
- **Mirror stale 20:05-20:11 ICT (server journal 13:10:21-13:10:51 UTC, 329-359 s): not a push_mirror.py / mirror_watchdog.sh fault, nothing changed.** The whole box froze from ~20:02:40 to ~20:11 ICT: paper desk logs have the same hole (logs/desk.log RESULT 13:02:40 UTC -> next cycle 13:11:11 UTC; fast desk skipped the 13:05Z 5m bar and scanned it 81 s late at 13:11:20Z), no push failure was logged (the process was paused, not erroring), and dmesg shows host-side VM events at that time (`crng reseeded due to virtual machine fork` 19:51, virtio_balloon "Out of puff" bursts, systemd-logind/timesyncd/journald watchdog aborts 20:03-20:15). The 42-173 s "timeouts" in push_mirror.log (14:08, 14:24, 14:52 ICT) are the same pauses; the 6.0 s ones recover on a fresh connection within one poll. Impact on live-c: none (the source desks run on the same box and were frozen too, so no signal was missed; a stale book changes nothing on the runner). Not fixable from our code; if it repeats often, moving push_mirror + the source desks off the box is the only real fix.
- **Idea (new; no pass ever added the pump fade to live-c):** desk9 Pump Fade BTC-Sized (AT-19: short hot top-10 coins +15%/24h after RSI15m>=75, bearish close; 3 ATR stop, 3R, 12h; risk x1.5 if BTC 7d>0 else x0.5), and flat desk5 variant, as a mirrored 4th family beside the pass 29 baseline (ALL x0.75). AT-12 pump trade set, coins TRADING on real Binance USDT-M (exchangeInfo from www.binance.com/fapi/v1, 2245 of 2347 trades), 0.24% RT + funding, 153.60 cap + runner margin (RUN), 45% dd kill + 105 floor. The stored trades re-simulate exactly at entry i+2 ("delay1" = what the paper desk gets); "delay0" is one minute EARLIER than the paper desk and not reachable by a mirror. Pump risk {0.5,1,1.5,2.25}% (after x0.75) picked by monthly walk-forward. Code livec1/pump30.py, log pump30.log.
- Pump R per trade OOS: -0.036 (BTC-weighted +0.003) at the desk's own entry, n1361 (8.9/d); IS +0.014 (+0.054). Daily-R corr vs baseline +0.22 (no diversification).
- **BACKTEST, NOT live** (IS Apr-Jun, OOS Jul-Nov; P2x/pkill over bootstrap seeds 7/11/23):
  | setup | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **baseline ALL x0.75** | +303% | +318% / 40% | 7.07 | 62-64% / 78-80% | 19-21% | 57-59 d |
  | +d9 0.5% (desk entry) | +222% | +281% / 40% | 14.3 | 61-62% / 75-76% | 24% | 55 d |
  | +d9 1.0% | +176% | +159% / 46% (kill d96) | 9.1 | 50-52% / 55-57% | 43-44% | 43-45 d |
  | +d9 1.5% | +53% (kill d60) | +166% / 45% (kill d80) | 7.6 | 39-40% / 40-42% | 58-60% | 32-33 d |
  | +d5 0.5% | +59% (kill d61) | +209% / 44% | 14.3 | 54-55% / 68-69% | 30-31% | 57-58 d |
  | +d9 0.5% one minute earlier (unreachable) | +206% | +413% / 39% | 14.3 | 70-71% / 84% | 15-16% | 52 d |
  | WALK-FORWARD d9/d5 (prior return, prior boot P2x180) | picks 0% every month = baseline | +318% / 40% | 7.07 | 63% / 79% | 20% | 58 d |
- **Decision: DROPPED, nothing changed, no restart.** At the paper desk's own entry timing every pump size is worse than the baseline on return, P2x and kill odds, and bigger sizes are killed in-sample; both walk-forwards keep 0% in all 5 OOS months. The only good-looking row needs a fill one minute before desk9's, which a mirror (15 s push + 15 s sync) cannot reach. The pump fade edge is entry-latency sensitive, like w6. A native pump leg in the runner would only match the "delay1" row (desk timing), which still loses. Next idea: December fold (queued by pass 29) or a family with a slower entry (1h+ bars) where mirror lag doesn't matter.

## 2026-12-07 23:11-23:17 ICT: pass 31 (desk-improve-loop), live-c 1h Breakdown Short as a latency-insensitive added leg (REAL MONEY desk)
- **Health (parent, 23:10 ICT):** grokdesk-live active, LIVE, real equity 155.73, 1 open position SNXXUSDT long (W60 roll leg), ZETAUSDT short closed +3.37 net; mirror fresh; 11 paper desks up. Not redone.
- **Idea (queued by pass 30: a slow-entry family where mirror/runner lag doesn't matter):** 1h BREAKDOWN SHORT, taken unchanged from the 2026-12-04 BACKTEST_REPORT "best candidate to paper-test next" (no re-tuning here): 1h close below the prior 48 1h lows, coin in the hot scanner top 20 (at10 rank at the 1h close), 1h quote volume >= its 20h mean, ATR14(1h) <= 3%, BTC 1h close < BTC EMA200(1h); SL 3 ATR (0.5-8%), trailing stop 1x SL from the best price once +1R, max hold 24h, 1m-bar exits. Entry at the next 1h open + 1/5/15 min. Coins TRADING on real Binance USDT-M (pass 30 exchangeInfo list, 522 coins; no new market data fetched). 0.24% RT + funding. Added beside the pass 29 baseline (ALL x0.75) at leg risk {0.5,1,1.5,2.25}%, 153.60 cap, runner margin (RUN), 45% dd kill + floor; WF picks leg risk monthly. Neighbour check: 108 variants (48h/24h/96h low, vol 1x/2x, top 10/20/40, BTC gate on/off, trail/2R TP/fast exits), leg alone. Code livec1/bd31.py, bd31n.py; logs bd31.log, bd31n.log.
- Leg alone (delay 1): IS +0.066 R n27 (0.30/d); OOS +0.083 R n107 (0.70/d); daily-R corr vs baseline -0.09 (real diversification). Monthly R Apr..Nov: -0.18/4, +0.09/21, +0.32/2, +0.08/9, -0.01/4, -0.28/15, -0.05/38, +0.35/41. Latency-insensitive as hoped (OOS R +0.083 / +0.073 / +0.071 at 1 / 5 / 15 min).
- **BACKTEST, NOT live** (IS Apr-Jun, OOS Jul-Nov; P2x/pkill over bootstrap seeds 7/11/23):
  | setup | IS ret | OOS ret / DD | trades/day | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | **baseline ALL x0.75** | +303% | +318% / 40% | 7.07 | 62-64% / 78-80% | 19-21% | 57-59 d |
  | +bd 0.5% | +294% | +328% / 42% | 7.80 | 62-65% / 79-81% | 18-20% | 57-58 d |
  | +bd 1.0% | +294% | +352% / 42% | 7.79 | 64-66% / 80-82% | 17-19% | 56-57 d |
  | +bd 1.5% | +294% | +377% / 43% | 7.79 | 66-68% / 81-83% | 16-18% | 55-56 d |
  | +bd 2.25% | +294% | +406% / 43% | 7.78 | 68-69% / 82-83% | 16-17% | 53-54 d |
  | +bd 1.0% at +5 / +15 min | +295 / +289% | +341 / +339% / 43% | 7.7-7.8 | 64-66% / 80-82% | 17-19% | 56-57 d |
  | WF prior return (picks 0, 2.25, 2.25, 2.25, 2.25%) | +303% | +399% / 43% | 7.73 | 67-69% / 82-83% | 16-17% | 54 d |
  | WF prior boot P2x180 (picks 0% every month = baseline) | +303% | +318% / 40% | 7.07 | 62-64% / 78-80% | 19-21% | 57-59 d |
  Monthly folds Apr..Nov (baseline / +bd 2.25%): +125/+121, -7/-9, +93/+96, +105/+108, +56/+55, +6/+0, +19/+15, -9/+24%.
- **Decision: DROPPED, nothing changed, no restart.** The headline rows pass the bar (P2x 180d 82-83% vs 78-80%, pkill 16-17% vs 19-21%, OOS +406% vs +318%), but the whole gain is the November 2026 sell-off: leg alone Jul-Oct = -5.5 R over 66 trades, Nov = +14.4 R over 41; the Jul-Oct folds are flat or worse (Sep +0% vs +6%, Oct +15% vs +19%) and IS is slightly worse (+294% vs +303%). The neighbour grid confirms it is a regime bet, not an edge: of 108 variants only 20% are positive in IS and 6% in Jul-Oct, but 65% in Nov (BTC-gated trail variants: IS 5/18, Jul-Oct 0/18, Nov 18/18). The bootstrap WF never takes it, and the rule itself was picked on Dec 4 after seeing Jul-Nov, so this "OOS" is not clean. Adding it would pay only in a crash month and drag the other months.
- **Next idea:** keep this rule as a December check: once a December 2026 fold exists (queued by pass 29), re-run bd31.py unchanged. If it is positive in a non-crash December, reconsider at 1%. Otherwise try a 4h trend-pullback LONG with the BTC 7d>0 regime (the opposite-regime mirror of this leg), with the same neighbour check before any portfolio test.

## 2026-12-08 01:10-01:13 ICT: pass 32 (desk-improve-loop), live-c 4h trend-pullback LONG with the BTC 7d>0 regime (REAL MONEY desk)
- **Health (parent, 01:09 ICT):** grokdesk-live active, LIVE on fapi.binance.com, real equity 155.44, 0 positions (SNXXUSDT long closed at stop -1.80 net, 16:12 UTC = 23:12 ICT), 14 orders since go-live; mirror fresh; 11 paper desks up, nothing opened since 16:08 UTC. Not redone.
- **Idea (queued by pass 31: the opposite-regime mirror of the 1h breakdown short, slow entry, adds longs to a mostly-short book):** 4h TREND-PULLBACK LONG. Pre-registered rule, fixed before any run: UTC 4h bars from the 1m panel; EMA20(4h) > EMA50(4h) and close > EMA50; previous 4h low <= its EMA20 (pullback touch); this 4h bar closes back above EMA20 and bullish (close > open); ATR14(4h) <= 5%; coin in hot scanner top 20 at the 4h close; BTC 7d return > 0 (BTC 1h close vs 168 bars earlier, same as btctrend.go). Exit: SL 2 ATR(4h) clip 0.5-8%, trail 1x SL from best once +1R, max hold 48h, 1m-bar exits; entry next 4h open + 1 min. Coins TRADING on real Binance USDT-M (pass 30 list, no new market data fetched). 0.24% RT + funding. Neighbour check FIRST (as pass 31): 108 variants = EMA 10/30, 20/50, 50/100 x top 10/20/40 x BTC 7d gate on/off x exits trail(2 ATR, 48h) / tp2(2 ATR SL, 2R TP, 24h) / fast(1.5 ATR, trail 0.7, 12h) x trigger bullish/any; leg alone, R per trade summed by period. Code livec1/pb32n.py, log pb32n.log.
- **BACKTEST, NOT live, leg alone (R sums, IS Apr-Jun / Jul-Oct / Nov):**
  | set | share positive IS | Jul-Oct | Nov | median sum IS / Jul-Oct / Nov |
  |---|---|---|---|---|
  | all 108 variants | 31% | 31% | 11% | -2.3 / -2.6 / -1.0 R |
  | 54 BTC-gated variants | 37% | 17% | 9% (most have 0 Nov trades: BTC 7d < 0 all month) | -1.8 / -4.2 / 0.0 R |
  | **pre-registered row** (20/50, top 20, gated, trail, bullish) | -0.07 R n27 (-1.9 R) | -0.12 R n57 (-6.9 R) | n0 | monthly Apr..Oct -0.11/14 -0.02/11 -0.09/2 -0.29/16 +0.38/15 -0.11/18 -0.73/8 |
  No variant is positive in all three periods; 14 are positive in IS and Jul-Oct, but they are scattered (mostly ungated EMA50/100 tp2, and all of those lose in Nov), so no cluster to pick without overfitting.
- **Decision: DROPPED at the robustness gate, nothing changed, no restart, no portfolio test** (the pass rule: no portfolio test unless the neighbours are robust). The pre-registered rule loses in IS and Jul-Oct, and only about 1 in 3 neighbours is positive in any period. The BTC 7d>0 gate makes it worse (17% positive in Jul-Oct vs 31% overall) and switches the leg off in November, so it adds no edge and no useful diversification. A 4h pullback-long on hot top-N coins, after costs, has no edge in this panel.
- **Next idea:** the December fold (queued by passes 29 and 31): extend the 1m panel, events and ranks past 2026-12-01 from data.binance.vision / www.binance.com/fapi/v1, then re-check ALL x0.75 against x0.65/x0.85 and re-run bd31.py unchanged on December.

## 2026-12-08 03:11-03:48 ICT: pass 33 (desk-improve-loop), December fold
- **Health (parent, 03:07-03:11 ICT):** grokdesk-live active, LIVE on fapi.binance.com, real equity 159.45, 1 position BBUSDT short, 26 orders since go-live; mirror fresh; ops/health.json ok for all paper desks. Not redone.
- **Idea (queued by passes 29, 31, 32):** build a December 2026 out-of-sample fold, then (a) re-check ALL x0.75 (live) against x0.65 / x0.85 (and pre-pass-29 x1.0) and (b) re-run the pass 31 1h breakdown short (bd31.py) unchanged. Nothing on live-c, its server or any paper desk was touched.
- **Data (Dec 1-6 UTC only, 6 complete days):** Dec 7 UTC was not complete (it ends 07:00 ICT) and its daily file was 404 on data.binance.vision. 1m klines = data.binance.vision daily zips for the 370 at10 panel coins that are TRADING on real Binance USDT-M (pass 30 list): 2220 files, 0 fails, 0 blocks. Funding = www.binance.com/fapi/v1/fundingRate (1 req per 1.2 s, 370 symbols, no 4xx). binance_ban.json had expired (Dec 6 18:26 ICT). Panel /workspace/pass33dec/at10/P.npy (Apr 1 - Dec 7 00:00 UTC). Rank / rank_tn: copied, tail recomputed with the same formula (overlap match 1.000). W events re-extracted with the unchanged at10/ev.py (Apr-Nov events identical to the stored ones: 15172/31682/69735 of 15172/31682/69735). desk10 cc trades for December rebuilt on 15m bars from the panel (AT-13 rule k4 v3 delay 6, hot-20). Check against the stored list: Oct 18 of 18 and Nov 24 of 27 trades match (rank universe = at10 coins, not r8's 677). Harness unchanged except paths (copies in overhaul/pass33/; universe filter = pass 29 tn_syms, as before). The pipeline reproduces pass 29 Jul-Nov: x0.75 OOS +320% / DD 40% (pass 29: +318% / 40%). Nov fold -8% vs -9% because of trades cut at Dec 1 in the old panel. Code overhaul/pass33/gs33.py, bd33.py; logs gs33.log, bd33.log; data build /workspace/pass33dec/ (dl_dec.py, dl_fund.py, build_dec.py, ev_dec.py, cc_dec.py).
- **Market:** December so far is a crash. BTC went from 59.5k to 46.4k from Dec 1 to Dec 7 00:00 UTC (-22.1%, low 40.8k). BTC 7d return was -2.7% at Dec 1 and -22.6% at Dec 7 (min -30.2%), below 0 for 75% of hours, and BTC was under its 1h EMA200 for 88% of hours. November was -23.1%.
- **BACKTEST, NOT live** (153.60 cap, runner margin RUN, 45% dd kill + floor, 0.24% RT + funding; DEC = fresh 153.60 start on Dec 1, open trades marked at the Dec 7 00:00 UTC close):
  | setup | DEC ret / DD | DEC trades/day | Jul-Nov OOS ret / DD (this rebuild) | Jul-Dec chained | pass 29 P2x180 / pkill |
  |---|---|---|---|---|---|
  | ALL x0.65 | +21.3% / 5.0% | 7.50 (n45) | +231% / 35% | +302% / 35% | 83-84% / 12-14% |
  | **ALL x0.75 (live)** | +24.8% / 5.7% | 7.50 (n45) | +320% / 40% | +425% / 40% | 78-80% / 19-21% |
  | ALL x0.85 | +28.3% / 6.5% | 7.50 (n45) | +401% / 44% | +543% / 44% | 74-75% / 25-26% |
  | x1.0 (pre pass 29) | +33.7% / 7.6% | 7.50 (n45) | +279% / 50% (kill d115) | killed d115 | 67-68% / 32% |
  December signals before the portfolio: w6 50 (+5.95 R), cc 5 (+5.05 R), hf 4 (+4.66 R); mean +0.265 R. 0% margin skips. The same 45 trades at every scale, so the scales differ only in size.
- **bd31 rule unchanged (1h breakdown short, delay 1), leg R mean/n/sum by month:** Apr -0.18/4/-0.7, May +0.09/21/+1.8, Jun +0.32/2/+0.6, Jul +0.08/9/+0.7, Aug -0.01/4/-0.0, Sep -0.28/15/-4.1, Oct -0.05/38/-2.0, Nov +0.35/41/+14.4, **Dec 1-6 +0.10/6/+0.6** (3 wins, 3 stops). Apr-Nov is identical to pass 31. Delays 5 / 15 min in Dec: +0.8 / +0.8 R. As a portfolio leg, baseline + bd 1.0% gives DEC +25.5% / DD 4.6% (n51) vs +24.8% / 5.7%, and Jul-Nov +355% / 42% vs +320% / 40%.
- **Decision: NO CHANGE, no restart.** x0.85 beats x0.75 in December (+28.3% vs +24.8%), but it loses on the pass 29 Jul-Nov risk metrics: DD 44% vs 40%, P2x 180d 74-75% vs 78-80%, pkill 25-26% vs 19-21%. That fails the rule. x0.65 loses in December. In a 6-day winning week a bigger scale always shows a bigger return, so December gives no new information on the scale; x0.75 stays. bd31 is mildly positive in December, but December is a crash month (BTC -22%, 7d return down to -30%). Pass 31's condition was "positive in a NON-crash December", so it stays dropped: it again pays only in a sell-off.
- **Next idea:** re-run gs33.py / bd33.py once the fold has 3-4 weeks, ideally including a non-crash stretch (add days with dl_dec.py `days`, then build_dec.py T1, ev_dec.py, cc_dec.py). Compare live fills since go-live (Dec 7 17:26 ICT) with the backtest on the same days once the panel covers Dec 7+.

## 2026-12-08 05:05-05:15 ICT: pass 34 (desk-improve-loop), live fill cost audit (REAL MONEY desk)
- **Health (parent, 05:04-05:05 ICT):** grokdesk-live active, LIVE on fapi.binance.com, real equity 160.39, 1 position BBUSDT short, 26 orders since go-live; mirror fresh; paper desks ok (desk6/7/8 briefly showed 308 s cycle age, back to 9 s). Not redone. Read-only audit: no restart, no config change, no order placed or cancelled.
- **Sources:** server logs/live-orders.jsonl, journalctl -u grokdesk-live (since 10:26 UTC), state/live-state.json, state/shadow-live-c.db (read-only), `ctl.sh leftovers` (signed GETs, DryRun client) and `ctl.sh snapshot`; public fapi 1m klines + exchangeInfo (ticks); box ledgers desk6/state/ledger.json, desk10/state/ledger.json, fast/state/paper-fast.db. No userTrades/income call of my own (no key use), so per-fill commission comes from the runner's round_trip rows and funding is estimated from the journal funding rates.
- **What "26 orders" is (REAL MONEY):** 4 real market entries, all native roll W60 wick-fade (none mirrored): ZETAUSDT short 21:25 ICT, SNXXUSDT long 22:27, BLESSUSDT short 02:09, BBUSDT short 02:53 (still open). Each entry = isolated + leverage + MARKET + STOP_MARKET + TAKE_PROFIT_MARKET (5 writes x 4 = 20) plus algo cancels after the 3 exchange exits (6). Every entry got both SL and TP algos (no WARN); BBUSDT has both algos open (algo ids match live-state). Stops/TPs are at the intended levels: ref x(1 -/+ 8%) and ref x(1 +/- 16%), tick-rounded (BB 0.005273 / 0.004101 = ref 0.0048824 x1.08 / x0.84).
- **Fills, REAL MONEY** (ref = the runner's intended price = shadow entry / (1 -/+ 8 bps slip); bps + = cost, - = in our favour):
  | trade | ref / signal-min close | real fill | entry slip vs ref / vs close | exit | trigger -> real exit | exit slip | fees (per side) | funding | real net vs shadow net |
  |---|---|---|---|---|---|---|---|---|---|
  | ZETA short | 0.04940 / 0.04945 | 0.04984 | -89 / -79 | TP | 0.04150 -> 0.041584 | +20 | 0.0200 (5.0 bps) | 0 | +3.588 vs +3.367 |
  | SNXX long | 2.2268 / 2.218 | 2.225 | -8 / +32 | SL | 2.049 -> 2.047 | +10 | 0.0166 (4.0 bps) | ~0.0025 paid (rate 0.0118%) | -1.743 vs -1.799 |
  | BLESS short | 0.021413 / 0.021525 | 0.021491 | -37 / +16 | TP | 0.017987 -> 0.018009 | +12 | 0.0199 (5.0 bps) | 0 | +3.490 vs +3.382 |
  | BB short (open) | 0.0048824 / 0.004879 | 0.0048677 (exchange entryPrice) | +30 / +23 | - | SL 0.005273 / TP 0.004101 open | - | - | ~0.0008 paid so far | uPnL +1.60 at 05:07 ICT |
  All exits were the exchange algos (taker, last-price trigger). Fees match Binance taker 5 bps/side (SNXX 4 bps). Real net beat the shadow ledger by +0.38 USDT over 3 trades (the shadow charges 8 bps slip per side and adds 8 bps on top of the real exit price).
- **Round-trip cost, REAL MONEY (bps of entry notional, n = 3 closed):** fees 8.7 + exit slip 14.1 (10-20, every exit worse than its trigger) + funding 0.4 = **23.1 bps before entry slip**, i.e. the deterministic part alone already equals the 0.24% backtest assumption. Entry slip is noise-dominated: vs ref mean -45 bps (favourable, ZETA -89 outlier), vs signal-minute close -10 bps mean but +19/+23/+32 adverse on 3 of 4 entries. All-in RT vs signal close: ZETA -0.50%, SNXX +0.50%, BLESS +0.37% (mean +0.13%, median +0.37%); vs runner ref: -0.60% / +0.10% / -0.15%. **Likely structural RT cost 0.25-0.45% + funding vs the 0.24% assumption** (fee ~0.09% + stop/TP market exits ~0.14% + entry 0-0.20% on these thin hot coins). n is far too small for a firm number.
- **Bug found (no PnL impact): `entry: 0` on 3 of 4 live positions** (ZETA, BLESS, BB; SNXX was fine). The MARKET answer (newOrderRespType RESULT) came back with avgPrice 0, and ResolveFill's single immediate follow-up (GET order, then userTrades with startTime 0) did not have the fill yet, so live_desk.go:514 stored `Entry: fill.AvgPrice` = 0 and nothing ever backfills it. Impact checked: PnL/round trips use userTrades (correct); exits are driven by the shadow paper position (correct entry 0.0048785) and the absolute exchange SL/TP; roll trailing is 0 and lives on the paper side; mirror.go uses the paper entry. Affected: live-status/snapshot/UI show entry 0, notional 0, unrealized 0 (snapshot account.unrealized_pnl 0 while the exchange has +1.60), and usedInitialMargin (live_desk.go:393) would count 0 margin for an exchange position missing from the shadow book (only after a ledger mismatch; then the budget is overstated by that position's margin).
  **Plain fix (written up, NOT deployed):** server/grokdesk/live_desk.go, liveReconcile `default:` branch (after the qty check, ~line 757) add
  `if lp.Entry <= 0 && ep.Entry > 0 { lp.Entry = ep.Entry; l.save(); l.logf("%s entry backfilled from the exchange position: %g", s, ep.Entry) }`
  and in live_api.go ResolveFill (~line 744) query `c.Trades(ctx, sym, time.Now().Add(-2*time.Minute).UnixMilli())` instead of `c.Trades(ctx, sym, 0)`, retrying the order/trades lookup up to 3x with 300 ms sleeps while AvgPrice <= 0. Add a live_test.go case with a fakeEx whose Market returns avg 0 and whose Positions returns the entry. The reconcile backfill alone fixes BBUSDT on the next cycle after deploy.
- **Other checks:** quantity rounding loses <0.1% (ZETA 437 vs 437.35, BB 4424 vs 4427.5, SNXX 9.7 vs 9.692 rounds up 0.08%). No skipped signals: desk6 (the roll source) took BLESS and BB since go-live and live-c took both (same minute; desk6 entries 0.0215557 / 0.0048741); live-c also took ZETA and SNXX, which desk6 did not take; fast and desk10 opened nothing since go-live, so no mirror orders were due. Minor: on exchange_exit the shadow ledger applies its 8 bps slip on top of the real exit price (double count, shadow ~8 bps pessimistic per exit).
- **Decision: NO CHANGE, no restart** (audit pass; entry-0 fix handed to the parent to deploy). A backtest sensitivity re-run is warranted: gs33.py at 0.35% and 0.45% RT (+ funding), since the measured fee + exit slip alone already uses the whole 0.24% budget.
- **Next idea:** (1) cost-sensitivity re-run of ALL x0.75 at 0.35/0.45% RT; (2) make the TP a reduce-only LIMIT at the target (maker ~2 bps, no slip) instead of TAKE_PROFIT_MARKET: 2 of 3 exits were TPs that slipped 12-20 bps; (3) redo this audit at n >= 15 closed trades using userTrades/income through a read-only runner subcommand (add `grokdesk-live fills --since`) so commission and funding are exact.
- **Applied (05:12-05:17 ICT, REAL MONEY desk, plain bug fix, Palm's standing order to change live-c without asking):** entry-0 fix deployed. (1) liveReconcile default branch copies the exchange entryPrice into a 0 entry (never overwrites a nonzero one) and saves; (2) ResolveFill asks userTrades with startTime now-2min and tries up to 3x, 300 ms apart, while the price is 0. Commit b888e29 on cursor/live-c-runner (on top of 06393a2, which holds the last-scans files the pass 29 binary was built with). Restart 22:14:12 UTC = 05:14:12 ICT; at start the runner logged "backfilled BBUSDT entry 0.0048677314647 from the exchange position". BBUSDT short survived (qty 4424, SL algo 3000002516784000 / TP algo 3000002516784003 still open on the exchange), real equity 160.13, used margin 21.60 (was counted from entry 0 before). No orders placed or cancelled. Details in CHANGELOG.

## 2026-12-08 07:08-07:20 ICT: pass 35 (desk-improve-loop), cost sensitivity + limit TP (REAL MONEY desk)
- **Health (07:06 ICT, from parent check):** grokdesk-live active, LIVE fapi, real equity 159.30, BBUSDT short open, no errors, mirror fresh, 11 paper desks ok. Nothing touched this pass (research only, no restart).
- **Idea (queued by pass 34):** (a) re-run the live setup ALL x0.75 (and x0.65/x0.85, per-leg R, leg cuts on the most cost-sensitive leg) at 0.24/0.35/0.45% RT + funding; (b) TP as a reduce-only post-only LIMIT at the target (maker 0.02%, zero slip; fills only when a later 1m bar trades >= 2 bps THROUGH the target, else the position stays under SL/time exit with the limit resting) vs TAKE_PROFIT_MARKET (taker + ~15 bps slip). Cost model: a limit-TP fill saves 0.18% vs the all-market RT cost (0.03% fee + 0.15% slip); SL and time exits keep the full RT cost. Harness = pass 33 gs33.py (153.60 cap, RUN margin, 45% dd kill + 105 floor, panel /workspace/pass33dec to Dec 7 00:00 UTC). Every trade re-simulated on 1m bars to get its exit type (w6 and hf reproduce the stored trades exactly; cc is a 15m list, 1m resim differs on 25% of trades, so a like-for-like 1m market base is shown too; 2 cc trades are off-panel and kept). Code overhaul/pass35/p35.py, p35b.py; logs p35.log, p35b.log.
- **Fill check:** all 500 TP exits also fill as a limit (98.2% on the same bar, 1.8% later); the TP bar trades through the target by a median 107 bps, only 1.8% by < 2 bps, 6.2% by < 10 bps.
- **BACKTEST, NOT live** (P2x/pkill = OOS Jul-Nov day bootstrap, seed 7):
  | setup | IS ret | OOS Jul-Nov ret / DD | trades/day | DEC 1-6 | P2x 90d / 180d | pkill | med 2x |
  |---|---|---|---|---|---|---|---|
  | x0.75 mkt-TP @0.24% (= pass 33) | +303% | +320% / 40% | 7.07 | +24.8% | 64% / 79% | 19% | 58 d |
  | **x0.75 mkt-TP @0.35% (current, realistic)** | +252% | +210% / 43% | 7.18 | +23.7% | 53% / 70% | 28% | 63 d |
  | x0.75 mkt-TP @0.45% | +211% | +80% / 48% (kill d115) | 5.41 | +22.7% | 43% / 59% | 39% | 66 d |
  | x0.65 mkt-TP @0.35 / 0.45% | +205 / +174% | +155% / 40% ; +104% / 44% | 7.20 | +20.4 / +19.6% | 47/73% ; 38/62% | 21% ; 31% | 75 / 79 d |
  | x0.85 mkt-TP @0.35 / 0.45% | +302 / +253% | +156% / 46% (kill d106) ; +127% (kill d104) | 4.9 | +27.1 / +25.9% | 55/65% ; 45/55% | 34% ; 45% | 52 / 55 d |
  | x0.75 mkt-TP hf x0.5 @0.35 / 0.45% | +181 / +154% | +172% / 30% ; +123% / 33% | 7.20 | +15.4 / +14.6% | 50/83% ; 39/72% | 9% ; 16% | 79 / 85 d |
  | x0.75 mkt-TP hf off @0.35% | +145% | +152% / 27% | 6.24 | +12.2% | 43% / 85% | 6% | 88 d |
  | **x0.75 LIMIT-TP @0.35%** | +268% | **+267% / 43%** | 7.17 | +24.2% | 57% / 73% | 25% | 60 d |
  | x0.75 LIMIT-TP @0.24 / 0.45% | +322 / +226% | +380% / 41% ; +113% / 47% (kill d115) | 7.08 / 5.43 | +25.3 / +23.2% | 68/83% ; 48/64% | 16% ; 34% | 55 / 63 d |
  | LIMIT-TP @0.35%, fill needs 5 / 10 bps through | +268 / +233% | +267% / +254%, DD 43% | 7.17 | +24.2% | 57/73% ; 56/72% | 25% ; 27% | 60 d |
  | LIMIT-TP @0.35%, only 0.09% saved per TP | +258% | +250% / 43% | 7.18 | +24.0% | 55% / 72% | 27% | 61 d |
  | 1m-resim market base @0.35% (like-for-like for cc) | +248% | +230% / 44% | 7.18 | +23.7% | 54% / 70% | 28% | 62 d |
  Per-leg R/trade OOS at 0.24 / 0.35 / 0.45%: w6 +0.102 / +0.087 / +0.075 (n 1059), **hf +0.069 / +0.048 / +0.028** (n 213, loses edge first), cc +0.122 / +0.108 / +0.096 (n 80). With limit TP at 0.35%: w6 +0.093, hf +0.055, cc +0.113. Dec R small-n (hf 4, cc 5 trades, both ~+1R). Monthly folds Apr..Nov + Dec @0.35%, current / LIMIT: +114/+118, -12/-10, +87/+89, +95/+107, +46/+48, -0/+3, +12/+14, -13/-11, Dec +23.7/+24.2%: the limit TP is ahead in every month at every cost, so a monthly walk-forward between the two picks LIMIT every month (same numbers as the LIMIT row).
- **Decision: (b) LIMIT TP WINS (pass 29 rule), not deployed (research-only pass).** At the realistic 0.35%: OOS +267% vs +210%, DD 43% = 43%, pkill 25% vs 28%, P2x 180d 73% vs 70%, Dec +24.2% vs +23.7%; it also wins at 0.24% and 0.45% and survives 5/10 bps trade-through fills and half the assumed saving. Like-for-like (1m market base) the gain is +37 pts instead of +57. (a) Scale stays x0.75: x0.85 is chrono-killed at 0.35% and 0.45%; x0.65 loses OOS return at 0.35% (+155% vs +210%) and loses Dec at 0.45% (+19.6% vs +22.7%) even though it beats x0.75 there on return/pkill. hf x0.5 / hf off cut DD and pkill a lot (pkill 9%/6% at 0.35%) but lose OOS return and Dec, so they fail the rule. Cost matters a lot: at 0.45% x0.75 is chrono-killed on d115 (Oct 24) and P2x 180d drops to 59%. Real cost is the biggest lever now.
- **Implementation plan (written, NOT deployed):** overhaul/pass35/LIMIT_TP_PLAN.md. In short: `live.tp_mode` ("market" default | "limit"); live_api.go `LimitClose` = POST /fapi/v1/order LIMIT GTX reduceOnly at Take, qty = entry fill qty (in the LiveAPI interface and the test fakeEx); live_desk.go Execute (~l.526) places it instead of TAKE_PROFIT_MARKET and falls back to TP_MARKET on -5022 or error; LivePos.TPOrder; the paper take (paper/broker.go stopExit + desk.go:405 mark check) needs >= 2 bps trade-through on tp_mode=limit desks, so the exchange limit fills first and liveReconcile books it as exchange_exit; liveExit with reason take_profit does not market-close while the TP limit is FILLED or working, with a 120 s timeout -> cancel + reduce-only market; mirror.go close loop defers mirror_close up to 120 s while the mark is at the target and the TP limit is working; CancelAlgos already clears regular orders on SL/hold exits; partial fills update lp.Qty. Tests in live_test.go; testnet for a day before live-c.
- **Next idea:** implement LIMIT_TP_PLAN.md on cursor/live-c-runner (testnet day first), then re-run the pass 34 cost audit at n >= 15 exits to see if the real RT is nearer 0.35% or 0.45%. If it is >= 0.45%, re-test x0.65 and hf x0.5 then, because at that cost they reduce kill odds a lot.
- **Implemented (not deployed), 07:16-07:26 ICT:** LIMIT_TP_PLAN.md built on the box (cloud agent out of credits), commit **e90b267** on cursor/live-c-runner (on b888e29), pushed, no force, no PR change. `live.tp_mode` "market" (default, behaviour unchanged) | "limit" (unknown values -> market). LimitClose = POST /fapi/v1/order LIMIT GTX reduceOnly at Take (SELL close rounds up to tick, BUY close rounds down), qty = entry fill qty; -5022 or any error -> TAKE_PROFIT_MARKET. Paper take needs 2 bps trade-through in limit mode (broker.TakeThrough in stopExit; desk.go live-mark check closes at Take). take_profit exit: FILLED limit -> no market order; NEW/PARTIALLY_FILLED -> waits (tp_pending_ms), liveReconcile cancels + reduce-only markets the rest after 120 s ("tp_limit_timeout"); partial fills update lp.Qty; no re-entry on the symbol while pending. All other exits (stop/hold/kill/halt/mirror) CancelOrder the TP limit first, then market + CancelAlgos. mirror_close deferred up to 120 s while the mark is within 0.3% of / past Take. Plan line numbers checked (LiveAPI 135-157, TPAlgo 108, TP placement 527, exit 540, liveExit 638, desk.go take check 406 not 405, CancelAlgos 820, mirror close loop 154-175). Tests: live_tplimit_test.go (15 tests, every step-8 case + request shape, rounding, trade-through on broker and desk). `go test ./...` green; CGO_ENABLED=0 linux/amd64 -trimpath -ldflags "-s -w" build OK (11530400 bytes, box /tmp/pass35bin, not copied to the server).
- **Testnet check (07:24 ICT, throwaway binary in a server /tmp dir with .env.testnet, own temp ban file, grokdesk-live untouched):** DOGEUSDT 134 qty (~6.5 USDT) market BUY filled 0.04853; GTX reduceOnly SELL limit 1% above accepted (NEW, in openOrders); GTX through the price rejected with -5022; CancelOrder -> CANCELED, gone from openOrders; reduce-only market close 0.04852; final flat, 0 open orders. Temp dir removed. grokdesk-live still active since 22:14:12 UTC, binary and live-c.json unchanged.
- **Left before deploy:** a testnet runner day with tp_mode=limit (maker fills at Take, 0.02% commission, no orphan orders, timeout path), then build/backup/swap binary, add `"tp_mode": "limit"` to live-c.json and restart grokdesk-live; watch the first 5 TP exits. Open positions at deploy keep their TP market algo (TPOrder 0).

- **Deployed (verified by parent 07:33 ICT):** grokdesk-live restarted 00:30:10 UTC (07:30 ICT), active, LIVE REAL MONEY on fapi.binance.com; archive/20261208-pass35-limittp present; live-c.json `"tp_mode": "limit"`. BBUSDT short had already hit its exchange stop at 00:16:26 UTC (07:16 ICT, net -1.82) before the restart, so no position was carried; equity 156.76 at cycle 174, 0 positions. Limit-TP live behaviour to be checked on the next take-profit.

## 2026-12-08 09:14-09:19 ICT: pass 36 (desk-improve-loop), maker (post-only) ENTRY for the w6 wick-fade (REAL MONEY desk)
- **Health:** grokdesk-live active, LIVE fapi, real equity 157.43 (09:18 ICT), BBUSDT short 4300 open (entry 0.0050291, uPnL +0.30), SL algo 3000002517682330 + limit TP 3590356695 (take 0.004219) both open on the exchange, no other orders, no other positions. The TP was placed by the pass 35 LimitClose path (GTX reduceOnly; a GTX order that would cross is rejected, so its presence in openOrders means it rests as maker). ops/health.json ok for all 12 paper desks (desk4/5/9/10 cycle age ~750 s = their 15m cadence). Nothing restarted.
- **Missed-signal check (last ~6h):** fast and desk10 opened nothing. desk6 opened BBUSDT short W60 at 01:10:01 UTC (wick 2.51 ATR vs threshold 2.50, entry 0.0051259); live-c opened the same BBUSDT W60 short at 01:14:01 UTC (wick 2.73 ATR, entry 0.0050291, 1.9% worse for a short). No cooldown in the code; the live roll saw no W60 signal at minute 01:09 (borderline threshold, different 1m bar build), so this is parity drift at the 2.5 ATR edge, not a code bug. No fix applied. Queued: log the roll's per-minute W60 wick value for symbols within 0.2 ATR of the threshold to confirm.
- **Idea:** post-only LIMIT entry for w6 (entry limit at the signal open, or 0.1%/0.2% better, fills only if a 1m bar trades 2 bps through within 1/3/5 min; unfilled = no trade; saving 0.11% or 0.06% per filled entry) on top of the live limit TP, x0.75. Script overhaul/pass36/p36.py, log p36.log.
- **BACKTEST, NOT live** (pass 33/35 harness, 153.60 cap, 45% dd kill + floor; OOS Jul-Nov, monthly folds Apr..Nov):
  | setup @0.35% RT | OOS ret / DD | trades/day | DEC 1-6 | P2x 90/180d | pkill | med 2x | w6 OOS R |
  |---|---|---|---|---|---|---|---|
  | **CURRENT limit-TP x0.75** | +267% / 43% | 7.17 | +24.2% | 57/73% | 25% | 60 d | +0.093 (p35) |
  | maker entry off 0 W1, save 0.11% | +201% / 44% | 7.00 | +25.0% | 52/70% | 28% | 63 d | +0.083 |
  | maker entry off 0 W3, save 0.11% | +113% / 45% (kill d115) | 5.29 | +25.0% | 51/68% | 30% | 63 d | +0.080 |
  | maker entry off 0.1% W3 / 0.2% W5 | +115% / +117%, kills d106/d105 | 4.5-4.7 | +22.5/+22.8% | 49/66%; 46/61% | 31%; 37% | 63 d | +0.075 / +0.067 |
  At 0.45% RT: current +113% (kill d115), pkill 34%, P2x180 64%; every maker variant is worse (OOS +84..+98%, pkill 39-50%, P2x180 48-59%).
- **Why it loses:** adverse selection. The fills that need the price to come back to the limit are the ones that keep running against the fade; the winners that drop straight away are missed or entered later. w6 R per trade falls even after the saved fee/slip.
- **Decision: NO CHANGE (fails the pass 29 rule at both costs).** Nothing applied, no restart.
- **Next idea:** a cost-aware hf filter (skip hf trades whose SL distance is < k x RT cost, since hf loses edge first with cost), or the W60 threshold-edge parity log above.

## 2026-12-08 11:11-11:16 ICT: pass 37 (desk-improve-loop), cost-aware hf filter (REAL MONEY desk)
- **Health:** grokdesk-live active since 00:30:10 UTC, LIVE fapi, real runner equity 172.37 (11:15 ICT), BBUSDT short 4300 open, no KILL/LIVE_STOPPED, no errors. ops/health.json ok for all 12 paper desks (desk4/5/9/10 ~700 s = 15m cadence), feed connected, cf push ok 11:11 ICT. Nothing restarted.
- **AGTUSDT limit-TP verdict (first live limit-TP, REAL MONEY):** opened 02:30:04 UTC (09:30 ICT) short 4386 @ 0.0310955 (6x), GTX reduce-only TP 2582661582 at 0.02793; closed 03:05:52 UTC (10:05 ICT) exit_avg 0.02793 = target exactly (0 slippage). Fees 0.0927 = taker 5 bps on entry notional 136.38 (0.0682) + maker 2 bps on exit notional 122.50 (0.0245): the TP filled as MAKER. Real net +13.79 (realized 13.88) vs shadow +13.48. vs the old TAKE_PROFIT_MARKET (taker + ~15 bps slip) this saved ~0.22 USDT.
- **Missed-signal check (~02:10-04:15 UTC):** fast opened AGTUSDT short 02:30:26 UTC (live-c got it 22 s earlier, better price 0.031095 vs 0.031293 paper incl. slip); desk6/7/8 still hold the 01:10 BBUSDT short (live has it since 01:14, known pass 36 parity drift); desk10 nothing. No missed signal, no bug. W60 wick parity log (pass 36 queue) NOT done: /home/box/ahh is checked out on cursor/at25-equity-toggle by another agent and a log-only change would need a live restart; still queued (use a git worktree of cursor/live-c-runner).
- **Idea:** skip hf trades whose SL distance < k x RT cost (k 3/5/8/12). Script overhaul/pass37/p37.py (pass 36 harness), log p37.log. hf n=315, SL quantiles min 1.5% / p25 4.6% / median 6.6% / max 8%.
- **BACKTEST, NOT live** (153.60 cap, 45% dd kill + floor, OOS Jul-Nov monthly folds):
  | setup | RT | IS ret | OOS ret / DD | trades/d | P2x 90/180d | pkill | med 2x | skipped hf: n, IS R / OOS R |
  |---|---|---|---|---|---|---|---|---|
  | CURRENT limit-TP x0.75 | 0.35% | +268% | +267% / 43% | 7.17 | 57/73% | 25% | 60 d | - |
  | k5 | 0.35% | +280% | +262% / 43% | 7.16 | 57/73% | 26% | 60 d | 2 |
  | k8 | 0.35% | +251% | +202% / 39% | 7.10 | 50/67% | 31% | 64 d | 17, +0.68 / +0.57 |
  | k12 | 0.35% | +207% | +227% / 37% | 6.90 | 58/79% | 18% | 65 d | 62, +0.47 / -0.01 |
  | CURRENT | 0.45% | +226% | +113% / 47% (kill d115) | 5.43 | 48/64% | 34% | 63 d | - |
  | k8 | 0.45% | +221% | +115% / 47% (kill d138) | 6.37 | 45/64% | 32% | 67 d | 40, +0.28 / +0.02 |
  | k12 | 0.45% | +154% | +169% / 37% | 6.76 | 50/78% | 16% | 72 d | 108, +0.23 / 0.00 |
- **Why no:** the premise is false. Tight-stop hf trades are NOT the cost losers: the skipped trades have POSITIVE R in-sample (+0.23..+0.68 after cost) and ~0 OOS. The k12 risk gain (lower DD/pkill) is sequencing luck, not edge: IS return drops 61-72 pts, OOS return falls at 0.35% (+227 vs +267), k picked post hoc. Fails the pass 29 rule. **NO CHANGE**, nothing applied, no restart.
- **Next idea:** W60 wick parity log (worktree, deploy with the next real change); or re-run gs33 on the Dec fold when it has 3+ weeks.
## 2026-12-08 13:11-13:30 ICT: pass 38 (desk-improve-loop), loss-streak circuit breaker (REAL MONEY desk)
- **Health:** grokdesk-live active, LIVE fapi, DRY_RUN=0, LIVE_GO present, KILL absent, not stopped. Real runner equity 172.16 (06:11 UTC = 13:11 ICT), BBUSDT short 4300 open (SL algo + GTX limit TP 3590356695 resting), orders_sent 12, no errors in the last 2h of journal (roll 0 signals each minute). ops/health.json ok for all 12 paper desks; push_mirror + mirror_watchdog running, pushes recovering on fresh connections each ~5 min (ssh timeouts, not stale). Nothing restarted.
- **Missed-signal check (04:15-06:11 UTC):** fast last open AGTUSDT 02:30 UTC (live had it), desk6 still holds the 01:10 BBUSDT short (live holds its own since 01:14), desk10 no open. No missed signal, live last trade 03:05 UTC (<6h). No bug.
- **Idea (new; pass 23 tried an equity-drawdown throttle, never a streak rule):** after N consecutive losing closes (closed before the new entry), scale new entries by m (0 = skip, 0.5 = half) for H hours after the N-th loss. N 3/4/5, m 0/0.5, H 4/12h. Script overhaul/pass38/p38.py (pass 37 harness), log p38.log.
- **BACKTEST, NOT live** (153.60 cap, 45% dd kill + floor, OOS Jul-Nov monthly folds), key rows:
  | setup | RT | OOS ret / DD | trades/d | P2x 90/180d | pkill | med 2x |
  |---|---|---|---|---|---|---|
  | CURRENT limit-TP x0.75 | 0.35% | +267% / 43% | 7.17 | 57/73% | 25% | 60 d |
  | N4 skip 4h | 0.35% | +262% / 40% | 7.22 | 58/74% | 25% | 60 d |
  | N5 half 4h | 0.35% | +288% / 42% | 7.18 | 59/76% | 23% | 59 d |
  | N3 half 4h | 0.35% | +194% / 43% | 7.22 | 53/72% | 25% | 66 d |
  | CURRENT | 0.45% | +113% / 47% (kill d115) | 5.43 | 48/64% | 34% | 63 d |
  | N4 skip 4h | 0.45% | +175% / 44% | 7.22 | 49/66% | 32% | 62 d |
  | N5 half 4h | 0.45% | +123% / 45% (kill d106) | 4.99 | 50/66% | 32% | 63 d |
  | any H12h | both | worse (OOS +46..+254%, several kills) | | | | |
- **Why no:** no neighbourhood wins at both costs. The best 0.45% row (N4 skip 4h) is flat at 0.35% (+262 vs +267), its 0.45% gain is mostly dodging the d115 kill path (bootstrap P2x/pkill move only 1-2 pts, within noise), N3 and N5 skip rows lose at 0.45%, and every 12h window is clearly worse. Losing streaks are not followed by worse trades here. Fails the pass 29 rule. **NO CHANGE**, nothing applied, no restart.
- **Next idea:** W60 wick parity log (worktree, deploy with the next real change); or re-run gs33 on the Dec fold when it has 3+ weeks.
## 2026-12-08 15:06-15:25 ICT: pass 39 (desk-improve-loop), max concurrent positions for live-c (REAL MONEY desk)
- **Health:** grokdesk-live active, LIVE fapi, DRY_RUN=0, LIVE_GO present, KILL absent. Real runner equity 170.64 (08:07 UTC = 15:07 ICT). 4 shorts open: BBUSDT 4300, EDENUSDT 363, STARUSDT 712, TAKEUSDT 411, each with an SL algo and a GTX limit TP. Used margin 86.34 / budget 130.56, orders_sent 27. Since go-live the journal has 0 skips except "position already open". ops/health.json ok for all 12 paper desks, push_mirror up. Nothing restarted.
- **Missed-signal check:** desk6/7/8 hold BB/EDEN/STAR, and live-c holds all 3 plus TAKE. fast has had no open since AGTUSDT at 02:30 UTC; desk10 has none. Nothing missed.
- **Idea (slots were tested in AT-22 on another harness, never on live-c):** max_positions 2/3/4/6 vs the live 10, prompted by 4 correlated alt shorts open at once. Script overhaul/pass39/p39.py (pass 37 harness, same maxpos in chrono and in the RUN bootstrap), log p39.log.
- **BACKTEST, NOT live** (153.60 cap, 45% dd kill + floor, OOS Jul-Nov):
  | maxpos | RT | IS ret | OOS ret / DD | trades/d | P2x 90/180d | pkill | med 2x |
  |---|---|---|---|---|---|---|---|
  | **10 (live)** | 0.35% | +268% | +267% / 43% | 7.17 | 57/73% | 25% | 60 d |
  | 6 | 0.35% | +243% | +249% / 44% | 7.07 | 58/74% | 24% | 60 d |
  | 4 | 0.35% | +236% | +203% / 45% | 6.75 | 54/70% | 28% | 61 d |
  | 3 | 0.35% | +237% | +132% / 46% (kill d115) | 4.65 | 60/80% | 18% | 63 d |
  | 2 | 0.35% | +188% | +63% / 47% (kill d108) | 3.54 | 43/74% | 18% | 82 d |
  | **10 (live)** | 0.45% | +226% | +113% / 47% (kill d115) | 5.43 | 48/64% | 34% | 63 d |
  | 3 | 0.45% | +202% | +112% / 46% (kill d106) | 4.22 | 51/71% | 26% | 66 d |
  | 4 / 6 | 0.45% | +199 / +203% | +98 / +104%, kills | 4.5-5.3 | 45/60, 48/63% | 38 / 34% | 62-64 d |
- **Why no:** only maxpos 3 improves the bootstrap (P2x 180d +7 pts, pkill -7 to -8 pts). It loses IS return at both costs, halves the 0.35% chronological OOS (+132% vs +267%) and still hits the kill. 4 and 6 are worse or flat everywhere. The bootstrap gain comes from resampled day order, not from a better real sequence. Fails the pass 29 rule. **NO CHANGE**, live max_positions stays 10, no restart.
- **Next idea:** W60 wick parity log (worktree, deploy with the next real change); or re-run gs33 on the Dec fold when it has 3+ weeks.
## 2026-12-08 16:45-17:10 ICT: pass 40 (Palm: "check previous real money desk trade, and see what can we optimize?"), real-trade audit + leg rebalance (REAL MONEY desk)
- **Sources:** server logs/trades.jsonl, live-orders.jsonl, journalctl (since 13:00 UTC Dec 7), live-state.json, box live-c/trade_levels.json, public www.binance.com/fapi/v1 1m klines for MFE/MAE (overhaul/pass40/audit.py, report.py). Read-only until the config edit below.
- **REAL MONEY trades since go-live (exchange round-trip net after fees; times ICT):**
  | trade | leg | open | hold | exit | net | MFE / MAE (R) |
  |---|---|---|---|---|---|---|
  | ZETA short | roll W60 | 12-07 21:25 | 1.2h | target (market algo) | +3.59 | 2.27 / 0.27 |
  | SNXX long | roll W60 | 12-07 22:27 | 0.8h | stop | -1.74 | 0.03 / 1.00 |
  | BLESS short | roll W60 | 12-08 02:09 | 0.3h | target | +3.49 | 2.26 / 0.78 |
  | BB short #1 | roll | 12-08 02:53 | 4.4h | stop | -1.82 | 1.10 / 1.14 (was +1R at 2.1h, then stopped) |
  | AGT short | 5m strict leg (lev 6) | 12-08 09:30 | 0.6h | target, limit TP filled at exact target | +13.79 | 2.50 / 0.87 |
  | BB short #2 | roll | 12-08 08:14 | 8.0h | time limit (480 min) | +2.68 | 1.83 / 0.23 |
  | EDEN short | roll W60 | 12-08 14:20 | 1.0h | stop | -1.96 | 0.27 / 1.06 |
  | STAR short | roll W60 | 12-08 14:31 | 3.4h | stop (09:55 UTC) | -2.00 | 0.40 / 0.93+ |
  | TAKE short | roll W15 | 12-08 14:26 | open | SL algo + limit TP resting | uPnL about -0.1 | 0.69 / 0.93 |
  8 closed: net +16.03 after fees (3 targets, 1 time-limit win, 4 stops); AGT alone is +13.79, the 7 roll trades together +2.24.
- **Findings (REAL MONEY):** (1) Cost is NOT the leak: fees about 0.02 per roll trade (1.5% of gross over all 8, 0.24 total), funding about 0.01, SL exits 10-12 bps worse than trigger, limit TP exits exact. (2) 7 of 9 trades are roll (W15/W60) at 1.125% risk = 21.6 USDT notional each (14% of equity, 1x, 8% SL clamp, 16% TP); the one 5m strict-leg trade (AGT, 4.5% risk) made 13.79 vs about +0.3/trade avg for roll. In the backtest the hf (5m) legs carry 3x the weight of w6 although hf R/trade OOS Jul-Nov is +0.055 vs w6 +0.093 (hf R by month Apr..Nov +.56 -.10 +.23 +.38 +.04 -.21 +.05 +.01; w6 +.25 -.04 +.20 +.02 +.15 +.13 +.11 +.03). (3) **Sizing parity gap:** live_desk.go planCore scales every paper entry by min(cap 153.6, equity)/paperEq, so live risk is sized on 153.6 and does NOT compound above the cap (EDEN/TAKE/STAR opened at 21.6 notional with equity 170); every backtest (gs33/sim_floor) compounds on full equity. Backtest: live sizing OOS +148% / DD 20% / P2x 90d 46% 180d 76% / pkill 18% / med 81d vs compounding +267% / 43% / 57%/73% / 25% / 60d at 0.35% RT. Not a clear win either way (faster vs safer, same frontier; 180d-pkill is higher under live sizing), so **left as is** (K grid in p43.log).
- **BACKTEST, NOT live** (p40-p45, 153.60 cap, 45% dd kill + floor, IS Apr-Jun, OOS Jul-Nov, 0.35% and 0.45% RT):
  - Exit variants on roll (w6): BE@1R OOS +141% vs +267%, trail 1.5R/1R +232%, tighter SL cap 6% +208% (6%/rr2.5 +232%, P2x180 78% vs 73% but IS +150% vs +268%), 5% worse. **All lose.** hf BE@1R(+1% lock) OOS +339% / P2x180 83% but IS -39 pts, needs stop-replace code (pass 27 same conclusion). No change.
  - Same-direction cluster limiter (skip entry if >=K same-side opens in W min): K=1..3, W 30..240: no setting beats current on IS+OOS+kill at both costs (e.g. K2/W60 OOS +333% but IS +163%). No change.
  - **Leg risk rebalance (w6 roll x a, hf legs x b), FULL-COMPOUND sizing (harness base):** a1.5/b0.75 IS +313% vs +268%, OOS +411% vs +267%, DD 42% vs 43%, P2x 90d 69% vs 57%, 180d 80% vs 73%, pkill 19% vs 25%, med 49d vs 60d; at 0.45% IS +257% vs +226%, OOS +159% vs +113% (both kill d115), 60/72/27/54d vs 48/64/34/63d. Whole neighbourhood a1.25-1.5 x b0.5-0.75 beats current on every bootstrap metric at both costs (e.g. a1.25/b0.75 65/82/17 vs 57/73/25). Folds a1.5/b0.75 (0.35%): Apr +137/+118, May -12/-10, Jun +97/+89, Jul +71/+107, Aug +84/+48, Sep +28/+3, Oct +21/+14, Nov -6/-11 (6 of 8 better); DEC fold (Dec 1-7) +20.3% vs +24.2% (hf winners).
  - **Same grid under the LIVE sizing mode (K=153.6):** a1.5/b0.75 IS +160% vs +146%, OOS +188% vs +148%, DD 16% vs 20%, P2x 90d 61% vs 46%, 180d 85% vs 76%, pkill 13% vs 18%, med 68d vs 81d; 0.45%: IS +145 vs +134, OOS +159 vs +122, P2x 51/77 vs 36/65, pkill 19% vs 26%, med 74d vs 86d. Dominates on every metric at both costs and both sizing modes.
  - Walk-forward (expanding Apr..M-1, pick best ret/DD or ret from a 15-point grid, chain Jul..Nov): picks w6 x1.75-2.0 nearly every month; chained +465% (ret/DD pick) / +571% (ret pick) vs current +220% at 0.35%; at 0.45% +226% / +291% vs +148%. Direction agrees; I took the moderate point, not the WF picks.
- **Applied (09:58 UTC = 16:58 ICT, REAL MONEY desk, Palm's standing order):** config only. roll.risk_pct 1.125 -> 1.6875 (x1.5); W5_strict_x2 4.5 -> 3.375, W5_wick_fade 2.25 -> 1.6875, mirror.size_mult.fast 0.75 -> 0.5625 (hf x0.75); desk10/cc and everything else unchanged. Backup archive/20261208-pass40-legmix (config, strategy, binary, state, shadow db). Repo: commit 2cdaea3 on cursor/live-c-runner (ops/live-c/live-c.json, also adds the tp_mode that was missing in the repo copy). Restart 09:58:14 UTC. Verified: active, LIVE on fapi.binance.com, DRY_RUN=0, LIVE_GO present, KILL absent; TAKEUSDT short 411 survived with SL algo 3000002519271741 and limit TP 1321333963 resting (exchange `leftovers` read-only), no orders sent at restart (orders_sent 0), equity 169.5 real. Roll leg re-backfills 1m history after any restart (about 5 min of partial scanning).
- **Rollback:** copy archive/20261208-pass40-legmix/live-c.json to /home/desk/grokdesk/live-c.json, systemctl restart grokdesk-live (open positions keep their exchange SL/TP).
- **Next:** watch the first roll entry (expect about 32 USDT notional at lev 2, margin about 10.5% of equity); revisit the sizing-parity question (K) when equity is near +50%; rerun the rebalance when Dec has 3+ weeks.
## 2026-12-08 17:12 ICT, pass 41: health only, research deferred
- live-c (REAL MONEY): active, LIVE fapi, DRY_RUN=0, KILL absent, equity 170.38 USDT (start 153.60), open NMRUSDT short 4.2 (roll W60, opened 10:00 UTC) and TAKEUSDT short 411, both with exchange SL. Last 2h journal: no rejects/errors. Closed today: BBUSDT +2.60 (max hold), STARUSDT -1.98 (stop hit).
- Paper: ops/health.json ok, all desks running and flat, so no missed mirror signal. push_mirror + watchdog alive, poller 200.
- live-c config changed 09:58 UTC by pass 40 (12 min before this pass), so per the loop rule no change and no new idea applied; next pass should judge pass 40 on its first roll fills.
## 2026-12-08 19:05-19:35 ICT, pass 42 (desk-improve-loop): w6 roll-leg filter by coin 24h move (REAL MONEY desk)
- **Health (19:06 ICT):** grokdesk-live active, LIVE, KILL/LIVE_STOPPED absent, config unchanged since pass 40 (09:58 UTC). Real equity 167.08 USDT (start 153.60). NMRUSDT W60 short (first roll fill after pass 40) stop hit 11:10 UTC net -2.67; TAKEUSDT short still open. No rejects/errors in 2h. All 12 paper desks up (ops/health.json ok), mirror alive. fast/desk10/desk6 opened nothing live-c missed.
- **Target:** the roll W60 shorts are losing on coins still trending (NMR, STAR, EDEN all hit their stops).
- **Idea (new; never tested on live-c):** gate w6 entries by tw = the coin's 24h move against the fade direction at entry. Script research/overhaul/pass46/p46.py + p46b.py (pass 45 harness, LIVE sizing K=153.6, current weights w6 x1.5 hf x0.75), logs p46.log, p46b.log. BACKTEST, not live.
- **Buckets (0.35% RT, R/trade IS/OOS):** tw<-0.1 +0.53/+0.36 (n5/16); 0-0.1 -0.13/-0.05 (n57/151); 0.1-0.25 +0.07/+0.03; 0.25-0.5 +0.42/+0.11; >0.5 -0.07/+0.23 (sign flips).
- **Portfolio (0.35%):** current OOS +188% dd 16%, P2x 90/180d 61/85%, pkill 13%, med 68d. Skip tw>0.5/0.3/0.2/0.1: OOS +155/+137/+134/+104%, all lower P2x. Skip tw<0: OOS +159%, pkill 21%. Skip 0<=tw<0.1: OOS +174%, P2x 57/83%. Skip 0<=tw<0.08: OOS +195% P2x 64/87% pkill 11%, but 0.10 and 0.12 both lose to current. At 0.45%, same pattern.
- **Decision: DROPPED, nothing changed, no restart.** Only one point (0.08) beats current, and narrowly, while its neighbours lose at both costs. It is not robust, and the bucket was picked after seeing the data. Fading strong 24h trends is where w6 makes its money, so no trend filter.
- **Next idea:** W60 wick parity log; re-run gs33 / pass 45 rebalance once Dec has 3+ weeks; judge pass 40 after ~10 roll fills, not one.
## 2026-12-08 19:22-20:00 ICT, pass 43: paper desks made to fill and size like the real-money live-c; all paper desks reset to 150 USDT
- **Ask (Palm 19:22-19:23 ICT):** "make those paper as close as real desk as much as possible", "the win rate doesnt make sense", "reset every desk", "start with 150, and only play available symbol on binance".
- **Gap measured (REAL MONEY vs paper, same trades, Dec 7 21:00 ICT go-live to Dec 8 19:20 ICT):**
  - live-c: 9 closed, 4 wins = 44% (roll legs 3/8 = 38%, 5m leg AGT 1/1), net +13.44 USDT. Paper roll desks in the SAME window: desk6/7/8 2 wins of 7 = 29% each; fast/w5: AGT only, 1/1.
  - Per matched trade the outcome and R were the same: BLESS +1.99R paper vs +2.01R real, BB -1.02 vs -1.05, EDEN -1.02 vs -1.02, BB#2 +1.7 vs +1.58 (time limit), NMR -1.02 vs -1.01, AGT target hit on both.
  - So paper did NOT win more often on the same signals. The high paper win rates were (1) all-time numbers that include Dec 4-7, before live-c existed (fast 58 trades 52%, desk7 24 trades 62%, w5 4 of 4 = 100%: tiny sample);
    (2) USDT returns blown up by sizing: paper risked 2.5-5% of a compounding 1,000+ (desk6 ~380 notional per roll trade, fast 891 and w5 1,259 on AGT) while live-c risked ~1.1% of a capped 153.6
    (21.6 notional, 1x); AGT made +88/+125 on paper vs +13.79 real; (3) different coin lists: desk6 ranks its own hot top-20 and missed live-c's ZETA (+3.59) and SNXX (-1.74); live-c entered TAKE 1 minute later at a 1.5% worse price.
  - Fills: paper was already stop-first and charged 4 bps + 8 bps slip on every fill. Real: taker 5 bps, limit TP maker 2 bps at the exact target (AGT 0.02793 = target), stop exits 0/1/11/30/86 bps past the trigger (mean 25),
    market entries mean 5.5 bps better than the signal mid (noisy: -89..+87). Fees ~0.02 USDT per roll trade. Funding ~0.01.
- **Changed (paper only, nothing on live-c):** "realism" block per desk (Go server/grokdesk/paper_real.go + paper/broker.go; pdesk engine.py): taker 5 / maker 2 bps, entry slip 0, stop slip 25 bps, other market exits 5 bps,
  TP limit fills exactly at the target only after a 2 bps trade-through, stop-first kept, lot step / tick / min notional from exchangeInfo (live skips = paper skips), live sizing (notional on min(equity, 150 cap), margin in 85% of cap, lev <= 10; hf20x 20).
  fast and desk10 have no cap because live-c mirrors their books as notional/equity shares (a cap would shrink the real copies). Universe file refreshed hourly (was daily) with exchange filters; filter = live-c's (TRADING, USDT, PERPETUAL + TRADIFI_PERPETUAL: 776 symbols, 522 + 254; live-c really traded SNXX, a TRADIFI perp).
  Excluded symbols paper had traded: BVOLUSDT and MNTUSDT (main, hf, fast; Gate-fallback trades during the Dec 5 ban), already blocked by the AT-20 guard.
- **New desk livec-twin** (paper, port 8102, 150 USDT): the server live-c.json as of Dec 8 (pass 40 weights, roll W15/W60, btc_trend_size, fast+desk10 mirror via livec-twin/mirror_local.py) with the realism model.
- **Reset 19:37 ICT:** every paper desk to a fresh 150 USDT ledger (0 trades, 0 positions, versions restart at v1); full archive in archive/reset-20261208-1937/. desk5 and desk9 each dropped 5 open paper positions.
  Pre-reset equity: main 1,083.84, hf 1,184.63, hf20x 1,000, fast 1,595.24, w5 1,402.57, desk4 831.85, desk5 989.46, desk6 1,126.66, desk7 1,183.60, desk8 1,199.68, desk9 967.69, desk10 1,013.14.
- **Verification:** Go and pdesk unit tests (fees by fill type, stop slip incl. gaps, stop-first, TP needs trade-through, cap/no compounding, lot/tick/min-notional, margin budget, rules parse); replay of live-c's 8 closed roll trades through the
  pdesk realism model on real Binance 1m bars from live's real entries: 8/8 same exit type and win/loss (3 wins, 5 losses), nets within 0.05-0.25 USDT except NMR (replayed at the pre-pass-40 risk); TP fee 0.0144 vs live 0.02 (those two used TAKE_PROFIT_MARKET before tp_mode limit).
- **Next:** compare livec-twin with live-c trade by trade for a few days (same entries expected; any miss is a bug); if equal, use the twin as the test bed for live-c changes.
