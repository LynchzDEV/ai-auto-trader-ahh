package paper

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenCloseFeesAndSlippage(t *testing.T) {
	b := NewBroker(1000, 4, 5) // 4 bps fee, 5 bps slip
	pos, err := b.Open("BTCUSDT", "long", 100, 100, 2, 90, 120, 1)
	if err != nil {
		t.Fatal(err)
	}
	fill := 100 * (1 + 0.0005)
	if math.Abs(pos.Entry-fill) > 1e-9 {
		t.Fatalf("entry %v want %v", pos.Entry, fill)
	}
	fee := 100 * 0.0004
	margin := 50.0
	if math.Abs(b.Cash-(1000-margin-fee)) > 1e-6 {
		t.Fatalf("cash %v", b.Cash)
	}
	tr, err := b.Close("BTCUSDT", 110, 2, "signal")
	if err != nil {
		t.Fatal(err)
	}
	exit := 110 * (1 - 0.0005)
	gross := (exit - fill) * pos.Qty
	exitFee := exit * pos.Qty * 0.0004
	want := gross - fee - exitFee
	if math.Abs(tr.NetPnL-want) > 1e-6 {
		t.Fatalf("pnl %v want %v", tr.NetPnL, want)
	}
	eq, unreal := b.Equity(nil)
	if unreal != 0 || math.Abs(eq-(1000+want)) > 1e-6 {
		t.Fatalf("equity %v unreal %v", eq, unreal)
	}
}

func TestFundingAndPessimisticStop(t *testing.T) {
	b := NewBroker(1000, 0, 0)
	if _, err := b.Open("BTCUSDT", "long", 100, 100, 2, 95, 110, 0); err != nil {
		t.Fatal(err)
	}
	b.ApplyFunding("BTCUSDT", 100, 0.0001, 8*3600*1000)
	if math.Abs(b.FundingPaid-0.01) > 1e-9 {
		t.Fatalf("funding %v", b.FundingPaid)
	}
	// both stop and target inside the bar: stop wins
	tr, err := b.Intrabar("BTCUSDT", 100, 111, 94, 9)
	if err != nil || tr == nil || tr.Reason != "stop_loss" {
		t.Fatalf("trade %+v err %v", tr, err)
	}
	if tr.Exit != 95 {
		t.Fatalf("exit %v", tr.Exit)
	}
}

// Inside a bar, price leaves the open continuously, so the stop fills when it
// sits between the open and liquidation. A gap through liquidation still
// liquidates at the open; a gap through the stop but short of liquidation
// stops at the open.
func TestIntrabarStopBeforeLiquidation(t *testing.T) {
	tests := []struct {
		name       string
		side       string
		stop, take float64
		liq        float64
		open, high float64
		low        float64
		reason     string
		exit       float64
	}{
		{"long both crossed", "long", 96, 0, 94, 100, 101, 90, "stop_loss", 96},
		{"long 20x stop inside liq", "long", 95.95, 0, 95.5, 97, 98, 94, "stop_loss", 95.95},
		{"long gap past liq", "long", 96, 0, 94, 93, 100, 90, "liquidation", 93},
		{"long gap past stop", "long", 96, 0, 94, 95, 100, 90, "stop_loss", 95},
		{"long liq nearer", "long", 90, 0, 95, 100, 101, 88, "liquidation", 95},
		{"long no stop", "long", 0, 0, 95, 100, 101, 90, "liquidation", 95},
		{"long stop before target", "long", 96, 110, 94, 100, 112, 90, "stop_loss", 96},

		{"short both crossed", "short", 104, 0, 108, 100, 110, 99, "stop_loss", 104},
		{"short 20x stop inside liq", "short", 104.05, 0, 104.5, 103, 106, 102, "stop_loss", 104.05},
		{"short gap past liq", "short", 104, 0, 106, 108, 110, 100, "liquidation", 108},
		{"short gap past stop", "short", 104, 0, 108, 105, 112, 100, "stop_loss", 105},
		{"short liq nearer", "short", 110, 0, 106, 100, 112, 99, "liquidation", 106},
		{"short no stop", "short", 0, 0, 106, 100, 110, 99, "liquidation", 106},
		{"short stop before target", "short", 104, 90, 108, 100, 112, 88, "stop_loss", 104},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBroker(10000, 0, 0)
			b.Positions["XUSDT"] = &Position{
				Symbol: "XUSDT", Side: tc.side, Qty: 1, Entry: 100,
				Margin: 10, Stop: tc.stop, Take: tc.take, Liq: tc.liq,
			}
			tr, err := b.Intrabar("XUSDT", tc.open, tc.high, tc.low, 2)
			if err != nil || tr == nil || tr.Reason != tc.reason || tr.Exit != tc.exit {
				t.Fatalf("got reason %q exit %v err %v, want %s at %v", reasonOf(tr), exitOf(tr), err, tc.reason, tc.exit)
			}
		})
	}
}

func reasonOf(tr *Trade) string {
	if tr == nil {
		return ""
	}
	return tr.Reason
}

func exitOf(tr *Trade) float64 {
	if tr == nil {
		return 0
	}
	return tr.Exit
}

func TestRiskDailyLossKillAndMaxPositions(t *testing.T) {
	limits := Limits{
		MaxPositionPct: 50, MaxOpenPositions: 1, DailyLossPct: 3,
		MaxLeverage: 3, MinRiskReward: 1.5, MinNotional: 10,
	}
	b := NewBroker(1000, 0, 0)
	b.DayKey = "2024-01-01"
	b.DayStart = 1000
	b.Cash = 960
	b.RollDay(time.Date(2024, 1, 1, 5, 0, 0, 0, time.UTC).UnixMilli(), 3)
	if !b.Halted {
		t.Fatal("expected daily halt")
	}
	if _, err := b.Open("BTCUSDT", "long", 100, 100, 2, 90, 130, 1); err == nil {
		t.Fatal("halt should block entries")
	}
	b.Halted = false
	b.Cash = 1000
	if _, err := b.Open("BTCUSDT", "long", 100, 100, 2, 90, 130, 1); err != nil {
		t.Fatal(err)
	}
	if err := limits.CheckOpen(b, "ETHUSDT", "long", 100, 100, 90, 130, 2, 0); err == nil {
		t.Fatal("expected max positions")
	}
	b.Killed = true
	if _, err := b.Open("ETHUSDT", "short", 100, 100, 2, 110, 80, 2); err == nil {
		t.Fatal("kill should block")
	}
	b.Killed = false
	if err := limits.CheckOpen(b, "ETHUSDT", "long", 100, 100, 99, 101, 2, 0); err == nil {
		t.Fatal("expected rr rejection and position cap")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paper.db")
	st, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	b := NewBroker(10000, 4, 5)
	if _, err := b.Open("ETHUSDT", "short", 500, 2000, 2, 2100, 1800, 10); err != nil {
		t.Fatal(err)
	}
	b.Mark(map[string]float64{"ETHUSDT": 1900})
	state := SessionState{Regimes: map[string]string{"ETHUSDT": "DOWN"}, Pending: map[string]Pending{}, LastBars: map[string]int64{"ETHUSDT": 10}}
	if err := st.Save(b, state); err != nil {
		t.Fatal(err)
	}
	if err := st.AddCosts([]CostRow{{TS: time.Now().UTC(), USD: 0.02, Symbol: "ETHUSDT", Reason: "signal", Model: "m", Called: true}}); err != nil {
		t.Fatal(err)
	}
	st.Close()

	st, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, gotState, ok, err := st.Load()
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	if _, exists := got.Positions["ETHUSDT"]; !exists {
		t.Fatal("missing position")
	}
	if gotState.Regimes["ETHUSDT"] != "DOWN" || gotState.LastBars["ETHUSDT"] != 10 {
		t.Fatalf("state %+v", gotState)
	}
	status := StatusOf(got, "paper", false, 0.02)
	if status.OpenPositions != 1 || status.Ledger != "ok" || status.Positions[0].Side != "short" {
		t.Fatalf("%+v", status)
	}
	if status.UnrealizedPnL <= 0 {
		t.Fatalf("short should be in profit, unreal %v", status.UnrealizedPnL)
	}
}
