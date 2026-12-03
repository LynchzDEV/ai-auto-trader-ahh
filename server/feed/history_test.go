package feed

import (
	"context"
	"fmt"
	"testing"
	"time"
)

type stubCandles struct {
	name string
	fail bool
	rows []Candle
}

func (s stubCandles) Name() string { return s.name }

func (s stubCandles) FetchMonth(ctx context.Context, symbol, interval, ym string) ([]Candle, error) {
	if s.fail {
		return nil, fmt.Errorf("blocked: %w", ErrUnavailable)
	}
	return s.rows, nil
}

type stubFunding struct {
	name string
	rows []Funding
}

func (s stubFunding) Name() string { return s.name }

func (s stubFunding) FetchFundingMonth(ctx context.Context, symbol, ym string) ([]Funding, error) {
	if len(s.rows) == 0 {
		return nil, fmt.Errorf("none: %w", ErrUnavailable)
	}
	return s.rows, nil
}

func TestLoadHistoryFallsBackAndCaches(t *testing.T) {
	start := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	var rows []Candle
	for i := 0; i < 24*30; i++ {
		ts := start.Add(time.Duration(i) * time.Hour)
		px := 100 + float64(i)*0.01
		rows = append(rows, Candle{
			OpenTime: ts.UnixMilli(), Open: px, High: px + 1, Low: px - 1, Close: px + 0.1, Volume: 1,
			CloseTime: ts.Add(time.Hour).UnixMilli() - 1,
		})
	}
	dir := t.TempDir()
	req := HistoryRequest{
		Symbol:   "BTCUSDT",
		Interval: "1h",
		Start:    start,
		End:      start.Add(20*24*time.Hour - time.Millisecond),
		CacheDir: dir,
		Sources: []CandleSource{
			stubCandles{name: "blocked", fail: true},
			stubCandles{name: "okx-public", rows: rows},
		},
		Funding: []FundingSource{
			stubFunding{name: "binance-vision-futures", rows: []Funding{{Time: start.Add(8 * time.Hour).UnixMilli(), Rate: 0.0001}}},
		},
	}
	h, err := LoadHistory(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if h.CandleSource != "okx-public(1)" {
		t.Fatalf("source %s", h.CandleSource)
	}
	if h.FundingSource != "binance-vision-futures(1)" || len(h.Funding) != 1 {
		t.Fatalf("funding %s %+v", h.FundingSource, h.Funding)
	}
	if h.Coverage < 0.85 {
		t.Fatalf("coverage %v bars %d", h.Coverage, len(h.Candles))
	}
	// Second load must hit the cache even if the live source would fail.
	req.Sources = []CandleSource{stubCandles{name: "okx-public", fail: true}}
	h2, err := LoadHistory(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(h2.Candles) != len(h.Candles) {
		t.Fatalf("cache len %d vs %d", len(h2.Candles), len(h.Candles))
	}
}
