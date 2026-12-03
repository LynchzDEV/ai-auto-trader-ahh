package sim

import (
	"context"
	"testing"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

func benchCandles(n int) []feed.Candle {
	out := make([]feed.Candle, n)
	px := 100.0
	for i := 0; i < n; i++ {
		o := px
		if i%50 < 40 {
			px *= 1.002
		} else {
			px *= 0.997
		}
		hi := o
		if px > hi {
			hi = px
		}
		lo := o
		if px < lo {
			lo = px
		}
		out[i] = feed.Candle{
			OpenTime: int64(i) * 3_600_000, Open: o, High: hi * 1.001, Low: lo * 0.999, Close: px, Volume: 1,
			CloseTime: int64(i+1)*3_600_000 - 1,
		}
	}
	return out
}

func BenchmarkRulesBacktest(b *testing.B) {
	cs := benchCandles(20_000)
	params := rules.DefaultParams()
	ser := rules.Prepare(cs, params)
	limits := paper.Limits{MaxPositionPct: 25, MaxOpenPositions: 2, DailyLossPct: 50, MaxLeverage: 3, MinRiskReward: 1.5, MinNotional: 10}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sess := &Session{Broker: paper.NewBroker(10000, 4, 5), Params: params, Limits: limits}
		if err := sess.Run(context.Background(), RunInput{
			Series:  map[string]rules.Series{"BTCUSDT": ser},
			FromMS:  cs[0].OpenTime,
			ToMS:    cs[len(cs)-1].OpenTime,
			Flatten: true,
		}); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(cs)), "bars/op")
}

func BenchmarkPrepare(b *testing.B) {
	cs := benchCandles(20_000)
	params := rules.DefaultParams()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rules.Prepare(cs, params)
	}
}
