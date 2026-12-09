# Main overview table v2 (Dec 9 2026, Palm: "optimize the main table")

- `ops/grok-desk/ui-v2/src/components/MainTable.tsx` (new): the table. Real-money live-c pinned on top (REAL MONEY badge),
  then "Paper copies of the real desk" (twin, aiveto, router, 4 pass-54 trials) with "vs twin" and "Trades for verdict",
  then "Other paper desks". Same columns for every row; column titles sort within a group; numbers right-aligned;
  green/red only on P&L. Phone: stacked cards plus a "Sort by" selector.
- `ops/grok-desk/ui-v2/src/components/Overview.tsx` (box copy): renders MainTable; the old real-money box, desk-card
  carousel and Standings list are removed; the equity chart is collapsed under "Equity chart (all desks)".
- `ops/grok-desk/ui-v2/src/App.tsx` (box copy): the desktop overview (`/grokdesk/all`) is full width instead of the narrow left pane.
- `pusher-box.patch`: box `cf-worker/pusher.py` vs main. Adds `today_pnl_ict` (equity now minus equity at 00:00 ICT, from the
  equity curve), `last_changed`, `started_ms`, and per-desk `verdict` {so_far, needed, what, verdict} from
  research/trials_compare.py --json, research/aiveto_compare.py --json and livec-router/state/router_gate.jsonl.
  It overlaps router/box-integration.patch (the router lines); apply with `git apply --3way` or by hand.
