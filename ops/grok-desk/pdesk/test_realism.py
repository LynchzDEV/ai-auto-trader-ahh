"""Pass 41 tests: live-c execution model for paper desks (desk.json "realism"). Offline, temp files only."""
import json, os, shutil, sys, tempfile, unittest
TMP = tempfile.mkdtemp(prefix="pdesk-real-")
os.environ["PDESK_UNIVERSE_FILE"] = os.path.join(TMP, "u.json")
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import engine as E
E.BAN_FILE = os.path.join(TMP, "ban.json")
RULES = {"XUSDT": dict(tick=0.0001, step=1.0, min_qty=1.0, max_qty=1e9, min_notional=5.0)}
def write_universe(rules=RULES):
    json.dump(dict(fetched_ms=E.now_ms(), symbols=["XUSDT", "YUSDT"], rules=rules), open(os.environ["PDESK_UNIVERSE_FILE"], "w"))
    E._UNI.update(set=None, mtime=None, size=None)
def mk_desk(real=True, cap=150.0, equity=150.0):
    d = os.path.join(TMP, "desk"); shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
    cfg = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "desk6", "desk.json"))); cfg.pop("port", None)
    cfg["initial_equity"] = equity; cfg["feed"] = False; cfg["risk_pct"] = 2.5
    if real: cfg["realism"] = dict(enabled=True, capital_cap_usdt=cap)
    else: cfg.pop("realism", None)
    json.dump(cfg, open(os.path.join(d, "desk.json"), "w")); D = E.Desk(d); D.prem = {}; return D
def sig(side=-1, sl=0.08, tp=0.16): return dict(symbol="XUSDT", side=side, sl_pct=sl, tp_pct=tp, hold_mins=480)
class T(unittest.TestCase):
    def setUp(self): write_universe()
    def test_sizing_lot_and_cap(self):
        D = mk_desk(); p = D.open_pos("XUSDT", sig(), 0.0499, "t")
        # 2.5% of 150 / 8% = 46.875 notional -> qty floored to 939 (step 1), entry at the signal price, leverage <= 10
        self.assertEqual(p["qty"], 939.0); self.assertAlmostEqual(p["entry"], 0.0499); self.assertLessEqual(p["leverage"], 10)
        self.assertAlmostEqual(p["fee_in"], 939 * 0.0499 * 0.0005)
        self.assertAlmostEqual(p["stop"], round(0.0499 * 1.08 / 0.0001) * 0.0001)
    def test_no_compounding_above_cap(self):
        D = mk_desk(equity=300.0); p = D.open_pos("XUSDT", sig(), 0.0499, "t")
        self.assertEqual(p["qty"], 939.0)       # sized on the 150 cap, not 300 equity
        D2 = mk_desk(equity=300.0, cap=0); p2 = D2.open_pos("XUSDT", sig(), 0.0499, "t")
        self.assertEqual(p2["qty"], 1878.0)     # cap 0 = compounding (live-c mirror sources)
    def test_min_notional_and_missing_rules_skip(self):
        D = mk_desk(equity=10.0); self.assertIsNone(D.open_pos("XUSDT", sig(), 0.0499, "t"))   # 3.1 notional < 5 x 1.02
        D = mk_desk(); self.assertIsNone(D.open_pos("YUSDT", dict(sig(), symbol="YUSDT"), 1.0, "t"))   # listed but no rules
    def test_stop_and_tp_fills(self):
        D = mk_desk(); p = D.open_pos("XUSDT", sig(), 0.05, "t"); st = p["stop"]
        D.close_pos(p, st, "stop_loss"); t = D.L["trades"][-1]
        self.assertAlmostEqual(t["exit"], st * 1.0025)    # short stop fills 25 bps above the trigger
        p = D.open_pos("XUSDT", sig(), 0.05, "t"); tk = p["take"]
        D.close_pos(p, tk, "take_profit", slip=False); t = D.L["trades"][-1]
        self.assertAlmostEqual(t["exit"], tk); self.assertAlmostEqual(t["fees"] - p["fee_in"], p["qty"] * tk * 0.0002)
    def test_tp_needs_trade_through_and_stop_first(self):
        D = mk_desk(); p = D.open_pos("XUSDT", sig(), 0.05, "t"); tk, st, t0 = p["take"], p["stop"], p["last_1m"]
        bars = [[t0, 0.045, 0.046, tk, 0.045], [t0 + 60_000, 0.045, 0.046, tk * 0.999, 0.045]]
        E.get = lambda path, **q: bars if path == "klines" else (_ for _ in ()).throw(RuntimeError("offline"))
        E.now_ms_real = E.now_ms; E.now_ms = lambda: t0 + 10 * 60_000
        try: D.manage()
        finally: E.now_ms = E.now_ms_real
        t = D.L["trades"][-1]; self.assertEqual(t["reason"], "take_profit"); self.assertAlmostEqual(t["exit"], tk)
        self.assertEqual(t["close_time"] >= 0, True)
        p = D.open_pos("XUSDT", sig(), 0.05, "t"); t0 = p["last_1m"]; tk, st = p["take"], p["stop"]
        bars = [[t0, 0.05, st * 1.01, tk * 0.99, 0.05]]   # both in one bar: stop first
        E.get = lambda path, **q: bars if path == "klines" else (_ for _ in ()).throw(RuntimeError("offline"))
        E.now_ms = lambda: t0 + 10 * 60_000
        try: D.manage()
        finally: E.now_ms = E.now_ms_real
        self.assertEqual(D.L["trades"][-1]["reason"], "stop_loss")
    def test_legacy_without_realism(self):
        D = mk_desk(real=False, equity=1000.0); p = D.open_pos("XUSDT", sig(), 0.05, "t")
        self.assertAlmostEqual(p["entry"], 0.05 * (1 - E.SLIP)); self.assertAlmostEqual(p["notional"], 1000 * 0.025 / 0.08)
    def test_parse_rules_like_go(self):
        info = {"symbols": [{"symbol": "XUSDT", "filters": [
            {"filterType": "PRICE_FILTER", "tickSize": "0.0001"}, {"filterType": "LOT_SIZE", "stepSize": "1", "minQty": "1", "maxQty": "1000000"},
            {"filterType": "MARKET_LOT_SIZE", "stepSize": "10", "minQty": "10", "maxQty": "50000"}, {"filterType": "MIN_NOTIONAL", "notional": "5"}]}]}
        r = E.parse_rules(info, ["XUSDT"])["XUSDT"]
        self.assertEqual((r["step"], r["min_qty"], r["max_qty"], r["min_notional"], r["tick"]), (10.0, 10.0, 50000.0, 5.0, 0.0001))
if __name__ == "__main__": unittest.main()
