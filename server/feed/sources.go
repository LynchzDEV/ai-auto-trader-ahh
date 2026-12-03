package feed

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// VisionArchive reads monthly kline and funding zips from data.binance.vision.
type VisionArchive struct {
	Market string // "futures" or "spot"
	HTTP   *http.Client
}

func (v VisionArchive) Name() string {
	if v.Market == "spot" {
		return "binance-vision-spot"
	}
	return "binance-vision-futures"
}

func (v VisionArchive) klineURL(symbol, interval, ym string) string {
	if v.Market == "spot" {
		return fmt.Sprintf("https://data.binance.vision/data/spot/monthly/klines/%s/%s/%s-%s-%s.zip", symbol, interval, symbol, interval, ym)
	}
	return fmt.Sprintf("https://data.binance.vision/data/futures/um/monthly/klines/%s/%s/%s-%s-%s.zip", symbol, interval, symbol, interval, ym)
}

// FetchMonth downloads one monthly kline zip.
func (v VisionArchive) FetchMonth(ctx context.Context, symbol, interval, ym string) ([]Candle, error) {
	body, err := getBytes(ctx, v.HTTP, v.klineURL(symbol, interval, ym))
	if err != nil {
		return nil, err
	}
	csvBytes, err := firstZipFile(body)
	if err != nil {
		return nil, err
	}
	return ParseBinanceKlineCSV(bytes.NewReader(csvBytes))
}

// FetchFundingMonth downloads one monthly futures funding zip.
// Spot archives have no funding; callers should skip this source for spot.
func (v VisionArchive) FetchFundingMonth(ctx context.Context, symbol, ym string) ([]Funding, error) {
	if v.Market == "spot" {
		return nil, fmt.Errorf("spot archive has no funding: %w", ErrUnavailable)
	}
	u := fmt.Sprintf("https://data.binance.vision/data/futures/um/monthly/fundingRate/%s/%s-fundingRate-%s.zip", symbol, symbol, ym)
	body, err := getBytes(ctx, v.HTTP, u)
	if err != nil {
		return nil, err
	}
	csvBytes, err := firstZipFile(body)
	if err != nil {
		return nil, err
	}
	return ParseFundingCSV(bytes.NewReader(csvBytes))
}

func firstZipFile(body []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, fmt.Errorf("zip: %w", err)
	}
	if len(zr.File) == 0 {
		return nil, fmt.Errorf("zip is empty")
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return readAllLimit(rc, 32<<20)
}

// VisionREST is the public spot kline API on data-api.binance.vision.
// It is reachable from hosts that receive HTTP 451 from api.binance.com.
type VisionREST struct {
	BaseURL string
	HTTP    *http.Client
}

func (v VisionREST) Name() string { return "binance-vision-rest" }

func (v VisionREST) base() string {
	if v.BaseURL != "" {
		return v.BaseURL
	}
	return "https://data-api.binance.vision"
}

// FetchMonth pages spot klines for one calendar month.
func (v VisionREST) FetchMonth(ctx context.Context, symbol, interval, ym string) ([]Candle, error) {
	start, err := time.Parse("2006-01", ym)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 1, 0).Add(-time.Millisecond)
	return v.fetchRange(ctx, symbol, interval, start.UnixMilli(), end.UnixMilli(), 1000)
}

// Recent returns the latest bars, including the forming bar when the API sends one.
func (v VisionREST) Recent(ctx context.Context, symbol, interval string, limit int) ([]Candle, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	u := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=%s&limit=%d", v.base(), url.QueryEscape(symbol), url.QueryEscape(interval), limit)
	body, err := getBytes(ctx, v.HTTP, u)
	if err != nil {
		return nil, err
	}
	return ParseBinanceKlineJSON(body)
}

func (v VisionREST) fetchRange(ctx context.Context, symbol, interval string, start, end int64, limit int) ([]Candle, error) {
	var all []Candle
	cursor := start
	for pages := 0; pages < 20 && cursor <= end; pages++ {
		u := fmt.Sprintf("%s/api/v3/klines?symbol=%s&interval=%s&startTime=%d&endTime=%d&limit=%d",
			v.base(), url.QueryEscape(symbol), url.QueryEscape(interval), cursor, end, limit)
		body, err := getBytes(ctx, v.HTTP, u)
		if err != nil {
			return nil, err
		}
		batch, err := ParseBinanceKlineJSON(body)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		all = append(all, batch...)
		last := batch[len(batch)-1].OpenTime
		if last < cursor || len(batch) < limit {
			break
		}
		cursor = last + 1
	}
	return SortDedupCandles(all), nil
}

// FapiWWW is the public USDT-M futures kline API on www.binance.com.
// fapi.binance.com returns HTTP 451 from this host, but this path works and
// covers futures-only symbols such as 1000PEPEUSDT that data-api.binance.vision
// spot klines reject. Local paper-mode fix; not pushed.
type FapiWWW struct {
	BaseURL string
	HTTP    *http.Client
}

func (f FapiWWW) Name() string { return "binance-fapi-www" }

func (f FapiWWW) base() string {
	if f.BaseURL != "" {
		return f.BaseURL
	}
	return "https://www.binance.com"
}

func (f FapiWWW) Recent(ctx context.Context, symbol, interval string, limit int) ([]Candle, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 1500 {
		limit = 1500
	}
	u := fmt.Sprintf("%s/fapi/v1/klines?symbol=%s&interval=%s&limit=%d", f.base(), url.QueryEscape(symbol), url.QueryEscape(interval), limit)
	body, err := getBytes(ctx, f.HTTP, u)
	if err != nil {
		return nil, err
	}
	return ParseBinanceKlineJSON(body)
}

// OKXPublic reads public swap candles and funding from OKX.
type OKXPublic struct {
	BaseURL string
	HTTP    *http.Client
}

func (o OKXPublic) Name() string { return "okx-public" }

func (o OKXPublic) base() string {
	if o.BaseURL != "" {
		return o.BaseURL
	}
	return "https://www.okx.com"
}

func (o OKXPublic) FetchMonth(ctx context.Context, symbol, interval, ym string) ([]Candle, error) {
	start, err := time.Parse("2006-01", ym)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 1, 0).Add(-time.Millisecond)
	return o.fetchRange(ctx, symbol, interval, start.UnixMilli(), end.UnixMilli())
}

func (o OKXPublic) Recent(ctx context.Context, symbol, interval string, limit int) ([]Candle, error) {
	if limit <= 0 {
		limit = 200
	}
	bar, err := okxBar(interval)
	if err != nil {
		return nil, err
	}
	return o.page(ctx, symbol, bar, 0, limit)
}

func (o OKXPublic) fetchRange(ctx context.Context, symbol, interval string, start, end int64) ([]Candle, error) {
	bar, err := okxBar(interval)
	if err != nil {
		return nil, err
	}
	all, err := o.page(ctx, symbol, bar, end+1, 800)
	if err != nil {
		return nil, err
	}
	var clipped []Candle
	for _, c := range all {
		if c.OpenTime >= start && c.OpenTime <= end {
			clipped = append(clipped, c)
		}
	}
	return clipped, nil
}

// page walks OKX history newest-first. afterTS of 0 starts at now.
func (o OKXPublic) page(ctx context.Context, symbol, bar string, afterTS int64, want int) ([]Candle, error) {
	if want <= 0 {
		want = 100
	}
	inst := OKXInst(symbol)
	var all []Candle
	cursor := afterTS
	for pages := 0; pages < 20 && len(all) < want; pages++ {
		q := url.Values{}
		q.Set("instId", inst)
		q.Set("bar", bar)
		q.Set("limit", "100")
		if cursor > 0 {
			q.Set("after", strconv.FormatInt(cursor, 10))
		}
		u := o.base() + "/api/v5/market/history-candles?" + q.Encode()
		body, err := getBytes(ctx, o.HTTP, u)
		if err != nil {
			return nil, err
		}
		batch, err := ParseOKXCandles(body)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		all = append(all, batch...)
		oldest := batch[0].OpenTime
		if cursor > 0 && oldest >= cursor {
			break
		}
		cursor = oldest
		if len(batch) < 100 {
			break
		}
	}
	return SortDedupCandles(all), nil
}

// FetchFundingMonth pages OKX funding history for one month.
func (o OKXPublic) FetchFundingMonth(ctx context.Context, symbol, ym string) ([]Funding, error) {
	start, err := time.Parse("2006-01", ym)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 1, 0).UnixMilli()
	inst := OKXInst(symbol)
	var all []Funding
	cursor := end
	for pages := 0; pages < 8; pages++ {
		q := url.Values{}
		q.Set("instId", inst)
		q.Set("limit", "100")
		q.Set("after", strconv.FormatInt(cursor, 10))
		u := o.base() + "/api/v5/public/funding-rate-history?" + q.Encode()
		body, err := getBytes(ctx, o.HTTP, u)
		if err != nil {
			return nil, err
		}
		batch, err := ParseOKXFunding(body)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		all = append(all, batch...)
		oldest := batch[0].Time
		if oldest <= start.UnixMilli() || oldest >= cursor {
			break
		}
		cursor = oldest
	}
	var clipped []Funding
	for _, f := range all {
		if f.Time >= start.UnixMilli() && f.Time < end {
			clipped = append(clipped, f)
		}
	}
	return SortDedupFunding(clipped), nil
}

// BybitPublic reads public linear klines. This host currently returns HTTP 403
// from CloudFront; the source stays in the chain so a later unblock is used.
type BybitPublic struct {
	BaseURL string
	HTTP    *http.Client
}

func (b BybitPublic) Name() string { return "bybit-public" }

func (b BybitPublic) base() string {
	if b.BaseURL != "" {
		return b.BaseURL
	}
	return "https://api.bybit.com"
}

func (b BybitPublic) FetchMonth(ctx context.Context, symbol, interval, ym string) ([]Candle, error) {
	start, err := time.Parse("2006-01", ym)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 1, 0).Add(-time.Millisecond)
	iv, err := bybitInterval(interval)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/v5/market/kline?category=linear&symbol=%s&interval=%s&start=%d&end=%d&limit=1000",
		b.base(), url.QueryEscape(symbol), iv, start.UnixMilli(), end.UnixMilli())
	body, err := getBytes(ctx, b.HTTP, u)
	if err != nil {
		return nil, err
	}
	return ParseBybitKlines(body)
}

func (b BybitPublic) Recent(ctx context.Context, symbol, interval string, limit int) ([]Candle, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	iv, err := bybitInterval(interval)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/v5/market/kline?category=linear&symbol=%s&interval=%s&limit=%d",
		b.base(), url.QueryEscape(symbol), iv, limit)
	body, err := getBytes(ctx, b.HTTP, u)
	if err != nil {
		return nil, err
	}
	return ParseBybitKlines(body)
}

func okxBar(interval string) (string, error) {
	switch interval {
	case "1m", "5m", "15m":
		return interval, nil
	case "1h":
		return "1H", nil
	case "4h":
		return "4H", nil
	case "1d":
		return "1D", nil
	default:
		return "", fmt.Errorf("okx interval %q", interval)
	}
}

func bybitInterval(interval string) (string, error) {
	switch interval {
	case "1m":
		return "1", nil
	case "5m":
		return "5", nil
	case "15m":
		return "15", nil
	case "1h":
		return "60", nil
	case "4h":
		return "240", nil
	case "1d":
		return "D", nil
	default:
		return "", fmt.Errorf("bybit interval %q", interval)
	}
}
