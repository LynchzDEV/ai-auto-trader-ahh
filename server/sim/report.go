package sim

import (
	"math"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
)

// Report is the honest performance summary for one rules or walk-forward run.
type Report struct {
	Label            string         `json:"label"`
	Symbols          []string       `json:"symbols"`
	Interval         string         `json:"interval"`
	From             string         `json:"from"`
	To               string         `json:"to"`
	DataSource       string         `json:"data_source,omitempty"`
	FundingSource    string         `json:"funding_source,omitempty"`
	FundingPoints    int            `json:"funding_points"`
	Mode             string         `json:"mode"`
	Bars             int            `json:"bars"`
	InitialEquity    float64        `json:"initial_equity"`
	FinalEquity      float64        `json:"final_equity"`
	NetPnL           float64        `json:"net_pnl"`
	NetPnLPct        float64        `json:"net_pnl_pct"`
	MaxDrawdownPct   float64        `json:"max_drawdown_pct"`
	WinRatePct       float64        `json:"win_rate_pct"`
	TradeCount       int            `json:"trade_count"`
	WinningTrades    int            `json:"winning_trades"`
	LosingTrades     int            `json:"losing_trades"`
	Sharpe           float64        `json:"sharpe"`
	SharpeBasis      string         `json:"sharpe_basis"`
	BuyHoldPct       float64        `json:"buy_and_hold_pct"`
	BuyHoldBasis     string         `json:"buy_and_hold_basis"`
	FeesPaid         float64        `json:"fees_paid"`
	FundingPaid      float64        `json:"funding_paid"`
	Liquidations     int            `json:"liquidations"`
	LLMCalls         int            `json:"llm_calls"`
	WorstTradePnL    float64        `json:"worst_trade_pnl"`
	WorstTradePct    float64        `json:"worst_trade_pct"`
	WorstTradeSymbol string         `json:"worst_trade_symbol,omitempty"`
	WorstTradeReason string         `json:"worst_trade_reason,omitempty"`
	Skipped          map[string]int `json:"skipped,omitempty"`
	SymbolStats      []SymbolStats  `json:"symbol_stats,omitempty"`
}

// SymbolStats breaks a portfolio run down by market.
type SymbolStats struct {
	Symbol     string  `json:"symbol"`
	Trades     int     `json:"trades"`
	WinRatePct float64 `json:"win_rate_pct"`
	NetPnL     float64 `json:"net_pnl"`
	BuyHoldPct float64 `json:"buy_and_hold_pct"`
}

// Report builds metrics from the session after Run.
func (s *Session) Report(label, interval, mode string, from, to int64, candles map[string][]feed.Candle) Report {
	symbols := make([]string, 0, len(candles))
	for sym := range candles {
		symbols = append(symbols, sym)
	}
	sortStrings(symbols)
	final, _ := s.Broker.Equity(s.Broker.Marks)
	if n := len(s.points); n > 0 {
		final = s.points[n-1].Equity
	}
	net := final - s.Broker.Initial
	netPct := 0.0
	if s.Broker.Initial > 0 {
		netPct = net / s.Broker.Initial * 100
	}
	dd, sharpe, basis := drawdownAndSharpe(s.Broker.Initial, s.points, interval)
	wins, losses := 0, 0
	per := map[string]*SymbolStats{}
	for _, sym := range symbols {
		per[sym] = &SymbolStats{Symbol: sym, BuyHoldPct: buyHold(candles[sym], from, to)}
	}
	for _, tr := range s.Broker.Trades {
		if tr.NetPnL > 0 {
			wins++
		} else {
			losses++
		}
		st := per[tr.Symbol]
		if st == nil {
			st = &SymbolStats{Symbol: tr.Symbol}
			per[tr.Symbol] = st
		}
		st.Trades++
		st.NetPnL += tr.NetPnL
	}
	for _, st := range per {
		w := 0
		for _, tr := range s.Broker.Trades {
			if tr.Symbol == st.Symbol && tr.NetPnL > 0 {
				w++
			}
		}
		if st.Trades > 0 {
			st.WinRatePct = float64(w) / float64(st.Trades) * 100
		}
	}
	stats := make([]SymbolStats, 0, len(per))
	for _, sym := range symbols {
		if st, ok := per[sym]; ok {
			stats = append(stats, *st)
		}
	}
	winRate := 0.0
	if len(s.Broker.Trades) > 0 {
		winRate = float64(wins) / float64(len(s.Broker.Trades)) * 100
	}
	fundingN := 0
	// funding point count is filled by the caller when it knows the raw series
	rep := Report{
		Label:          label,
		Symbols:        symbols,
		Interval:       interval,
		From:           time.UnixMilli(from).UTC().Format(time.RFC3339),
		To:             time.UnixMilli(to).UTC().Format(time.RFC3339),
		Mode:           mode,
		Bars:           len(s.points),
		InitialEquity:  s.Broker.Initial,
		FinalEquity:    final,
		NetPnL:         net,
		NetPnLPct:      netPct,
		MaxDrawdownPct: dd,
		WinRatePct:     winRate,
		TradeCount:     len(s.Broker.Trades),
		WinningTrades:  wins,
		LosingTrades:   losses,
		Sharpe:         sharpe,
		SharpeBasis:    basis,
		BuyHoldPct:     buyHoldPortfolio(candles, symbols, from, to),
		BuyHoldBasis:   "equal-weight unlevered long from first to last close in the window, no fees",
		FeesPaid:       s.Broker.Fees,
		FundingPaid:    s.Broker.FundingPaid,
		Liquidations:   s.Broker.Liquidations,
		Skipped:        s.Skips,
		SymbolStats:    stats,
		FundingPoints:  fundingN,
	}
	fillWorst(&rep, s.Broker.Trades, s.Broker.Initial)
	if s.Gate != nil {
		rep.LLMCalls = s.Gate.Calls
		if rep.Mode == "" {
			rep.Mode = s.Gate.Mode
		}
	}
	if rep.Mode == "" {
		rep.Mode = "rules"
	}
	return rep
}

func drawdownAndSharpe(initial float64, pts []point, interval string) (maxDD, sharpe float64, basis string) {
	peak := initial
	prev := initial
	var rets []float64
	var step int64
	var prevTS int64
	for _, p := range pts {
		if p.Equity > peak {
			peak = p.Equity
		}
		if peak > 0 {
			dd := (peak - p.Equity) / peak * 100
			if dd > maxDD {
				maxDD = dd
			}
		}
		if prev > 0 {
			rets = append(rets, p.Equity/prev-1)
		}
		if prevTS > 0 && step == 0 {
			step = p.TS - prevTS
		}
		prev = p.Equity
		prevTS = p.TS
	}
	periods := periodsPerYear(interval, step)
	basis = "equity-bar simple returns, sample standard deviation, no risk-free rate, annualized with sqrt(periods)"
	return maxDD, sharpeRatio(rets, periods), basis
}

func sharpeRatio(rets []float64, periods float64) float64 {
	if len(rets) < 2 || periods <= 0 {
		return 0
	}
	m := 0.0
	for _, r := range rets {
		m += r
	}
	m /= float64(len(rets))
	ss := 0.0
	for _, r := range rets {
		d := r - m
		ss += d * d
	}
	std := math.Sqrt(ss / float64(len(rets)-1))
	if std == 0 {
		return 0
	}
	return m / std * math.Sqrt(periods)
}

func periodsPerYear(interval string, stepMS int64) float64 {
	switch interval {
	case "1m":
		return 365 * 24 * 60
	case "5m":
		return 365 * 24 * 12
	case "15m":
		return 365 * 24 * 4
	case "1h":
		return 365 * 24
	case "4h":
		return 365 * 6
	case "1d":
		return 365
	}
	if stepMS <= 0 {
		return 365 * 24
	}
	return float64(365*24*3600*1000) / float64(stepMS)
}

func buyHoldPortfolio(candles map[string][]feed.Candle, symbols []string, from, to int64) float64 {
	if len(symbols) == 0 {
		return 0
	}
	sum := 0.0
	n := 0
	for _, sym := range symbols {
		sum += buyHold(candles[sym], from, to)
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func buyHold(cs []feed.Candle, from, to int64) float64 {
	var first, last float64
	for _, c := range cs {
		if c.OpenTime < from || c.OpenTime > to {
			continue
		}
		if first == 0 {
			first = c.Close
		}
		last = c.Close
	}
	if first <= 0 || last <= 0 {
		return 0
	}
	return (last/first - 1) * 100
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		j := i
		for j > 0 && s[j] < s[j-1] {
			s[j], s[j-1] = s[j-1], s[j]
			j--
		}
	}
}

// Summarize is used by walk-forward to score a fresh broker without a Session curve helper.
func Summarize(initial float64, pts []point, trades []paper.Trade, interval string) (final, netPct, maxDD, sharpe float64, tradesN int, winRate float64) {
	final = initial
	if len(pts) > 0 {
		final = pts[len(pts)-1].Equity
	}
	netPct = 0
	if initial > 0 {
		netPct = (final - initial) / initial * 100
	}
	maxDD, sharpe, _ = drawdownAndSharpe(initial, pts, interval)
	wins := 0
	for _, tr := range trades {
		if tr.NetPnL > 0 {
			wins++
		}
	}
	tradesN = len(trades)
	if tradesN > 0 {
		winRate = float64(wins) / float64(tradesN) * 100
	}
	return
}

func fillWorst(rep *Report, trades []paper.Trade, initial float64) {
	var worst *paper.Trade
	for i := range trades {
		if worst == nil || trades[i].NetPnL < worst.NetPnL {
			worst = &trades[i]
		}
	}
	if worst == nil {
		return
	}
	rep.WorstTradePnL = worst.NetPnL
	if initial > 0 {
		rep.WorstTradePct = worst.NetPnL / initial * 100
	}
	rep.WorstTradeSymbol = worst.Symbol
	rep.WorstTradeReason = worst.Reason
}
