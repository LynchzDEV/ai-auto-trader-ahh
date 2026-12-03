package sim

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

// Fold is one walk-forward train/test pair. Parameters are chosen on the train
// window only and then locked for the test window.
type Fold struct {
	TrainFrom     string  `json:"train_from"`
	TrainTo       string  `json:"train_to"`
	TestFrom      string  `json:"test_from"`
	TestTo        string  `json:"test_to"`
	ADXMin        float64 `json:"adx_min"`
	ATRStopMult   float64 `json:"atr_stop_mult"`
	ATRTakeMult   float64 `json:"atr_take_mult"`
	TrainSharpe   float64 `json:"train_sharpe"`
	TrainTrades   int     `json:"train_trades"`
	TestNetPnLPct float64 `json:"test_net_pnl_pct"`
	TestTrades    int     `json:"test_trades"`
	Selection     string  `json:"selection"`
}

// WalkForwardResult is the stitched out-of-sample run plus each fold.
type WalkForwardResult struct {
	TrainDays int    `json:"train_days"`
	TestDays  int    `json:"test_days"`
	Folds     []Fold `json:"folds"`
	OOS       Report `json:"out_of_sample"`
}

// WalkForward refits a small parameter grid on each train window and trades
// the following test window. Positions are flattened at each test boundary.
func WalkForward(ctx context.Context, series map[string]rules.Series, funding map[string][]feed.Funding, candles map[string][]feed.Candle, from, to int64, initial, feeBps, slipBps float64, limits paper.Limits, base rules.Params, interval string, trainDays, testDays int) (*WalkForwardResult, error) {
	if trainDays <= 0 {
		trainDays = 180
	}
	if testDays <= 0 {
		testDays = 60
	}
	grid := rules.Grid(base)
	train := int64(trainDays) * 24 * 3600 * 1000
	test := int64(testDays) * 24 * 3600 * 1000
	var folds []Fold
	var stitched []point
	var trades []paper.Trade
	carried := initial
	var fees, fundingPaid float64
	var liq int
	var firstTest, lastTest int64

	for testFrom := from + train; testFrom < to; testFrom += test {
		testTo := testFrom + test - 1
		if testTo > to {
			break
		}
		trainFrom := testFrom - train
		params, trainSharpe, trainTrades, how := pickParams(ctx, series, funding, trainFrom, testFrom-1, initial, feeBps, slipBps, limits, base, grid, interval)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sess := &Session{
			Broker: paper.NewBroker(carried, feeBps, slipBps),
			Params: params,
			Limits: limits,
		}
		err := sess.Run(ctx, RunInput{
			Series:  retarget(series, params),
			Funding: funding,
			FromMS:  testFrom,
			ToMS:    testTo,
			Flatten: true,
		})
		if err != nil {
			return nil, err
		}
		final, _ := sess.Broker.Equity(sess.Broker.Marks)
		testPct := 0.0
		if carried > 0 {
			testPct = (final - carried) / carried * 100
		}
		folds = append(folds, Fold{
			TrainFrom:     time.UnixMilli(trainFrom).UTC().Format(time.RFC3339),
			TrainTo:       time.UnixMilli(testFrom - 1).UTC().Format(time.RFC3339),
			TestFrom:      time.UnixMilli(testFrom).UTC().Format(time.RFC3339),
			TestTo:        time.UnixMilli(testTo).UTC().Format(time.RFC3339),
			ADXMin:        params.ADXMin,
			ATRStopMult:   params.ATRStopMult,
			ATRTakeMult:   params.ATRTakeMult,
			TrainSharpe:   trainSharpe,
			TrainTrades:   trainTrades,
			TestNetPnLPct: testPct,
			TestTrades:    len(sess.Broker.Trades),
			Selection:     how,
		})
		stitched = append(stitched, sess.points...)
		trades = append(trades, sess.Broker.Trades...)
		fees += sess.Broker.Fees
		fundingPaid += sess.Broker.FundingPaid
		liq += sess.Broker.Liquidations
		carried = final
		if firstTest == 0 {
			firstTest = testFrom
		}
		lastTest = testTo
	}
	if len(folds) == 0 {
		return nil, fmt.Errorf("walk-forward produced no folds; the window is shorter than train (%d days) plus test (%d days)", trainDays, testDays)
	}
	final, netPct, maxDD, sharpe, n, win := Summarize(initial, stitched, trades, interval)
	symbols := make([]string, 0, len(candles))
	for sym := range candles {
		symbols = append(symbols, sym)
	}
	sortStrings(symbols)
	oos := Report{
		Label:          "walk-forward-oos",
		Symbols:        symbols,
		Interval:       interval,
		From:           time.UnixMilli(firstTest).UTC().Format(time.RFC3339),
		To:             time.UnixMilli(lastTest).UTC().Format(time.RFC3339),
		Mode:           "rules-walk-forward",
		Bars:           len(stitched),
		InitialEquity:  initial,
		FinalEquity:    final,
		NetPnL:         final - initial,
		NetPnLPct:      netPct,
		MaxDrawdownPct: maxDD,
		WinRatePct:     win,
		TradeCount:     n,
		Sharpe:         sharpe,
		SharpeBasis:    "stitched out-of-sample equity-bar returns, sample standard deviation, no risk-free rate",
		BuyHoldPct:     buyHoldPortfolio(candles, symbols, firstTest, lastTest),
		BuyHoldBasis:   "equal-weight unlevered long over the stitched test windows, no fees",
		FeesPaid:       fees,
		FundingPaid:    fundingPaid,
		Liquidations:   liq,
		LLMCalls:       0,
	}
	wins := 0
	for _, tr := range trades {
		if tr.NetPnL > 0 {
			wins++
		}
	}
	oos.WinningTrades = wins
	oos.LosingTrades = n - wins
	fillWorst(&oos, trades, initial)
	return &WalkForwardResult{
		TrainDays: trainDays,
		TestDays:  testDays,
		Folds:     folds,
		OOS:       oos,
	}, nil
}

func pickParams(ctx context.Context, series map[string]rules.Series, funding map[string][]feed.Funding, from, to int64, initial, feeBps, slipBps float64, limits paper.Limits, base rules.Params, grid []rules.Params, interval string) (rules.Params, float64, int, string) {
	type scored struct {
		sharpe float64
		n      int
		ok     bool
	}
	scores := make([]scored, len(grid))
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, p := range grid {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(i int, p rules.Params) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// Each candidate reads the shared indicator arrays and writes only
			// its own broker. ADX and ATR multiples live on the series params.
			tuned := retarget(series, p)
			sess := &Session{
				Broker: paper.NewBroker(initial, feeBps, slipBps),
				Params: p,
				Limits: limits,
			}
			if err := sess.Run(ctx, RunInput{Series: tuned, Funding: funding, FromMS: from, ToMS: to, Flatten: true}); err != nil {
				return
			}
			_, _, _, sharpe, n, _ := Summarize(initial, sess.points, sess.Broker.Trades, interval)
			if n < 5 {
				return
			}
			scores[i] = scored{sharpe: sharpe, n: n, ok: true}
		}(i, p)
	}
	wg.Wait()

	best := base.Normalize()
	bestSharpe := -1e9
	bestTrades := 0
	found := false
	// Scan in grid order so ties resolve the same way as a serial search.
	for i, p := range grid {
		sc := scores[i]
		if !sc.ok {
			continue
		}
		if !found || sc.sharpe > bestSharpe+1e-9 || (sc.sharpe == bestSharpe && sc.n > bestTrades) {
			best = p.Normalize()
			best.ADXMin = p.ADXMin
			best.ATRStopMult = p.ATRStopMult
			best.ATRTakeMult = p.ATRTakeMult
			bestSharpe = sc.sharpe
			bestTrades = sc.n
			found = true
		}
	}
	if !found {
		return base.Normalize(), 0, 0, "default"
	}
	return best, bestSharpe, bestTrades, "train_sharpe"
}

// retarget copies series and swaps Params so signal thresholds match the candidate.
// Indicator arrays stay valid because the grid does not change lookback lengths.
func retarget(series map[string]rules.Series, p rules.Params) map[string]rules.Series {
	p = p.Normalize()
	out := make(map[string]rules.Series, len(series))
	for sym, ser := range series {
		ser.Params = p
		out[sym] = ser
	}
	return out
}
