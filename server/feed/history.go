package feed

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CandleSource loads one calendar month of candles.
type CandleSource interface {
	Name() string
	FetchMonth(ctx context.Context, symbol, interval, ym string) ([]Candle, error)
}

// RecentSource loads the latest bars, including a forming bar when the API sends one.
type RecentSource interface {
	Name() string
	Recent(ctx context.Context, symbol, interval string, limit int) ([]Candle, error)
}

// FundingSource loads one calendar month of funding prints.
type FundingSource interface {
	Name() string
	FetchFundingMonth(ctx context.Context, symbol, ym string) ([]Funding, error)
}

// History is a loaded candle and funding series.
type History struct {
	Candles       []Candle
	Funding       []Funding
	CandleSource  string
	FundingSource string
	ExpectedBars  int
	Coverage      float64
}

// HistoryRequest selects what to download.
type HistoryRequest struct {
	Symbol   string
	Interval string
	Start    time.Time
	End      time.Time
	CacheDir string
	HTTP     *http.Client
	Sources  []CandleSource
	Funding  []FundingSource
	Progress func(string)
}

// DefaultCandleSources is the fallback chain for historical months.
// Futures vision works from this geo-blocked host. Spot vision and the
// vision REST API are next. OKX is a public perp fallback. Bybit is last
// because CloudFront currently returns 403 here.
func DefaultCandleSources(client *http.Client) []CandleSource {
	return []CandleSource{
		VisionArchive{Market: "futures", HTTP: client},
		VisionArchive{Market: "spot", HTTP: client},
		VisionREST{HTTP: client},
		OKXPublic{HTTP: client},
		BybitPublic{HTTP: client},
	}
}

// DefaultRecentSources prefers the small REST calls used by paper mode.
func DefaultRecentSources(client *http.Client) []RecentSource {
	return []RecentSource{
		VisionREST{HTTP: client},
		FapiWWW{HTTP: client},
		OKXPublic{HTTP: client},
		BybitPublic{HTTP: client},
	}
}

// DefaultFundingSources prefers Binance futures funding archives, then OKX.
func DefaultFundingSources(client *http.Client) []FundingSource {
	return []FundingSource{
		VisionArchive{Market: "futures", HTTP: client},
		OKXPublic{HTTP: client},
	}
}

// LoadHistory downloads candles and funding for [Start, End], using the cache.
func LoadHistory(ctx context.Context, req HistoryRequest) (History, error) {
	if req.Symbol == "" {
		return History{}, fmt.Errorf("symbol is required")
	}
	if req.Interval == "" {
		req.Interval = "1h"
	}
	step, err := IntervalMS(req.Interval)
	if err != nil {
		return History{}, err
	}
	if !req.End.After(req.Start) {
		return History{}, fmt.Errorf("end must be after start")
	}
	sources := req.Sources
	if len(sources) == 0 {
		sources = DefaultCandleSources(req.HTTP)
	}
	fundingSources := req.Funding
	if len(fundingSources) == 0 {
		fundingSources = DefaultFundingSources(req.HTTP)
	}

	var candles []Candle
	used := map[string]int{}
	var failures []string
	for _, ym := range Months(req.Start, req.End) {
		got, name, err := loadMonth(ctx, req, sources, ym)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", ym, err))
			continue
		}
		candles = append(candles, got...)
		used[name]++
		if req.Progress != nil {
			req.Progress(fmt.Sprintf("%s %s %s from %s (%d bars)", req.Symbol, req.Interval, ym, name, len(got)))
		}
	}
	candles = Clip(SortDedupCandles(candles), req.Start, req.End)
	expected := int((req.End.UnixMilli()-req.Start.UnixMilli())/step) + 1
	if expected < 1 {
		expected = 1
	}
	coverage := float64(len(candles)) / float64(expected)
	if len(candles) == 0 {
		return History{}, fmt.Errorf("no candles for %s: %s", req.Symbol, strings.Join(failures, "; "))
	}
	if coverage < 0.85 {
		return History{}, fmt.Errorf("incomplete candles for %s: got %d, expected about %d (%.0f%%); %s",
			req.Symbol, len(candles), expected, coverage*100, strings.Join(failures, "; "))
	}

	var funding []Funding
	fused := map[string]int{}
	for _, ym := range Months(req.Start, req.End) {
		got, name, err := loadFundingMonth(ctx, req, fundingSources, ym)
		if err != nil {
			continue
		}
		funding = append(funding, got...)
		fused[name]++
	}
	funding = SortDedupFunding(funding)
	var clipped []Funding
	for _, f := range funding {
		if f.Time >= req.Start.UnixMilli() && f.Time <= req.End.UnixMilli() {
			clipped = append(clipped, f)
		}
	}

	return History{
		Candles:       candles,
		Funding:       clipped,
		CandleSource:  summarizeSources(used),
		FundingSource: summarizeSources(fused),
		ExpectedBars:  expected,
		Coverage:      coverage,
	}, nil
}

// LoadRecent tries recent sources until one returns candles.
func LoadRecent(ctx context.Context, symbol, interval string, limit int, sources []RecentSource, client *http.Client) ([]Candle, string, error) {
	if len(sources) == 0 {
		sources = DefaultRecentSources(client)
	}
	var errs []string
	for _, src := range sources {
		cs, err := src.Recent(ctx, symbol, interval, limit)
		if err != nil || len(cs) == 0 {
			if err == nil {
				err = fmt.Errorf("empty")
			}
			errs = append(errs, fmt.Sprintf("%s: %v", src.Name(), err))
			continue
		}
		return cs, src.Name(), nil
	}
	return nil, "", fmt.Errorf("no recent candles for %s: %s", symbol, strings.Join(errs, "; "))
}

func loadMonth(ctx context.Context, req HistoryRequest, sources []CandleSource, ym string) ([]Candle, string, error) {
	var errs []string
	for _, src := range sources {
		if req.CacheDir != "" {
			if cs, ok, err := readCandleCache(req.CacheDir, src.Name(), req.Symbol, req.Interval, ym); err != nil {
				return nil, "", err
			} else if ok {
				return cs, src.Name(), nil
			}
		}
		cs, err := src.FetchMonth(ctx, req.Symbol, req.Interval, ym)
		if err != nil || len(cs) == 0 {
			if err == nil {
				err = fmt.Errorf("empty")
			}
			errs = append(errs, fmt.Sprintf("%s: %v", src.Name(), err))
			continue
		}
		if req.CacheDir != "" {
			if err := writeCandleCache(req.CacheDir, src.Name(), req.Symbol, req.Interval, ym, cs); err != nil {
				return nil, "", err
			}
		}
		return cs, src.Name(), nil
	}
	return nil, "", fmt.Errorf("%s", strings.Join(errs, "; "))
}

func loadFundingMonth(ctx context.Context, req HistoryRequest, sources []FundingSource, ym string) ([]Funding, string, error) {
	var errs []string
	for _, src := range sources {
		if req.CacheDir != "" {
			if fs, ok, err := readFundingCache(req.CacheDir, src.Name(), req.Symbol, ym); err != nil {
				return nil, "", err
			} else if ok {
				return fs, src.Name(), nil
			}
		}
		fs, err := src.FetchFundingMonth(ctx, req.Symbol, ym)
		if err != nil || len(fs) == 0 {
			if err == nil {
				err = fmt.Errorf("empty")
			}
			errs = append(errs, fmt.Sprintf("%s: %v", src.Name(), err))
			continue
		}
		if req.CacheDir != "" {
			if err := writeFundingCache(req.CacheDir, src.Name(), req.Symbol, ym, fs); err != nil {
				return nil, "", err
			}
		}
		return fs, src.Name(), nil
	}
	return nil, "", fmt.Errorf("%s", strings.Join(errs, "; "))
}

func summarizeSources(used map[string]int) string {
	if len(used) == 0 {
		return "none"
	}
	type pair struct {
		name string
		n    int
	}
	ps := make([]pair, 0, len(used))
	for n, c := range used {
		ps = append(ps, pair{n, c})
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].n == ps[j].n {
			return ps[i].name < ps[j].name
		}
		return ps[i].n > ps[j].n
	})
	parts := make([]string, len(ps))
	for i, p := range ps {
		parts[i] = fmt.Sprintf("%s(%d)", p.name, p.n)
	}
	return strings.Join(parts, "+")
}

func candleCachePath(dir, source, symbol, interval, ym string) string {
	return filepath.Join(dir, "candles", source, symbol, interval, ym+".csv")
}

func fundingCachePath(dir, source, symbol, ym string) string {
	return filepath.Join(dir, "funding", source, symbol, ym+".csv")
}

func readCandleCache(dir, source, symbol, interval, ym string) ([]Candle, bool, error) {
	f, err := os.Open(candleCachePath(dir, source, symbol, interval, ym))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()
	cs, err := ParseBinanceKlineCSV(f)
	if err != nil || len(cs) == 0 {
		return nil, false, err
	}
	return cs, true, nil
}

func writeCandleCache(dir, source, symbol, interval, ym string, cs []Candle) error {
	path := candleCachePath(dir, source, symbol, interval, ym)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, c := range cs {
		if err := w.Write([]string{
			strconv.FormatInt(c.OpenTime, 10),
			strconv.FormatFloat(c.Open, 'f', -1, 64),
			strconv.FormatFloat(c.High, 'f', -1, 64),
			strconv.FormatFloat(c.Low, 'f', -1, 64),
			strconv.FormatFloat(c.Close, 'f', -1, 64),
			strconv.FormatFloat(c.Volume, 'f', -1, 64),
			strconv.FormatInt(c.CloseTime, 10),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readFundingCache(dir, source, symbol, ym string) ([]Funding, bool, error) {
	f, err := os.Open(fundingCachePath(dir, source, symbol, ym))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()
	fs, err := ParseFundingCSV(f)
	if err != nil || len(fs) == 0 {
		return nil, false, err
	}
	return fs, true, nil
}

func writeFundingCache(dir, source, symbol, ym string, fs []Funding) error {
	path := fundingCachePath(dir, source, symbol, ym)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, f := range fs {
		if err := w.Write([]string{
			strconv.FormatInt(f.Time, 10),
			"8",
			strconv.FormatFloat(f.Rate, 'f', -1, 64),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func readAllLimit(r io.Reader, n int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, n))
}
