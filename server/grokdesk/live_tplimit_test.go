package grokdesk

// pass 35: live.tp_mode "limit" (resting reduce-only post-only TP limit instead of TAKE_PROFIT_MARKET).

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

func limitDesk(t *testing.T, f *fakeEx) (*Desk, *Live) {
	t.Helper()
	d, l := liveDesk(t, f, false)
	l.Cfg.TPMode = TPModeLimit
	l.Cfg.normalize()
	d.B.TakeThrough = liveTPThrough
	return d, l
}

// opens a short XUSDT 2.2 @100, stop 103, take 95 on paper and on the fake exchange
func openShortLimit(t *testing.T, d *Desk, l *Live) *LivePos {
	t.Helper()
	ctx := context.Background()
	p, err := l.Plan(ctx, d, "XUSDT", "short", 225, 150, 100, 10, 103, 95)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.B.Open("XUSDT", "short", p.Notional, p.Mark, p.Lev, p.Stop, p.Take, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if err := l.Execute(ctx, p); err != nil {
		t.Fatal(err)
	}
	return l.st.Ours["XUSDT"]
}

func has(orders []string, prefix string) bool {
	for _, o := range orders {
		if strings.HasPrefix(o, prefix) {
			return true
		}
	}
	return false
}

func TestTPModeNormalize(t *testing.T) {
	for in, want := range map[string]string{"": "market", "market": "market", "limit": "limit", "LIMIT": "market", "maker": "market"} {
		c := LiveConfig{TPMode: in}
		c.normalize()
		if c.TPMode != want {
			t.Fatalf("tp_mode %q -> %q, want %q", in, c.TPMode, want)
		}
	}
}

func TestEnableLiveSetsTakeThroughOnlyInLimitMode(t *testing.T) {
	d, _ := liveDesk(t, newFake(), false)
	if d.B.TakeThrough != 0 {
		t.Fatalf("market mode must keep the touch take, got %g", d.B.TakeThrough)
	}
	d2 := testDesk(t)
	d2.C.OpsDir = t.TempDir()
	d2.C.Rules.Enabled = true
	d2.C.Rules.Legs = []RuleLeg{{Name: "W", Kind: "wick"}}
	os.MkdirAll(filepath.Join(d2.C.OpsDir, "state"), 0o755)
	if err := d2.EnableLive(newFake(), LiveConfig{TPMode: "limit", CapitalCapUSDT: 150}, LiveGate{DryRun: true}, true); err != nil {
		t.Fatal(err)
	}
	if d2.B.TakeThrough != liveTPThrough {
		t.Fatalf("limit mode take-through %g", d2.B.TakeThrough)
	}
}

func TestTPLimitExecutePlacesGTXReduceOnlyAtTake(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	lp := openShortLimit(t, d, l)
	want := []string{"isolated XUSDT", "lev XUSDT 10", "market XUSDT SELL 2.2 reduce=false", "STOP_MARKET XUSDT BUY 103", "LIMIT GTX reduceOnly XUSDT BUY 2.2 @95"}
	if strings.Join(f.orders, "|") != strings.Join(want, "|") {
		t.Fatalf("orders:\n%v\nwant\n%v", f.orders, want)
	}
	if lp.TPOrder == 0 || lp.TPAlgo != 0 || lp.SLAlgo == 0 {
		t.Fatalf("ids: %+v", lp)
	}
}

func TestTPLimitRejectedFallsBackToTPMarket(t *testing.T) {
	for _, e := range []error{&APIError{HTTP: 400, Code: -5022, Msg: "Due to the order could not be executed as maker, the Post Only order will be rejected"}, errors.New("timeout")} {
		f := newFake()
		f.limitErr = e
		d, l := limitDesk(t, f)
		lp := openShortLimit(t, d, l)
		if !has(f.orders, "TAKE_PROFIT_MARKET XUSDT BUY 95") || lp.TPOrder != 0 || lp.TPAlgo == 0 {
			t.Fatalf("%v: no TP market fallback: %v %+v", e, f.orders, lp)
		}
	}
}

func TestTPLimitFilledTakeProfitSendsNoMarketOrder(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	lp := openShortLimit(t, d, l)
	// the limit filled on the exchange; then the paper take fires
	fl := f.fills[lp.TPOrder]
	fl.Status, fl.Qty, fl.AvgPrice = "FILLED", 2.2, 95
	f.fills[lp.TPOrder] = fl
	delete(f.pos, "XUSDT")
	f.openOrders["XUSDT"] = nil
	f.orders = nil
	d.closePos("XUSDT", 95, time.Now().UnixMilli(), "take_profit")
	if has(f.orders, "market") || has(f.orders, "cancel_order") {
		t.Fatalf("filled TP limit must not send a market close: %v", f.orders)
	}
	if !has(f.orders, "cancel_algos XUSDT") || len(l.st.Ours) != 0 {
		t.Fatalf("stop algo not cancelled / position not dropped: %v %v", f.orders, l.st.Ours)
	}
}

func TestTPLimitWorkingWaitsThenTimesOut(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	lp := openShortLimit(t, d, l)
	tp := lp.TPOrder
	f.orders = nil
	ctx := context.Background()
	d.closePos("XUSDT", 95, time.Now().UnixMilli(), "take_profit") // limit still NEW
	if len(f.orders) != 0 || l.st.Ours["XUSDT"] == nil || lp.TPPending == 0 {
		t.Fatalf("NEW limit must be left working: %v %+v", f.orders, lp)
	}
	// no re-entry on the symbol while the limit works
	if _, err := l.Plan(ctx, d, "XUSDT", "short", 225, 150, 100, 10, 103, 95); err == nil {
		t.Fatal("entry allowed while the TP limit is pending")
	}
	d.liveReconcile(ctx, time.Now().Add(60*time.Second))
	if len(f.orders) != 0 || l.st.Ours["XUSDT"] == nil {
		t.Fatalf("closed before the 120 s timeout: %v", f.orders)
	}
	d.liveReconcile(ctx, time.Now().Add(121*time.Second))
	want := []string{"cancel_order XUSDT " + itoa(tp), "market XUSDT BUY 2.2 reduce=true", "cancel_algos XUSDT"}
	if strings.Join(f.orders, "|") != strings.Join(want, "|") || len(l.st.Ours) != 0 {
		t.Fatalf("timeout orders:\n%v\nwant\n%v (ours %v)", f.orders, want, l.st.Ours)
	}
	b, _ := os.ReadFile(l.ordersLog())
	if !strings.Contains(string(b), "tp_limit_timeout") {
		t.Fatal("round trip not labelled tp_limit_timeout")
	}
}

func TestTPLimitFillsWhileWaitingIsBooked(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	openShortLimit(t, d, l)
	d.closePos("XUSDT", 95, time.Now().UnixMilli(), "take_profit")
	f.orders = nil
	delete(f.pos, "XUSDT") // the limit filled during the wait
	d.liveReconcile(context.Background(), time.Now().Add(30*time.Second))
	if has(f.orders, "market") || len(l.st.Ours) != 0 {
		t.Fatalf("filled limit should be booked without orders: %v %v", f.orders, l.st.Ours)
	}
}

func TestTPLimitPartialFillUpdatesQty(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	lp := openShortLimit(t, d, l)
	ctx := context.Background()
	// paper still open, 1.2 of 2.2 filled on the exchange
	f.pos["XUSDT"] = ExPos{Symbol: "XUSDT", Amt: -1.0, Entry: 100, Mark: 95}
	f.orders = nil
	d.liveReconcile(ctx, time.Now())
	if lp.Qty != 1.0 || len(f.orders) != 0 || lp.SLAlgo == 0 {
		t.Fatalf("partial fill: qty %g orders %v", lp.Qty, f.orders)
	}
	// paper takes, limit PARTIALLY_FILLED, more fills during the wait, then timeout closes only the rest
	fl := f.fills[lp.TPOrder]
	fl.Status, fl.Qty = "PARTIALLY_FILLED", 1.2
	f.fills[lp.TPOrder] = fl
	d.closePos("XUSDT", 95, time.Now().UnixMilli(), "take_profit")
	f.pos["XUSDT"] = ExPos{Symbol: "XUSDT", Amt: -0.4, Entry: 100, Mark: 95}
	d.liveReconcile(ctx, time.Now().Add(10*time.Second))
	if lp.Qty != 0.4 || has(f.orders, "market") {
		t.Fatalf("pending partial: qty %g orders %v", lp.Qty, f.orders)
	}
	d.liveReconcile(ctx, time.Now().Add(125*time.Second))
	if !has(f.orders, "market XUSDT BUY 0.4 reduce=true") || len(l.st.Ours) != 0 {
		t.Fatalf("rest not closed: %v", f.orders)
	}
}

func TestTPLimitCancelledOnStopHoldKillExits(t *testing.T) {
	for _, reason := range []string{"rule_max_hold", "stop_loss", "kill_file", "daily_halt"} {
		f := newFake()
		d, l := limitDesk(t, f)
		lp := openShortLimit(t, d, l)
		tp := lp.TPOrder
		f.orders = nil
		l.exit(context.Background(), "XUSDT", reason)
		want := []string{"cancel_order XUSDT " + itoa(tp), "market XUSDT BUY 2.2 reduce=true", "cancel_algos XUSDT"}
		if strings.Join(f.orders, "|") != strings.Join(want, "|") || len(f.openOrders["XUSDT"]) != 0 || len(f.openAlgos["XUSDT"]) != 0 {
			t.Fatalf("%s: %v open orders %v algos %v", reason, f.orders, f.openOrders, f.openAlgos)
		}
	}
	// exchange stop fired: reconcile's CancelAlgos clears the TP limit too
	f := newFake()
	d, l := limitDesk(t, f)
	openShortLimit(t, d, l)
	delete(f.pos, "XUSDT")
	d.liveReconcile(context.Background(), time.Now())
	if len(f.openOrders["XUSDT"]) != 0 || len(l.st.Ours) != 0 || d.B.Positions["XUSDT"] != nil {
		t.Fatalf("TP limit left after an exchange stop: %v", f.openOrders)
	}
}

func TestMirrorCloseDeferredWhileMarkAtTarget(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	writeUni(t, "XUSDT")
	mark := "95.1" // within 0.3% of the 95 target
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"symbol":"XUSDT","markPrice":"` + mark + `","lastFundingRate":"0","nextFundingTime":0}]`))
	}))
	defer srv.Close()
	d.M = &Market{Base: srv.URL, GateBase: srv.URL, Tries: 1}
	d.C.Mirror = MirrorConfig{Enabled: true}
	st, err := paper.OpenStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d.Store = st
	d.prem["XUSDT"], d.premAt = Premium{Mark: 95.1}, time.Now()
	openShortLimit(t, d, l)
	d.S.Meta["XUSDT"] = &PosMeta{RequestID: mirrorPrefix + "XUSDT|7"}
	now := time.Now()
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast"})
	f.orders = nil
	d.mirrorSync(context.Background(), now)
	if d.B.Positions["XUSDT"] == nil || has(f.orders, "market") {
		t.Fatalf("mirror close not deferred at the target: %v", f.orders)
	}
	later := now.Add(60 * time.Second)
	writeMirror(t, d, MirrorBook{UpdatedMS: later.UnixMilli(), Equity: 1000, Source: "fast"})
	d.mirrorSync(context.Background(), later)
	if d.B.Positions["XUSDT"] == nil {
		t.Fatal("closed inside the 120 s deferral")
	}
	end := now.Add(121 * time.Second)
	writeMirror(t, d, MirrorBook{UpdatedMS: end.UnixMilli(), Equity: 1000, Source: "fast"})
	d.mirrorSync(context.Background(), end)
	if d.B.Positions["XUSDT"] != nil || !has(f.orders, "cancel_order") || !has(f.orders, "market XUSDT BUY 2.2 reduce=true") {
		t.Fatalf("mirror close after the deferral: %v", f.orders)
	}
}

func TestMirrorCloseNotDeferredAwayFromTarget(t *testing.T) {
	f := newFake()
	d, l := limitDesk(t, f)
	openShortLimit(t, d, l)
	if d.mirrorDeferTP("XUSDT", 99, time.Now()) {
		t.Fatal("deferred 4% away from the target")
	}
	if !d.mirrorDeferTP("XUSDT", 94.9, time.Now()) {
		t.Fatal("not deferred past the target")
	}
	l.st.Ours["XUSDT"].TPOrder = 0
	if d.mirrorDeferTP("XUSDT", 95, time.Now()) {
		t.Fatal("deferred without a TP limit")
	}
}

func TestPaperTakeNeedsTradeThroughInLimitMode(t *testing.T) {
	b := paper.NewBroker(1000, 4, 0)
	b.TakeThrough = liveTPThrough
	ts := time.Now().UnixMilli()
	b.Open("XUSDT", "long", 100, 100, 2, 90, 110, ts)
	if tr, _ := b.Intrabar("XUSDT", 105, 110.01, 104, ts); tr != nil {
		t.Fatal("a 1 bp touch closed the long")
	}
	if tr, _ := b.Intrabar("XUSDT", 105, 110.03, 104, ts); tr == nil || tr.Exit != 110 || tr.Reason != "take_profit" {
		t.Fatalf("2 bps trade-through should take at 110: %+v", tr)
	}
	b.Open("YUSDT", "short", 100, 100, 2, 110, 90, ts)
	if tr, _ := b.Intrabar("YUSDT", 95, 96, 89.99, ts); tr != nil {
		t.Fatal("a touch closed the short")
	}
	if tr, _ := b.Intrabar("YUSDT", 95, 96, 89.98, ts); tr == nil || tr.Exit != 90 {
		t.Fatalf("short trade-through: %+v", tr)
	}
	// market mode keeps the touch
	b.TakeThrough = 0
	b.Open("ZUSDT", "long", 100, 100, 2, 90, 110, ts)
	if tr, _ := b.Intrabar("ZUSDT", 105, 110, 104, ts); tr == nil {
		t.Fatal("touch take broken in market mode")
	}
}

func TestDeskLiveMarkTakeNeedsTradeThrough(t *testing.T) {
	d := testDesk(t)
	d.B.TakeThrough = liveTPThrough
	ts := time.Now().UnixMilli()
	d.B.Open("XUSDT", "short", 1000, 100, 10, 103, 95, ts)
	d.prem["XUSDT"] = Premium{Mark: 94.99} // ~1 bp
	d.managePosition("XUSDT", nil, time.Now())
	if d.B.Positions["XUSDT"] == nil {
		t.Fatal("mark touch closed the short in limit mode")
	}
	d.prem["XUSDT"] = Premium{Mark: 94.97}
	d.managePosition("XUSDT", nil, time.Now())
	if d.B.Positions["XUSDT"] != nil || d.B.Trades[0].Exit != 95 || d.B.Trades[0].Reason != "take_profit" {
		t.Fatalf("expected take at 95: %+v", d.B.Trades)
	}
}

func TestLimitCloseRequestShape(t *testing.T) {
	banEnv(t)
	m := &mockEx{}
	s := m.srv(t)
	// reduce-only: allowed without LIVE_GO
	c := NewLiveClient("k", "s", LiveGate{DryRun: false, GoFile: filepath.Join(t.TempDir(), "LIVE_GO")})
	c.Base = s.URL
	id, err := c.LimitClose(context.Background(), "XUSDT", "SELL", 2.5, 104.123, "gd1t")
	if err != nil || id != 42 {
		t.Fatalf("limit close: %d %v", id, err)
	}
	q, _ := url.ParseQuery(m.lastQ)
	for k, v := range map[string]string{"type": "LIMIT", "timeInForce": "GTX", "reduceOnly": "true", "side": "SELL", "quantity": "2.5", "price": "104.13", "newClientOrderId": "gd1t"} {
		if q.Get(k) != v {
			t.Fatalf("%s=%q want %q (%s)", k, q.Get(k), v, m.lastQ)
		}
	}
	if q.Get("closePosition") != "" || q.Get("stopPrice") != "" {
		t.Fatal("limit close must not be a conditional order")
	}
	if _, err := c.LimitClose(context.Background(), "XUSDT", "BUY", 2.5, 95.678, ""); err != nil {
		t.Fatal(err)
	}
	q, _ = url.ParseQuery(m.lastQ)
	if q.Get("price") != "95.67" {
		t.Fatalf("BUY close must round down: %s", q.Get("price"))
	}
	dry := NewLiveClient("k", "s", LiveGate{DryRun: true})
	dry.Base = s.URL
	if _, err := dry.LimitClose(context.Background(), "XUSDT", "SELL", 1, 100, ""); !errors.Is(err, ErrDryRun) {
		t.Fatalf("DRY_RUN limit close: %v", err)
	}
}

func TestTPLimitPriceRounding(t *testing.T) {
	cases := []struct {
		side     string
		px, tick float64
		want     float64
	}{{"SELL", 1.2341, 0.001, 1.235}, {"SELL", 1.234, 0.001, 1.234}, {"BUY", 1.2349, 0.001, 1.234}, {"BUY", 0.0041, 0.0000001, 0.0041}}
	for _, c := range cases {
		if got := tpLimitPrice(c.side, c.px, c.tick); got < c.want-1e-12 || got > c.want+1e-12 {
			t.Fatalf("%s %g tick %g -> %g want %g", c.side, c.px, c.tick, got, c.want)
		}
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
