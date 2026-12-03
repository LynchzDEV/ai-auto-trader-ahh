package grokdesk

import (
	"encoding/json"
	"fmt"
	"math"
)

// Settings are the live, decision-adjustable knobs. Every value is clamped to Caps.
type Settings struct {
	MaxPositions       int     `json:"max_positions"`
	MaxLeverage        int     `json:"max_leverage"`
	MaxPositionPct     float64 `json:"max_position_pct"` // margin as % of equity
	MaxRiskPerTradePct float64 `json:"max_risk_per_trade_pct"`
	MinConfidence      float64 `json:"min_confidence"`
	MinRiskReward      float64 `json:"min_risk_reward"`
	MinSLPct           float64 `json:"min_sl_pct"`
	MaxSLPct           float64 `json:"max_sl_pct"`
	MinTPPct           float64 `json:"min_tp_pct"`

	GuaranteedProfit bool    `json:"guaranteed_profit"`
	GPUnit           string  `json:"guaranteed_profit_unit"` // "price" (move vs entry) or "roe" (leveraged, original engine)
	GPActivate       float64 `json:"guaranteed_profit_activate_pct"`
	GPMin            float64 `json:"guaranteed_profit_min_pct"`

	NoiseZone     bool    `json:"noise_zone_protection"`
	NoiseLower    float64 `json:"noise_zone_lower_pct"`
	NoiseUpper    float64 `json:"noise_zone_upper_pct"`
	MinHoldMins   float64 `json:"min_hold_before_close_mins"`
	HighConfClose float64 `json:"high_confidence_close_threshold"`

	SignalConfirm     bool    `json:"signal_confirmation"`
	ConfirmDelaySec   int     `json:"signal_confirmation_delay_sec"`
	HighConfThreshold float64 `json:"high_confidence_threshold"`
	PriceStabilityPct float64 `json:"price_stability_check_pct"`

	EntrySafety    bool    `json:"entry_safety_checks"`
	MinEMASpread   float64 `json:"min_ema_spread_pct"`
	MinVolRatioPct float64 `json:"min_volume_ratio_pct"`
	MaxWick        int     `json:"max_wick_rejection_count"`
	ResSupPct      float64 `json:"resistance_support_pct"`
	// SafetyPenaltyScale multiplies entry-safety points subtracted from confidence
	// at confirmation/execution (1 = full Palm penalties, 0.5 = half). Unset (0) means 1.
	SafetyPenaltyScale float64 `json:"safety_penalty_scale"`

	TrailingDefault bool    `json:"default_trailing_stop"`
	TrailActivate   float64 `json:"default_trailing_activate_pct"`
	TrailDistance   float64 `json:"default_trailing_distance_pct"`

	DrawdownCloseThr float64 `json:"drawdown_close_threshold_pct"`
	MinProfitForDD   float64 `json:"min_profit_for_drawdown_roe_pct"`
	MaxHold          bool    `json:"max_hold_duration"`
	MaxHoldMins      float64 `json:"max_hold_duration_mins"`

	StopTradingMins int     `json:"stop_trading_mins"`
	EmergencyOn     bool    `json:"emergency_shutdown"`
	EmergencyMinBal float64 `json:"emergency_min_balance"`
	MinNotional     float64 `json:"min_notional_usd"`
}

func nz(v, d float64) float64 {
	if v == 0 {
		return d
	}
	return v
}

// DefaultSettings builds starting settings from Palm's strategy, within caps.
func DefaultSettings(c *Config) Settings {
	rc := c.Strategy.Config.RiskControl
	s := Settings{
		MaxPositions:       orInt(rc.MaxPositions, 2),
		MaxLeverage:        orInt(rc.MaxLeverage, 20),
		MaxPositionPct:     nz(rc.MaxPositionPercent, 25),
		MaxRiskPerTradePct: 15,
		MinConfidence:      nz(rc.MinConfidence, 70),
		MinRiskReward:      rc.MinRiskRewardRatio,
		MinSLPct:           nz(rc.MinSLPercent, 3),
		MaxSLPct:           nz(rc.MaxSLPercent, 8),
		MinTPPct:           nz(rc.MinTPPercent, 3.5),
		GuaranteedProfit:   rc.EnableGuaranteedProfit,
		GPUnit:             "price",
		GPActivate:         nz(rc.GuaranteedActivatePct, 1),
		GPMin:              nz(rc.GuaranteedMinProfitPct, 0.5),
		NoiseZone:          rc.EnableNoiseZone,
		NoiseLower:         nz(rc.NoiseLower, -1.5),
		NoiseUpper:         nz(rc.NoiseUpper, 1.5),
		MinHoldMins:        nz(rc.MinHoldBeforeClose, 10),
		HighConfClose:      nz(rc.HighConfidenceCloseThr, 95),
		SignalConfirm:      rc.EnableSignalConfirmation,
		ConfirmDelaySec:    orInt(rc.SignalConfirmationDelaySec, 60),
		HighConfThreshold:  nz(rc.HighConfidenceThreshold, 90),
		PriceStabilityPct:  nz(rc.PriceStabilityCheckPct, 0.5),
		EntrySafety:        rc.EnableEntrySafetyChecks,
		SafetyPenaltyScale: 1,
		MinEMASpread:       nz(rc.MinEMASpreadPct, 0.15),
		MinVolRatioPct:     nz(rc.MinVolumeRatioPct, 40),
		MaxWick:            orInt(rc.MaxWickRejectionCount, 4),
		ResSupPct:          nz(rc.ResistanceSupportPct, 1),
		TrailingDefault:    rc.EnableTrailingStop,
		TrailActivate:      nz(rc.TrailingActivatePct, 1.5),
		TrailDistance:      nz(rc.TrailingDistancePct, 0.5),
		DrawdownCloseThr:   nz(rc.DrawdownCloseThreshold, 40),
		MinProfitForDD:     nz(rc.MinProfitForDrawdown, 5),
		MaxHold:            rc.EnableMaxHold,
		MaxHoldMins:        nz(rc.MaxHoldMins, 360),
		StopTradingMins:    orInt(rc.StopTradingMins, 60),
		EmergencyOn:        rc.EnableEmergencyShutdown,
		EmergencyMinBal:    rc.EmergencyMinBalance,
		MinNotional:        nz(rc.MinPositionUSD, 10),
	}
	return s.Clamp(c.Caps)
}

func clampF(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// Clamp forces every setting into its allowed range.
func (s Settings) Clamp(k Caps) Settings {
	if s.MaxPositions < 1 {
		s.MaxPositions = 1
	}
	if s.MaxPositions > k.MaxPositions {
		s.MaxPositions = k.MaxPositions
	}
	if s.MaxLeverage < 1 {
		s.MaxLeverage = 1
	}
	if s.MaxLeverage > k.MaxLeverage {
		s.MaxLeverage = k.MaxLeverage
	}
	s.MaxPositionPct = clampF(s.MaxPositionPct, 1, k.MaxPositionPct)
	s.MaxRiskPerTradePct = clampF(s.MaxRiskPerTradePct, 1, k.MaxRiskPerTradePct)
	s.MinConfidence = clampF(s.MinConfidence, 50, 99)
	s.MinRiskReward = clampF(s.MinRiskReward, 0, 20)
	s.MinSLPct = clampF(s.MinSLPct, k.MinSLPctFloor, 20)
	s.MaxSLPct = clampF(s.MaxSLPct, s.MinSLPct, 20)
	s.MinTPPct = clampF(s.MinTPPct, 0.2, k.MaxTPPct)
	if s.GPUnit != "roe" {
		s.GPUnit = "price"
	}
	s.GPActivate = clampF(s.GPActivate, 0.05, 500)
	s.GPMin = clampF(s.GPMin, -50, s.GPActivate)
	s.ConfirmDelaySec = int(clampF(float64(s.ConfirmDelaySec), 0, 600))
	s.HighConfThreshold = clampF(s.HighConfThreshold, 50, 100)
	s.PriceStabilityPct = clampF(s.PriceStabilityPct, 0.1, 10)
	if s.SafetyPenaltyScale <= 0 {
		s.SafetyPenaltyScale = 1
	}
	s.SafetyPenaltyScale = clampF(s.SafetyPenaltyScale, 0.05, 1)
	s.TrailActivate = clampF(s.TrailActivate, 0, 100)
	s.TrailDistance = clampF(s.TrailDistance, 0.1, 50)
	s.MinHoldMins = clampF(s.MinHoldMins, 0, 1440)
	s.HighConfClose = clampF(s.HighConfClose, 50, 100)
	s.StopTradingMins = int(clampF(float64(s.StopTradingMins), 1, 1440))
	s.MinNotional = clampF(s.MinNotional, 5, 1e6)
	return s
}

// Merge applies a partial JSON object over s and returns the clamped result plus the keys it accepted.
// Unknown keys are an error so typos do not silently do nothing.
func (s Settings) Merge(patch map[string]json.RawMessage, k Caps) (Settings, []string, error) {
	if len(patch) == 0 {
		return s, nil, nil
	}
	known := map[string]bool{}
	raw, _ := json.Marshal(s)
	var cur map[string]json.RawMessage
	_ = json.Unmarshal(raw, &cur)
	for key := range cur {
		known[key] = true
	}
	var keys []string
	for key, val := range patch {
		if !known[key] {
			return s, nil, fmt.Errorf("unknown setting %q", key)
		}
		cur[key] = val
		keys = append(keys, key)
	}
	merged, _ := json.Marshal(cur)
	out := s
	if err := json.Unmarshal(merged, &out); err != nil {
		return s, nil, fmt.Errorf("bad setting value: %w", err)
	}
	return out.Clamp(k), keys, nil
}
