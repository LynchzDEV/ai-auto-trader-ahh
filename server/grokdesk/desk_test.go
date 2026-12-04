package grokdesk

import (
	"encoding/json"
	"io"
	"log"
	"math"
	"testing"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
)

func testDesk(t *testing.T) *Desk {
	t.Helper()
	c := &Config{Caps: Caps{MaxLeverage: 20, MaxPositionPct: 50, MaxPositions: 4, MaxRiskPerTradePct: 25, DailyLossPct: 20, MaxDrawdownPct: 40, MinSLPctFloor: 0.5, MaxTPPct: 100, MaxDecisionTTLMins: 30}}
	s := DefaultSettings(c)
	return &Desk{C: c, S: &State{Settings: s, Meta: map[string]*PosMeta{}, NextFunding: map[string]int64{}, Watch: map[string]int64{}},
		B: paper.NewBroker(1000, 4, 0), prem: map[string]Premium{}, logger: log.New(io.Discard, "", 0)}
}

func bar(open int64, o, h, l, c float64) feed.Candle {
	return feed.Candle{OpenTime: open, CloseTime: open + barMS - 1, Open: o, High: h, Low: l, Close: c}
}

func TestStopLossIntrabar(t *testing.T) {
	d := testDesk(t)
	t0 := time.Now().UnixMilli() - 10*barMS
	if _, err := d.B.Open("XUSDT", "long", 1000, 100, 10, 97, 130, t0); err != nil {
		t.Fatal(err)
	}
	d.prem["XUSDT"] = Premium{Mark: 100}
	entryBar := t0 - t0%barMS
	d.managePosition("XUSDT", []feed.Candle{bar(entryBar+barMS, 100, 101, 96, 98)}, time.Now())
	if len(d.B.Positions) != 0 || d.B.Trades[0].Reason != "stop_loss" {
		t.Fatalf("expected stop_loss exit, got %+v", d.B.Trades)
	}
}

func TestTrailingRatchetsThenStops(t *testing.T) {
	d := testDesk(t)
	d.S.Settings.GuaranteedProfit = false
	t0 := time.Now().UnixMilli() - 10*barMS
	if _, err := d.B.Open("XUSDT", "long", 1000, 100, 5, 95, 0, t0); err != nil {
		t.Fatal(err)
	}
	d.prem["XUSDT"] = Premium{Mark: 110}
	m := d.meta("XUSDT", d.B.Positions["XUSDT"])
	m.TrailActivate, m.TrailDistance = 3, 2
	eb := t0 - t0%barMS
	d.managePosition("XUSDT", []feed.Candle{bar(eb+barMS, 100, 110, 100, 109)}, time.Now())
	p := d.B.Positions["XUSDT"]
	if p == nil || p.Stop < 107.7 || p.Stop > 107.9 {
		t.Fatalf("trail should ratchet stop to ~107.8, got %+v", p)
	}
	d.managePosition("XUSDT", []feed.Candle{bar(eb+2*barMS, 109, 109, 107, 108)}, time.Now())
	if len(d.B.Positions) != 0 || d.B.Trades[0].Reason != "trailing_stop" || d.B.Trades[0].NetPnL <= 0 {
		t.Fatalf("expected profitable trailing_stop exit, got %+v", d.B.Trades)
	}
}

func TestGuaranteedProfitPriceUnit(t *testing.T) {
	d := testDesk(t)
	d.S.Settings.GuaranteedProfit = true
	t0 := time.Now().UnixMilli() - 10*barMS
	if _, err := d.B.Open("XUSDT", "short", 1000, 100, 5, 110, 0, t0); err != nil {
		t.Fatal(err)
	}
	d.prem["XUSDT"] = Premium{Mark: 99.6}
	eb := t0 - t0%barMS
	// peak gain 1.5% (low 98.5), then close back to 99.6 (+0.4% < 0.5% lock) -> exit
	d.managePosition("XUSDT", []feed.Candle{bar(eb+barMS, 100, 100.2, 98.5, 99.6)}, time.Now())
	if len(d.B.Positions) != 0 || d.B.Trades[0].Reason != "guaranteed_profit" {
		t.Fatalf("expected guaranteed_profit exit, got %+v", d.B.Trades)
	}
}

func TestSettingsMergeClampsAndRejectsUnknown(t *testing.T) {
	d := testDesk(t)
	ns, _, err := d.S.Settings.Merge(map[string]json.RawMessage{"max_leverage": []byte("50"), "max_positions": []byte("9")}, d.C.Caps)
	if err != nil || ns.MaxLeverage != 20 || ns.MaxPositions != 4 {
		t.Fatalf("clamp failed: %+v %v", ns, err)
	}
	if _, _, err := d.S.Settings.Merge(map[string]json.RawMessage{"nope": []byte("1")}, d.C.Caps); err == nil {
		t.Fatal("unknown key must error")
	}
}

func TestIndicatorsAndAggregate(t *testing.T) {
	var cs []feed.Candle
	px := 100.0
	for i := 0; i < 120; i++ {
		px *= 1.002
		b := bar(int64(i)*barMS, px, px*1.001, px*0.999, px)
		b.Volume = 100
		cs = append(cs, b)
	}
	tf := computeTF("5m", cs, IndParams{9, 21, 14, 14, 12, 26, 9}, 40, 3)
	if tf.Trend != "UP" || tf.RSI < 90 || tf.MACD <= 0 || tf.LongScore < 3 {
		t.Fatalf("uptrend misread: %+v", tf)
	}
	if got := aggregate(cs, 15*60*1000, 3); len(got) != 40 {
		t.Fatalf("aggregate bars = %d", len(got))
	}
}

func TestAdverseMovePct(t *testing.T) {
	if g := adverseMovePct(true, 100, 101.5); g != 0 {
		t.Fatalf("favorable long should be 0, got %v", g)
	}
	if g := adverseMovePct(true, 100, 98.5); math.Abs(g-1.5) > 1e-9 {
		t.Fatalf("adverse long: got %v", g)
	}
	if g := adverseMovePct(false, 100, 98.5); g != 0 {
		t.Fatalf("favorable short should be 0, got %v", g)
	}
	if g := adverseMovePct(false, 100, 101.5); math.Abs(g-1.5) > 1e-9 {
		t.Fatalf("adverse short: got %v", g)
	}
}

func TestAppliedSafetyPenaltyScaleAndAdverseOverride(t *testing.T) {
	// Halved when the confirm window did not move against us past 1%.
	if g := appliedSafetyPenalty(15, 0.5, 0.4, 1); math.Abs(g-7.5) > 1e-9 {
		t.Fatalf("halved: got %v", g)
	}
	if g := appliedSafetyPenalty(35, 0.5, 0, 1); math.Abs(g-17.5) > 1e-9 {
		t.Fatalf("halved 35: got %v", g)
	}
	// Full penalty if the move against us already exceeded the 1% threshold.
	if g := appliedSafetyPenalty(15, 0.5, 1.2, 1); g != 15 {
		t.Fatalf("full on adverse: got %v", g)
	}
}

func TestLoosenedGateWouldAcceptPriorRejects(t *testing.T) {
	minConf, scale := 60.0, 0.5
	// STRK 21:55: 74 given, momentum-exhaustion -15 → was 59 < 70; now 66.5 >= 60.
	if got := 74 - appliedSafetyPenalty(15, scale, 0, 1); got < minConf {
		t.Fatalf("STRK should pass: %.1f", got)
	}
	// ALGO 22:19: 82 given, late-entry -25 + wick -10 → was 47 < 70; now 64.5 >= 60.
	if got := 82 - appliedSafetyPenalty(35, scale, 0, 1); got < minConf {
		t.Fatalf("ALGO should pass: %.1f", got)
	}
}

func TestDeskDefaultsOverrideMinConfidenceAndScale(t *testing.T) {
	d := testDesk(t)
	s := DefaultSettings(&Config{Caps: d.C.Caps})
	if s.MinConfidence != 70 || s.SafetyPenaltyScale != 1 {
		t.Fatalf("Palm-derived defaults: min_conf=%v scale=%v", s.MinConfidence, s.SafetyPenaltyScale)
	}
	ns, _, err := s.Merge(map[string]json.RawMessage{
		"min_confidence":       []byte("60"),
		"safety_penalty_scale": []byte("0.5"),
	}, d.C.Caps)
	if err != nil {
		t.Fatal(err)
	}
	if ns.MinConfidence != 60 || ns.SafetyPenaltyScale != 0.5 {
		t.Fatalf("desk override failed: min_conf=%v scale=%v", ns.MinConfidence, ns.SafetyPenaltyScale)
	}
	if d.C.Caps.MaxLeverage != 20 || d.C.Caps.DailyLossPct != 20 || d.C.Caps.MaxDrawdownPct != 40 {
		t.Fatalf("hard caps drifted: %+v", d.C.Caps)
	}
}

func TestTrailingExitOnLiveMarkIsLabelled(t *testing.T) {
	d := testDesk(t)
	d.S.Settings.GuaranteedProfit = false
	t0 := time.Now().UnixMilli() - 10*barMS
	if _, err := d.B.Open("XUSDT", "short", 1000, 100, 5, 105, 0, t0); err != nil {
		t.Fatal(err)
	}
	m := d.meta("XUSDT", d.B.Positions["XUSDT"])
	m.TrailActivate, m.TrailDistance = 3, 2
	d.prem["XUSDT"] = Premium{Mark: 95}
	d.managePosition("XUSDT", nil, time.Now())
	if p := d.B.Positions["XUSDT"]; p == nil || !m.Trailed || p.Stop > 97 {
		t.Fatalf("trail should move the stop to ~96.9, got %+v %+v", p, m)
	}
	d.prem["XUSDT"] = Premium{Mark: 97.5}
	d.managePosition("XUSDT", nil, time.Now())
	if len(d.B.Trades) != 1 || d.B.Trades[0].Reason != "trailing_stop" || d.B.Trades[0].NetPnL <= 0 {
		t.Fatalf("expected profitable trailing_stop exit, got %+v", d.B.Trades)
	}
}

func TestPlainStopStaysStopLoss(t *testing.T) {
	d := testDesk(t)
	t0 := time.Now().UnixMilli() - 10*barMS
	if _, err := d.B.Open("XUSDT", "long", 1000, 100, 5, 95, 0, t0); err != nil {
		t.Fatal(err)
	}
	m := d.meta("XUSDT", d.B.Positions["XUSDT"])
	m.TrailActivate, m.TrailDistance = 3, 2
	d.prem["XUSDT"] = Premium{Mark: 94}
	d.managePosition("XUSDT", nil, time.Now())
	if len(d.B.Trades) != 1 || d.B.Trades[0].Reason != "stop_loss" {
		t.Fatalf("expected stop_loss, got %+v", d.B.Trades)
	}
}
