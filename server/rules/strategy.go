// Package rules is the deterministic decision path shared by paper trading and backtests.
package rules

import (
	"fmt"

	"auto-trader-ahh/decision"
	"auto-trader-ahh/feed"
)

// Params are the trend-pullback rules. Zero values are replaced by DefaultParams.
type Params struct {
	EMAFast     int     `json:"ema_fast"`
	EMASlow     int     `json:"ema_slow"`
	RSIPeriod   int     `json:"rsi_period"`
	ATRPeriod   int     `json:"atr_period"`
	ADXPeriod   int     `json:"adx_period"`
	ADXMin      float64 `json:"adx_min"`
	RSILong     float64 `json:"rsi_long_reclaim"`
	RSIShort    float64 `json:"rsi_short_reclaim"`
	ATRStopMult float64 `json:"atr_stop_mult"`
	ATRTakeMult float64 `json:"atr_take_mult"`
	Leverage    int     `json:"leverage"`
	PositionPct float64 `json:"position_pct"`
}

// DefaultParams is the fixed rules-only configuration used for the headline backtest.
func DefaultParams() Params {
	return Params{
		EMAFast:     20,
		EMASlow:     50,
		RSIPeriod:   14,
		ATRPeriod:   14,
		ADXPeriod:   14,
		ADXMin:      22,
		RSILong:     45,
		RSIShort:    55,
		ATRStopMult: 2,
		ATRTakeMult: 4,
		Leverage:    2,
		PositionPct: 25,
	}
}

// Normalize fills zeros from DefaultParams.
func (p Params) Normalize() Params {
	d := DefaultParams()
	if p.EMAFast <= 0 {
		p.EMAFast = d.EMAFast
	}
	if p.EMASlow <= 0 {
		p.EMASlow = d.EMASlow
	}
	if p.EMASlow <= p.EMAFast {
		p.EMASlow = p.EMAFast + 1
	}
	if p.RSIPeriod <= 0 {
		p.RSIPeriod = d.RSIPeriod
	}
	if p.ATRPeriod <= 0 {
		p.ATRPeriod = d.ATRPeriod
	}
	if p.ADXPeriod <= 0 {
		p.ADXPeriod = d.ADXPeriod
	}
	if p.ADXMin <= 0 {
		p.ADXMin = d.ADXMin
	}
	if p.RSILong <= 0 {
		p.RSILong = d.RSILong
	}
	if p.RSIShort <= 0 {
		p.RSIShort = d.RSIShort
	}
	if p.ATRStopMult <= 0 {
		p.ATRStopMult = d.ATRStopMult
	}
	if p.ATRTakeMult <= 0 {
		p.ATRTakeMult = d.ATRTakeMult
	}
	if p.Leverage <= 0 {
		p.Leverage = d.Leverage
	}
	if p.PositionPct <= 0 {
		p.PositionPct = d.PositionPct
	}
	return p
}

// Snapshot is the indicator state at one closed bar.
type Snapshot struct {
	Index   int
	Ready   bool
	Regime  string // UP, DOWN, RANGE
	Signal  string // long, short, flat
	Price   float64
	ATR     float64
	RSI     float64
	ADX     float64
	EMAFast float64
	EMASlow float64
}

// Series holds precomputed indicators for one symbol.
type Series struct {
	Candles []feed.Candle
	EMAFast []float64
	EMASlow []float64
	RSI     []float64
	ATR     []float64
	ADX     []float64
	Params  Params
}

// Prepare computes indicators once so the replay loop is O(1) per bar.
func Prepare(candles []feed.Candle, p Params) Series {
	p = p.Normalize()
	n := len(candles)
	closes := make([]float64, n)
	highs := make([]float64, n)
	lows := make([]float64, n)
	for i, c := range candles {
		closes[i] = c.Close
		highs[i] = c.High
		lows[i] = c.Low
	}
	return Series{
		Candles: candles,
		EMAFast: emaSeries(closes, p.EMAFast),
		EMASlow: emaSeries(closes, p.EMASlow),
		RSI:     rsiSeries(closes, p.RSIPeriod),
		ATR:     atrSeries(highs, lows, closes, p.ATRPeriod),
		ADX:     adxSeries(highs, lows, closes, p.ADXPeriod),
		Params:  p,
	}
}

// At returns the snapshot for bar i. Ready is false until every indicator exists.
func (s Series) At(i int) Snapshot {
	snap := Snapshot{Index: i, Regime: "RANGE", Signal: "flat"}
	if i < 1 || i >= len(s.Candles) {
		return snap
	}
	p := s.Params
	need := p.EMASlow
	if p.ADXPeriod*2 > need {
		need = p.ADXPeriod * 2
	}
	if i < need || s.EMAFast[i] == 0 || s.EMASlow[i] == 0 || s.ATR[i] <= 0 {
		return snap
	}
	price := s.Candles[i].Close
	snap.Ready = true
	snap.Price = price
	snap.ATR = s.ATR[i]
	snap.RSI = s.RSI[i]
	snap.ADX = s.ADX[i]
	snap.EMAFast = s.EMAFast[i]
	snap.EMASlow = s.EMASlow[i]
	spread := 0.0
	if price > 0 {
		spread = abs(s.EMAFast[i]-s.EMASlow[i]) / price
	}
	switch {
	case s.ADX[i] < p.ADXMin || spread < 0.001:
		snap.Regime = "RANGE"
	case s.EMAFast[i] > s.EMASlow[i]:
		snap.Regime = "UP"
	default:
		snap.Regime = "DOWN"
	}
	prevRSI := s.RSI[i-1]
	if snap.Regime == "UP" && price > s.EMASlow[i] && price > s.EMAFast[i] && prevRSI < p.RSILong && s.RSI[i] >= p.RSILong {
		snap.Signal = "long"
	}
	if snap.Regime == "DOWN" && price < s.EMASlow[i] && price < s.EMAFast[i] && prevRSI > p.RSIShort && s.RSI[i] <= p.RSIShort {
		snap.Signal = "short"
	}
	return snap
}

// holdReason is a constant so the backtest hot path does not format a string
// on the vast majority of bars, which are holds.
const holdReason = "rules: hold"

// Decide turns a snapshot plus the current position into one decision.
// posSide is "", "long", or "short". equity is mark-to-market equity.
func Decide(symbol, posSide string, equity float64, snap Snapshot, p Params) decision.Decision {
	return eval(symbol, posSide, equity, snap, p.Normalize())
}

// Eval is Decide for a caller that already normalized params.
// Hold decisions reuse one reason string. Entries and exits still describe themselves.
func Eval(symbol, posSide string, equity float64, snap Snapshot, p Params) decision.Decision {
	return eval(symbol, posSide, equity, snap, p)
}

func eval(symbol, posSide string, equity float64, snap Snapshot, p Params) decision.Decision {
	hold := decision.Decision{
		Symbol:    symbol,
		Action:    decision.ActionHold,
		Reasoning: holdReason,
	}
	if !snap.Ready {
		hold.Reasoning = "rules: indicators not ready"
		return hold
	}
	if posSide == "long" && (snap.Regime == "DOWN" || snap.Signal == "short") {
		return decision.Decision{
			Symbol:    symbol,
			Action:    decision.ActionCloseLong,
			Reasoning: fmt.Sprintf("rules: exit long regime=%s signal=%s", snap.Regime, snap.Signal),
		}
	}
	if posSide == "short" && (snap.Regime == "UP" || snap.Signal == "long") {
		return decision.Decision{
			Symbol:    symbol,
			Action:    decision.ActionCloseShort,
			Reasoning: fmt.Sprintf("rules: exit short regime=%s signal=%s", snap.Regime, snap.Signal),
		}
	}
	if posSide != "" || (snap.Signal != "long" && snap.Signal != "short") {
		return hold
	}
	notional := equity * p.PositionPct / 100
	if notional <= 0 || snap.ATR <= 0 || snap.Price <= 0 {
		return hold
	}
	stopDist := snap.ATR * p.ATRStopMult
	takeDist := snap.ATR * p.ATRTakeMult
	dec := decision.Decision{
		Symbol:          symbol,
		Leverage:        p.Leverage,
		PositionSizeUSD: notional,
		Confidence:      60,
	}
	if snap.Signal == "long" {
		dec.Action = decision.ActionOpenLong
		dec.StopLoss = snap.Price - stopDist
		dec.TakeProfit = snap.Price + takeDist
		dec.Reasoning = fmt.Sprintf("rules: long reclaim rsi %.1f adx %.1f", snap.RSI, snap.ADX)
		if dec.StopLoss <= 0 {
			return hold
		}
		return dec
	}
	dec.Action = decision.ActionOpenShort
	dec.StopLoss = snap.Price + stopDist
	dec.TakeProfit = snap.Price - takeDist
	dec.Reasoning = fmt.Sprintf("rules: short reclaim rsi %.1f adx %.1f", snap.RSI, snap.ADX)
	if dec.TakeProfit <= 0 {
		return hold
	}
	return dec
}

// ShouldConsult reports whether an LLM call is warranted.
// Entries and regime changes qualify. A quiet hold does not.
func ShouldConsult(prevRegime string, snap Snapshot, posSide string) bool {
	if !snap.Ready {
		return false
	}
	if posSide == "" && (snap.Signal == "long" || snap.Signal == "short") {
		return true
	}
	if prevRegime != "" && snap.Regime != prevRegime {
		return true
	}
	return false
}

// Grid is the small walk-forward search. Take distance stays twice the stop.
func Grid(base Params) []Params {
	base = base.Normalize()
	var out []Params
	for _, adx := range []float64{18, 22, 28} {
		for _, stop := range []float64{1.5, 2, 2.5} {
			p := base
			p.ADXMin = adx
			p.ATRStopMult = stop
			p.ATRTakeMult = stop * 2
			out = append(out, p)
		}
	}
	return out
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
