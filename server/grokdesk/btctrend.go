package grokdesk

import (
	"context"
	"fmt"
	"time"
)

// BTCTrendSize scales the risk of rule entries by BTC's trailing return (AT-22, paper research, backtest not live):
// on the chosen side(s) risk x Up when BTC's LookbackDays return is above 0, else x Down. Off unless
// rules.btc_trend_size is present with enabled=true. If BTC data is unavailable the multiplier is 1 (no change).
//
//	"btc_trend_size": {"enabled": true, "side": "short", "lookback_days": 7, "up": 1.5, "down": 0.5}
type BTCTrendSize struct {
	Enabled      bool    `json:"enabled"`
	Side         string  `json:"side,omitempty"`          // short (default) | long | both
	LookbackDays int     `json:"lookback_days,omitempty"` // default 7
	Up           float64 `json:"up,omitempty"`            // default 1.5
	Down         float64 `json:"down,omitempty"`          // default 0.5
	// Legs limits the sizing to rule signals whose leg name is listed (e.g. the H+F legs W5_strict_x2 and
	// W5_wick_fade, so the native desk6 roll legs W15/W60 are left alone). Empty = every rule and roll leg.
	Legs []string `json:"legs,omitempty"`
}

// appliesToLeg reports whether the sizing covers a signal from this leg.
func (b *BTCTrendSize) appliesToLeg(leg string) bool {
	if b == nil || len(b.Legs) == 0 {
		return true
	}
	for _, l := range b.Legs {
		if l == leg {
			return true
		}
	}
	return false
}

func (b *BTCTrendSize) norm() BTCTrendSize {
	n := *b
	if n.Side == "" {
		n.Side = "short"
	}
	if n.LookbackDays <= 0 {
		n.LookbackDays = 7
	}
	if n.Up <= 0 {
		n.Up = 1.5
	}
	if n.Down <= 0 {
		n.Down = 0.5
	}
	return n
}

// Mult returns the risk multiplier for a LONG/SHORT signal given BTC's lookback return (known=false -> 1).
func (b *BTCTrendSize) Mult(signal string, ret float64, known bool) float64 {
	if b == nil || !b.Enabled || !known {
		return 1
	}
	n := b.norm()
	switch {
	case n.Side == "both":
	case n.Side == "short" && signal == "SHORT":
	case n.Side == "long" && signal == "LONG":
	default:
		return 1
	}
	if ret > 0 {
		return n.Up
	}
	return n.Down
}

// btcReturn is the return of the last closed hourly bar's close versus the close lookbackH bars earlier.
// bars are ascending 1h klines; a bar still forming at nowMS is ignored.
func btcReturn(bars []qbar, nowMS int64, lookbackH int) (float64, bool) {
	var closed []qbar
	for _, b := range bars {
		if int64(b.t)+h1 <= nowMS && b.c > 0 {
			closed = append(closed, b)
		}
	}
	n := len(closed)
	if n <= lookbackH {
		return 0, false
	}
	// consecutive hourly bars only (a gap would make the lookback wrong)
	for i := n - lookbackH; i < n; i++ {
		if int64(closed[i].t-closed[i-1].t) != h1 {
			return 0, false
		}
	}
	return closed[n-1].c/closed[n-1-lookbackH].c - 1, true
}

type btcTrendCache struct {
	fetchedMS int64
	bars      []qbar
	src       string
	err       error
	logHour   int64
}

// btcTrend returns BTC's lookback return as of now: the last 1h bar fully closed at now versus lookback bars
// earlier (the backtest's r7 = close/close.shift(168)-1 on that bar). BTC 1h klines are refetched once per
// new closed hour (2 s after the close; a failure is retried at most once a minute), so an entry just after
// the hour already sees the bar that just closed. known=false on any data failure. The live runner accepts
// Binance candles only (the research used Binance production candles).
func (d *Desk) btcTrend(ctx context.Context, cfg BTCTrendSize, now time.Time) (ret float64, known bool, src string) {
	c := &d.btcTrendC
	nowMS := now.UnixMilli()
	lastClose := nowMS / h1 * h1
	valid := c.err == nil && (c.fetchedMS >= lastClose+2000 || (c.fetchedMS >= lastClose && nowMS-c.fetchedMS < 2000))
	if c.err != nil && nowMS-c.fetchedMS >= 0 && nowMS-c.fetchedMS < 60000 {
		valid = true
	}
	if !valid {
		lb := cfg.LookbackDays * 24
		var bars []qbar
		var err error
		if d.btcBarsFn != nil {
			bars, src, err = d.btcBarsFn(ctx, lb+30)
		} else {
			bars, src, err = d.klinesQ(ctx, "BTCUSDT", "1h", lb+30)
		}
		if err == nil && d.Live != nil && src != "binance" {
			err = fmt.Errorf("BTC candles came from %s, the live runner needs Binance", src)
		}
		if err != nil {
			d.logf("btc_trend_size: BTC klines failed (%s), using x1", trunc(err.Error(), 100))
		}
		c.fetchedMS, c.bars, c.src, c.err = nowMS, bars, src, err
	}
	if c.err != nil {
		return 0, false, c.src
	}
	r, ok := btcReturn(c.bars, nowMS, cfg.LookbackDays*24)
	if !ok {
		d.logf("btc_trend_size: not enough consecutive BTC 1h bars, using x1")
	}
	return r, ok, c.src
}

// btcTrendMult is the risk multiplier for a rule signal (1 when the feature is off or the leg is not covered).
func (d *Desk) btcTrendMult(ctx context.Context, signal, leg string, now time.Time) (mult float64, note string) {
	bt := d.C.Rules.BTCTrend
	if bt == nil || !bt.Enabled || !bt.appliesToLeg(leg) {
		return 1, ""
	}
	n := bt.norm()
	if !(n.Side == "both" || (n.Side == "short" && signal == "SHORT") || (n.Side == "long" && signal == "LONG")) {
		return 1, ""
	}
	ret, known, src := d.btcTrend(ctx, n, now)
	m := bt.Mult(signal, ret, known)
	if !known {
		return 1, fmt.Sprintf("btc%dd n/a x1", n.LookbackDays)
	}
	return m, fmt.Sprintf("btc%dd %+.2f%% (%s) x%.2f", n.LookbackDays, 100*ret, src, m)
}

// btcTrendStatus logs btc_trend_size's current reading on start and once per new closed hour.
func (d *Desk) btcTrendStatus(ctx context.Context, now time.Time) {
	bt := d.C.Rules.BTCTrend
	if bt == nil || !bt.Enabled {
		return
	}
	hour := now.UnixMilli() / h1
	if d.btcTrendC.logHour == hour || now.UnixMilli()-hour*h1 < 2000 {
		return
	}
	d.btcTrendC.logHour = hour
	n := bt.norm()
	ret, known, src := d.btcTrend(ctx, n, now)
	if !known {
		d.logf("btc_trend_size: on, side %s, legs %v, BTC data n/a -> x1", n.Side, n.Legs)
		return
	}
	d.logf("btc_trend_size: on, BTC %dd return %+.2f%% (last closed 1h bar, %s) -> %s rule entries on legs %v x%.2f (shorts x%.2f)",
		n.LookbackDays, 100*ret, src, n.Side, n.Legs, bt.Mult("LONG", ret, known), bt.Mult("SHORT", ret, known))
}

// BTCTrendDryRun reports what btc_trend_size would do right now (diagnostics, read-only).
func (d *Desk) BTCTrendDryRun(ctx context.Context) map[string]any {
	bt := d.C.Rules.BTCTrend
	out := map[string]any{"configured": bt != nil, "enabled": bt != nil && bt.Enabled}
	if bt == nil {
		return out
	}
	n := bt.norm()
	ret, known, src := d.btcTrend(ctx, n, time.Now())
	out["legs"] = n.Legs
	out["side"], out["lookback_days"], out["up"], out["down"] = n.Side, n.LookbackDays, n.Up, n.Down
	out["btc_return_pct"], out["btc_data_ok"], out["source"] = 100*ret, known, src
	out["mult_short"], out["mult_long"] = bt.Mult("SHORT", ret, known), bt.Mult("LONG", ret, known)
	return out
}
