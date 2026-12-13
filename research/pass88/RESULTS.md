# Pass 88 (Dec 13 2026 ICT): paper-loss diagnosis + 1h backtests (NOT live)

## Diagnosis (409 closed paper trades, Dec 8-13, all paper desks)
- live-c-style 5m strict short fade family: 165 closed, 12 wins, -417.99 USDT, PF 0.12.
- Stops are the leak: 264 stop hits (-890.01). Trades held < 1h: 158, 3 wins (PF 0.04). Trades held >= 4h: 126, 75 wins, PF 2.80.
- BTC trend does not explain it: BTC fell ~60.8k -> 48k over the window; shorts entered while BTC's 4h trend was DOWN did worst (149 trades, PF 0.24). The coins faded (BTW, POWER, EDEN, SKYAI...) kept pumping against the shorts; 5m ATR stops are inside their noise.

## Backtest setup
1h Binance klines (data.binance.vision monthly, Apr-Nov 2026; Dec 1-12 from www.binance.com/fapi/v1 for 133 coins with >= 8M 24h volume).
Hot top-20 universe per hour (desk scanner score, >= 10M 24h volume). Entry next bar open; 0.05%/side fee + 0.05%/side slippage;
stop checked before target inside a bar; SL clamped 0.5-8%; 1.5% risk/trade compounding, max 10 open.
IS = Apr 10 - Jul 31 (pick), OOS = Aug - Nov (walk-forward), DEC = Dec 1-12 fresh.

See run.log for all numbers. Picked on IS: 1h short wick fade, stop 2 ATR, 3R target, hold 24h.
