package grokdesk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"time"

	"auto-trader-ahh/feed"
)

var symRe = regexp.MustCompile(`^[A-Z0-9]{2,24}USDT$`)

func (d *Desk) decisionPath() string { return d.C.path("decisions", "latest.json") }

func (d *Desk) record(r Result) {
	r.At = time.Now().UTC().Format(time.RFC3339)
	d.S.Results = append(d.S.Results, r)
	if len(d.S.Results) > 60 {
		d.S.Results = d.S.Results[len(d.S.Results)-60:]
	}
	d.logf("RESULT %s %s %s: %s %s", r.Symbol, r.Action, r.Outcome, r.Reason, r.RequestID)
	if f, err := os.OpenFile(d.C.path("results", "log.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		b, _ := json.Marshal(r)
		f.Write(append(b, '\n'))
		f.Close()
	}
	_ = writeJSONAtomic(d.C.path("results", "latest.json"), map[string]any{"updated_at": r.At, "results": lastResults(d.S.Results, 20)})
}

func (d *Desk) requestAllowed(id string) bool {
	if id == "" || d.S.Latest == "" {
		return false
	}
	if id == d.S.Latest {
		return true
	}
	for i, p := range d.S.PrevRequests {
		if i >= d.C.AcceptPrevRequests {
			break
		}
		if p == id {
			return true
		}
	}
	return false
}

// pollDecisions consumes decisions/latest.json once per distinct content.
func (d *Desk) pollDecisions(ctx context.Context) {
	b, err := os.ReadFile(d.decisionPath())
	if err != nil {
		return
	}
	sum := sha256.Sum256(b)
	h := hex.EncodeToString(sum[:8])
	if h == d.lastSHA {
		return
	}
	d.lastSHA = h
	for _, c := range d.S.Consumed {
		if c == h {
			return
		}
	}
	d.S.Consumed = append(d.S.Consumed, h)
	if len(d.S.Consumed) > 100 {
		d.S.Consumed = d.S.Consumed[len(d.S.Consumed)-100:]
	}
	var df DecisionFile
	if err := json.Unmarshal(b, &df); err != nil {
		d.record(Result{Action: "-", Outcome: "rejected", Reason: "invalid JSON: " + err.Error()})
		d.persist()
		return
	}
	rej := func(why string) {
		d.record(Result{RequestID: df.RequestID, Action: "-", Outcome: "rejected", Reason: why})
		d.persist()
	}
	if !d.requestAllowed(df.RequestID) {
		rej(fmt.Sprintf("request_id %q is not the latest request (%s)", df.RequestID, d.S.Latest))
		return
	}
	exp, err := time.Parse(time.RFC3339, df.ExpiresAt)
	if err != nil {
		rej("missing or invalid expires_at (RFC3339)")
		return
	}
	now := time.Now().UTC()
	if !exp.After(now) {
		rej("decision expired at " + df.ExpiresAt)
		return
	}
	if max := now.Add(time.Duration(d.C.Caps.MaxDecisionTTLMins) * time.Minute); exp.After(max) {
		exp = max
	}
	if len(df.Settings) > 0 {
		ns, keys, err := d.S.Settings.Merge(df.Settings, d.C.Caps)
		if err != nil {
			rej("settings rejected: " + err.Error())
			return
		}
		d.S.Settings = ns
		d.record(Result{RequestID: df.RequestID, Action: "SETTINGS", Outcome: "executed", Reason: fmt.Sprintf("applied %v (clamped to hard caps)", keys)})
	}
	for _, w := range df.Watch {
		w = upper(w)
		if symRe.MatchString(w) && len(d.S.Watch) < 4+len(d.S.Scanner.Selected) {
			d.S.Watch[w] = now.Add(6 * time.Hour).UnixMilli()
		}
	}
	if err := d.refreshPremium(ctx); err != nil {
		d.logf("decision accepted but premium refresh failed: %v", err)
	}
	for _, dc := range df.Decisions {
		dc.Symbol, dc.Action = upper(dc.Symbol), upper(dc.Action)
		base := Result{RequestID: df.RequestID, Symbol: dc.Symbol, Action: dc.Action}
		out := func(o, why string) { r := base; r.Outcome, r.Reason = o, why; d.record(r) }
		if !symRe.MatchString(dc.Symbol) {
			out("rejected", "bad symbol")
			continue
		}
		switch dc.Action {
		case "HOLD":
			out("noop", "hold: "+trunc(dc.Reason, 120))
		case "CLOSE":
			d.execClose(dc, base)
		case "LONG", "SHORT":
			if err := d.preCheckEntry(dc); err != nil {
				out("rejected", err.Error())
				continue
			}
			ref := d.prem[dc.Symbol].Mark
			delay := int64(0)
			if d.S.Settings.SignalConfirm && dc.Confidence < d.S.Settings.HighConfThreshold {
				delay = int64(d.S.Settings.ConfirmDelaySec)
			}
			d.S.Pending = append(d.S.Pending, PendingEntry{Key: df.RequestID + "/" + dc.Symbol, RequestID: df.RequestID, D: dc,
				AcceptedAt: now.UnixMilli(), ExecuteAt: now.UnixMilli() + delay*1000, RefPrice: ref})
			if delay > 0 {
				out("pending", fmt.Sprintf("signal confirmation: executes in %ds if price stays within %.2f%%", delay, d.S.Settings.PriceStabilityPct))
			}
		default:
			out("rejected", "action must be LONG, SHORT, CLOSE or HOLD")
		}
	}
	d.persist()
}

func (d *Desk) preCheckEntry(dc Decision) error {
	s := d.S.Settings
	if d.B.Killed {
		return fmt.Errorf("kill switch is on")
	}
	if d.B.Halted {
		return fmt.Errorf("entries halted until %s (%s)", time.UnixMilli(d.S.HaltUntil).UTC().Format(time.RFC3339), d.S.HaltReason)
	}
	if _, ok := d.B.Positions[dc.Symbol]; ok {
		return fmt.Errorf("position already open on %s (CLOSE first)", dc.Symbol)
	}
	if set := tradableSet(); set != nil && !set[dc.Symbol] {
		return fmt.Errorf("%s is not a TRADING USDT-M perpetual on Binance", dc.Symbol)
	}
	if _, ok := d.prem[dc.Symbol]; !ok {
		return fmt.Errorf("%s is not a tradable USDT perpetual on the data source", dc.Symbol)
	}
	pend := 0
	for _, p := range d.S.Pending {
		pend++
		if p.D.Symbol == dc.Symbol {
			return fmt.Errorf("entry already pending for %s", dc.Symbol)
		}
	}
	if len(d.B.Positions)+pend >= s.MaxPositions {
		return fmt.Errorf("max positions reached (%d open + %d pending, limit %d)", len(d.B.Positions), pend, s.MaxPositions)
	}
	if dc.SLPct <= 0 && dc.SL <= 0 {
		return fmt.Errorf("stop loss is mandatory (sl_pct or sl)")
	}
	return nil
}

func (d *Desk) processPending(ctx context.Context) {
	if len(d.S.Pending) == 0 {
		return
	}
	now := time.Now().UnixMilli()
	var keep []PendingEntry
	changed := false
	for _, p := range d.S.Pending {
		if p.ExecuteAt > now {
			keep = append(keep, p)
			continue
		}
		changed = true
		d.execEntry(ctx, p)
	}
	d.S.Pending = keep
	if changed {
		d.persist()
	}
}

func (d *Desk) execEntry(ctx context.Context, p PendingEntry) {
	dc, s := p.D, d.S.Settings
	res := Result{RequestID: p.RequestID, Symbol: dc.Symbol, Action: dc.Action}
	fail := func(f string, a ...any) { res.Outcome, res.Reason = "rejected", fmt.Sprintf(f, a...); d.record(res) }
	if err := d.refreshPremium(ctx); err != nil {
		fail("market data unavailable: %v", err)
		return
	}
	mark := d.prem[dc.Symbol].Mark
	if mark <= 0 {
		fail("no mark price")
		return
	}
	long := dc.Action == "LONG"
	adverse := 0.0
	if p.ExecuteAt > p.AcceptedAt && p.RefPrice > 0 {
		adverse = adverseMovePct(long, p.RefPrice, mark)
		if adverse > s.PriceStabilityPct {
			fail("signal confirmation failed: price moved %.2f%% against the trade (> %.2f%%) during the wait", adverse, s.PriceStabilityPct)
			return
		}
	}
	// re-check state-dependent guards at execution time (pending entry itself is not counted).
	saved := d.S.Pending
	d.S.Pending = nil
	err := d.preCheckEntry(dc)
	d.S.Pending = saved
	if err != nil {
		fail("%v", err)
		return
	}
	vol := d.tick[dc.Symbol].QuoteVolume
	if vol == 0 {
		if ts, e := d.M.Tickers(ctx); e == nil {
			for _, t := range ts {
				d.tick[t.Symbol] = t
			}
			vol = d.tick[dc.Symbol].QuoteVolume
		}
	}
	if vol < d.C.MinLiquidityUSD {
		fail("24h quote volume %.0f below minimum %.0f", vol, d.C.MinLiquidityUSD)
		return
	}
	sd := d.loadSymbol(ctx, dc.Symbol)
	if sd.err != "" {
		fail("cannot load candles: %s", sd.err)
		return
	}
	conf := dc.Confidence
	var warns []Warn
	rawPen, cut := 0.0, 0.0
	if s.EntrySafety {
		sv := entrySafety(long, sd.tf5, sd.oi, mark, s)
		rawPen = sv.Penalty
		cut = appliedSafetyPenalty(rawPen, s.SafetyPenaltyScale, adverse, s.PriceStabilityPct)
		conf -= cut
		warns = sv.Warnings
	}
	if conf < s.MinConfidence {
		fail("confidence %.0f after safety penalties (%.0f given, raw -%.0f scaled to -%.0f, %d warnings: %v) is below min_confidence %.0f",
			conf, dc.Confidence, rawPen, cut, len(warns), warnNames(warns), s.MinConfidence)
		return
	}
	lev := dc.Leverage
	if lev <= 0 {
		lev = s.MaxLeverage
	}
	if lev > s.MaxLeverage {
		lev = s.MaxLeverage
	}
	notes := ""
	// stop loss
	slPct := dc.SLPct
	if slPct <= 0 {
		if (long && dc.SL >= mark) || (!long && dc.SL <= mark) {
			fail("sl %.6g is on the wrong side of price %.6g", dc.SL, mark)
			return
		}
		slPct = math.Abs(mark-dc.SL) / mark * 100
	}
	orig := slPct
	slPct = clamp(slPct, s.MinSLPct, s.MaxSLPct)
	if lim := 0.9 * 90 / float64(lev); slPct > lim {
		slPct = lim
	}
	if math.Abs(slPct-orig) > 1e-9 {
		notes += fmt.Sprintf(" sl %.2f%%->%.2f%%", orig, slPct)
	}
	// take profit / trailing
	var tr *Trail
	if dc.Trailing != nil && dc.Trailing.DistancePct > 0 {
		t := *dc.Trailing
		t.DistancePct = clamp(t.DistancePct, 0.1, 50)
		t.ActivatePct = clamp(t.ActivatePct, 0, 100)
		tr = &t
	} else if s.TrailingDefault {
		tr = &Trail{s.TrailActivate, s.TrailDistance}
	}
	tpPct := dc.TPPct
	if tpPct <= 0 && dc.TP > 0 {
		if (long && dc.TP <= mark) || (!long && dc.TP >= mark) {
			fail("tp %.6g is on the wrong side of price %.6g", dc.TP, mark)
			return
		}
		tpPct = math.Abs(dc.TP-mark) / mark * 100
	}
	if tpPct <= 0 && tr == nil {
		fail("need tp_pct/tp or a trailing stop")
		return
	}
	if tpPct > 0 {
		tpPct = clamp(tpPct, s.MinTPPct, d.C.Caps.MaxTPPct)
		if !dc.Mirror && s.MinRiskReward > 0 && tpPct/slPct+1e-9 < s.MinRiskReward {
			fail("risk/reward %.2f (tp %.2f%% / sl %.2f%%) below min %.2f", tpPct/slPct, tpPct, slPct, s.MinRiskReward)
			return
		}
	}
	// sizing
	eq, _ := d.B.Equity(d.B.Marks)
	sizePct := dc.SizePct
	if sizePct <= 0 {
		sizePct = s.MaxPositionPct
	}
	if sizePct > s.MaxPositionPct {
		notes += fmt.Sprintf(" size %.1f%%->%.1f%%", sizePct, s.MaxPositionPct)
		sizePct = s.MaxPositionPct
	}
	notional := eq * sizePct / 100 * float64(lev)
	cost := 2 * (d.B.FeeRate + d.B.Slippage)
	if risk := (slPct/100 + cost) * notional / eq * 100; risk > s.MaxRiskPerTradePct {
		notional *= s.MaxRiskPerTradePct / risk * 0.999
		notes += fmt.Sprintf(" notional scaled to cap risk at %.1f%% equity", s.MaxRiskPerTradePct)
	}
	if maxN := d.B.Cash * float64(lev) / (1 + d.B.FeeRate*float64(lev)) * 0.98; notional > maxN {
		notional = maxN
		notes += " scaled to free cash"
	}
	if notional < s.MinNotional {
		fail("notional %.2f below minimum %.2f", notional, s.MinNotional)
		return
	}
	var stop, take float64
	if long {
		stop = mark * (1 - slPct/100)
		if tpPct > 0 {
			take = mark * (1 + tpPct/100)
		}
	} else {
		stop = mark * (1 + slPct/100)
		if tpPct > 0 {
			take = mark * (1 - tpPct/100)
		}
	}
	side := "long"
	if !long {
		side = "short"
	}
	now := time.Now().UTC()
	if d.Live == nil && d.B.Real != nil {
		rf, rerr := d.realEntry(dc.Symbol, side, eq, notional, mark, lev, stop, take)
		if rerr != nil {
			fail("paper realism (live-c would skip): %v", rerr)
			return
		}
		notional, lev, stop, take = rf.Notional, rf.Lev, rf.Stop, rf.Take
		if rf.Note != "" {
			notes += " " + rf.Note
		}
	}
	var lp *LivePlan
	if d.Live != nil {
		if d.M.Sources["premium"] != "binance" {
			fail("live: mark price did not come from Binance (%s)", d.M.Sources["premium"])
			return
		}
		var perr error
		if lp, perr = d.Live.Plan(ctx, d, dc.Symbol, side, notional, eq, mark, lev, stop, take); perr != nil {
			d.Live.logSkip(dc.Symbol, perr)
			fail("live: %v", perr)
			return
		}
		// Shadow books the live plan only: same qty/lev/stops, or nothing if Plan skipped.
		notional, lev, stop, take, mark = lp.Notional, lp.Lev, lp.Stop, lp.Take, lp.Mark
		if lp.Note != "" {
			notes += " " + lp.Note
		}
	}
	pos, err := d.B.Open(dc.Symbol, side, notional, mark, lev, stop, take, now.UnixMilli())
	if err != nil {
		fail("broker: %v", err)
		return
	}
	if lp != nil {
		if lerr := d.Live.Execute(ctx, lp); lerr != nil {
			d.Live.fail(lerr)
			d.logf("live entry for %s failed: %v", dc.Symbol, lerr)
			d.closePos(dc.Symbol, mark, now.UnixMilli(), "live_entry_failed")
			fail("live entry failed: %v", lerr)
			return
		}
	}
	m := &PosMeta{PeakPrice: pos.Entry, Confidence: conf, Reason: trunc(dc.Reason, 200), RequestID: p.RequestID,
		OpenedAt: pos.OpenTime, LastBar: pos.OpenTime - pos.OpenTime%barMS}
	if tr != nil {
		m.TrailActivate, m.TrailDistance = tr.ActivatePct, tr.DistancePct
	}
	d.S.Meta[dc.Symbol] = m
	d.S.NextFunding[dc.Symbol] = d.prem[dc.Symbol].NextFunding
	res.Outcome = "executed"
	res.Reason = fmt.Sprintf("opened %s %dx conf %.0f/%.0f%s tp=%.2f%% trail=%v", side, lev, conf, dc.Confidence, notes, tpPct, tr)
	res.Notional, res.Margin, res.Leverage, res.Entry, res.Stop, res.Take = round(notional, 2), round(pos.Margin, 2), lev, pos.Entry, stop, take
	d.record(res)
	d.B.UpdatedAt = now
}

func warnNames(w []Warn) []string {
	var o []string
	for _, x := range w {
		o = append(o, fmt.Sprintf("%s-%.0f", x.Filter, x.Penalty))
	}
	return o
}

func (d *Desk) execClose(dc Decision, base Result) {
	s := d.S.Settings
	res := base
	pos := d.B.Positions[dc.Symbol]
	if pos == nil {
		res.Outcome, res.Reason = "ignored", "no open position"
		d.record(res)
		return
	}
	px := d.prem[dc.Symbol].Mark
	if px <= 0 {
		res.Outcome, res.Reason = "rejected", "no mark price"
		d.record(res)
		return
	}
	pnl := favPct(pos.Side, pos.Entry, px)
	held := float64(time.Now().UnixMilli()-pos.OpenTime) / 60000
	if s.NoiseZone && pnl >= s.NoiseLower && pnl < s.NoiseUpper && dc.Confidence < s.HighConfClose {
		res.Outcome = "rejected"
		res.Reason = fmt.Sprintf("noise zone: pnl %.2f%% within [%.1f, %.1f] after %.0f min, needs confidence >= %.0f (got %.0f)", pnl, s.NoiseLower, s.NoiseUpper, held, s.HighConfClose, dc.Confidence)
		d.record(res)
		return
	}
	d.closePos(dc.Symbol, px, time.Now().UnixMilli(), "decision_close")
	res.Outcome, res.Reason, res.Entry = "executed", fmt.Sprintf("closed at ~%.6g (pnl %.2f%% price)", px, pnl), px
	d.record(res)
}

var _ = feed.Candle{}
