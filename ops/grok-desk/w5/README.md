# W5 desk (paper only, 1,000 USDT)
A Go grokdesk (binary bin/grokdesk-w5) with a single rules leg: W5_wick_fade on 5m bars, both sides. Trend legs are off. Nothing live: no keys, no exchange orders, and it respects pdesk/binance_ban.json.

Entry: 5m wick >= 3 ATR, volume >= 10x the average, RSI offset 10, stop 4 ATR, target 2R, hold up to 480 min, risk 3% of equity per trade, top 20 scanner symbols, up to 10 open positions (max leverage 10x, daily loss halt 30%, kill 60%). Bars more than 150 s late are skipped.
Why: AT-22 backtest (research/overhaul/at22/RESULTS.md) found these thresholds the best of the W5 sweep. The out-of-sample sample is small, so treat live results as a test of that finding.

Files: desk.json (config), keep_alive.sh (start|stop|restart|status|supervise; restart rebuilds the binary), status.sh (JSON status), version.py (numbered versions, `new --reset` for a fresh 1,000 USDT), state/paper-w5.db (ledger, not in git).
Registry: ops/guardian.py (id w5), cf-worker/desks.json (colour #e5e7eb, UI port 8098), ops/health.json.
