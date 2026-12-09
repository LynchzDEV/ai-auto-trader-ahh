package grokdesk

import (
	"context"
	"fmt"
	"time"
)

// Pass 25 (BACKTEST, not live): BTC 7d return < 0 -> mirrored H+F (paper fast) LONG opens x0.5.
// The backtest (research/overhaul/livec1/regime_gate.py) reads r7 = close/close.shift(168)-1 on the last
// 1h bar fully closed at the entry time (bar open = floor(Ts/1h)*1h - 1h), Binance production candles,
// and calls the regime bearish when r7 < 0 (exactly 0 counts as bull). btcReturn implements the same
// bar choice with nowMS = the source position's open time, so there is no lookahead.

type mirrorBTCCache struct {
	fetchedMS int64
	bars      []qbar
	src       string
	err       error
	logHour   int64
}

func wrapNote(n string) string {
	if n == "" {
		return ""
	}
	return " [" + n + "]"
}

func (d *Desk) mirrorExec(ctx context.Context, p PendingEntry) {
	if d.mirrorExecFn != nil {
		d.mirrorExecFn(ctx, p)
		return
	}
	d.execEntry(ctx, p)
}

// mirrorBTCBars returns BTC 1h production klines, refetched once per new closed hour (2 s after the
// close) and retried at most once a minute after a failure.
func (d *Desk) mirrorBTCBars(ctx context.Context, g MirrorBTCGate, now time.Time) ([]qbar, string, error) {
	c := &d.mbtc
	nowMS := now.UnixMilli()
	lastClose := nowMS / h1 * h1
	valid := c.fetchedMS >= lastClose+2000 && c.err == nil
	if c.err != nil && nowMS-c.fetchedMS < 60000 {
		valid = true
	}
	if valid {
		return c.bars, c.src, c.err
	}
	maxAge := d.C.Mirror.MaxAgeMins
	if maxAge <= 0 {
		maxAge = 1440
	}
	limit := g.LookbackDays*24 + maxAge/60 + 6
	if limit > 1500 {
		limit = 1500
	}
	var bars []qbar
	var src string
	var err error
	if d.btcBarsFn != nil {
		bars, src, err = d.btcBarsFn(ctx, limit)
	} else {
		bars, src, err = d.klinesQ(ctx, "BTCUSDT", "1h", limit)
	}
	if err == nil && src != "binance" {
		err = fmt.Errorf("BTC candles came from %s, the gate needs Binance", src)
	}
	c.fetchedMS, c.bars, c.src, c.err = nowMS, bars, src, err
	if err != nil {
		d.logf("mirror btc gate: BTC klines failed (%s), longs x1", trunc(err.Error(), 100))
	}
	return bars, src, err
}

// mirrorLongMult is the size multiplier for one mirrored open (1 = unchanged) and a note for the log.
func (d *Desk) mirrorLongMult(ctx context.Context, p MirrorPos, side string, now time.Time) (float64, string) {
	g := d.C.Mirror.BTCLongGate
	if g == nil || !g.Enabled || side != "long" {
		return 1, ""
	}
	n := g.norm()
	gated := false
	for _, s := range n.Sources {
		if s == p.Src {
			gated = true
		}
	}
	if !gated {
		return 1, ""
	}
	asOf := p.OpenMS
	if asOf <= 0 || asOf > now.UnixMilli() {
		asOf = now.UnixMilli()
	}
	bars, _, err := d.mirrorBTCBars(ctx, n, now)
	if err != nil {
		return 1, fmt.Sprintf("btc%dd n/a x1", n.LookbackDays)
	}
	r, ok := btcReturn(bars, asOf, n.LookbackDays*24)
	if !ok {
		return 1, fmt.Sprintf("btc%dd n/a at source open x1", n.LookbackDays)
	}
	m := 1.0
	if r < 0 {
		m = n.Down
	}
	return m, fmt.Sprintf("btc%dd %+.2f%% at source open -> long x%.2f", n.LookbackDays, 100*r, m)
}

// mirrorGateStatus logs the gate's current reading on start and once per new closed hour.
func (d *Desk) mirrorGateStatus(ctx context.Context, now time.Time) {
	g := d.C.Mirror.BTCLongGate
	if g == nil || !g.Enabled {
		return
	}
	hour := now.UnixMilli() / h1
	if d.mbtc.logHour == hour || now.UnixMilli()-hour*h1 < 2000 {
		return
	}
	n := g.norm()
	bars, src, err := d.mirrorBTCBars(ctx, n, now)
	if err != nil {
		return
	}
	d.mbtc.logHour = hour
	r, ok := btcReturn(bars, now.UnixMilli(), n.LookbackDays*24)
	if !ok {
		d.logf("mirror btc gate: on, sources %v, not enough BTC 1h bars -> longs x1", n.Sources)
		return
	}
	m := 1.0
	if r < 0 {
		m = n.Down
	}
	d.logf("mirror btc gate: on, BTC %dd return %+.2f%% (last closed 1h bar, %s) -> %v mirror LONG x%.2f", n.LookbackDays, 100*r, src, n.Sources, m)
}
