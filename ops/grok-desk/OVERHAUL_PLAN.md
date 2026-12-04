# Grok desk overhaul plan (paper only), 2026-12-04

Author: AHH Trader. This pass did not change the running desk. All numbers come from backtests on Binance USDT-M data for 2026-04-01 to 2026-11-30 UTC. **They are backtest results, not live results.**
Evidence: `research/overhaul/` (scripts and logs). Scratch data is in `/workspace/overhaul` and can be rebuilt.

## 1. What limits the current desk (with code paths)
| limit | where | effect |
|---|---|---|
| Polling clock, not events | `server/grokdesk/desk.go` `Run()`: a cycle every `cycle_minutes` (5) plus 5 s polling. `rules.go` `runRules()` runs only inside that cycle | A signal is acted on 8 s to 5 min after the bar closes. Stops and targets are checked only on closed **5m** candles (`desk.go` `managePosition()` → `B.Intrabar`), so exits are 5 min coarse. |
| Box pauses kill bars | `rules.go` stale guard (330 s) + VM pauses | Since go-live (16:15Z Dec 3 to 03:45Z Dec 4), **10 of 47 bars (21%)** were skipped as stale (`logs/desk.log`). This is the biggest operational leak. |
| File bridge built for a slow LLM | `request.go` `buildRequest()`/`writeRequest()` → `requests/latest.json`; `decide.go` `pollDecisions()` reads `decisions/latest.json` with a TTL | It was designed around one LLM call every 5–15 min because of cost. Every trade waits for a routine, and the backtest showed 10–15 min late entries turn the edge negative. |
| Narrow, REST-scraped universe | `scanner.go` `scan()`: REST `ticker/24hr` plus OI per symbol, refreshed every 60 min, top 10; `Cycle()` fetches 5m klines one symbol at a time with sleeps (`desk.go` `loadSymbol`, 100 ms gaps) | Rate-limit (418) exposure and a Gate fallback that changes signals (`gate.go`; vol_ratio correlation 0.79). It sees at most about 18 symbols. |
| Single leg per symbol, one timeframe | `rules.go` `evalWick()`: 15m only, legs in priority order, 4 shared slots | It can't add a second timeframe or strategy, and there is no allocation between strategies. |
| Risk engine is account-level only | `desk.go` `riskChecks()`: daily-loss halt and drawdown kill | There is no per-strategy budget, no correlation or exposure cap, and no volatility-regime scaling. |

## 2. Target architecture
**Principle:** the hot path is deterministic code that reacts to market events within seconds. The LLM supervises, researches and vetoes, outside the hot path.

```
 Binance WS (443) ──► feed ──► bar builder (1m→15m/1h, all perps) ──► strategy legs ──► allocator/risk ──► paper broker (mark-price stops, 1s)
   /market: kline, !miniTicker@arr,          │                              ▲                     │
   !markPrice@arr@1s, !forceOrder@arr        └─► recorder (liquidations, OI) │                     └─► ledger (SQLite) + UI
 REST www.binance.com/fapi (backfill only)                                     │
 LLM (Grok routines): regime review every 4h + news/delist veto list + nightly research loop → writes policy.json (caps only)
```

**Streams reachable from this box** (tested 2026-12-04 ~10:50 ICT, `research/overhaul/wstest.log`):
- OK: `wss://fstream.binance.com/market/...` (aggTrade, kline_1m/15m, `!markPrice@arr@1s`, `!miniTicker@arr`, `!ticker@arr`, `!forceOrder@arr` liquidations).
- OK: `wss://fstream.binance.com/public/...` (bookTicker, depth5@100ms).
- OK: Gate `fx-ws.gateio.ws`.
- Connects but never sends data: the legacy `fstream.binance.com/ws/...` paths (0 msgs).
- Blocked: spot `stream.binance.com` returns 451 on port 443 and resets on 9443.

**Components**
- **feed + bar builder (Go, repo):**
  - Subscribes to kline streams for all ~500 perps, about 200 streams per connection, over a few connections, plus mark price, tickers and liquidations.
  - Bars close on the exchange's `x=true` flag. Signals are evaluated within about 1 s.
  - REST only backfills on start and after gaps.
- **strategy legs (Go, repo):**
  - A `Leg` interface: `OnBar(sym, tf, bars) -> []Intent`.
  - wick_combo_v1 (15m) and the new `legA_1h` move here unchanged.
  - New legs need a walk-forward report in `research/` before they are enabled.
- **allocator/risk (Go, repo):**
  - Per-leg risk budget and slot pool. Global caps stay: 40% drawdown kill, 20% daily halt.
  - Adds a net-exposure cap and per-leg multipliers (0 / 0.5 / 1) read from `policy.json`.
- **paper broker:** stops and targets checked on the 1 s mark price, not on 5m candles. Funding applied from the markPrice stream.
- **LLM's job (Grok routines, box):**
  1. Every 4h, a regime review: set leg multipliers within caps and write the reasons.
  2. A veto list from news: delisting notices, hacks, token unlocks.
  3. A nightly research loop: rerun the walk-forward on fresh data and propose changes as a PR with the evidence.
  4. Anomaly triage.
  - It never places entries and never sits between a signal and its fill.
  - The 5-min request/decision bridge stays only as a read-only digest for the LLM.
- **Uptime:** a streaming desk still dies when the VM pauses.
  - Phase 1 option: change the decider routine to *exact* */15 timing as a heartbeat. The cost is one routine run per bar.
  - Phase 3: move the desk to an always-on host. This needs Palm's choice of host.
- **Box vs repo:**
  - Code (feed, legs, allocator, broker) goes to PRs on LynchzDEV/ai-auto-trader-ahh through a Cursor cloud agent.
  - These stay on the box: desk.json/policy.json, routines, the ledger, research data and the harness runs.

## 3. Strategy research (walk-forward, costs and funding included)
**Setup**
- Walk-forward: train on 3 months, pick by train Sharpe (≥30 trades and a positive train return), test on the next month, rolling Jul→Nov, chained.
- Costs: 4 bps fee + 8 bps slippage per side (0.24% round trip, the desk's own costs) plus real funding.
- Universe: point-in-time, survivor-aware. TradFi/stock perps and stables are excluded.
- XS books run at 2x gross (1x long / 1x short).
- Event legs use 2% risk per trade, at most 4 positions, and SL/TP checked on 1h high/low with the stop checked first.
- Calmar here = Jul–Nov return / maxDD (not annualized).

| family | grid | WF OOS Jul–Nov | maxDD | Calmar | trades/day | win | worst month | median of all configs |
|---|---|---|---|---|---|---|---|---|
| XS momentum (24–336h lookback, 4–24h rebalance, top 20/40) | 180 | −99.4% | 99.8% | −1.0 | 6.3 | 40% | −82.9% | −86% |
| XS reversal (1–24h, 1–8h rebalance) | 240 | −97.7% | 97.8% | −1.0 | 7.5 | 53% | −90.9% | −99% |
| Funding carry / extremes (both signs) | 144 | −95.7% | 96.2% | −1.0 | 4.1 | 45% | −64.4% | −71% |
| Beta-hedged basket mean reversion (pairs vs BTC) | 48 | −37.5% (only traded Nov) | 61.8% | −0.6 | 2.3 | 46% | −37.5% | −99% |
| Breakout with volatility/squeeze filter (top 20/40) | 48 | −44.2% | 56.5% | −0.8 | 1.4 | 27% | −29.4% | −35% |
| OI-flow fade/continuation (5m OI, hot top 10) | 216 | −79.9% | 97.2% | −0.8 | 1.6 | 42% | −70.1% | −99.9% |
| 1h wick fade, full grid (3,888 configs) | 3,888 | +169.6% | 27.1% | 6.3 | 1.6 | 45% | −5.9% | −6% |
| **Leg A rules moved to 1h, no new fitting (hot top 10)** | 1 | **+103.4%** | **11.7%** | **8.9** | 0.73 | 44% | **+3.8%** | — |
| **wick_combo_v1 15m @3% (deployed)** | — | **+116.6%** | **34.3%** | **3.4** | 1.3 | 44% | −1.7% | — |
| **Portfolio: 0.5×wick15 + 0.5×legA_1h** | — | **+123.4%** | **18.3%** | **6.7** | ~2.0 | — | **+10.2%** | — |

**What failed, plainly**
- The cross-sectional books (momentum, reversal, carry, basket mean reversion) all lose out of sample.
  - Momentum made +95% gross in Apr–Jun, then flipped.
  - Fees, slippage and funding (longs on hot coins pay heavy funding) eat whatever edge is left.
  - At an optimistic 5 bps/side they still lose: momentum −49%, reversal −99%, carry −95%, breakout −18% (`wflc_*.log`).
- Breakout and OI-flow fail as before.
- Faster trading = more cost. Nothing that trades several times an hour survives.

**What held up**
- The volume-wick fade is the only edge in this data, and it works on 1h bars too.
  - **Leg A on 1h** uses the 15m leg A thresholds, which were fixed on Apr–Jun: wick 2.5·ATR, vol 4×, RSI ±5, SL 3·ATR, TP 4R, 24h hold.
  - Apr–Jun +14.7% / DD 12%. Jul–Nov +103.4% / DD 11.7%, 112 trades, all 5 months positive. With 2x slippage it is +94.6%.
  - Its daily correlation with the 15m combo is 0.18.
- Caveats:
  - The full 1h grid's single configs are unstable. The config picked on Apr–Jun alone made −3.1% out of sample.
  - Leg A on 1h was tried because big-wick configs won the later 1h train windows, so there is some researcher bias.
  - The edge is concentrated in the top 10: top-20 gives +88% / DD 23%, top-30 +60% / DD 36%, top-50 +36% / DD 36%. Widening the universe is not the way to get more trades.
  - The portfolio line adds hourly returns on split capital. It does not model shared slots.
- Not tested, because the history doesn't exist:
  - Liquidation-driven signals. data.binance.vision has no liquidation history, so the plan is to start recording `!forceOrder@arr` now.
  - 15m legs on top-20, which needs a 5m data download.

## 4. Phased rollout
**Phase 1 (paper, within a day)**: DEPLOYED 2026-12-04 11:13 ICT as a local branch, not a PR yet. Palm chose a 50/50 split: 15m legs at 1.5% and the 1h leg at 1.0%. See STRATEGY.md and research/CHANGELOG.md.
1. PR (cloud agent, claude-opus-5-5): a per-leg `interval` in `rules.go` (15m | 1h), so `legA_1h` runs at each 1h close inside the existing engine.
   - Risk 1.5% for legA_1h, 3% for the 15m legs.
   - The shared slot pool goes from 4 to 6, with a per-leg cap of 4.
   - Tests in `rules_test.go`.
2. Box: build from the PR branch and add the leg to desk.json, with a backup and rollback. The kill switch stays at 40% and the daily halt at 20%.
3. Box: switch ahh-desk-decider to exact */15 timing as the wake-up heartbeat to stop the 21% stale-bar loss. It still writes holds.
4. Box: start a small WS recorder (`/market` liquidations + markPrice) to build data for liquidation research.

**Phase 2 (1–2 weeks, PRs)**
- A streaming feed and bar builder replace REST polling.
- Mark-price 1 s stop management in the paper broker.
- A `Leg` interface plus an allocator with per-leg budgets and a `policy.json` read path.
- The UI shows each leg's P&L.

**Phase 3 (2–4 weeks)**
- LLM routines move to the supervisory roles: a 4h regime review, a news veto, and a nightly walk-forward research loop that opens PRs.
- Retire the request/decision bridge as a control path.
- Choose an always-on host.
- Add a liquidation-cascade leg only if the recorded data shows an out-of-sample edge.

**Go/no-go:** judge on paper after 4–6 weeks. Expect drawdowns of 20–35%, and losing weeks. **Paper only.** No live keys or real money unless Palm orders it in chat.
