package grokdesk

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WriteUISnapshot builds a read-only grokdesk-ui snapshot from the runner's on-disk state
// (live-status.json, live-state.json, live-orders.jsonl). It never reads .env or keys.
func WriteUISnapshot(c *Config) ([]byte, error) {
	ops := c.OpsDir
	var st LiveStatus
	if b, err := os.ReadFile(filepath.Join(ops, "state", "live-status.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	var ls liveState
	if b, err := os.ReadFile(filepath.Join(ops, "state", "live-state.json")); err == nil {
		_ = json.Unmarshal(b, &ls)
	}
	if ls.Ours == nil {
		ls.Ours = map[string]*LivePos{}
	}
	if st.Positions == nil {
		st.Positions = ls.Ours
	}
	env := "testnet"
	if v := os.Getenv("BINANCE_ENV"); v == "live" || v == "testnet" {
		env = v
	} else if ls.Env != "" {
		env = ls.Env
	}
	mode := st.Mode
	if mode == "" {
		if os.Getenv("DRY_RUN") == "0" {
			if env == "live" {
				mode = "LIVE"
			} else {
				mode = "TESTNET"
			}
		} else {
			mode = "DRY_RUN"
		}
	}
	label := "REAL: H+F mirror + strict 2x (testnet)"
	if env == "live" {
		label = "REAL: H+F mirror + strict 2x (LIVE)"
	}

	capital := st.Capital
	if capital <= 0 {
		capital = c.Live.CapitalCapUSDT
		if capital <= 0 {
			capital = LiveHardCapitalCapUSDT
		}
	}
	eq := st.RunnerEquity
	if eq == 0 && mode == "DRY_RUN" {
		eq = st.PaperEquity
	}
	if eq == 0 {
		eq = capital
	}

	trips := readRoundTrips(filepath.Join(ops, "logs", "live-orders.jsonl"))
	var realized, fees float64
	wins := 0
	trades := make([]map[string]any, 0, len(trips))
	for _, t := range trips {
		realized += t.Net
		fees += t.Fees
		if t.Net > 0 {
			wins++
		}
		trades = append(trades, map[string]any{
			"symbol": t.Symbol, "side": t.Side, "qty": t.Qty, "entry": t.Entry, "exit": t.Exit,
			"open_time": t.OpenMS, "close_time": t.CloseMS, "net_pnl": t.Net, "fees": t.Fees, "reason": t.Reason,
		})
	}
	unreal := 0.0
	positions := []map[string]any{}
	for sym, p := range st.Positions {
		if p == nil {
			continue
		}
		positions = append(positions, map[string]any{
			"symbol": sym, "side": p.Side, "qty": p.Qty, "entry": p.Entry, "mark": p.Entry,
			"leverage": p.Lev, "notional": p.Qty * p.Entry, "stop": p.Stop, "take": p.Take,
			"open_time": p.OpenedMS, "reason": "live",
		})
	}
	sort.Slice(positions, func(i, j int) bool {
		return positions[i]["symbol"].(string) < positions[j]["symbol"].(string)
	})

	killFile := false
	if _, err := os.Stat(c.KillFile); err == nil {
		killFile = true
	}
	stopped := st.Stopped != ""
	winRate := 0.0
	if len(trips) > 0 {
		winRate = 100 * float64(wins) / float64(len(trips))
	}
	startedMS := ls.StartedMS
	if startedMS == 0 {
		startedMS = cStartedMS(ops)
	}
	gen := time.Now().UTC()
	curve := []map[string]any{{"t": startedMS, "equity": round(capital, 4)}}
	run := capital
	for _, t := range trips {
		run += t.Net
		if t.CloseMS > 0 {
			curve = append(curve, map[string]any{"t": t.CloseMS, "equity": round(run, 4)})
		}
	}
	curve = append(curve, map[string]any{"t": gen.UnixMilli(), "equity": round(eq, 4)})
	rcurve := []map[string]any{{"t": startedMS, "equity": round(capital, 4)}}
	run = capital
	for _, t := range trips {
		run += t.Net
		if t.CloseMS > 0 {
			rcurve = append(rcurve, map[string]any{"t": t.CloseMS, "equity": round(run, 4)})
		}
	}

	acct := map[string]any{
		"equity": round(eq, 4), "ledger_equity": round(eq, 4), "initial_equity": capital,
		"realized_pnl": round(realized, 4), "unrealized_pnl": round(unreal, 4),
		"net_pnl": round(eq-capital, 4), "net_pnl_pct": round(100*(eq/capital-1), 4),
		"fees_paid": round(fees, 4), "open_positions": len(positions), "closed_trades": len(trips),
		"wins": wins, "losses": len(trips) - wins, "win_rate_pct": round(winRate, 1),
		"peak_equity": max(capital, eq), "drawdown_pct": 0, "killed": stopped || killFile,
		"target_equity": 2 * capital,
	}
	if capital > 0 && eq < capital {
		acct["drawdown_pct"] = round(100*(1-eq/capital), 2)
	}
	status := map[string]any{
		"ledger": "ok", "killed": stopped || killFile, "kill_file": killFile,
		"halted": stopped, "live_mode": mode, "binance_env": env, "stopped": st.Stopped,
		"last_error": st.LastError, "orders_sent": st.OrdersSent, "would_be_orders": st.WouldBeOrders,
		"desk_stale": false,
	}
	if st.At != "" {
		status["ledger_updated_at"] = st.At
		if t, err := time.Parse(time.RFC3339, st.At); err == nil {
			status["last_cycle"] = st.At
			status["last_cycle_age_sec"] = int64(time.Since(t).Seconds())
		}
	}
	scans := readLastScans(lastScansPath(ops))
	status["last_scans"] = scans
	status["cycle_minutes"] = 1
	if len(scans) > 0 {
		status["last_scan_at"] = scans[len(scans)-1].At
	}
	out := map[string]any{
		"generated_at":    gen.Format(time.RFC3339),
		"desk":            c.Name,
		"label":           label,
		"kind":            "live",
		"live_mode":       mode,
		"binance_env":     env,
		"paper_only":      false,
		"read_only":       true,
		"ops_dir":         ops,
		"account":         acct,
		"status":          status,
		"positions":       positions,
		"trades":          trades,
		"equity_curve":    curve,
		"realized_curve":  rcurve,
		"pending_entries": []any{},
		"settings":        map[string]any{"capital_usdt": capital, "kill_equity_usdt": st.KillEquity, "max_leverage": c.Live.MaxLeverage, "margin_budget_usdt": st.MarginBudget, "used_margin_usdt": st.UsedMargin, "free_margin_usdt": st.FreeMargin, "free_margin_pct": st.FreeMarginPct},
		"hard_caps":       c.Caps,
		"marks":           map[string]any{},
	}
	return json.MarshalIndent(out, "", "  ")
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func cStartedMS(ops string) int64 {
	if fi, err := os.Stat(filepath.Join(ops, "state", "live-state.json")); err == nil {
		return fi.ModTime().UTC().UnixMilli()
	}
	return time.Now().UTC().UnixMilli()
}

type roundTrip struct {
	Symbol  string
	Side    string
	Qty     float64
	Entry   float64
	Exit    float64
	OpenMS  int64
	CloseMS int64
	Net     float64
	Fees    float64
	Reason  string
}

func readRoundTrips(path string) []roundTrip {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []roundTrip
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev map[string]any
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if ev["event"] != "round_trip" {
			continue
		}
		t, _ := time.Parse(time.RFC3339, str(ev["at"]))
		rt := roundTrip{
			Symbol: str(ev["symbol"]), Side: str(ev["side"]), Reason: str(ev["reason"]),
			Entry: num(ev["entry_avg"]), Exit: num(ev["exit_avg"]),
			Net: num(ev["net"]), Fees: num(ev["fees"]),
			CloseMS: t.UnixMilli(),
		}
		if rt.CloseMS < 0 {
			rt.CloseMS = 0
		}
		out = append(out, rt)
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case json.Number:
		f, _ := x.Float64()
		return f
	}
	return 0
}
