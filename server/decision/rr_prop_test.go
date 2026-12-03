package decision

import (
	"math"
	"testing"
	"testing/quick"
)

// The removed midpoint check is a property, not a special case: for any stop
// below any target, the midpoint entry makes reward equal risk.
func TestPropMidpointRatioIsAlwaysOne(t *testing.T) {
	f := func(stop, width uint32) bool {
		s := 1 + float64(stop%1_000_000)
		w := 1 + float64(width%1_000_000)
		take := s + w
		entry := (s + take) / 2
		ratio, ok := RewardToRisk(ActionOpenLong, entry, s, take)
		return ok && math.Abs(ratio-1) < 1e-9
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

// A real entry does not collapse to 1. Scaling the target distance scales the ratio.
func TestPropRewardScalesWithTargetDistance(t *testing.T) {
	f := func(risk, mult uint16) bool {
		r := 1 + float64(risk%10_000)
		m := 1 + float64(mult%20)
		entry := 1000 + r*2
		stop := entry - r
		take := entry + r*m
		ratio, ok := RewardToRisk(ActionOpenLong, entry, stop, take)
		if !ok {
			return false
		}
		return math.Abs(ratio-m) < 1e-9
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}
