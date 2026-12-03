// Package gate calls an LLM only after the rules engine flags an entry or a
// regime change, and only while the daily budget remains. Debate is opt-in.
package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"auto-trader-ahh/decision"
	"auto-trader-ahh/mcp"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

const (
	ModeRules  = "rules"
	ModeLLM    = "llm"
	ModeDebate = "debate"
	ModeReplay = "replay"
)

// CostEvent is one budget log line.
type CostEvent struct {
	TS     time.Time
	USD    float64
	Symbol string
	Reason string
	Model  string
	Cached bool
	Called bool
}

// Budget tracks estimated LLM spend for the UTC day.
type Budget struct {
	mu       sync.Mutex
	DailyUSD float64
	PerCall  float64
	day      string
	base     float64
	charged  float64
	events   []CostEvent
}

// NewBudget builds a budget. dailyUSD of 0 blocks every paid call.
func NewBudget(dailyUSD, perCall float64) *Budget {
	if perCall <= 0 {
		perCall = 0.01
	}
	return &Budget{DailyUSD: dailyUSD, PerCall: perCall, day: time.Now().UTC().Format("2006-01-02")}
}

// SetSpent seeds the spend already recorded for today.
func (b *Budget) SetSpent(usd float64) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.base = usd
}

// Allow reports whether need USD still fits in today's cap.
func (b *Budget) Allow(now time.Time, need float64) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.roll(now)
	if b.DailyUSD <= 0 {
		return false
	}
	return b.base+b.charged+need <= b.DailyUSD+1e-9
}

// Add records a cost. Called events consume budget.
func (b *Budget) Add(ev CostEvent) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if ev.TS.IsZero() {
		ev.TS = time.Now().UTC()
	}
	b.roll(ev.TS)
	if ev.Called && !ev.Cached {
		b.charged += ev.USD
	}
	b.events = append(b.events, ev)
}

// Drain returns and clears new events.
func (b *Budget) Drain() []CostEvent {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.events
	b.events = nil
	return out
}

// Calls is the number of non-cached model calls recorded.
func (b *Budget) Calls() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, ev := range b.events {
		if ev.Called && !ev.Cached {
			n++
		}
	}
	return n
}

func (b *Budget) roll(now time.Time) {
	day := now.UTC().Format("2006-01-02")
	if b.day != day {
		b.day = day
		b.base = 0
		b.charged = 0
	}
}

// Cache stores raw model responses so a backtest can be replayed.
type Cache struct {
	mu sync.Mutex
	m  map[string]string
}

func NewCache() *Cache { return &Cache{m: map[string]string{}} }

func (c *Cache) Get(key string) (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[key]
	return v, ok
}

func (c *Cache) Set(key, val string) {
	if c == nil || key == "" || val == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]string{}
	}
	c.m[key] = val
}

// Entries returns a copy of the cache.
func (c *Cache) Entries() map[string]string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]string, len(c.m))
	for k, v := range c.m {
		out[k] = v
	}
	return out
}

// Load replaces the cache contents.
func (c *Cache) Load(m map[string]string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = make(map[string]string, len(m))
	for k, v := range m {
		c.m[k] = v
	}
}

// Meta describes how a decision was produced.
type Meta struct {
	Source    string `json:"source"`
	Consulted bool   `json:"consulted"`
	Cached    bool   `json:"cached"`
	Skipped   string `json:"skipped,omitempty"`
	LLMAction string `json:"llm_action,omitempty"`
}

// Input is the rules context for one symbol on one closed bar.
type Input struct {
	Symbol       string
	BarOpen      int64
	Equity       float64
	PositionSide string
	Snap         rules.Snapshot
	PrevRegime   string
	Params       rules.Params
	Limits       paper.Limits
}

// Gate is the cost-capped decision filter.
type Gate struct {
	Mode    string
	Clients []mcp.AIClient
	Budget  *Budget
	Cache   *Cache
	Limits  paper.Limits
	Calls   int
}

// Decide returns the rules decision, or an LLM/debate decision when the gate opens.
func (g *Gate) Decide(ctx context.Context, in Input) (decision.Decision, Meta, error) {
	rulesDec := rules.Decide(in.Symbol, in.PositionSide, in.Equity, in.Snap, in.Params)
	meta := Meta{Source: ModeRules}
	if g == nil || g.Mode == "" || g.Mode == ModeRules {
		return rulesDec, meta, nil
	}
	if !rules.ShouldConsult(in.PrevRegime, in.Snap, in.PositionSide) {
		meta.Skipped = "no_trigger"
		return rulesDec, meta, nil
	}
	meta.Consulted = true
	n := 1
	if g.Mode == ModeDebate {
		n = len(g.Clients)
		if n < 2 {
			return rulesDec, meta, fmt.Errorf("debate mode needs at least two models")
		}
	}
	per := 0.01
	if g.Budget != nil && g.Budget.PerCall > 0 {
		per = g.Budget.PerCall
	}
	need := per * float64(n)
	reason := consultReason(in)
	key := cacheKey(g.Mode, in)
	if g.Cache != nil {
		if raw, ok := g.Cache.Get(key); ok {
			if dec, ok := g.accept(raw, in); ok {
				meta.Source = g.Mode
				meta.Cached = true
				meta.LLMAction = dec.Action
				if g.Budget != nil {
					g.Budget.Add(CostEvent{TS: time.Now().UTC(), Symbol: in.Symbol, Reason: reason, Model: "cache", Cached: true})
				}
				return dec, meta, nil
			}
		}
	}
	if g.Mode == ModeReplay {
		meta.Skipped = "cache_miss"
		return rulesDec, meta, nil
	}
	if g.Budget == nil || !g.Budget.Allow(time.Now().UTC(), need) {
		meta.Skipped = "budget"
		if g.Budget != nil {
			g.Budget.Add(CostEvent{TS: time.Now().UTC(), Symbol: in.Symbol, Reason: reason, Called: false})
		}
		return rulesDec, meta, nil
	}
	if len(g.Clients) == 0 {
		return rulesDec, meta, fmt.Errorf("%s mode has no LLM client", g.Mode)
	}
	raw, model, calls, err := g.call(ctx, in, rulesDec)
	if err != nil {
		meta.Skipped = "llm_error"
		return rulesDec, meta, nil
	}
	g.Calls += calls
	if g.Budget != nil && calls > 0 {
		g.Budget.Add(CostEvent{
			TS: time.Now().UTC(), USD: per * float64(calls), Symbol: in.Symbol, Reason: reason, Model: model, Called: true,
		})
	}
	if g.Cache != nil {
		g.Cache.Set(key, raw)
	}
	dec, ok := g.accept(raw, in)
	if !ok {
		meta.Skipped = "llm_rejected"
		return rulesDec, meta, nil
	}
	meta.Source = g.Mode
	meta.LLMAction = dec.Action
	return dec, meta, nil
}

func (g *Gate) call(ctx context.Context, in Input, rulesDec decision.Decision) (string, string, int, error) {
	if err := ctx.Err(); err != nil {
		return "", "", 0, err
	}
	sys, user := prompts(in, rulesDec)
	if g.Mode != ModeDebate {
		resp, err := g.Clients[0].CallWithMessages(sys, user)
		if err != nil {
			return "", "", 0, err
		}
		return resp, g.Clients[0].GetModel(), 1, nil
	}
	type vote struct {
		raw    string
		action string
		model  string
	}
	var votes []vote
	var models []string
	var actions []string
	for _, c := range g.Clients {
		resp, err := c.CallWithMessages(sys, user)
		if err != nil {
			continue
		}
		models = append(models, c.GetModel())
		action := ""
		if dec, ok := g.accept(resp, in); ok {
			action = dec.Action
		}
		actions = append(actions, action)
		votes = append(votes, vote{raw: resp, action: action, model: c.GetModel()})
	}
	if len(votes) == 0 {
		return "", "", 0, fmt.Errorf("debate produced no responses")
	}
	best, ok := majorityAction(actions)
	if !ok {
		// A tie falls back to the rules decision. The empty block fails accept.
		return "<decision>\n[]\n</decision>", strings.Join(models, ","), len(votes), nil
	}
	for _, v := range votes {
		if v.action == best {
			return v.raw, strings.Join(models, ","), len(votes), nil
		}
	}
	return votes[0].raw, strings.Join(models, ","), len(votes), nil
}

func majorityAction(actions []string) (string, bool) {
	counts := map[string]int{}
	best, n := "", 0
	tie := false
	for _, a := range actions {
		if a == "" {
			continue
		}
		counts[a]++
		if counts[a] > n {
			best, n, tie = a, counts[a], false
		} else if counts[a] == n {
			tie = true
		}
	}
	if best == "" || tie {
		return "", false
	}
	return best, true
}

func (g *Gate) accept(raw string, in Input) (decision.Decision, bool) {
	cfg := in.Limits.ValidationConfig(in.Equity)
	cfg.MinRiskReward = 0
	fd, _ := decision.ParseFullDecisionResponse(raw, cfg)
	if fd == nil {
		return decision.Decision{}, false
	}
	var picked *decision.Decision
	for i := range fd.Decisions {
		d := fd.Decisions[i]
		if d.Symbol == in.Symbol || d.Symbol == "" {
			picked = &fd.Decisions[i]
			if d.Symbol == in.Symbol {
				break
			}
		}
	}
	if picked == nil {
		return decision.Decision{}, false
	}
	d := *picked
	d.Symbol = in.Symbol
	if d.Action == decision.ActionHold || d.Action == decision.ActionWait {
		return d, true
	}
	if d.Action != decision.ActionOpenLong && d.Action != decision.ActionOpenShort &&
		d.Action != decision.ActionCloseLong && d.Action != decision.ActionCloseShort {
		return decision.Decision{}, false
	}
	if d.Action == decision.ActionCloseLong || d.Action == decision.ActionCloseShort {
		return d, true
	}
	maxLev := in.Limits.MaxLeverage
	if maxLev <= 0 {
		maxLev = 3
	}
	if d.Leverage <= 0 || d.Leverage > maxLev {
		d.Leverage = in.Params.Normalize().Leverage
		if d.Leverage > maxLev {
			d.Leverage = maxLev
		}
	}
	eq := in.Equity
	if eq <= 0 {
		eq = 10000
	}
	maxN := eq * in.Limits.MaxPositionPct / 100
	if maxN <= 0 {
		maxN = eq * 0.25
	}
	if d.PositionSizeUSD <= 0 || d.PositionSizeUSD > maxN {
		d.PositionSizeUSD = maxN * 0.99
	}
	side := "long"
	if d.Action == decision.ActionOpenShort {
		side = "short"
	}
	if err := in.Limits.CheckOpen(flatBroker(eq), in.Symbol, side, d.PositionSizeUSD, in.Snap.Price, d.StopLoss, d.TakeProfit, d.Leverage, 0); err != nil {
		return decision.Decision{}, false
	}
	return d, true
}

func flatBroker(equity float64) *paper.Broker {
	b := paper.NewBroker(equity, 0, 0)
	b.Marks = map[string]float64{}
	return b
}

func prompts(in Input, rulesDec decision.Decision) (string, string) {
	sys := `You filter cryptocurrency perpetual futures signals. Reply ONLY with:
<reasoning>one sentence</reasoning>
<decision>
` + "```json" + `
[{"symbol":"SYMBOL","action":"open_long|open_short|close_long|close_short|hold|wait","leverage":2,"position_size_usd":100,"stop_loss":1,"take_profit":2,"confidence":60,"reasoning":"why"}]
` + "```" + `
</decision>
You may confirm the rules action or downgrade it to hold or wait. Do not increase leverage or size.`
	user := fmt.Sprintf("symbol=%s bar=%d regime=%s signal=%s price=%.4f atr=%.4f rsi=%.2f adx=%.2f ema_fast=%.4f ema_slow=%.4f position=%s rules_action=%s equity=%.2f",
		in.Symbol, in.BarOpen, in.Snap.Regime, in.Snap.Signal, in.Snap.Price, in.Snap.ATR, in.Snap.RSI, in.Snap.ADX, in.Snap.EMAFast, in.Snap.EMASlow, blank(in.PositionSide), rulesDec.Action, in.Equity)
	return sys, user
}

func blank(s string) string {
	if s == "" {
		return "flat"
	}
	return s
}

func consultReason(in Input) string {
	if in.PositionSide == "" && (in.Snap.Signal == "long" || in.Snap.Signal == "short") {
		return "signal"
	}
	return "regime"
}

func cacheKey(mode string, in Input) string {
	s := fmt.Sprintf("%s|%s|%d|%s|%s|%.4f|%s|%d|%.2f|%.2f",
		mode, in.Symbol, in.BarOpen, in.Snap.Regime, in.Snap.Signal, in.Snap.Price, blank(in.PositionSide),
		in.Params.Leverage, in.Params.ADXMin, in.Params.ATRStopMult)
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
