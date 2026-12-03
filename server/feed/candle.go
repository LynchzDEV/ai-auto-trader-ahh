// Package feed loads public OHLCV and funding data without an exchange API key.
// Source order is chosen for hosts that get HTTP 451 from Binance fapi/api.
package feed

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Candle is one OHLCV bar. Times are Unix milliseconds.
type Candle struct {
	OpenTime  int64
	Open      float64
	High      float64
	Low       float64
	Close     float64
	Volume    float64
	CloseTime int64
	Forming   bool
}

// Funding is one perpetual funding print. Rate is a fraction (0.0001 = 0.01%).
type Funding struct {
	Time int64
	Rate float64
}

// IntervalMS returns the bar length for a supported interval.
func IntervalMS(interval string) (int64, error) {
	switch strings.ToLower(interval) {
	case "1m":
		return 60_000, nil
	case "5m":
		return 5 * 60_000, nil
	case "15m":
		return 15 * 60_000, nil
	case "1h":
		return 3_600_000, nil
	case "4h":
		return 4 * 3_600_000, nil
	case "1d":
		return 24 * 3_600_000, nil
	default:
		return 0, fmt.Errorf("unsupported interval %q", interval)
	}
}

// SortDedupCandles sorts by open time and keeps the last copy of each timestamp.
func SortDedupCandles(in []Candle) []Candle {
	if len(in) == 0 {
		return nil
	}
	sort.Slice(in, func(i, j int) bool { return in[i].OpenTime < in[j].OpenTime })
	out := make([]Candle, 0, len(in))
	var last int64 = -1
	for _, c := range in {
		if c.OpenTime <= 0 || c.Close <= 0 || c.High <= 0 || c.Low <= 0 {
			continue
		}
		if c.High < c.Low {
			continue
		}
		if c.OpenTime == last {
			out[len(out)-1] = c
			continue
		}
		out = append(out, c)
		last = c.OpenTime
	}
	return out
}

// SortDedupFunding sorts funding prints and keeps the last rate at each timestamp.
func SortDedupFunding(in []Funding) []Funding {
	if len(in) == 0 {
		return nil
	}
	sort.Slice(in, func(i, j int) bool { return in[i].Time < in[j].Time })
	out := make([]Funding, 0, len(in))
	var last int64 = -1
	for _, f := range in {
		if f.Time <= 0 {
			continue
		}
		if f.Time == last {
			out[len(out)-1] = f
			continue
		}
		out = append(out, f)
		last = f.Time
	}
	return out
}

// Clip keeps candles whose open time is inside [start, end].
func Clip(cs []Candle, start, end time.Time) []Candle {
	s, e := start.UnixMilli(), end.UnixMilli()
	out := make([]Candle, 0, len(cs))
	for _, c := range cs {
		if c.OpenTime >= s && c.OpenTime <= e {
			out = append(out, c)
		}
	}
	return out
}

// SplitForming separates a still-open last bar from closed history.
func SplitForming(cs []Candle, now time.Time) (closed []Candle, forming *Candle) {
	if len(cs) == 0 {
		return nil, nil
	}
	last := cs[len(cs)-1]
	nowMS := now.UnixMilli()
	if last.Forming || (last.CloseTime > 0 && last.CloseTime > nowMS) {
		c := last
		return append([]Candle(nil), cs[:len(cs)-1]...), &c
	}
	return cs, nil
}

// Months returns YYYY-MM keys overlapping [start, end] in UTC.
func Months(start, end time.Time) []string {
	if end.Before(start) {
		return nil
	}
	s := time.Date(start.UTC().Year(), start.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	e := time.Date(end.UTC().Year(), end.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	var out []string
	for !s.After(e) {
		out = append(out, s.Format("2006-01"))
		s = s.AddDate(0, 1, 0)
	}
	return out
}

// OKXInst maps a Binance-style symbol onto an OKX USDT swap id.
func OKXInst(symbol string) string {
	s := strings.ToUpper(strings.TrimSpace(symbol))
	if strings.Contains(s, "-") {
		return s
	}
	if strings.HasSuffix(s, "USDT") {
		return strings.TrimSuffix(s, "USDT") + "-USDT-SWAP"
	}
	return s
}
