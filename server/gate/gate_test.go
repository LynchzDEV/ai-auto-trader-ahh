package gate

import (
	"context"
	"testing"
	"time"

	"auto-trader-ahh/decision"
	"auto-trader-ahh/mcp"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

type fakeAI struct {
	model string
	resp  string
	calls int
}

func (f *fakeAI) SetAPIKey(string, string, string) {}
func (f *fakeAI) SetTimeout(time.Duration)         {}
func (f *fakeAI) CallWithMessages(string, string) (string, error) {
	f.calls++
	return f.resp, nil
}
func (f *fakeAI) CallWithRequest(*mcp.Request) (*mcp.Response, error) {
	f.calls++
	return &mcp.Response{Content: f.resp, Model: f.model}, nil
}
func (f *fakeAI) GetProvider() string { return "fake" }
func (f *fakeAI) GetModel() string    { return f.model }
func (f *fakeAI) CallStream(req *mcp.Request, h mcp.ChunkHandler) (*mcp.Response, error) {
	f.calls++
	if h != nil {
		_ = h(f.resp)
	}
	return &mcp.Response{Content: f.resp, Model: f.model}, nil
}

func limits() paper.Limits {
	return paper.Limits{
		MaxPositionPct: 25, MaxOpenPositions: 2, DailyLossPct: 3,
		MaxLeverage: 3, MinRiskReward: 1.5, MinNotional: 10,
	}
}

func longSnap() rules.Snapshot {
	return rules.Snapshot{Ready: true, Regime: "UP", Signal: "long", Price: 100, ATR: 2, RSI: 48, ADX: 30, EMAFast: 99, EMASlow: 90}
}

func decisionXML(action string) string {
	return "<reasoning>ok</reasoning>\n<decision>\n```json\n[{\"symbol\":\"BTCUSDT\",\"action\":\"" + action + "\",\"leverage\":2,\"position_size_usd\":1000,\"stop_loss\":90,\"take_profit\":120,\"confidence\":70,\"reasoning\":\"confirm\"}]\n```\n</decision>"
}

func TestGateSkipsQuietBarsAndCaches(t *testing.T) {
	ai := &fakeAI{model: "fake", resp: decisionXML("open_long")}
	g := &Gate{
		Mode:    ModeLLM,
		Clients: []mcp.AIClient{ai},
		Budget:  NewBudget(0.03, 0.02),
		Cache:   NewCache(),
		Limits:  limits(),
	}
	quiet := longSnap()
	quiet.Signal = "flat"
	_, meta, err := g.Decide(context.Background(), Input{
		Symbol: "BTCUSDT", Equity: 10000, Snap: quiet, PrevRegime: "UP", Params: rules.DefaultParams(), Limits: limits(),
	})
	if err != nil || meta.Skipped != "no_trigger" || ai.calls != 0 {
		t.Fatalf("meta %+v calls %d err %v", meta, ai.calls, err)
	}
	in := Input{
		Symbol: "BTCUSDT", BarOpen: 100, Equity: 10000, Snap: longSnap(), Params: rules.DefaultParams(), Limits: limits(),
	}
	dec, meta, err := g.Decide(context.Background(), in)
	if err != nil || dec.Action != decision.ActionOpenLong || meta.Cached || ai.calls != 1 {
		t.Fatalf("dec %+v meta %+v calls %d err %v", dec, meta, ai.calls, err)
	}
	_, meta, err = g.Decide(context.Background(), in)
	if err != nil || !meta.Cached || ai.calls != 1 {
		t.Fatalf("expected cache hit, meta %+v calls %d", meta, ai.calls)
	}
	in.BarOpen = 200
	dec, meta, err = g.Decide(context.Background(), in)
	if err != nil || meta.Skipped != "budget" || dec.Action != decision.ActionOpenLong || ai.calls != 1 {
		t.Fatalf("budget dec %+v meta %+v calls %d err %v", dec, meta, ai.calls, err)
	}
}

func TestDebateMajority(t *testing.T) {
	hold := &fakeAI{model: "h1", resp: decisionXML("hold")}
	hold.resp = "<reasoning>no</reasoning><decision>\n```json\n[{\"symbol\":\"BTCUSDT\",\"action\":\"hold\",\"reasoning\":\"no\"}]\n```\n</decision>"
	hold2 := &fakeAI{model: "h2", resp: hold.resp}
	open := &fakeAI{model: "o", resp: decisionXML("open_long")}
	g := &Gate{
		Mode:    ModeDebate,
		Clients: []mcp.AIClient{hold, hold2, open},
		Budget:  NewBudget(1, 0.01),
		Cache:   NewCache(),
		Limits:  limits(),
	}
	dec, meta, err := g.Decide(context.Background(), Input{
		Symbol: "BTCUSDT", BarOpen: 1, Equity: 10000, Snap: longSnap(), Params: rules.DefaultParams(), Limits: limits(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if dec.Action != decision.ActionHold || meta.Source != ModeDebate {
		t.Fatalf("dec %+v meta %+v", dec, meta)
	}
	if hold.calls != 1 || open.calls != 1 {
		t.Fatalf("calls hold %d open %d", hold.calls, open.calls)
	}
}

// Replaying a cached decision must not consume the daily budget. Charging
// cache hits was the original order of the checks, and it exhausted the cap
// before a repeat of the same bar could be replayed.
func TestPropCacheReplayDoesNotSpend(t *testing.T) {
	ai := &fakeAI{model: "fake", resp: decisionXML("open_long")}
	g := &Gate{
		Mode:    ModeLLM,
		Clients: []mcp.AIClient{ai},
		Budget:  NewBudget(1, 0.2),
		Cache:   NewCache(),
		Limits:  limits(),
	}
	in := Input{
		Symbol: "BTCUSDT", BarOpen: 100, Equity: 10000, Snap: longSnap(), Params: rules.DefaultParams(), Limits: limits(),
	}
	if _, _, err := g.Decide(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		meta := Meta{}
		_, meta, err := g.Decide(context.Background(), in)
		if err != nil || !meta.Cached {
			t.Fatalf("replay %d meta %+v err %v", i, meta, err)
		}
	}
	if ai.calls != 1 {
		t.Fatalf("calls %d", ai.calls)
	}
	if !g.Budget.Allow(time.Now().UTC(), 0.8) {
		t.Fatal("cache replays consumed budget")
	}
}

func TestRulesModeMakesNoCall(t *testing.T) {
	ai := &fakeAI{resp: decisionXML("open_long")}
	g := &Gate{Mode: ModeRules, Clients: []mcp.AIClient{ai}, Budget: NewBudget(1, 0.01)}
	_, _, err := g.Decide(context.Background(), Input{
		Symbol: "BTCUSDT", Equity: 10000, Snap: longSnap(), Params: rules.DefaultParams(), Limits: limits(),
	})
	if err != nil || ai.calls != 0 {
		t.Fatalf("calls %d err %v", ai.calls, err)
	}
}
