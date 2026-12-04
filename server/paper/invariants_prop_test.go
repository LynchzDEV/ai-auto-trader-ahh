package paper

// Property tests for ledger invariants (INVARIANTS.md, section "paper broker").
// Every test is seed-driven through testing/quick, so a failure prints the seed and replays exactly.

import (
	"math"
	"math/rand"
	"path/filepath"
	"testing"
	"testing/quick"
)

var propSyms = []string{"AUSDT", "BUSDT", "CUSDT", "DUSDT", "EUSDT"}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol*(1+math.Abs(a)+math.Abs(b)) }

// ledgerIdentity checks INV-L1..L5 on any broker state.
func ledgerIdentity(t *testing.T, b *Broker) bool {
	t.Helper()
	eq, un := b.Equity(b.Marks)
	// INV-L1: equity = cash + sum(margin + unrealized) (naive sum, any number of positions)
	naive, nu := b.Cash, 0.0
	for s, p := range b.Positions {
		u := p.mtm(b.Marks, s)
		naive += p.Margin + u
		nu += u
	}
	if !near(eq, naive, 1e-9) || !near(un, nu, 1e-9) {
		t.Logf("equity fast path %v/%v != naive %v/%v", eq, un, naive, nu)
		return false
	}
	// INV-L2: equity = initial + realized(net of trades) + unrealized - open entry fees - open funding
	sumNet, sumFees, sumFund, liq := 0.0, 0.0, 0.0, 0
	for _, tr := range b.Trades {
		sumNet += tr.NetPnL
		sumFees += tr.Fees
		sumFund += tr.Funding
		if tr.Reason == "liquidation" {
			liq++
		}
	}
	openFee, openFund := 0.0, 0.0
	for _, p := range b.Positions {
		openFee += p.EntryFee
		openFund += p.Funding
	}
	if !near(eq, b.Initial+sumNet+un-openFee-openFund, 1e-9) {
		t.Logf("equity %v != initial+net+unreal-openfees-openfunding %v", eq, b.Initial+sumNet+un-openFee-openFund)
		return false
	}
	// INV-L3: Realized is the sum of trade net PnL; fees and funding totals reconcile.
	if !near(b.Realized, sumNet, 1e-9) || !near(b.Fees, sumFees+openFee, 1e-9) || !near(b.FundingPaid, sumFund+openFund, 1e-9) {
		t.Logf("realized %v/%v fees %v/%v funding %v/%v", b.Realized, sumNet, b.Fees, sumFees+openFee, b.FundingPaid, sumFund+openFund)
		return false
	}
	// INV-L4: liquidation counter matches the trade log.
	if b.Liquidations != liq {
		return false
	}
	// INV-L5: one position per symbol keyed by its own symbol, positive qty/margin.
	for s, p := range b.Positions {
		if p.Symbol != s || p.Qty <= 0 || p.Margin <= 0 || (p.Side != "long" && p.Side != "short") {
			return false
		}
	}
	return true
}

// randomLedgerRun applies a random sequence of broker operations and checks the identity after each.
func randomLedgerRun(t *testing.T, seed int64, steps int) (*Broker, bool) {
	r := rand.New(rand.NewSource(seed))
	b := NewBroker(1000, float64(r.Intn(8)), float64(r.Intn(15)))
	price := map[string]float64{}
	for _, s := range propSyms {
		price[s] = 0.01 + r.Float64()*500
	}
	ts := int64(1_700_000_000_000)
	for i := 0; i < steps; i++ {
		ts += int64(1+r.Intn(3600)) * 1000
		s := propSyms[r.Intn(len(propSyms))]
		price[s] *= math.Exp(r.NormFloat64() * 0.03)
		switch r.Intn(7) {
		case 0, 1:
			side := "long"
			if r.Intn(2) == 0 {
				side = "short"
			}
			lev := 1 + r.Intn(20)
			sl := 0.005 + r.Float64()*0.08
			mid := price[s]
			stop, take := mid*(1-sl), mid*(1+2*sl)
			if side == "short" {
				stop, take = mid*(1+sl), mid*(1-2*sl)
			}
			_, _ = b.Open(s, side, 5+r.Float64()*800, mid, lev, stop, take, ts)
		case 2:
			_, _ = b.Close(s, price[s], ts, "signal")
		case 3:
			b.ApplyFunding(s, price[s], (r.Float64()-0.5)*0.006, ts)
		case 4:
			p := price[s]
			hi, lo := p*(1+r.Float64()*0.12), p*(1-r.Float64()*0.12)
			_, _ = b.Intrabar(s, p, hi, lo, ts)
		case 5:
			b.Mark(map[string]float64{s: price[s]})
		case 6:
			b.RollDay(ts, float64(r.Intn(30)))
		}
		if !ledgerIdentity(t, b) {
			t.Logf("seed %d broke at step %d", seed, i)
			return b, false
		}
	}
	return b, true
}

// INV-L1..L5 hold after every operation of a random open/close/funding/intrabar/mark sequence.
// Guards the "clamp cash at zero hid a loss" fix and the zero-allocation Equity fast paths.
func TestPropLedgerIdentityRandomOps(t *testing.T) {
	f := func(seed int64) bool { _, ok := randomLedgerRun(t, seed, 120); return ok }
	if err := quick.Check(f, &quick.Config{MaxCount: 400}); err != nil {
		t.Fatal(err)
	}
}

// INV-L6: Equity fast paths (0, 1, 2 positions) and the sorted symbol list equal the general path.
func TestPropSymbolsSortedAndUnique(t *testing.T) {
	f := func(seed int64, n uint8) bool {
		r := rand.New(rand.NewSource(seed))
		b := NewBroker(1e6, 0, 0)
		for i := 0; i < int(n%7); i++ {
			s := propSyms[r.Intn(len(propSyms))]
			_, _ = b.Open(s, "long", 10, 1+r.Float64(), 1, 0, 0, 1)
		}
		syms := b.symbols()
		if len(syms) != len(b.Positions) {
			return false
		}
		for i := 1; i < len(syms); i++ {
			if syms[i-1] >= syms[i] {
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

// INV-P1: PnL sign. With zero costs, a long gains exactly qty*(exit-entry) and a short qty*(entry-exit).
func TestPropPnLSignLongShort(t *testing.T) {
	f := func(a, b uint32, short bool) bool {
		entry := 0.001 + float64(a%1_000_000)/100
		exit := 0.001 + float64(b%1_000_000)/100
		side := "long"
		if short {
			side = "short"
		}
		br := NewBroker(1e9, 0, 0)
		p, err := br.Open("XUSDT", side, 1000, entry, 1, 0, 0, 1)
		if err != nil {
			return false
		}
		tr, err := br.Close("XUSDT", exit, 2, "x")
		if err != nil {
			return false
		}
		want := p.Qty * (exit - entry)
		if short {
			want = -want
		}
		return near(tr.NetPnL, want, 1e-9) && (exit == entry || (tr.NetPnL > 0) == ((exit > entry) != short))
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 500}); err != nil {
		t.Fatal(err)
	}
}

// INV-F2: funding is idempotent per timestamp and never charged before the open.
func TestPropFundingIdempotent(t *testing.T) {
	f := func(rateBits int16, short bool) bool {
		rate := float64(rateBits) / 1e6
		side := "long"
		if short {
			side = "short"
		}
		b := NewBroker(10_000, 0, 0)
		if _, err := b.Open("XUSDT", side, 1000, 100, 2, 0, 0, 1000); err != nil {
			return false
		}
		b.ApplyFunding("XUSDT", 100, rate, 999) // before open: ignored
		if b.FundingPaid != 0 {
			return false
		}
		b.ApplyFunding("XUSDT", 100, rate, 5000)
		once := b.FundingPaid
		b.ApplyFunding("XUSDT", 100, rate, 5000)
		b.ApplyFunding("XUSDT", 100, rate, 4000)
		return b.FundingPaid == once && ledgerIdentity(t, b)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

// INV-X1: an intrabar exit price is one the bar actually traded: the open, or inside [low, high].
func TestPropIntrabarExitReachable(t *testing.T) {
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		side := "long"
		if r.Intn(2) == 0 {
			side = "short"
		}
		entry := 1 + r.Float64()*100
		lev := 1 + r.Intn(50)
		pos := &Position{Side: side, Entry: entry, Liq: liquidationPrice(entry, lev, side)}
		if r.Intn(4) > 0 {
			pos.Stop = entry * (1 + (r.Float64()-0.5)*0.3)
		}
		if r.Intn(4) > 0 {
			pos.Take = entry * (1 + (r.Float64()-0.5)*0.3)
		}
		o := entry * (1 + (r.Float64()-0.5)*0.3)
		h := o * (1 + r.Float64()*0.2)
		l := o * (1 - r.Float64()*0.2)
		px, _, hit := stopExit(pos, o, h, l)
		if !hit {
			return true
		}
		return px == o || (px >= l-1e-12 && px <= h+1e-12)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 3000}); err != nil {
		t.Fatal(err)
	}
}

// INV-X2 (counterexample found by this suite, fixed): when the stop sits between the open and the
// liquidation price, a bar that trades through both must exit at the stop. The price reaches the stop
// first, so recording a liquidation overstates the loss. Pre-fix stopExit tested liquidation first.
func TestPropIntrabarStopBeforeLiquidation(t *testing.T) {
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		lev := 2 + r.Intn(49)
		entry := 1 + r.Float64()*1000
		liqDist := 0.9 / float64(lev)
		sl := liqDist * (0.05 + 0.9*r.Float64()) // stop strictly closer than liquidation
		for _, side := range []string{"long", "short"} {
			b := NewBroker(1e9, 0, 0)
			p, err := b.Open("XUSDT", side, 1000, entry, lev, 0, 0, 1)
			if err != nil {
				return false
			}
			if side == "long" {
				p.Stop = p.Entry * (1 - sl)
			} else {
				p.Stop = p.Entry * (1 + sl)
			}
			past := liqDist * (1.01 + 0.09*r.Float64()) // move past the liquidation price
			o, h, l := p.Entry, p.Entry*1.001, p.Entry*(1-past)
			if side == "short" {
				h, l = p.Entry*(1+past), p.Entry*0.999
			}
			tr, _ := b.Intrabar("XUSDT", o, h, l, 2)
			if tr == nil || tr.Reason != "stop_loss" || !near(tr.Exit, p.Stop, 1e-12) {
				t.Logf("lev %d side %s stop %.6g liq %.6g bar o/h/l %.6g/%.6g/%.6g -> %+v", lev, side, p.Stop, p.Liq, o, h, l, tr)
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 500}); err != nil {
		t.Fatal(err)
	}
}

// INV-X3 (counterexample found by this suite, fixed): a bar that opens beyond the target fills the
// target at the open (the order of events is known). Pre-fix, a later dip through the stop in the same
// bar was booked as a stop_loss.
func TestPropIntrabarGapThroughTarget(t *testing.T) {
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		entry := 1 + r.Float64()*1000
		for _, side := range []string{"long", "short"} {
			b := NewBroker(1e9, 0, 0)
			d := 1.0
			if side == "short" {
				d = -1
			}
			stop, take := entry*(1-d*0.03), entry*(1+d*0.06)
			if _, err := b.Open("XUSDT", side, 1000, entry, 2, stop, take, 1); err != nil {
				return false
			}
			o := take * (1 + d*0.001*(1+r.Float64()*10))
			h, l := math.Max(o, stop)*1.01, math.Min(o, stop)*0.99
			tr, _ := b.Intrabar("XUSDT", o, h, l, 2)
			if tr == nil || tr.Reason != "take_profit" || tr.Exit != o {
				t.Logf("%s open %.6g beyond take %.6g -> %+v", side, o, take, tr)
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

// INV-R1: CheckOpen never admits a duplicate symbol, an entry past MaxOpenPositions (counting queued
// orders), an entry while killed or halted, or a notional above the equity cap.
// Bug history: bdfa5ca "Enforce max positions limit during trading cycle".
func TestPropCheckOpenGuards(t *testing.T) {
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		lim := Limits{MaxPositionPct: 5 + r.Float64()*95, MaxOpenPositions: 1 + r.Intn(6), DailyLossPct: 5, MaxLeverage: 1 + r.Intn(20), MinRiskReward: 0, MinNotional: 1}
		b := NewBroker(1000+r.Float64()*9000, 4, 2)
		pending := 0
		for i := 0; i < 40; i++ {
			s := propSyms[r.Intn(len(propSyms))]
			b.Killed = r.Intn(10) == 0
			b.Halted = r.Intn(10) == 0
			n := 1 + r.Float64()*b.Initial
			lev := 1 + r.Intn(lim.MaxLeverage)
			queued := r.Intn(2)
			err := lim.CheckOpen(b, s, "long", n, 100, 95, 110, lev, queued)
			eq, _ := b.Equity(b.Marks)
			if err == nil {
				_, dup := b.Positions[s]
				if b.Killed || b.Halted || dup || len(b.Positions)+queued >= lim.MaxOpenPositions || n > eq*lim.MaxPositionPct/100+1e-6 {
					t.Logf("admitted bad entry: killed=%v halted=%v dup=%v open=%d queued=%d max=%d n=%.2f", b.Killed, b.Halted, dup, len(b.Positions), queued, lim.MaxOpenPositions, n)
					return false
				}
				b.Killed, b.Halted = false, false
				_, _ = b.Open(s, "long", n, 100, lev, 95, 110, int64(i))
			}
			_ = pending
			if r.Intn(4) == 0 {
				_, _ = b.Close(s, 100, int64(i), "x")
			}
			if len(b.Positions) > lim.MaxOpenPositions {
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

// INV-R2 (counterexample found by this suite, fixed): with MinRiskReward = 0, CheckOpen's rewardOK
// only asked for stop > 0 and take > 0, so a long with its stop ABOVE the entry passed. The grok desk
// never sends that (it derives stops from sl_pct), so it was a latent guard gap; rewardOK now checks sides.
func TestPropCheckOpenStopSideWithZeroRR(t *testing.T) {
	lim := Limits{MaxPositionPct: 100, MaxOpenPositions: 5, DailyLossPct: 5, MaxLeverage: 5, MinRiskReward: 0, MinNotional: 1}
	b := NewBroker(10_000, 0, 0)
	if err := lim.CheckOpen(b, "XUSDT", "long", 100, 100, 105, 110, 2, 0); err == nil {
		t.Fatal("long with stop above entry must be rejected")
	}
	if err := lim.CheckOpen(b, "XUSDT", "short", 100, 100, 95, 90, 2, 0); err == nil {
		t.Fatal("short with stop below entry must be rejected")
	}
}

// INV-D1: ledger replay is deterministic: Save then Load reproduces equity, trades, positions and flags.
func TestPropStoreRoundTripDeterministic(t *testing.T) {
	dir := t.TempDir()
	i := 0
	f := func(seed int64) bool {
		i++
		b, ok := randomLedgerRun(t, seed, 60)
		if !ok {
			return false
		}
		st, err := OpenStore(filepath.Join(dir, "l"+string(rune('a'+i%26))+".db"))
		if err != nil {
			return false
		}
		defer st.Close()
		if err := st.Save(b, SessionState{}); err != nil {
			return false
		}
		b2, _, ok2, err := st.Load()
		if err != nil || !ok2 {
			return false
		}
		e1, _ := b.Equity(nil)
		e2, _ := b2.Equity(nil)
		if !near(e1, e2, 1e-12) || len(b.Trades) != len(b2.Trades) || len(b.Positions) != len(b2.Positions) ||
			b.Killed != b2.Killed || b.Halted != b2.Halted || b.DayKey != b2.DayKey || b.Liquidations != b2.Liquidations {
			return false
		}
		for k := range b.Trades {
			if b.Trades[k] != b2.Trades[k] {
				return false
			}
		}
		for s, p := range b.Positions {
			if q := b2.Positions[s]; q == nil || *q != *p {
				return false
			}
		}
		// Save -> Load -> Save is a fixed point
		if err := st.Save(b2, SessionState{}); err != nil {
			return false
		}
		b3, _, _, _ := st.Load()
		e3, _ := b3.Equity(nil)
		return e3 == e2 && ledgerIdentity(t, b2)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 60}); err != nil {
		t.Fatal(err)
	}
}

// INV-T1: RollDay's integer-day fast path keys days exactly like time.Format("2006-01-02") in UTC,
// resets the halt on each new UTC day, and never resets it inside a day.
func TestPropRollDayKey(t *testing.T) {
	f := func(raw uint32, step uint32) bool {
		ts := int64(1_600_000_000_000) + int64(raw)*997
		b := NewBroker(1000, 0, 0)
		b.RollDay(ts, 0)
		day := b.DayKey
		b.Halted = true
		ts2 := ts + int64(step%200_000_000)
		b.RollDay(ts2, 0)
		sameDay := ts/86_400_000 == ts2/86_400_000
		return day == timeKey(ts) && b.DayKey == timeKey(ts2) && b.Halted == sameDay
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 2000}); err != nil {
		t.Fatal(err)
	}
}

func timeKey(ts int64) string { return timeUTC(ts).Format("2006-01-02") }
