package grokdesk

import (
	"math"
	"testing"
	"time"
)

func TestRuleSizingDefaultUnchanged(t *testing.T) {
	// hf-like: 3% risk, 8% stop, 15% margin cap, 50% position cap, max 20x.
	lev, size := ruleSizing(1000, 3, 8, 15, 50, 20, 0)
	if lev != 3 || math.Abs(size-12.5) > 1e-9 {
		t.Fatalf("default sizing changed: lev %d size %.3f", lev, size)
	}
}

func TestRuleSizingMinLeverageKeepsMargin(t *testing.T) {
	_, base := ruleSizing(1000, 3, 8, 15, 50, 20, 0)
	lev, size := ruleSizing(1000, 3, 8, 15, 50, 20, 10)
	if lev != 10 || size != base {
		t.Fatalf("want 10x with margin %.3f%%, got %dx %.3f%%", base, lev, size)
	}
	// computed leverage already above the floor stays; the cap still wins.
	if lev, _ := ruleSizing(1000, 3, 0.5, 15, 50, 20, 10); lev != 20 {
		t.Fatalf("tight stop should cap at 20x, got %d", lev)
	}
	if lev, _ := ruleSizing(1000, 3, 1.5, 15, 50, 20, 10); lev != 14 {
		t.Fatalf("in-range leverage should be kept, got %d", lev)
	}
	if lev, _ := ruleSizing(1000, 3, 8, 15, 50, 5, 10); lev != 5 {
		t.Fatalf("floor must not exceed max_leverage, got %d", lev)
	}
}

func TestMarkGapPastLiquidationIsLiquidation(t *testing.T) {
	d := testDesk(t)
	d.C.Rules.MinLeverage = 10
	t0 := time.Now().UnixMilli() - 10*barMS
	// 10x long at 100: liquidation 91, stop 92. The mark gaps to 90.
	if _, err := d.B.Open("XUSDT", "long", 1000, 100, 10, 92, 130, t0); err != nil {
		t.Fatal(err)
	}
	d.prem["XUSDT"] = Premium{Mark: 90}
	d.managePosition("XUSDT", nil, time.Now())
	if len(d.B.Trades) != 1 || d.B.Trades[0].Reason != "liquidation" || d.B.Liquidations != 1 {
		t.Fatalf("expected liquidation, got %+v", d.B.Trades)
	}
	// Default desks (min_leverage 0) keep the old order: stop first.
	d2 := testDesk(t)
	if _, err := d2.B.Open("XUSDT", "long", 1000, 100, 10, 92, 130, t0); err != nil {
		t.Fatal(err)
	}
	d2.prem["XUSDT"] = Premium{Mark: 90}
	d2.managePosition("XUSDT", nil, time.Now())
	if len(d2.B.Trades) != 1 || d2.B.Trades[0].Reason != "stop_loss" {
		t.Fatalf("default desk changed: %+v", d2.B.Trades)
	}
}
