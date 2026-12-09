package paper

import (
	"math"
	"testing"
)

func nearRealism(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Live-c fill model: taker in, maker TP exactly at the target, stop exits slip past the trigger.
func TestRealismTakeProfitIsMakerAtTarget(t *testing.T) {
	b := NewBroker(150, 4, 8)
	b.Real = &Realism{TakerRate: 0.0005, MakerRate: 0.0002, EntrySlip: 0, StopSlip: 0.0025, ExitSlip: 0.0005}
	b.TakeThrough = 0.0002
	pos, err := b.Open("XUSDT", "short", 30, 1.0, 1, 1.08, 0.84, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !nearRealism(pos.Entry, 1.0) || !nearRealism(pos.EntryFee, 30*0.0005) {
		t.Fatalf("entry %v fee %v", pos.Entry, pos.EntryFee)
	}
	// a touch of the target is not a fill
	if tr, _ := b.Intrabar("XUSDT", 0.9, 0.95, 0.84, 2); tr != nil {
		t.Fatalf("touch filled the limit: %+v", tr)
	}
	tr, _ := b.Intrabar("XUSDT", 0.9, 0.95, 0.8398, 3)
	if tr == nil || tr.Reason != "take_profit" || !nearRealism(tr.Exit, 0.84) {
		t.Fatalf("want take_profit at 0.84, got %+v", tr)
	}
	wantFees := 30*0.0005 + 0.84*pos.Qty*0.0002
	if !nearRealism(tr.Fees, wantFees) {
		t.Fatalf("fees %v want %v", tr.Fees, wantFees)
	}
}

func TestRealismStopSlipsAndStopWinsTheBar(t *testing.T) {
	b := NewBroker(150, 4, 8)
	b.Real = &Realism{TakerRate: 0.0005, MakerRate: 0.0002, StopSlip: 0.0025, ExitSlip: 0.0005}
	if _, err := b.Open("XUSDT", "long", 30, 1.0, 1, 0.92, 1.16, 1); err != nil {
		t.Fatal(err)
	}
	// stop and target in the same bar: stop first, filled 25 bps under the trigger
	tr, _ := b.Intrabar("XUSDT", 1.0, 1.2, 0.9, 2)
	if tr == nil || tr.Reason != "stop_loss" || !nearRealism(tr.Exit, 0.92*(1-0.0025)) {
		t.Fatalf("got %+v", tr)
	}
	// gap through the stop: fill from the open, plus the slip
	if _, err := b.Open("YUSDT", "short", 30, 1.0, 1, 1.08, 0.84, 3); err != nil {
		t.Fatal(err)
	}
	tr, _ = b.Intrabar("YUSDT", 1.10, 1.12, 1.09, 4)
	if tr == nil || !nearRealism(tr.Exit, 1.10*(1+0.0025)) {
		t.Fatalf("gap fill %+v", tr)
	}
	// market exit (time limit) pays exit slip + taker
	if _, err := b.Open("ZUSDT", "long", 30, 1.0, 1, 0.9, 1.2, 5); err != nil {
		t.Fatal(err)
	}
	tr, _ = b.Close("ZUSDT", 1.05, 6, "rule_max_hold")
	if !nearRealism(tr.Exit, 1.05*(1-0.0005)) {
		t.Fatalf("max hold exit %v", tr.Exit)
	}
}

func TestLegacyModelUnchangedWithoutRealism(t *testing.T) {
	b := NewBroker(1000, 4, 8)
	b.Open("XUSDT", "long", 100, 1.0, 1, 0.9, 1.2, 1)
	tr, _ := b.Close("XUSDT", 1.2, 2, "take_profit")
	if !nearRealism(tr.Exit, 1.2*(1-0.0008)) {
		t.Fatalf("legacy take exit %v", tr.Exit)
	}
}
