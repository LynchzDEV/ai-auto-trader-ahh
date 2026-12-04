package grokdesk

import "testing"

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
