package grokdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RuleLeg is one wick-reversal rule. On the just-closed 15m bar of a scanner top-N symbol, a lower wick
// >= wick_atr x ATR14 on >= vol_ratio x the 20-bar average quote volume, RSI14 <= 50-rsi_offset and a close
// in the upper half of the bar is a LONG (mirror for SHORT). SL = sl_atr x ATR14 (clamped by settings),
// TP = rr x SL (0 = none), optional trailing stop that activates at trail_act_r x SL with distance
// trail_dist_r x SL, closed after hold_mins.
type RuleLeg struct {
	Name       string  `json:"name"`
	Side       string  `json:"side"` // both | long | short
	WickATR    float64 `json:"wick_atr"`
	VolRatio   float64 `json:"vol_ratio"`
	RSIOffset  float64 `json:"rsi_offset"`
	SLATR      float64 `json:"sl_atr"`
	RR         float64 `json:"rr"`
	TrailActR  float64 `json:"trail_act_r"`
	TrailDistR float64 `json:"trail_dist_r"`
	HoldMins   float64 `json:"hold_mins"`
	// Interval is the bar the leg runs on: "15m" (default) or "1h". Legs on the same interval share one scan.
	Interval string `json:"interval,omitempty"`
	// RiskPct overrides rules.risk_pct for this leg (percent of equity lost at the stop). 0 = rules.risk_pct.
	RiskPct float64 `json:"risk_pct,omitempty"`
	// MinBars overrides rules.min_bars for this leg. 0 = rules.min_bars.
	MinBars int `json:"min_bars,omitempty"`
	// TopN overrides rules.top_n for this leg (the leg only trades coins ranked 1..TopN by the scanner).
	TopN int `json:"top_n,omitempty"`
	// Kind selects the entry rule: "" or "wick" (wick fade, the fields above), or "trend"
	// (EMA9/21 + RSI + MACD trend entry from Palm's old 5m strategy, see hf/STRATEGY.md).
	Kind string `json:"kind,omitempty"`
	// trend-leg parameters (defaults in evalTrend)
	MaxCrossBars int     `json:"max_cross_bars,omitempty"` // EMA9/21 cross at most this many bars ago (early/mid move)
	ExtATR       float64 `json:"ext_atr,omitempty"`        // skip when |close-EMA21| > ExtATR*ATR (exhausted)
	SwingBars    int     `json:"swing_bars,omitempty"`     // stop beyond the swing low/high of the last N bars
	SLMinPct     float64 `json:"sl_min_pct,omitempty"`
	SLMaxPct     float64 `json:"sl_max_pct,omitempty"`
	TPR          float64 `json:"tp_r,omitempty"` // target in R
	// TPMinPct is the trend leg's minimum target in price % (nil = 3.5, the original floor; 0 = no floor).
	TPMinPct     *float64 `json:"tp_min_pct,omitempty"`
	TrailActPct  float64  `json:"trail_act_pct,omitempty"`  // trailing activation, % move in favour
	TrailDistPct float64  `json:"trail_dist_pct,omitempty"` // trailing distance, % from the best price
}

// RulesConfig is the mechanical entry engine that runs inside the desk at each 15m bar close
// (see grok-desk/STRATEGY.md and grok-desk/research/). Legs are tried in order; the first that fires wins.
type RulesConfig struct {
	Enabled      bool      `json:"enabled"`
	Name         string    `json:"name"`
	RiskPct      float64   `json:"risk_pct"`
	MaxMarginPct float64   `json:"max_margin_pct"`
	MinBars      int       `json:"min_bars"`
	TopN         int       `json:"top_n"`
	Legs         []RuleLeg `json:"legs"`
	// MaxOpen caps open rule positions per interval, e.g. {"15m":4,"1h":4}. Missing = no per-interval cap
	// (the desk-wide max_positions still applies).
	MaxOpen map[string]int `json:"max_open,omitempty"`
	// StaleSecs is how late after a bar close a scan may still trade, per interval. Defaults: 15m 330, 1h 330.
	StaleSecs map[string]int `json:"stale_secs,omitempty"`
	// ScanAtClose refreshes the scanner ranking at every 15m close right before the rules run.
	ScanAtClose bool `json:"scan_at_close,omitempty"`
	// BTCTrend scales risk by BTC's trailing return (AT-22). nil / enabled=false = no change.
	BTCTrend *BTCTrendSize `json:"btc_trend_size,omitempty"`
	// Roll is the native desk6 minute wick fade (roll.go). nil / enabled=false = off.
	Roll *RollConfig `json:"roll,omitempty"`
	// MinLeverage is a leverage floor for rule entries (paper hf20x desk). 0 = off (every existing desk).
	// The margin stays what the risk-based sizing would use; leverage is raised to the floor (capped by
	// max_leverage), so the position is margin x leverage and P/L scales with the leverage.
	MinLeverage int `json:"min_leverage,omitempty"`
}

// ruleSizing returns the leverage and margin (% of equity) of a rule entry. Risk-based: notional
// eq*risk/sl, leverage just high enough to keep margin within min(maxMarginPct, maxPosPct), clamped to
// [1, maxLev]. With minLev > 0 the margin is kept and the leverage is raised to at least minLev
// (still capped by maxLev), so notional = margin x leverage.
func ruleSizing(eq, risk, sl, maxMarginPct, maxPosPct float64, maxLev, minLev int) (int, float64) {
	notional := eq * risk / sl
	maxMargin := eq * math.Min(maxMarginPct, maxPosPct) / 100
	lev := int(math.Ceil(notional / maxMargin))
	if lev < 1 {
		lev = 1
	}
	if lev > maxLev {
		lev = maxLev
	}
	size := math.Min(notional/float64(lev)/eq*100, maxPosPct)
	if minLev > 0 && lev < minLev {
		lev = minLev
		if lev > maxLev {
			lev = maxLev
		}
	}
	return lev, size
}

// ruleIntervals lists the intervals used by the legs, 15m first.
func (rc RulesConfig) ruleIntervals() []string {
	var out []string
	seen := map[string]bool{}
	for _, iv := range []string{"5m", "15m", "1h"} {
		for _, l := range rc.Legs {
			if legInterval(l) == iv && !seen[iv] {
				seen[iv] = true
				out = append(out, iv)
			}
		}
	}
	return out
}

func legInterval(l RuleLeg) string {
	if l.Interval == "" {
		return "15m"
	}
	return l.Interval
}

func intervalMS(iv string) int64 {
	if iv == "1h" {
		return h1
	}
	if iv == "5m" {
		return 5 * 60 * 1000
	}
	return m15
}

// RuleSignal is one symbol's evaluation on the last closed 15m bar.
type RuleSignal struct {
	Symbol   string `json:"symbol"`
	BarOpen  string `json:"bar_open"`
	Close    F      `json:"close"`
	ATRPct   F      `json:"atr_pct"`
	RSI      F      `json:"rsi"`
	VolRatio F      `json:"vol_ratio"`
	LowWick  F      `json:"lower_wick_atr"`
	UpWick   F      `json:"upper_wick_atr"`
	ClosePos F      `json:"close_pos"` // (c-l)/(h-l)
	Signal   string `json:"signal"`    // LONG SHORT NONE
	Leg      string `json:"leg,omitempty"`
	TrailAct F      `json:"trail_activate_pct,omitempty"`
	TrailDst F      `json:"trail_distance_pct,omitempty"`
	HoldMins F      `json:"hold_mins,omitempty"`
	SLPct    F      `json:"sl_pct,omitempty"`
	TPPct    F      `json:"tp_pct,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
	Interval string `json:"interval,omitempty"`
	RiskPct  F      `json:"risk_pct,omitempty"`
	Error    string `json:"error,omitempty"`
	Source   string `json:"source,omitempty"`
}

// RulesState is persisted in state.json.
// The 15m scan keeps the original fields; other intervals live in ByInterval.
type RulesState struct {
	LastBarClose int64                    `json:"last_bar_close_ms"`
	ScannedAt    string                   `json:"scanned_at"`
	Signals      []RuleSignal             `json:"signals"`
	ByInterval   map[string]*RulesTFState `json:"by_interval,omitempty"`
}

// RulesTFState is the scan state of one non-15m interval.
type RulesTFState struct {
	LastBarClose int64        `json:"last_bar_close_ms"`
	ScannedAt    string       `json:"scanned_at"`
	Signals      []RuleSignal `json:"signals"`
}

const (
	m15 = 15 * 60 * 1000
	h1  = 60 * 60 * 1000
)

type qbar struct{ t, o, h, l, c, qv float64 }

// klines15q returns 15m bars with quote volume: Binance first (one attempt, no retry storm while
// rate-limited), Gate.io as the fallback (its "sum" field is quote volume in USDT).
func (d *Desk) klines15q(ctx context.Context, sym string, limit int) ([]qbar, string, error) {
	return d.klinesQ(ctx, sym, "15m", limit)
}

// klinesQ is klines15q for any interval ("15m", "1h").
func (d *Desk) klinesQ(ctx context.Context, sym, interval string, limit int) ([]qbar, string, error) {
	// Signals were researched on Binance candles, and Gate wicks/volume differ (vol_ratio corr ~0.8),
	// so the rule always retries Binance (rotating IPs: a single 418 is common) before falling back.
	var berr error
	{
		var raw [][]json.RawMessage
		q := url.Values{"symbol": {sym}, "interval": {interval}, "limit": {strconv.Itoa(limit)}}
		b := &Market{Base: d.M.Base, HTTP: d.M.HTTP, Tries: 4}
		if berr = b.get(ctx, "/fapi/v1/klines", q, &raw); berr == nil {
			out := make([]qbar, 0, len(raw))
			for _, r := range raw {
				if len(r) < 8 {
					continue
				}
				var t int64
				_ = json.Unmarshal(r[0], &t)
				f := func(i int) float64 {
					var s string
					_ = json.Unmarshal(r[i], &s)
					v, _ := strconv.ParseFloat(s, 64)
					return v
				}
				out = append(out, qbar{float64(t), f(1), f(2), f(3), f(4), f(7)})
			}
			return out, "binance", nil
		}
		if se, ok := berr.(*StatusError); ok && se.Code == 400 {
			return nil, "", berr
		}
		d.M.binFailed()
	}
	cs, gerr := d.M.gateKlines(ctx, sym, interval, limit)
	if gerr != nil {
		return nil, "", fmt.Errorf("binance: %v; gate: %v", berr, gerr)
	}
	out := make([]qbar, 0, len(cs))
	for _, c := range cs {
		out = append(out, qbar{float64(c.OpenTime), c.Open, c.High, c.Low, c.Close, c.Volume})
	}
	return out, "gate", nil
}

// evalWick computes the signal on the last bar of bs (all closed, consecutive).
func evalWick(rc RuleLeg, bs []qbar) RuleSignal {
	n := len(bs)
	h, l, c := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, b := range bs {
		h[i], l[i], c[i] = b.h, b.l, b.c
	}
	atr := atrWilder(h, l, c, 14)[n-1]
	rsi := rsiWilder(c, 14)[n-1]
	vma := 0.0
	for i := n - 21; i < n-1; i++ {
		vma += bs[i].qv
	}
	vma /= 20
	b := bs[n-1]
	lw := math.Min(b.o, b.c) - b.l
	uw := b.h - math.Max(b.o, b.c)
	rng := math.Max(b.h-b.l, 1e-12)
	vr := b.qv / math.Max(vma, 1)
	s := RuleSignal{BarOpen: time.UnixMilli(int64(b.t)).UTC().Format(time.RFC3339), Close: F(b.c), RSI: F(round(rsi, 2)),
		VolRatio: F(round(vr, 2)), ClosePos: F(round((b.c-b.l)/rng, 3)), Signal: "NONE"}
	if atr > 0 && b.c > 0 {
		s.ATRPct, s.LowWick, s.UpWick = F(round(atr/b.c*100, 4)), F(round(lw/atr, 2)), F(round(uw/atr, 2))
	}
	if atr <= 0 {
		return s
	}
	long := lw >= rc.WickATR*atr && vr >= rc.VolRatio && rsi <= 50-rc.RSIOffset && b.c >= b.l+0.5*(b.h-b.l)
	short := uw >= rc.WickATR*atr && vr >= rc.VolRatio && rsi >= 50+rc.RSIOffset && b.c <= b.h-0.5*(b.h-b.l)
	if rc.Side == "long" {
		short = false
	}
	if rc.Side == "short" {
		long = false
	}
	switch {
	case long && !short:
		s.Signal = "LONG"
	case short && !long:
		s.Signal = "SHORT"
	}
	return s
}

// evalTrend is the deterministic version of Palm's old 5m "score 4/4" trend entry (research/overhaul/r5/old.py,
// types "s"): EMA9 vs EMA21 trend, close on the trend side of EMA9, RSI 50-75 (longs) / 25-50 (shorts),
// MACD histogram in the trend direction, EMA cross at most MaxCrossBars ago, not exhausted, volume >= 0.4x.
// Stop beyond the SwingBars swing (or SLATR x ATR when set), clamped to [SLMinPct, SLMaxPct]; target TPR x stop
// (floored at TPMinPct, default 3.5%); optional fixed-% trailing.
func evalTrend(rc RuleLeg, bs []qbar) RuleSignal {
	n := len(bs)
	h, l, c := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, b := range bs {
		h[i], l[i], c[i] = b.h, b.l, b.c
	}
	def := func(v, d float64) float64 {
		if v > 0 {
			return v
		}
		return d
	}
	maxCross := rc.MaxCrossBars
	if maxCross <= 0 {
		maxCross = 36
	}
	swing := rc.SwingBars
	if swing <= 0 {
		swing = 10
	}
	e9, e21 := emaSeries(c, 9), emaSeries(c, 21)
	_, _, hist := macdSeries(c, 12, 26, 9)
	atr := atrWilder(h, l, c, 14)[n-1]
	rsi := rsiWilder(c, 14)[n-1]
	vma := 0.0
	for i := n - 21; i < n-1; i++ {
		vma += bs[i].qv
	}
	vma /= 20
	b := bs[n-1]
	vr := b.qv / math.Max(vma, 1)
	s := RuleSignal{BarOpen: time.UnixMilli(int64(b.t)).UTC().Format(time.RFC3339), Close: F(b.c), RSI: F(round(rsi, 2)),
		VolRatio: F(round(vr, 2)), Signal: "NONE"}
	if atr <= 0 || b.c <= 0 || n < 60 {
		return s
	}
	s.ATRPct = F(round(atr/b.c*100, 4))
	up := e9[n-1] > e21[n-1]
	cross := 0
	for i := n - 1; i > 21 && (e9[i] > e21[i]) == (e9[i-1] > e21[i-1]); i-- {
		cross++
	}
	ext := math.Abs(b.c-e21[n-1]) / atr
	ok := cross <= maxCross && ext <= def(rc.ExtATR, 5) && vr >= 0.4
	long := ok && up && b.c > e9[n-1] && rsi > 50 && rsi < 75 && hist[n-1] > 0
	short := ok && !up && b.c < e9[n-1] && rsi < 50 && rsi > 25 && hist[n-1] < 0
	if rc.Side == "long" {
		short = false
	}
	if rc.Side == "short" {
		long = false
	}
	lo, hi := b.l, b.h
	for i := n - swing; i < n; i++ {
		lo, hi = math.Min(lo, l[i]), math.Max(hi, h[i])
	}
	var sl float64
	switch {
	case long:
		s.Signal = "LONG"
		sl = (b.c - lo) / b.c * 100
	case short:
		s.Signal = "SHORT"
		sl = (hi - b.c) / b.c * 100
	default:
		return s
	}
	if rc.SLATR > 0 { // ATR stop instead of the swing stop
		sl = rc.SLATR * atr / b.c * 100
	}
	sl = clamp(sl, def(rc.SLMinPct, 3), def(rc.SLMaxPct, 8))
	s.SLPct = F(round(sl, 3))
	tpMin := 3.5
	if rc.TPMinPct != nil {
		tpMin = *rc.TPMinPct
	}
	s.TPPct = F(round(math.Max(sl*def(rc.TPR, 3), tpMin), 3))
	if rc.TrailActPct > 0 && rc.TrailDistPct > 0 {
		s.TrailAct, s.TrailDst = F(rc.TrailActPct), F(rc.TrailDistPct)
	}
	return s
}

// runRules evaluates every rule interval (15m, then 1h) once per closed bar and opens qualifying entries.
// execute=false only evaluates (used by the rules-scan command).
func (d *Desk) runRules(ctx context.Context, now time.Time, execute bool) {
	rc := d.C.Rules
	if !rc.Enabled && execute {
		return
	}
	for _, iv := range rc.ruleIntervals() {
		d.runRulesTF(ctx, now, execute, iv)
	}
}

func (d *Desk) tfState(iv string) (last *int64, scanned *string, sigs *[]RuleSignal) {
	if iv == "15m" {
		return &d.S.Rules.LastBarClose, &d.S.Rules.ScannedAt, &d.S.Rules.Signals
	}
	if d.S.Rules.ByInterval == nil {
		d.S.Rules.ByInterval = map[string]*RulesTFState{}
	}
	st := d.S.Rules.ByInterval[iv]
	if st == nil {
		st = &RulesTFState{}
		d.S.Rules.ByInterval[iv] = st
	}
	return &st.LastBarClose, &st.ScannedAt, &st.Signals
}

func (d *Desk) runRulesTF(ctx context.Context, now time.Time, execute bool, iv string) {
	rc := d.C.Rules
	step := intervalMS(iv)
	var legs []RuleLeg
	for _, l := range rc.Legs {
		if legInterval(l) == iv {
			legs = append(legs, l)
		}
	}
	lastClose, scannedAt, sigState := d.tfState(iv)
	barClose := now.UnixMilli() - now.UnixMilli()%step
	if execute {
		if barClose <= *lastClose {
			return
		}
		*lastClose = barClose
		stale := int64(330)
		if v, ok := rc.StaleSecs[iv]; ok && v > 0 {
			stale = int64(v)
		}
		if now.UnixMilli()-barClose > stale*1000 { // backtest: 5-min-late entries keep the edge, 10+ min do not
			d.logf("rules[%s]: skip stale bar %s (desk woke %ds after close)", iv, time.UnixMilli(barClose-step).UTC().Format(time.RFC3339), (now.UnixMilli()-barClose)/1000)
			return
		}
	}
	legTop := func(l RuleLeg) int {
		if l.TopN > 0 {
			return l.TopN
		}
		return rc.TopN
	}
	maxTop := 0
	for _, l := range legs {
		if legTop(l) > maxTop {
			maxTop = legTop(l)
		}
	}
	var syms []string
	rankOf := map[string]int{}
	for _, e := range d.S.Scanner.Ranking {
		if e.Rank <= maxTop {
			syms = append(syms, e.Symbol)
			rankOf[e.Symbol] = e.Rank
		}
	}
	var sigs []RuleSignal
	for _, sym := range syms {
		bs, srcName, err := d.klinesQ(ctx, sym, iv, 499)
		if err != nil {
			sigs = append(sigs, RuleSignal{Symbol: sym, Signal: "NONE", Interval: iv, Error: trunc(err.Error(), 120)})
			continue
		}
		var closed []qbar
		for _, b := range bs {
			if int64(b.t)+step <= barClose {
				closed = append(closed, b)
			}
		}
		closed = trailingRun(closed, step)
		var s RuleSignal
		evaluated := false
		for li, leg := range legs {
			if rankOf[sym] > legTop(leg) {
				if li == len(legs)-1 && !evaluated {
					s = RuleSignal{Signal: "NONE", Error: fmt.Sprintf("rank %d is outside every leg's top_n", rankOf[sym])}
				}
				continue
			}
			need := rc.MinBars
			if leg.MinBars > 0 {
				need = leg.MinBars
			}
			if len(closed) < need || len(closed) < 22 || int64(closed[len(closed)-1].t)+step != barClose {
				if li == len(legs)-1 && !evaluated {
					s = RuleSignal{Signal: "NONE", Error: fmt.Sprintf("only %d consecutive closed %s bars (need %d)", len(closed), iv, need)}
				}
				continue
			}
			evaluated = true
			if leg.Kind == "trend" {
				s = evalTrend(leg, closed)
			} else {
				s = evalWick(leg, closed)
			}
			if s.Signal != "NONE" || li == len(legs)-1 {
				if s.Signal != "NONE" && leg.Kind == "trend" {
					risk := rc.RiskPct
					if leg.RiskPct > 0 {
						risk = leg.RiskPct
					}
					s.Leg, s.RiskPct, s.HoldMins = leg.Name, F(risk), F(leg.HoldMins)
				} else if s.Signal != "NONE" {
					sl := clamp(leg.SLATR*float64(s.ATRPct), d.S.Settings.MinSLPct, d.S.Settings.MaxSLPct)
					s.Leg, s.SLPct, s.TPPct, s.HoldMins = leg.Name, F(round(sl, 3)), F(round(sl*leg.RR, 3)), F(leg.HoldMins)
					risk := rc.RiskPct
					if leg.RiskPct > 0 {
						risk = leg.RiskPct
					}
					s.RiskPct = F(risk)
					if leg.TrailDistR > 0 {
						s.TrailAct, s.TrailDst = F(round(sl*leg.TrailActR, 3)), F(round(sl*leg.TrailDistR, 3))
					}
				}
				break
			}
		}
		s.Symbol, s.Source, s.Interval = sym, srcName, iv
		sigs = append(sigs, s)
		time.Sleep(60 * time.Millisecond)
	}
	sort.SliceStable(sigs, func(i, j int) bool { return sigs[i].VolRatio > sigs[j].VolRatio })
	for i := range sigs {
		s := &sigs[i]
		if s.Signal == "NONE" || !execute {
			continue
		}
		s.Outcome = d.ruleEntry(ctx, *s, barClose, now)
	}
	*sigState = sigs
	*scannedAt = now.UTC().Format(time.RFC3339)
	recs := make([]CoinScan, 0, len(sigs))
	at := now.UTC().Format(time.RFC3339)
	leg := rulesLegLabel(iv)
	for _, s := range sigs {
		recs = append(recs, CoinScan{At: at, Symbol: s.Symbol, Leg: leg, Result: coinScanResult(s.Signal, s.Outcome, s.Error)})
	}
	d.recordCoinScans(recs)
	n := 0
	for _, s := range sigs {
		if s.Signal != "NONE" {
			n++
			d.logf("rules[%s]: %s %s %s wick %.2f/%.2f ATR vol %.1fx rsi %.1f -> %s", iv, s.Symbol, s.Signal, s.Leg, s.LowWick, s.UpWick, s.VolRatio, s.RSI, s.Outcome)
		}
	}
	d.logf("rules[%s]: bar %s scanned %d symbols, %d signals (%dms after close)", iv, time.UnixMilli(barClose-step).UTC().Format(time.RFC3339), len(sigs), n, time.Now().UnixMilli()-barClose)
}

// trailingRun keeps the trailing run of consecutive bars (no gaps of more than one step).
// An empty input returns an empty run (the inline version indexed closed[-1:] and panicked).
func trailingRun(closed []qbar, step int64) []qbar {
	if len(closed) == 0 {
		return closed
	}
	k := len(closed) - 1
	for k > 0 && int64(closed[k].t-closed[k-1].t) == step {
		k--
	}
	return closed[k:]
}

// ruleOpen counts open rule positions entered on interval iv.
func (d *Desk) ruleOpen(iv string) int {
	n := 0
	for sym := range d.B.Positions {
		m := d.S.Meta[sym]
		if m == nil {
			continue
		}
		tf := m.RuleInterval
		if tf == "" && strings.HasPrefix(m.RequestID, "rules-") {
			tf = "15m"
		}
		if tf == iv {
			n++
		}
	}
	return n
}

func (d *Desk) ruleEntry(ctx context.Context, s RuleSignal, barClose int64, now time.Time) string {
	rc, st := d.C.Rules, d.S.Settings
	if _, ok := d.B.Positions[s.Symbol]; ok {
		return "skipped: position already open"
	}
	if d.Live != nil && s.Source != "binance" {
		return "skipped: live runner trades Binance candles only (got " + s.Source + ")"
	}
	iv := s.Interval
	if iv == "" {
		iv = "15m"
	}
	if lim, ok := rc.MaxOpen[iv]; ok && lim > 0 && d.ruleOpen(iv) >= lim {
		return fmt.Sprintf("skipped: %s leg slots full (%d)", iv, lim)
	}
	eq, _ := d.B.Equity(d.B.Marks)
	// Size on the stop execEntry will actually use (it clamps to the settings), so the loss at the stop
	// stays within risk_pct even if a caller passes an unclamped sl_pct.
	sl := clamp(float64(s.SLPct), st.MinSLPct, st.MaxSLPct)
	risk := float64(s.RiskPct)
	if risk <= 0 {
		risk = rc.RiskPct
	}
	btcMult, btcNote := d.btcTrendMult(ctx, s.Signal, s.Leg, now)
	risk *= btcMult
	lev, size := ruleSizing(eq, risk, sl, rc.MaxMarginPct, st.MaxPositionPct, st.MaxLeverage, rc.MinLeverage)
	id := "rules-" + time.UnixMilli(barClose).UTC().Format("20060102T1504Z")
	if iv != "15m" {
		id = "rules" + iv + "-" + time.UnixMilli(barClose).UTC().Format("20060102T1504Z")
	}
	dc := Decision{Symbol: s.Symbol, Action: s.Signal, Confidence: 99, Leverage: lev, SizePct: round(size, 3),
		SLPct: sl, TPPct: float64(s.TPPct),
		Reason: fmt.Sprintf("%s/%s: wick %.2f/%.2f ATR, vol %.1fx, rsi %.1f, close_pos %.2f", rc.Name, s.Leg, s.LowWick, s.UpWick, s.VolRatio, s.RSI, s.ClosePos)}
	if btcNote != "" {
		dc.Reason += "; " + btcNote
	}
	if s.TrailDst > 0 {
		dc.Trailing = &Trail{ActivatePct: float64(s.TrailAct), DistancePct: float64(s.TrailDst)}
	}
	if err := d.preCheckEntry(dc); err != nil {
		d.record(Result{RequestID: id, Symbol: dc.Symbol, Action: dc.Action, Outcome: "rejected", Reason: "rules: " + err.Error()})
		return "rejected: " + err.Error()
	}
	d.execEntry(ctx, PendingEntry{Key: id + "/" + dc.Symbol, RequestID: id, D: dc, AcceptedAt: now.UnixMilli(), ExecuteAt: now.UnixMilli()})
	pos := d.B.Positions[dc.Symbol]
	m := d.S.Meta[dc.Symbol]
	if pos == nil || m == nil || m.RequestID != id {
		return "rejected (see results)"
	}
	m.RuleInterval = iv
	if s.HoldMins > 0 {
		m.HoldUntil = pos.OpenTime + int64(float64(s.HoldMins)*60000)
	}
	out := fmt.Sprintf("executed %s risk %.2f%% %dx size %.1f%% sl %.2f%% tp %.2f%% trail %.2f/%.2f%% hold %.0fm", s.Leg, risk, lev, size, sl, float64(s.TPPct), float64(s.TrailAct), float64(s.TrailDst), float64(s.HoldMins))
	if btcNote != "" {
		out += " [" + btcNote + "]"
	}
	return out
}

// RulesScan evaluates the rule now without trading (diagnostics).
func (d *Desk) RulesScan(ctx context.Context) ([]RuleSignal, error) {
	d.runRules(ctx, time.Now().UTC(), false)
	out := append([]RuleSignal{}, d.S.Rules.Signals...)
	for _, iv := range d.C.Rules.ruleIntervals() {
		if st := d.S.Rules.ByInterval[iv]; st != nil {
			out = append(out, st.Signals...)
		}
	}
	return out, nil
}

// OpenReadOnly builds a desk for diagnostics: state and market only, no ledger, nothing is saved.
func OpenReadOnly(c *Config, lg *log.Logger) (*Desk, error) {
	st, err := loadState(c)
	if err != nil {
		return nil, err
	}
	return &Desk{C: c, S: st, M: &Market{Base: c.BaseURL}, Ind: defaultInd(c), tick: map[string]Ticker{}, oiCache: map[string]oiEntry{}, logger: lg}, nil
}
