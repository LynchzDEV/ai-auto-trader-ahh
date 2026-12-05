package grokdesk

import (
	"encoding/json"
	"testing"
)

func TestBTCTrendMult(t *testing.T) {
	on := &BTCTrendSize{Enabled: true} // defaults: short, 7d, 1.5 / 0.5
	cases := []struct {
		name   string
		b      *BTCTrendSize
		sig    string
		ret    float64
		known  bool
		expect float64
	}{
		{"short btc up", on, "SHORT", 0.03, true, 1.5},
		{"short btc down", on, "SHORT", -0.03, true, 0.5},
		{"short btc flat counts as down", on, "SHORT", 0, true, 0.5},
		{"long untouched when side=short", on, "LONG", 0.05, true, 1},
		{"unknown btc data -> x1", on, "SHORT", 0.05, false, 1},
		{"nil config", nil, "SHORT", 0.05, true, 1},
		{"disabled", &BTCTrendSize{Enabled: false}, "SHORT", 0.05, true, 1},
		{"side both long up", &BTCTrendSize{Enabled: true, Side: "both"}, "LONG", 0.01, true, 1.5},
		{"custom factors", &BTCTrendSize{Enabled: true, Up: 1.25, Down: 0.75}, "SHORT", -0.01, true, 0.75},
	}
	for _, c := range cases {
		if got := c.b.Mult(c.sig, c.ret, c.known); got != c.expect {
			t.Errorf("%s: got %v want %v", c.name, got, c.expect)
		}
	}
}

func mkHourly(n int, startMS int64, f func(i int) float64) []qbar {
	out := make([]qbar, n)
	for i := range out {
		out[i] = qbar{t: float64(startMS + int64(i)*h1), c: f(i)}
	}
	return out
}

func TestBTCReturn(t *testing.T) {
	start := int64(1_800_000_000_000) - int64(1_800_000_000_000)%h1
	bars := mkHourly(200, start, func(i int) float64 { return 100 + float64(i) }) // rising
	now := start + 199*h1 + 1800*1000                                             // last bar still forming (30 min in)
	r, ok := btcReturn(bars, now, 168)
	if !ok {
		t.Fatal("expected ok")
	}
	// last closed bar is index 198 (close 298), 168 bars earlier is index 30 (close 130)
	if want := 298.0/130.0 - 1; r < want-1e-12 || r > want+1e-12 {
		t.Errorf("ret %v want %v", r, want)
	}
	if _, ok := btcReturn(bars[:100], now, 168); ok {
		t.Error("too few bars must be unknown")
	}
	// gap in the series -> unknown
	gap := append([]qbar{}, bars...)
	gap[100].t += float64(h1)
	if _, ok := btcReturn(gap, now, 168); ok {
		t.Error("gapped series must be unknown")
	}
	// falling market -> negative
	dn := mkHourly(200, start, func(i int) float64 { return 300 - float64(i) })
	if r, _ := btcReturn(dn, now, 168); r >= 0 {
		t.Errorf("falling series should be negative, got %v", r)
	}
}

func TestBTCTrendConfigParse(t *testing.T) {
	var rc RulesConfig
	if err := json.Unmarshal([]byte(`{"enabled":true,"btc_trend_size":{"enabled":true,"side":"short","lookback_days":7,"up":1.5,"down":0.5}}`), &rc); err != nil {
		t.Fatal(err)
	}
	if rc.BTCTrend == nil || !rc.BTCTrend.Enabled || rc.BTCTrend.Mult("SHORT", 0.1, true) != 1.5 {
		t.Fatalf("bad parse: %+v", rc.BTCTrend)
	}
	var none RulesConfig
	_ = json.Unmarshal([]byte(`{"enabled":true}`), &none)
	if none.BTCTrend != nil || none.BTCTrend.Mult("SHORT", 1, true) != 1 {
		t.Fatal("absent key must leave sizing unchanged")
	}
}
