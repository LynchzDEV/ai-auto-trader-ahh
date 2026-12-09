package grokdesk

import (
	"fmt"
	"math"

	"auto-trader-ahh/paper"
)

// RealismConfig makes a PAPER desk fill and size like the real-money live-c runner (pass 43, Dec 8 2026).
// Measured on live-c's real Binance fills Dec 7-8 2026: taker 5 bps on market entries and stop exits, maker 2 bps
// on the reduce-only post-only take-profit limit (fills exactly at the target, only after price trades through),
// stop exits about 25 bps past the trigger on average (5 exits: 0, 1, 11, 30, 86 bps), market entries about the
// signal price on average (8 entries, mean 5.5 bps better, noisy), so entry_slip_bps 0.
// Sizing is the live runner's: notional is scaled to the capital cap once equity is above it (no compounding
// above the cap), margin must fit in the cap minus the 15% free reserve, leverage <= max_leverage, the quantity is
// floored to the lot step, entries below min notional x buffer are skipped and stop/target rounded to the tick,
// all from Binance exchangeInfo. Ignored on a live desk (the runner sizes with the real exchange there).
type RealismConfig struct {
	Enabled        bool    `json:"enabled"`
	TakerFeeBps    float64 `json:"taker_fee_bps"`
	MakerFeeBps    float64 `json:"maker_fee_bps"`
	EntrySlipBps   float64 `json:"entry_slip_bps"`
	StopSlipBps    float64 `json:"stop_slip_bps"`
	ExitSlipBps    float64 `json:"exit_slip_bps"`
	TPThroughBps   float64 `json:"tp_through_bps"`
	ExchangeRules  bool    `json:"exchange_rules"`
	CapitalCapUSDT float64 `json:"capital_cap_usdt"` // 0 = no cap (keeps compounding; used by live-c's mirror sources)
	FreeMarginPct  float64 `json:"free_margin_pct"`
	MaxLeverage    int     `json:"max_leverage"`
	NotionalBuffer float64 `json:"min_notional_buffer"`
	Since          string  `json:"since,omitempty"` // when the desk switched to this model (documentation only)
}

func (r *RealismConfig) normalize() {
	if !r.Enabled {
		return
	}
	if r.TakerFeeBps <= 0 {
		r.TakerFeeBps = 5
	}
	if r.MakerFeeBps <= 0 {
		r.MakerFeeBps = 2
	}
	if r.MaxLeverage <= 0 {
		r.MaxLeverage = LiveHardMaxLeverage
	}
	if r.FreeMarginPct < liveHardFreeMarginPct {
		r.FreeMarginPct = liveHardFreeMarginPct
	}
	if r.NotionalBuffer < 1 {
		r.NotionalBuffer = 1.02
	}
}

// brokerModel is the broker fill model for this config (nil when off).
func (r RealismConfig) brokerModel() *paper.Realism {
	if !r.Enabled {
		return nil
	}
	return &paper.Realism{TakerRate: r.TakerFeeBps / 1e4, MakerRate: r.MakerFeeBps / 1e4,
		EntrySlip: r.EntrySlipBps / 1e4, StopSlip: r.StopSlipBps / 1e4, ExitSlip: r.ExitSlipBps / 1e4}
}

// applyRealism wires the fill model into the broker (paper desks only).
func (d *Desk) applyRealism() {
	if d.C.Live.Enabled || !d.C.Realism.Enabled {
		return
	}
	d.B.Real = d.C.Realism.brokerModel()
	d.B.TakeThrough = d.C.Realism.TPThroughBps / 1e4
	r := d.C.Realism
	d.logf("paper realism on (live-c model): taker %.1f / maker %.1f bps, entry slip %.1f, stop slip %.1f, exit slip %.1f, tp through %.1f bps, exchange rules %v, cap %.2f, free margin %.0f%%, max lev %d",
		r.TakerFeeBps, r.MakerFeeBps, r.EntrySlipBps, r.StopSlipBps, r.ExitSlipBps, r.TPThroughBps, r.ExchangeRules, r.CapitalCapUSDT, r.FreeMarginPct, r.MaxLeverage)
}

// realPlan is the live runner's planCore without the exchange: same cap scaling, margin budget, leverage fit,
// lot/min-notional rounding and tick rounding. The returned notional is qty x mark of the floored quantity.
type realFit struct {
	Notional   float64
	Lev        int
	Stop, Take float64
	Note       string
}

func realPlan(rc RealismConfig, r SymRules, eq, used, notional, mark float64, lev int, side string, stop, take float64) (realFit, error) {
	if eq <= 0 || mark <= 0 {
		return realFit{}, fmt.Errorf("equity or mark is not positive")
	}
	capEq := eq
	if rc.CapitalCapUSDT > 0 && rc.CapitalCapUSDT < capEq {
		capEq = rc.CapitalCapUSDT
	}
	note := ""
	if eq > capEq {
		notional *= capEq / eq
		note = fmt.Sprintf("sized on the %.2f cap, not equity %.2f", capEq, eq)
	}
	maxLev := rc.MaxLeverage
	if lev > maxLev {
		lev = maxLev
	}
	if lev < 1 {
		lev = 1
	}
	remain := marginBudget(capEq, rc.FreeMarginPct) - used
	fit, serr := fitMargin(notional, mark, lev, maxLev, remain, r.MinNotional, r.MinQty, r.MaxQty, r.Step, rc.TakerFeeBps/1e4, rc.NotionalBuffer)
	if serr != nil {
		return realFit{}, serr
	}
	if fit.Note != "" {
		note = joinNote(note, fit.Note)
	}
	if r.Tick > 0 {
		stop = math.Round(stop/r.Tick) * r.Tick
		if take > 0 {
			take = math.Round(take/r.Tick) * r.Tick
		}
	}
	long := side == "long"
	if (long && stop >= mark) || (!long && stop <= mark) {
		return realFit{}, fmt.Errorf("stop %.8g is on the wrong side of mark %.8g after tick rounding", stop, mark)
	}
	if take > 0 && ((long && take <= mark) || (!long && take >= mark)) {
		take = 0
	}
	return realFit{Notional: fit.Notional, Lev: fit.Lev, Stop: stop, Take: take, Note: note}, nil
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "; " + b
}

// realEntry sizes a paper entry with realPlan; ok=false with an error means the live runner would skip it too.
func (d *Desk) realEntry(sym, side string, eq, notional, mark float64, lev int, stop, take float64) (realFit, error) {
	rc := d.C.Realism
	var r SymRules
	if rc.ExchangeRules {
		var ok bool
		if r, ok = symRulesCached(sym); !ok {
			return realFit{}, skip(SkipTestnetSymbol, "%s has no Binance exchange rules in the universe file", sym)
		}
	}
	used := 0.0
	for _, p := range d.B.Positions {
		used += p.Margin
	}
	return realPlan(rc, r, eq, used, notional, mark, lev, side, stop, take)
}
