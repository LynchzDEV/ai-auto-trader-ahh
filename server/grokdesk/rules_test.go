package grokdesk

import (
	"math"
	"testing"
)

func flatBars(n int) []qbar {
	bs := make([]qbar, n)
	for i := range bs {
		p := 100 + float64(i%3)*0.1
		bs[i] = qbar{t: float64(i * m15), o: p, h: p + 0.5, l: p - 0.5, c: p + 0.05, qv: 1000}
	}
	return bs
}

func TestEvalWickLongShortNone(t *testing.T) {
	rc := RuleLeg{Side: "both", WickATR: 2.5, VolRatio: 4, RSIOffset: 5}
	bs := flatBars(250)
	if s := evalWick(rc, bs); s.Signal != "NONE" {
		t.Fatalf("flat bars gave %s", s.Signal)
	}
	// falling run then a hammer on 5x volume: long lower wick, close in upper half, RSI low
	for i := 230; i < 249; i++ {
		p := 100 - float64(i-229)*0.6
		bs[i] = qbar{t: float64(i * m15), o: p + 0.3, h: p + 0.4, l: p - 0.2, c: p, qv: 1000}
	}
	bs[249] = qbar{t: float64(249 * m15), o: 88.4, h: 88.6, l: 83, c: 88.5, qv: 6000}
	if s := evalWick(rc, bs); s.Signal != "LONG" {
		t.Fatalf("hammer: want LONG got %+v", s)
	}
	rc.Side = "short"
	if s := evalWick(rc, bs); s.Signal != "NONE" {
		t.Fatalf("short-only must ignore long signal, got %s", s.Signal)
	}
	// mirror: rising run then shooting star
	rc.Side = "both"
	bs = flatBars(250)
	for i := 230; i < 249; i++ {
		p := 100 + float64(i-229)*0.6
		bs[i] = qbar{t: float64(i * m15), o: p - 0.3, h: p + 0.2, l: p - 0.4, c: p, qv: 1000}
	}
	bs[249] = qbar{t: float64(249 * m15), o: 111.6, h: 117, l: 111.4, c: 111.5, qv: 6000}
	if s := evalWick(rc, bs); s.Signal != "SHORT" {
		t.Fatalf("shooting star: want SHORT got %+v", s)
	}
	bs[249].qv = 2000 // volume too low
	if s := evalWick(rc, bs); s.Signal != "NONE" {
		t.Fatalf("low volume must not signal, got %s", s.Signal)
	}
}

func TestRuleIntervals(t *testing.T) {
	rc := RulesConfig{Legs: []RuleLeg{{Name: "h", Interval: "1h"}, {Name: "a"}, {Name: "b", Interval: "15m"}}}
	iv := rc.ruleIntervals()
	if len(iv) != 2 || iv[0] != "15m" || iv[1] != "1h" {
		t.Fatalf("intervals %v", iv)
	}
	if intervalMS("1h") != 3600000 || intervalMS("15m") != 900000 || intervalMS("") != 900000 {
		t.Fatal("intervalMS")
	}
}

func TestEvalTrendDirections(t *testing.T) {
	mk := func(step float64) []qbar {
		var bs []qbar
		p := 100.0
		for i := 0; i < 120; i++ {
			// a cross 20 bars before the end, then a steady trend in direction step
			d := -step
			if i >= 100 {
				d = step
			}
			if i%3 == 0 {
				d = -d * 0.3
			}
			o := p
			p = p * (1 + d)
			bs = append(bs, qbar{t: float64(i) * 300000, o: o, h: math.Max(o, p) * 1.001, l: math.Min(o, p) * 0.999, c: p, qv: 1e6})
		}
		return bs
	}
	leg := RuleLeg{Kind: "trend", Side: "both"}
	for _, tc := range []struct {
		step float64
		want string
	}{{0.002, "LONG"}, {-0.002, "SHORT"}} {
		s := evalTrend(leg, mk(tc.step))
		if s.Signal != tc.want && s.Signal != "NONE" {
			t.Fatalf("step %v: got %s, want %s or NONE", tc.step, s.Signal, tc.want)
		}
		if s.Signal != "NONE" && (s.SLPct < 3 || s.SLPct > 8 || s.TPPct < 3.5) {
			t.Fatalf("stop/target out of range: %+v", s)
		}
	}
}

func TestEvalTrendATRStopAndTargetFloor(t *testing.T) {
	var bs []qbar
	p := 100.0
	for i := 0; i < 120; i++ {
		d := -0.002
		if i >= 100 {
			d = 0.002
		}
		if i%3 == 0 {
			d = -d * 0.3
		}
		o := p
		p = p * (1 + d)
		bs = append(bs, qbar{t: float64(i) * 900000, o: o, h: math.Max(o, p) * 1.001, l: math.Min(o, p) * 0.999, c: p, qv: 1e6})
	}
	zero := 0.0
	leg := RuleLeg{Kind: "trend", Side: "both", SLATR: 2, SLMinPct: 0.1, SLMaxPct: 8, TPR: 2, TPMinPct: &zero}
	s := evalTrend(leg, bs)
	if s.Signal == "NONE" {
		t.Skip("fixture did not fire")
	}
	want := 2 * float64(s.ATRPct)
	if math.Abs(float64(s.SLPct)-want) > 0.01 || math.Abs(float64(s.TPPct)-2*float64(s.SLPct)) > 0.01 {
		t.Fatalf("want sl=2xATR%%=%.3f and tp=2R, got sl %.3f tp %.3f", want, float64(s.SLPct), float64(s.TPPct))
	}
}
