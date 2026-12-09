# Signal router (Dec 9 2026)
Palm's idea: incoming coin signal -> match pattern -> compare to history (backtest + paper/real results) -> skip if clearly bad, else take. Visualised live.

- `router_core.py` buckets a signal and decides SHARP (>= n_min similar closed setups and a clear verdict) or SPLIT (-> AI veto / default take).
- `router_live.py` (`run.sh start|stop|status`): **SHADOW** sidecar. Reads livec-twin 5m scans, live-c/snapshot.json and livec-aiveto/state/ai_veto.jsonl; writes state/decisions.jsonl and state/view.json. Never blocks a trade.
- `router_gate.py`: the same decision **enforced on paper only** through grokdesk's `ai_veto` hook (trial desk `livec-router/`, port 8108). Sharp skip -> SKIP, everything else -> APPROVE (fail-open).
- `params.json`: thresholds picked in-sample only (research/overhaul/router/bt_router.py). BACKTEST only, not live.
- Dashboard (v2, Dec 9 09:2x ICT, Palm: "dont make it too fancy. i want real data visualization"): page `/grokdesk/router` (ui-v2 `SignalRouter.tsx`) = plain counters, per-coin closeness bars (wick vs 2.5/3 ATR, volume vs 10x, dashed threshold lines), history-per-pattern table (n, win rate, avg R bars, sharp take / sharp skip / split), decision log table, API `/api/grokdesk/router` (Worker), data pushed as `router` by cf-worker/pusher.py.
- `box-integration.patch`: the small edits to the box copies of ui-v2 (App.tsx, lib/router.ts), cf-worker (worker.js, pusher.py, desks.json) and ops/guardian.py. Those box files are newer than the repo's ops copies on main, so they are shipped as a patch.
- History needs the pass 33 1m panel (`/workspace/pass33dec/at10/P.npy`, not in git) -> `research/overhaul/router/gen5m_family.py` -> `sig5m_family.pkl` (not in git).
