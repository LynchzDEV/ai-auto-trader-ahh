package grokdesk

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func testRC() RealismConfig {
	rc := RealismConfig{Enabled: true, ExchangeRules: true, CapitalCapUSDT: 150, MaxLeverage: 10}
	rc.normalize()
	return rc
}

func TestRealPlanNoCompoundingAboveCap(t *testing.T) {
	r := SymRules{Step: 1, MinQty: 1, MinNotional: 5, Tick: 0.0001}
	// equity 300, planned notional 60 (20% of equity) -> sized on the 150 cap: 30
	f, err := realPlan(testRC(), r, 300, 0, 60, 0.5, 1, "short", 0.54, 0.42)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(f.Notional-30) > 1e-9 || f.Lev != 1 {
		t.Fatalf("notional %v lev %d", f.Notional, f.Lev)
	}
	// below the cap nothing is scaled
	f, _ = realPlan(testRC(), r, 120, 0, 24, 0.5, 1, "short", 0.54, 0.42)
	if math.Abs(f.Notional-24) > 1e-9 {
		t.Fatalf("below cap notional %v", f.Notional)
	}
}

func TestRealPlanLotTickMinNotional(t *testing.T) {
	r := SymRules{Step: 10, MinQty: 10, MinNotional: 5, Tick: 0.001}
	f, err := realPlan(testRC(), r, 150, 0, 21.6, 0.0499, 1, "short", 0.053912, 0.041877)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(f.Notional-430*0.0499) > 1e-9 { // 432.8 -> floored to 430
		t.Fatalf("notional %v", f.Notional)
	}
	if math.Abs(f.Stop-0.054) > 1e-12 || math.Abs(f.Take-0.042) > 1e-12 {
		t.Fatalf("stop %v take %v", f.Stop, f.Take)
	}
	if _, err := realPlan(testRC(), r, 150, 0, 4.0, 0.0499, 1, "short", 0.054, 0.042); err == nil {
		t.Fatal("below min notional must be skipped like live")
	}
}

func TestRealPlanMarginBudgetAndLeverageCap(t *testing.T) {
	r := SymRules{Step: 0.1, MinQty: 0.1, MinNotional: 5, Tick: 0.01}
	// 20x asked, capped at 10x; 127.5 budget (85% of 150) with 120 already used leaves 7.5
	f, err := realPlan(testRC(), r, 150, 120, 60, 10, 20, "long", 9.5, 11)
	if err != nil {
		t.Fatal(err)
	}
	if f.Lev != 10 || f.Notional/float64(f.Lev) > 7.5 {
		t.Fatalf("lev %d notional %v", f.Lev, f.Notional)
	}
	if _, err := realPlan(testRC(), r, 150, 127.5, 60, 10, 5, "long", 9.5, 11); err == nil {
		t.Fatal("no free margin must skip")
	}
}

func TestUniverseFileCarriesRules(t *testing.T) {
	raw := []byte(`{"symbols":[{"symbol":"XUSDT","status":"TRADING","contractType":"PERPETUAL","quoteAsset":"USDT","filters":[
{"filterType":"PRICE_FILTER","tickSize":"0.0001"},{"filterType":"LOT_SIZE","stepSize":"1","minQty":"1","maxQty":"1000000"},
{"filterType":"MARKET_LOT_SIZE","stepSize":"10","minQty":"10","maxQty":"50000"},{"filterType":"MIN_NOTIONAL","notional":"5"}]}]}`)
	// parseRules refuses tiny files (<50 symbols), so universeRules returns nil instead of half a table
	if r := universeRules(raw, []string{"XUSDT"}); r != nil {
		t.Fatalf("tiny exchangeInfo must not produce rules: %v", r)
	}
	var b strings.Builder
	b.WriteString(`{"symbols":[`)
	for i := 0; i < 60; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"symbol":"S%dUSDT","status":"TRADING","contractType":"PERPETUAL","quoteAsset":"USDT","filters":[{"filterType":"PRICE_FILTER","tickSize":"0.001"},{"filterType":"LOT_SIZE","stepSize":"1","minQty":"1","maxQty":"100"},{"filterType":"MARKET_LOT_SIZE","stepSize":"10","minQty":"10","maxQty":"50"},{"filterType":"MIN_NOTIONAL","notional":"5"}]}`, i)
	}
	b.WriteString(`]}`)
	r := universeRules([]byte(b.String()), []string{"S1USDT"})
	if got := r["S1USDT"]; got.Step != 10 || got.MinQty != 10 || got.MaxQty != 50 || got.Tick != 0.001 || got.MinNotional != 5 || len(r) != 1 {
		t.Fatalf("rules %+v", r)
	}
}
