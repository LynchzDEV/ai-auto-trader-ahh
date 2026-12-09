package grokdesk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

// btcBars builds 1h BTC bars whose last bar closed at or before nowMS; trend > 0 rises, < 0 falls.
func btcBars(nowMS int64, n int, trend float64) []qbar {
	last := nowMS/h1*h1 - h1
	return mkHourly(n, last-int64(n-1)*h1, func(i int) float64 { return 100 + trend*float64(i) })
}

type mirrorRun struct {
	entries []PendingEntry
	fetches int
}

// runGate mirrors one source position with the gate on/off and BTC trend, returning the captured entry.
func runGate(t *testing.T, gate *MirrorBTCGate, trend float64, pos MirrorPos) (*mirrorRun, *Desk) {
	t.Helper()
	writeUni(t, pos.Symbol)
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.Mirror = MirrorConfig{Enabled: true, BTCLongGate: gate}
	st, err := paper.OpenStore(filepath.Join(d.C.OpsDir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	d.Store = st
	d.prem[pos.Symbol], d.premAt = Premium{Mark: pos.Entry}, time.Now()
	now := time.Now().UTC()
	r := &mirrorRun{}
	d.btcBarsFn = func(ctx context.Context, limit int) ([]qbar, string, error) {
		r.fetches++
		return btcBars(now.UnixMilli(), limit, trend), "binance", nil
	}
	d.mirrorExecFn = func(ctx context.Context, p PendingEntry) { r.entries = append(r.entries, p) }
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast+desk10", Positions: []MirrorPos{pos}})
	d.mirrorSync(context.Background(), now)
	if len(r.entries) != 1 {
		t.Fatalf("expected one mirrored entry, got %d (results %+v)", len(r.entries), d.S.Results)
	}
	return r, d
}

func notionalPct(p PendingEntry) float64 { return p.D.SizePct * float64(p.D.Leverage) }

func gpos(side, src string) MirrorPos {
	stop, take := 95.0, 110.0
	if side == "short" {
		stop, take = 105, 90
	}
	return MirrorPos{Symbol: "XUSDT", Side: side, Entry: 100, Stop: stop, Take: take, OpenMS: time.Now().Add(-time.Minute).UnixMilli(), Notional: 300, Src: src}
}

var gateOn = &MirrorBTCGate{Enabled: true, Sources: []string{"fast"}, LookbackDays: 7, Down: 0.5}

func TestMirrorBTCGate(t *testing.T) {
	near := func(a, b float64) bool { return a > b*0.999 && a < b*1.001 }
	base, _ := runGate(t, nil, -0.1, gpos("long", "fast"))
	ref := notionalPct(base.entries[0])
	if base.fetches != 0 {
		t.Fatal("option off must not fetch BTC data")
	}
	off, _ := runGate(t, &MirrorBTCGate{Enabled: false}, -0.1, gpos("long", "fast"))
	if !near(notionalPct(off.entries[0]), ref) || off.fetches != 0 {
		t.Fatalf("option off changed size: %v vs %v", notionalPct(off.entries[0]), ref)
	}
	down, _ := runGate(t, gateOn, -0.1, gpos("long", "fast"))
	if got := notionalPct(down.entries[0]); !near(got, ref*0.5) {
		t.Fatalf("down regime fast long: notional %% %v, want %v", got, ref*0.5)
	}
	up, _ := runGate(t, gateOn, +0.1, gpos("long", "fast"))
	if got := notionalPct(up.entries[0]); !near(got, ref) {
		t.Fatalf("up regime fast long: %v want %v", got, ref)
	}
	baseS, _ := runGate(t, nil, -0.1, gpos("short", "fast"))
	sh, _ := runGate(t, gateOn, -0.1, gpos("short", "fast"))
	if !near(notionalPct(sh.entries[0]), notionalPct(baseS.entries[0])) {
		t.Fatalf("short changed: %v vs %v", notionalPct(sh.entries[0]), notionalPct(baseS.entries[0]))
	}
	cc, _ := runGate(t, gateOn, -0.1, gpos("long", "desk10"))
	if !near(notionalPct(cc.entries[0]), ref) {
		t.Fatalf("desk10 (cc) long changed: %v vs %v", notionalPct(cc.entries[0]), ref)
	}
	old, _ := runGate(t, gateOn, -0.1, gpos("long", "")) // book from an old pusher without src tags
	if !near(notionalPct(old.entries[0]), ref) {
		t.Fatalf("untagged long changed: %v vs %v", notionalPct(old.entries[0]), ref)
	}
}

func TestMirrorBTCGateDataFailureIsX1(t *testing.T) {
	d := testDesk(t)
	d.C.Mirror = MirrorConfig{Enabled: true, BTCLongGate: gateOn}
	d.btcBarsFn = func(ctx context.Context, limit int) ([]qbar, string, error) {
		return nil, "", context.DeadlineExceeded
	}
	if m, _ := d.mirrorLongMult(context.Background(), gpos("long", "fast"), "long", time.Now()); m != 1 {
		t.Fatalf("data failure must leave size x1, got %v", m)
	}
	d2 := testDesk(t)
	d2.C.Mirror = MirrorConfig{Enabled: true, BTCLongGate: gateOn}
	d2.btcBarsFn = func(ctx context.Context, limit int) ([]qbar, string, error) {
		return btcBars(time.Now().UnixMilli(), limit, -0.1), "gate", nil
	}
	if m, _ := d2.mirrorLongMult(context.Background(), gpos("long", "fast"), "long", time.Now()); m != 1 {
		t.Fatalf("non-Binance candles must leave size x1, got %v", m)
	}
}

// The regime is read on the last 1h bar closed at or before the SOURCE open time (backtest: floor(Ts/1h)*1h-1h),
// so a later bar (e.g. a crash after the source opened) must not change the multiplier.
func TestMirrorBTCGateNoLookahead(t *testing.T) {
	d := testDesk(t)
	d.C.Mirror = MirrorConfig{Enabled: true, MaxAgeMins: 2880, BTCLongGate: gateOn}
	now := time.Now().UTC()
	open := now.UnixMilli()/h1*h1 - 3*h1 + 10*60000 // source opened 10 min into the hour, 3 h ago
	n := 168 + 60
	// rising until the bar that closed before the open, then a crash afterwards
	lastBeforeOpen := open/h1*h1 - h1
	first := now.UnixMilli()/h1*h1 - h1 - int64(n-1)*h1
	bars := mkHourly(n, first, func(i int) float64 {
		if first+int64(i)*h1 <= lastBeforeOpen {
			return 100 + 0.1*float64(i)
		}
		return 50
	})
	d.btcBarsFn = func(ctx context.Context, limit int) ([]qbar, string, error) { return bars, "binance", nil }
	p := gpos("long", "fast")
	p.OpenMS = open
	if m, note := d.mirrorLongMult(context.Background(), p, "long", now); m != 1 {
		t.Fatalf("used bars after the source open: x%v (%s)", m, note)
	}
	// exact backtest definition: r7 = close[last closed bar] / close[168 bars earlier] - 1, < 0 -> x0.5
	r, ok := btcReturn(bars, open, 168)
	if !ok || r <= 0 {
		t.Fatalf("btcReturn as of the open: %v %v", r, ok)
	}
	p.OpenMS = now.UnixMilli()
	d.mbtc = mirrorBTCCache{}
	if m, _ := d.mirrorLongMult(context.Background(), p, "long", now); m != 0.5 {
		t.Fatalf("after the crash a new open should be x0.5, got %v", m)
	}
}

// A scaled mirrored long still closes in full when the source closes it.
func TestMirrorBTCGateScaledPositionClosesFully(t *testing.T) {
	d := testDesk(t)
	d.C.OpsDir = t.TempDir()
	d.C.Mirror = MirrorConfig{Enabled: true, BTCLongGate: gateOn}
	st, err := paper.OpenStore(filepath.Join(d.C.OpsDir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d.Store = st
	d.btcBarsFn = func(ctx context.Context, limit int) ([]qbar, string, error) {
		return btcBars(time.Now().UnixMilli(), limit, -0.1), "binance", nil
	}
	writeUni(t, "XUSDT")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"symbol":"XUSDT","markPrice":"101","lastFundingRate":"0","nextFundingTime":0}]`))
	}))
	defer srv.Close()
	d.M = &Market{Base: srv.URL, GateBase: srv.URL, Tries: 1}
	d.prem["XUSDT"], d.premAt = Premium{Mark: 101}, time.Now()
	now := time.Now()
	if _, err := d.B.Open("XUSDT", "long", 150, 100, 2, 95, 110, now.UnixMilli()); err != nil { // half-size copy
		t.Fatal(err)
	}
	d.S.Meta["XUSDT"] = &PosMeta{RequestID: mirrorPrefix + "XUSDT|7"}
	writeMirror(t, d, MirrorBook{UpdatedMS: now.UnixMilli(), Equity: 1000, Source: "fast"})
	d.mirrorSync(context.Background(), now)
	if d.B.Positions["XUSDT"] != nil {
		t.Fatal("scaled mirrored position not closed when the source closed")
	}
	if n := len(d.B.Trades); n != 1 || d.B.Trades[0].Reason != "mirror_close" {
		t.Fatalf("expected one full mirror_close trade, got %+v", d.B.Trades)
	}
}
