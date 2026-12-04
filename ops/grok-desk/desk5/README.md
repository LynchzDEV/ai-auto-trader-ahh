# Desk 5: pump fade (r8, frequent) — PAPER ONLY
Started 2026-12-04 17:52 Bangkok (r8 research round, Palm 17:12 "boot ~5 desks and see which works"). 1000 USDT paper, own ledger. No API keys, no order endpoints, no live path: it only reads public market data and books fills in `state/ledger.json`.

Strategy: Shorts the top gainers: on the hot top-10 coins up >= 15% in 24h, after RSI(15m) reached >= 75, short when a bearish 15m bar closes in its lower third. Stop 3 ATR, target 3R, max hold 12h. Frequent (~9 trades/day in backtest) but only about break-even: Apr-Jun 0.00R, Jul-Nov +0.03R per trade after 0.24% RT + funding. Experimental.
Sizing: risk 2.0% of equity per trade (notional capped at 5x equity, leverage shown as min(20, 0.6/stop)), up to 6 positions, one per coin. Daily loss halt 20%, kill and flatten at 60% drawdown.
Research and backtests: research/overhaul/r8/IDEAS.md.

Engine: shared `pdesk/engine.py` + `pdesk/strats.py` (Python). Every 15m close + 4 s: rank the hot universe (Binance 24h tickers, same plain score as the main scanner, top 10), fetch 15m klines, run the rule, enter at the live price (+0.08% slippage, 0.04% fee). Every minute: stops/targets checked on closed 1m bars (stop first), max hold, real funding. During a Binance 418/429 ban (recorded in pdesk/binance_ban.json) it uses Gate.io USDT futures tickers/klines instead and never calls Binance until the ban ends.

Files: desk.json (config), state/ledger.json, state/snapshot.json, state/KILL, logs/desk.log, logs/cycles.jsonl, logs/trades.jsonl, versions/ (numbered versions like hf/version.py).
Snapshot server: 127.0.0.1:8092/api/grokdesk/snapshot (read by cf-worker/pusher.py via cf-worker/desks.json, entry self_served=true). Web: https://grokdesk.lynchz.dev/grokdesk/desk5 and the All desks page.

Commands
  desk5/keep_alive.sh start|stop|restart|status
  desk5/status.sh                                   JSON status
  python3 pdesk/engine.py --dir desk5 kill|unkill   stop/allow new entries (kill file)
  python3 pdesk/engine.py --dir desk5 reset --note "..."   archive ledger into the current version, start a new version at 1000 USDT (stop the desk first)
Any change to desk.json starts a new numbered version automatically at the next start (equity carries over unless reset).
