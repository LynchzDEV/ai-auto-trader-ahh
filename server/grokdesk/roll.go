package grokdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"sync/atomic"
	"time"
)

// Native port of paper desk6 "Minute Wick Fade" (pdesk/engine_roll.py + strats.Wick, reference copy in
// ops/live-c/ref-desk6/). Every minute, right after the 1m close, rolling n-minute bars are built from closed 1m
// klines (bar edges aligned to the LAST closed minute) for each leg and the wick-fade rule is judged on the last one.
// It runs in the desk loop between cycles, so entries go in seconds after the close instead of via the mirror hop
// (pass 17: mirror lag of ~1 min halves the edge). Disabled unless rules.roll.enabled.
//
// Request budget (www.binance.com/fapi, weight per call: limit<100 -> 1, <500 -> 2, <=1000 -> 5, else 10):
// steady state 1 call of limit<=3 per scanned coin per minute (top_n 20 -> ~20 weight/min); a coin new to the
// top_n is backfilled with ceil(need/1500) calls of weight 10 (W60: 6,060 bars -> 5 calls = 50), at most
// max_backfill_per_min coins per minute (default 4 -> <=200 weight/min, spread). A 418/429 is written to the shared
// ban file by Market.get and stops every Binance call until it expires. The minute is skipped when the last
// X-MBX-USED-WEIGHT-1M seen is above max_used_weight (default 1200 of 2400).

// RollLeg is one rolling-bar wick-fade leg (desk6 W15 / W60).
type RollLeg struct {
	Name      string  `json:"name"`
	BarMins   int     `json:"bar_mins"`
	MinBars   int     `json:"min_bars"`
	Side      string  `json:"side"`       // both | long | short
	WickATR   float64 `json:"wick_atr"`   // desk6 w
	VolRatio  float64 `json:"vol_ratio"`  // desk6 v
	RSIOffset float64 `json:"rsi_offset"` // desk6 r
	SLATR     float64 `json:"sl_atr"`     // desk6 ksl
	RR        float64 `json:"rr"`
	HoldMins  float64 `json:"hold_mins"`
}

// RollConfig is rules.roll in the desk config.
type RollConfig struct {
	Enabled           bool    `json:"enabled"`
	RiskPct           float64 `json:"risk_pct"`             // percent of equity lost at the stop (default 1.5)
	TopN              int     `json:"top_n"`                // scanner ranks 1..TopN (default 20)
	MaxLateSecs       int     `json:"max_late_secs"`        // no entries later than this after the 1m close (default 25)
	MaxOpen           int     `json:"max_open"`             // cap on open roll positions (0 = only the desk-wide cap)
	MaxBackfillPerMin int     `json:"max_backfill_per_min"` // default 4
	MaxUsedWeight     int     `json:"max_used_weight"`      // default 1200
	// Adverse cut (pass 48): once a roll position is at least AdverseCutMins old, a closed 1m bar whose close is
	// AdverseCutR x the stop distance (or more) against the entry closes it at market (reason rule_adverse_cut).
	// 0 = off.
	AdverseCutMins float64   `json:"adverse_cut_mins,omitempty"`
	AdverseCutR    float64   `json:"adverse_cut_r,omitempty"`
	Legs           []RollLeg `json:"legs"`
}

func (rc RollConfig) withDefaults() RollConfig {
	if rc.RiskPct <= 0 {
		rc.RiskPct = 1.5
	}
	if rc.TopN <= 0 {
		rc.TopN = 20
	}
	if rc.MaxLateSecs <= 0 {
		rc.MaxLateSecs = 25
	}
	if rc.MaxBackfillPerMin <= 0 {
		rc.MaxBackfillPerMin = 4
	}
	if rc.MaxUsedWeight <= 0 {
		rc.MaxUsedWeight = 1200
	}
	return rc
}

func (rc RollConfig) need() int {
	n := 0
	for _, l := range rc.Legs {
		if v := l.MinBars*l.BarMins + l.BarMins; v > n {
			n = v
		}
	}
	return n
}

// binUsedWeight is the last X-MBX-USED-WEIGHT-1M Binance returned (any desk call), 0 = unknown.
var binUsedWeight atomic.Int64

type rollState struct {
	hist      map[string][]qbar // closed 1m bars, oldest first, gap-free
	lastMin   int64             // open time of the minute that just closed, last processed
	tradable  map[string]bool
	tradAt    time.Time
	fetch     func(ctx context.Context, sym string, limit int, endMS int64) ([]qbar, error) // test hook
	lastCalls int
}

// rollDue reports whether a new 1m close is waiting (>= 1.5 s after it, so the bar is final on Binance).
func (d *Desk) rollDue(now time.Time) bool {
	rc := d.C.Rules.Roll
	if rc == nil || !rc.Enabled || len(rc.Legs) == 0 {
		return false
	}
	m := now.UnixMilli() - now.UnixMilli()%60000
	if d.roll != nil && m <= d.roll.lastMin+60000 {
		return false
	}
	return now.UnixMilli()-m >= 1500
}

// rollWake is how long the loop may sleep before the next roll minute is due.
func (d *Desk) rollWake(now time.Time) time.Duration {
	rc := d.C.Rules.Roll
	if rc == nil || !rc.Enabled {
		return time.Hour
	}
	next := now.UnixMilli() - now.UnixMilli()%60000 + 1500
	if next <= now.UnixMilli() {
		next += 60000
	}
	return time.Duration(next-now.UnixMilli()) * time.Millisecond
}

func (d *Desk) rollFetch(ctx context.Context, sym string, limit int, endMS int64) ([]qbar, error) {
	if d.roll != nil && d.roll.fetch != nil {
		return d.roll.fetch(ctx, sym, limit, endMS)
	}
	var raw [][]json.RawMessage
	q := url.Values{"symbol": {sym}, "interval": {"1m"}, "limit": {strconv.Itoa(limit)}}
	if endMS > 0 {
		q.Set("endTime", strconv.FormatInt(endMS, 10))
	}
	b := &Market{Base: d.M.Base, HTTP: d.M.HTTP, Tries: 2}
	if err := b.get(ctx, "/fapi/v1/klines", q, &raw); err != nil {
		return nil, err
	}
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
	return out, nil
}

// mergeClosed appends rows newer than h, keeps only closed bars (open+60s <= closeMS) and the gap-free suffix.
func mergeClosed(h, rows []qbar, closeMS int64, keep int) []qbar {
	for _, r := range rows {
		if int64(r.t)+60000 > closeMS {
			continue
		}
		if len(h) > 0 && r.t <= h[len(h)-1].t {
			continue
		}
		h = append(h, r)
	}
	k := len(h) - 1
	for k > 0 && int64(h[k].t-h[k-1].t) == 60000 {
		k--
	}
	if k > 0 {
		h = h[k:]
	}
	if len(h) > keep {
		h = append([]qbar(nil), h[len(h)-keep:]...)
	}
	return h
}

// rollUpdate brings sym's 1m history up to the minute that closed at closeMS. Returns (backfilled, error).
func (d *Desk) rollUpdate(ctx context.Context, sym string, closeMS int64, need int, allowBackfill bool) (bool, error) {
	R := d.roll
	h := R.hist[sym]
	lastOpen := closeMS - 60000
	if len(h) > 0 && int64(h[len(h)-1].t) == lastOpen {
		return false, nil
	}
	if len(h) > 0 && int64(h[len(h)-1].t) >= lastOpen-20*60000 { // small gap: incremental fetch
		lim := int((lastOpen-int64(h[len(h)-1].t))/60000) + 2
		rows, err := d.rollFetch(ctx, sym, lim, 0)
		R.lastCalls++
		if err != nil {
			return false, err
		}
		R.hist[sym] = mergeClosed(h, rows, closeMS, need+200)
		return false, nil
	}
	if !allowBackfill {
		return false, fmt.Errorf("backfill deferred (budget)")
	}
	var all []qbar
	end := int64(0)
	for len(all) < need+60 {
		rows, err := d.rollFetch(ctx, sym, 1500, end)
		R.lastCalls++
		if err != nil {
			return true, err
		}
		if len(rows) == 0 {
			break
		}
		all = append(append([]qbar(nil), rows...), all...)
		end = int64(rows[0].t) - 1
		if len(rows) < 1500 {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	R.hist[sym] = mergeClosed(nil, all, closeMS, need+200)
	return true, nil
}

// barsFrom1m is pdesk engine_roll.bars_from_1m: n-minute bars ending at the last row, built from the gap-free suffix.
func barsFrom1m(a []qbar, n int) []qbar {
	if n <= 0 || len(a) < n {
		return nil
	}
	k := len(a) - 1
	for k > 0 && int64(a[k].t-a[k-1].t) == 60000 {
		k--
	}
	a = a[k:]
	m := (len(a) / n) * n
	if m < n {
		return nil
	}
	a = a[len(a)-m:]
	out := make([]qbar, 0, m/n)
	for i := 0; i < m; i += n {
		g := a[i : i+n]
		b := qbar{t: g[0].t, o: g[0].o, h: g[0].h, l: g[0].l, c: g[n-1].c}
		for _, x := range g {
			b.h, b.l, b.qv = math.Max(b.h, x.h), math.Min(b.l, x.l), b.qv+x.qv
		}
		out = append(out, b)
	}
	return out
}

// pyWilder is strats.wilder: EMA with alpha 1/n seeded with the first value.
func pyWilder(x []float64, n int) []float64 {
	a := 1.0 / float64(n)
	out := make([]float64, len(x))
	m := 0.0
	for i, v := range x {
		if i == 0 {
			m = v
		} else {
			m += a * (v - m)
		}
		out[i] = m
	}
	return out
}

// wickFeats is strats.feats for the last bar (only the fields the wick rule reads).
type wickFeats struct{ atr, atrp, rsi, vr, lw, uw, pos, c float64 }

func pyWickFeats(b []qbar) (wickFeats, bool) {
	n := len(b)
	if n < 22 {
		return wickFeats{}, false
	}
	tr, up, dn := make([]float64, n), make([]float64, n), make([]float64, n)
	for i := range b {
		pc := b[0].c
		if i > 0 {
			pc = b[i-1].c
		}
		tr[i] = math.Max(b[i].h-b[i].l, math.Max(math.Abs(b[i].h-pc), math.Abs(b[i].l-pc)))
		d := 0.0
		if i > 0 {
			d = b[i].c - b[i-1].c
		}
		up[i], dn[i] = math.Max(d, 0), math.Max(-d, 0)
	}
	atr, u, dd := pyWilder(tr, 14), pyWilder(up, 14), pyWilder(dn, 14)
	i := n - 1
	rsi := 100 - 100/(1+u[i]/math.Max(dd[i], 1e-12))
	vma := 0.0
	for k := i - 20; k < i; k++ {
		vma += b[k].qv
	}
	vma /= 20
	if !(vma > 0) || !(atr[i] > 0) || !(b[i].c > 0) {
		return wickFeats{}, false
	}
	x := b[i]
	rng := math.Max(x.h-x.l, 1e-12)
	return wickFeats{atr: atr[i], atrp: atr[i] / x.c, rsi: rsi, vr: x.qv / vma,
		lw: (math.Min(x.o, x.c) - x.l) / atr[i], uw: (x.h - math.Max(x.o, x.c)) / atr[i], pos: (x.c - x.l) / rng, c: x.c}, true
}

// rollEval is strats.Wick.signals for one symbol and leg. side +1 long, -1 short, 0 none; sl as a fraction.
func rollEval(l RollLeg, bars []qbar) (side int, f wickFeats, sl float64) {
	if len(bars) < l.MinBars {
		return 0, f, 0
	}
	f, ok := pyWickFeats(bars)
	if !ok || !(f.vr >= l.VolRatio) {
		return 0, f, 0
	}
	sd := l.Side
	if sd == "" {
		sd = "both"
	}
	if (sd == "both" || sd == "long") && f.lw >= l.WickATR && f.rsi <= 50-l.RSIOffset && f.pos >= 0.5 {
		side = 1
	}
	if (sd == "both" || sd == "short") && f.uw >= l.WickATR && f.rsi >= 50+l.RSIOffset && f.pos <= 0.5 {
		side = -1
	}
	sl = math.Min(math.Max(l.SLATR*f.atrp, 0.005), 0.08)
	return side, f, sl
}

func (d *Desk) rollOpen() int {
	n := 0
	for sym := range d.B.Positions {
		if m := d.S.Meta[sym]; m != nil && m.RuleInterval == "roll" {
			n++
		}
	}
	return n
}

// rollStep runs one minute of the roll legs: refresh history, judge every leg, enter the best signals.
func (d *Desk) rollStep(ctx context.Context, now time.Time) {
	rc := d.C.Rules.Roll.withDefaults()
	if d.roll == nil {
		d.roll = &rollState{hist: map[string][]qbar{}}
	}
	R := d.roll
	closeMS := now.UnixMilli() - now.UnixMilli()%60000
	if closeMS <= R.lastMin+60000 && R.lastMin != 0 {
		return
	}
	R.lastMin = closeMS - 60000
	R.lastCalls = 0
	t0 := time.Now()
	if w := binUsedWeight.Load(); w > int64(rc.MaxUsedWeight) {
		d.logf("roll: skip minute %s, Binance used weight %d > %d", time.UnixMilli(closeMS-60000).UTC().Format("15:04"), w, rc.MaxUsedWeight)
		binUsedWeight.Store(0)
		return
	}
	if sharedBanUntil().After(now) {
		return
	}
	if d.Tradable != nil && (R.tradable == nil || time.Since(R.tradAt) > 30*time.Minute) {
		if m, err := d.Tradable(ctx); err == nil {
			R.tradable, R.tradAt = m, time.Now()
		} else {
			R.tradAt = time.Now().Add(-25 * time.Minute) // retry in 5 min
		}
	}
	var syms []string
	for _, e := range d.S.Scanner.Ranking {
		if e.Rank <= rc.TopN && (R.tradable == nil || R.tradable[e.Symbol]) {
			syms = append(syms, e.Symbol)
		}
	}
	need := rc.need()
	inScan := map[string]bool{}
	backfills := 0
	var errs []string
	for _, s := range syms {
		inScan[s] = true
		bf, err := d.rollUpdate(ctx, s, closeMS, need, backfills < rc.MaxBackfillPerMin)
		if bf {
			backfills++
		}
		if err != nil {
			errs = append(errs, s+": "+trunc(err.Error(), 60))
			if se, ok := err.(*StatusError); ok && (se.Code == 418 || se.Code == 429) {
				break // final: the ban file is written, nothing more this minute
			}
		}
	}
	for s := range R.hist { // drop coins that left the scan set (re-backfilled if they come back)
		if !inScan[s] {
			delete(R.hist, s)
		}
	}
	var sigs []RuleSignal
	fresh := 0
	for _, s := range syms {
		h := R.hist[s]
		if len(h) == 0 || int64(h[len(h)-1].t)+60000 != closeMS {
			continue
		}
		fresh++
		for _, l := range rc.Legs {
			side, f, sl := rollEval(l, barsFrom1m(h, l.BarMins))
			if side == 0 {
				continue
			}
			sig := "LONG"
			if side < 0 {
				sig = "SHORT"
			}
			sigs = append(sigs, RuleSignal{Symbol: s, BarOpen: time.UnixMilli(int64(h[len(h)-l.BarMins].t)).UTC().Format(time.RFC3339),
				Close: F(f.c), ATRPct: F(round(f.atrp*100, 4)), RSI: F(round(f.rsi, 2)), VolRatio: F(round(f.vr, 2)),
				LowWick: F(round(f.lw, 2)), UpWick: F(round(f.uw, 2)), ClosePos: F(round(f.pos, 3)), Signal: sig, Leg: l.Name,
				SLPct: F(round(sl*100, 3)), TPPct: F(round(sl*100*l.RR, 3)), HoldMins: F(l.HoldMins), Interval: "roll",
				RiskPct: F(rc.RiskPct), Source: "binance"})
		}
	}
	sort.SliceStable(sigs, func(i, j int) bool { return sigs[i].VolRatio > sigs[j].VolRatio })
	late := float64(now.UnixMilli()-closeMS)/1000 + time.Since(t0).Seconds()
	for i := range sigs {
		s := &sigs[i]
		switch {
		case late > float64(rc.MaxLateSecs):
			s.Outcome = fmt.Sprintf("skipped: %.0fs after the close (max %d)", late, rc.MaxLateSecs)
		case rc.MaxOpen > 0 && d.rollOpen() >= rc.MaxOpen:
			s.Outcome = fmt.Sprintf("skipped: roll slots full (%d)", rc.MaxOpen)
		default:
			s.Outcome = d.ruleEntry(ctx, *s, closeMS, now)
		}
		d.logf("roll: %s %s %s wick %.2f/%.2f ATR vol %.1fx rsi %.1f sl %.2f%% (%.1fs after close) -> %s", s.Symbol, s.Signal, s.Leg,
			s.LowWick, s.UpWick, s.VolRatio, s.RSI, float64(s.SLPct), late, s.Outcome)
	}
	d.rollAdverseCut(ctx, rc, closeMS, now)
	_, scannedAt, sigState := d.tfState("roll")
	if len(sigs) > 0 || closeMS%(15*60000) == 0 {
		*sigState = sigs
	}
	*scannedAt = now.UTC().Format(time.RFC3339)
	sigBy := map[string]RuleSignal{}
	for _, s := range sigs {
		if _, ok := sigBy[s.Symbol]; !ok {
			sigBy[s.Symbol] = s
		}
	}
	at := now.UTC().Format(time.RFC3339)
	rollRecs := make([]CoinScan, 0, len(syms))
	for _, s := range syms {
		h := R.hist[s]
		if len(h) == 0 || int64(h[len(h)-1].t)+60000 != closeMS {
			rollRecs = append(rollRecs, CoinScan{At: at, Symbol: s, Leg: "1m roll", Result: "skipped: no closed minute"})
			continue
		}
		if sig, ok := sigBy[s]; ok {
			rollRecs = append(rollRecs, CoinScan{At: at, Symbol: s, Leg: "1m roll", Result: coinScanResult(sig.Signal, sig.Outcome, sig.Error)})
		} else {
			rollRecs = append(rollRecs, CoinScan{At: at, Symbol: s, Leg: "1m roll", Result: "no signal"})
		}
	}
	d.recordCoinScans(rollRecs)
	if closeMS%(15*60000) == 0 || len(errs) > 0 || backfills > 0 || len(sigs) > 0 || fresh < len(syms) {
		d.logf("roll: minute %s scanned %d coins (%d with history, %d up to this minute), %d signals, %d calls, %d backfills, weight %d, %.1fs; errors %v",
			time.UnixMilli(closeMS-60000).UTC().Format("15:04"), len(syms), len(R.hist), fresh, len(sigs), R.lastCalls, backfills,
			binUsedWeight.Load(), time.Since(t0).Seconds(), errs)
	}
}

// rollAdverseCut applies the adverse cut to open roll positions on the minute that closed at closeMS.
// The close comes from the roll history when the coin is still scanned, else from one small kline call (weight 1).
func (d *Desk) rollAdverseCut(ctx context.Context, rc RollConfig, closeMS int64, now time.Time) {
	if rc.AdverseCutMins <= 0 || rc.AdverseCutR <= 0 {
		return
	}
	var syms []string
	for sym, pos := range d.B.Positions {
		m := d.S.Meta[sym]
		if m == nil || m.RuleInterval != "roll" || pos.Stop <= 0 || pos.Entry <= 0 {
			continue
		}
		if float64(closeMS-pos.OpenTime)/60000 < rc.AdverseCutMins {
			continue
		}
		syms = append(syms, sym)
	}
	sort.Strings(syms)
	for _, sym := range syms {
		pos := d.B.Positions[sym]
		if pos == nil {
			continue
		}
		px := 0.0
		if h := d.roll.hist[sym]; len(h) > 0 && int64(h[len(h)-1].t)+60000 == closeMS {
			px = h[len(h)-1].c
		} else {
			if sharedBanUntil().After(now) {
				return
			}
			rows, err := d.rollFetch(ctx, sym, 3, 0)
			d.roll.lastCalls++
			if err != nil {
				d.logf("roll: adverse cut %s: kline error %s", sym, trunc(err.Error(), 80))
				if se, ok := err.(*StatusError); ok && (se.Code == 418 || se.Code == 429) {
					return
				}
				continue
			}
			for _, r := range rows {
				if int64(r.t)+60000 == closeMS {
					px = r.c
				}
			}
		}
		if !(px > 0) {
			continue
		}
		slFrac := math.Abs(pos.Stop-pos.Entry) / pos.Entry
		against := -favPct(pos.Side, pos.Entry, px) / 100
		if slFrac > 0 && against >= rc.AdverseCutR*slFrac {
			d.logf("roll: ADVERSE CUT %s %s held %.0f min, 1m close %.6g is %.2f%% against (>= %.2f x stop %.2f%%) -> close at market",
				sym, pos.Side, float64(closeMS-pos.OpenTime)/60000, px, against*100, rc.AdverseCutR, slFrac*100)
			d.closePos(sym, px, now.UnixMilli(), "rule_adverse_cut")
		}
	}
}
