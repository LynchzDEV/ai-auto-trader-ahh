import json, os, tempfile, unittest
import scan_ring as S

class ScanRingTest(unittest.TestCase):
    def test_trim_and_roundtrip(self):
        d = tempfile.mkdtemp()
        items = [{"at": "2026-12-07T12:00:00Z", "symbol": f"S{i}USDT", "leg": "15m rules", "result": "no signal"} for i in range(25)]
        out = S.append(d, items)
        self.assertEqual(len(out), 20)
        self.assertEqual(out[0]["symbol"], "S5USDT")
        self.assertEqual(out[-1]["symbol"], "S24USDT")
        self.assertEqual(S.load(d)[-1]["symbol"], "S24USDT")

    def test_result_of(self):
        self.assertEqual(S.result_of(), "no signal")
        self.assertEqual(S.result_of(signal={"symbol": "X"}, opened=True), "signal")
        self.assertEqual(S.result_of(skipped="stale"), "skipped: stale")
        self.assertEqual(S.result_of(skipped="skipped: late"), "skipped: late")
        self.assertEqual(S.result_of(missing=True), "skipped: no closed bar")
        self.assertEqual(S.result_of(error="klines fail"), "skipped: klines fail")

if __name__ == "__main__":
    unittest.main()
