package grokdesk

// Live Binance USDT-M futures client used ONLY by cmd/grokdesk-live (the real-money test runner).
// The paper binary (cmd/grokdesk) never links a signing path: it has no keys and unsets them.
//
// Safety properties enforced here, at the lowest level, so no caller can skip them:
//   - every mutating request is refused unless DRY_RUN is off AND the LIVE_GO file exists
//     (risk-reducing requests - reduce-only closes and cancels - only need DRY_RUN off, so removing
//     LIVE_GO pauses new entries without stranding an open position);
//   - HTTP 418/429 is final: the shared ban file is written, a *BanError is returned, nothing retries;
//   - while the shared ban file is active no request (read or write) is sent;
//   - errors never contain the API key, the secret, or a signed URL.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const liveDefaultBase = "https://fapi.binance.com"

var (
	ErrDryRun = errors.New("live: DRY_RUN is on, no order sent")
	ErrNoGo   = errors.New("live: LIVE_GO file missing, no order sent")
)

// BanError is a 418/429 (or an active shared ban). It is final: the runner stops.
type BanError struct {
	Code int
	Body string
}

func (e *BanError) Error() string {
	return fmt.Sprintf("binance ban/back-off (http %d): %s", e.Code, e.Body)
}

// APIError is a non-200 Binance answer other than 418/429.
type APIError struct {
	HTTP int
	Code int
	Msg  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("binance api error http=%d code=%d msg=%s", e.HTTP, e.Code, e.Msg)
}

// LiveGate decides whether a mutating request may leave the process.
type LiveGate struct {
	DryRun bool
	GoFile string
	// Testnet marks the Binance futures demo/testnet host (fake money): it needs DRY_RUN=0 but not LIVE_GO.
	Testnet bool
}

// Allow reports nil when the request may be sent. reduce marks risk-reducing requests.
func (g LiveGate) Allow(reduce bool) error {
	if g.DryRun {
		return ErrDryRun
	}
	if reduce || g.Testnet {
		return nil
	}
	if g.GoFile == "" {
		return ErrNoGo
	}
	if _, err := os.Stat(g.GoFile); err != nil {
		return ErrNoGo
	}
	return nil
}

// SymRules are the exchange filters of one symbol that matter for sizing.
type SymRules struct {
	Symbol       string
	Status       string
	ContractType string
	Step         float64 // LOT_SIZE.stepSize (or MARKET_LOT_SIZE when larger)
	MinQty       float64
	MaxQty       float64 // MARKET_LOT_SIZE.maxQty when present, else LOT_SIZE.maxQty
	Tick         float64
	MinNotional  float64
}

type ExPos struct {
	Symbol string
	Amt    float64 // signed: >0 long, <0 short
	Entry  float64
	Mark   float64
	UPnL   float64
	Lev    int
	Margin string // ISOLATED / CROSSED
}

type ExAccount struct {
	MarginBalance    float64
	WalletBalance    float64
	Available        float64
	UnrealizedProfit float64
}

type ExFill struct {
	OrderID  int64
	Status   string
	AvgPrice float64
	Qty      float64
}

type ExTrade struct {
	OrderID    int64
	Side       string
	Price      float64
	Qty        float64
	RealizedPL float64
	Commission float64
	Asset      string
	Time       int64
}

// LiveAPI is what the live runner needs from the exchange. LiveClient implements it; tests use a fake.
type LiveAPI interface {
	Rules(ctx context.Context, sym string) (SymRules, error)
	// MarkPrice is the mark price on the order host (differs from production on the testnet).
	MarkPrice(ctx context.Context, sym string) (float64, error)
	Account(ctx context.Context) (ExAccount, error)
	Positions(ctx context.Context) ([]ExPos, error)
	DualSide(ctx context.Context) (bool, error)
	MultiAssets(ctx context.Context) (bool, error)
	SetIsolated(ctx context.Context, sym string) error
	SetLeverage(ctx context.Context, sym string, lev int) (int, error)
	Market(ctx context.Context, sym, side string, qty float64, reduce bool, clientID string) (ExFill, error)
	StopOrder(ctx context.Context, sym, closeSide, kind string, trigger float64, clientID string) (int64, error)
	CancelAlgos(ctx context.Context, sym string) error
	Trades(ctx context.Context, sym string, sinceMS int64) ([]ExTrade, error)
}

// LiveClient talks to fapi.binance.com. Key and Secret may be empty (public calls only).
type LiveClient struct {
	Base   string
	Key    string
	Secret string
	HTTP   *http.Client
	Gate   LiveGate

	offset  atomic.Int64
	synced  atomic.Int64
	Sent    atomic.Int64 // mutating requests that actually left the process
	mu      sync.Mutex
	rules   map[string]SymRules
	rulesAt time.Time
}

func NewLiveClient(key, secret string, gate LiveGate) *LiveClient {
	return &LiveClient{Base: liveDefaultBase, Key: key, Secret: secret, Gate: gate, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (c *LiveClient) base() string {
	if c.Base != "" {
		return strings.TrimRight(c.Base, "/")
	}
	return liveDefaultBase
}

func (c *LiveClient) sign(q url.Values) string {
	ts := time.Now().UnixMilli() + c.offset.Load()
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("recvWindow", "5000")
	h := hmac.New(sha256.New, []byte(c.Secret))
	h.Write([]byte(q.Encode()))
	return hex.EncodeToString(h.Sum(nil))
}

// SyncTime sets the server-clock offset (public call). Called at start and every 10 minutes.
func (c *LiveClient) SyncTime(ctx context.Context) error {
	var v struct {
		ServerTime int64 `json:"serverTime"`
	}
	local := time.Now().UnixMilli()
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/time", nil, false, false, false)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &v); err != nil || v.ServerTime == 0 {
		return fmt.Errorf("bad /time answer")
	}
	c.offset.Store(v.ServerTime - (local+time.Now().UnixMilli())/2)
	c.synced.Store(time.Now().UnixMilli())
	return nil
}

func (c *LiveClient) maybeSync(ctx context.Context) error {
	if time.Now().UnixMilli()-c.synced.Load() > 10*60*1000 {
		if err := c.SyncTime(ctx); err != nil {
			var be *BanError
			if errors.As(err, &be) {
				return err
			}
		}
	}
	return nil
}

// do sends one request, once. mutating requests pass through the gate first.
func (c *LiveClient) do(ctx context.Context, method, path string, q url.Values, signed, mutating, reduce bool) ([]byte, error) {
	if mutating {
		if err := c.Gate.Allow(reduce); err != nil {
			return nil, err
		}
	}
	if signed && (c.Key == "" || c.Secret == "") {
		return nil, errors.New("live: no API key configured (public calls only)")
	}
	if u := sharedBanUntil(); u.After(time.Now()) {
		return nil, &BanError{Code: 418, Body: "shared ban file active until " + u.Format(time.RFC3339) + " (no request sent)"}
	}
	if q == nil {
		q = url.Values{}
	}
	if signed {
		if err := c.maybeSync(ctx); err != nil {
			return nil, err
		}
		q.Set("signature", c.sign(q))
	}
	var req *http.Request
	var err error
	if method == http.MethodPost {
		req, err = http.NewRequestWithContext(ctx, method, c.base()+path, strings.NewReader(q.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	} else {
		u := c.base() + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		req, err = http.NewRequestWithContext(ctx, method, u, nil)
	}
	if err != nil {
		return nil, errors.New("live: cannot build request")
	}
	if signed {
		req.Header.Set("X-MBX-APIKEY", c.Key)
	}
	req.Header.Set("User-Agent", "grokdesk-live")
	if mutating {
		c.Sent.Add(1)
	}
	cl := c.HTTP
	if cl == nil {
		cl = http.DefaultClient
	}
	resp, err := cl.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // url.Error carries the full URL (with the signature): keep only the cause
			return nil, fmt.Errorf("live: %s %s: %v", method, path, ue.Err)
		}
		return nil, fmt.Errorf("live: %s %s failed", method, path)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	switch {
	case resp.StatusCode == 200:
		return body, nil
	case resp.StatusCode == 418 || resp.StatusCode == 429:
		sharedBanRecord(resp.StatusCode, string(body), resp.Header.Get("Retry-After"))
		return nil, &BanError{Code: resp.StatusCode, Body: trunc(string(body), 160)}
	}
	ae := &APIError{HTTP: resp.StatusCode}
	var j struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if json.Unmarshal(body, &j) == nil && j.Code != 0 {
		ae.Code, ae.Msg = j.Code, j.Msg
	} else {
		ae.Msg = trunc(string(body), 160)
	}
	return nil, ae
}

func fnum(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }

func (c *LiveClient) Rules(ctx context.Context, sym string) (SymRules, error) {
	c.mu.Lock()
	if time.Since(c.rulesAt) < 6*time.Hour && c.rules != nil {
		r, ok := c.rules[sym]
		c.mu.Unlock()
		if !ok {
			return SymRules{}, fmt.Errorf("%s not in exchangeInfo", sym)
		}
		return r, nil
	}
	c.mu.Unlock()
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/exchangeInfo", nil, false, false, false)
	if err != nil {
		return SymRules{}, err
	}
	m, err := parseRules(b)
	if err != nil {
		return SymRules{}, err
	}
	c.mu.Lock()
	c.rules, c.rulesAt = m, time.Now()
	c.mu.Unlock()
	r, ok := m[sym]
	if !ok {
		return SymRules{}, fmt.Errorf("%s not in exchangeInfo", sym)
	}
	return r, nil
}

func parseRules(b []byte) (map[string]SymRules, error) {
	var info struct {
		Symbols []struct {
			Symbol       string `json:"symbol"`
			Status       string `json:"status"`
			ContractType string `json:"contractType"`
			Filters      []struct {
				Type        string `json:"filterType"`
				MinQty      string `json:"minQty"`
				MaxQty      string `json:"maxQty"`
				Step        string `json:"stepSize"`
				Tick        string `json:"tickSize"`
				Notional    string `json:"notional"`
				MinNotional string `json:"minNotional"`
			} `json:"filters"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(b, &info); err != nil {
		return nil, fmt.Errorf("exchangeInfo: %w", err)
	}
	out := map[string]SymRules{}
	for _, s := range info.Symbols {
		r := SymRules{Symbol: s.Symbol, Status: s.Status, ContractType: s.ContractType}
		var mktMax, mktStep, mktMin float64
		for _, f := range s.Filters {
			switch f.Type {
			case "LOT_SIZE":
				r.Step, r.MinQty, r.MaxQty = fnum(f.Step), fnum(f.MinQty), fnum(f.MaxQty)
			case "MARKET_LOT_SIZE":
				mktStep, mktMin, mktMax = fnum(f.Step), fnum(f.MinQty), fnum(f.MaxQty)
			case "PRICE_FILTER":
				r.Tick = fnum(f.Tick)
			case "MIN_NOTIONAL":
				r.MinNotional = fnum(f.Notional)
				if r.MinNotional == 0 {
					r.MinNotional = fnum(f.MinNotional)
				}
			}
		}
		if mktStep > r.Step {
			r.Step = mktStep
		}
		if mktMin > r.MinQty {
			r.MinQty = mktMin
		}
		if mktMax > 0 && (r.MaxQty == 0 || mktMax < r.MaxQty) {
			r.MaxQty = mktMax
		}
		out[s.Symbol] = r
	}
	if len(out) < 50 {
		return nil, fmt.Errorf("exchangeInfo has only %d symbols", len(out))
	}
	return out, nil
}

func (c *LiveClient) MarkPrice(ctx context.Context, sym string) (float64, error) {
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/premiumIndex", url.Values{"symbol": {sym}}, false, false, false)
	if err != nil {
		return 0, err
	}
	var v struct {
		Mark string `json:"markPrice"`
	}
	if err := json.Unmarshal(b, &v); err != nil || fnum(v.Mark) <= 0 {
		return 0, fmt.Errorf("mark price for %s unreadable", sym)
	}
	return fnum(v.Mark), nil
}

func (c *LiveClient) Account(ctx context.Context) (ExAccount, error) {
	b, err := c.do(ctx, http.MethodGet, "/fapi/v2/account", nil, true, false, false)
	if err != nil {
		return ExAccount{}, err
	}
	var a struct {
		Margin string `json:"totalMarginBalance"`
		Wallet string `json:"totalWalletBalance"`
		Avail  string `json:"availableBalance"`
		UPnL   string `json:"totalUnrealizedProfit"`
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return ExAccount{}, fmt.Errorf("account: %w", err)
	}
	return ExAccount{MarginBalance: fnum(a.Margin), WalletBalance: fnum(a.Wallet), Available: fnum(a.Avail), UnrealizedProfit: fnum(a.UPnL)}, nil
}

func (c *LiveClient) Positions(ctx context.Context) ([]ExPos, error) {
	b, err := c.do(ctx, http.MethodGet, "/fapi/v2/positionRisk", nil, true, false, false)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Symbol string `json:"symbol"`
		Amt    string `json:"positionAmt"`
		Entry  string `json:"entryPrice"`
		Mark   string `json:"markPrice"`
		UPnL   string `json:"unRealizedProfit"`
		Lev    string `json:"leverage"`
		Margin string `json:"marginType"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("positionRisk: %w", err)
	}
	var out []ExPos
	for _, r := range rows {
		if a := fnum(r.Amt); a != 0 {
			lev, _ := strconv.Atoi(r.Lev)
			out = append(out, ExPos{r.Symbol, a, fnum(r.Entry), fnum(r.Mark), fnum(r.UPnL), lev, strings.ToUpper(r.Margin)})
		}
	}
	return out, nil
}

func (c *LiveClient) DualSide(ctx context.Context) (bool, error) {
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/positionSide/dual", nil, true, false, false)
	if err != nil {
		return false, err
	}
	var v struct {
		Dual bool `json:"dualSidePosition"`
	}
	return v.Dual, json.Unmarshal(b, &v)
}

func (c *LiveClient) MultiAssets(ctx context.Context) (bool, error) {
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/multiAssetsMargin", nil, true, false, false)
	if err != nil {
		return false, err
	}
	var v struct {
		Multi bool `json:"multiAssetsMargin"`
	}
	return v.Multi, json.Unmarshal(b, &v)
}

func (c *LiveClient) SetIsolated(ctx context.Context, sym string) error {
	_, err := c.do(ctx, http.MethodPost, "/fapi/v1/marginType", url.Values{"symbol": {sym}, "marginType": {"ISOLATED"}}, true, true, false)
	var ae *APIError
	if errors.As(err, &ae) && ae.Code == -4046 { // "No need to change margin type"
		return nil
	}
	return err
}

func (c *LiveClient) SetLeverage(ctx context.Context, sym string, lev int) (int, error) {
	b, err := c.do(ctx, http.MethodPost, "/fapi/v1/leverage", url.Values{"symbol": {sym}, "leverage": {strconv.Itoa(lev)}}, true, true, false)
	if err != nil {
		return 0, err
	}
	var v struct {
		Leverage int `json:"leverage"`
	}
	if json.Unmarshal(b, &v) != nil || v.Leverage <= 0 {
		return 0, errors.New("leverage: unreadable answer")
	}
	return v.Leverage, nil
}

// FormatDecimals renders v with as many decimals as step has (step 0.001 -> 3).
func FormatDecimals(v, step float64) string {
	return strconv.FormatFloat(v, 'f', stepDecimals(step), 64)
}

func stepDecimals(step float64) int {
	if step <= 0 {
		return 8
	}
	s := strconv.FormatFloat(step, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return len(s) - i - 1
	}
	return 0
}

// FloorToStep rounds v down to a multiple of step.
func FloorToStep(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Floor(v/step+1e-9) * step
}

func (c *LiveClient) Market(ctx context.Context, sym, side string, qty float64, reduce bool, clientID string) (ExFill, error) {
	rules, err := c.Rules(ctx, sym)
	if err != nil {
		return ExFill{}, err
	}
	q := url.Values{"symbol": {sym}, "side": {side}, "type": {"MARKET"}, "quantity": {FormatDecimals(qty, rules.Step)}, "newOrderRespType": {"RESULT"}}
	if reduce {
		q.Set("reduceOnly", "true")
	}
	if clientID != "" {
		q.Set("newClientOrderId", clientID)
	}
	b, err := c.do(ctx, http.MethodPost, "/fapi/v1/order", q, true, true, reduce)
	if err != nil {
		return ExFill{}, err
	}
	var o struct {
		ID     int64  `json:"orderId"`
		Status string `json:"status"`
		Avg    string `json:"avgPrice"`
		Exec   string `json:"executedQty"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return ExFill{}, fmt.Errorf("order answer: %w", err)
	}
	return ExFill{OrderID: o.ID, Status: o.Status, AvgPrice: fnum(o.Avg), Qty: fnum(o.Exec)}, nil
}

// StopOrder places a conditional close-position order (algo API): kind STOP_MARKET or TAKE_PROFIT_MARKET.
// Triggers on the last price (CONTRACT_PRICE) to match the candle-based paper engine.
func (c *LiveClient) StopOrder(ctx context.Context, sym, closeSide, kind string, trigger float64, clientID string) (int64, error) {
	rules, err := c.Rules(ctx, sym)
	if err != nil {
		return 0, err
	}
	q := url.Values{"symbol": {sym}, "side": {closeSide}, "type": {kind}, "algoType": {"CONDITIONAL"}, "closePosition": {"true"},
		"triggerPrice": {FormatDecimals(trigger, rules.Tick)}, "workingType": {"CONTRACT_PRICE"}}
	if clientID != "" {
		q.Set("clientAlgoId", clientID)
	}
	b, err := c.do(ctx, http.MethodPost, "/fapi/v1/algoOrder", q, true, true, false)
	if err != nil {
		return 0, err
	}
	var v struct {
		ID int64 `json:"algoId"`
	}
	if json.Unmarshal(b, &v) != nil || v.ID == 0 {
		return 0, errors.New("algo order: unreadable answer")
	}
	return v.ID, nil
}

func (c *LiveClient) CancelAlgos(ctx context.Context, sym string) error {
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/openAlgoOrders", url.Values{"symbol": {sym}}, true, false, false)
	if err != nil {
		return err
	}
	var rows []struct {
		ID int64 `json:"algoId"`
	}
	if json.Unmarshal(b, &rows) != nil {
		var w struct {
			Orders []struct {
				ID int64 `json:"algoId"`
			} `json:"algoOrders"`
		}
		if err := json.Unmarshal(b, &w); err != nil {
			return fmt.Errorf("openAlgoOrders: %w", err)
		}
		rows = w.Orders
	}
	var first error
	for _, r := range rows {
		_, err := c.do(ctx, http.MethodDelete, "/fapi/v1/algoOrder", url.Values{"symbol": {sym}, "algoId": {strconv.FormatInt(r.ID, 10)}}, true, true, true)
		if err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (c *LiveClient) Trades(ctx context.Context, sym string, sinceMS int64) ([]ExTrade, error) {
	q := url.Values{"symbol": {sym}, "limit": {"200"}}
	if sinceMS > 0 {
		q.Set("startTime", strconv.FormatInt(sinceMS, 10))
	}
	b, err := c.do(ctx, http.MethodGet, "/fapi/v1/userTrades", q, true, false, false)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		OrderID int64  `json:"orderId"`
		Side    string `json:"side"`
		Price   string `json:"price"`
		Qty     string `json:"qty"`
		PnL     string `json:"realizedPnl"`
		Comm    string `json:"commission"`
		Asset   string `json:"commissionAsset"`
		Time    int64  `json:"time"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("userTrades: %w", err)
	}
	out := make([]ExTrade, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExTrade{r.OrderID, r.Side, fnum(r.Price), fnum(r.Qty), fnum(r.PnL), fnum(r.Comm), r.Asset, r.Time})
	}
	return out, nil
}
