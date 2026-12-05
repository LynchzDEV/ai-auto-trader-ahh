"""AT-33 tests (offline, temp dirs, no network): roll-desk feed gap fill + late-close second pass. Run: python3 test_roll_at33.py [engine dir]"""
import json, os, shutil, sys, tempfile, unittest, numpy as np
ENG = sys.argv.pop(1) if len(sys.argv) > 1 else os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, ENG); sys.path.insert(1, "/home/box/ahh-ops/grok-desk/pdesk")
TMP = tempfile.mkdtemp(prefix="pdesk-at33-")
import engine as E
E.ban_until = lambda: 0
import importlib; R = importlib.import_module("engine_roll_new" if os.path.exists(os.path.join(ENG, "engine_roll_new.py")) else "engine_roll")
R.ban_until = lambda: 0
M = 60_000

def hist(sym, t_end, n=6300):
    t = np.arange(t_end - (n - 1) * M, t_end + 1, M, dtype=float)
    p = 1 + 0.001 * np.sin(np.arange(n) / 7.0)
    return np.column_stack([t, p, p * 1.001, p * 0.999, p, np.full(n, 1e5)])

class FakeFeed:
    def __init__(self): self.rows = {}; self.ok = True; self.waited = []; self.on_wait = None
    def klines_after(self, sym, after):
        r = self.rows.get(sym)
        if r is None or not len(r) or after < r[0][0]: return None
        return [x for x in r if x[0] >= after]
    def healthy(self, max_age_ms=5000): return self.ok
    def wait_minute(self, syms, minute, timeout=4.0):
        self.waited.append((list(syms), timeout))
        if self.on_wait: self.on_wait()
        return {}
    def price(self, sym, max_age_ms=3000): return 1.0
    def tickers(self, max_age_ms=10000): return None
    STATS = {}

def mk(name="d"):
    d = os.path.join(TMP, name); shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
    cfg = json.load(open("/home/box/ahh-ops/grok-desk/desk6/desk.json")); cfg.pop("port", None)
    json.dump(cfg, open(os.path.join(d, "desk.json"), "w"))
    D = R.RollDesk(d); D.h1 = {}; D.top = []; D.ranked = []; D.last_rank = 0; D.src = "binance"; D.n_feed = D.n_rest = D.n_fill = 0
    return D

class T(unittest.TestCase):
    def setUp(self):
        self.F = FakeFeed(); R.feedc = self.F
        self.now = (E.now_ms() // M) * M + 2000; R.now_ms = lambda: self.now
        self.last_closed = (self.now // M) * M - M
        self.calls = []
    def fake_fetch(self, D, full):
        def f(sym, limit, end=None):
            self.calls.append((sym, limit, end)); a = full[sym]; a = a[a[:, 0] <= (end or 9e18)]
            return a[-limit:]
        D.fetch1m = f
    def test_full_feed_no_rest(self):
        D = mk(); full = {"A": hist("A", self.last_closed)}; D.h1["A"] = full["A"][:-3].copy(); self.fake_fetch(D, full)
        self.F.rows["A"] = [list(x) for x in full["A"][-10:]]
        D.update_hist("A", 6000)
        self.assertEqual(int(D.h1["A"][-1, 0]), self.last_closed); self.assertEqual(self.calls, []); self.assertEqual(D.n_feed, 1)
    def test_late_close_no_rest_partial_append(self):
        D = mk(); full = {"A": hist("A", self.last_closed)}; D.h1["A"] = full["A"][:-3].copy(); self.fake_fetch(D, full)
        self.F.rows["A"] = [list(x) for x in full["A"][-10:-1]]       # newest close not in the feed yet
        D.update_hist("A", 6000)
        self.assertEqual(self.calls, []); self.assertEqual(int(D.h1["A"][-1, 0]), self.last_closed - M)   # 2 contiguous rows kept
    def test_gap_after_reconnect_small_rest_fill(self):
        D = mk(); full = {"A": hist("A", self.last_closed)}; D.h1["A"] = full["A"][:-5].copy(); self.fake_fetch(D, full)
        self.F.rows["A"] = [list(x) for x in full["A"][-2:]]           # feed run restarted 2 min ago: cannot reach back
        D.update_hist("A", 6000)
        self.assertEqual(len(self.calls), 1); self.assertLessEqual(self.calls[0][1], 10)   # one small call, not a 6,000-bar reload
        self.assertEqual(int(D.h1["A"][-1, 0]), self.last_closed); self.assertEqual(D.n_fill, 1)
        self.assertTrue(np.all(np.diff(D.h1["A"][:, 0]) == M))
    def test_gap_fill_cap(self):
        D = mk(); D.cfg["roll"]["max_fill_per_min"] = 2; full = {}
        for s in "ABCD":
            full[s] = hist(s, self.last_closed); D.h1[s] = full[s][:-5].copy(); self.F.rows[s] = [list(x) for x in full[s][-2:]]
        self.fake_fetch(D, full)
        for s in "ABCD": D.update_hist(s, 6000)
        self.assertEqual(len(self.calls), 2); self.assertEqual(D.n_fill, 2)
    def test_feed_down_rest_as_before(self):
        D = mk(); full = {"A": hist("A", self.last_closed)}; D.h1["A"] = full["A"][:-3].copy(); self.fake_fetch(D, full); self.F.ok = False
        D.update_hist("A", 6000)
        self.assertEqual(len(self.calls), 1); self.assertEqual(int(D.h1["A"][-1, 0]), self.last_closed)
    def test_second_pass_judges_late_coin_and_opens(self):
        D = mk("d2"); m = (self.now // M) * M; full = {}
        for s in ("AUSDT", "BUSDT"):
            full[s] = hist(s, self.last_closed); D.h1[s] = full[s][:-2].copy()
        self.F.rows["AUSDT"] = [list(x) for x in full["AUSDT"][-5:]]
        self.F.rows["BUSDT"] = [list(x) for x in full["BUSDT"][-5:-1]]   # B's close is late in pass 1
        def arrive(): self.F.rows["BUSDT"] = [list(x) for x in full["BUSDT"][-5:]]
        self.F.on_wait = arrive; self.fake_fetch(D, full)
        D.universe = lambda: (["AUSDT", "BUSDT"], ["AUSDT", "BUSDT"]); D.manage = lambda: None
        seen = []
        class S:
            def signals(_, ctx):
                seen.append(sorted(ctx["data"]))
                return [dict(symbol="BUSDT", side=-1, sl_pct=0.02, tp_pct=0.04, hold_mins=480, reason="wick fade: test", rank_key=5.0)] if "BUSDT" in ctx["data"] else []
        D.strategy = S()
        D.minute(m)
        self.assertEqual(self.calls, [])                                 # no REST at all
        self.assertTrue(any("BUSDT" not in x for x in seen[:2]))         # pass 1 did not have B
        self.assertEqual([p["symbol"] for p in D.L["positions"]], ["BUSDT"])
        rows = [json.loads(l) for l in open(os.path.join(D.d, "logs", "cycles.jsonl"))]
        self.assertEqual(rows[-1]["late_ok"], 1); self.assertEqual(rows[-1]["missed"], 0); self.assertEqual(rows[-1]["scanned"], 2)
        self.assertTrue(any(s.get("pass2") for s in rows[-1]["signals"]))
    def test_second_pass_off_when_feed_unhealthy_or_zero(self):
        D = mk("d3"); m = (self.now // M) * M; full = {"AUSDT": hist("AUSDT", self.last_closed)}; D.h1["AUSDT"] = full["AUSDT"][:-1].copy()
        D.cfg["roll"]["late_wait_s"] = 0; self.fake_fetch(D, full)
        self.F.rows["AUSDT"] = [list(x) for x in full["AUSDT"][-5:-1]]
        D.universe = lambda: (["AUSDT"], ["AUSDT"]); D.manage = lambda: None
        class S:
            def signals(_, ctx): return []
        D.strategy = S(); D.minute(m)
        self.assertEqual(self.F.waited, [])

if __name__ == "__main__":
    try: unittest.main(verbosity=1)
    finally: shutil.rmtree(TMP, ignore_errors=True)
