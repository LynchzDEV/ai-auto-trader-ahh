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
	Error    string `json:"error,omitempty"`
	Source   string `json:"source,omitempty"`
}

// RulesState is persisted in state.json.
type RulesState struct {
	LastBarClose int64        `json:"last_bar_close_ms"`
	ScannedAt    string       `json:"scanned_at"`
	Signals      []RuleSignal `json:"signals"`
}

const m15 = 15 * 60 * 1000

type qbar struct{ t, o, h, l, c, qv float64 }

// klines15q returns 15m bars with quote volume: Binance first (one attempt, no retry storm while
// rate-limited), Gate.io as the fallback (its "sum" field is quote volume in USDT).
func (d *Desk) klines15q(ctx context.Context, sym string, limit int) ([]qbar, string, error) {
	// Signals were researched on Binance candles, and Gate wicks/volume differ (vol_ratio corr ~0.8),
	// so the rule always retries Binance (rotating IPs: a single 418 is common) before falling back.
	var berr error
	{
		var raw [][]json.RawMessage
		q := url.Values{"symbol": {sym}, "interval": {"15m"}, "limit": {strconv.Itoa(limit)}}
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
	cs, gerr := d.M.gateKlines(ctx, sym, "15m", limit)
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

// runRules evaluates the rule on the last closed 15m bar once per bar and opens qualifying entries.
// execute=false only evaluates (used by the rules-scan command).
func (d *Desk) runRules(ctx context.Context, now time.Time, execute bool) {
	rc := d.C.Rules
	if !rc.Enabled && execute {
		return
	}
	barClose := now.UnixMilli() - now.UnixMilli()%m15
	if execute {
		if barClose <= d.S.Rules.LastBarClose {
			return
		}
		d.S.Rules.LastBarClose = barClose
		if now.UnixMilli()-barClose > 330*1000 { // backtest: 5-min-late entries keep the edge, 10+ min do not
			d.logf("rules: skip stale bar %s (desk woke %ds after close)", time.UnixMilli(barClose).UTC().Format(time.RFC3339), (now.UnixMilli()-barClose)/1000)
			return
		}
	}
	var syms []string
	for _, e := range d.S.Scanner.Ranking {
		if e.Rank <= rc.TopN {
			syms = append(syms, e.Symbol)
		}
	}
	var sigs []RuleSignal
	for _, sym := range syms {
		bs, srcName, err := d.klines15q(ctx, sym, 499)
		if err != nil {
			sigs = append(sigs, RuleSignal{Symbol: sym, Signal: "NONE", Error: trunc(err.Error(), 120)})
			continue
		}
		var closed []qbar
		for _, b := range bs {
			if int64(b.t)+m15 <= barClose {
				closed = append(closed, b)
			}
		}
		// keep the trailing run of consecutive bars
		k := len(closed) - 1
		for k > 0 && int64(closed[k].t-closed[k-1].t) == m15 {
			k--
		}
		closed = closed[k:]
		if len(closed) < rc.MinBars || int64(closed[len(closed)-1].t)+m15 != barClose {
			sigs = append(sigs, RuleSignal{Symbol: sym, Signal: "NONE", Error: fmt.Sprintf("only %d consecutive closed 15m bars (need %d)", len(closed), rc.MinBars)})
			continue
		}
		var s RuleSignal
		for li, leg := range rc.Legs {
			s = evalWick(leg, closed)
			if s.Signal != "NONE" || li == len(rc.Legs)-1 {
				if s.Signal != "NONE" {
					sl := clamp(leg.SLATR*float64(s.ATRPct), d.S.Settings.MinSLPct, d.S.Settings.MaxSLPct)
					s.Leg, s.SLPct, s.TPPct, s.HoldMins = leg.Name, F(round(sl, 3)), F(round(sl*leg.RR, 3)), F(leg.HoldMins)
					if leg.TrailDistR > 0 {
						s.TrailAct, s.TrailDst = F(round(sl*leg.TrailActR, 3)), F(round(sl*leg.TrailDistR, 3))
					}
				}
				break
			}
		}
		s.Symbol, s.Source = sym, srcName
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
	d.S.Rules.Signals = sigs
	d.S.Rules.ScannedAt = now.UTC().Format(time.RFC3339)
	n := 0
	for _, s := range sigs {
		if s.Signal != "NONE" {
			n++
			d.logf("rules: %s %s %s wick %.2f/%.2f ATR vol %.1fx rsi %.1f -> %s", s.Symbol, s.Signal, s.Leg, s.LowWick, s.UpWick, s.VolRatio, s.RSI, s.Outcome)
		}
	}
	d.logf("rules: bar %s scanned %d symbols, %d signals", time.UnixMilli(barClose-m15).UTC().Format(time.RFC3339), len(sigs), n)
}

func (d *Desk) ruleEntry(ctx context.Context, s RuleSignal, barClose int64, now time.Time) string {
	rc, st := d.C.Rules, d.S.Settings
	if _, ok := d.B.Positions[s.Symbol]; ok {
		return "skipped: position already open"
	}
	eq, _ := d.B.Equity(d.B.Marks)
	sl := float64(s.SLPct)
	notional := eq * rc.RiskPct / sl
	maxMargin := eq * math.Min(rc.MaxMarginPct, st.MaxPositionPct) / 100
	lev := int(math.Ceil(notional / maxMargin))
	if lev < 1 {
		lev = 1
	}
	if lev > st.MaxLeverage {
		lev = st.MaxLeverage
	}
	size := math.Min(notional/float64(lev)/eq*100, st.MaxPositionPct)
	id := "rules-" + time.UnixMilli(barClose).UTC().Format("20060102T1504Z")
	dc := Decision{Symbol: s.Symbol, Action: s.Signal, Confidence: 99, Leverage: lev, SizePct: round(size, 3),
		SLPct: sl, TPPct: float64(s.TPPct),
		Reason: fmt.Sprintf("%s/%s: wick %.2f/%.2f ATR, vol %.1fx, rsi %.1f, close_pos %.2f", rc.Name, s.Leg, s.LowWick, s.UpWick, s.VolRatio, s.RSI, s.ClosePos)}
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
	if s.HoldMins > 0 {
		m.HoldUntil = pos.OpenTime + int64(float64(s.HoldMins)*60000)
	}
	return fmt.Sprintf("executed %s %dx size %.1f%% sl %.2f%% tp %.2f%% trail %.2f/%.2f%% hold %.0fm", s.Leg, lev, size, sl, float64(s.TPPct), float64(s.TrailAct), float64(s.TrailDst), float64(s.HoldMins))
}

// RulesScan evaluates the rule now without trading (diagnostics).
func (d *Desk) RulesScan(ctx context.Context) ([]RuleSignal, error) {
	d.runRules(ctx, time.Now().UTC(), false)
	return d.S.Rules.Signals, nil
}

// OpenReadOnly builds a desk for diagnostics: state and market only, no ledger, nothing is saved.
func OpenReadOnly(c *Config, lg *log.Logger) (*Desk, error) {
	st, err := loadState(c)
	if err != nil {
		return nil, err
	}
	return &Desk{C: c, S: st, M: &Market{Base: c.BaseURL}, Ind: defaultInd(c), tick: map[string]Ticker{}, oiCache: map[string]oiEntry{}, logger: lg}, nil
}
