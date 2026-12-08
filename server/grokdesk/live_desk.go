package grokdesk

// Live execution layer for the real-money test runner (cmd/grokdesk-live).
//
// The desk keeps running exactly as in paper (signals, sizing, stops, holds, risk caps) against a
// "shadow" paper ledger. The Live layer mirrors that book on the exchange:
//   - an entry the paper engine accepts is sized down to min(live equity, capital cap) and sent as a
//     MARKET order, followed by exchange-side STOP_MARKET and TAKE_PROFIT_MARKET close-position orders;
//   - every paper exit (stop, take, hold, kill, daily halt) closes the real position with a
//     reduce-only MARKET order and cancels the leftover stop orders;
//   - exchange-side exits (a stop fired) are detected by reconciliation and close the paper position
//     at the real exit price.
// DRY_RUN (the default) never calls a mutating endpoint: it logs the orders it would place.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"time"
)

const (
	// Hard ceilings baked into code; the config can only tighten them.
	LiveHardCapitalCapUSDT = 160.0 // Dec 7 2026: Palm put his whole ~153.6 USDT real futures wallet in; config sets the exact cap
	LiveHardMaxLeverage    = 10
	liveHardKillFraction   = 0.70 // kill when runner equity <= 70% of capital (-30%)
	// testnet entries are skipped when the testnet mark is this far from the production signal price
	liveTestnetMaxDivergence = 0.02
)

// LiveConfig is desk.json "live". Omitted/zero fields take the safe defaults.
type LiveConfig struct {
	Enabled        bool    `json:"enabled"`
	CapitalCapUSDT float64 `json:"capital_cap_usdt"` // never above LiveHardCapitalCapUSDT
	KillEquityUSDT float64 `json:"kill_equity_usdt"` // flatten + stop at or below this runner equity
	MaxLeverage    int     `json:"max_leverage"`     // never above 10
	GoFile         string  `json:"go_file"`          // entries need this file (and DRY_RUN=0)
	TickSecs       int     `json:"tick_secs"`
	NotionalBuffer float64 `json:"min_notional_buffer"` // sized notional must be >= minNotional * buffer
	FreeMarginPct  float64 `json:"free_margin_pct"`     // unused share of the capital cap; cannot go below 15
	// TPMode is how the target is placed on the exchange: "market" (default) is a TAKE_PROFIT_MARKET algo order,
	// "limit" a resting reduce-only post-only LIMIT at the target (maker fee, no slip). Rollback: "market" + restart.
	TPMode string `json:"tp_mode"`
}

const (
	TPModeMarket = "market"
	TPModeLimit  = "limit"
	// liveTPThrough is how far past the target the paper take needs the price in limit mode (2 bps), so the
	// exchange limit normally fills before the paper engine closes and sends a market order.
	liveTPThrough = 0.0002
	// liveTPLimitWait is how long a working TP limit gets after the paper closed at the target (or a mirror close
	// is deferred) before the rest is closed with a reduce-only market order.
	liveTPLimitWait = 120 * time.Second
	// liveMirrorDeferBand: a mirror close is deferred while the mark is within this share of the target or past it.
	liveMirrorDeferBand = 0.003
)

func (l *LiveConfig) normalize() {
	if l.CapitalCapUSDT <= 0 || l.CapitalCapUSDT > LiveHardCapitalCapUSDT {
		l.CapitalCapUSDT = LiveHardCapitalCapUSDT
	}
	if l.MaxLeverage <= 0 || l.MaxLeverage > LiveHardMaxLeverage {
		l.MaxLeverage = LiveHardMaxLeverage
	}
	if l.KillEquityUSDT <= 0 {
		l.KillEquityUSDT = liveHardKillFraction * l.CapitalCapUSDT
	}
	if l.GoFile == "" {
		l.GoFile = "/home/desk/LIVE_GO"
	}
	if l.TickSecs <= 0 {
		l.TickSecs = 15
	}
	if l.NotionalBuffer < 1 {
		l.NotionalBuffer = 1.02
	}
	if l.FreeMarginPct < liveHardFreeMarginPct {
		l.FreeMarginPct = liveHardFreeMarginPct
	}
	if l.TPMode != TPModeLimit {
		l.TPMode = TPModeMarket // "" and anything unknown keep the old TAKE_PROFIT_MARKET behaviour
	}
}

// ValidateLive refuses configs whose exits the exchange orders cannot mirror.
func ValidateLive(c *Config) error {
	if !c.Rules.Enabled {
		return errors.New("live: rules must be enabled (live mode runs the mechanical rules only)")
	}
	for _, l := range c.Rules.Legs {
		if l.Kind == "trend" {
			return fmt.Errorf("live: leg %s is a trend leg; trailing stops cannot be mirrored on the exchange", l.Name)
		}
		if l.TrailDistR > 0 || l.TrailActR > 0 {
			return fmt.Errorf("live: leg %s uses a trailing stop; not supported live", l.Name)
		}
	}
	s := DefaultSettings(c)
	if len(c.SettingsDefaults) > 0 {
		if ns, _, err := s.Merge(c.SettingsDefaults, c.Caps); err == nil {
			s = ns
		}
	}
	if s.TrailingDefault || s.GuaranteedProfit {
		return errors.New("live: default trailing stop / guaranteed profit are not supported live")
	}
	return nil
}

// LivePos is one position this runner opened (persisted so a restart can still flatten it).
type LivePos struct {
	Side      string  `json:"side"` // long | short
	Qty       float64 `json:"qty"`
	Entry     float64 `json:"entry"`
	Lev       int     `json:"lev"`
	Stop      float64 `json:"stop"`
	Take      float64 `json:"take"`
	OpenedMS  int64   `json:"opened_ms"`
	EntryID   int64   `json:"entry_order_id"`
	SLAlgo    int64   `json:"sl_algo_id"`
	TPAlgo    int64   `json:"tp_algo_id"`
	TPOrder   int64   `json:"tp_order_id,omitempty"`   // resting reduce-only TP limit (tp_mode limit)
	TPPending int64   `json:"tp_pending_ms,omitempty"` // paper closed at take while the TP limit was still working (ms)
}

type liveState struct {
	Env               string              `json:"env,omitempty"` // testnet | live: state is never shared between them
	BaseMarginBalance float64             `json:"base_margin_balance"`
	Capital           float64             `json:"capital"`
	StartedMS         int64               `json:"started_ms"`
	Ours              map[string]*LivePos `json:"ours"`
}

// LiveStatus is state/live-status.json, rewritten every tick (read it from the box via ssh).
type LiveStatus struct {
	At            string              `json:"at"`
	Mode          string              `json:"mode"` // DRY_RUN | TESTNET | LIVE
	GoFile        bool                `json:"live_go_present"`
	Capital       float64             `json:"capital_usdt"`
	KillEquity    float64             `json:"kill_equity_usdt"`
	RunnerEquity  float64             `json:"runner_equity_usdt"`
	PaperEquity   float64             `json:"shadow_paper_equity_usdt"`
	Positions     map[string]*LivePos `json:"positions"`
	BanUntil      string              `json:"ban_until,omitempty"`
	Stopped       string              `json:"stopped,omitempty"`
	LastError     string              `json:"last_error,omitempty"`
	OrdersSent    int64               `json:"orders_sent"`
	WouldBeOrders int                 `json:"would_be_orders"`
	UsedMargin    float64             `json:"used_margin_usdt"`
	MarginBudget  float64             `json:"margin_budget_usdt"`
	FreeMargin    float64             `json:"free_margin_usdt"`
	FreeMarginPct float64             `json:"free_margin_pct"`
}

// Live is the executor attached to a Desk.
type Live struct {
	API    LiveAPI
	Cfg    LiveConfig
	DryRun bool
	Gate   LiveGate
	Sent   func() int64 // number of mutating requests sent so far (client counter)

	st          liveState
	dir         string
	ops         string
	lg          *log.Logger
	lastTick    time.Time
	runnerEq    float64
	lastErr     string
	stopped     string
	would       int
	foreignOK   map[string]bool
	FeeRate     float64              // taker fee as a fraction, for the margin-budget fee reserve
	mirrorDefer map[string]time.Time // first time a mirror close was deferred for a working TP limit
}

func (l *Live) tpLimit() bool { return l != nil && l.Cfg.TPMode == TPModeLimit }

// EnableLive attaches a live executor to d. dryRun true means no mutating request is ever made.
func (d *Desk) EnableLive(api LiveAPI, cfg LiveConfig, gate LiveGate, dryRun bool) error {
	cfg.normalize()
	if err := ValidateLive(d.C); err != nil {
		return err
	}
	fee := 0.0
	if d.C != nil {
		fee = d.C.FeeBps / 10000
	}
	if fee <= 0 {
		fee = liveDefaultFeeRate
	}
	l := &Live{API: api, Cfg: cfg, DryRun: dryRun, Gate: gate, lg: d.logger, dir: d.C.path("state"), ops: d.C.OpsDir, foreignOK: map[string]bool{}, FeeRate: fee}
	if b, err := os.ReadFile(l.statePath()); err == nil {
		_ = json.Unmarshal(b, &l.st)
	}
	if l.st.Ours == nil {
		l.st.Ours = map[string]*LivePos{}
	}
	if _, err := os.Stat(l.stoppedPath()); err == nil {
		return fmt.Errorf("live: %s exists (a previous run stopped itself); read it, fix the cause, delete it to continue", l.stoppedPath())
	}
	d.Live = l
	if l.tpLimit() {
		d.B.TakeThrough = liveTPThrough
	}
	return nil
}

func (l *Live) statePath() string   { return l.dir + "/live-state.json" }
func (l *Live) stoppedPath() string { return l.dir + "/LIVE_STOPPED" }
func (l *Live) statusPath() string  { return l.dir + "/live-status.json" }

func (l *Live) save() { _ = writeJSONAtomic(l.statePath(), &l.st) }

func (l *Live) logf(f string, a ...any) { l.lg.Printf("live: "+f, a...) }

func (l *Live) event(dir string, ev map[string]any) {
	ev["at"] = time.Now().UTC().Format(time.RFC3339)
	ev["mode"] = l.modeName()
	b, _ := json.Marshal(ev)
	f, err := os.OpenFile(dir, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		f.Write(append(b, '\n'))
		f.Close()
	}
}

func (l *Live) modeName() string {
	switch {
	case l.DryRun:
		return "DRY_RUN"
	case l.Gate.Testnet:
		return "TESTNET"
	}
	return "LIVE"
}

func (l *Live) envName() string {
	if l.Gate.Testnet {
		return "testnet"
	}
	return "live"
}

func (l *Live) ordersLog() string { return l.ops + "/logs/live-orders.jsonl" }

// Preflight runs once at start. In LIVE mode it reads the account (signed GETs only), refuses unsafe
// account modes and foreign positions, and records the equity baseline.
func (l *Live) Preflight(ctx context.Context, d *Desk) error {
	if l.DryRun {
		l.st.Capital = l.Cfg.CapitalCapUSDT
		l.logf("DRY_RUN: no key is used, no order will be sent; capital cap %.0f USDT, kill at %.2f", l.Cfg.CapitalCapUSDT, l.killEquity())
		return nil
	}
	if l.st.Env != "" && l.st.Env != l.envName() {
		return fmt.Errorf("state belongs to the %s environment but BINANCE_ENV is %s; run ctl.sh reset-state while flat", l.st.Env, l.envName())
	}
	l.st.Env = l.envName()
	if dual, err := l.API.DualSide(ctx); err != nil {
		return fmt.Errorf("position mode check: %w", err)
	} else if dual {
		return errors.New("account is in hedge (dual-side) position mode; switch to one-way mode first")
	}
	if multi, err := l.API.MultiAssets(ctx); err != nil {
		return fmt.Errorf("asset mode check: %w", err)
	} else if multi {
		return errors.New("account is in multi-assets mode (no isolated margin); switch to single-asset mode first")
	}
	acct, err := l.API.Account(ctx)
	if err != nil {
		return fmt.Errorf("account: %w", err)
	}
	pos, err := l.API.Positions(ctx)
	if err != nil {
		return fmt.Errorf("positions: %w", err)
	}
	for sym := range d.B.Positions {
		if l.st.Ours[sym] == nil {
			return fmt.Errorf("shadow ledger holds a %s position without an exchange twin (left over from DRY_RUN?); run ctl.sh reset-state while flat", sym)
		}
	}
	for _, p := range pos {
		if l.st.Ours[p.Symbol] == nil {
			return fmt.Errorf("account already has a %s position that this runner did not open; use a clean futures wallet", p.Symbol)
		}
	}
	if l.st.BaseMarginBalance <= 0 {
		if acct.MarginBalance <= 0 {
			return errors.New("futures wallet is empty: transfer USDT to the USDT-M futures wallet first")
		}
		l.st.BaseMarginBalance = acct.MarginBalance
		l.st.Capital = math.Min(acct.MarginBalance, l.Cfg.CapitalCapUSDT)
		l.st.StartedMS = time.Now().UnixMilli()
		l.logf("baseline: futures margin balance %.2f, capital used %.2f (cap %.0f), kill at %.2f", acct.MarginBalance, l.st.Capital, l.Cfg.CapitalCapUSDT, l.killEquity())
	}
	if l.killEquity() >= l.st.Capital {
		return fmt.Errorf("kill equity %.2f is not below capital %.2f", l.killEquity(), l.st.Capital)
	}
	l.save()
	return nil
}

func (l *Live) killEquity() float64 {
	capital := l.st.Capital
	if capital <= 0 {
		capital = l.Cfg.CapitalCapUSDT
	}
	k := liveHardKillFraction * capital
	if l.Cfg.KillEquityUSDT > k {
		k = l.Cfg.KillEquityUSDT
	}
	return k
}

// equity is the runner's equity: capital plus the account's margin-balance change since the baseline.
// DRY_RUN: the shadow paper ledger, so the numbers stay comparable.
func (l *Live) equity(ctx context.Context, d *Desk) (float64, error) {
	if l.DryRun {
		eq, _ := d.B.Equity(d.B.Marks)
		return eq, nil
	}
	acct, err := l.API.Account(ctx)
	if err != nil {
		return 0, err
	}
	return l.st.Capital + (acct.MarginBalance - l.st.BaseMarginBalance), nil
}

// LivePlan is a fully rounded entry, ready to send or to log as would-be.
type LivePlan struct {
	Symbol    string
	Side      string // long | short
	Qty       float64
	Notional  float64
	Margin    float64
	Lev       int
	Stop      float64
	Take      float64
	Mark      float64
	Scale     float64
	LevRaised bool
	QtyScaled bool
	Note      string
}

func openSide(side string) string {
	if side == "long" {
		return "BUY"
	}
	return "SELL"
}

func closeSideOf(side string) string {
	if side == "long" {
		return "SELL"
	}
	return "BUY"
}

// Plan sizes a paper entry for the exchange or returns why it must be skipped. It sends nothing.
func (l *Live) Plan(ctx context.Context, d *Desk, sym, side string, paperNotional, paperEq, mark float64, lev int, stop, take float64) (*LivePlan, error) {
	if l.stopped != "" {
		return nil, fmt.Errorf("live runner stopped: %s", l.stopped)
	}
	if !l.DryRun {
		if err := l.Gate.Allow(false); err != nil {
			return nil, err
		}
	}
	if u := sharedBanUntil(); u.After(time.Now()) {
		return nil, fmt.Errorf("binance ban/back-off until %s", u.Format(time.RFC3339))
	}
	if lp := l.st.Ours[sym]; lp != nil && lp.TPPending > 0 {
		return nil, fmt.Errorf("%s still has a live position waiting on its tp limit", sym)
	}
	eq, err := l.equity(ctx, d)
	if err != nil {
		return nil, fmt.Errorf("equity: %w", err)
	}
	return l.planCore(ctx, d, eq, sym, side, paperNotional, paperEq, mark, lev, stop, take)
}

func stCapital(l *Live) float64 {
	if l.st.Capital > 0 {
		return l.st.Capital
	}
	return l.Cfg.CapitalCapUSDT
}

func (l *Live) capitalForBudget(eq float64) float64 {
	cap := l.Cfg.CapitalCapUSDT
	if l.st.Capital > 0 && l.st.Capital < cap {
		cap = l.st.Capital
	}
	if eq > 0 && eq < cap {
		cap = eq
	}
	return cap
}

func (l *Live) usedInitialMargin(d *Desk) float64 {
	used := 0.0
	seen := map[string]bool{}
	if d != nil && d.B != nil {
		for sym, p := range d.B.Positions {
			if p == nil {
				continue
			}
			used += p.Margin
			seen[sym] = true
		}
	}
	for sym, p := range l.st.Ours {
		if p == nil || seen[sym] || p.Lev <= 0 {
			continue
		}
		used += p.Qty * p.Entry / float64(p.Lev)
	}
	return used
}

func (l *Live) planCore(ctx context.Context, d *Desk, eq float64, sym, side string, paperNotional, paperEq, mark float64, lev int, stop, take float64) (*LivePlan, error) {
	rules, err := l.API.Rules(ctx, sym)
	if err != nil {
		return nil, skip(SkipTestnetSymbol, "%s exchange rules: %v", sym, err)
	}
	if rules.Status != "TRADING" {
		return nil, skip(SkipTestnetSymbol, "%s status %s", sym, rules.Status)
	}
	if eq <= l.killEquity() {
		return nil, fmt.Errorf("runner equity %.2f is at or below the kill level %.2f", eq, l.killEquity())
	}
	if l.Gate.Testnet && !l.DryRun {
		// The testnet has its own prices. Keep the entry's relative stop/target distances, size from the testnet mark.
		tm, err := l.API.MarkPrice(ctx, sym)
		if err != nil || tm <= 0 {
			return nil, skip(SkipTestnetSymbol, "%s has no testnet mark: %v", sym, err)
		}
		if mark > 0 && math.Abs(tm/mark-1) > liveTestnetMaxDivergence {
			return nil, skip(SkipTestnetSymbol, "%s testnet mark %.8g is %.1f%% away from production %.8g", sym, tm, (tm/mark-1)*100, mark)
		}
		stop, take, mark = tm*stop/mark, tm*take/mark, tm
	}
	capEq := l.capitalForBudget(eq)
	scale := 1.0
	if paperEq > capEq && paperEq > 0 {
		scale = capEq / paperEq
	}
	notional := paperNotional * scale
	if lev > l.Cfg.MaxLeverage {
		lev = l.Cfg.MaxLeverage
	}
	if lev < 1 {
		lev = 1
	}
	maxLev := l.Cfg.MaxLeverage
	if br, err := l.API.MaxLeverage(ctx, sym); err == nil && br > 0 && br < maxLev {
		maxLev = br
	}
	if maxLev < 1 {
		maxLev = 1
	}
	capital := capEq
	if capital <= 0 {
		capital = l.Cfg.CapitalCapUSDT
	}
	budget := marginBudget(capital, l.Cfg.FreeMarginPct)
	used := l.usedInitialMargin(d)
	remain := budget - used
	fit, serr := fitMargin(notional, mark, lev, maxLev, remain, rules.MinNotional, rules.MinQty, rules.MaxQty, rules.Step, l.FeeRate, l.Cfg.NotionalBuffer)
	if serr != nil {
		return nil, serr
	}
	tick := rules.Tick
	if tick > 0 {
		stop = math.Round(stop/tick) * tick
		if take > 0 {
			take = math.Round(take/tick) * tick
		}
	}
	long := side == "long"
	if (long && stop >= mark) || (!long && stop <= mark) {
		return nil, fmt.Errorf("%s stop %.8g is on the wrong side of mark %.8g after rounding", sym, stop, mark)
	}
	if take > 0 && ((long && take <= mark) || (!long && take >= mark)) {
		take = 0
	}
	if !l.DryRun {
		if pos, err := l.API.Positions(ctx); err == nil {
			for _, p := range pos {
				if p.Symbol == sym && l.st.Ours[sym] == nil {
					return nil, fmt.Errorf("%s already has an exchange position this runner did not open", sym)
				}
			}
		}
		acct, err := l.API.Account(ctx)
		if err != nil {
			return nil, fmt.Errorf("account: %w", err)
		}
		// Exchange available is a second ceiling; the capital cap budget is already applied and is not loosened by a larger wallet.
		if acct.Available < fit.Margin*1.02 {
			return nil, skip(SkipMargin, "exchange available %.2f is below the planned margin %.2f", acct.Available, fit.Margin)
		}
	}
	return &LivePlan{Symbol: sym, Side: side, Qty: fit.Qty, Notional: fit.Notional, Margin: fit.Margin, Lev: fit.Lev,
		Stop: stop, Take: take, Mark: mark, Scale: scale, LevRaised: fit.LevRaised, QtyScaled: fit.QtyScaled, Note: fit.Note}, nil
}

// Execute sends (or, in DRY_RUN, logs) the entry: isolated margin, leverage, market order, stop, take.
// If the stop cannot be placed the position is closed at once and an error is returned.
func (l *Live) Execute(ctx context.Context, p *LivePlan) error {
	id := fmt.Sprintf("gd%d", time.Now().UnixMilli())
	if l.DryRun {
		l.would++
		l.logf("DRY_RUN would OPEN %s %s qty=%s notional=%.2f margin=%.2f lev=%dx isolated stop=%s take=%s (paper scale %.3f)%s", p.Symbol, p.Side,
			FormatDecimals(p.Qty, 1e-8), p.Notional, p.Margin, p.Lev, trimF(p.Stop), trimF(p.Take), p.Scale, noteSuffix(p.Note))
		l.event(l.ordersLog(), map[string]any{"event": "would_open", "symbol": p.Symbol, "side": p.Side, "qty": p.Qty, "notional": round(p.Notional, 2),
			"margin": round(p.Margin, 2), "lev": p.Lev, "stop": p.Stop, "take": p.Take, "mark": p.Mark, "note": p.Note})
		return nil
	}
	if err := l.API.SetIsolated(ctx, p.Symbol); err != nil {
		return fmt.Errorf("set isolated: %w", err)
	}
	lev, err := l.API.SetLeverage(ctx, p.Symbol, p.Lev)
	if err != nil {
		return fmt.Errorf("set leverage: %w", err)
	}
	if lev > l.Cfg.MaxLeverage {
		return fmt.Errorf("exchange leverage %dx above the %dx cap", lev, l.Cfg.MaxLeverage)
	}
	fill, err := l.API.Market(ctx, p.Symbol, openSide(p.Side), p.Qty, false, id+"o")
	if err != nil {
		return fmt.Errorf("entry order: %w", err)
	}
	if fill.Qty <= 0 {
		return fmt.Errorf("entry order %d status %s executed nothing", fill.OrderID, fill.Status)
	}
	lp := &LivePos{Side: p.Side, Qty: fill.Qty, Entry: fill.AvgPrice, Lev: lev, Stop: p.Stop, Take: p.Take, OpenedMS: time.Now().UnixMilli(), EntryID: fill.OrderID}
	l.st.Ours[p.Symbol] = lp
	l.save()
	l.logf("OPENED %s %s qty=%g avg=%g margin=%.2f lev=%dx order=%d%s", p.Symbol, p.Side, fill.Qty, fill.AvgPrice, p.Margin, lev, fill.OrderID, noteSuffix(p.Note))
	l.event(l.ordersLog(), map[string]any{"event": "open", "symbol": p.Symbol, "side": p.Side, "qty": fill.Qty, "avg": fill.AvgPrice, "order_id": fill.OrderID, "lev": lev, "margin": round(p.Margin, 2), "note": p.Note})
	slID, err := l.API.StopOrder(ctx, p.Symbol, closeSideOf(p.Side), "STOP_MARKET", p.Stop, id+"s")
	if err != nil {
		l.logf("ERROR stop order for %s failed (%v): closing the position now", p.Symbol, err)
		l.exit(ctx, p.Symbol, "stop_order_failed")
		return fmt.Errorf("stop order: %w", err)
	}
	lp.SLAlgo = slID
	if p.Take > 0 && l.tpLimit() {
		if tpID, err := l.API.LimitClose(ctx, p.Symbol, closeSideOf(p.Side), fill.Qty, p.Take, id+"t"); err != nil {
			l.logf("WARN tp limit rejected for %s (%v), using TP market", p.Symbol, err)
			l.event(l.ordersLog(), map[string]any{"event": "tp_limit_rejected", "symbol": p.Symbol, "take": p.Take, "error": err.Error()})
		} else {
			lp.TPOrder = tpID
			l.event(l.ordersLog(), map[string]any{"event": "tp_limit", "symbol": p.Symbol, "take": p.Take, "qty": fill.Qty, "order_id": tpID})
		}
	}
	if p.Take > 0 && lp.TPOrder == 0 {
		if tpID, err := l.API.StopOrder(ctx, p.Symbol, closeSideOf(p.Side), "TAKE_PROFIT_MARKET", p.Take, id+"t"); err != nil {
			l.logf("WARN take-profit order for %s failed (%v); the desk closes at target from its own check", p.Symbol, err)
		} else {
			lp.TPAlgo = tpID
		}
	}
	l.save()
	return nil
}

func trimF(v float64) string { return fmt.Sprintf("%g", v) }

// exit closes the real position (reduce-only market) and cancels leftover stop orders. Safe to call twice.
func (l *Live) exit(ctx context.Context, sym, reason string) {
	if l.DryRun {
		l.would++
		l.logf("DRY_RUN would CLOSE %s reason=%s (reduce-only market, cancel stop orders)", sym, reason)
		l.event(l.ordersLog(), map[string]any{"event": "would_close", "symbol": sym, "reason": reason})
		return
	}
	lp := l.st.Ours[sym]
	if lp == nil {
		return
	}
	if lp.TPOrder != 0 {
		filled := false
		if reason == "take_profit" {
			var working bool
			if working, filled = l.tpLimitWorking(ctx, sym, lp); working {
				return // the resting limit closes it; liveReconcile books it or times it out
			}
		}
		// any other exit (stop, hold, kill, halt, mirror, timeout): pull the TP limit first, then market the rest
		if !filled {
			if err := l.API.CancelOrder(ctx, sym, lp.TPOrder); err != nil {
				l.logf("WARN cancel tp limit %d for %s: %v", lp.TPOrder, sym, err)
			}
		}
	}
	pos, err := l.API.Positions(ctx)
	if err != nil {
		l.fail(err)
		l.logf("ERROR close %s: cannot read positions: %v (exchange stop stays in place)", sym, err)
		return
	}
	var amt float64
	for _, p := range pos {
		if p.Symbol == sym {
			amt = p.Amt
		}
	}
	if amt != 0 {
		side, q := "SELL", amt
		if amt < 0 {
			side, q = "BUY", -amt
		}
		fill, err := l.API.Market(ctx, sym, side, q, true, fmt.Sprintf("gd%dx", time.Now().UnixMilli()))
		if err != nil {
			l.fail(err)
			l.logf("ERROR close %s: %v (exchange stop stays in place)", sym, err)
			return
		}
		l.logf("CLOSED %s reason=%s qty=%g avg=%g order=%d", sym, reason, fill.Qty, fill.AvgPrice, fill.OrderID)
	}
	if err := l.API.CancelAlgos(ctx, sym); err != nil {
		l.fail(err)
		l.logf("WARN cancel stop orders for %s: %v", sym, err)
	}
	l.recordClose(ctx, sym, lp, reason)
	delete(l.st.Ours, sym)
	l.save()
}

// tpLimitWorking is the take_profit exit with a TP limit on the book. It reports true when the limit is still
// NEW / PARTIALLY_FILLED: the position is left to it (TPPending is set; liveReconcile cancels and markets the rest
// after liveTPLimitWait). FILLED, gone or unreadable returns false and the normal exit runs (a filled limit leaves
// no position, so no market order is sent).
func (l *Live) tpLimitWorking(ctx context.Context, sym string, lp *LivePos) (working, filled bool) {
	o, err := l.API.Order(ctx, sym, lp.TPOrder)
	if err != nil {
		l.logf("WARN tp limit %d for %s unreadable (%v): closing at market", lp.TPOrder, sym, err)
		return false, false
	}
	switch o.Status {
	case "NEW", "PARTIALLY_FILLED":
		if lp.TPPending == 0 {
			lp.TPPending = time.Now().UnixMilli()
			l.save()
			l.logf("%s paper took profit; tp limit %d is %s (filled %g of %g): waiting up to %s", sym, lp.TPOrder, o.Status, o.Qty, lp.Qty, liveTPLimitWait)
			l.event(l.ordersLog(), map[string]any{"event": "tp_limit_wait", "symbol": sym, "order_id": lp.TPOrder, "status": o.Status, "filled": o.Qty})
		}
		return true, false
	case "FILLED":
		l.logf("%s tp limit %d filled at %g", sym, lp.TPOrder, o.AvgPrice)
		return false, true
	}
	return false, false
}

// tpLimitPending handles a position whose paper side already closed at take while the TP limit works.
// It returns true while still waiting; after liveTPLimitWait it cancels the limit and markets the rest.
func (l *Live) tpLimitPending(ctx context.Context, sym string, lp *LivePos, ep ExPos, now time.Time) bool {
	if q := math.Abs(ep.Amt); q > 0 && q < lp.Qty {
		l.logf("%s tp limit partly filled: %g of %g left", sym, q, lp.Qty)
		lp.Qty = q
		l.save()
	}
	if now.Sub(time.UnixMilli(lp.TPPending)) < liveTPLimitWait {
		return true
	}
	l.logf("WARN %s tp limit %d not filled after %s: cancelling it and closing the rest at market", sym, lp.TPOrder, liveTPLimitWait)
	l.exit(ctx, sym, "tp_limit_timeout")
	return false
}

// mirrorDeferTP reports whether a mirror_close of sym should wait: our live position has a working TP limit
// and the mark is within liveMirrorDeferBand of the target or past it. The wait is capped at liveTPLimitWait
// from the first deferral; then (or once the price moves away) the mirror close goes ahead as before.
func (d *Desk) mirrorDeferTP(sym string, mark float64, now time.Time) bool {
	l := d.Live
	if l == nil {
		return false
	}
	lp := l.st.Ours[sym]
	near := lp != nil && lp.TPOrder != 0 && lp.Take > 0 && mark > 0 &&
		((lp.Side == "long" && mark >= lp.Take*(1-liveMirrorDeferBand)) || (lp.Side == "short" && mark <= lp.Take*(1+liveMirrorDeferBand)))
	if !near {
		delete(l.mirrorDefer, sym)
		return false
	}
	if l.mirrorDefer == nil {
		l.mirrorDefer = map[string]time.Time{}
	}
	t0, ok := l.mirrorDefer[sym]
	if !ok {
		l.mirrorDefer[sym] = now
		l.logf("mirror close of %s deferred: mark %g is at the tp limit %g", sym, mark, lp.Take)
		return true
	}
	if now.Sub(t0) < liveTPLimitWait {
		return true
	}
	delete(l.mirrorDefer, sym)
	l.logf("WARN mirror close of %s: tp limit not filled after %s, closing at market", sym, liveTPLimitWait)
	return false
}

// recordClose writes the real fills of the round trip (entry and exit prices, realized PnL, fees).
func (l *Live) recordClose(ctx context.Context, sym string, lp *LivePos, reason string) {
	trs, err := l.API.Trades(ctx, sym, lp.OpenedMS-2000)
	if err != nil {
		l.logf("WARN userTrades %s: %v", sym, err)
		return
	}
	var entQ, entV, exQ, exV, pnl, fee float64
	for _, t := range trs {
		if openSide(lp.Side) == t.Side {
			entQ += t.Qty
			entV += t.Qty * t.Price
		} else {
			exQ += t.Qty
			exV += t.Qty * t.Price
		}
		pnl += t.RealizedPL
		if t.Asset == "USDT" || t.Asset == "USDC" {
			fee += t.Commission
		}
	}
	ev := map[string]any{"event": "round_trip", "symbol": sym, "side": lp.Side, "reason": reason, "realized_pnl": round(pnl, 4), "fees": round(fee, 4), "net": round(pnl-fee, 4)}
	if entQ > 0 {
		ev["entry_avg"] = entV / entQ
	}
	if exQ > 0 {
		ev["exit_avg"] = exV / exQ
	}
	l.event(l.ordersLog(), ev)
	l.logf("round trip %s %s: realized %.4f fees %.4f net %.4f", sym, lp.Side, pnl, fee, pnl-fee)
}

func (l *Live) fail(err error) {
	l.lastErr = err.Error()
	var be *BanError
	if errors.As(err, &be) {
		l.halt("binance " + err.Error())
	}
}

// halt marks the runner stopped (final). The Run loop then exits; exchange stops keep protecting positions.
func (l *Live) halt(why string) {
	if l.stopped != "" {
		return
	}
	l.stopped = why
	l.logf("STOP: %s", why)
	_ = os.WriteFile(l.stoppedPath(), []byte(time.Now().UTC().Format(time.RFC3339)+" "+why+"\n"), 0o644)
}

// ---- Desk hooks ----

// liveExit is called after the paper engine closed sym.
func (d *Desk) liveExit(ctx context.Context, sym, reason string) {
	if d.Live == nil {
		return
	}
	d.Live.exit(ctx, sym, reason)
}

// liveTick runs reconciliation, kill checks and the status file. Throttled to live.tick_secs unless force.
func (d *Desk) liveTick(ctx context.Context, force bool) {
	l := d.Live
	if l == nil || l.stopped != "" {
		return
	}
	if !force && time.Since(l.lastTick) < time.Duration(l.Cfg.TickSecs)*time.Second {
		return
	}
	l.lastTick = time.Now()
	now := time.Now().UTC()
	if killSet(d.C.KillFile) {
		l.logf("KILL file present: flattening everything and stopping")
		d.liveFlatten(ctx, now, "kill_file")
		l.halt("KILL file")
		l.writeStatus(d)
		return
	}
	if u := sharedBanUntil(); u.After(time.Now()) {
		l.halt("shared ban file is active until " + u.Format(time.RFC3339))
		l.writeStatus(d)
		return
	}
	eq, err := l.equity(ctx, d)
	if err != nil {
		l.fail(err)
		l.logf("WARN equity read failed: %v", err)
	} else {
		l.runnerEq = eq
		if eq <= l.killEquity() {
			l.logf("HARD KILL: runner equity %.2f <= %.2f", eq, l.killEquity())
			_ = os.WriteFile(d.C.KillFile, []byte(fmt.Sprintf("live hard kill: equity %.2f <= %.2f\n", eq, l.killEquity())), 0o644)
			d.liveFlatten(ctx, now, "live_hard_kill")
			d.B.Killed = true
			l.halt(fmt.Sprintf("hard kill, runner equity %.2f <= %.2f", eq, l.killEquity()))
			l.writeStatus(d)
			return
		}
	}
	if !l.DryRun && l.stopped == "" {
		d.liveReconcile(ctx, now)
	}
	l.writeStatus(d)
}

// liveFlatten closes every paper position (which closes the real one) and any real position of ours that
// has no paper twin (e.g. the ledger was lost).
func (d *Desk) liveFlatten(ctx context.Context, now time.Time, reason string) {
	d.flattenAll(now, reason)
	l := d.Live
	var rest []string
	for s := range l.st.Ours {
		rest = append(rest, s)
	}
	sort.Strings(rest)
	for _, s := range rest {
		l.exit(ctx, s, reason)
	}
}

// liveReconcile compares our positions with the exchange.
func (d *Desk) liveReconcile(ctx context.Context, now time.Time) {
	l := d.Live
	pos, err := l.API.Positions(ctx)
	if err != nil {
		l.fail(err)
		l.logf("WARN reconcile: %v", err)
		return
	}
	on := map[string]ExPos{}
	for _, p := range pos {
		on[p.Symbol] = p
	}
	var syms []string
	for s := range l.st.Ours {
		syms = append(syms, s)
	}
	sort.Strings(syms)
	for _, s := range syms {
		lp := l.st.Ours[s]
		ep, open := on[s]
		switch {
		case !open:
			// the exchange stop / target fired (or someone closed it): book it on the shadow ledger at the real exit
			px := lp.Stop
			if trs, err := l.API.Trades(ctx, s, lp.OpenedMS-2000); err == nil {
				var q, v float64
				for _, t := range trs {
					if t.Side == closeSideOf(lp.Side) {
						q += t.Qty
						v += t.Qty * t.Price
					}
				}
				if q > 0 {
					px = v / q
				}
			}
			_ = l.API.CancelAlgos(ctx, s)
			l.recordClose(ctx, s, lp, "exchange_exit")
			delete(l.st.Ours, s)
			l.save()
			if d.B.Positions[s] != nil {
				l.logf("exchange closed %s at ~%g; closing the shadow position there", s, px)
				d.closePos(s, px, now.UnixMilli(), "exchange_exit")
				if d.Store != nil {
					d.persist()
				}
			}
		case d.B.Positions[s] == nil && lp.TPOrder != 0 && lp.TPPending > 0:
			l.tpLimitPending(ctx, s, lp, ep, now)
		case d.B.Positions[s] == nil:
			l.logf("WARN %s is open on the exchange but closed on the shadow ledger: closing it", s)
			l.exit(ctx, s, "ledger_flat")
		default:
			if q := math.Abs(ep.Amt); lp.TPOrder != 0 && q > 0 && q < lp.Qty {
				// the TP limit filled in part: the rest stays covered by the closePosition stop and the working limit
				l.logf("%s tp limit partly filled: %g of %g left", s, q, lp.Qty)
				lp.Qty = q
				l.save()
			} else if math.Abs(q-lp.Qty) > lp.Qty*0.02 {
				l.logf("WARN %s exchange qty %g differs from recorded %g", s, ep.Amt, lp.Qty)
			}
			if lp.Entry <= 0 && ep.Entry > 0 {
				// the entry reply had no avg price and ResolveFill missed it: take the exchange's entry price
				lp.Entry = ep.Entry
				l.save()
				l.logf("backfilled %s entry %g from the exchange position", s, ep.Entry)
			}
		}
	}
	for s := range on {
		if l.st.Ours[s] == nil && !l.foreignOK[s] {
			l.foreignOK[s] = true
			l.logf("WARN foreign position on %s (not opened by this runner): left untouched", s)
		}
	}
}

func (l *Live) writeStatus(d *Desk) {
	eq, _ := d.B.Equity(d.B.Marks)
	cap := stCapital(l)
	budget := marginBudget(cap, l.Cfg.FreeMarginPct)
	used := l.usedInitialMargin(d)
	st := LiveStatus{At: time.Now().UTC().Format(time.RFC3339), Mode: l.modeName(), Capital: l.st.Capital, KillEquity: l.killEquity(),
		RunnerEquity: round(l.runnerEq, 2), PaperEquity: round(eq, 2), Positions: l.st.Ours, Stopped: l.stopped, LastError: l.lastErr, WouldBeOrders: l.would,
		UsedMargin: round(used, 2), MarginBudget: round(budget, 2), FreeMargin: round(budget-used, 2), FreeMarginPct: l.Cfg.FreeMarginPct}
	if l.DryRun && st.Capital == 0 {
		st.Capital = l.Cfg.CapitalCapUSDT
	}
	if _, err := os.Stat(l.Cfg.GoFile); err == nil {
		st.GoFile = true
	}
	if l.Sent != nil {
		st.OrdersSent = l.Sent()
	}
	if u := sharedBanUntil(); u.After(time.Now()) {
		st.BanUntil = u.UTC().Format(time.RFC3339)
	}
	_ = writeJSONAtomic(l.statusPath(), &st)
}

// DemoPlan sizes a hypothetical rule entry exactly like ruleEntry/execEntry would for a fresh account of
// `equity` USDT and returns the exchange-rounded plan. It reads public data only and sends nothing.
func DemoPlan(ctx context.Context, api LiveAPI, c *Config, sym, side string, slPct, equity float64) (*LivePlan, error) {
	m := &Market{Base: c.BaseURL}
	prem, err := m.PremiumAll(ctx)
	if err != nil {
		return nil, err
	}
	mark := prem[sym].Mark
	if mark <= 0 {
		return nil, fmt.Errorf("no mark price for %s", sym)
	}
	rc, st := c.Rules, DefaultSettings(c)
	if len(c.SettingsDefaults) > 0 {
		if ns, _, err := st.Merge(c.SettingsDefaults, c.Caps); err == nil {
			st = ns
		}
	}
	st = st.Clamp(c.Caps)
	risk := rc.RiskPct
	if len(rc.Legs) > 0 && rc.Legs[0].RiskPct > 0 {
		risk = rc.Legs[0].RiskPct
	}
	notional := equity * risk / slPct
	maxMargin := equity * math.Min(rc.MaxMarginPct, st.MaxPositionPct) / 100
	lev := int(math.Ceil(notional / maxMargin))
	if lev < 1 {
		lev = 1
	}
	if lev > st.MaxLeverage {
		lev = st.MaxLeverage
	}
	sizePct := math.Min(notional/float64(lev)/equity*100, st.MaxPositionPct)
	notional = equity * sizePct / 100 * float64(lev)
	stop, take := mark*(1+slPct/100), mark*(1-2*slPct/100)
	if side == "long" {
		stop, take = mark*(1-slPct/100), mark*(1+2*slPct/100)
	}
	d := &Desk{C: c, logger: log.New(os.Stderr, "", 0)}
	l := &Live{API: api, Cfg: c.Live, DryRun: true, lg: d.logger, FeeRate: liveDefaultFeeRate}
	if c.FeeBps > 0 {
		l.FeeRate = c.FeeBps / 10000
	}
	l.Cfg.normalize()
	l.st.Capital = l.Cfg.CapitalCapUSDT
	return l.planCore(ctx, d, equity, sym, side, notional, equity, mark, lev, stop, take)
}

func noteSuffix(note string) string {
	if note == "" {
		return ""
	}
	return " [" + note + "]"
}

func (l *Live) logSkip(sym string, err error) {
	se := isSkip(err)
	code, msg := "skipped", err.Error()
	if se != nil {
		code, msg = se.Code, se.Msg
	}
	l.logf("%s %s: %s", code, sym, msg)
	l.event(l.ordersLog(), map[string]any{"event": code, "symbol": sym, "reason": msg})
}
