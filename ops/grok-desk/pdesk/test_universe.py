"""AT-20 tests: the tradable-universe guard (BVOL/MNT are Gate-only and must be rejected under the Gate fallback). Offline, temp files only."""
import json, os, shutil, sys, tempfile, time, unittest
TMP = tempfile.mkdtemp(prefix="pdesk-uni-")
os.environ["PDESK_UNIVERSE_FILE"] = os.path.join(TMP, "u.json")
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import engine as E

GATE_TICKERS = [dict(contract=c, last="10", high_24h="12", low_24h="9", volume_24h_quote="9e9", change_percentage="5", mark_price="10.1")
                for c in ("BTC_USDT", "BVOL_USDT", "MNT_USDT", "SOL_USDT")]

def write_uni(syms, age_ms=0):
    json.dump(dict(fetched_ms=E.now_ms() - age_ms, symbols=syms), open(E.UNI_FILE, "w"))
    os.utime(E.UNI_FILE, (time.time() + age_ms % 7 + 1, time.time() + age_ms % 7 + 1))
    E._UNI.update(set=None, mtime=None, size=None, fetched=0, last_try=0)

def mk_desk():
    d = os.path.join(TMP, "desk"); shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
    cfg = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "desk5", "desk.json"))); cfg.pop("port", None)
    cfg.pop("realism", None)   # these AT-20 tests check the universe guard only; the pass-43 realism model needs exchange filters in the universe file
    json.dump(cfg, open(os.path.join(d, "desk.json"), "w"))
    return E.Desk(d)

class T(unittest.TestCase):
    def test_gate_universe_rejects_non_binance(self):
        write_uni(["BTCUSDT", "SOLUSDT"]); D = mk_desk()
        E.gget = lambda path: GATE_TICKERS
        top, ranked = D._universe_gate()
        self.assertEqual(sorted(ranked), ["BTCUSDT", "SOLUSDT"]); self.assertNotIn("BVOLUSDT", ranked); self.assertNotIn("MNTUSDT", ranked)
        self.assertNotIn("BVOLUSDT", D.L["marks"])
    def test_gate_fails_closed_without_list(self):
        if os.path.exists(E.UNI_FILE): os.remove(E.UNI_FILE)
        E._UNI.update(set=None, mtime=None, size=None, fetched=0, last_try=0); D = mk_desk()
        E.gget = lambda path: GATE_TICKERS
        self.assertEqual(D._universe_gate()[1], [])
        with self.assertRaises(ValueError): E.gate_1m("BTCUSDT", 5)
    def test_gate_1m_rejects_bvol_mnt_before_any_request(self):
        write_uni(["BTCUSDT"])
        for s in ("BVOLUSDT", "MNTUSDT"):
            with self.assertRaises(ValueError): E.gate_1m(s, 5)
    def test_open_pos_rejects_non_binance(self):
        write_uni(["BTCUSDT"]); D = mk_desk(); D.prem = {}
        sig = dict(symbol="BVOLUSDT", side=1, sl_pct=0.02, reason="t")
        self.assertIsNone(D.open_pos("BVOLUSDT", sig, 100.0, "t")); self.assertEqual(D.L["positions"], [])
        self.assertIsNotNone(D.open_pos("BTCUSDT", dict(sig, symbol="BTCUSDT"), 100.0, "t"))
    def test_markout_closes_non_binance_position_and_flags_it(self):
        write_uni(["BTCUSDT"]); D = mk_desk(); D.prem = {}
        p = D.open_pos("BTCUSDT", dict(side=1, sl_pct=0.02), 100.0, "t"); q = D.open_pos("BTCUSDT", dict(side=1, sl_pct=0.02), 100.0, "t")
        q["symbol"] = "MNTUSDT"                      # simulate a position that was opened on a Gate-only symbol
        E.get = lambda path, **kw: (_ for _ in ()).throw(E.BanError("banned"))
        E.gget = lambda path: [dict(mark_price="95", last="94")]
        D.markout_non_binance()
        self.assertEqual([x["symbol"] for x in D.L["positions"]], ["BTCUSDT"])
        t = D.L["trades"][-1]; self.assertEqual((t["symbol"], t["reason"]), ("MNTUSDT", "non_binance_markout")); self.assertLess(t["net_pnl"], 0)
        note = json.loads(open(os.path.join(D.d, "state", "ledger_notes.jsonl")).read().splitlines()[-1])
        self.assertEqual((note["price_source"], note["symbol"]), ("gate_mark", "MNTUSDT"))
    def test_refresh_parses_filters_and_keeps_cache_on_failure(self):
        write_uni(["OLDUSDT"], age_ms=48 * 3_600_000)
        info = dict(symbols=[dict(symbol=f"C{i}USDT", status="TRADING", quoteAsset="USDT", contractType="PERPETUAL") for i in range(60)] +
                    [dict(symbol="BTCUSDT", status="TRADING", quoteAsset="USDT", contractType="PERPETUAL"),
                     dict(symbol="XUSDT", status="BREAK", quoteAsset="USDT", contractType="PERPETUAL"),
                     dict(symbol="BTCUSDT_261225", status="TRADING", quoteAsset="USDT", contractType="CURRENT_QUARTER"),
                     dict(symbol="BTCUSDC", status="TRADING", quoteAsset="USDC", contractType="PERPETUAL")])
        self.assertTrue(E.refresh_universe(lambda: info))
        U = E.universe_set(); self.assertIn("BTCUSDT", U); self.assertNotIn("XUSDT", U); self.assertNotIn("BTCUSDT_261225", U); self.assertNotIn("BVOLUSDT", U)
        write_uni(["KEEPUSDT"], age_ms=48 * 3_600_000)
        def boom(): raise E.BanError("418")
        self.assertFalse(E.refresh_universe(boom)); self.assertEqual(E.universe_set(), {"KEEPUSDT"})
        self.assertFalse(E.refresh_universe(lambda: info))      # inside the retry window: no second attempt
if __name__ == "__main__": unittest.main(verbosity=2)
