package grokdesk

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

// runMirrorCfg mirrors one source position under a full MirrorConfig and returns the captured entry.
func runMirrorCfg(t *testing.T, mc MirrorConfig, trend float64, pos MirrorPos) PendingEntry {
	t.Helper()
	writeUni(t, pos.Symbol)
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	mc.Enabled = true
	d.C.Mirror = mc
	st, err := paper.OpenStore(filepath.Join(d.C.OpsDir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	d.Store = st
	d.prem[pos.Symbol], d.premAt = Premium{Mark: pos.Entry}, time.Now()
	now := time.Now().UTC()
	d.btcBarsFn = func(ctx context.Context, limit int) ([]qbar, string, error) {
		return btcBars(now.UnixMilli(), limit, trend), "binance", nil
	}
	var got []PendingEntry
	d.mirrorExecFn = func(ctx context.Context, p PendingEntry) { got = append(got, p) }
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast+desk10", Positions: []MirrorPos{pos}})
	d.mirrorSync(context.Background(), now)
	if len(got) != 1 {
		t.Fatalf("expected one mirrored entry, got %d (results %+v)", len(got), d.S.Results)
	}
	return got[0]
}

func TestMirrorSizeMult(t *testing.T) {
	near := func(a, b float64) bool { return a > b*0.999 && a < b*1.001 }
	ref := notionalPct(runMirrorCfg(t, MirrorConfig{}, +0.1, gpos("short", "fast")))
	sm := map[string]float64{"fast": 0.75, "desk10": 0.5}
	if got := notionalPct(runMirrorCfg(t, MirrorConfig{SizeMult: sm}, +0.1, gpos("short", "fast"))); !near(got, ref*0.75) {
		t.Fatalf("fast x0.75: %v want %v", got, ref*0.75)
	}
	e := runMirrorCfg(t, MirrorConfig{SizeMult: sm}, +0.1, gpos("long", "desk10"))
	if got := notionalPct(e); !near(got, ref*0.5) {
		t.Fatalf("desk10 x0.5: %v want %v", got, ref*0.5)
	}
	if e.D.SL != 95 || e.D.TP != 110 {
		t.Fatalf("size_mult must not move stop/target: %v %v", e.D.SL, e.D.TP)
	}
	// untagged source without "*" key, and zero/negative values: x1
	if got := notionalPct(runMirrorCfg(t, MirrorConfig{SizeMult: sm}, +0.1, gpos("short", ""))); !near(got, ref) {
		t.Fatalf("untagged without '*': %v want %v", got, ref)
	}
	if got := notionalPct(runMirrorCfg(t, MirrorConfig{SizeMult: map[string]float64{"fast": 0, "*": -1}}, +0.1, gpos("short", "fast"))); !near(got, ref) {
		t.Fatalf("zero/negative mult must be x1: %v want %v", got, ref)
	}
	if got := notionalPct(runMirrorCfg(t, MirrorConfig{SizeMult: map[string]float64{"*": 0.75}}, +0.1, gpos("short", ""))); !near(got, ref*0.75) {
		t.Fatalf("'*' fallback: %v want %v", got, ref*0.75)
	}
	// stacks with the BTC long gate: down regime fast long = x0.5 x0.75
	if got := notionalPct(runMirrorCfg(t, MirrorConfig{SizeMult: sm, BTCLongGate: gateOn}, -0.1, gpos("long", "fast"))); !near(got, ref*0.375) {
		t.Fatalf("gate x size_mult: %v want %v", got, ref*0.375)
	}
}

func TestMirrorSizeMultConfigJSON(t *testing.T) {
	var mc MirrorConfig
	if err := jsonUnmarshalStrict([]byte(`{"enabled":true,"size_mult":{"fast":0.75,"desk10":0.75}}`), &mc); err != nil {
		t.Fatal(err)
	}
	if mc.mirrorSizeMult("fast") != 0.75 || mc.mirrorSizeMult("desk10") != 0.75 || mc.mirrorSizeMult("other") != 1 {
		t.Fatalf("parsed size_mult: %+v", mc.SizeMult)
	}
	if (MirrorConfig{}).mirrorSizeMult("fast") != 1 {
		t.Fatal("default must be x1")
	}
}

func jsonUnmarshalStrict(b []byte, v any) error { return json.Unmarshal(b, v) }

// pass 40: fast mirror 0.75 -> 0.5625 (desk10 stays 0.75)
func TestLiveCConfigPass29Scale(t *testing.T) {
	c, err := LoadConfig("../../ops/live-c/live-c.json")
	if err != nil {
		t.Fatal(err)
	}
	if c.Mirror.mirrorSizeMult("fast") != 0.5625 || c.Mirror.mirrorSizeMult("desk10") != 0.75 || c.Rules.RiskPct != 2.25 {
		t.Fatalf("live-c pass 29 scale: size_mult %v rules risk %v", c.Mirror.SizeMult, c.Rules.RiskPct)
	}
}
