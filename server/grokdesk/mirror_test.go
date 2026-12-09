package grokdesk

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

func writeMirror(t *testing.T, d *Desk, mb MirrorBook) {
	t.Helper()
	b, _ := json.Marshal(mb)
	os.MkdirAll(filepath.Join(d.C.OpsDir, "state"), 0o755)
	if err := os.WriteFile(filepath.Join(d.C.OpsDir, "state", "mirror.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMirrorIgnoresStaleBook(t *testing.T) {
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.Mirror = MirrorConfig{Enabled: true}
	d.prem["XUSDT"], d.premAt = Premium{Mark: 100}, time.Now()
	now := time.Now()
	writeMirror(t, d, MirrorBook{UpdatedMS: now.Add(-5 * time.Minute).UnixMilli(), Equity: 1000, Source: "fast",
		Positions: []MirrorPos{{Symbol: "XUSDT", Side: "long", Entry: 100, Stop: 95, Take: 110, OpenMS: now.UnixMilli(), Notional: 300}}})
	if _, err := d.readMirror(now); err == nil {
		t.Fatal("a 5-minute-old book must be ignored")
	}
	// a stale book never closes a mirrored position either
	if _, err := d.B.Open("XUSDT", "long", 100, 100, 2, 95, 110, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	d.S.Meta["XUSDT"] = &PosMeta{RequestID: mirrorPrefix + "XUSDT|1"}
	d.mirrorSync(context.Background(), now)
	if d.B.Positions["XUSDT"] == nil {
		t.Fatal("stale book closed a position")
	}
}

func TestMirrorSkipsHeldSymbolAndClosesOnlyMirrored(t *testing.T) {
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.Mirror = MirrorConfig{Enabled: true}
	st, err := paper.OpenStore(filepath.Join(d.C.OpsDir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d.Store = st
	d.prem["XUSDT"], d.premAt = Premium{Mark: 100}, time.Now()
	now := time.Now()
	// held by a rule entry: the mirror must not open a second one, and marks it handled
	if _, err := d.B.Open("XUSDT", "long", 100, 100, 2, 95, 110, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	d.S.Meta["XUSDT"] = &PosMeta{RequestID: "rules5m-x"}
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast",
		Positions: []MirrorPos{{Symbol: "XUSDT", Side: "long", Entry: 100, Stop: 95, Take: 110, OpenMS: 7, Notional: 300}}})
	d.mirrorSync(context.Background(), now)
	if d.S.MirrorSeen["XUSDT|7"] != 3 || len(d.B.Positions) != 1 {
		t.Fatalf("held symbol: seen=%v positions=%d", d.S.MirrorSeen, len(d.B.Positions))
	}
	// source book empties: a rule position is not touched by the mirror
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast"})
	d.mirrorSync(context.Background(), now)
	if d.B.Positions["XUSDT"] == nil {
		t.Fatal("mirror closed a rule position")
	}
	if len(d.S.MirrorSeen) != 0 {
		t.Fatalf("seen keys of gone source positions should be dropped: %v", d.S.MirrorSeen)
	}
}

func TestMirrorWaitsForPremiumBeforeJudging(t *testing.T) {
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.Mirror = MirrorConfig{Enabled: true}
	d.M = &Market{Base: "http://127.0.0.1:1", GateBase: "http://127.0.0.1:1", Tries: 1}
	writeUni(t, "XUSDT")
	now := time.Now()
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast",
		Positions: []MirrorPos{{Symbol: "XUSDT", Side: "long", Entry: 100, Stop: 95, Take: 110, OpenMS: 7, Notional: 300}}})
	d.mirrorSync(context.Background(), now) // premium index unreachable: nothing judged, nothing marked
	if len(d.S.MirrorSeen) != 0 {
		t.Fatalf("judged positions without market data: %v", d.S.MirrorSeen)
	}
}
