package grokdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
)

const barMS = 5 * 60 * 1000

// Desk is the paper desk with an external decision-maker.
type Desk struct {
	C     *Config
	S     *State
	M     *Market
	Store *paper.Store
	B     *paper.Broker
	Ind   IndParams

	prem      map[string]Premium
	premAt    time.Time
	tick      map[string]Ticker
	oiCache   map[string]oiEntry
	logger    *log.Logger
	tradesLog int
	lastSHA   string
	nextCycle time.Time

	btcTrendC btcTrendCache

	// Live is set only by cmd/grokdesk-live (real-money test runner); nil in every paper desk.
	Live *Live

	// Tradable, when set, limits the scanner to symbols the order exchange lists as TRADING
	// (the testnet lists fewer coins than production). The top-N is filled from the next
	// tradable coins. An error leaves the ranking unfiltered for that scan.
	Tradable func(ctx context.Context) (map[string]bool, error)

	mirrorAt time.Time
	mbtc     mirrorBTCCache
	// test hooks (nil in production)
	btcBarsFn    func(ctx context.Context, limit int) ([]qbar, string, error)
	mirrorExecFn func(ctx context.Context, p PendingEntry)
	roll         *rollState

	scans scanRing
}

// Open loads config-independent runtime pieces: ledger, state, market client.
func Open(c *Config, lg *log.Logger) (*Desk, error) {
	if err := os.MkdirAll(c.path("requests"), 0o755); err != nil {
		return nil, err
	}
	for _, p := range []string{"decisions", "results", "state", "logs"} {
		if err := os.MkdirAll(c.path(p), 0o755); err != nil {
			return nil, err
		}
	}
	st, err := loadState(c)
	if err != nil {
		return nil, err
	}
	store, err := paper.OpenStore(c.DBPath)
	if err != nil {
		return nil, err
	}
	b, _, ok, err := store.Load()
	if err != nil {
		return nil, err
	}
	if !ok {
		b = paper.NewBroker(c.InitialEquity, c.FeeBps, c.SlippageBps)
	}
	d := &Desk{C: c, S: st, M: &Market{Base: c.BaseURL}, Store: store, B: b, Ind: defaultInd(c),
		tick: map[string]Ticker{}, oiCache: map[string]oiEntry{}, logger: lg, tradesLog: len(b.Trades)}
	d.applyRealism()
	if st.PeakEquity <= 0 {
		eq, _ := b.Equity(b.Marks)
		st.PeakEquity = eq
	}
	return d, nil
}

func (d *Desk) logf(f string, a ...any) { d.logger.Printf(f, a...) }

func (d *Desk) persist() {
	if err := d.Store.Save(d.B, paper.SessionState{}); err != nil {
		d.logf("ERROR save ledger: %v", err)
	}
	if err := d.S.save(d.C); err != nil {
		d.logf("ERROR save state: %v", err)
	}
}

// Run loops until ctx ends: a cycle every cycle_minutes, decision polling in between.
func (d *Desk) Run(ctx context.Context) error {
	defer d.Store.Close()
	d.nextCycle = time.Now()
	for ctx.Err() == nil {
		d.liveTick(ctx, false)
		if d.Live != nil && d.Live.stopped != "" {
			d.persist()
			return nil
		}
		if d.C.Mirror.Enabled {
			every := time.Duration(d.C.Mirror.EverySecs) * time.Second
			if every <= 0 {
				every = 15 * time.Second
			}
			if time.Since(d.mirrorAt) >= every {
				d.mirrorAt = time.Now()
				d.mirrorSync(ctx, time.Now().UTC())
			}
		}
		// Roll legs first: they need the 1m close within seconds; the 5m cycle's own legs allow 150 s.
		if d.rollDue(time.Now()) && !(d.Live != nil && d.Live.stopped != "") {
			d.rollStep(ctx, time.Now().UTC())
			d.persist()
		}
		if !time.Now().Before(d.nextCycle) {
			if err := d.Cycle(ctx); err != nil {
				d.logf("cycle error: %v", err)
				d.S.LastCycleErr = err.Error()
				d.persist()
			}
			step := time.Duration(d.C.CycleMinutes) * time.Minute
			d.nextCycle = time.Now().UTC().Truncate(step).Add(step).Add(time.Duration(d.C.CycleDelaySec) * time.Second)
		}
		d.pollDecisions(ctx)
		d.processPending(ctx)
		// Sleep at most 5 s, but wake exactly at the next cycle (bar close + cycle_delay_sec) so rule
		// entries go in seconds after the close.
		wait := 5 * time.Second
		if until := time.Until(d.nextCycle); until > 0 && until < wait {
			wait = until
		}
		if rw := d.rollWake(time.Now()); rw > 0 && rw < wait {
			wait = rw
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	return nil
}

func (d *Desk) refreshPremium(ctx context.Context) error {
	p, err := d.M.PremiumAll(ctx)
	if err != nil {
		return err
	}
	d.prem, d.premAt = p, time.Now()
	marks := map[string]float64{}
	for s := range d.B.Positions {
		if v, ok := p[s]; ok {
			marks[s] = v.Mark
		}
	}
	d.B.Mark(marks)
	return nil
}

type symData struct {
	closed []feed.Candle
	tf5    *TF
	tf15   *TF
	oi     *OIInfo
	err    string
}

func (d *Desk) loadSymbol(ctx context.Context, sym string) *symData {
	sd := &symData{}
	cs, err := d.M.Klines(ctx, sym, "5m", 300)
	if err != nil {
		sd.err = err.Error()
		return sd
	}
	closed, _ := feed.SplitForming(cs, time.Now().UTC())
	if len(closed) < 60 {
		sd.err = fmt.Sprintf("only %d closed 5m bars (new listing?)", len(closed))
		sd.closed = closed
		return sd
	}
	sd.closed = closed
	vr := d.S.Settings.MinVolRatioPct
	sd.tf5 = computeTF("5m", closed, d.Ind, vr, 12)
	sd.tf15 = computeTF("15m", aggregate(closed, 15*60*1000, 3), d.Ind, vr, 6)
	pc := 0.0
	if n := len(closed); n > 12 && closed[n-13].Close > 0 {
		pc = (closed[n-1].Close/closed[n-13].Close - 1) * 100
	}
	if e, ok := d.oiCache[sym]; ok && time.Since(e.at) < 15*time.Minute {
		sd.oi = e.info
	} else if vals, ts, err := d.M.OIHist(ctx, sym); err == nil {
		sd.oi = oiFromHist(vals, ts, pc)
		d.oiCache[sym] = oiEntry{time.Now(), sd.oi}
	}
	return sd
}

// Cycle runs one full desk step: data, position management, risk checks, request file.
func (d *Desk) Cycle(ctx context.Context) error {
	now := time.Now().UTC()
	if killSet(d.C.KillFile) {
		d.B.Killed = true
	}
	d.liveTick(ctx, true)
	if d.Live != nil && d.Live.stopped != "" {
		return nil
	}
	if err := d.M.RefreshUniverse(ctx); err != nil {
		d.logf("universe: %v", err)
	}
	if err := d.refreshPremium(ctx); err != nil {
		return fmt.Errorf("premium index: %w", err)
	}
	d.markoutNonBinance(ctx, now)
	// At each new 15m close the scanner ranking is refreshed first (one ticker call in plain mode), so the
	// rules see the coins that are hot right now. Backtest: a ranking 1h stale cut the edge to a fraction
	// (research/overhaul/../r3 lag.log); a fresh one at the close matches the research universe.
	if d.C.Rules.Enabled && d.C.Scanner.Enabled && d.C.Rules.ScanAtClose {
		bc := now.UnixMilli() - now.UnixMilli()%m15
		if bc > d.S.Rules.LastBarClose && now.UnixMilli()-bc <= 330*1000 {
			if err := d.scan(ctx); err != nil {
				d.S.Scanner.LastError = err.Error()
				d.logf("scanner error (rules use the previous ranking): %v", err)
			}
		}
	}
	d.runRules(ctx, now, true)
	if d.scannerDue() && d.C.Scanner.Enabled {
		if err := d.scan(ctx); err != nil {
			d.S.Scanner.LastError = err.Error()
			d.logf("scanner error: %v", err)
		}
	}
	syms, src := d.requestSymbols(now)
	data := map[string]*symData{}
	for _, s := range syms {
		data[s] = d.loadSymbol(ctx, s)
		time.Sleep(100 * time.Millisecond)
	}
	for _, s := range d.positionSymbols() {
		if _, ok := data[s]; !ok {
			data[s] = d.loadSymbol(ctx, s)
		}
	}
	d.applyFunding(now)
	for _, s := range d.positionSymbols() {
		sd := data[s]
		if sd == nil || sd.err != "" {
			d.logf("WARN %s: no data for position management (%v)", s, errOf(sd))
			continue
		}
		d.managePosition(s, sd.closed, now)
	}
	d.riskChecks(now)
	req := d.buildRequest(now, syms, src, data)
	if err := d.writeRequest(req); err != nil {
		return err
	}
	d.S.LastCycleMS = now.UnixMilli()
	d.S.LastCycleErr = ""
	d.S.Cycles++
	d.flushTrades()
	d.persist()
	eq, un := d.B.Equity(d.B.Marks)
	d.logf("cycle %d request=%s symbols=%d equity=%.2f unrealized=%.2f positions=%d", d.S.Cycles, req.RequestID, len(syms), eq, un, len(d.B.Positions))
	return nil
}

func errOf(sd *symData) string {
	if sd == nil {
		return "not loaded"
	}
	return sd.err
}

func (d *Desk) positionSymbols() []string {
	var out []string
	for s := range d.B.Positions {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (d *Desk) applyFunding(now time.Time) {
	for _, s := range d.positionSymbols() {
		p, ok := d.prem[s]
		if !ok {
			continue
		}
		rec := d.S.NextFunding[s]
		if rec == 0 {
			d.S.NextFunding[s] = p.NextFunding
			continue
		}
		if p.NextFunding > rec && rec <= now.UnixMilli() {
			d.B.ApplyFunding(s, p.Mark, p.FundingRate, rec)
			d.logf("funding %s rate=%.6f at %s", s, p.FundingRate, time.UnixMilli(rec).UTC().Format(time.RFC3339))
			d.S.NextFunding[s] = p.NextFunding
		}
	}
}

func favPct(side string, entry, px float64) float64 {
	if entry <= 0 {
		return 0
	}
	if side == "short" {
		return (entry - px) / entry * 100
	}
	return (px - entry) / entry * 100
}

func (d *Desk) closePos(sym string, px float64, ts int64, reason string) {
	tr, err := d.B.Close(sym, px, ts, reason)
	if err != nil {
		d.logf("ERROR close %s: %v", sym, err)
		return
	}
	d.liveExit(context.Background(), sym, reason)
	delete(d.S.Meta, sym)
	delete(d.S.NextFunding, sym)
	d.logf("CLOSED %s %s reason=%s entry=%.6g exit=%.6g net=%.2f", sym, tr.Side, reason, tr.Entry, tr.Exit, tr.NetPnL)
}

func (d *Desk) meta(sym string, pos *paper.Position) *PosMeta {
	m := d.S.Meta[sym]
	if m == nil {
		m = &PosMeta{PeakPrice: pos.Entry, OpenedAt: pos.OpenTime, LastBar: pos.OpenTime - pos.OpenTime%barMS}
		d.S.Meta[sym] = m
	}
	return m
}

// managePosition walks closed bars since the last check in order. For each bar the stop/target/
// liquidation test runs first with the stop as of the previous bar, then the favourable extreme,
// guaranteed-profit lock and trailing stop are updated for the next bar. The bar containing the
// entry is skipped (its high/low may predate the fill); the live mark covers it.
func (d *Desk) managePosition(sym string, closed []feed.Candle, now time.Time) {
	pos := d.B.Positions[sym]
	if pos == nil {
		return
	}
	m := d.meta(sym, pos)
	s := d.S.Settings
	for _, c := range closed {
		pos = d.B.Positions[sym]
		if pos == nil {
			return
		}
		if c.OpenTime <= m.LastBar {
			continue
		}
		if tr, _ := d.B.Intrabar(sym, c.Open, c.High, c.Low, c.CloseTime); tr != nil {
			if tr.Reason == "stop_loss" && m.Trailed {
				tr.Reason = "trailing_stop"
				d.B.Trades[len(d.B.Trades)-1].Reason = tr.Reason
			}
			d.logf("CLOSED %s intrabar reason=%s net=%.2f", sym, tr.Reason, tr.NetPnL)
			d.liveExit(context.Background(), sym, tr.Reason)
			delete(d.S.Meta, sym)
			delete(d.S.NextFunding, sym)
			return
		}
		ext := c.High
		if pos.Side == "short" {
			ext = c.Low
		}
		if (pos.Side == "long" && ext > m.PeakPrice) || (pos.Side == "short" && ext < m.PeakPrice) {
			m.PeakPrice = ext
		}
		d.updatePeakROE(m, pos)
		if s.GuaranteedProfit && d.gpTriggered(m, pos, c.Close) {
			d.closePos(sym, c.Close, c.CloseTime, "guaranteed_profit")
			return
		}
		d.ratchetTrail(m, pos)
		m.LastBar = c.OpenTime
	}
	pos = d.B.Positions[sym]
	if pos == nil {
		return
	}
	px := d.prem[sym].Mark
	if px <= 0 {
		return
	}
	nowMS := now.UnixMilli()
	// Live mark checks (covers the entry bar and the gap to the forming bar).
	// A mark has no open/high/low path. rules.min_leverage desks (paper hf20x) treat a
	// print at or through liquidation as a gap and liquidate, because a wide stop can
	// sit beyond liquidation. Off by default: other desks still stop first. Closed bars
	// use paper.stopExitThrough, which fills the stop when it is closer to the open.
	liqBeyondStop := d.C.Rules.MinLeverage > 0 && pos.Liq > 0 &&
		((pos.Side == "long" && px <= pos.Liq) || (pos.Side == "short" && px >= pos.Liq))
	switch {
	case liqBeyondStop:
		d.closePos(sym, pos.Liq, nowMS, "liquidation")
		return
	case pos.Stop > 0 && ((pos.Side == "long" && px <= pos.Stop) || (pos.Side == "short" && px >= pos.Stop)):
		spx := px
		if d.B.Real != nil {
			spx = pos.Stop // the exchange stop triggers at the stop; the measured stop slippage is added by the broker
		}
		d.closePos(sym, spx, nowMS, stopReason(m))
		return
	case paper.TakeHit(pos.Side, pos.Take, px, d.B.TakeThrough):
		tpx := px
		if d.B.TakeThrough > 0 {
			tpx = pos.Take // limit target on the exchange: the fill is the target, not the mark
		}
		d.closePos(sym, tpx, nowMS, "take_profit")
		return
	case pos.Liq > 0 && ((pos.Side == "long" && px <= pos.Liq) || (pos.Side == "short" && px >= pos.Liq)):
		d.closePos(sym, px, nowMS, "liquidation")
		return
	}
	if (pos.Side == "long" && px > m.PeakPrice) || (pos.Side == "short" && px < m.PeakPrice) {
		m.PeakPrice = px
	}
	d.updatePeakROE(m, pos)
	if s.GuaranteedProfit && d.gpTriggered(m, pos, px) {
		d.closePos(sym, px, nowMS, "guaranteed_profit")
		return
	}
	roe := favPct(pos.Side, pos.Entry, px) * float64(pos.Leverage)
	if m.PeakROE >= s.MinProfitForDD && m.PeakROE > 0 && (m.PeakROE-roe)/m.PeakROE*100 >= s.DrawdownCloseThr {
		d.closePos(sym, px, nowMS, "profit_drawdown")
		return
	}
	if m.HoldUntil > 0 && nowMS >= m.HoldUntil {
		d.closePos(sym, px, nowMS, "rule_max_hold")
		return
	}
	if s.MaxHold && float64(nowMS-pos.OpenTime)/60000 >= s.MaxHoldMins {
		d.closePos(sym, px, nowMS, "max_hold")
		return
	}
	d.ratchetTrail(m, pos)
}

func (d *Desk) updatePeakROE(m *PosMeta, pos *paper.Position) {
	if r := favPct(pos.Side, pos.Entry, m.PeakPrice) * float64(pos.Leverage); r > m.PeakROE {
		m.PeakROE = r
	}
}

func (d *Desk) gpTriggered(m *PosMeta, pos *paper.Position, px float64) bool {
	s := d.S.Settings
	k := 1.0
	if s.GPUnit == "roe" {
		k = float64(pos.Leverage)
	}
	peak := favPct(pos.Side, pos.Entry, m.PeakPrice) * k
	cur := favPct(pos.Side, pos.Entry, px) * k
	return peak >= s.GPActivate && cur <= s.GPMin
}

// stopReason labels a stop exit: "trailing_stop" once the trail has moved the stop, else "stop_loss".
func stopReason(m *PosMeta) string {
	if m.Trailed {
		return "trailing_stop"
	}
	return "stop_loss"
}

func (d *Desk) ratchetTrail(m *PosMeta, pos *paper.Position) {
	if m.TrailDistance <= 0 || favPct(pos.Side, pos.Entry, m.PeakPrice) < m.TrailActivate {
		return
	}
	if pos.Side == "long" {
		if ns := m.PeakPrice * (1 - m.TrailDistance/100); ns > pos.Stop {
			pos.Stop = ns
			m.Trailed = true
		}
	} else if ns := m.PeakPrice * (1 + m.TrailDistance/100); pos.Stop == 0 || ns < pos.Stop {
		pos.Stop = ns
		m.Trailed = true
	}
}

func (d *Desk) flattenAll(now time.Time, reason string) {
	for _, s := range d.positionSymbols() {
		px := d.prem[s].Mark
		if px <= 0 {
			px = d.B.Positions[s].Mark
		}
		d.closePos(s, px, now.UnixMilli(), reason)
	}
}

func (d *Desk) riskChecks(now time.Time) {
	b, s, k := d.B, d.S.Settings, d.C.Caps
	b.RollDay(now.UnixMilli(), 0)
	eq, _ := b.Equity(b.Marks)
	if eq > d.S.PeakEquity {
		d.S.PeakEquity = eq
	}
	nowMS := now.UnixMilli()
	if !b.Killed {
		dd := 0.0
		if d.S.PeakEquity > 0 {
			dd = (d.S.PeakEquity - eq) / d.S.PeakEquity * 100
		}
		switch {
		case dd >= k.MaxDrawdownPct:
			d.kill(now, fmt.Sprintf("drawdown %.1f%% >= %.0f%%", dd, k.MaxDrawdownPct))
		case s.EmergencyOn && s.EmergencyMinBal > 0 && eq < s.EmergencyMinBal:
			d.kill(now, fmt.Sprintf("equity %.2f < emergency minimum %.2f", eq, s.EmergencyMinBal))
		}
	}
	if !b.Killed && b.DayStart > 0 && d.S.HaltUntil < nowMS {
		if pct := (eq - b.DayStart) / b.DayStart * 100; pct <= -k.DailyLossPct {
			d.S.HaltUntil = nowMS + int64(s.StopTradingMins)*60000
			d.S.HaltReason = fmt.Sprintf("daily loss %.1f%% <= -%.0f%%", pct, k.DailyLossPct)
			d.logf("HALT entries until %s: %s", time.UnixMilli(d.S.HaltUntil).UTC().Format(time.RFC3339), d.S.HaltReason)
			if d.C.Strategy.Config.RiskControl.ClosePositionsOnDailyLoss {
				d.flattenAll(now, "daily_loss")
			}
		}
	}
	b.Halted = nowMS < d.S.HaltUntil
	if !b.Halted {
		d.S.HaltReason = ""
	}
}

func (d *Desk) kill(now time.Time, why string) {
	d.logf("KILL SWITCH: %s", why)
	d.flattenAll(now, "kill_switch")
	d.B.Killed = true
	d.S.HaltReason = "killed: " + why
	_ = os.WriteFile(d.C.KillFile, []byte(why+"\n"), 0o644)
}

func killSet(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func (d *Desk) flushTrades() {
	if len(d.B.Trades) <= d.tradesLog {
		return
	}
	f, err := os.OpenFile(d.C.path("logs", "trades.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		defer f.Close()
		for _, t := range d.B.Trades[d.tradesLog:] {
			b, _ := json.Marshal(t)
			f.Write(append(b, '\n'))
		}
	}
	d.tradesLog = len(d.B.Trades)
}

func upper(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func round(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}
