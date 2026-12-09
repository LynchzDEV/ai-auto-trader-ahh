package grokdesk

// Mirror: copy another desk's open positions (the paper "fast" desk, High Risk + Frequent) onto this
// runner. The box writes the source desk's book to a file on the server every ~15 s; the runner opens
// each source position it does not hold yet (same notional share of equity, same absolute stop and
// target) and closes a mirrored position when it disappears from a fresh source book. A stale or
// missing file opens and closes nothing (the exchange stop/target still protect every position).

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

type MirrorConfig struct {
	Enabled      bool    `json:"enabled"`
	File         string  `json:"file"`               // relative to the ops dir, e.g. state/mirror.json
	MaxStaleSecs int     `json:"max_stale_secs"`     // ignore the file when older (default 90)
	MaxAgeMins   int     `json:"max_age_mins"`       // only copy source positions opened within this window (default 1440)
	MaxShare     float64 `json:"max_notional_share"` // cap notional / equity of one copied position (default 2.5)
	EverySecs    int     `json:"every_secs"`         // default 15
	// BTCLongGate (pass 25, opt-in): scale mirrored LONG opens from the gated sources (default the paper
	// fast / H+F desk) when BTC's trailing return is below 0. Shorts, other sources (desk10 cascade) and
	// native rule/roll entries are never touched. Closes are unaffected (a scaled copy closes in full).
	BTCLongGate *MirrorBTCGate `json:"btc_long_gate,omitempty"`
	// SizeMult (pass 29, optional): per-source notional multiplier for mirrored opens, keyed by the position's
	// src tag (fast | desk10); "*" applies to any source without its own key (including an empty src).
	// Missing, zero or negative = x1. Applied on top of the btc_long_gate multiplier. Closes are unaffected.
	//	"size_mult": {"fast": 0.75, "desk10": 0.75}
	SizeMult map[string]float64 `json:"size_mult,omitempty"`
}

// mirrorSizeMult returns the configured size multiplier for a mirrored position's source (default 1).
func (mc MirrorConfig) mirrorSizeMult(src string) float64 {
	if m, ok := mc.SizeMult[src]; ok && m > 0 {
		return m
	}
	if m, ok := mc.SizeMult["*"]; ok && m > 0 {
		return m
	}
	return 1
}

// MirrorBTCGate: long multiplier x Down when BTC's LookbackDays return (last 1h bar closed at or before the
// source position's open time vs the close LookbackDays*24 bars earlier, Binance production candles) is < 0.
//
//	"btc_long_gate": {"enabled": true, "sources": ["fast"], "lookback_days": 7, "down": 0.5}
type MirrorBTCGate struct {
	Enabled      bool     `json:"enabled"`
	Sources      []string `json:"sources,omitempty"`       // mirror position src tags to gate (default ["fast"])
	LookbackDays int      `json:"lookback_days,omitempty"` // default 7
	Down         float64  `json:"down,omitempty"`          // default 0.5
}

func (g *MirrorBTCGate) norm() MirrorBTCGate {
	n := *g
	if len(n.Sources) == 0 {
		n.Sources = []string{"fast"}
	}
	if n.LookbackDays <= 0 {
		n.LookbackDays = 7
	}
	if n.Down <= 0 {
		n.Down = 0.5
	}
	return n
}

type MirrorPos struct {
	Symbol   string  `json:"symbol"`
	Side     string  `json:"side"`
	Entry    float64 `json:"entry"`
	Stop     float64 `json:"stop"`
	Take     float64 `json:"take"`
	OpenMS   int64   `json:"open_time"`
	Notional float64 `json:"notional"`
	Src      string  `json:"src,omitempty"` // source desk of this position (fast | desk10); empty from old pushers
}

type MirrorBook struct {
	UpdatedMS int64       `json:"updated_ms"`
	Source    string      `json:"source"`
	Equity    float64     `json:"equity"`
	Positions []MirrorPos `json:"positions"`
}

const mirrorPrefix = "mirror-"

func (p MirrorPos) key() string { return fmt.Sprintf("%s|%d", p.Symbol, p.OpenMS) }

func (d *Desk) readMirror(now time.Time) (*MirrorBook, error) {
	mc := d.C.Mirror
	f := mc.File
	if f == "" {
		f = "state/mirror.json"
	}
	if !strings.HasPrefix(f, "/") {
		f = d.C.path(strings.Split(f, "/")...)
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	var mb MirrorBook
	if err := json.Unmarshal(b, &mb); err != nil {
		return nil, fmt.Errorf("mirror file: %w", err)
	}
	stale := mc.MaxStaleSecs
	if stale <= 0 {
		stale = 90
	}
	if age := now.UnixMilli() - mb.UpdatedMS; age > int64(stale)*1000 || mb.Equity <= 0 {
		return nil, fmt.Errorf("mirror file stale (%ds old) or has no equity", age/1000)
	}
	return &mb, nil
}

// mirrorSync opens and closes mirrored positions. Called from Run every ~15 s.
func (d *Desk) mirrorSync(ctx context.Context, now time.Time) {
	mc := d.C.Mirror
	if !mc.Enabled || d.B.Killed {
		return
	}
	if d.Live != nil && d.Live.stopped != "" {
		return
	}
	d.mirrorGateStatus(ctx, now)
	d.btcTrendStatus(ctx, now)
	mb, err := d.readMirror(now)
	if err != nil {
		if d.S.Cycles%12 == 0 {
			d.logf("mirror: %v", err)
		}
		return
	}
	if len(d.prem) == 0 || time.Since(d.premAt) > 10*time.Minute {
		// before the first cycle the premium index (tradable list and marks) is not loaded yet
		if err := d.refreshPremium(ctx); err != nil || len(d.prem) == 0 {
			return
		}
	}
	if d.S.MirrorSeen == nil {
		d.S.MirrorSeen = map[string]int{}
	}
	want := map[string]MirrorPos{}
	for _, p := range mb.Positions {
		want[p.key()] = p
	}
	changed := false
	// closes: a mirrored position whose source position is gone
	for sym, m := range d.S.Meta {
		if m == nil || !strings.HasPrefix(m.RequestID, mirrorPrefix) {
			continue
		}
		if _, ok := d.B.Positions[sym]; !ok {
			continue
		}
		k := strings.TrimPrefix(m.RequestID, mirrorPrefix)
		if _, ok := want[k]; ok {
			continue
		}
		if err := d.refreshPremium(ctx); err != nil {
			d.logf("mirror: cannot close %s yet: %v", sym, err)
			continue
		}
		px := d.prem[sym].Mark
		if px <= 0 {
			px = d.B.Positions[sym].Entry
		}
		if d.mirrorDeferTP(sym, d.prem[sym].Mark, now) {
			continue // our TP limit sits at the target and the price is there: give it up to 120 s to fill
		}
		d.logf("mirror: source closed %s, closing ours", sym)
		d.closePos(sym, px, now.UnixMilli(), "mirror_close")
		changed = true
	}
	maxAge := mc.MaxAgeMins
	if maxAge <= 0 {
		maxAge = 1440
	}
	maxShare := mc.MaxShare
	if maxShare <= 0 {
		maxShare = 2.5
	}
	for k, p := range want {
		if d.S.MirrorSeen[k] >= 3 {
			continue
		}
		if _, open := d.B.Positions[p.Symbol]; open {
			d.S.MirrorSeen[k] = 3 // already held (e.g. the same rule signal fired here first)
			changed = true
			continue
		}
		if now.UnixMilli()-p.OpenMS > int64(maxAge)*60000 || p.Notional <= 0 || p.Stop <= 0 {
			continue
		}
		side := strings.ToLower(p.Side)
		if side != "long" && side != "short" {
			continue
		}
		eq, _ := d.B.Equity(d.B.Marks)
		share := math.Min(p.Notional/mb.Equity, maxShare)
		notional := eq * share
		gm, gnote := d.mirrorLongMult(ctx, p, side, now)
		notional *= gm
		sm := mc.mirrorSizeMult(p.Src)
		notional *= sm
		if sm != 1 {
			if gnote != "" {
				gnote += "; "
			}
			gnote += fmt.Sprintf("size_mult x%.2f", sm)
		}
		maxMargin := eq * math.Min(d.C.Rules.MaxMarginPct, d.S.Settings.MaxPositionPct) / 100
		if maxMargin <= 0 {
			maxMargin = eq * 0.15
		}
		lev := int(math.Ceil(notional / maxMargin))
		if lev < 1 {
			lev = 1
		}
		if lev > d.S.Settings.MaxLeverage {
			lev = d.S.Settings.MaxLeverage
		}
		size := notional / float64(lev) / eq * 100
		act := "LONG"
		if side == "short" {
			act = "SHORT"
		}
		id := mirrorPrefix + k
		dc := Decision{Symbol: p.Symbol, Action: act, Confidence: 99, Leverage: lev, SizePct: round(size, 3), SL: p.Stop, TP: p.Take,
			Mirror: true, Reason: fmt.Sprintf("mirror of %s %s %s opened %s (entry %.6g)", mb.Source, p.Symbol, side, time.UnixMilli(p.OpenMS).UTC().Format(time.RFC3339), p.Entry)}
		if gnote != "" {
			dc.Reason += "; " + gnote
		}
		d.S.MirrorSeen[k]++
		changed = true
		if err := d.preCheckEntry(dc); err != nil {
			d.record(Result{RequestID: id, Symbol: p.Symbol, Action: act, Outcome: "rejected", Reason: "mirror: " + err.Error()})
			d.logf("mirror: %s %s rejected: %v", p.Symbol, side, err)
			if strings.Contains(err.Error(), "not a") {
				d.S.MirrorSeen[k] = 3
			}
			continue
		}
		d.mirrorExec(ctx, PendingEntry{Key: id + "/" + p.Symbol, RequestID: id, D: dc, AcceptedAt: now.UnixMilli(), ExecuteAt: now.UnixMilli()})
		if pos := d.B.Positions[p.Symbol]; pos != nil {
			d.S.MirrorSeen[k] = 3
			d.logf("mirror: opened %s %s like %s src=%s (share %.2f of equity x%.2f, %dx)%s", p.Symbol, side, mb.Source, p.Src, share, gm, lev, wrapNote(gnote))
		} else if r := d.lastResult(id); r != "" {
			d.logf("mirror: %s %s not opened: %s", p.Symbol, side, r)
			if strings.Contains(r, "skipped_") || strings.Contains(r, "wrong side") || strings.Contains(r, "risk/reward") {
				d.S.MirrorSeen[k] = 3
			}
		}
	}
	for k := range d.S.MirrorSeen {
		if _, ok := want[k]; !ok {
			delete(d.S.MirrorSeen, k)
			changed = true
		}
	}
	if changed {
		d.persist()
	}
}

func (d *Desk) lastResult(id string) string {
	for i := len(d.S.Results) - 1; i >= 0; i-- {
		if d.S.Results[i].RequestID == id {
			return d.S.Results[i].Outcome + ": " + d.S.Results[i].Reason
		}
	}
	return ""
}
