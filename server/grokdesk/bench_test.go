package grokdesk

import (
	"math"
	"testing"

	"auto-trader-ahh/feed"
)

// BenchmarkLoadSymbolCPU measures the CPU part of loadSymbol (15m aggregate + two computeTF) on
// 300 synthetic 5m bars. The rest of a cycle is HTTP round trips and the deliberate pacing sleeps
// (100 ms per symbol in Cycle, 60 ms per symbol in runRulesTF, 120 ms in the scanner).
func BenchmarkLoadSymbolCPU(b *testing.B) {
	cs := make([]feed.Candle, 300)
	px := 100.0
	for i := range cs {
		o := px
		px *= 1 + 0.004*math.Sin(float64(i)/7)
		cs[i] = feed.Candle{OpenTime: int64(i) * 300000, Open: o, High: math.Max(o, px) * 1.002,
			Low: math.Min(o, px) * 0.998, Close: px, Volume: 1000 + float64(i%17)*50, CloseTime: int64(i+1)*300000 - 1}
	}
	p := IndParams{9, 21, 14, 14, 12, 26, 9}
	b.ReportAllocs()
	for b.Loop() {
		computeTF("5m", cs, p, 40, 12)
		computeTF("15m", aggregate(cs, 15*60*1000, 3), p, 40, 6)
	}
}
