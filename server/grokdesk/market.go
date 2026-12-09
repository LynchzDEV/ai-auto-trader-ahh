package grokdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"auto-trader-ahh/feed"
)

// Market reads public USDT-M futures data from www.binance.com/fapi (fapi.binance.com is 451 here).
// That host sits behind rotating IPs and some are rate-banned (HTTP 418), so every call retries.
type Market struct {
	Base  string
	HTTP  *http.Client
	Tries int
	// GateBase is the fallback (Gate.io USDT futures) used when Binance keeps answering 418.
	GateBase string
	// Sources records which source answered last for each kind ("klines:SYM", "premium", ...).
	Sources map[string]string
	next    map[string]int64

	binDownUntil time.Time
}

// marketTransport pings idle HTTP/2 connections so a silently dead connection to
// www.binance.com is closed after ~25s instead of every request on it timing out
// (Dec 8 2026: livec-twin roll scans stalled 11-15 min with all calls hung on one h2 conn).
var marketTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.HTTP2 = &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 10 * time.Second, WriteByteTimeout: 15 * time.Second}
	t.ResponseHeaderTimeout = 20 * time.Second
	return t
}()

var marketHTTP = &http.Client{Timeout: 30 * time.Second, Transport: marketTransport}

func (m *Market) note(k, v string) {
	if m.Sources == nil {
		m.Sources = map[string]string{}
	}
	m.Sources[k] = v
}

// StatusError is a non-retryable HTTP failure.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string { return fmt.Sprintf("http %d: %s", e.Code, e.Body) }

func (m *Market) get(ctx context.Context, path string, q url.Values, out any) error {
	isBin := strings.Contains(m.Base, "binance")
	if isBin {
		if u := sharedBanUntil(); u.After(time.Now()) { // shared ban file: never poke Binance while banned/backing off
			return &StatusError{418, "binance ban/back-off until " + u.Format(time.RFC3339) + " (shared ban file, no request sent)"}
		}
	}
	cl := m.HTTP
	if cl == nil {
		cl = marketHTTP
	}
	u := m.Base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var last error
	tries := m.Tries
	if tries <= 0 {
		tries = 5
	}
	for attempt := 0; attempt < tries; attempt++ {
		if attempt > 0 {
			d := time.Duration(250*attempt)*time.Millisecond + time.Duration(rand.Intn(400))*time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 grokdesk-paper")
		resp, err := cl.Do(req)
		if err != nil {
			last = err
			if cl == marketHTTP {
				marketTransport.CloseIdleConnections() // drop a dead pooled conn before the retry
			}
			continue
		}
		if isBin {
			if w, err := strconv.ParseInt(resp.Header.Get("X-Mbx-Used-Weight-1m"), 10, 64); err == nil {
				binUsedWeight.Store(w)
			}
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if rerr != nil {
			last = rerr
			continue
		}
		switch {
		case resp.StatusCode == 200:
			if err := json.Unmarshal(body, out); err != nil {
				return fmt.Errorf("decode %s: %w", path, err)
			}
			return nil
		case isBin && (resp.StatusCode == 418 || resp.StatusCode == 429):
			// A ban answer is final: record it for every desk and stop (retrying during a ban extends it).
			sharedBanRecord(resp.StatusCode, string(body), resp.Header.Get("Retry-After"))
			return &StatusError{resp.StatusCode, trunc(string(body), 120)}
		case resp.StatusCode == 418 || resp.StatusCode == 429 || resp.StatusCode >= 500:
			last = &StatusError{resp.StatusCode, trunc(string(body), 120)}
			continue
		default:
			return &StatusError{resp.StatusCode, trunc(string(body), 160)}
		}
	}
	return fmt.Errorf("%s: %w", path, last)
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Klines returns candles oldest first, including a forming last bar.
func (m *Market) binKlines(ctx context.Context, sym, interval string, limit int) ([]feed.Candle, error) {
	var raw json.RawMessage
	q := url.Values{"symbol": {sym}, "interval": {interval}, "limit": {strconv.Itoa(limit)}}
	if err := m.get(ctx, "/fapi/v1/klines", q, &raw); err != nil {
		return nil, err
	}
	return feed.ParseBinanceKlineJSON(raw)
}

// Premium is mark price and funding for one symbol.
type Premium struct {
	Mark        float64
	FundingRate float64
	NextFunding int64
}

// PremiumAll returns every perpetual in one call.
func (m *Market) binPremium(ctx context.Context) (map[string]Premium, error) {
	var rows []struct {
		Symbol string `json:"symbol"`
		Mark   string `json:"markPrice"`
		Fund   string `json:"lastFundingRate"`
		Next   int64  `json:"nextFundingTime"`
	}
	if err := m.get(ctx, "/fapi/v1/premiumIndex", nil, &rows); err != nil {
		return nil, err
	}
	out := make(map[string]Premium, len(rows))
	set := tradableSet()
	for _, r := range rows {
		if strings.Contains(r.Symbol, "_") || (set != nil && !set[r.Symbol]) {
			continue
		}
		mk, _ := strconv.ParseFloat(r.Mark, 64)
		fr, _ := strconv.ParseFloat(r.Fund, 64)
		if mk > 0 {
			out[r.Symbol] = Premium{mk, fr, r.Next}
		}
	}
	return out, nil
}

// Ticker is a 24h summary.
type Ticker struct {
	Symbol      string
	Last        float64
	ChangePct   float64
	High, Low   float64
	QuoteVolume float64
}

func (m *Market) binTickers(ctx context.Context) ([]Ticker, error) {
	var rows []struct {
		Symbol string `json:"symbol"`
		Last   string `json:"lastPrice"`
		Chg    string `json:"priceChangePercent"`
		High   string `json:"highPrice"`
		Low    string `json:"lowPrice"`
		QV     string `json:"quoteVolume"`
	}
	if err := m.get(ctx, "/fapi/v1/ticker/24hr", nil, &rows); err != nil {
		return nil, err
	}
	out := make([]Ticker, 0, len(rows))
	set := tradableSet()
	for _, r := range rows {
		if set != nil && !set[r.Symbol] {
			continue
		}
		t := Ticker{Symbol: r.Symbol}
		t.Last, _ = strconv.ParseFloat(r.Last, 64)
		t.ChangePct, _ = strconv.ParseFloat(r.Chg, 64)
		t.High, _ = strconv.ParseFloat(r.High, 64)
		t.Low, _ = strconv.ParseFloat(r.Low, 64)
		t.QuoteVolume, _ = strconv.ParseFloat(r.QV, 64)
		out = append(out, t)
	}
	return out, nil
}

// OIInfo summarizes open interest and what it implies with the price move.
type OIInfo struct {
	OIUSD       F      `json:"oi_usd"`
	Change1hPct F      `json:"oi_change_1h_pct"`
	Change4hPct F      `json:"oi_change_4h_pct"`
	PriceChg1h  F      `json:"price_change_1h_pct"`
	Signal      string `json:"signal"` // NEW_LONGS, NEW_SHORTS, SHORT_COVERING, LONG_LIQUIDATION, FLAT
	AsOf        int64  `json:"as_of_ms"`
}

// OIHist returns 5m open-interest points (value in USD), oldest first.
func (m *Market) binOIHist(ctx context.Context, sym string) ([]float64, int64, error) {
	var rows []struct {
		V string `json:"sumOpenInterestValue"`
		T int64  `json:"timestamp"`
	}
	q := url.Values{"symbol": {sym}, "period": {"5m"}, "limit": {"49"}}
	if err := m.get(ctx, "/futures/data/openInterestHist", q, &rows); err != nil {
		return nil, 0, err
	}
	var vals []float64
	var ts int64
	for _, r := range rows {
		v, _ := strconv.ParseFloat(r.V, 64)
		if v > 0 {
			vals = append(vals, v)
			ts = r.T
		}
	}
	if len(vals) < 13 {
		return nil, 0, fmt.Errorf("oi history too short (%d)", len(vals))
	}
	return vals, ts, nil
}

func oiFromHist(vals []float64, ts int64, priceChg1h float64) *OIInfo {
	n := len(vals)
	o := &OIInfo{OIUSD: F(vals[n-1]), PriceChg1h: F(priceChg1h), AsOf: ts}
	if vals[n-13] > 0 {
		o.Change1hPct = F((vals[n-1]/vals[n-13] - 1) * 100)
	}
	if vals[0] > 0 && n >= 49 {
		o.Change4hPct = F((vals[n-1]/vals[0] - 1) * 100)
	}
	oc, pc := float64(o.Change1hPct), priceChg1h
	switch {
	case oc > 0.5 && pc > 0.2:
		o.Signal = "NEW_LONGS"
	case oc > 0.5 && pc < -0.2:
		o.Signal = "NEW_SHORTS"
	case oc < -0.5 && pc > 0.2:
		o.Signal = "SHORT_COVERING"
	case oc < -0.5 && pc < -0.2:
		o.Signal = "LONG_LIQUIDATION"
	default:
		o.Signal = "FLAT"
	}
	return o
}
