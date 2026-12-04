# Grok desk research backtest (paper only)
Python harness for desk 3 strategy research. Data lives outside the repo in /workspace/ahh-bt/data.
Pipeline: list_symbols.py -> dl.py klines 1h <months> data/symbols.json -> universe.py -> dl5.py -> dlm.py -> build_panel.py -> feats.py -> explore.py <family>.
Run with /workspace/ahh-bt/venv/bin/python (numba). exp_*.log = full-period IN-SAMPLE exploration only (not walk-forward).
See /home/box/ahh-ops/grok-desk/REDESIGN_HANDOFF.md.
