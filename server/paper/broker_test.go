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
