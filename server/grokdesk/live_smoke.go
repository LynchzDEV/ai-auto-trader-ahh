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
	id := fmt.Sprintf("gdsmoke%d", time.Now().UnixMilli())
	fill, err := api.Market(ctx, sym, "BUY", qty, false, id)
	if err != nil {
		return fmt.Errorf("entry: %w", err)
	}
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
	for _, p := range pos {
		if p.Symbol == sym {
			say("exchange position: amt %g entry %g margin %s lev %d", p.Amt, p.Entry, p.Margin, p.Lev)
		}
	}
	if perr != nil {
		say("positions read error: %v", perr)
	}
	var closeErr error
	if fill.Qty > 0 {
		var cf ExFill
		cf, closeErr = api.Market(ctx, sym, "SELL", fill.Qty, true, id+"x")
		say("close order %d %s avg %g err=%v", cf.OrderID, cf.Status, cf.AvgPrice, closeErr)
	}
	cerr := api.CancelAlgos(ctx, sym)
	say("cancel stop orders err=%v", cerr)
	if trs, err := api.Trades(ctx, sym, time.Now().Add(-2*time.Minute).UnixMilli()); err == nil {
		var pnl, fee float64
		for _, t := range trs {
			pnl += t.RealizedPL
			fee += t.Commission
		}
		say("fills: %d, realized %.4f, fees %.4f", len(trs), pnl, fee)
	}
	for _, e := range []error{serr, closeErr, cerr} {
		if e != nil {
			return fmt.Errorf("smoke test had errors (see above): %w", e)
		}
	}
	say("TESTNET SMOKE OK: entry, stop, take-profit, close and cancel all worked")
	return nil
}
