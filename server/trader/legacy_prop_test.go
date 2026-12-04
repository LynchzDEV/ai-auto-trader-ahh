package trader

import (
	"io"
	"log"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"testing"
	"testing/quick"

	"auto-trader-ahh/ai"
	"auto-trader-ahh/exchange"
	"auto-trader-ahh/market"
	"auto-trader-ahh/store"
)

func quiet(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
}

func rcEngine(rc store.RiskControlConfig) *Engine {
	return &Engine{strategy: &store.Strategy{Config: store.StrategyConfig{RiskControl: rc}},
		positions: map[string]*exchange.Position{}, peakPnLCache: map[string]peakPnLEntry{}}
}

// INV-LT1 (7565b2a): signal confirmation compares directions, so every bullish/bearish/close spelling maps to one class
// and nothing else is ever an entry direction.
func TestPropNormalizeActionDirection(t *testing.T) {
	class := map[string]string{"BUY": "bullish", "LONG": "bullish", "open_long": "bullish", "SELL": "bearish", "SHORT": "bearish",
		"open_short": "bearish", "CLOSE": "close", "close_long": "close", "close_short": "close"}
	f := func(s string) bool {
		got := normalizeActionDirection(s)
		if want, ok := class[s]; ok {
			return got == want
		}
		return got == "hold"
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 20000}); err != nil {
		t.Fatal(err)
	}
	for k := range class {
		if !f(k) || !f(strings.ToLower(k)) || !f(" "+k) {
			t.Fatalf("%q", k)
		}
	}
}

// INV-LT2 (6eaaa21, c133c2b, 82a7934, f58ccf3): the peak P&L is the max P&L seen for the CURRENT position instance
// (same entry price) since it opened or was cleared; a stale peak from an earlier position never leaks in.
func TestPropPeakPnLTiedToEntry(t *testing.T) {
	quiet(t)
	for seed := int64(0); seed < 500; seed++ {
		r := rand.New(rand.NewSource(seed))
		e := rcEngine(store.RiskControlConfig{})
		model := map[string]struct {
			v, entry float64
			ok       bool
		}{}
		syms := []string{"A", "B"}
		sides := []string{"LONG", "SHORT"}
		for i := 0; i < 200; i++ {
			s, sd := syms[r.Intn(2)], sides[r.Intn(2)]
			k := s + "_" + sd
			switch r.Intn(6) {
			case 0:
				e.ClearPeakPnL(s, sd)
				delete(model, k)
			default:
				entry := []float64{100, 100, 100, 101.5}[r.Intn(4)]
				pnl := r.NormFloat64() * 5
				e.UpdatePeakPnL(s, sd, pnl, entry)
				m := model[k]
				if !m.ok || m.entry != entry || pnl > m.v {
					model[k] = struct {
						v, entry float64
						ok       bool
					}{pnl, entry, true}
				}
			}
			for _, s2 := range syms {
				for _, sd2 := range sides {
					if got, want := e.GetPeakPnL(s2, sd2), model[s2+"_"+sd2].v; got != want {
						t.Fatalf("seed %d step %d %s %s: peak %v want %v", seed, i, s2, sd2, got, want)
					}
				}
			}
		}
	}
}

// INV-LT3 (bdfa5ca): no new position once len(positions) >= MaxPositions (default 3).
func TestPropEnforceMaxPositions(t *testing.T) {
	f := func(maxp int8, n uint8) bool {
		e := rcEngine(store.RiskControlConfig{MaxPositions: int(maxp)})
		for i := 0; i < int(n%12); i++ {
			e.positions[string(rune('A'+i))] = &exchange.Position{}
		}
		lim := int(maxp)
		if lim <= 0 {
			lim = 3
		}
		return (e.enforceMaxPositions() != nil) == (len(e.positions) >= lim)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 5000}); err != nil {
		t.Fatal(err)
	}
}

// INV-LT4 (395a8ad, c9ea0e7, 8e36f7c, d2ca65b): the SL/TP the engine trades are positive and inside the configured
// floors/ceiling (hybrid mode), or >= the 3% floor with TP raised to keep R:R (legacy mode), and an accepted
// (getSLTPPercentages -> validateRiskRewardRatioPct) open keeps TP/SL >= MinRiskRewardRatio when it is enabled.
func TestPropSLTPAdjustAndValidate(t *testing.T) {
	quiet(t)
	f := func(sl, tp, minRR, minSL, maxSL, minTP float64, trust bool) bool {
		sl, tp = math.Mod(math.Abs(sl), 40), math.Mod(math.Abs(tp), 80)
		minRR, minSL, minTP = math.Mod(math.Abs(minRR), 5), math.Mod(math.Abs(minSL), 4), math.Mod(math.Abs(minTP), 8)
		maxSL = minSL + math.Mod(math.Abs(maxSL), 10)
		rc := store.RiskControlConfig{TrustAIForTPSL: trust, MinRiskRewardRatio: minRR, MinSLPercent: minSL, MaxSLPercent: maxSL, MinTPPercent: minTP}
		e := rcEngine(rc)
		gs, gt := e.getSLTPPercentages(&ai.TradingDecision{StopLossPct: sl, TakeProfitPct: tp})
		if !(gs > 0 && gt > 0) {
			return false
		}
		if trust {
			effMinSL, effMaxSL, effMinTP := 2.0, 5.0, 3.0
			if minSL > 0 {
				effMinSL = minSL
			}
			if maxSL > 0 {
				effMaxSL = maxSL
			}
			if minTP > 0 {
				effMinTP = minTP
			}
			if gt < effMinTP || gs < math.Min(effMinSL, effMaxSL) || (gs > effMaxSL && gs != effMinSL) {
				return false
			}
		} else if gs < 3 {
			return false
		}
		if e.validateRiskRewardRatioPct(gs, gt) == nil && minRR > 0 && gs <= 20 && gt <= 50 {
			return gt/gs >= minRR*(1-1e-12)
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 20000}); err != nil {
		t.Fatal(err)
	}
}

// INV-LT4b (refuted, documented, not fixed: legacy live engine): "an SL above 10% will be validated" (the log line in
// getSLTPPercentages) is false: validateRiskRewardRatioPct skips every SL above 20%, so legacy mode accepts any SL.
func TestCounterexampleLegacyWideStopSkipsValidation(t *testing.T) {
	quiet(t)
	e := rcEngine(store.RiskControlConfig{MinRiskRewardRatio: 3})
	sl, tp := e.getSLTPPercentages(&ai.TradingDecision{StopLossPct: 35, TakeProfitPct: 0})
	if err := e.validateRiskRewardRatioPct(sl, tp); err != nil || sl != 35 {
		t.Fatalf("behaviour changed (good?): sl=%v tp=%v err=%v; update INVARIANTS.md", sl, tp, err)
	}
}

// INV-LT5 (008cacd, a592086): the weak-volume filter compares the last COMPLETED candle with the MEDIAN of the five
// completed candles before it: the forming candle never matters and one spike among the five never flips it.
func TestPropWeakVolumeUsesCompletedCandlesAndMedian(t *testing.T) {
	quiet(t)
	e := rcEngine(store.RiskControlConfig{})
	weak := func(vols []float64) bool {
		ks := make([]exchange.Kline, len(vols))
		for i, v := range vols {
			ks[i] = exchange.Kline{OpenTime: int64(i), Open: 100, High: 100.1, Low: 99.9, Close: 100, Volume: v}
		}
		res := e.checkEntrySafety("XUSDT", &ai.TradingDecision{Action: "BUY"}, &market.MarketData{CurrentPrice: 100, EMA9: 100.5, EMA21: 100, Klines: ks})
		for _, w := range res.Warnings {
			if w.Filter == "weak-volume" {
				return true
			}
		}
		return false
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 3000; i++ {
		n := 7 + r.Intn(10)
		v := make([]float64, n)
		for j := range v {
			v[j] = 1 + r.Float64()*100
		}
		five := append([]float64(nil), v[n-7:n-2]...)
		sort.Float64s(five)
		want := v[n-2] < five[2]*0.4
		if weak(v) != want {
			t.Fatalf("vols %v: weak=%v want %v", v, !want, want)
		}
		v2 := append([]float64(nil), v...)
		v2[n-1] = r.Float64() * 1e6 // the forming candle
		v2[n-7+r.Intn(5)] *= 1000   // one spike among the five
		five2 := append([]float64(nil), v2[n-7:n-2]...)
		sort.Float64s(five2)
		if weak(v2) != (v2[n-2] < five2[2]*0.4) {
			t.Fatalf("forming/spike changed the verdict: %v", v2)
		}
	}
}
