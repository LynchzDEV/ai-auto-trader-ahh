// Command ahhsearch is a local parameter-search harness for the paper desks.
// It reads a JSON array of configs on stdin, replays each over nine
// consecutive 40-day windows plus the full span with fixed parameters, and
// prints JSON results. Paper only; no network except public candle history.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
	"auto-trader-ahh/sim"
)

type Cfg struct {
	ID       string  `json:"id"`
	Interval string  `json:"interval"`
	EMAFast  int     `json:"ema_fast"`
	EMASlow  int     `json:"ema_slow"`
	ADXMin   float64 `json:"adx_min"`
	Stop     float64 `json:"atr_stop_mult"`
	Take     float64 `json:"atr_take_mult"`
	RSILong  float64 `json:"rsi_long"`
	RSIShort float64 `json:"rsi_short"`
	Lev      int     `json:"leverage"`
	Size     float64 `json:"size_pct"`
	MaxPos   int     `json:"max_pos"`
	Daily    float64 `json:"daily_loss_pct"`
}

type Win struct {
	Net    float64 `json:"net"`
	DD     float64 `json:"dd"`
	Trades int     `json:"trades"`
	Liq    int     `json:"liq"`
}

type Result struct {
	Cfg      Cfg     `json:"cfg"`
	Windows  []Win   `json:"windows"`
	FullNet  float64 `json:"full_net"`
	FullDD   float64 `json:"full_dd"`
	FullTr   int     `json:"full_trades"`
	Sharpe   float64 `json:"full_sharpe"`
	Liq      int     `json:"full_liq"`
	WorstPct float64 `json:"worst_trade_pct"`
	Err      string  `json:"err,omitempty"`
}

func main() {
	symbolsFlag := flag.String("symbols", "BTCUSDT,ETHUSDT", "comma-separated symbols")
	startFlag := flag.String("start", "2025-12-01", "UTC start date")
	feeBps := flag.Float64("fee", 4, "taker fee bps")
	slipBps := flag.Float64("slip", 5, "slippage bps")
	workers := flag.Int("workers", 6, "parallel workers")
	cacheDir := flag.String("cache", "data/cache", "candle cache dir")
	nWin := flag.Int("windows", 9, "number of windows")
	winDays := flag.Int("window-days", 40, "window length in days")
	flag.Parse()

	var cfgs []Cfg
	body, _ := io.ReadAll(os.Stdin)
	if err := json.Unmarshal(body, &cfgs); err != nil {
		fmt.Fprintln(os.Stderr, "bad stdin:", err)
		os.Exit(2)
	}
	start, err := time.Parse("2006-01-02", *startFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	start = start.UTC()
	end := start.Add(time.Duration(*nWin**winDays) * 24 * time.Hour)
	syms := strings.Split(*symbolsFlag, ",")
	ctx := context.Background()

	byInterval := map[string]bool{}
	for _, c := range cfgs {
		byInterval[c.Interval] = true
	}
	type data struct {
		candles map[string][]feed.Candle
		funding map[string][]feed.Funding
		used    []string
	}
	loaded := map[string]*data{}
	for iv := range byInterval {
		d := &data{candles: map[string][]feed.Candle{}, funding: map[string][]feed.Funding{}}
		for _, sym := range syms {
			h, err := feed.LoadHistory(ctx, feed.HistoryRequest{
				Symbol: sym, Interval: iv, Start: start.Add(-30 * 24 * time.Hour), End: end,
				CacheDir: *cacheDir,
			})
			if err != nil || len(h.Candles) == 0 {
				fmt.Fprintf(os.Stderr, "skip %s %s: %v\n", sym, iv, err)
				continue
			}
			d.candles[sym] = h.Candles
			d.funding[sym] = h.Funding
			d.used = append(d.used, sym)
		}
		loaded[iv] = d
		fmt.Fprintf(os.Stderr, "loaded %s: %v\n", iv, d.used)
	}

	var cacheMu sync.Mutex
	prepCache := map[string]map[string]rules.Series{}
	prepared := func(c Cfg) map[string]rules.Series {
		key := fmt.Sprintf("%s|%d|%d", c.Interval, c.EMAFast, c.EMASlow)
		cacheMu.Lock()
		if v, ok := prepCache[key]; ok {
			cacheMu.Unlock()
			return v
		}
		cacheMu.Unlock()
		d := loaded[c.Interval]
		p := rules.Params{EMAFast: c.EMAFast, EMASlow: c.EMASlow}.Normalize()
		out := map[string]rules.Series{}
		for _, sym := range d.used {
			out[sym] = rules.Prepare(d.candles[sym], p)
		}
		cacheMu.Lock()
		prepCache[key] = out
		cacheMu.Unlock()
		return out
	}

	results := make([]Result, len(cfgs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, *workers)
	for i := range cfgs {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			c := cfgs[i]
			res := Result{Cfg: c}
			d := loaded[c.Interval]
			if len(d.used) == 0 {
				res.Err = "no data"
				results[i] = res
				return
			}
			params := rules.Params{
				EMAFast: c.EMAFast, EMASlow: c.EMASlow, ADXMin: c.ADXMin,
				ATRStopMult: c.Stop, ATRTakeMult: c.Take,
				RSILong: c.RSILong, RSIShort: c.RSIShort,
				Leverage: c.Lev, PositionPct: c.Size,
			}.Normalize()
			base := prepared(c)
			series := map[string]rules.Series{}
			for sym, s := range base {
				s.Params = params
				series[sym] = s
			}
			limits := paper.Limits{
				MaxPositionPct: c.Size, MaxOpenPositions: c.MaxPos, DailyLossPct: c.Daily,
				MaxLeverage: c.Lev, MinRiskReward: 1.5, MinNotional: 10,
			}.Normalized()
			run := func(from, to int64) (sim.Report, error) {
				sess := &sim.Session{Broker: paper.NewBroker(1000, *feeBps, *slipBps), Params: params, Limits: limits}
				if err := sess.Run(ctx, sim.RunInput{Series: series, Funding: d.funding, FromMS: from, ToMS: to, Flatten: true}); err != nil {
					return sim.Report{}, err
				}
				return sess.Report("x", c.Interval, "rules", from, to, d.candles), nil
			}
			step := int64(*winDays) * 24 * 3600 * 1000
			for w := 0; w < *nWin; w++ {
				from := start.UnixMilli() + int64(w)*step
				to := from + step - 1
				r, err := run(from, to)
				if err != nil {
					res.Err = err.Error()
					break
				}
				res.Windows = append(res.Windows, Win{Net: r.NetPnLPct, DD: r.MaxDrawdownPct, Trades: r.TradeCount, Liq: r.Liquidations})
			}
			if res.Err == "" {
				r, err := run(start.UnixMilli(), end.UnixMilli()-1)
				if err != nil {
					res.Err = err.Error()
				} else {
					res.FullNet, res.FullDD, res.FullTr = r.NetPnLPct, r.MaxDrawdownPct, r.TradeCount
					res.Sharpe, res.Liq, res.WorstPct = r.Sharpe, r.Liquidations, r.WorstTradePct
				}
			}
			results[i] = res
		}(i)
	}
	wg.Wait()
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(results)
}
