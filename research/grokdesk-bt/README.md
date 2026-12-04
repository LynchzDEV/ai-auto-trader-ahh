# Grok desk research backtest (paper only)
Python harness for desk 3 strategy research. Data lives outside the repo in /workspace/ahh-bt/data.
Pipeline: list_symbols.py -> dl.py klines 1h <months> data/symbols.json -> universe.py -> dl5.py -> dlm.py -> build_panel.py -> feats.py -> explore.py <family>.
Run with /workspace/ahh-bt/venv/bin/python (numba). exp_*.log = full-period IN-SAMPLE exploration only (not walk-forward).
See /home/box/ahh-ops/grok-desk/REDESIGN_HANDOFF.md.

## Speed (numba kernels, same numbers)
engine.py now runs signals, exits and the portfolio through `fastbt.py` (numba, serial). Results are
bit-for-bit identical to the old Python loops, which stay as `signals_py`, `trades_py`, `portfolio_py`.
- `portfolio_many(tr, windows, risk)`: all train/test/start-date windows in one call (wf.py uses it).
- `fastbt.port_many(tr, risk, windows)`: drop-in for the overhaul harness `port()` over many start dates.
- Checks: `parity_test.py` (real data, every family) and `test_fastbt.py` (randomised, no data).
- A fam may look back at most `PAD`=16 rows (np.roll/shift); set `fam.per_symbol=True` otherwise.
Measured Dec 5 2026 on the shared box (CPU seconds, full wf.py grid, 5 families): 168 s -> 27.5 s.
