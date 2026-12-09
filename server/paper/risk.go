package paper

import (
	"fmt"

	"auto-trader-ahh/decision"
)

// Limits are the hard risk controls applied before an entry is queued.
type Limits struct {
	MaxPositionPct   float64
	MaxOpenPositions int
	DailyLossPct     float64
	MaxLeverage      int
	MinRiskReward    float64
	MinNotional      float64
}

// DefaultLimits is the paper-mode risk budget.
func DefaultLimits() Limits {
	return Limits{
		MaxPositionPct:   25,
		MaxOpenPositions: 2,
		DailyLossPct:     3,
		MaxLeverage:      3,
		MinRiskReward:    1.5,
		MinNotional:      10,
	}
}

// Normalized replaces empty fields with DefaultLimits.
func (l Limits) Normalized() Limits { return l.normalize() }

func (l Limits) normalize() Limits {
	d := DefaultLimits()
	if l.MaxPositionPct <= 0 {
		l.MaxPositionPct = d.MaxPositionPct
	}
	if l.MaxOpenPositions <= 0 {
		l.MaxOpenPositions = d.MaxOpenPositions
	}
	if l.DailyLossPct <= 0 {
		l.DailyLossPct = d.DailyLossPct
	}
	if l.MaxLeverage <= 0 {
		l.MaxLeverage = d.MaxLeverage
	}
	if l.MinRiskReward < 0 {
		l.MinRiskReward = 0
	}
	if l.MinNotional <= 0 {
		l.MinNotional = d.MinNotional
	}
	return l
}

// CheckOpen rejects entries that break a limit. pendingOpens counts orders
// already queued so two symbols cannot both pass the same slot.
func (l Limits) CheckOpen(b *Broker, symbol, side string, notional, entry, stop, take float64, leverage, pendingOpens int) error {
	l = l.normalize()
	if b.Killed {
		return fmt.Errorf("kill switch")
	}
	if b.Halted {
		return fmt.Errorf("daily loss stop")
	}
	if _, ok := b.Positions[symbol]; ok {
		return fmt.Errorf("position already open")
	}
	if len(b.Positions)+pendingOpens >= l.MaxOpenPositions {
		return fmt.Errorf("max open positions (%d)", l.MaxOpenPositions)
	}
	if leverage > l.MaxLeverage {
		return fmt.Errorf("leverage %d exceeds max %d", leverage, l.MaxLeverage)
	}
	eq, _ := b.Equity(b.Marks)
	if eq <= 0 {
		eq = b.Initial
	}
	maxN := eq * l.MaxPositionPct / 100
	if notional > maxN+1e-6 {
		return fmt.Errorf("notional %.2f exceeds max %.2f", notional, maxN)
	}
	if notional < l.MinNotional {
		return fmt.Errorf("notional %.2f below minimum %.2f", notional, l.MinNotional)
	}
	if !rewardOK(side, entry, stop, take, l.MinRiskReward) {
		return fmt.Errorf("risk/reward below %.2f at entry %.4f sl %.4f tp %.4f", l.MinRiskReward, entry, stop, take)
	}
	dec := decision.Decision{
		Symbol:          symbol,
		Action:          decision.ActionOpenLong,
		Leverage:        leverage,
		PositionSizeUSD: notional,
		StopLoss:        stop,
		TakeProfit:      take,
	}
	if side == "short" {
		dec.Action = decision.ActionOpenShort
	}
	// MinRiskReward is left at 0. The legacy validator estimates entry as the
	// midpoint of stop and target, which forces the ratio to 1. The check
	// above uses the actual entry price.
	cfg := l.ValidationConfig(eq)
	cfg.MinRiskReward = 0
	if err := decision.ValidateDecision(&dec, cfg); err != nil {
		return err
	}
	return nil
}

// ValidationConfig maps the limits onto the shared decision validator.
func (l Limits) ValidationConfig(equity float64) *decision.ValidationConfig {
	l = l.normalize()
	ratio := l.MaxPositionPct / 100
	if equity <= 0 {
		equity = 10000
	}
	return &decision.ValidationConfig{
		AccountEquity:     equity,
		BTCETHLeverage:    l.MaxLeverage,
		AltcoinLeverage:   l.MaxLeverage,
		BTCETHPosRatio:    ratio,
		AltcoinPosRatio:   ratio,
		MinPositionBTCETH: l.MinNotional,
		MinPositionAlt:    l.MinNotional,
		MinRiskReward:     0,
	}
}

func rewardOK(side string, entry, stop, take, min float64) bool {
	if min <= 0 {
		// No ratio required, but the stop and target must still sit on the correct sides of the entry.
		if side == "long" {
			return stop > 0 && take > 0 && stop < entry && take > entry
		}
		return stop > 0 && take > 0 && stop > entry && take < entry
	}
	if side == "long" {
		risk := entry - stop
		reward := take - entry
		return risk > 0 && reward > 0 && reward/risk+1e-9 >= min
	}
	risk := stop - entry
	reward := entry - take
	return risk > 0 && reward > 0 && reward/risk+1e-9 >= min
}
