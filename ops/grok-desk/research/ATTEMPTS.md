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
