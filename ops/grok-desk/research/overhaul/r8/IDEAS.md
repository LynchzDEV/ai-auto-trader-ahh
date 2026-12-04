# r8: strategy ideas, sources, and backtests (2026-12-04, Palm 17:12: "search, do every technique, boot ~5 desks")
PAPER ONLY. Everything below is a BACKTEST unless it says "live".

## Method
- Data: Binance USDT-M 15m panel Apr 1 to Nov 30 2026 (684 symbols, /workspace/overhaul/r3/p15.npz), real funding settlements, Binance metrics (OI, long/short ratio).
- Universe: "hot" score (same plain score as the desk scanner), re-ranked at every 15m close, top-K (K = 10/20/30), tradfi/stable excluded. Liquid top-K for some tests.
- Signal at the 15m close, fill at the next bar's open, stop/target checked on highs/lows (stop first), max hold. Costs 0.24% round trip (4 bps fee + 8 bps slippage per side) plus real funding.
- Select on Apr-Jun (IS), confirm on Jul-Nov (OOS). Each family ran a small grid (8-64 configs). The pick is the best IS score (R x sqrt(n)), and its OOS is reported as is. "grid OOS>0" is the share of all configs with positive OOS R.
- R = net return / stop distance. Portfolio and risk scaling: equity sim with max 6 positions, notional = min(equity x risk / stop, 5x equity), 20% daily halt, 60% kill, rolling starts every 3 days (r4.py).
- Code: lib8.py (engine), strat8.py (round 1, 19 families), r2.py (round 2), r3f.py (funding settlement), r4.py (portfolio/risk), val1m.py + val_agg2.py (1m/1s entry-latency checks), parity.py (live code vs backtest).

## Results (backtest; IS = Apr-Jun, OOS = Jul-Nov; trades/day; avg R per trade after costs)
| # | Idea | Source | Pick | IS | OOS | Verdict |
|---|------|--------|------|----|-----|---------|
| 0 | Wick fade (main desk leg A, control) | desk research r1-r7 | hot10, wick 2.5 ATR, vol 4x | 0.7/d +0.27R | 0.9/d +0.11R | still works (control) |
| 1 | Pump fade: short top gainers (24h >= +15%) after RSI >= 75 and a bearish close | squeeze-labs.com/research/shorting-the-pump; edgeornot.com/research/do-crypto-pumps-always-dump; FMZ blog.mathquant.com 2026/03/13; github.com/juitindev/pump-fade | hot10, stop 3 ATR, 3R, 12h | 10.5/d 0.00R | 9.1/d +0.03R | break-even, frequent; fails at 2x cost. DEPLOYED as desk5 (experiment) |
| 2 | Capitulation/dump bounce long (4h <= -12% on volume) | Keel "hourly washouts" usekeel.io/strategies/mean-reversion-hyperliquid | hot10 | 1.8/d +0.10R | 2.0/d -0.09R | dead |
| 3 | Bollinger/RSI mean reversion with regime filter, exit at mid-band | usekeel.io/strategies/backtested/mean-reversion | hot30, BB 2.5 | 0.7/d -0.16% | 1.1/d -0.20% | dead |
| 4 | 24h-VWAP reversion | X posts on VWAP deviation (e.g. x.com/walbicom/status/2016074052364832930) | hot10, 6 ATR | 1.2/d +0.01R | 1.5/d -0.16R | dead |
| 5 | Donchian breakout + volume, ATR trail | jesse-ai/example-strategies (Donchian); x.com/HYPERBEASTAI/status/2079063116604911990 | hot10, 20 bars | 10.9/d +0.08R | 10.8/d -0.09R | dead (grid 0% OOS>0) |
| 6 | Supertrend flip (15m) | x.com/kryll_io/status/2103492194380460049; RoboNet/Minara posts | hot10, ST(40,3) short | 11.7/d +0.05R | 12.3/d -0.04R | dead |
| 7 | Opening-range breakout (00/08/13 UTC) | curupira.dev/blog/31-strategies-tested-4-survived (session filters) | hot10, 08 UTC | 7.6/d +0.08R | 7.8/d -0.06R | dead (grid 0%) |
| 8 | Dual Thrust daily volatility breakout | jesse-ai/example-strategies (DUAL_THRUST) | hot10, k 0.7 | 8.2/d +0.07R | 7.9/d -0.02R | dead |
| 9 | BB-inside-Keltner squeeze breakout | classic TTM squeeze; earlier exp_squeeze | hot10 | 5.2/d -0.07R | 4.9/d -0.12R | dead |
| 10 | Cascade/velocity fade: 30-min move >= 5 ATR on >= 4x volume, fade | curupira.dev cascade-fade scalper (SOL/ETH); medium.com/coinmonks liquidation-cascade alpha | hot10, stop 3 ATR, 2R, 4h | 1.5/d +0.05R | 1.6/d +0.04R | weak but positive in both halves. DEPLOYED as desk4 |
| 11 | Funding extreme fade / follow | edgeornot.com/research/does-extreme-funding-predict-reversals; stratmill SOL funding extreme | follow, 0.15% | 18.6/d +0.05R | 12.9/d +0.01R | ~0 (as the sources found) |
| 12 | BTC cascade -> long hardest-hit alts | medium.com/coinmonks/chasing-liquidation-cascade-alpha-... | BTC 4h <= -1.5% | 1.7/d -0.71% | 1.5/d -0.08R | dead |
| 13 | New-listing short (first 7-21 days) | X/Grok thread on listing market makers x.com/grok/status/2045307762238771311 | hot10, 7 days | 0.6/d +0.18R | 0.5/d -0.14R | dead |
| 14 | Multi-timeframe trend pullback (EMA200>EMA800, RSI dip) | albustudio.com/blog/backtest-16-trading-strategies-crypto-perpetuals ("pullback in trend" survived) | hot10 | 8.8/d +0.09R | 8.3/d -0.02R | dead |
| 15 | Cross-sectional 1h reversal (fade biggest mover) | arxiv.org/abs/2608.21888 (15m reversal); Wen et al. SSRN 4080253 | hot30 | 41/d -0.03R | 39/d -0.04R | dead (edge < costs, as the paper says) |
| 16 | Consecutive-candle exhaustion fade | NFI/freqtrade style exhaustion entries (github.com/iterativv/NostalgiaForInfinity) | hot10, 3 bars 5 ATR | 2.1/d 0.00R | 2.2/d -0.05R | dead |
| 17 | OI divergence (price up + OI down etc.) | tickfloor.com/research/claims/funding-rate-open-interest; datamaxiplus borrow-squeeze | follow | 20/d -0.01R | 17.5/d 0.00R | ~0 |
| 18 | Retail long/short-ratio extreme fade | x.com/CryptoCaneCorso BTC daily posts (L/S ratio) | ratio 2.5 | 3.8/d +0.05R | 3.4/d -0.07R | dead |
| 19 | Volume-climax reversal bar | Keel/Stratmill climax ideas | hot30, 8x vol, 4 ATR | 1.6/d +0.25R | 1.7/d -0.01R | dead (91% of grid OOS>0 but tiny) |
| 20 | Wick fade, looser, short-only, top20 | variant of #0 | wick 1.8, vol 5x | 2.0/d +0.18R | 2.3/d +0.04R | weak; overlaps main/hf |
| 21 | Pump fade + upper wick | variant of #1 | | 0.8/d +0.15R | 0.6/d -0.10R | dead |
| 22 | **Post-funding-settlement dip** (short right after a settlement with funding <= -0.3%..-1%) | squeeze-labs.com/research/shorting-the-pump ("price dips by about the rate right after a settlement") | hot30, 30 min hold | 13.9/d +0.10R | 12.7/d +0.05R; portfolio OOS +166% at 1% risk | **looked like the best idea, but it is a latency artifact**, see below. NOT deployed |
| 23 | Funding harvest (hold the receiving side across settlement) | funding-carry posts (x.com/tryqkt/status/2121262647001940419) | | 13.6/d +0.01R | 12.6/d -0.04R | dead |
| 24 | Time-series momentum 20d, binance delisting shorts, quarter-hour opening effect | albustudio (TSMOM held up, ~+10%/yr); x.com/stacyonchain/status/2128509488990740723; arxiv.org/abs/2607.09426 | | not tested | | too slow for the +100% goal / no event data / needs trade-level data |

### #22 latency check (why it is not deployed)
The 15m-bar backtest entered at the settlement bar's open. 1m and tick checks on Oct-Nov events (data.binance.vision aggTrades, val1m.py, val_agg2.py):
- 1m klines, 398 events (funding <= -0.3%): entry at the settlement minute's open +0.38%/trade net; ~30 s late +0.11%; 60 s late -0.18%.
- Trade ticks, 33 events (funding <= -0.5%): entry at the first trade after settlement -0.56% (n small); 1 s late -1.44%; 5 s late -1.30%; 10 s late -1.18%.
- The whole "dip" happens in the first second after settlement. A desk that acts a few seconds after the 15m close cannot capture it. Lesson: any 15m-bar signal that fires exactly on a funding timestamp must be checked on tick data.

### Risk scaling (backtest, r4.log; rolling starts Apr-Sep, run to end of Nov)
- Cascade fade (desk4): 3% risk: IS +11.6%, OOS +12.7%, DD ~35-38%, reached +100% in 12 of 61 rolling starts (median 108 days), ruin 0%. 5%: DD 52-57%.
- Pump fade (desk5): 1%: IS -10%, OOS +24%, DD 30-45%. 2%: IS killed at day 68, OOS +20%, rolling ruin 21-23%. High variance; it is a coin flip whether it doubles or dies.
- Main-desk wick control at 3%: reached +100% in 46 of 61 starts (median 109 days), DD 46%.
- Honest summary: none of the 24 new ideas beats the existing wick fade. The two deployed desks are live experiments chosen for being positive in both halves (desk4) or frequent and roughly break-even (desk5).

## Live parity
parity.py ran the live pdesk strategy code on the same historical bars: cascade fade reproduced 148/150 backtest signals (1 extra on 2,990 random bars); pump fade 148/150 (13 extra, all on bars where the backtest was already in a trade on that coin).
