# Desk 3 redesign handoff (stopped 2026-12-03 22:55 ICT)

The work stopped because AHH Trader took over desk 3. I did not touch the desk process, its ledger or its config.
Status: harness built, in-sample exploration done, walk-forward NOT done, nothing ported to Go.

## Code and data
- Harness, committed locally (not pushed): /home/box/ahh/research/grokdesk-bt/ on branch cursor/paper-geo-backtest-d853, commit 54bc6b2051efca00bbcbb156718b4d947976b1c9
- Working copy, data and venv (numba): /workspace/ahh-bt/
  - Run with /workspace/ahh-bt/venv/bin/python
  - data/symbols.json: all 935 USDT-M symbols listed on data.binance.vision, delisted ones included
  - data/1h/: monthly 1h klines for all symbols, 2026-04 to 2026-11
  - data/universe_1h.json: point-in-time top-10 universe for every hour
    - Built only from trailing 24h data, so it is survivor-aware.
    - Score = 0.5·range24 + 0.3·|chg24| + 3·log10(qv24/1e6), with qv24 at least 10M (same as the desk pre-score, without OI).
    - 500 distinct symbols over 5,856 hours.
  - data/5m/ and data/funding/: 1,315 symbol-months the universe needs
  - data/metrics/: 5m OI, 7,217 symbol-days
  - data/panel/*.npz: built 5m panels
  - data/feats.pkl: 15m features (1.3 GB)
- Pipeline: list_symbols → dl.py (1h) → universe.py → dl5.py → dlm.py → build_panel.py → feats.py → explore.py <family>

## Engine assumptions (engine.py)
- Signals form on a closed 15m bar, and only for symbols in that hour's universe.
- Entry is at the open of the 5m bar 5 minutes later (Grok latency).
- Exits are simulated on 5m bars:
  - The stop is checked before the target (gap opens fill at the open).
  - The trailing stop ratchets from the bar high (low for shorts) after the checks.
  - Max-hold exit.
- Costs: fee 4 bps per side plus slippage 8 bps per side. Real funding from fundingRate files.
- Portfolio:
  - Sizing is risk % of equity divided by the SL %, capped at 20x leverage and 50% margin per trade.
  - At most 4 positions, one per symbol.
  - Daily-loss halt at 20% (UTC day). Drawdown kill at 40%, measured on realized equity only.
- Exits are expressed in ATR(15m) multiples: SL = ksl·ATR clamped to [0.5%, 8%], TP = rr·SL (0 means none), trailing activates at ta·SL with distance td·SL, hold in 5m bars.

## Results so far: FULL PERIOD Apr–Nov 2026, IN-SAMPLE, 2% risk per trade, best of the grid. Optimistic and not validated.
| family | best ret | maxDD | trades | win | note |
|---|---|---|---|---|---|
| wick mean reversion, long only (lower wick ≥1.5 ATR, vol ≥2× avg, RSI ≤40, close in upper half); ksl 3, no TP, trail 1R/0.7R, hold 4h | +73.9% | 9.2% | 168 | 58% | best risk-adjusted; neighbouring params also +40–60% with DD 9–13% (somewhat robust) |
| wick mean reversion, both sides (w 2.5, v 4); ksl 3, rr 4, hold 24h | +59% | 19% | 106 | 34% | few trades |
| breakout (16 or 48 bars, vol ≥4×, trend filter optional, both sides); ksl 3, rr 2, hold 24h | +193% | 40.9% | 698 | 38.5% | edge is about +0.04R per trade; DD is at the kill level, so it is fragile |
| funding squeeze (N 48, funding ≥0.03%, vol ≥3×) | +17.6% | 40.6% | 381 | 34% | weak |
| pump fade (24h change ≥80%, short on the cross below EMA20) | +11% | 36% | 196 | 36% | weak |
| trend pullback | not finished (killed during wrap-up) | | | | |
Full top-12 lists are in research/grokdesk-bt/exp_*.log; raw rows are in /workspace/ahh-bt/res_explore_*.pkl.

## Next steps
1. Walk-forward:
   - Train 3 months, test 1 month, rolling: Apr–Jun→Jul ... Aug–Oct→Nov.
   - Pick parameters on train by Calmar with at least 30 trades.
   - Report per-window OOS return, DD, trades and win rate.
   - Start with wickmr-long, breakout and a wickmr+breakout combo.
2. Robustness checks: entry latency of 10–15 minutes, double slippage, and the drawdown kill on unrealized equity.
3. If wickmr-long survives OOS:
   - Port it to Go as mechanical candidates in the request/brief (entry, SL = 3·ATR15, trail 1R/0.7R, 4h max hold).
   - Grok approves or vetoes on its 15-minute run.
   - Desk cycle to 5 minutes or less.
4. Fresh ledger and restart only if whoever now owns desk 3 agrees.
