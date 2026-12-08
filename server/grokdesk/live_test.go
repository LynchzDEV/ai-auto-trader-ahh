package grokdesk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// ---- LiveClient against a mocked exchange ----

type mockEx struct {
	hits   atomic.Int64
	paths  []string
	status int
	last   *http.Request
	lastQ  string
}

func (m *mockEx) srv(t *testing.T) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.hits.Add(1)
		m.paths = append(m.paths, r.Method+" "+r.URL.Path)
		m.last = r
		if r.Method == http.MethodPost {
			r.ParseForm()
			m.lastQ = r.PostForm.Encode()
		} else {
			m.lastQ = r.URL.RawQuery
		}
		if m.status != 0 {
			w.WriteHeader(m.status)
			w.Write([]byte(`{"code":-1003,"msg":"Way too many requests; IP banned until 9999999999999"}`))
			return
		}
		switch r.URL.Path {
		case "/fapi/v1/order":
			w.Write([]byte(`{"orderId":42,"status":"FILLED","avgPrice":"100.5","executedQty":"2.5"}`))
		case "/fapi/v1/algoOrder":
			if r.Method == http.MethodPost {
				w.Write([]byte(`{"algoId":77}`))
			} else {
				w.Write([]byte(`{}`))
			}
		case "/fapi/v1/leverage":
			w.Write([]byte(`{"leverage":10}`))
		case "/fapi/v1/marginType":
			w.Write([]byte(`{"code":200}`))
		case "/fapi/v1/time":
			w.Write([]byte(fmt.Sprintf(`{"serverTime":%d}`, time.Now().UnixMilli())))
		case "/fapi/v1/exchangeInfo":
			w.Write([]byte(exInfoJSON()))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func exInfoJSON() string {
	var sb strings.Builder
	sb.WriteString(`{"symbols":[`)
	for i := 0; i < 60; i++ {
		sym := fmt.Sprintf("S%dUSDT", i)
		if i == 0 {
			sym = "XUSDT"
		}
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(fmt.Sprintf(`{"symbol":"%s","status":"TRADING","contractType":"PERPETUAL","filters":[{"filterType":"PRICE_FILTER","tickSize":"0.01"},{"filterType":"LOT_SIZE","minQty":"0.1","maxQty":"1000","stepSize":"0.1"},{"filterType":"MARKET_LOT_SIZE","minQty":"0.1","maxQty":"500","stepSize":"0.1"},{"filterType":"MIN_NOTIONAL","notional":"5"}]}`, sym))
	}
	sb.WriteString(`]}`)
	return sb.String()
}

func banEnv(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "ban.json")
	t.Setenv("GROKDESK_BAN_FILE", p)
	banMu.Lock()
	banRead, banCache = time.Time{}, time.Time{}
	banMu.Unlock()
	return p
}

func TestGateDryRunSendsNothing(t *testing.T) {
	banEnv(t)
	m := &mockEx{}
	s := m.srv(t)
	c := NewLiveClient("k", "s", LiveGate{DryRun: true, GoFile: "/nonexistent"})
	c.Base = s.URL
	ctx := context.Background()
	if err := c.SetIsolated(ctx, "XUSDT"); !errors.Is(err, ErrDryRun) {
		t.Fatalf("isolated: %v", err)
	}
	if _, err := c.SetLeverage(ctx, "XUSDT", 5); !errors.Is(err, ErrDryRun) {
		t.Fatalf("leverage: %v", err)
	}
	if _, err := c.Market(ctx, "XUSDT", "BUY", 1, false, ""); !errors.Is(err, ErrDryRun) && err == nil {
		t.Fatalf("market: %v", err)
	}
	if _, err := c.Market(ctx, "XUSDT", "SELL", 1, true, ""); err == nil {
		t.Fatal("reduce-only close must also be refused in DRY_RUN")
	}
	if _, err := c.StopOrder(ctx, "XUSDT", "SELL", "STOP_MARKET", 90, ""); err == nil {
		t.Fatal("stop order must be refused in DRY_RUN")
	}
	if c.Sent.Load() != 0 {
		t.Fatalf("mutating requests sent in DRY_RUN: %d", c.Sent.Load())
	}
	for _, p := range m.paths {
		if !strings.HasPrefix(p, "GET ") {
			t.Fatalf("non-GET reached the exchange: %s", p)
		}
	}
}

func TestGateNeedsLiveGoFileForEntriesNotForReduce(t *testing.T) {
	banEnv(t)
	m := &mockEx{}
	s := m.srv(t)
	goFile := filepath.Join(t.TempDir(), "LIVE_GO")
	c := NewLiveClient("k", "s", LiveGate{DryRun: false, GoFile: goFile})
	c.Base = s.URL
	ctx := context.Background()
	if _, err := c.Market(ctx, "XUSDT", "BUY", 1, false, ""); !errors.Is(err, ErrNoGo) {
		t.Fatalf("entry without LIVE_GO: %v", err)
	}
	if _, err := c.StopOrder(ctx, "XUSDT", "SELL", "STOP_MARKET", 90, ""); !errors.Is(err, ErrNoGo) {
		t.Fatalf("stop without LIVE_GO: %v", err)
	}
	if err := c.SetIsolated(ctx, "XUSDT"); !errors.Is(err, ErrNoGo) {
		t.Fatalf("margin type without LIVE_GO: %v", err)
	}
	if _, err := c.Market(ctx, "XUSDT", "SELL", 1, true, ""); err != nil {
		t.Fatalf("reduce-only close must pass with DRY_RUN=0: %v", err)
	}
	os.WriteFile(goFile, nil, 0o644)
	f, err := c.Market(ctx, "XUSDT", "BUY", 2.5, false, "cid")
	if err != nil || f.OrderID != 42 || f.Qty != 2.5 || f.AvgPrice != 100.5 {
		t.Fatalf("entry with LIVE_GO: %+v %v", f, err)
	}
}

func TestSignedRequestShape(t *testing.T) {
	banEnv(t)
	m := &mockEx{}
	s := m.srv(t)
	c := NewLiveClient("KEYVAL", "SECRETVAL", LiveGate{DryRun: false, GoFile: "/x"})
	c.Base = s.URL
	if _, err := c.Account(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.last.Header.Get("X-MBX-APIKEY") != "KEYVAL" {
		t.Fatal("api key header missing")
	}
	q, _ := url.ParseQuery(m.lastQ)
	sig := q.Get("signature")
	q.Del("signature")
	h := hmac.New(sha256.New, []byte("SECRETVAL"))
	h.Write([]byte(q.Encode()))
	if sig != hex.EncodeToString(h.Sum(nil)) {
		t.Fatal("bad signature")
	}
	if strings.Contains(m.last.URL.String(), "SECRETVAL") || strings.Contains(m.lastQ, "KEYVAL") {
		t.Fatal("secret material in the URL")
	}
}

func TestBanIsFinalAndSilencesAllRequests(t *testing.T) {
	ban := banEnv(t)
	m := &mockEx{status: 418}
	s := m.srv(t)
	c := NewLiveClient("k", "s", LiveGate{DryRun: false, GoFile: "/x"})
	c.Base = s.URL
	_, err := c.Account(context.Background())
	var be *BanError
	if !errors.As(err, &be) || be.Code != 418 {
		t.Fatalf("want BanError, got %v", err)
	}
	if m.hits.Load() != 1 {
		t.Fatalf("retried after 418: %d hits", m.hits.Load())
	}
	if _, e := os.Stat(ban); e != nil {
		t.Fatal("ban file not written")
	}
	m.status = 0
	if _, err := c.Positions(context.Background()); !errors.As(err, &be) {
		t.Fatalf("request during ban should be refused locally, got %v", err)
	}
	if m.hits.Load() != 1 {
		t.Fatal("a request was sent during the ban")
	}
}

func TestErrorsNeverCarrySignedURL(t *testing.T) {
	banEnv(t)
	c := NewLiveClient("k", "s", LiveGate{DryRun: false, GoFile: "/x"})
	c.Base = "http://127.0.0.1:1" // refused
	_, err := c.Account(context.Background())
	if err == nil || strings.Contains(err.Error(), "signature") || strings.Contains(err.Error(), "timestamp") {
		t.Fatalf("error leaks the signed URL: %v", err)
	}
}

func TestRoundingHelpers(t *testing.T) {
	if got := FloorToStep(2.57, 0.1); got < 2.499 || got > 2.501 {
		t.Fatal(got)
	}
	if FormatDecimals(2.5, 0.001) != "2.500" || FormatDecimals(7, 1) != "7" || FormatDecimals(0.5, 0.1) != "0.5" {
		t.Fatal("decimals")
	}
}

// ---- Live layer against a fake exchange ----

type fakeEx struct {
	rules      SymRules
	acct       ExAccount
	pos        map[string]ExPos
	orders     []string
	stopErr    error
	trades     []ExTrade
	algos      int
	levReturn  int
	testMark   float64
	nextID     int64
	fills      map[int64]ExFill
	openAlgos  map[string][]int64
	openOrders map[string][]int64
	cancelErr  error
	orderAvg   float64 // if Market returns 0, Order/Trades can supply this
	maxLev     int     // exchange bracket cap; 0 means unknown (config cap applies)
	rulesErr   error
	missing    map[string]bool
	limitErr   error // LimitClose answer (e.g. -5022 post-only would match)
}

func (f *fakeEx) Rules(ctx context.Context, sym string) (SymRules, error) {
	if f.rulesErr != nil {
		return SymRules{}, f.rulesErr
	}
	if f.missing[sym] {
		return SymRules{}, fmt.Errorf("%s not in exchangeInfo", sym)
	}
	return f.rules, nil
}
func (f *fakeEx) MarkPrice(ctx context.Context, sym string) (float64, error) {
	if f.testMark > 0 {
		return f.testMark, nil
	}
	return 100, nil
}
func (f *fakeEx) Account(ctx context.Context) (ExAccount, error) { return f.acct, nil }
func (f *fakeEx) Positions(ctx context.Context) ([]ExPos, error) {
	var o []ExPos
	for _, p := range f.pos {
		o = append(o, p)
	}
	return o, nil
}
func (f *fakeEx) DualSide(ctx context.Context) (bool, error)    { return false, nil }
func (f *fakeEx) MultiAssets(ctx context.Context) (bool, error) { return false, nil }
func (f *fakeEx) SetIsolated(ctx context.Context, sym string) error {
	f.orders = append(f.orders, "isolated "+sym)
	return nil
}
func (f *fakeEx) MaxLeverage(ctx context.Context, sym string) (int, error) {
	return f.maxLev, nil
}
func (f *fakeEx) SetLeverage(ctx context.Context, sym string, lev int) (int, error) {
	f.orders = append(f.orders, fmt.Sprintf("lev %s %d", sym, lev))
	if f.levReturn > 0 {
		return f.levReturn, nil
	}
	return lev, nil
}
func (f *fakeEx) Market(ctx context.Context, sym, side string, qty float64, reduce bool, id string) (ExFill, error) {
	f.orders = append(f.orders, fmt.Sprintf("market %s %s %g reduce=%v", sym, side, qty, reduce))
	if reduce {
		delete(f.pos, sym)
	} else {
		amt := qty
		if side == "SELL" {
			amt = -qty
		}
		f.pos[sym] = ExPos{Symbol: sym, Amt: amt, Entry: 100, Mark: 100}
	}
	f.nextID++
	avg := 100.0
	if f.orderAvg != 0 || (f.orderAvg == 0 && false) {
	}
	report := 100.0
	if f.orderAvg < 0 { // sentinel: report 0 on the RESULT, real avg lives on Order/Trades
		report = 0
		avg = -f.orderAvg
	} else if f.orderAvg > 0 {
		report, avg = f.orderAvg, f.orderAvg
	}
	fill := ExFill{OrderID: f.nextID, Status: "FILLED", AvgPrice: report, Qty: qty}
	f.fills[fill.OrderID] = ExFill{OrderID: fill.OrderID, Status: "FILLED", AvgPrice: avg, Qty: qty}
	px := avg
	if px <= 0 {
		px = 100
	}
	f.trades = append(f.trades, ExTrade{OrderID: fill.OrderID, Side: side, Price: px, Qty: qty, RealizedPL: 0, Commission: 0.03, Asset: "USDT", Time: time.Now().UnixMilli()})
	if reduce && len(f.trades) >= 2 {
		// close: small realized loss so the smoke can see a non-zero PnL
		f.trades[len(f.trades)-1].RealizedPL = -0.12
	}
	return fill, nil
}
func (f *fakeEx) Order(ctx context.Context, sym string, id int64) (ExFill, error) {
	if fill, ok := f.fills[id]; ok {
		return fill, nil
	}
	return ExFill{}, fmt.Errorf("order %d not found", id)
}
func (f *fakeEx) OpenAlgos(ctx context.Context, sym string) ([]int64, error) {
	return append([]int64{}, f.openAlgos[sym]...), nil
}
func (f *fakeEx) OpenOrders(ctx context.Context, sym string) ([]int64, error) {
	return append([]int64{}, f.openOrders[sym]...), nil
}
func (f *fakeEx) StopOrder(ctx context.Context, sym, side, kind string, trig float64, id string) (int64, error) {
	if f.stopErr != nil && kind == "STOP_MARKET" {
		return 0, f.stopErr
	}
	f.algos++
	f.orders = append(f.orders, fmt.Sprintf("%s %s %s %g", kind, sym, side, trig))
	idN := int64(f.algos)
	f.openAlgos[sym] = append(f.openAlgos[sym], idN)
	return idN, nil
}
func (f *fakeEx) CancelAlgos(ctx context.Context, sym string) error {
	f.orders = append(f.orders, "cancel_algos "+sym)
	if f.cancelErr != nil {
		// already-gone: only OK if we also clear the lists (mirrors LiveClient)
		if alreadyGone(f.cancelErr) && len(f.openAlgos[sym]) == 0 && len(f.openOrders[sym]) == 0 {
			return nil
		}
		if alreadyGone(f.cancelErr) {
			return fmt.Errorf("open orders remain after cancel: algos %v orders %v", f.openAlgos[sym], f.openOrders[sym])
		}
		return f.cancelErr
	}
	delete(f.openAlgos, sym)
	delete(f.openOrders, sym)
	return nil
}
func (f *fakeEx) LimitClose(ctx context.Context, sym, side string, qty, price float64, id string) (int64, error) {
	if f.limitErr != nil {
		return 0, f.limitErr
	}
	f.nextID++
	f.orders = append(f.orders, fmt.Sprintf("LIMIT GTX reduceOnly %s %s %g @%g", sym, side, qty, price))
	f.fills[f.nextID] = ExFill{OrderID: f.nextID, Status: "NEW"}
	f.openOrders[sym] = append(f.openOrders[sym], f.nextID)
	return f.nextID, nil
}
func (f *fakeEx) CancelOrder(ctx context.Context, sym string, id int64) error {
	f.orders = append(f.orders, fmt.Sprintf("cancel_order %s %d", sym, id))
	var keep []int64
	for _, o := range f.openOrders[sym] {
		if o != id {
			keep = append(keep, o)
		}
	}
	f.openOrders[sym] = keep
	if fl, ok := f.fills[id]; ok && (fl.Status == "NEW" || fl.Status == "PARTIALLY_FILLED") {
		fl.Status = "CANCELED"
		f.fills[id] = fl
	}
	return nil
}
func (f *fakeEx) Trades(ctx context.Context, sym string, since int64) ([]ExTrade, error) {
	return f.trades, nil
}

func newFake() *fakeEx {
	return &fakeEx{pos: map[string]ExPos{}, fills: map[int64]ExFill{}, openAlgos: map[string][]int64{}, openOrders: map[string][]int64{},
		acct:  ExAccount{MarginBalance: 150, WalletBalance: 150, Available: 150},
		rules: SymRules{Symbol: "XUSDT", Status: "TRADING", Step: 0.1, MinQty: 0.1, MaxQty: 500, Tick: 0.01, MinNotional: 5}}
}

func liveDesk(t *testing.T, api LiveAPI, dry bool) (*Desk, *Live) {
	banEnv(t)
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.KillFile = filepath.Join(d.C.OpsDir, "state", "KILL")
	d.C.Rules.Enabled = true
	d.C.Rules.Legs = []RuleLeg{{Name: "W", Kind: "wick"}}
	d.B.Initial, d.B.Cash, d.B.DayStart = 150, 150, 150
	os.MkdirAll(filepath.Join(d.C.OpsDir, "state"), 0o755)
	os.MkdirAll(filepath.Join(d.C.OpsDir, "logs"), 0o755)
	goFile := filepath.Join(d.C.OpsDir, "LIVE_GO")
	os.WriteFile(goFile, nil, 0o644)
	cfg := LiveConfig{GoFile: goFile, CapitalCapUSDT: 150} // fixtures assume the 150 cap (105 kill)
	if err := d.EnableLive(api, cfg, LiveGate{DryRun: dry, GoFile: goFile}, dry); err != nil {
		t.Fatal(err)
	}
	if err := d.Live.Preflight(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	return d, d.Live
}

func TestPlanSizingAndMinimums(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	// 225 USDT notional at mark 100 -> 2.2 qty, rounded down to step 0.1
	p, err := l.Plan(ctx, d, "XUSDT", "short", 225, 150, 100, 10, 103.456, 95)
	if err != nil {
		t.Fatal(err)
	}
	if p.Qty != 2.2 || p.Lev != 10 || p.Scale != 1 || math.Abs(p.Stop-103.46) > 1e-9 {
		t.Fatalf("bad plan %+v", p)
	}
	// paper equity grew to 300 while the cap is 150: size is halved
	p, err = l.Plan(ctx, d, "XUSDT", "short", 450, 300, 100, 10, 103, 95)
	if err != nil || p.Scale != 0.5 || p.Qty != 2.2 {
		t.Fatalf("cap scaling: %+v %v", p, err)
	}
	// leverage above the hard cap is clipped
	p, _ = l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 25, 97, 105)
	if p.Lev != 10 {
		t.Fatalf("leverage not capped: %d", p.Lev)
	}
	// below min notional: skipped, never upsized
	if _, err := l.Plan(ctx, d, "XUSDT", "long", 4, 150, 100, 10, 97, 105); err == nil || isSkip(err) == nil || isSkip(err).Code != SkipMinNotional || !strings.Contains(err.Error(), "not upsized") {
		t.Fatalf("tiny order should be skipped_min_notional: %v", err)
	}
	// a stricter exchange minimum (BTC-style 100 USDT) skips a 56 USDT order
	f.rules.MinNotional = 100
	if _, err := l.Plan(ctx, d, "XUSDT", "long", 56, 150, 100, 10, 97, 105); err == nil {
		t.Fatal("expected min-notional skip")
	}
	f.rules.MinNotional = 5
	// stop on the wrong side
	if _, err := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 101, 105); err == nil {
		t.Fatal("expected wrong-side stop error")
	}
	// not enough available margin
	f.acct.Available = 5
	if _, err := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105); err == nil {
		t.Fatal("expected available-balance error")
	}
	f.acct.Available = 150
	// LIVE_GO removed: no new entries
	os.Remove(l.Cfg.GoFile)
	if _, err := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105); !errors.Is(err, ErrNoGo) {
		t.Fatalf("entry without LIVE_GO: %v", err)
	}
}

func TestExecuteOpenCloseLifecycle(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	p, err := l.Plan(ctx, d, "XUSDT", "short", 225, 150, 100, 10, 103, 95)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Execute(ctx, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"isolated XUSDT", "lev XUSDT 10", "market XUSDT SELL 2.2 reduce=false", "STOP_MARKET XUSDT BUY 103", "TAKE_PROFIT_MARKET XUSDT BUY 95"}
	if strings.Join(f.orders, "|") != strings.Join(want, "|") {
		t.Fatalf("orders:\n%v\nwant\n%v", f.orders, want)
	}
	if l.st.Ours["XUSDT"] == nil || l.st.Ours["XUSDT"].SLAlgo == 0 {
		t.Fatal("position not recorded")
	}
	f.orders = nil
	l.exit(ctx, "XUSDT", "rule_max_hold")
	got := strings.Join(f.orders, "|")
	if got != "market XUSDT BUY 2.2 reduce=true|cancel_algos XUSDT" || len(l.st.Ours) != 0 {
		t.Fatalf("close orders: %v ours=%v", f.orders, l.st.Ours)
	}
}

func TestFailedStopFlattensImmediately(t *testing.T) {
	f := newFake()
	f.stopErr = errors.New("would trigger immediately")
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	p, _ := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	if err := l.Execute(ctx, p); err == nil {
		t.Fatal("expected error")
	}
	if len(f.pos) != 0 || len(l.st.Ours) != 0 {
		t.Fatalf("position left open without a stop: pos=%v ours=%v", f.pos, l.st.Ours)
	}
}

func TestDryRunOnlyLogsWouldBeOrders(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, true)
	ctx := context.Background()
	p, err := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Execute(ctx, p); err != nil {
		t.Fatal(err)
	}
	l.exit(ctx, "XUSDT", "test")
	if len(f.orders) != 0 {
		t.Fatalf("DRY_RUN touched the exchange: %v", f.orders)
	}
	b, _ := os.ReadFile(l.ordersLog())
	if !strings.Contains(string(b), "would_open") || !strings.Contains(string(b), "would_close") {
		t.Fatalf("would-be orders not logged: %s", b)
	}
}

func TestPaperCloseClosesRealPosition(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	d.B.Open("XUSDT", "long", 225, 100, 10, 97, 105, time.Now().UnixMilli())
	p, _ := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	if err := l.Execute(ctx, p); err != nil {
		t.Fatal(err)
	}
	f.orders = nil
	d.closePos("XUSDT", 101, time.Now().UnixMilli(), "rule_max_hold")
	if len(f.pos) != 0 || len(l.st.Ours) != 0 {
		t.Fatalf("real position survived the paper close: %v %v", f.orders, f.pos)
	}
}

func TestExchangeStopIsBookedOnShadowLedger(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	d.B.Open("XUSDT", "long", 225, 100, 10, 97, 105, time.Now().UnixMilli())
	p, _ := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	l.Execute(ctx, p)
	delete(f.pos, "XUSDT") // the exchange stop fired
	f.trades = []ExTrade{{Side: "BUY", Price: 100, Qty: 2.2}, {Side: "SELL", Price: 97, Qty: 2.2, RealizedPL: -6.6, Commission: 0.1, Asset: "USDT"}}
	d.liveReconcile(ctx, time.Now())
	if d.B.Positions["XUSDT"] != nil || len(d.B.Trades) != 1 || d.B.Trades[0].Reason != "exchange_exit" {
		t.Fatalf("shadow ledger not updated: %+v", d.B.Trades)
	}
	if l.st.Ours["XUSDT"] != nil {
		t.Fatal("ours not cleared")
	}
}

func TestHardKillFlattensAndStops(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	d.B.Open("XUSDT", "long", 225, 100, 10, 97, 105, time.Now().UnixMilli())
	p, _ := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	l.Execute(ctx, p)
	if k := l.killEquity(); k < 104.99 || k > 105.01 {
		t.Fatalf("kill level %v, want 105", k)
	}
	f.acct.MarginBalance = 105 // -45 USDT
	d.liveTick(ctx, true)
	if len(f.pos) != 0 || l.stopped == "" {
		t.Fatalf("hard kill did not flatten/stop: pos=%v stopped=%q", f.pos, l.stopped)
	}
	if _, err := os.Stat(d.C.KillFile); err != nil {
		t.Fatal("KILL file not written")
	}
	if _, err := os.Stat(l.stoppedPath()); err != nil {
		t.Fatal("LIVE_STOPPED not written")
	}
	// a stopped runner refuses a restart and any new entry
	if _, err := l.Plan(ctx, d, "XUSDT", "long", 225, 150, 100, 10, 97, 105); err == nil {
		t.Fatal("entry accepted after stop")
	}
	if err := d.EnableLive(f, LiveConfig{}, LiveGate{}, true); err == nil {
		t.Fatal("restart allowed with LIVE_STOPPED present")
	}
}

func TestKillFileFlattensInstantly(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	d.B.Open("XUSDT", "short", 225, 100, 10, 103, 95, time.Now().UnixMilli())
	p, _ := l.Plan(ctx, d, "XUSDT", "short", 225, 150, 100, 10, 103, 95)
	l.Execute(ctx, p)
	os.WriteFile(d.C.KillFile, []byte("manual"), 0o644)
	d.liveTick(ctx, true)
	if len(f.pos) != 0 || l.stopped == "" {
		t.Fatalf("KILL file did not flatten: %v %q", f.pos, l.stopped)
	}
}

func TestBanStopsRunnerWithoutFurtherRequests(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	l.fail(&BanError{Code: 418, Body: "x"})
	if l.stopped == "" {
		t.Fatal("ban did not stop the runner")
	}
	_ = d
}

func TestForeignPositionBlocksStart(t *testing.T) {
	banEnv(t)
	f := newFake()
	f.pos["BTCUSDT"] = ExPos{Symbol: "BTCUSDT", Amt: 0.01}
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.Rules.Enabled = true
	d.C.Rules.Legs = []RuleLeg{{Name: "W"}}
	os.MkdirAll(filepath.Join(d.C.OpsDir, "state"), 0o755)
	d.EnableLive(f, LiveConfig{}, LiveGate{}, false)
	if err := d.Live.Preflight(context.Background(), d); err == nil || !strings.Contains(err.Error(), "did not open") {
		t.Fatalf("foreign position must block start: %v", err)
	}
}

func TestValidateLiveRefusesTrailingAndTrend(t *testing.T) {
	c := &Config{Caps: Caps{MaxLeverage: 10, MaxPositionPct: 50, MaxPositions: 4, MaxRiskPerTradePct: 25, DailyLossPct: 20, MaxDrawdownPct: 40}}
	c.Rules.Enabled = true
	c.Rules.Legs = []RuleLeg{{Name: "w"}}
	if err := ValidateLive(c); err != nil {
		t.Fatal(err)
	}
	c.Rules.Legs = []RuleLeg{{Name: "w", TrailDistR: 1}}
	if ValidateLive(c) == nil {
		t.Fatal("trailing leg accepted")
	}
	c.Rules.Legs = []RuleLeg{{Name: "t", Kind: "trend"}}
	if ValidateLive(c) == nil {
		t.Fatal("trend leg accepted")
	}
}

func TestLiveConfigHardCeilings(t *testing.T) {
	c := LiveConfig{CapitalCapUSDT: 1000, MaxLeverage: 50}
	c.normalize()
	if c.CapitalCapUSDT != LiveHardCapitalCapUSDT || c.MaxLeverage != 10 || c.KillEquityUSDT != 0.7*LiveHardCapitalCapUSDT || c.FreeMarginPct != 15 {
		t.Fatalf("%+v", c)
	}
	c = LiveConfig{FreeMarginPct: 5}
	c.normalize()
	if c.FreeMarginPct != 15 {
		t.Fatalf("free margin floor was loosened: %+v", c)
	}
}

func TestTestnetGateNeedsNoLiveGoButNeedsDryRunOff(t *testing.T) {
	if (LiveGate{Testnet: true, DryRun: true}).Allow(false) == nil {
		t.Fatal("testnet must still respect DRY_RUN")
	}
	if err := (LiveGate{Testnet: true, GoFile: "/nonexistent"}).Allow(false); err != nil {
		t.Fatalf("testnet entry should not need LIVE_GO: %v", err)
	}
	if (LiveGate{GoFile: "/nonexistent"}).Allow(false) == nil {
		t.Fatal("live entry must need LIVE_GO")
	}
}

func TestTestnetRebasesStopsOnTestnetMark(t *testing.T) {
	f := newFake()
	f.testMark = 101 // testnet price is 1% above production
	d, _ := liveDesk(t, f, false)
	l := d.Live
	l.Gate.Testnet = true
	p, err := l.Plan(context.Background(), d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(p.Stop-97.97) > 0.011 || math.Abs(p.Take-106.05) > 0.011 || p.Mark != 101 {
		t.Fatalf("not rebased: %+v", p)
	}
}

func TestTestnetSkipsDivergedMark(t *testing.T) {
	f := newFake()
	f.testMark = 50 // testnet price is half of production: stops would sit on another market
	d, _ := liveDesk(t, f, false)
	l := d.Live
	l.Gate.Testnet = true
	_, err := l.Plan(context.Background(), d, "XUSDT", "long", 225, 150, 100, 10, 97, 105)
	if err == nil || !strings.Contains(err.Error(), "away from production") {
		t.Fatalf("diverged testnet mark should skip: %v", err)
	}
}

func TestEnvMismatchBlocksStart(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	l.st.Env = "testnet"
	l.save()
	l.Gate.Testnet = false
	if err := l.Preflight(context.Background(), d); err == nil || !strings.Contains(err.Error(), "environment") {
		t.Fatalf("env mismatch should block: %v", err)
	}
}

func TestSmokeRefusesLiveAndRunsOnTestnet(t *testing.T) {
	f := newFake()
	var sb strings.Builder
	if TestnetSmoke(context.Background(), f, LiveGate{}, "XUSDT", &sb) == nil {
		t.Fatal("smoke ran against the live gate")
	}
	if TestnetSmoke(context.Background(), f, LiveGate{Testnet: true, DryRun: true}, "XUSDT", &sb) == nil {
		t.Fatal("smoke ran in DRY_RUN")
	}
	if err := TestnetSmoke(context.Background(), f, LiveGate{Testnet: true}, "XUSDT", &sb); err != nil {
		t.Fatalf("%v\n%s", err, sb.String())
	}
	if len(f.pos) != 0 || !strings.Contains(sb.String(), "SMOKE OK") {
		t.Fatalf("position left open: %v\n%s", f.pos, sb.String())
	}
}

func TestAlreadyGone(t *testing.T) {
	if !alreadyGone(&APIError{HTTP: 400, Code: -2011, Msg: "Unknown order sent."}) {
		t.Fatal("expected -2011 to be already-gone")
	}
	if alreadyGone(&APIError{HTTP: 400, Code: -1111, Msg: "nope"}) {
		t.Fatal("other errors are not already-gone")
	}
}

func TestCancelAlgosAlreadyGoneIsOKWhenListsEmpty(t *testing.T) {
	banEnv(t)
	m := &mockEx{}
	// first two DELETEs (algoOpenOrders, allOpenOrders) return -2011; lists are empty
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.hits.Add(1)
		m.paths = append(m.paths, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/fapi/v1/algoOpenOrders", "/fapi/v1/allOpenOrders":
			if r.Method == http.MethodDelete {
				w.WriteHeader(400)
				w.Write([]byte(`{"code":-2011,"msg":"Unknown order sent."}`))
				return
			}
			w.Write([]byte(`[]`))
		case "/fapi/v1/openAlgoOrders", "/fapi/v1/openOrders":
			w.Write([]byte(`[]`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(s.Close)
	c := NewLiveClient("k", "s", LiveGate{DryRun: false, GoFile: "/x"})
	c.Base = s.URL
	if err := c.CancelAlgos(context.Background(), "BTCUSDT"); err != nil {
		t.Fatal(err)
	}
}

func TestCancelAlgosAlreadyGoneFailsIfOrderRemains(t *testing.T) {
	banEnv(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fapi/v1/algoOpenOrders", "/fapi/v1/allOpenOrders", "/fapi/v1/algoOrder":
			if r.Method == http.MethodDelete {
				w.WriteHeader(400)
				w.Write([]byte(`{"code":-2011,"msg":"Unknown order sent."}`))
				return
			}
			w.Write([]byte(`[]`))
		case "/fapi/v1/openAlgoOrders":
			w.Write([]byte(`[{"algoId":1000000315965795}]`))
		case "/fapi/v1/openOrders":
			w.Write([]byte(`[]`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(s.Close)
	c := NewLiveClient("k", "s", LiveGate{DryRun: false, GoFile: "/x"})
	c.Base = s.URL
	if err := c.CancelAlgos(context.Background(), "BTCUSDT"); err == nil {
		t.Fatal("expected error when an algo order is still open")
	}
}

func TestParseIDListWrappedAndArray(t *testing.T) {
	a, err := parseIDList([]byte(`[{"algoId":11},{"algoId":12}]`), "algoId")
	if err != nil || len(a) != 2 || a[0] != 11 {
		t.Fatalf("%v %v", a, err)
	}
	b, err := parseIDList([]byte(`{"algoOrders":[{"algoId":99}]}`), "algoId")
	if err != nil || len(b) != 1 || b[0] != 99 {
		t.Fatalf("%v %v", b, err)
	}
}

func TestResolveFillFromOrderAndTrades(t *testing.T) {
	banEnv(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fapi/v1/order":
			w.Write([]byte(`{"orderId":42,"status":"FILLED","avgPrice":"0.00","executedQty":"0.0017","cumQuote":"75.68587"}`))
		case "/fapi/v1/userTrades":
			w.Write([]byte(`[{"orderId":42,"side":"BUY","price":"44521.1","qty":"0.0017","realizedPnl":"0","commission":"0.0303","commissionAsset":"USDT","time":1}]`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(s.Close)
	c := NewLiveClient("k", "s", LiveGate{DryRun: true})
	c.Base = s.URL
	f, err := c.ResolveFill(context.Background(), "BTCUSDT", ExFill{OrderID: 42, Status: "FILLED", AvgPrice: 0, Qty: 0.0017})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(f.AvgPrice-44521.1) > 1 && math.Abs(f.AvgPrice-75.68587/0.0017) > 0.1 {
		t.Fatalf("avg %g", f.AvgPrice)
	}
}

func TestSmokeUsesResolvedAvgAndBothFills(t *testing.T) {
	f := newFake()
	f.orderAvg = -100.5 // RESULT avg 0; Order returns 100.5
	var sb strings.Builder
	if err := TestnetSmoke(context.Background(), f, LiveGate{Testnet: true}, "XUSDT", &sb); err != nil {
		t.Fatalf("%v\n%s", err, sb.String())
	}
	out := sb.String()
	if !strings.Contains(out, "SMOKE OK") || !strings.Contains(out, "fills: 2") {
		t.Fatalf("%s", out)
	}
	if strings.Contains(out, "avg 0 ") {
		t.Fatalf("avg still 0:\n%s", out)
	}
	if len(f.pos) != 0 || len(f.openAlgos["XUSDT"]) != 0 {
		t.Fatalf("leftovers pos=%v algos=%v", f.pos, f.openAlgos)
	}
}

func TestMarginBudgetTenTightStops(t *testing.T) {
	// Worked example: 150 USDT cap, 15% free reserve, 10 tight-stop signals.
	// Each signal: 3% risk, 0.8% stop → paper notional 150*0.03/0.008 = 562.5, already at 10x
	// (paper would want 25x from max_margin_pct 15). Initial margin 56.25, plus 2×5 bps fees 0.5625.
	// Budget = 150 * 0.85 = 127.5. Wallet is 4,624 (testnet-sized) and must not loosen the cap.
	f := newFake()
	f.acct = ExAccount{MarginBalance: 150, WalletBalance: 4624, Available: 4624}
	f.rules = SymRules{Symbol: "XUSDT", Status: "TRADING", Step: 0.001, MinQty: 0.001, MaxQty: 5000, Tick: 0.01, MinNotional: 5}
	d, l := liveDesk(t, f, false)
	// Preflight may have set capital from MarginBalance 150; keep the huge available after start.
	f.acct.Available = 4624
	f.acct.WalletBalance = 4624
	ctx := context.Background()
	const paperN, paperEq, mark = 562.5, 150.0, 100.0
	type row struct {
		sym            string
		ok             bool
		code           string
		notional, marg float64
		lev            int
		scaled         bool
	}
	var got []row
	for i := 1; i <= 10; i++ {
		sym := fmt.Sprintf("S%dUSDT", i)
		p, err := l.Plan(ctx, d, sym, "long", paperN, paperEq, mark, 10, 99.2, 101.6)
		r := row{sym: sym}
		if err != nil {
			if se := isSkip(err); se != nil {
				r.code = se.Code
			} else {
				t.Fatalf("trade %d unexpected error: %v", i, err)
			}
			// Shadow must not book a skipped signal.
			if _, err := d.B.Open(sym, "long", paperN, mark, 10, 99.2, 101.6, 1); err == nil && d.B.Positions[sym] != nil && r.code != "" {
				// we must not call Open on skip — delete if the test itself booked by mistake
			}
			if d.B.Positions[sym] != nil {
				t.Fatalf("trade %d skipped but shadow booked %s", i, sym)
			}
			got = append(got, r)
			continue
		}
		pos, oerr := d.B.Open(sym, "long", p.Notional, p.Mark, p.Lev, p.Stop, p.Take, int64(i))
		if oerr != nil {
			t.Fatalf("trade %d shadow open: %v (plan %+v)", i, oerr, p)
		}
		r.ok, r.notional, r.marg, r.lev, r.scaled = true, p.Notional, p.Margin, p.Lev, p.QtyScaled
		if math.Abs(pos.Margin-p.Margin) > 0.02 {
			t.Fatalf("trade %d shadow margin %.4f != plan %.4f", i, pos.Margin, p.Margin)
		}
		got = append(got, r)
	}
	if !got[0].ok || !got[1].ok || got[0].lev != 10 || got[1].lev != 10 || got[0].scaled || got[1].scaled {
		t.Fatalf("trades 1-2 should be full size at 10x: %+v", got[:2])
	}
	if math.Abs(got[0].notional-562.5) > 0.05 || math.Abs(got[0].marg-56.25) > 0.05 {
		t.Fatalf("trade 1 size: %+v", got[0])
	}
	if !got[2].ok || !got[2].scaled || got[2].lev != 10 {
		t.Fatalf("trade 3 should scale down at 10x: %+v", got[2])
	}
	// remain after two full 56.25 margins is 15.00; scaled notional ≈ 15 / (0.1 + 0.001) = 148.51, floored to 0.001 qty.
	if got[2].notional < 140 || got[2].notional > 149 || got[2].marg > 15.01 {
		t.Fatalf("trade 3 scaled size off: %+v", got[2])
	}
	for i := 3; i < 10; i++ {
		if got[i].ok || got[i].code != SkipMargin {
			t.Fatalf("trade %d should be skipped_margin: %+v", i+1, got[i])
		}
		if d.B.Positions[got[i].sym] != nil {
			t.Fatalf("trade %d booked on shadow after skip", i+1)
		}
	}
	if len(d.B.Positions) != 3 {
		t.Fatalf("shadow should hold 3 positions, has %d", len(d.B.Positions))
	}
	used := l.usedInitialMargin(d)
	budget := marginBudget(150, 15)
	if used > budget+1e-6 {
		t.Fatalf("used margin %.4f exceeds budget %.4f", used, budget)
	}
	// A 4,624 wallet must not allow a 4th full (or even min-notional) entry.
	if _, err := l.Plan(ctx, d, "S99USDT", "long", paperN, paperEq, mark, 10, 99.2, 101.6); isSkip(err) == nil || isSkip(err).Code != SkipMargin {
		t.Fatalf("huge wallet loosened the cap: %v", err)
	}
}

func TestMarginRaisesLeverageThenScales(t *testing.T) {
	f := newFake()
	f.rules = SymRules{Symbol: "XUSDT", Status: "TRADING", Step: 0.001, MinQty: 0.001, MaxQty: 5000, Tick: 0.01, MinNotional: 5}
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	// 400 USDT notional at paper 3x needs ~133.7 with fees, above the 127.5 budget.
	// Raising to 4x cuts margin to 100 + 0.4 fees, which fits.
	p, err := l.Plan(ctx, d, "XUSDT", "long", 400, 150, 100, 3, 97, 105)
	if err != nil {
		t.Fatal(err)
	}
	if !p.LevRaised || p.QtyScaled || p.Lev != 4 || math.Abs(p.Notional-400) > 0.1 {
		t.Fatalf("expected raise 3x->4x at full size: %+v", p)
	}
	if _, err := d.B.Open("XUSDT", "long", p.Notional, p.Mark, p.Lev, p.Stop, p.Take, 1); err != nil {
		t.Fatal(err)
	}
	// Remaining budget ~27.5. A 500 notional at 3x (and even at 10x: margin 50) does not fit; scale at 10x.
	p2, err := l.Plan(ctx, d, "YUSDT", "long", 500, 150, 100, 3, 97, 105)
	if err != nil {
		t.Fatal(err)
	}
	if !p2.LevRaised || !p2.QtyScaled || p2.Lev != 10 || p2.Notional >= 500 || p2.Margin > 28 {
		t.Fatalf("expected raise to 10x then scale: %+v", p2)
	}
}

func TestSkipReasonsAndNoShadowOnSkip(t *testing.T) {
	f := newFake()
	f.rules = SymRules{Symbol: "XUSDT", Status: "TRADING", Step: 0.1, MinQty: 0.1, MaxQty: 500, Tick: 0.01, MinNotional: 5}
	d, l := liveDesk(t, f, false)
	ctx := context.Background()

	// min notional
	_, err := l.Plan(ctx, d, "XUSDT", "long", 4, 150, 100, 10, 97, 105)
	if isSkip(err) == nil || isSkip(err).Code != SkipMinNotional {
		t.Fatalf("min notional: %v", err)
	}
	l.logSkip("XUSDT", err)

	// symbol missing on testnet
	l.Gate.Testnet = true
	f.missing = map[string]bool{"MISSINGUSDT": true}
	_, err = l.Plan(ctx, d, "MISSINGUSDT", "long", 225, 150, 100, 10, 97, 105)
	if isSkip(err) == nil || isSkip(err).Code != SkipTestnetSymbol {
		t.Fatalf("missing symbol: %v", err)
	}
	l.logSkip("MISSINGUSDT", err)
	l.Gate.Testnet = false

	// fill the budget then margin-skip; shadow stays empty for the skipped symbol
	f.rules.Step, f.rules.MinQty = 0.001, 0.001
	for i := 1; i <= 2; i++ {
		sym := fmt.Sprintf("A%dUSDT", i)
		p, err := l.Plan(ctx, d, sym, "long", 562.5, 150, 100, 10, 99.2, 101.6)
		if err != nil {
			t.Fatalf("seed %s: %v", sym, err)
		}
		if _, err := d.B.Open(sym, "long", p.Notional, p.Mark, p.Lev, p.Stop, p.Take, int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	// remain 15: one scaled fill, then skip
	p, err := l.Plan(ctx, d, "B1USDT", "long", 562.5, 150, 100, 10, 99.2, 101.6)
	if err != nil || !p.QtyScaled {
		t.Fatalf("expected scaled fill: %+v %v", p, err)
	}
	if _, err := d.B.Open("B1USDT", "long", p.Notional, p.Mark, p.Lev, p.Stop, p.Take, 3); err != nil {
		t.Fatal(err)
	}
	_, err = l.Plan(ctx, d, "SKIPUSDT", "long", 562.5, 150, 100, 10, 99.2, 101.6)
	if isSkip(err) == nil || isSkip(err).Code != SkipMargin {
		t.Fatalf("margin skip: %v", err)
	}
	l.logSkip("SKIPUSDT", err)
	if d.B.Positions["SKIPUSDT"] != nil {
		t.Fatal("shadow booked a skipped_margin signal")
	}

	logb, _ := os.ReadFile(l.ordersLog())
	logs := string(logb)
	for _, code := range []string{SkipMinNotional, SkipTestnetSymbol, SkipMargin} {
		if !strings.Contains(logs, code) {
			t.Fatalf("orders log missing %s:\n%s", code, logs)
		}
	}
}

func TestFitMarginPure(t *testing.T) {
	if marginBudget(150, 10) != 127.5 || marginBudget(150, 15) != 127.5 {
		t.Fatalf("budget must not loosen below 15%%: %g %g", marginBudget(150, 10), marginBudget(150, 15))
	}
	if marginBudget(150, 20) != 120 {
		t.Fatalf("higher reserve should shrink the budget: %g", marginBudget(150, 20))
	}
	fit, err := fitMargin(562.5, 100, 10, 10, 127.5, 5, 0.001, 5000, 0.001, 0.0005, 1.02)
	if err != nil || fit.Lev != 10 || fit.LevRaised || fit.QtyScaled || math.Abs(fit.Margin-56.25) > 1e-9 {
		t.Fatalf("full size: %+v %v", fit, err)
	}
	fit, err = fitMargin(562.5, 100, 10, 10, 15, 5, 0.001, 5000, 0.001, 0.0005, 1.02)
	if err != nil || !fit.QtyScaled || fit.Notional > 149 || fit.Notional < 140 {
		t.Fatalf("scale: %+v %v", fit, err)
	}
	_, err = fitMargin(562.5, 100, 10, 10, 0.1, 5, 0.001, 5000, 0.001, 0.0005, 1.02)
	if err == nil || err.Code != SkipMargin {
		t.Fatalf("expected skipped_margin: %v", err)
	}
	fit, err = fitMargin(400, 100, 3, 10, 127.5, 5, 0.001, 5000, 0.001, 0.0005, 1.02)
	if err != nil || !fit.LevRaised || fit.Lev != 4 || fit.QtyScaled {
		t.Fatalf("raise lev: %+v %v", fit, err)
	}
}
