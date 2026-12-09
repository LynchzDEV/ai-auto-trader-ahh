package grokdesk

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"auto-trader-ahh/feed"
)

// Gate.io USDT futures fallback. www.binance.com/fapi sits behind shared IPs that are often
// rate-banned (HTTP 418); Gate is reachable and lists nearly every Binance alt perp.
// Prices track Binance closely; volumes are thinner, so quote volume is compared with a 0.1x floor.

// binUp is false for 90s after a Binance call exhausted its retries, so a banned pool costs one slow call, not one per symbol.
func (m *Market) binUp() bool {
	return time.Now().After(m.binDownUntil) && !sharedBanUntil().After(time.Now())
}

func (m *Market) binFailed() { m.binDownUntil = time.Now().Add(90 * time.Second) }

func (m *Market) gateBase() string {
	if m.GateBase != "" {
		return m.GateBase
	}
	return "https://api.gateio.ws/api/v4"
}

func gateContract(sym string) (string, bool) {
	if !strings.HasSuffix(sym, "USDT") || len(sym) <= 4 {
		return "", false
	}
	return strings.TrimSuffix(sym, "USDT") + "_USDT", true
}

func (m *Market) gateGet(ctx context.Context, path string, q url.Values, out any) error {
	g := &Market{Base: m.gateBase(), HTTP: m.HTTP, Tries: 3}
	return g.get(ctx, path, q, out)
}

func (m *Market) gateKlines(ctx context.Context, sym, interval string, limit int) ([]feed.Candle, error) {
	c, ok := gateContract(sym)
	if !ok {
		return nil, fmt.Errorf("no gate mapping for %s", sym)
	}
	if !strictTradable(sym) {
		return nil, notTradableErr(sym)
	}
	var rows []struct {
		T   int64  `json:"t"`
		O   string `json:"o"`
		H   string `json:"h"`
		L   string `json:"l"`
		C   string `json:"c"`
		Sum string `json:"sum"`
	}
	q := url.Values{"contract": {c}, "interval": {interval}, "limit": {strconv.Itoa(limit)}}
	if err := m.gateGet(ctx, "/futures/usdt/candlesticks", q, &rows); err != nil {
		return nil, err
	}
	step, _ := feed.IntervalMS(interval)
	out := make([]feed.Candle, 0, len(rows))
	for _, r := range rows {
		o, _ := strconv.ParseFloat(r.O, 64)
		h, _ := strconv.ParseFloat(r.H, 64)
		l, _ := strconv.ParseFloat(r.L, 64)
		cl, _ := strconv.ParseFloat(r.C, 64)
		v, _ := strconv.ParseFloat(r.Sum, 64)
		if cl <= 0 {
			continue
		}
		out = append(out, feed.Candle{OpenTime: r.T * 1000, Open: o, High: h, Low: l, Close: cl, Volume: v, CloseTime: r.T*1000 + step - 1})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("gate: empty candles for %s", c)
	}
	return feed.SortDedupCandles(out), nil
}

type gateTicker struct {
	Contract string `json:"contract"`
	Last     string `json:"last"`
	Chg      string `json:"change_percentage"`
	High     string `json:"high_24h"`
	Low      string `json:"low_24h"`
	QuoteVol string `json:"volume_24h_quote"`
	Mark     string `json:"mark_price"`
	Funding  string `json:"funding_rate"`
}

func (m *Market) gateTickers(ctx context.Context) ([]gateTicker, error) {
	var rows []gateTicker
	if err := m.gateGet(ctx, "/futures/usdt/tickers", nil, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func sym2(c string) string { return strings.ReplaceAll(c, "_", "") }

func nextFundingBoundary(now time.Time) int64 {
	step := 8 * time.Hour
	return now.UTC().Truncate(step).Add(step).UnixMilli()
}

func (m *Market) gatePremium(ctx context.Context) (map[string]Premium, error) {
	rows, err := m.gateTickers(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]Premium{}
	for _, r := range rows {
		if !strings.HasSuffix(r.Contract, "_USDT") {
			continue
		}
		mk, _ := strconv.ParseFloat(r.Mark, 64)
		fr, _ := strconv.ParseFloat(r.Funding, 64)
		if mk <= 0 {
			continue
		}
		sym := sym2(r.Contract)
		if !strictTradable(sym) {
			continue
		}
		nf := m.next[sym]
		if nf <= time.Now().UnixMilli() {
			nf = nextFundingBoundary(time.Now())
		}
		out[sym] = Premium{mk, fr, nf}
	}
	return out, nil
}

func (m *Market) gateTickerList(ctx context.Context) ([]Ticker, error) {
	rows, err := m.gateTickers(ctx)
	if err != nil {
		return nil, err
	}
	var out []Ticker
	for _, r := range rows {
		if !strings.HasSuffix(r.Contract, "_USDT") {
			continue
		}
		if !strictTradable(sym2(r.Contract)) {
			continue
		}
		t := Ticker{Symbol: sym2(r.Contract)}
		t.Last, _ = strconv.ParseFloat(r.Last, 64)
		t.ChangePct, _ = strconv.ParseFloat(r.Chg, 64)
		t.High, _ = strconv.ParseFloat(r.High, 64)
		t.Low, _ = strconv.ParseFloat(r.Low, 64)
		t.QuoteVolume, _ = strconv.ParseFloat(r.QuoteVol, 64)
		t.QuoteVolume *= gateVolScale
		out = append(out, t)
	}
	return out, nil
}

// gateVolScale lifts Gate quote volume toward Binance scale (Gate is roughly 10-20x thinner).
const gateVolScale = 10.0

func (m *Market) gateOIHist(ctx context.Context, sym string) ([]float64, int64, error) {
	c, ok := gateContract(sym)
	if !ok {
		return nil, 0, fmt.Errorf("no gate mapping for %s", sym)
	}
	if !strictTradable(sym) {
		return nil, 0, notTradableErr(sym)
	}
	var rows []struct {
		Time int64   `json:"time"`
		USD  float64 `json:"open_interest_usd"`
	}
	q := url.Values{"contract": {c}, "interval": {"5m"}, "limit": {"49"}}
	if err := m.gateGet(ctx, "/futures/usdt/contract_stats", q, &rows); err != nil {
		return nil, 0, err
	}
	var vals []float64
	var ts int64
	for _, r := range rows {
		if r.USD > 0 {
			vals = append(vals, r.USD)
			ts = r.Time * 1000
		}
	}
	if len(vals) < 13 {
		return nil, 0, fmt.Errorf("gate oi history too short (%d)", len(vals))
	}
	return vals, ts, nil
}

// Klines returns candles oldest first, including a forming last bar. Binance first, Gate on failure.
func (m *Market) Klines(ctx context.Context, sym, interval string, limit int) ([]feed.Candle, error) {
	var err error = fmt.Errorf("binance skipped (recent 418s)")
	if m.binUp() {
		var cs []feed.Candle
		cs, err = m.binKlines(ctx, sym, interval, limit)
		if err == nil {
			m.note("klines:"+sym, "binance")
			return cs, nil
		}
		if se, ok := err.(*StatusError); ok && se.Code == 400 {
			return nil, err
		}
		m.binFailed()
	}
	gc, gerr := m.gateKlines(ctx, sym, interval, limit)
	if gerr != nil {
		return nil, fmt.Errorf("binance: %v; gate: %v", err, gerr)
	}
	m.note("klines:"+sym, "gate")
	return gc, nil
}

// PremiumAll returns mark price and funding for every perp.
func (m *Market) PremiumAll(ctx context.Context) (map[string]Premium, error) {
	var err error = fmt.Errorf("binance skipped (recent 418s)")
	if m.binUp() {
		var p map[string]Premium
		p, err = m.binPremium(ctx)
		if err == nil {
			m.note("premium", "binance")
			if m.next == nil {
				m.next = map[string]int64{}
			}
			for s, v := range p {
				m.next[s] = v.NextFunding
			}
			return p, nil
		}
		m.binFailed()
	}
	gp, gerr := m.gatePremium(ctx)
	if gerr != nil {
		return nil, fmt.Errorf("binance: %v; gate: %v", err, gerr)
	}
	m.note("premium", "gate")
	return gp, nil
}

func (m *Market) Tickers(ctx context.Context) ([]Ticker, error) {
	// The scanner universe must come from Binance (the research universe); a Gate ticker list has a
	// different symbol set and volumes. Retry Binance 4 times (rotating IPs) even after recent 418s.
	b := &Market{Base: m.Base, HTTP: m.HTTP, Tries: 4}
	t, err := b.binTickers(ctx)
	if err == nil {
		m.note("tickers", "binance")
		return t, nil
	}
	m.binFailed()
	gt, gerr := m.gateTickerList(ctx)
	if gerr != nil {
		return nil, fmt.Errorf("binance: %v; gate: %v", err, gerr)
	}
	m.note("tickers", "gate")
	return gt, nil
}

// OIHist returns 5m open-interest points (USD), oldest first.
func (m *Market) OIHist(ctx context.Context, sym string) ([]float64, int64, error) {
	var err error = fmt.Errorf("binance skipped (recent 418s)")
	if m.binUp() {
		var v []float64
		var ts int64
		v, ts, err = m.binOIHist(ctx, sym)
		if err == nil {
			return v, ts, nil
		}
		m.binFailed()
	}
	gv, gts, gerr := m.gateOIHist(ctx, sym)
	if gerr != nil {
		return nil, 0, fmt.Errorf("binance: %v; gate: %v", err, gerr)
	}
	return gv, gts, nil
}
