package paper

import (
	"math"
	"testing"
	"testing/quick"
)

func limitsForProp() Limits {
	return Limits{
		MaxPositionPct: 100, MaxOpenPositions: 4, DailyLossPct: 50,
		MaxLeverage: 5, MinRiskReward: 1.5, MinNotional: 1,
	}
}

// A round trip's flat equity is initial cash plus the trade's net PnL.
// Clamping cash at zero used to hide a loss and break this identity.
func TestPropRoundTripEquityMatchesPnL(t *testing.T) {
	f := func(px uint16, up uint16, lev uint8, slip uint8) bool {
		price := 20 + float64(px%5_000)
		delta := float64(int(up)%400) - 50
		leverage := 1 + int(lev%5)
		slipBps := float64(slip % 20)
		b := NewBroker(10_000, 4, slipBps)
		notional := 500.0
		if _, err := b.Open("BTCUSDT", "long", notional, price, leverage, price*0.5, price*2, 1); err != nil {
			return true
		}
		exit := price + delta
		if exit <= 1 {
			exit = 1
		}
		tr, err := b.Close("BTCUSDT", exit, 2, "signal")
		if err != nil {
			return false
		}
		eq, unreal := b.Equity(nil)
		if unreal != 0 {
			return false
		}
		if math.Abs(tr.NetPnL-(eq-b.Initial)) > 1e-6 {
			return false
		}
		if math.Abs(b.Realized-tr.NetPnL) > 1e-6 {
			return false
		}
		return tr.Fees > 0
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatal(err)
	}
}

// A positive funding rate charges longs and credits shorts by notional * rate.
func TestPropFundingSign(t *testing.T) {
	f := func(px uint16, rateBits uint16) bool {
		price := 50 + float64(px%1000)
		rate := (float64(int(rateBits)%200) - 100) / 100000
		long := NewBroker(10_000, 0, 0)
		short := NewBroker(10_000, 0, 0)
		if _, err := long.Open("BTCUSDT", "long", 1000, price, 2, price*0.5, price*2, 0); err != nil {
			return false
		}
		if _, err := short.Open("BTCUSDT", "short", 1000, price, 2, price*2, price*0.5, 0); err != nil {
			return false
		}
		long.ApplyFunding("BTCUSDT", price, rate, 1)
		short.ApplyFunding("BTCUSDT", price, rate, 1)
		if math.Abs(long.FundingPaid+short.FundingPaid) > 1e-8 {
			return false
		}
		want := 1000 * rate
		return math.Abs(long.FundingPaid-want) < 1e-6
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatal(err)
	}
}

// When a bar trades through both the stop and the target, the stop is the fill.
func TestPropStopWinsWhenBothTouched(t *testing.T) {
	f := func(px uint16) bool {
		price := 100 + float64(px%1000)
		b := NewBroker(10_000, 0, 0)
		stop := price * 0.95
		take := price * 1.10
		if _, err := b.Open("BTCUSDT", "long", 100, price, 2, stop, take, 1); err != nil {
			return false
		}
		tr, err := b.Intrabar("BTCUSDT", price, take*1.01, stop*0.99, 2)
		if err != nil || tr == nil {
			return false
		}
		return tr.Reason == "stop_loss" && math.Abs(tr.Exit-stop) < 1e-9
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Fatal(err)
	}
}

// Notional above the equity cap is rejected, and a second position past the
// max-open count is rejected.
func TestPropRiskCaps(t *testing.T) {
	lim := limitsForProp()
	f := func(eq uint16, extra uint16) bool {
		equity := 1000 + float64(eq%20_000)
		b := NewBroker(equity, 0, 0)
		over := equity*lim.MaxPositionPct/100 + 1 + float64(extra%100)
		if err := lim.CheckOpen(b, "BTCUSDT", "long", over, 100, 90, 130, 2, 0); err == nil {
			return false
		}
		okSize := equity * lim.MaxPositionPct / 100 * 0.5
		if okSize < lim.MinNotional {
			okSize = lim.MinNotional
		}
		if err := lim.CheckOpen(b, "BTCUSDT", "long", okSize, 100, 90, 130, 2, 0); err != nil {
			return false
		}
		if _, err := b.Open("BTCUSDT", "long", okSize, 100, 2, 90, 130, 1); err != nil {
			return false
		}
		b2 := NewBroker(equity, 0, 0)
		lim1 := lim
		lim1.MaxOpenPositions = 1
		if _, err := b2.Open("BTCUSDT", "long", okSize, 100, 2, 90, 130, 1); err != nil {
			return false
		}
		return lim1.CheckOpen(b2, "ETHUSDT", "long", okSize, 100, 90, 130, 2, 0) != nil
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 40}); err != nil {
		t.Fatal(err)
	}
}

// After a UTC day loses dailyLossPct, new entries are refused until the next day.
func TestPropDailyLossStop(t *testing.T) {
	ts := int64(1717200000000) // 2024-06-01 00:00:00 UTC
	b := NewBroker(1000, 0, 0)
	b.Cash = 960
	b.DayStart = 1000
	b.DayKey = "2024-06-01"
	b.dayNum = ts / 86_400_000
	b.RollDay(ts, 3)
	if !b.Halted {
		t.Fatal("expected halt")
	}
	if _, err := b.Open("BTCUSDT", "long", 100, 100, 2, 90, 130, ts); err == nil {
		t.Fatal("halt must block entries")
	}
	b.RollDay(ts+86_400_000, 3)
	if b.Halted {
		t.Fatal("new UTC day clears the halt")
	}
}
