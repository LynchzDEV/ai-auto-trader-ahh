package grokdesk

import (
	"fmt"
	"math"
)

// Warn is one entry-safety finding. Penalty points come off the decision's confidence.
type Warn struct {
	Filter  string  `json:"filter"`
	Message string  `json:"message"`
	Penalty float64 `json:"penalty"`
}

// SafetyView is the previewed penalty for one direction.
type SafetyView struct {
	Penalty  float64 `json:"penalty"`
	Warnings []Warn  `json:"warnings"`
}

// entrySafety ports the original engine's entry checks (late entry, weak trend, trend mismatch,
// exhaustion, wick rejection, weak volume, resistance/support FOMO, RSI extreme, OI reversal/crowding).
func entrySafety(long bool, tf *TF, oi *OIInfo, price float64, s Settings) SafetyView {
	v := SafetyView{}
	if tf == nil || tf.Bars == 0 {
		return v
	}
	add := func(f, m string, p float64) {
		v.Warnings = append(v.Warnings, Warn{f, m, p})
		v.Penalty += p
	}
	ema9, ema21 := float64(tf.EMA9), float64(tf.EMA21)
	if ema9 > 0 {
		ext := (price - ema9) / ema9 * 100
		if !long {
			ext = -ext
		}
		if ext > 1.5 {
			add("late-entry", fmt.Sprintf("price extended %.2f%% beyond EMA9 in trade direction (chasing)", ext), 25)
		}
		pe := (price - ema9) / ema9 * 100
		if long && pe > 1.0 && tf.MACDHist < 0 {
			add("momentum-exhaustion", fmt.Sprintf("%.2f%% above EMA9 with negative MACD hist", pe), 15)
		}
		if !long && pe < -1.0 && tf.MACDHist > 0 {
			add("momentum-exhaustion", fmt.Sprintf("%.2f%% below EMA9 with positive MACD hist", -pe), 15)
		}
	}
	spread := 0.0
	if ema21 > 0 {
		spread = (ema9 - ema21) / ema21 * 100
	}
	if math.Abs(spread) < s.MinEMASpread {
		add("weak-trend", fmt.Sprintf("EMA spread %.2f%% < %.2f%%", math.Abs(spread), s.MinEMASpread), 10)
	}
	if long && spread < 0 {
		add("trend-mismatch", "LONG but EMA9 < EMA21", 15)
	}
	if !long && spread > 0 {
		add("trend-mismatch", "SHORT but EMA9 > EMA21", 15)
	}
	if long && tf.WickUp5 >= s.MaxWick {
		add("wick-rejection", fmt.Sprintf("%d of last 5 candles with upper wick rejection", tf.WickUp5), 10)
	}
	if !long && tf.WickDown5 >= s.MaxWick {
		add("wick-rejection", fmt.Sprintf("%d of last 5 candles with lower wick rejection", tf.WickDown5), 10)
	}
	if tf.VolRatioPct > 0 && float64(tf.VolRatioPct) < s.MinVolRatioPct {
		add("weak-volume", fmt.Sprintf("last candle volume %.0f%% of median (< %.0f%%)", float64(tf.VolRatioPct), s.MinVolRatioPct), 5)
	}
	hi, lo := float64(tf.High40), float64(tf.Low40)
	if long && hi > 0 && price < hi && price >= hi*(1-s.ResSupPct/100) {
		add("resistance-fomo", fmt.Sprintf("within %.1f%% of 40-bar high", s.ResSupPct), 15)
	}
	if !long && lo > 0 && price > lo && price <= lo*(1+s.ResSupPct/100) {
		add("support-fomo", fmt.Sprintf("within %.1f%% of 40-bar low", s.ResSupPct), 15)
	}
	if long && tf.RSI > 75 {
		add("rsi-overbought", fmt.Sprintf("RSI %.1f > 75", float64(tf.RSI)), 10)
	}
	if !long && tf.RSI < 25 && tf.RSI > 0 {
		add("rsi-oversold", fmt.Sprintf("RSI %.1f < 25", float64(tf.RSI)), 10)
	}
	if oi != nil {
		if long && oi.Signal == "SHORT_COVERING" && oi.Change1hPct < -2 {
			add("oi-reversal", fmt.Sprintf("price up but OI %.1f%% (short covering)", float64(oi.Change1hPct)), 10)
		}
		if !long && oi.Signal == "LONG_LIQUIDATION" && oi.Change1hPct < -2 {
			add("oi-reversal", fmt.Sprintf("price down but OI %.1f%% (long capitulation)", float64(oi.Change1hPct)), 10)
		}
	}
	return v
}

// adverseMovePct is the percent the mark moved against the trade from ref (0 if flat or favorable).
func adverseMovePct(long bool, ref, mark float64) float64 {
	if ref <= 0 || mark <= 0 {
		return 0
	}
	if long {
		if mark >= ref {
			return 0
		}
		return (ref - mark) / ref * 100
	}
	if mark <= ref {
		return 0
	}
	return (mark - ref) / ref * 100
}

// appliedSafetyPenalty scales entry-safety points. Full raw penalty is used only when
// the confirmation-window move against the trade already exceeded the stability threshold.
func appliedSafetyPenalty(raw, scale, adverse, adverseThr float64) float64 {
	if adverseThr > 0 && adverse > adverseThr {
		return raw
	}
	if scale <= 0 {
		scale = 1
	}
	if scale > 1 {
		scale = 1
	}
	return raw * scale
}
