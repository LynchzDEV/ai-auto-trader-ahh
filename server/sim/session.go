// Package sim replays candles through the rules engine, the optional LLM gate,
// and the paper broker. Paper mode and backtests call the same Session.
package sim

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"auto-trader-ahh/decision"
	"auto-trader-ahh/feed"
	"auto-trader-ahh/gate"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

// Session is the shared decision loop.
type Session struct {
	Broker      *paper.Broker
	Params      rules.Params
	Limits      paper.Limits
	Gate        *gate.Gate
	Regimes     map[string]string
	Pending     map[string]paper.Pending
	KillFile    string
	LastBars    map[string]int64
	Skips       map[string]int
	DecisionLog io.Writer // optional; paper mode logs one line per decided bar
	points      []point
}

type point struct {
	TS     int64
	Equity float64
}

type barEvent struct {
	sym string
	i   int
	c   feed.Candle
}

// RunInput is one replay window. Series may start before FromMS so indicators are warm.
type RunInput struct {
	Series  map[string]rules.Series
	Funding map[string][]feed.Funding
	FromMS  int64
	ToMS    int64
	Flatten bool
}

// Run replays every closed bar with open time in [FromMS, ToMS].
func (s *Session) Run(ctx context.Context, in RunInput) error {
	if s.Broker == nil {
		return fmt.Errorf("broker is nil")
	}
	if s.Regimes == nil {
		s.Regimes = map[string]string{}
	}
	if s.Pending == nil {
		s.Pending = map[string]paper.Pending{}
	}
	if s.Skips == nil {
		s.Skips = map[string]int{}
	}
	if s.LastBars == nil {
		s.LastBars = map[string]int64{}
	}
	s.Params = s.Params.Normalize()
	s.Limits = s.Limits.Normalized()

	symbols := make([]string, 0, len(in.Series))
	for sym := range in.Series {
		symbols = append(symbols, sym)
	}
	sort.Strings(symbols)

	var events []barEvent
	for _, sym := range symbols {
		ser := in.Series[sym]
		for i, c := range ser.Candles {
			if c.OpenTime < in.FromMS || c.OpenTime > in.ToMS {
				continue
			}
			if last, ok := s.LastBars[sym]; ok && c.OpenTime <= last {
				continue
			}
			events = append(events, barEvent{sym: sym, i: i, c: c})
		}
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].c.OpenTime == events[j].c.OpenTime {
			return events[i].sym < events[j].sym
		}
		return events[i].c.OpenTime < events[j].c.OpenTime
	})

	cursors := make(map[string]int, len(symbols))
	var group []barEvent
	flush := func() {
		if len(group) == 0 {
			return
		}
		s.processGroup(group, in, cursors)
		group = group[:0]
	}
	var ts int64 = -1
	for _, e := range events {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ts >= 0 && e.c.OpenTime != ts {
			flush()
		}
		ts = e.c.OpenTime
		group = append(group, e)
	}
	flush()

	if in.Flatten {
		s.Broker.Flatten(s.Broker.Marks, in.ToMS, "end_of_test")
		eq, _ := s.Broker.Equity(s.Broker.Marks)
		s.points = append(s.points, point{TS: in.ToMS, Equity: eq})
	}
	return nil
}

func (s *Session) processGroup(group []barEvent, in RunInput, cursors map[string]int) {
	if s.killFileSet() {
		s.Broker.Killed = true
	}
	if s.Broker.Killed {
		s.dropPendingOpens()
		for _, e := range group {
			if _, ok := s.Broker.Positions[e.sym]; ok {
				_, _ = s.Broker.Close(e.sym, e.c.Open, e.c.OpenTime, "kill_switch")
			}
		}
	}

	for _, e := range group {
		s.fillPending(e)
	}
	for _, e := range group {
		if _, err := s.Broker.Intrabar(e.sym, e.c.Open, e.c.High, e.c.Low, e.c.OpenTime); err != nil {
			s.skip("intrabar")
		}
	}
	marks := map[string]float64{}
	for _, e := range group {
		marks[e.sym] = e.c.Close
		s.applyFunding(e, in, cursors)
	}
	s.Broker.Mark(marks)
	s.Broker.RollDay(group[0].c.OpenTime, s.Limits.DailyLossPct)

	for _, e := range group {
		s.decide(e, in.Series[e.sym])
		s.LastBars[e.sym] = e.c.OpenTime
	}
	eq, _ := s.Broker.Equity(s.Broker.Marks)
	s.points = append(s.points, point{TS: group[0].c.OpenTime, Equity: eq})
}

func (s *Session) fillPending(e barEvent) {
	p, ok := s.Pending[e.sym]
	if !ok || e.c.OpenTime < p.ExecuteAt {
		return
	}
	delete(s.Pending, e.sym)
	switch p.Kind {
	case "close":
		if _, exists := s.Broker.Positions[e.sym]; !exists {
			return
		}
		if _, err := s.Broker.Close(e.sym, e.c.Open, e.c.OpenTime, p.Reason); err != nil {
			s.skip("close_fill")
		}
	case "open":
		if s.Broker.Killed || s.Broker.Halted {
			s.skip("open_blocked")
			return
		}
		notional := p.Notional
		eq, _ := s.Broker.Equity(s.Broker.Marks)
		maxN := eq * s.Limits.MaxPositionPct / 100
		if maxN > 0 && notional > maxN-0.01 {
			notional = maxN - 0.01
		}
		pendingOpens := s.countPendingOpens()
		if err := s.Limits.CheckOpen(s.Broker, e.sym, p.Side, notional, e.c.Open, p.Stop, p.Take, p.Leverage, pendingOpens); err != nil {
			s.skip(err.Error())
			return
		}
		if _, err := s.Broker.Open(e.sym, p.Side, notional, e.c.Open, p.Leverage, p.Stop, p.Take, e.c.OpenTime); err != nil {
			s.skip("open_fill")
		}
	}
}

func (s *Session) decide(e barEvent, ser rules.Series) {
	snap := ser.At(e.i)
	prev := s.Regimes[e.sym]
	if snap.Ready {
		s.Regimes[e.sym] = snap.Regime
	}
	posSide := ""
	if pos := s.Broker.Positions[e.sym]; pos != nil {
		posSide = pos.Side
	}
	eq, _ := s.Broker.Equity(s.Broker.Marks)
	var dec decision.Decision
	if s.Gate == nil || s.Gate.Mode == "" || s.Gate.Mode == gate.ModeRules {
		dec = rules.Eval(e.sym, posSide, eq, snap, s.Params)
	} else {
		got, _, err := s.Gate.Decide(context.Background(), gate.Input{
			Symbol:       e.sym,
			BarOpen:      e.c.OpenTime,
			Equity:       eq,
			PositionSide: posSide,
			Snap:         snap,
			PrevRegime:   prev,
			Params:       s.Params,
			Limits:       s.Limits,
		})
		if err != nil {
			s.skip("gate")
			dec = rules.Eval(e.sym, posSide, eq, snap, s.Params)
		} else {
			dec = got
		}
	}
	if s.DecisionLog != nil {
		pos := posSide
		if pos == "" {
			pos = "flat"
		}
		fmt.Fprintf(s.DecisionLog, "decision %s bar=%s ready=%t regime=%s signal=%s adx=%.2f rsi=%.2f ema=%.6g/%.6g atr=%.6g px=%.6g pos=%s -> %s (%s)\n",
			e.sym,
			time.UnixMilli(e.c.OpenTime).UTC().Format(time.RFC3339),
			snap.Ready, snap.Regime, snap.Signal,
			snap.ADX, snap.RSI, snap.EMAFast, snap.EMASlow, snap.ATR, snap.Price,
			pos, dec.Action, dec.Reasoning)
	}
	s.queue(e, ser, dec, eq)
}

func (s *Session) queue(e barEvent, ser rules.Series, dec decision.Decision, equity float64) {
	switch dec.Action {
	case decision.ActionCloseLong, decision.ActionCloseShort:
		if _, ok := s.Broker.Positions[e.sym]; !ok {
			return
		}
		s.Pending[e.sym] = paper.Pending{
			Symbol:    e.sym,
			Kind:      "close",
			ExecuteAt: nextOpen(ser, e.i),
			Reason:    "signal",
		}
	case decision.ActionOpenLong, decision.ActionOpenShort:
		if s.Broker.Killed || s.Broker.Halted {
			s.skip("entry_blocked")
			return
		}
		if _, ok := s.Broker.Positions[e.sym]; ok {
			return
		}
		side := "long"
		if dec.Action == decision.ActionOpenShort {
			side = "short"
		}
		notional := dec.PositionSizeUSD
		maxN := equity * s.Limits.MaxPositionPct / 100
		if maxN > 0 && notional > maxN-0.01 {
			notional = maxN - 0.01
		}
		lev := dec.Leverage
		if lev <= 0 {
			lev = s.Params.Leverage
		}
		if err := s.Limits.CheckOpen(s.Broker, e.sym, side, notional, e.c.Close, dec.StopLoss, dec.TakeProfit, lev, s.countPendingOpens()); err != nil {
			s.skip("risk")
			return
		}
		s.Pending[e.sym] = paper.Pending{
			Symbol:    e.sym,
			Kind:      "open",
			Side:      side,
			Notional:  notional,
			Leverage:  lev,
			Stop:      dec.StopLoss,
			Take:      dec.TakeProfit,
			ExecuteAt: nextOpen(ser, e.i),
			Reason:    "signal",
		}
	}
}

func (s *Session) applyFunding(e barEvent, in RunInput, cursors map[string]int) {
	fs := in.Funding[e.sym]
	if len(fs) == 0 {
		return
	}
	idx := cursors[e.sym]
	closeTS := e.c.CloseTime
	if closeTS <= e.c.OpenTime {
		closeTS = nextOpen(in.Series[e.sym], e.i) - 1
	}
	for idx < len(fs) && fs[idx].Time <= closeTS {
		s.Broker.ApplyFunding(e.sym, e.c.Close, fs[idx].Rate, fs[idx].Time)
		idx++
	}
	cursors[e.sym] = idx
}

func (s *Session) dropPendingOpens() {
	for sym, p := range s.Pending {
		if p.Kind == "open" {
			delete(s.Pending, sym)
		}
	}
}

func (s *Session) countPendingOpens() int {
	n := 0
	for _, p := range s.Pending {
		if p.Kind == "open" {
			n++
		}
	}
	return n
}

func (s *Session) killFileSet() bool {
	if s.KillFile == "" {
		return false
	}
	_, err := os.Stat(s.KillFile)
	return err == nil
}

func (s *Session) skip(reason string) {
	if s.Skips == nil {
		s.Skips = map[string]int{}
	}
	s.Skips[reason]++
}

func nextOpen(ser rules.Series, i int) int64 {
	cs := ser.Candles
	if i+1 < len(cs) {
		return cs[i+1].OpenTime
	}
	if i > 0 {
		return cs[i].OpenTime + (cs[i].OpenTime - cs[i-1].OpenTime)
	}
	return cs[i].OpenTime + 3_600_000
}

// Points returns the equity curve recorded by the last Run.
func (s *Session) Points() []point { return s.points }
