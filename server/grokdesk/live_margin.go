package grokdesk

import (
	"fmt"
)

const (
	liveHardFreeMarginPct = 15.0 // at least this % of the capital cap stays unused (fees + adverse moves)
	liveDefaultFeeRate    = 0.0005
)

const (
	SkipMargin        = "skipped_margin"
	SkipMinNotional   = "skipped_min_notional"
	SkipTestnetSymbol = "skipped_testnet_symbol"
)

// SkipError is a refused live entry that must not be booked on the shadow ledger.
type SkipError struct {
	Code string
	Msg  string
}

func (e *SkipError) Error() string {
	if e == nil {
		return ""
	}
	if e.Msg == "" {
		return e.Code
	}
	return e.Code + ": " + e.Msg
}

func skip(code, format string, a ...any) *SkipError {
	return &SkipError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

func isSkip(err error) *SkipError {
	if e, ok := err.(*SkipError); ok {
		return e
	}
	return nil
}

// marginBudget is the maximum sum of initial margins allowed: capital minus the free reserve.
// The free reserve is at least 15% and cannot be loosened.
func marginBudget(capital, freePct float64) float64 {
	if capital <= 0 {
		return 0
	}
	if freePct < liveHardFreeMarginPct {
		freePct = liveHardFreeMarginPct
	}
	return capital * (1 - freePct/100)
}

// marginFit is a notional/leverage pair that fits in the remaining margin budget.
type marginFit struct {
	Qty       float64
	Notional  float64
	Margin    float64
	Lev       int
	LevRaised bool
	QtyScaled bool
	Note      string
}

// fitMargin keeps the planned notional if it fits; otherwise it first raises leverage up to maxLev
// to cut margin, then scales qty down (never below minNotional*buffer or minQty). Otherwise skip.
func fitMargin(notional, mark float64, lev, maxLev int, remain, minNotional, minQty, maxQty, step, feeRate, notionalBuf float64) (marginFit, *SkipError) {
	if lev < 1 {
		lev = 1
	}
	if maxLev < 1 {
		maxLev = 1
	}
	if lev > maxLev {
		lev = maxLev
	}
	if feeRate <= 0 {
		feeRate = liveDefaultFeeRate
	}
	if notionalBuf < 1 {
		notionalBuf = 1.02
	}
	if mark <= 0 || notional <= 0 {
		return marginFit{}, skip(SkipMinNotional, "notional or mark is not positive")
	}
	floorQty := func(n float64) (qty, realN float64) {
		qty = FloorToStep(n/mark, step)
		if maxQty > 0 && qty > maxQty {
			qty = FloorToStep(maxQty, step)
		}
		return qty, qty * mark
	}
	feeOf := func(n float64) float64 { return n * feeRate * 2 } // entry + exit taker
	need := func(n float64, L int) float64 { return n/float64(L) + feeOf(n) }

	qty, realN := floorQty(notional)
	if qty < minQty || qty <= 0 {
		return marginFit{}, skip(SkipMinNotional, "qty %.8g below minQty %.8g (notional %.2f): skipped, not upsized", qty, minQty, notional)
	}
	if realN < minNotional*notionalBuf {
		return marginFit{}, skip(SkipMinNotional, "notional %.2f below min notional %.2f: skipped, not upsized", realN, minNotional)
	}

	ok := func(n float64, L int, raised, scaled bool, note string) (marginFit, *SkipError) {
		q, rn := floorQty(n)
		if q < minQty || q <= 0 || rn < minNotional*notionalBuf {
			return marginFit{}, skip(SkipMargin, "after fitting, notional %.2f is below the exchange minimum (min %.2f)", rn, minNotional)
		}
		if need(rn, L) > remain+1e-9 {
			return marginFit{}, skip(SkipMargin, "notional %.2f at %dx needs %.2f USDT margin, only %.2f free in the capital cap budget", rn, L, need(rn, L), remain)
		}
		return marginFit{Qty: q, Notional: rn, Margin: rn / float64(L), Lev: L, LevRaised: raised, QtyScaled: scaled, Note: note}, nil
	}

	if need(realN, lev) <= remain+1e-9 {
		return ok(realN, lev, false, false, "")
	}

	raised := false
	if lev < maxLev {
		for L := lev + 1; L <= maxLev; L++ {
			if need(realN, L) <= remain+1e-9 {
				note := fmt.Sprintf("raised leverage %dx->%dx to fit the margin budget (remain %.2f)", lev, L, remain)
				return ok(realN, L, true, false, note)
			}
		}
		if maxLev > lev {
			lev = maxLev
			raised = true
		}
	}

	// Still doesn't fit at maxLev: shrink notional so margin+fees <= remain.
	div := 1/float64(lev) + 2*feeRate
	if div <= 0 || remain <= 0 {
		return marginFit{}, skip(SkipMargin, "no free margin left in the capital cap (remain %.2f, used already committed)", remain)
	}
	maxN := remain / div
	q, rn := floorQty(maxN)
	if q < minQty || q <= 0 || rn < minNotional*notionalBuf {
		return marginFit{}, skip(SkipMargin, "need %.2f USDT margin for a full-size fill at %dx; only %.2f free, and scaling down would fall below min notional %.2f", need(realN, lev), lev, remain, minNotional)
	}
	note := fmt.Sprintf("scaled notional %.2f->%.2f at %dx to fit the margin budget (remain %.2f)", realN, rn, lev, remain)
	if raised {
		note = fmt.Sprintf("raised leverage to %dx and ", lev) + note
	}
	return ok(rn, lev, raised, true, note)
}
