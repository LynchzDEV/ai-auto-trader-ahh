package sim

import (
	"context"
	"math"
	"testing"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

func synth(start int64, n int, drift float64) []feed.Candle {
	px := 100.0
	out := make([]feed.Candle, n)
	for i := 0; i < n; i++ {
		o := px
		px *= 1 + drift
		hi := math.Max(o, px) * 1.002
		lo := math.Min(o, px) * 0.998
		out[i] = feed.Candle{
			OpenTime: start + int64(i)*3_600_000, Open: o, High: hi, Low: lo, Close: px, Volume: 1,
			CloseTime: start + int64(i+1)*3_600_000 - 1,
		}
	}
	return out
}

func TestReplayIsDeterministicAndUsesSameBroker(t *testing.T) {
	cs := synth(0, 400, 0.002)
	// a pullback so the reclaim rule has something to see
	for i := 250; i < 270; i++ {
		o := cs[i].Open
		cs[i].Close = o * 0.985
		cs[i].Low = cs[i].Close * 0.998
		cs[i].High = o
	}
	for i := 270; i < 400; i++ {
		o := cs[i-1].Close
		cs[i].Open = o
		cs[i].Close = o * 1.004
		cs[i].High = cs[i].Close * 1.001
		cs[i].Low = o * 0.999
	}
	params := rules.DefaultParams()
	limits := paper.Limits{MaxPositionPct: 25, MaxOpenPositions: 2, DailyLossPct: 50, MaxLeverage: 3, MinRiskReward: 1.5, MinNotional: 10}
	run := func() paper.Trade {
		ser := rules.Prepare(cs, params)
		sess := &Session{
			Broker: paper.NewBroker(10000, 4, 5),
			Params: params,
			Limits: limits,
		}
		err := sess.Run(context.Background(), RunInput{
			Series:  map[string]rules.Series{"BTCUSDT": ser},
			Funding: map[string][]feed.Funding{"BTCUSDT": {{Time: cs[100].OpenTime + 10, Rate: 0.0001}}},
			FromMS:  cs[80].OpenTime,
			ToMS:    cs[len(cs)-1].OpenTime,
			Flatten: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		rep := sess.Report("BTCUSDT", "1h", "rules", cs[80].OpenTime, cs[len(cs)-1].OpenTime, map[string][]feed.Candle{"BTCUSDT": cs})
		if rep.LLMCalls != 0 {
			t.Fatalf("rules mode made %d llm calls", rep.LLMCalls)
		}
		if rep.FinalEquity <= 0 || math.IsNaN(rep.Sharpe) {
			t.Fatalf("bad report %+v", rep)
		}
		again := sess.Report("BTCUSDT", "1h", "rules", cs[80].OpenTime, cs[len(cs)-1].OpenTime, map[string][]feed.Candle{"BTCUSDT": cs})
		if again.NetPnL != rep.NetPnL || again.TradeCount != rep.TradeCount {
			t.Fatal("report not stable")
		}
		return paper.Trade{NetPnL: rep.NetPnL, Reason: "count"}
	}
	a := run()
	b := run()
	if a.NetPnL != b.NetPnL {
		t.Fatalf("not deterministic %v vs %v", a.NetPnL, b.NetPnL)
	}
}

func TestWalkForwardTestStartsAfterTrain(t *testing.T) {
	cs := synth(timeOrigin(), 24*40, 0.001)
	params := rules.DefaultParams()
	ser := rules.Prepare(cs, params)
	from := cs[0].OpenTime
	to := cs[len(cs)-1].OpenTime
	wf, err := WalkForward(context.Background(),
		map[string]rules.Series{"BTCUSDT": ser},
		map[string][]feed.Funding{},
		map[string][]feed.Candle{"BTCUSDT": cs},
		from, to, 10000, 4, 5,
		paper.Limits{MaxPositionPct: 25, MaxOpenPositions: 2, DailyLossPct: 50, MaxLeverage: 3, MinRiskReward: 1.5, MinNotional: 10},
		params, "1h", 10, 5,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(wf.Folds) == 0 {
		t.Fatal("no folds")
	}
	for _, f := range wf.Folds {
		if f.TestFrom <= f.TrainTo {
			t.Fatalf("test overlaps train: %+v", f)
		}
	}
	if wf.OOS.LLMCalls != 0 {
		t.Fatal(wf.OOS.LLMCalls)
	}
}

func timeOrigin() int64 { return 1_700_000_000_000 }
