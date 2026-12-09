# hf20x — H+F (hf) clone with leverage 10x..20x — PAPER ONLY

Started 2026-12-08 07:52 ICT at Palm's request ("clone the h + f with minimum leverage 10x max 20x").
Exact copy of the paper hf desk (Wick Fade 3%, rules `wick_v4_aggr_3pct_at22`: A_wick_fade 15m 3%, B_long_wick 15m long 3%,
A_wick_fade_1h 2%, BTC 7d short sizing x1.5/x0.5, same scanner/coin list, 1,000 USDT paper, same fees/slippage/kill).
Differences: `name`, `db_path` (state/paper-hf20x.db) and `rules.min_leverage: 10` (code on branch cursor/live-c-runner).
Max leverage stays 20 (`caps.max_leverage` / `settings_defaults.max_leverage`).

Sizing: the risk-based margin is computed exactly as hf does (notional = eq*risk/sl, leverage just high enough to keep
margin within min(max_margin_pct 15%, max_position_pct 50%)). If that leverage is below 10 it is raised to 10; if it is
10..20 it is kept; 20 is the cap. The margin is unchanged, so position notional = margin x leverage (10-20x the margin).

Liquidation: paper liquidation price = entry x (1 -/+ 0.9/leverage): 9.0% away at 10x, 6.0% at 15x, 4.5% at 20x.
hf stops are usually 6-8%, so at 10x+ the stop can sit beyond liquidation; then the position is liquidated first
(closed-bar path already checks liquidation before the stop; the 5 s live-mark check does so only when
rules.min_leverage > 0, filling at the liquidation price). A liquidation loses about 90% of the margin plus fees.

Binary: /home/box/ahh/server/bin/grokdesk-hf20x (built from /workspace/live-c/server, cursor/live-c-runner).
Start/stop: hf20x/keep_alive.sh start|stop|restart|status; status: hf20x/status.sh. Guardian: ops/guardian.py (id hf20x).
Dashboard: cf-worker/desks.json id hf20x, UI server 127.0.0.1:8101, page https://grokdesk.lynchz.dev/grokdesk/hf20x
(and a row on /grokdesk/all).
