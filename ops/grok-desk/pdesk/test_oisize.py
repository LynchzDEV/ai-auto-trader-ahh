"""AT-28 tests: oi_size sizing (majors' OI 24h change). Offline, fake getter, temp files only."""
import json, math, os, shutil, sys, tempfile, unittest
TMP = tempfile.mkdtemp(prefix="pdesk-oi-")
os.environ["PDESK_UNIVERSE_FILE"] = os.path.join(TMP, "u.json")
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import engine as E
E.BAN_FILE = os.path.join(TMP, "ban.json")
H = 3_600_000
SY = ["BTCUSDT", "ETHUSDT"]
def mk_desk(oi=True):
    d = os.path.join(TMP, "desk"); shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
    cfg = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "desk4", "desk.json"))); cfg.pop("port", None)
    if oi: cfg["oi_size"] = dict(symbols=SY, lookback_h=24, thr=-0.0002, hi=1.5, lo=0.5)
    else: cfg.pop("oi_size", None)
    json.dump(cfg, open(os.path.join(d, "desk.json"), "w")); return E.Desk(d)
def fake(growth, calls):
    def g(path, _once=0, _base=None, **q):
        calls.append((path, _base, q["symbol"])); t = (E.now_ms() // H) * H
        return [dict(symbol=q["symbol"], sumOpenInterestValue=str(100.0 * (growth if i == 0 else 1.0)), timestamp=t - i * H) for i in range(27)]
    return g
def sigs(): return [dict(symbol="XUSDT", side=-1, reason="t", sl_pct=0.03)]
class T(unittest.TestCase):
    def setUp(self):
        if os.path.exists(E.BAN_FILE): os.remove(E.BAN_FILE)
    def test_rising_oi_sizes_up(self):
        D = mk_desk(); c = []; s = sigs(); r = D.apply_oi_size(s, fake(1.05, c))
        self.assertEqual(s[0]["risk_mult"], 1.5); self.assertAlmostEqual(r["oi_maj_chg24"], round(math.log(1.05), 5))
        self.assertEqual(len(c), 2); self.assertEqual(c[0][1], D.OI_BASE)
    def test_falling_oi_sizes_down_and_caches(self):
        D = mk_desk(); c = []; s = sigs(); D.apply_oi_size(s, fake(0.95, c)); self.assertEqual(s[0]["risk_mult"], 0.5)
        s2 = sigs(); D.apply_oi_size(s2, fake(1.2, c)); self.assertEqual(s2[0]["risk_mult"], 0.5); self.assertEqual(len(c), 2)   # same hour: cached
    def test_multiplies_existing_mult(self):
        D = mk_desk(); s = sigs(); s[0]["risk_mult"] = 2.0; D.apply_oi_size(s, fake(1.05, [])); self.assertEqual(s[0]["risk_mult"], 3.0)
    def test_ban_is_neutral_no_calls(self):
        json.dump({"until": E.now_ms() + 600_000}, open(E.BAN_FILE, "w"))
        D = mk_desk(); c = []; s = sigs(); r = D.apply_oi_size(s, fake(1.05, c))
        self.assertEqual(c, []); self.assertEqual(s[0]["risk_mult"], 1.0); self.assertIsNone(r["oi_maj_chg24"])
    def test_error_is_neutral(self):
        def bad(*a, **k): raise ValueError("boom")
        D = mk_desk(); s = sigs(); D.apply_oi_size(s, bad); self.assertEqual(s[0]["risk_mult"], 1.0)
    def test_missing_point_is_neutral(self):
        def g(path, _once=0, _base=None, **q): return [dict(sumOpenInterestValue="1", timestamp=(E.now_ms() // H) * H)]
        D = mk_desk(); s = sigs(); D.apply_oi_size(s, g); self.assertEqual(s[0]["risk_mult"], 1.0)
    def test_off_without_key(self):
        D = mk_desk(oi=False); c = []; s = sigs(); self.assertIsNone(D.apply_oi_size(s, fake(1.05, c))); self.assertEqual(c, []); self.assertNotIn("risk_mult", s[0])
if __name__ == "__main__": unittest.main()
