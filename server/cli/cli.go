package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/gate"
	"auto-trader-ahh/mcp"
	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
	"auto-trader-ahh/sim"
)

// Execute runs a paper-mode subcommand. stdout receives JSON for status and backtest.
func Execute(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ahh <setup|status|paper|backtest|kill|unkill|serve>")
	}
	switch args[0] {
	case "setup":
		return cmdSetup(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "paper":
		return cmdPaper(args[1:])
	case "backtest":
		return cmdBacktest(args[1:])
	case "kill":
		return cmdKill(args[1:], true)
	case "unkill":
		return cmdKill(args[1:], false)
	case "help", "-h", "--help":
		fmt.Fprintln(os.Stdout, "usage: ahh <setup|status|paper|backtest|kill|unkill|serve>")
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll("data/cache", 0o755); err != nil {
		return err
	}
	if _, err := os.Stat("paper.json"); os.IsNotExist(err) {
		body, err := os.ReadFile("paper.example.json")
		if err != nil {
			raw, mErr := json.MarshalIndent(DefaultConfig(), "", "  ")
			if mErr != nil {
				return mErr
			}
			body = append(raw, '\n')
		}
		if err := os.WriteFile("paper.json", body, 0o644); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "wrote paper.json")
	}
	fmt.Fprintln(os.Stderr, "paper mode is ready. No exchange API key is required.")
	fmt.Fprintln(os.Stderr, "  status:   ahh status")
	fmt.Fprintln(os.Stderr, "  backtest: ahh backtest")
	fmt.Fprintln(os.Stderr, "  paper:    ahh paper --once")
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	configPath := fs.String("config", "", "path to paper.json")
	dbPath := fs.String("db", "", "ledger sqlite path")
	_ = fs.Bool("json", false, "accepted for compatibility; status is always JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	if *dbPath != "" {
		cfg.DBPath = *dbPath
	}
	st, err := statusFrom(cfg)
	if err != nil {
		return err
	}
	return writeJSON(os.Stdout, st)
}

func statusFrom(cfg Config) (paper.Status, error) {
	kill := false
	if cfg.KillFile != "" {
		if _, err := os.Stat(cfg.KillFile); err == nil {
			kill = true
		}
	}
	if _, err := os.Stat(cfg.DBPath); err != nil {
		if os.IsNotExist(err) {
			return paper.StatusOf(nil, "paper", kill, 0), nil
		}
		return paper.Status{}, err
	}
	store, err := paper.OpenStore(cfg.DBPath)
	if err != nil {
		return paper.Status{}, err
	}
	defer store.Close()
	b, _, ok, err := store.Load()
	if err != nil {
		return paper.Status{}, err
	}
	spent := 0.0
	if ok {
		day := time.Now().UTC().Truncate(24 * time.Hour)
		spent, err = store.SpentSince(day)
		if err != nil {
			return paper.Status{}, err
		}
	}
	if !ok {
		return paper.StatusOf(nil, "paper", kill, spent), nil
	}
	if kill {
		b.Killed = true
	}
	return paper.StatusOf(b, "paper", kill, spent), nil
}

func cmdKill(args []string, on bool) error {
	fs := flag.NewFlagSet("kill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	configPath := fs.String("config", "", "path to paper.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	if on {
		if err := os.MkdirAll(dirOf(cfg.KillFile), 0o755); err != nil && dirOf(cfg.KillFile) != "." {
			return err
		}
		if err := os.WriteFile(cfg.KillFile, []byte("kill\n"), 0o644); err != nil {
			return err
		}
	} else if cfg.KillFile != "" {
		if err := os.Remove(cfg.KillFile); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if _, err := os.Stat(cfg.DBPath); err == nil {
		store, err := paper.OpenStore(cfg.DBPath)
		if err != nil {
			return err
		}
		defer store.Close()
		if _, _, ok, err := store.Load(); err != nil {
			return err
		} else if ok {
			if err := store.SetKilled(on); err != nil {
				return err
			}
		}
	}
	statusArgs := []string{}
	if *configPath != "" {
		statusArgs = append(statusArgs, "--config", *configPath)
	}
	if cfg.DBPath != "" {
		statusArgs = append(statusArgs, "--db", cfg.DBPath)
	}
	return cmdStatus(statusArgs)
}

func cmdPaper(args []string) error {
	fs := flag.NewFlagSet("paper", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	configPath := fs.String("config", "", "path to paper.json")
	once := fs.Bool("once", false, "process at most one new closed bar, then exit")
	debate := fs.Bool("debate", false, "opt into multi-model debate when a rules trigger fires")
	mode := fs.String("mode", "", "rules, llm, debate, or replay")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	if *mode != "" {
		cfg.DecisionMode = *mode
	}
	if *debate {
		cfg.DecisionMode = "debate"
	}
	return runPaper(context.Background(), cfg, *once)
}

func runPaper(ctx context.Context, cfg Config, once bool) error {
	g, err := buildGate(cfg)
	if err != nil {
		return err
	}
	store, err := paper.OpenStore(cfg.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()
	broker, state, ok, err := store.Load()
	if err != nil {
		return err
	}
	if !ok {
		broker = paper.NewBroker(cfg.InitialEquity, cfg.FeeBps, cfg.SlippageBps)
		state = paper.SessionState{
			Regimes:  map[string]string{},
			Pending:  map[string]paper.Pending{},
			LastBars: map[string]int64{},
		}
	}
	if g != nil && g.Budget != nil {
		spent, err := store.SpentSince(time.Now().UTC().Truncate(24 * time.Hour))
		if err != nil {
			return err
		}
		g.Budget.SetSpent(spent)
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		fmt.Fprintf(os.Stderr, "paper tick starting at %s interval=%s\n", time.Now().UTC().Format(time.RFC3339), cfg.Interval)
		if err := paperOnce(ctx, cfg, store, broker, &state, g); err != nil {
			return err
		}
		st := paper.StatusOf(broker, "paper", killSet(cfg.KillFile), 0)
		if g != nil && g.Budget != nil {
			if err := store.AddCosts(toCostRows(g.Budget.Drain())); err != nil {
				return err
			}
			day := time.Now().UTC().Truncate(24 * time.Hour)
			if spent, err := store.SpentSince(day); err == nil {
				st.LLMCostTodayUSD = spent
			}
		}
		if err := writeJSON(os.Stdout, st); err != nil {
			return err
		}
		if once {
			return nil
		}
		step, err := feed.IntervalMS(cfg.Interval)
		if err != nil {
			step = 3_600_000
		}
		wake := nextBarDeadline(time.Now().UTC(), time.Duration(step)*time.Millisecond)
		fmt.Fprintf(os.Stderr, "paper tick done at %s; next decision at %s\n", time.Now().UTC().Format(time.RFC3339), wake.Format(time.RFC3339))
		if err := sleepUntilNext(ctx, cfg.Interval); err != nil {
			return nil
		}
	}
}

func paperOnce(ctx context.Context, cfg Config, store *paper.Store, broker *paper.Broker, state *paper.SessionState, g *gate.Gate) error {
	if killSet(cfg.KillFile) {
		broker.Killed = true
	}
	series := map[string]rules.Series{}
	funding := map[string][]feed.Funding{}
	var newest int64
	var loadFailed []string
	for _, sym := range cfg.Symbols {
		limit := 400
		cs, src, err := feed.LoadRecent(ctx, sym, cfg.Interval, limit, nil, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "paper %s load failed this tick (%v); last_bars kept, retry next tick\n", sym, err)
			loadFailed = append(loadFailed, sym)
			continue
		}
		closed, _ := feed.SplitForming(cs, time.Now().UTC())
		if len(closed) == 0 {
			fmt.Fprintf(os.Stderr, "paper %s no closed candles from %s this tick; last_bars kept, retry next tick\n", sym, src)
			loadFailed = append(loadFailed, sym)
			continue
		}
		fmt.Fprintf(os.Stderr, "paper %s %d closed bars via %s\n", sym, len(closed), src)
		series[sym] = rules.Prepare(closed, cfg.params())
		if ts := closed[len(closed)-1].OpenTime; ts > newest {
			newest = ts
		}
		if _, ok := state.LastBars[sym]; !ok {
			state.LastBars[sym] = closed[len(closed)-1].OpenTime
			fmt.Fprintf(os.Stderr, "paper %s anchored at %s; the next closed bar is the first decision\n", sym, time.UnixMilli(state.LastBars[sym]).UTC().Format(time.RFC3339))
		}
		start := closed[0].OpenTime
		hist, err := feed.LoadHistory(ctx, feed.HistoryRequest{
			Symbol:   sym,
			Interval: cfg.Interval,
			Start:    time.UnixMilli(start).UTC(),
			End:      time.Now().UTC(),
			CacheDir: cfg.CacheDir,
			Progress: func(m string) { fmt.Fprintln(os.Stderr, m) },
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: %s funding unavailable (%v); funding on this step is 0\n", sym, err)
			continue
		}
		funding[sym] = hist.Funding
	}
	if len(series) == 0 {
		return fmt.Errorf("no symbols loaded this tick: %s", strings.Join(loadFailed, ","))
	}
	sess := &sim.Session{
		Broker:      broker,
		Params:      cfg.params(),
		Limits:      cfg.limits(),
		Gate:        g,
		Regimes:     state.Regimes,
		Pending:     state.Pending,
		KillFile:    cfg.KillFile,
		LastBars:    state.LastBars,
		DecisionLog: os.Stderr,
	}
	if err := sess.Run(ctx, sim.RunInput{
		Series:  series,
		Funding: funding,
		FromMS:  0,
		ToMS:    newest,
		Flatten: false,
	}); err != nil {
		return err
	}
	state.Regimes = sess.Regimes
	state.Pending = sess.Pending
	state.LastBars = sess.LastBars
	broker.UpdatedAt = time.Now().UTC()
	return store.Save(broker, *state)
}

func cmdBacktest(args []string) error {
	fs := flag.NewFlagSet("backtest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	configPath := fs.String("config", "", "path to paper.json")
	fromS := fs.String("from", "", "UTC start date YYYY-MM-DD")
	toS := fs.String("to", "", "UTC end date YYYY-MM-DD")
	symbols := fs.String("symbols", "", "comma-separated symbols")
	mode := fs.String("mode", "", "rules, llm, debate, or replay")
	walk := fs.Bool("walk-forward", false, "also run a walk-forward out-of-sample test")
	trainDays := fs.Int("train-days", 180, "walk-forward train window")
	testDays := fs.Int("test-days", 60, "walk-forward test window")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	if *symbols != "" {
		cfg.Symbols = splitCSV(*symbols)
	}
	if *mode != "" {
		cfg.DecisionMode = *mode
	}
	if cfg.DecisionMode == "" {
		cfg.DecisionMode = "rules"
	}
	from, to := defaultBacktestWindow(time.Now())
	if *fromS != "" {
		from, err = parseDay(*fromS, false)
		if err != nil {
			return err
		}
	}
	if *toS != "" {
		to, err = parseDay(*toS, true)
		if err != nil {
			return err
		}
	}
	g, err := buildGate(cfg)
	if err != nil {
		return err
	}
	ctx := context.Background()
	loaded := map[string]feed.History{}
	candles := map[string][]feed.Candle{}
	funding := map[string][]feed.Funding{}
	warmup := from.Add(-15 * 24 * time.Hour)
	for _, sym := range cfg.Symbols {
		hist, err := feed.LoadHistory(ctx, feed.HistoryRequest{
			Symbol:   sym,
			Interval: cfg.Interval,
			Start:    warmup,
			End:      to,
			CacheDir: cfg.CacheDir,
			Progress: func(m string) { fmt.Fprintln(os.Stderr, m) },
		})
		if err != nil {
			return err
		}
		loaded[sym] = hist
		candles[sym] = hist.Candles
		funding[sym] = hist.Funding
		fmt.Fprintf(os.Stderr, "%s %d bars source %s funding %s (%d)\n", sym, len(hist.Candles), hist.CandleSource, hist.FundingSource, len(hist.Funding))
	}

	type envelope struct {
		Runs        []sim.Report           `json:"runs"`
		WalkForward *sim.WalkForwardResult `json:"walk_forward,omitempty"`
		Notes       []string               `json:"notes"`
	}
	env := envelope{
		Notes: []string{
			"Fees are taker bps per side and slippage is adverse bps. Funding uses the print while a position is open.",
			"Signals fill at the next bar open. Stops are pessimistic when a bar touches both stop and target.",
			"Open positions are flattened at the final close so net PnL includes exit costs.",
			"Sharpe uses bar equity returns with no risk-free rate. Buy-and-hold is unlevered and fee-free.",
			"LLM calls in rules mode: 0. Debate and llm modes stay behind the trigger and the daily budget.",
		},
	}
	params := cfg.params()
	var sets [][]string
	for _, sym := range cfg.Symbols {
		sets = append(sets, []string{sym})
	}
	if len(cfg.Symbols) > 1 {
		sets = append(sets, append([]string{}, cfg.Symbols...))
	}
	for _, set := range sets {
		rep, err := runSet(ctx, cfg, g, params, set, candles, funding, loaded, from.UnixMilli(), to.UnixMilli())
		if err != nil {
			return err
		}
		env.Runs = append(env.Runs, rep)
	}
	if *walk {
		series := map[string]rules.Series{}
		for _, sym := range cfg.Symbols {
			series[sym] = rules.Prepare(candles[sym], params)
		}
		wf, err := sim.WalkForward(ctx, series, funding, candles, from.UnixMilli(), to.UnixMilli(), cfg.InitialEquity, cfg.FeeBps, cfg.SlippageBps, cfg.limits(), params, cfg.Interval, *trainDays, *testDays)
		if err != nil {
			return err
		}
		env.WalkForward = wf
	}
	return writeJSON(os.Stdout, env)
}

func runSet(ctx context.Context, cfg Config, g *gate.Gate, params rules.Params, symbols []string, candles map[string][]feed.Candle, funding map[string][]feed.Funding, loaded map[string]feed.History, from, to int64) (sim.Report, error) {
	subC := map[string][]feed.Candle{}
	subF := map[string][]feed.Funding{}
	series := map[string]rules.Series{}
	var sources []string
	var fundSources []string
	fundN := 0
	for _, sym := range symbols {
		subC[sym] = candles[sym]
		subF[sym] = funding[sym]
		series[sym] = rules.Prepare(candles[sym], params)
		sources = append(sources, sym+"="+loaded[sym].CandleSource)
		fundSources = append(fundSources, sym+"="+loaded[sym].FundingSource)
		fundN += len(funding[sym])
	}
	var gateCopy *gate.Gate
	if g != nil && cfg.DecisionMode != "rules" {
		gateCopy = g
	}
	sess := &sim.Session{
		Broker: paper.NewBroker(cfg.InitialEquity, cfg.FeeBps, cfg.SlippageBps),
		Params: params,
		Limits: cfg.limits(),
		Gate:   gateCopy,
	}
	if err := sess.Run(ctx, sim.RunInput{Series: series, Funding: subF, FromMS: from, ToMS: to, Flatten: true}); err != nil {
		return sim.Report{}, err
	}
	label := strings.Join(symbols, "+")
	rep := sess.Report(label, cfg.Interval, cfg.DecisionMode, from, to, subC)
	rep.DataSource = strings.Join(sources, "; ")
	rep.FundingSource = strings.Join(fundSources, "; ")
	rep.FundingPoints = fundN
	return rep, nil
}

func buildGate(cfg Config) (*gate.Gate, error) {
	mode := cfg.DecisionMode
	if mode == "" || mode == "rules" {
		return &gate.Gate{Mode: gate.ModeRules, Budget: gate.NewBudget(cfg.LLMDailyBudgetUSD, cfg.LLMCostPerCallUSD)}, nil
	}
	g := &gate.Gate{
		Mode:   mode,
		Budget: gate.NewBudget(cfg.LLMDailyBudgetUSD, cfg.LLMCostPerCallUSD),
		Cache:  gate.NewCache(),
		Limits: cfg.limits(),
	}
	if mode == gate.ModeReplay {
		return g, nil
	}
	key := os.Getenv("OPENROUTER_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("decision mode %s needs OPENROUTER_API_KEY; rules mode does not", mode)
	}
	models := cfg.Models
	if len(models) == 0 && cfg.Model != "" {
		models = []string{cfg.Model}
	}
	if mode == gate.ModeDebate && len(models) < 2 {
		return nil, fmt.Errorf("debate mode needs at least two models in paper.json")
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("no model configured")
	}
	for _, m := range models {
		g.Clients = append(g.Clients, mcp.NewOpenRouterClient(key, m))
	}
	return g, nil
}

func toCostRows(evs []gate.CostEvent) []paper.CostRow {
	out := make([]paper.CostRow, 0, len(evs))
	for _, ev := range evs {
		out = append(out, paper.CostRow{
			TS: ev.TS, USD: ev.USD, Symbol: ev.Symbol, Reason: ev.Reason, Model: ev.Model, Cached: ev.Cached, Called: ev.Called,
		})
	}
	return out
}

// nextBarDeadline is 5s after the next interval close, so recent klines can settle.
func nextBarDeadline(now time.Time, step time.Duration) time.Time {
	now = now.UTC()
	return now.Truncate(step).Add(step).Add(5 * time.Second)
}

func sleepUntilNext(ctx context.Context, interval string) error {
	stepMS, err := feed.IntervalMS(interval)
	if err != nil {
		stepMS = 3_600_000
	}
	step := time.Duration(stepMS) * time.Millisecond
	// Cap each wait so a paused or restored box still notices a bar that
	// closed while the process was frozen. A single long Timer can miss that.
	const poll = 60 * time.Second
	for {
		now := time.Now().UTC()
		next := nextBarDeadline(now, step)
		d := time.Until(next)
		if d <= 0 {
			return nil
		}
		if d > poll {
			d = poll
		}
		timer := time.NewTimer(d)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, strings.ToUpper(p))
		}
	}
	return out
}

func killSet(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func dirOf(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "."
	}
	return path[:i]
}
