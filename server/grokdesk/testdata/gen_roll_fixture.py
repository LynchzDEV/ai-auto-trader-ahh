# Generates roll_fixture.json.gz from the paper desk6 Python code (pdesk strats.Wick / engine_roll.bars_from_1m) so
# roll_test.go can assert the Go port matches. Run: python3 gen_roll_fixture.py /path/to/pdesk
import sys, json, gzip, numpy as np
sys.path.insert(0, sys.argv[1])
import strats
from engine_roll import bars_from_1m
rng = np.random.default_rng(7)
LEGS = (("W15", 15, 120, dict(w=3, v=6, r=10, side="both", ksl=3, rr=2, hold_mins=480)),
        ("W60", 60, 30, dict(w=2.5, v=4, r=10, side="both", ksl=3, rr=2, hold_mins=480)))
cases = []
for k in range(16):
    n = 2000
    s = (k % 3)                      # 0 random, 1 long setup, 2 short setup
    tail = 60 if k % 2 else 15
    r = rng.standard_t(3, n) * 0.002
    if s == 1: r[-20 * tail:-tail] -= 0.02 / tail
    if s == 2: r[-20 * tail:-tail] += 0.02 / tail
    c = np.exp(np.cumsum(r)); o = np.r_[c[0], c[:-1]]
    h = np.maximum(o, c) * (1 + np.abs(rng.normal(0, 0.001, n))); l = np.minimum(o, c) * (1 - np.abs(rng.normal(0, 0.001, n)))
    q = np.abs(rng.lognormal(10, 1, n))
    j = n - tail // 2
    if s == 1: l[j] *= 0.9; q[-tail:] *= 40; c[-1] = h[-tail:].max(); 
    if s == 2: h[j] *= 1.1; q[-tail:] *= 40; c[-1] = l[-tail:].min()
    h = np.maximum(h, np.maximum(o, c)); l = np.minimum(l, np.minimum(o, c))
    t = 1_790_000_040_000 - (1_790_000_040_000 % 60000) + np.arange(n) * 60000
    if k % 5 == 0: t[: n // 3] -= 120000   # a gap: only the suffix counts
    a = np.array([[float(f"{x:.9g}") for x in row] for row in np.column_stack([t, o, h, l, c, q])])
    out = dict(rows=a.tolist(), legs=[])
    for name, bm, minb, P in LEGS:
        b = bars_from_1m(a, bm)
        f = strats.feats(b) if len(b) >= 22 else None
        sig = strats.Wick().signals(dict(top=["X"], data={"X": b}, cfg=dict(P, min_bars=minb)))
        g = lambda key: float(f[key]) if f else 0.0
        out["legs"].append(dict(name=name, bar_mins=bm, min_bars=minb, w=P["w"], v=P["v"], r=P["r"], nbars=len(b),
                                last_open=float(b[-1, 0]) if len(b) else 0, last_qv=float(b[-1, 5]) if len(b) else 0,
                                atr=g("atr"), rsi=g("rsi"), vr=g("vr"), lw=g("lw"), uw=g("uw"), pos=g("pos"),
                                side=sig[0]["side"] if sig else 0, sl=sig[0]["sl_pct"] if sig else 0))
    cases.append(out)
gzip.open("roll_fixture.json.gz", "wt").write(json.dumps(cases))
print(sum(1 for c in cases for l in c["legs"] if l["side"]), "signals in", len(cases), "cases")
