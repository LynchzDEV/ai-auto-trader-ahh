"""Opt-in adverse cut (Go roll pass 48) for the Python paper desk. Offline, temp files only.

With adverse_cut_mins unset the manage loop is unchanged. With adverse_cut_mins=60 and
adverse_cut_r=0.5, a short whose closed 1m bar is at least 0.5x the stop against the entry
after 60 minutes closes with reason rule_adverse_cut; the same move before 60 minutes does not.
"""
import json, os, shutil, sys, tempfile, unittest
TMP = tempfile.mkdtemp(prefix="pdesk-acut-")
os.environ["PDESK_UNIVERSE_FILE"] = os.path.join(TMP, "u.json")
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import engine as E
E.BAN_FILE = os.path.join(TMP, "ban.json")
M = 60_000

def write_universe():
    json.dump(dict(fetched_ms=E.now_ms(), symbols=["XUSDT"], rules={}), open(os.environ["PDESK_UNIVERSE_FILE"], "w"))
    E._UNI.update(set=None, mtime=None, size=None)

def mk_desk():
    d = os.path.join(TMP, "desk"); shutil.rmtree(d, ignore_errors=True); os.makedirs(d)
    cfg = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "desk6", "desk.json")))
    cfg.pop("port", None); cfg.pop("realism", None)
    cfg.pop("adverse_cut_mins", None); cfg.pop("adverse_cut_r", None)
    cfg["feed"] = False; cfg["initial_equity"] = 1000.0
    json.dump(cfg, open(os.path.join(d, "desk.json"), "w"))
    D = E.Desk(d); D.prem = {}; return D

def sig():
    return dict(symbol="XUSDT", side=-1, sl_pct=0.08, tp_pct=0.16, hold_mins=480)

def arm(p, age_min):
    """Point the position at one closed 1m bar, age_min old, closing >= 0.5x stop against a short, inside the stop and target."""
    base = (p["open_time"] // M) * M
    p["open_time"] = base; p["last_1m"] = base
    ot = base + (age_min - 1) * M
    c = p["entry"] * (1 + 0.5 * p["sl_pct"] + 0.002)   # short: (c - entry) / entry > 0.5 * sl_pct, still under the stop
    return [[ot, p["entry"], c, p["entry"], c]], ot + M + 2000

def drive(D, bars, now):
    real = E.now_ms
    E.get = lambda path, **q: bars if path == "klines" else (_ for _ in ()).throw(RuntimeError("offline"))
    E.now_ms = lambda: now
    try: D.manage()
    finally: E.now_ms = real

class T(unittest.TestCase):
    def setUp(self): write_universe()
    def test_off_without_adverse_cut_mins(self):
        D = mk_desk()
        self.assertFalse(D.cfg.get("adverse_cut_mins"))
        p = D.open_pos("XUSDT", sig(), 100.0, "t"); bars, now = arm(p, 61)
        drive(D, bars, now)
        self.assertEqual([q["symbol"] for q in D.L["positions"]], ["XUSDT"])
        self.assertFalse(any(t.get("reason") == "rule_adverse_cut" for t in D.L["trades"]))
    def test_cuts_short_at_half_stop_after_60_min(self):
        D = mk_desk(); D.cfg["adverse_cut_mins"] = 60; D.cfg["adverse_cut_r"] = 0.5
        p = D.open_pos("XUSDT", sig(), 100.0, "t"); bars, now = arm(p, 61)
        drive(D, bars, now)
        self.assertEqual(D.L["positions"], [])
        self.assertEqual(D.L["trades"][-1]["reason"], "rule_adverse_cut")
    def test_keeps_short_against_before_60_min(self):
        D = mk_desk(); D.cfg["adverse_cut_mins"] = 60; D.cfg["adverse_cut_r"] = 0.5
        p = D.open_pos("XUSDT", sig(), 100.0, "t"); bars, now = arm(p, 59)
        drive(D, bars, now)
        self.assertEqual([q["symbol"] for q in D.L["positions"]], ["XUSDT"])
        self.assertFalse(any(t.get("reason") == "rule_adverse_cut" for t in D.L["trades"]))

if __name__ == "__main__": unittest.main()
