# AT-22 (2026-12-05 ICT, paper only, research only): main / hf / fast review
No config, ledger, code or process of main, hf or fast was changed or restarted by this job. (Their processes restarted at 08:22–08:26 ICT from the AT-20 universe-guard job; desk.json files are untouched since Dec 4.)
Everything labelled BACKTEST is not live. Scripts: this folder (`h22.py` harness, `sweep_*.py`, `fast*.py`, `attrib.py`, `summ.py`). Data and engine: AT-10 398-coin 1m Binance klines Apr–Nov 2026, AT-15 trade-list and day-block bootstrap simulator, AT-1 chronological `port2`. IS = Apr 2–Jun 30, OOS = Jul–Nov. Costs 0.24% round trip + real funding. main/hf are a 1m reconstruction of the Go desk (A15 top10 + B long-wick top20 + A1h top18, 6 slots, margin cap 15%×20); its baseline reproduces AT-15 (main median 2× ≈180 d; hf ≈91 d with a 12–14% kill rate at the 60% kill).
"2× med" = median days to 1,000→2,000 in a 6,000-path day-block bootstrap of the Jul–Nov days (H=300 d); "pblow" = P(drawdown reaches the desk's kill first): main 40%, hf 60%. "OOS ret / DD / n" is one chronological Jul–Nov path.

## 1. What happened to main/hf since 02:00 ICT (live, Binance-verified)
Equity now (09:02 ICT): main 1,055 (+5.5%), hf 1,096 (+9.6%), fast 1,139 (+13.9%). main was 1,062 at 02:10, ~1,008 at 06:35 and 08:15, then back up after the AGT trail. hf was 1,124 at 02:05, 998 at 08:00, 1,102 at 08:50. So the "drop" at 08:00 was mostly unrealised and has since been recovered: main is −0.3% and hf −2.0% since 02:05.

Closed trades since 02:00 ICT (main 9, hf 8; times ICT; every entry was opened inside the Binance ban window 01:16–07:36 ICT, so all were fed by Gate candles/tickers; none opened after the ban ended):
| leg | main closed (n, wins, net USDT) | hf closed (n, wins, net) | open now (uPnL main / hf) |
|---|---|---|---|
| A_wick_fade 15m | 3, 0, −48.02 | 3, 0, −98.31 | none |
| A_wick_fade_1h | 3, 1, +25.81 (BVOL +40.02, BTW −10.94, MNT −3.27) | 3, 1, +49.71 | none |
| B_long_wick | 3, 2, +27.98 (AGT +38.33, HANA +5.92, ZRO −16.26) | 2, 1, +48.22 (HANA not traded on hf) | FARTCOIN, MARSCOIN (−6.69 / −15.05) |
| total | 9, 3, +5.77 | 8, 2, −0.38 | −6.69 / −15.05 |
Entries: BTW short 02:00 (1h leg), HANA long 05:00, **BEAT, LAB, ZRO longs 06:00**, AGT long 06:00, XPL long 06:15, FARTCOIN and MARSCOIN longs 06:15, BVOL short 07:00 and MNT long 07:00 (both Gate-only symbols, now blocked by AT-20; BVOL +40.0 main / +80.0 hf is a phantom win, MNT −3.3 / −7.2 was marked out by the guard).
* **The 06:09 loss (BEAT, LAB, ZRO, −48.8 main / −101.3 hf) was a real market flush, not Gate data.** I pulled 5m candles for the same minutes from Binance and Gate: both show the same 23:05Z (06:05 ICT) bar falling LAB 0.0190→0.0162 (−15%), BEAT 0.0390→0.0333 (−15%), ZRO 0.679→0.625 (−8%), then bouncing within 10 minutes. The desks' 8% stops filled correctly; the three then recovered, which is the known cost of a wick fade stopped in a cascade. Gate vs Binance candles differ only by price rounding (about 0.1–0.5% on the small coins).
* **Post-ban longs did not cause the drop.** The "4 shared longs" were opened at 06:00–07:00 ICT (1.5–0.5 h before the ban ended, not after). AGT +38.3 / +82.0 (trailing stop at 08:24), MNT −3.3 / −7.2 (guard markout), FARTCOIN and MARSCOIN −3 / −7 each, open. Net of the four: +28 main / +60 hf.
* **Verdict: normal variance plus one market-wide flush.** The A_wick_fade 15m leg lost three full stops in the same 5 minutes because three signals fired in the same bar on a cascade. At A15's 35% backtest win rate P(0 of 3) = 27%. Gate-fallback entries did not lose more than Binance would have shown: price series agree. The Gate period's real effect was BVOL/MNT (non-Binance), now fixed.
* Backtest check for a cluster filter ("skip bars with ≥3/≥4/≥5 simultaneous signals"): IS R +1.6 on n=4 vs OOS −0.075 on n=50 (opposite signs); portfolio OOS main +77/+71/+75% vs +74%, IS +69/+69/+79% vs +79%. No gain in both halves, so not proposed.
* No leg, setting or filter is proven to have caused it, so nothing was applied.

## 2. fast: live per-leg attribution (ledger paper-fast.db, since the 17:15 ICT Dec 4 start; excludes the BVOL Gate-artifact trade, −62.38, trade 3068)
| leg | closed n | wins | win rate | net USDT | open | open uPnL |
|---|---|---|---|---|---|---|
| T5_trend | 36 | 17 | 47.2% | **+171.15** | 9 | +34.58 |
| T15_trend | 2 | 0 | 0% | −27.43 | 1 | +4.06 |
| W5_wick_fade | 0 | – | – | 0 | 0 | 0 |
| total (ex BVOL) | 38 | 17 | 44.7% | **+143.72** (+182.4 with open positions) | 10 | +38.64 |
(With BVOL: closed 39, net +81.34, matches the account's realized.) W5 never traded: it logged only 2 signals in 22 h and both were skipped because the 5m slots (shared with T5, holding up to 72 h) were full.
**Decision: trend legs are net positive live, so fast stays unchanged (also Palm's instruction).** Caveats the numbers carry: 38 trades, t-stat 0.81; shorts +196.1 (23 trades, 12 wins) vs longs −52.4 (15 trades, 5 wins), i.e. it is a falling-market result; without its top-5 winners it would be −65; 27 pre-ban trades +172.6 vs 11 trades opened during the ban −28.9. The same trend legs are negative in the Jul–Nov backtest (T5 −0.054R, T15 −0.034R per trade, below), and a +0.17R live average on 38 trades is within about one standard error of that.

## 3. main / hf research (BACKTEST, not live)
Baseline main: OOS +74% DD 30% n 491, 2× median 182 d, pblow 12.7%; IS +79% DD 10%. Baseline hf (3%): OOS +156% DD 52%, median 91 d, pblow 13.7%; IS +198% DD 19%.
Per-trade R (unweighted, after costs): all legs IS +0.153, OOS +0.102. By leg OOS: A15 +0.226 (n95), B +0.043 (n263), A1h +0.124 (n181).

### Ranked recommendations (same for main and hf; hf = same trades at 2×)
**1. A_wick_fade_1h top_n 18 → 10 (settings only: desk.json legs[A_wick_fade_1h].top_n). Wins both halves.**
* Per-trade R by top-N (IS | OOS | Jul–Sep | Oct–Nov): top18 −0.023 | +0.124 | +0.165 | +0.060; **top10 +0.157 | +0.255 | +0.322 | +0.154**; top8 +0.183 | +0.331 | +0.366 | +0.278; top5 +0.211 | +0.287; top14 +0.062 | +0.183. Smaller is better in every window.
* Walk-forward (monthly re-pick from earlier data only, embargoed): chose top5–top8 each month; chained R +0.233 (n 76) vs fixed top18 +0.124 (n 181).
* Portfolio (A1h top10, nothing else changed): main OOS +82% DD 26% n 434, median 166 d, pblow 6.5% (IS +103% DD 7%); hf OOS +185% DD 46%, 83 d, 8.1% (IS +283% DD 14%).
* Cost: 20% fewer trades; the live rank is slightly stricter than the 398-coin backtest rank, so the live trade count may drop a bit more.
**2. BTC-7-day sizing on shorts (desk9's rule: ×1.5 when BTC 7-day return > 0, else ×0.5), needs Go code (the Go desks have no risk multiplier like pdesk `btc_trend_size`). Direction holds in both halves, size of effect is fragile.**
* With #1 (C3): main OOS +131% DD 28%, median 122 d, pblow 2.5% (IS +105% DD 7%); hf OOS +349% DD 49%, median 62 d (vs 91), pblow 3.1% (vs 13.7%) (IS +288% vs +198%, DD 15% vs 19%).
* Evidence: per-trade R with BTC 7d>0 vs ≤0, all 810 trades: IS +0.195 vs +0.109, OOS +0.228 vs −0.006. For shorts the difference is +0.43R, 95% bootstrap CI [+0.06, +0.80] (up group R +0.456 n156, down +0.024 n186); for longs +0.02R (CI −0.16..+0.20, nothing); in A15+A1h legs +0.30R (CI −0.03..+0.63); B only +0.07. By month BTC-up beats BTC-down in Apr, Jul, Sep, Oct, Nov; loses in May and Aug.
* Weakness: IS alone is not significant (diff +0.086, CI −0.22..+0.39) and the OOS gain is concentrated (92 short trades with BTC up: R +0.60). Threshold sensitivity is high: main OOS with threshold −5% falls to +20% (kill hit), −3% +227%, −2% +260%, 0% +159%, +2% +134%, +3% +93%, +5% +44%. Softer weights are safer: ×1.25/×0.75 on all trades with #1 gives main OOS +116% DD 27%, median 132 d, IS +105%; ×1.5/×0.5 on shorts only is the better-supported form.
**3. B_long_wick top_n 20 → 10 (settings only). OOS-only on a static test, supported by walk-forward.** Per-trade R top20 IS +0.135 | OOS +0.043 vs top10 +0.142 | +0.135 vs top5 +0.066 | +0.322 (IS tie, OOS big). Monthly walk-forward picked top14 (Jul) then top5: chained R +0.224 (n 93) vs fixed top20 +0.043 (n 263). Portfolio: main with #1+#3 (C2) OOS +94% DD 20% n 305, median 149 d, pblow 2.2% but IS +75% vs +79% (not an IS gain; it is the AT-1 flag again); hf C2 OOS +230% DD 37%, median 75 d, IS +191% vs +198%. Combined with #2 (C4): main OOS +145% DD 21%, median 113 d, pblow 0.5%; hf OOS +420% DD 39%, median 58 d, pblow 0.9%, IS +194% (flat). Apply only after #1/#2 prove out live.
**4. Sizing: AT-15's throttle + anti-martingale ×2 (research proposal, needs code).** On top of #1+#2, risk ×1.33 (main 2.0%) with −25%→×0.5 throttle and AM ×2: main median 84 d, pblow 2.6%, IS median 52 d (vs 182 d / 12.7% / 99 d baseline); the chronological column in `sweep_combo.log` does not model AM, so use the bootstrap columns. hf: keep 3% only if #1 and #2 are in (pblow 3%); without them hf's 3% has a 13.7% kill rate, as AT-15 said. Throttle alone (−15%→×0.5) cuts main DD 30%→23% (IS never reached it) but hurts hf OOS (+95% vs +156%): not recommended alone.
**5. Do not change (tested, worse or flat in at least one half):** every exit variant, A15/A1h reward 2/3/6, stops 2/4 ATR, hold 8/12 h, trailing on A15, B trail 0.75/0.5, 1/0.5, 1.5/1, 2/1 or none (all lower OOS R: e.g. B 1/0.5 +0.084, none +0.094, current +0.102); slots 4/8/10/12 (4: OOS +54%, others ≈ flat or worse); A15 top5/top15/top20 (top10 is the IS and OOS peak: top20 IS R +0.083); dropping any leg (drop B OOS +40%, drop A15 +57%, drop A1h +53%); A15 wick≥3 ATR (OOS +89% but IS +73% < +79%); stretch sizing from AT-12 (OOS +99% but Oct–Nov 0%, IS +70%); BTC 24h filters; cluster filter; AT-18 ML scorers (no model helped main/hf, per AT-18).
**Flag, wins only in-sample or only OOS:** A1h long-only (IS R +0.208, OOS +0.072); B trail 0.75/0.5 (IS +98%, OOS +50%); A15 rr6 (IS +86%, OOS +59%); B top10/top5, A15 wick≥3, stretch sizing, BTC24h-aligned filters, A15 short-only (OOS only).
Untestable: B "wick ≥1.25 ATR" (the event table starts at 1.5 ATR).
Raw tables: `sweep_main_main.log`, `sweep_main_hf.log`, `sweep_reg.log`, `sweep_combo.log`, `fast2.log`.

## 4. fast research (BACKTEST, not live; risk 2%, 10 slots, margin cap 15%×10, 60% kill, 30% daily halt)
Current fast (W5+T5+T15): OOS −37% (killed on day 16), IS −47% (day 11); P(2× within 180 d) 4% OOS, P(kill) 96%. All legs and variants of the trend legs are negative OOS:
* T5 per-trade R: IS −0.017 | OOS −0.054; top5 +0.021 | −0.031; top10 +0.003 | −0.042; reward 1R −0.042, 1.5R −0.043, 3R −0.074; hold 6 h −0.068, 24 h −0.055; tighter stops −0.064, wider −0.060. T15: −0.032 | −0.034; every exit −0.02 to −0.09 OOS. These reproduce AT-10.
* Sides/regime on the current mix: shorts only OOS −2% (R −0.015) but IS −41%; longs only −24%; trend-with-BTC24h −47%; trend-against −15%; BTC7d sizing −26%; none positive in both halves. Risk 0.25–1% just loses more slowly (OOS −44% to −53%). 5 or 20 slots no help.
* W5 as configured is flat: OOS +0.000R (−15% DD 59%), IS +0.093R (+43%).
**Only idea that survives: W5-strict as the only leg (remove T5_trend and T15_trend; W5_wick_fade wick_atr 2.5→3, vol_ratio 4→10, sl_atr 3→4, risk 2%→3%).** Picked from a 117-cell W5 grid on IS alone; the IS-top cells all stay positive OOS (+0.05 to +0.23R, median OOS over the grid +0.047R). Chosen cell (wick≥3 ATR, vol≥10×, top20, 2R, 4 ATR stop, 8 h): IS +0.257R (n 77), OOS +0.178R (n 177, 1.2/day), monthly R positive in 6 of 8 months (May −0.08, Aug −0.03). Portfolio at 3%: OOS +128% DD 28%, P(2× in 180 d) 78%, P(kill) 0%; IS +69% DD 18%, 83%, 0%. At 2%: OOS +78% DD 19%, P2× 53%. top10 variant: OOS +0.247R (n 82), 3%: OOS +72% DD 28%, P2× 51%.
Warnings: small samples (122 trades in 8 months for top10), one grid, and live W5 fired only twice in 22 h with the looser setting, so the live rate must be checked before trusting it. The desk would mostly sit idle. It beats nothing until it has weeks of paper fills.

## 5. Health check (09:02 ICT)
ops/health.json ok=True, problems []; main/hf/fast process+supervisor up, last cycle 141 s; ban file inactive (until 07:36 ICT); pdesk/binance_universe.json refreshed 0.7 h ago (AT-20 guard active; main log shows the MNT markout). Equity: main 1,055.33 (2 open), hf 1,095.66 (2 open), fast 1,139.30 (10 open).
