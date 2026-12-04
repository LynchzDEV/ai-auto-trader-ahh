# Fast desk (high-freq, high-risk) - PAPER ONLY

Third, separate paper desk, started 04 Dec 2026 17:15 Bangkok, version 1 at 1000 USDT.
Own binary (bin/grokdesk-fast), ledger (fast/state/paper-fast.db), kill file, keep_alive and versions.

- Strategy fast_trend_wick_2pct: T5_trend (5m swing breakout), T15_trend (15m, ATR stop), W5_wick_fade (5m).
  2R targets, no trailing, long hold (72h trend / 8h wick), longs and shorts.
- Risk 2% per trade, up to 10x, 10 slots, 15% max margin per position (cash fills at ~8 open).
- Caps: 60% drawdown kill, 30% daily loss halt.
- Status: `fast/status.sh` (JSON). Supervisor: `fast/keep_alive.sh start|stop|status|restart`.
- Versions: `python3 fast/version.py status|new --name X [--reset]`; keep_alive auto-opens a new version when desk.json changes.

Backtest, not live (72 rolling starts, 2% risk): all 72 starts eventually hit the 60% kill (median day 16);
24/72 (33%) reached +100% first (median day 24); ~40 trades/day. This is a high-variance experiment.
- Page: https://grokdesk.lynchz.dev/grokdesk/fast (also listed on /grokdesk/all).
