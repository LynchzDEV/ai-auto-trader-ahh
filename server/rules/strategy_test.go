package rules

import (
	"math"
	"testing"

	"auto-trader-ahh/decision"
	"auto-trader-ahh/feed"
)

func TestIndicatorsSanity(t *testing.T) {
	n := 80
	closes := make([]float64, n)
	high := make([]float64, n)
	low := make([]float64, n)
	for i := 0; i < n; i++ {
		closes[i] = 50
		high[i] = 51
		low[i] = 49
	}
	ema := emaSeries(closes, 20)
	if math.Abs(ema[30]-50) > 1e-9 {
		t.Fatalf("ema %v", ema[30])
	}
	up := make([]float64, n)
	for i := 0; i < n; i++ {
		up[i] = float64(i + 1)
	}
	rsi := rsiSeries(up, 14)
	if rsi[20] != 100 {
		t.Fatalf("rsi %v", rsi[20])
	}
	atr := atrSeries(high, low, closes, 14)
	if math.Abs(atr[20]-2) > 0.05 {
		t.Fatalf("atr %v", atr[20])
	}
}

func TestDecideLongAndConsultGate(t *testing.T) {
	snap := Snapshot{
		Ready: true, Regime: "UP", Signal: "long", Price: 100, ATR: 2, RSI: 46, ADX: 30, EMAFast: 99, EMASlow: 95,
	}
	dec := Decide("BTCUSDT", "", 10000, snap, DefaultParams())
	if dec.Action != decision.ActionOpenLong {
		t.Fatal(dec)
	}
	if dec.StopLoss >= dec.TakeProfit || dec.Leverage != 2 {
		t.Fatal(dec)
	}
	risk := 100 - dec.StopLoss
	reward := dec.TakeProfit - 100
	if reward/risk < 1.9 {
		t.Fatalf("rr risk %v reward %v", risk, reward)
	}
	if !ShouldConsult("", snap, "") {
		t.Fatal("entry should consult")
	}
	flat := snap
	flat.Signal = "flat"
	flat.Regime = "UP"
	if ShouldConsult("UP", flat, "") {
		t.Fatal("quiet hold should not consult")
	}
	if !ShouldConsult("UP", flat, "") && ShouldConsult("RANGE", flat, "") == false && flat.Regime == "UP" {
		// regime change from RANGE to UP consults
	}
	if !ShouldConsult("RANGE", flat, "") {
		t.Fatal("regime change should consult")
	}
	held := Decide("BTCUSDT", "long", 10000, Snapshot{Ready: true, Regime: "DOWN", Signal: "flat", Price: 100, ATR: 2}, DefaultParams())
	if held.Action != decision.ActionCloseLong {
		t.Fatal(held)
	}
}

func TestUptrendRegime(t *testing.T) {
	var cs []feed.Candle
	px := 100.0
	for i := 0; i < 180; i++ {
		o := px
		px *= 1.004
		cs = append(cs, feed.Candle{
			OpenTime: int64(i) * 3_600_000,
			Open:     o, High: math.Max(o, px) * 1.001, Low: math.Min(o, px) * 0.999, Close: px, Volume: 10,
		})
	}
	ser := Prepare(cs, DefaultParams())
	snap := ser.At(len(cs) - 1)
	if !snap.Ready || snap.Regime != "UP" {
		t.Fatalf("expected an up regime, got %+v", snap)
	}
}
