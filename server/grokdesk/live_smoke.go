package grokdesk

import (
	"context"
	"fmt"
	"io"
	"math"
	"time"
)

// TestnetSmoke places one tiny real order on the Binance futures TESTNET (fake money) and walks it through
// the same calls the runner uses: isolated margin, leverage, market entry, stop and take-profit orders,
// position read-back, reduce-only close, stop cancel, fill/fee read-back. The caller must pass a client whose
// gate is Testnet and not DryRun; refuse anything else so it can never touch the real market.
func TestnetSmoke(ctx context.Context, api LiveAPI, gate LiveGate, sym string, w io.Writer) error {
	if !gate.Testnet || gate.DryRun {
		return fmt.Errorf("testorder only runs on the testnet with DRY_RUN=0 (BINANCE_ENV=testnet)")
	}
	say := func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) }
	rules, err := api.Rules(ctx, sym)
	if err != nil {
		return fmt.Errorf("rules: %w", err)
	}
	mark, err := api.MarkPrice(ctx, sym)
	if err != nil {
		return fmt.Errorf("mark: %w", err)
	}
	qty := FloorToStep(rules.MinNotional*1.5/mark, rules.Step) + rules.Step
	qty = math.Max(qty, rules.MinQty)
	if qty*mark < rules.MinNotional*1.2 {
		qty += rules.Step
	}
	say("symbol %s testnet mark %g, qty %s (~%.2f USDT), min notional %g", sym, mark, FormatDecimals(qty, rules.Step), qty*mark, rules.MinNotional)
	if err := api.SetIsolated(ctx, sym); err != nil {
		return fmt.Errorf("isolated: %w", err)
	}
	lev, err := api.SetLeverage(ctx, sym, 2)
	if err != nil {
		return fmt.Errorf("leverage: %w", err)
	}
	say("margin ISOLATED, leverage %dx", lev)
	started := time.Now().UnixMilli()
	id := fmt.Sprintf("gdsmoke%d", started)
	fill, err := api.Market(ctx, sym, "BUY", qty, false, id)
	if err != nil {
		return fmt.Errorf("entry: %w", err)
	}
	fill = resolveAPIFill(ctx, api, sym, fill)
	say("entry order %d %s avg %g qty %g", fill.OrderID, fill.Status, fill.AvgPrice, fill.Qty)
	roundTick := func(v float64) float64 {
		if rules.Tick > 0 {
			return math.Round(v/rules.Tick) * rules.Tick
		}
		return v
	}
	sl, serr := api.StopOrder(ctx, sym, "SELL", "STOP_MARKET", roundTick(mark*0.95), id+"s")
	tp, terr := api.StopOrder(ctx, sym, "SELL", "TAKE_PROFIT_MARKET", roundTick(mark*1.05), id+"t")
	say("stop order id=%d err=%v | take-profit order id=%d err=%v", sl, serr, tp, terr)
	pos, perr := api.Positions(ctx)
	foundPos := false
	for _, p := range pos {
		if p.Symbol == sym {
			foundPos = true
			say("exchange position: amt %g entry %g margin %s lev %d", p.Amt, p.Entry, p.Margin, p.Lev)
		}
	}
	if perr != nil {
		say("positions read error: %v", perr)
	} else if !foundPos {
		say("exchange position: none visible after entry")
	}
	var closeErr error
	var cf ExFill
	closeQty := fill.Qty
	if closeQty <= 0 {
		closeQty = qty
	}
	cf, closeErr = api.Market(ctx, sym, "SELL", closeQty, true, id+"x")
	if closeErr == nil {
		cf = resolveAPIFill(ctx, api, sym, cf)
	}
	say("close order %d %s avg %g err=%v", cf.OrderID, cf.Status, cf.AvgPrice, closeErr)
	cerr := api.CancelAlgos(ctx, sym)
	say("cancel stop orders err=%v", cerr)
	ids := []int64{fill.OrderID, cf.OrderID}
	trs, terrs := waitTrades(ctx, api, sym, started-15_000, ids, 8*time.Second)
	var pnl, fee float64
	for _, t := range trs {
		pnl += t.RealizedPL
		if t.Asset == "USDT" || t.Asset == "USDC" || t.Asset == "" {
			fee += t.Commission
		}
	}
	if fill.AvgPrice <= 0 {
		if avg, _ := vwapOf(trs, fill.OrderID); avg > 0 {
			fill.AvgPrice = avg
			say("entry avg from userTrades: %g", fill.AvgPrice)
		}
	}
	if cf.AvgPrice <= 0 {
		if avg, _ := vwapOf(trs, cf.OrderID); avg > 0 {
			cf.AvgPrice = avg
			say("close avg from userTrades: %g", cf.AvgPrice)
		}
	}
	say("fills: %d, realized %.4f, fees %.4f", len(trs), pnl, fee)
	if terrs != nil {
		say("userTrades: %v", terrs)
	}
	leftAlgos, errA := api.OpenAlgos(ctx, sym)
	leftOrders, errO := api.OpenOrders(ctx, sym)
	leftPos, errP := api.Positions(ctx)
	var still []string
	for _, p := range leftPos {
		if p.Symbol == sym && p.Amt != 0 {
			still = append(still, fmt.Sprintf("position %s amt %g", p.Symbol, p.Amt))
		}
	}
	if len(leftAlgos) > 0 {
		still = append(still, fmt.Sprintf("algo orders %v", leftAlgos))
	}
	if len(leftOrders) > 0 {
		still = append(still, fmt.Sprintf("regular orders %v", leftOrders))
	}
	if errA != nil || errO != nil || errP != nil {
		say("leftover check errors: algos=%v orders=%v positions=%v", errA, errO, errP)
	}
	if len(still) > 0 {
		return fmt.Errorf("leftovers after smoke: %v", still)
	}
	for _, e := range []error{serr, terr, closeErr, cerr, terrs} {
		if e != nil {
			return fmt.Errorf("smoke test had errors (see above): %w", e)
		}
	}
	if fill.OrderID == 0 || cf.OrderID == 0 {
		return fmt.Errorf("missing order id (entry %d close %d)", fill.OrderID, cf.OrderID)
	}
	if fill.AvgPrice <= 0 || cf.AvgPrice <= 0 {
		return fmt.Errorf("avg price still 0 (entry %g close %g)", fill.AvgPrice, cf.AvgPrice)
	}
	if len(trs) < 2 {
		return fmt.Errorf("expected at least 2 userTrades (entry+close), got %d", len(trs))
	}
	if pnl == 0 && fee == 0 {
		return fmt.Errorf("realized and fees are both 0 after %d fills", len(trs))
	}
	say("TESTNET SMOKE OK: entry, stop, take-profit, close and cancel all worked; no leftover orders/positions")
	return nil
}

func resolveAPIFill(ctx context.Context, api LiveAPI, sym string, fill ExFill) ExFill {
	if fill.AvgPrice > 0 && fill.Qty > 0 {
		return fill
	}
	if q, err := api.Order(ctx, sym, fill.OrderID); err == nil {
		if fill.AvgPrice <= 0 {
			fill.AvgPrice = q.AvgPrice
		}
		if fill.Qty <= 0 {
			fill.Qty = q.Qty
		}
		if q.Status != "" {
			fill.Status = q.Status
		}
	}
	return fill
}

// waitTrades retries userTrades until both order IDs appear or the wait elapses.
func waitTrades(ctx context.Context, api LiveAPI, sym string, sinceMS int64, ids []int64, wait time.Duration) ([]ExTrade, error) {
	want := map[int64]bool{}
	for _, id := range ids {
		if id > 0 {
			want[id] = true
		}
	}
	deadline := time.Now().Add(wait)
	var last []ExTrade
	var lastErr error
	for {
		trs, err := api.Trades(ctx, sym, sinceMS)
		if err != nil {
			lastErr = err
		} else {
			var hit []ExTrade
			seen := map[int64]bool{}
			for _, t := range trs {
				if want[t.OrderID] {
					hit = append(hit, t)
					seen[t.OrderID] = true
				}
			}
			last = hit
			if len(seen) >= len(want) && len(hit) >= len(want) {
				return hit, nil
			}
		}
		if time.Now().After(deadline) {
			if lastErr != nil && len(last) == 0 {
				return last, lastErr
			}
			if len(last) < len(want) {
				return last, fmt.Errorf("userTrades only returned %d fill(s) for order ids %v", len(last), ids)
			}
			return last, nil
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
}

// Leftovers reports open positions and open orders on the order host (for inspect/cleanup).
func Leftovers(ctx context.Context, api LiveAPI) (pos []ExPos, algos, orders map[string][]int64, err error) {
	pos, err = api.Positions(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	algos, orders = map[string][]int64{}, map[string][]int64{}
	seen := map[string]bool{}
	for _, p := range pos {
		seen[p.Symbol] = true
	}
	// also check BTCUSDT (smoke default) even if flat
	seen["BTCUSDT"] = true
	var first error
	for sym := range seen {
		if ids, e := api.OpenAlgos(ctx, sym); e != nil {
			if first == nil {
				first = e
			}
		} else if len(ids) > 0 {
			algos[sym] = ids
		}
		if ids, e := api.OpenOrders(ctx, sym); e != nil {
			if first == nil {
				first = e
			}
		} else if len(ids) > 0 {
			orders[sym] = ids
		}
	}
	return pos, algos, orders, first
}

// FlattenLeftovers closes every open position and cancels leftover orders. Testnet gate only.
func FlattenLeftovers(ctx context.Context, api LiveAPI, gate LiveGate, w io.Writer) error {
	if !gate.Testnet || gate.DryRun {
		return fmt.Errorf("flatten-leftovers only runs on the testnet with DRY_RUN=0")
	}
	say := func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) }
	pos, err := api.Positions(ctx)
	if err != nil {
		return err
	}
	syms := map[string]bool{}
	for _, p := range pos {
		syms[p.Symbol] = true
		side, q := "SELL", p.Amt
		if p.Amt < 0 {
			side, q = "BUY", -p.Amt
		}
		if q == 0 {
			continue
		}
		fill, err := api.Market(ctx, p.Symbol, side, q, true, fmt.Sprintf("gdclean%d", time.Now().UnixMilli()))
		say("close %s %s qty %g order %d err=%v", p.Symbol, side, q, fill.OrderID, err)
		if err != nil {
			return err
		}
	}
	// always attempt BTCUSDT cancel too (smoke default)
	syms["BTCUSDT"] = true
	for sym := range syms {
		if err := api.CancelAlgos(ctx, sym); err != nil {
			say("cancel %s: %v", sym, err)
			return err
		}
		say("cancel %s: clear", sym)
	}
	pos, algos, orders, err := Leftovers(ctx, api)
	if err != nil {
		return err
	}
	if len(pos) > 0 || len(algos) > 0 || len(orders) > 0 {
		return fmt.Errorf("still leftover: positions=%d algos=%v orders=%v", len(pos), algos, orders)
	}
	say("leftovers: none")
	return nil
}
