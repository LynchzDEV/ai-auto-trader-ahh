package market

import (
	"math/rand"
	"testing"
)

// INV-MK1 (9cf5cdb): move maturity thresholds scale with the timeframe: for the same closes, a lower timeframe is
// never classed as more mature than a higher one, the score matches the label, and candlesSinceCross is in range.
func TestPropMoveMaturityScalesWithTimeframe(t *testing.T) {
	tfs := []string{"1d", "4h", "2h", "1h", "30m", "15m", "5m", "3m", "1m"} // decreasing timeframe = increasing multiplier
	score := map[string]int{"EARLY": 1, "MID": 2, "LATE": 3, "EXHAUSTED": 4}
	for seed := int64(0); seed < 2000; seed++ {
		r := rand.New(rand.NewSource(seed))
		n := 31 + r.Intn(300)
		c := make([]float64, n)
		p := 100.0
		drift := r.NormFloat64() * 0.003
		for i := range c {
			p *= 1 + drift + r.NormFloat64()*0.004
			c[i] = p
		}
		prev := 5
		for _, tf := range tfs {
			k, lab, sc := calculateMoveMaturity(c, 9, 21, tf)
			if k < 0 || k >= n || score[lab] != sc {
				t.Fatalf("seed %d tf %s: k=%d label=%s score=%d", seed, tf, k, lab, sc)
			}
			if sc > prev {
				t.Fatalf("seed %d: %s is more mature (%d) than a higher timeframe (%d)", seed, tf, sc, prev)
			}
			prev = sc
		}
	}
	if _, lab, _ := calculateMoveMaturity(make([]float64, 30), 9, 21, "5m"); lab != "UNKNOWN" {
		t.Fatal("short input must be UNKNOWN")
	}
}
