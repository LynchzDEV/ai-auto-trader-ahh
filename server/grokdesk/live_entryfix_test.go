package grokdesk

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// pass 34: an entry saved as 0 (order reply had no avg, ResolveFill missed the fill) is backfilled from the exchange position.
func TestReconcileBackfillsZeroEntry(t *testing.T) {
	f := newFake()
	d, l := liveDesk(t, f, false)
	ctx := context.Background()
	d.B.Open("XUSDT", "short", 225, 100, 10, 108, 84, time.Now().UnixMilli())
	p, _ := l.Plan(ctx, d, "XUSDT", "short", 225, 150, 100, 10, 108, 84)
	if err := l.Execute(ctx, p); err != nil {
		t.Fatal(err)
	}
	lp := l.st.Ours["XUSDT"]
	lp.Entry = 0
	ep := f.pos["XUSDT"]
	ep.Entry = 0.0048677
	f.pos["XUSDT"] = ep
	sl, tp := lp.SLAlgo, lp.TPAlgo
	f.orders = nil
	d.liveReconcile(ctx, time.Now())
	got := l.st.Ours["XUSDT"]
	if got == nil || math.Abs(got.Entry-0.0048677) > 1e-12 {
		t.Fatalf("entry not backfilled: %+v", got)
	}
	if got.SLAlgo != sl || got.TPAlgo != tp || len(f.orders) != 0 || len(f.pos) != 1 {
		t.Fatalf("backfill touched the position/orders: %+v orders=%v pos=%v", got, f.orders, f.pos)
	}
	// a nonzero entry is never overwritten
	ep.Entry = 0.005
	f.pos["XUSDT"] = ep
	d.liveReconcile(ctx, time.Now())
	if l.st.Ours["XUSDT"].Entry != 0.0048677 {
		t.Fatalf("nonzero entry overwritten: %v", l.st.Ours["XUSDT"].Entry)
	}
}

// ResolveFill asks userTrades with a recent startTime and retries while the fill is not there yet.
func TestResolveFillRetriesTrades(t *testing.T) {
	banEnv(t)
	old := resolveFillWait
	resolveFillWait = time.Millisecond
	t.Cleanup(func() { resolveFillWait = old })
	var calls int32
	var start string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fapi/v1/order":
			w.Write([]byte(`{"orderId":42,"status":"FILLED","avgPrice":"0.00","executedQty":"10"}`))
		case "/fapi/v1/userTrades":
			start = r.URL.Query().Get("startTime")
			if atomic.AddInt32(&calls, 1) < 3 {
				w.Write([]byte(`[]`))
				return
			}
			w.Write([]byte(`[{"orderId":42,"side":"SELL","price":"0.0048677","qty":"10","time":1}]`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(s.Close)
	c := NewLiveClient("k", "s", LiveGate{DryRun: true})
	c.Base = s.URL
	f, _ := c.ResolveFill(context.Background(), "BBUSDT", ExFill{OrderID: 42, Qty: 10})
	if math.Abs(f.AvgPrice-0.0048677) > 1e-12 || calls != 3 || start == "" {
		t.Fatalf("avg %g calls %d startTime %q", f.AvgPrice, calls, start)
	}
}
