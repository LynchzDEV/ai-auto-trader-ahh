package grokdesk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCoinScanResult(t *testing.T) {
	cases := []struct{ sig, out, err, want string }{
		{"NONE", "", "", "no signal"},
		{"", "", "", "no signal"},
		{"LONG", "", "", "signal"},
		{"SHORT", "executed W15 risk 1.50%", "", "signal"},
		{"LONG", "skipped: position already open", "", "skipped: position already open"},
		{"SHORT", "rejected: size too small", "", "rejected: size too small"},
		{"NONE", "", "only 10 consecutive closed 5m bars (need 120)", "skipped: only 10 consecutive closed 5m bars (need 120)"},
		{"NONE", "skipped: no closed minute", "", "skipped: no closed minute"},
	}
	for _, c := range cases {
		if got := coinScanResult(c.sig, c.out, c.err); got != c.want {
			t.Errorf("coinScanResult(%q,%q,%q)=%q want %q", c.sig, c.out, c.err, got, c.want)
		}
	}
}

func TestRulesLegLabel(t *testing.T) {
	if rulesLegLabel("roll") != "1m roll" {
		t.Fatal(rulesLegLabel("roll"))
	}
	if rulesLegLabel("5m") != "5m rules" {
		t.Fatal(rulesLegLabel("5m"))
	}
	if rulesLegLabel("15m") != "15m rules" {
		t.Fatal(rulesLegLabel("15m"))
	}
}

func TestTrimAndPersistLastScans(t *testing.T) {
	dir := t.TempDir()
	ops := dir
	if err := os.MkdirAll(filepath.Join(ops, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	var items []CoinScan
	for i := 0; i < 25; i++ {
		items = append(items, CoinScan{At: "2026-12-07T12:00:00Z", Symbol: "C" + string(rune('A'+i%26)) + "USDT", Leg: "5m rules", Result: "no signal"})
	}
	got := trimLastScans(items)
	if len(got) != 20 {
		t.Fatalf("trim len %d", len(got))
	}
	if got[0].Symbol != items[5].Symbol || got[19].Symbol != items[24].Symbol {
		t.Fatalf("trim window: first %s last %s", got[0].Symbol, got[19].Symbol)
	}
	path := lastScansPath(ops)
	if err := writeLastScans(path, items); err != nil {
		t.Fatal(err)
	}
	back := readLastScans(path)
	if len(back) != 20 || back[19].Symbol != items[24].Symbol {
		t.Fatalf("roundtrip len=%d last=%v", len(back), back)
	}
}

func TestScanRingAppendLoadsAndCaps(t *testing.T) {
	ops := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ops, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := []CoinScan{{At: "2026-12-07T12:00:00Z", Symbol: "AAAUSDT", Leg: "5m rules", Result: "no signal"}}
	if err := writeLastScans(lastScansPath(ops), seed); err != nil {
		t.Fatal(err)
	}
	var r scanRing
	out := r.append(ops, CoinScan{At: "2026-12-07T12:05:00Z", Symbol: "BBBUSDT", Leg: "5m rules", Result: "signal"})
	if len(out) != 2 || out[0].Symbol != "AAAUSDT" || out[1].Symbol != "BBBUSDT" {
		t.Fatalf("append after load: %+v", out)
	}
	more := make([]CoinScan, 25)
	for i := range more {
		more[i] = CoinScan{At: "2026-12-07T12:10:00Z", Symbol: "XUSDT", Leg: "1m roll", Result: "no signal"}
	}
	out = r.append(ops, more...)
	if len(out) != 20 {
		t.Fatalf("cap %d", len(out))
	}
	back := readLastScans(lastScansPath(ops))
	if len(back) != 20 {
		t.Fatalf("persisted %d", len(back))
	}
}

func TestWriteUISnapshotIncludesLastScans(t *testing.T) {
	ops := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ops, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ops, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := []CoinScan{
		{At: "2026-12-07T12:00:00Z", Symbol: "CKBUSDT", Leg: "5m rules", Result: "signal"},
		{At: "2026-12-07T12:01:00Z", Symbol: "HUSDT", Leg: "1m roll", Result: "no signal"},
	}
	if err := writeLastScans(lastScansPath(ops), seed); err != nil {
		t.Fatal(err)
	}
	c := &Config{Name: "live-c", OpsDir: ops, KillFile: filepath.Join(ops, "KILL")}
	b, err := WriteUISnapshot(c)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	st, _ := out["status"].(map[string]any)
	if st == nil {
		t.Fatalf("no status: %s", b)
	}
	scans, _ := st["last_scans"].([]any)
	if len(scans) != 2 {
		t.Fatalf("last_scans=%v", st["last_scans"])
	}
	if st["last_scan_at"] != "2026-12-07T12:01:00Z" {
		t.Fatalf("last_scan_at=%v", st["last_scan_at"])
	}
	row, _ := scans[0].(map[string]any)
	if row["symbol"] != "CKBUSDT" || row["result"] != "signal" {
		t.Fatalf("row0=%v", row)
	}
}
