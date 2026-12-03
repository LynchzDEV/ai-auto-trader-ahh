package grokdesk

import (
	"encoding/json"
	"io"
	"log"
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
	if len(d.B.Positions) != 0 || d.B.Trades[0].Reason != "stop_loss" || d.B.Trades[0].NetPnL <= 0 {
		t.Fatalf("expected profitable trailing exit, got %+v", d.B.Trades)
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
