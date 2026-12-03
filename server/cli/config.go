package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"auto-trader-ahh/paper"
	"auto-trader-ahh/rules"
)

// Config is the paper-mode file. Secrets stay in the environment.
type Config struct {
	Symbols           []string `json:"symbols"`
	Interval          string   `json:"interval"`
	InitialEquity     float64  `json:"initial_equity"`
	Leverage          int      `json:"leverage"`
	MaxLeverage       int      `json:"max_leverage"`
	FeeBps            float64  `json:"fee_bps"`
	SlippageBps       float64  `json:"slippage_bps"`
	MaxPositionPct    float64  `json:"max_position_pct"`
	MaxOpenPositions  int      `json:"max_open_positions"`
	DailyLossPct      float64  `json:"daily_loss_pct"`
	MinRiskReward     float64  `json:"min_risk_reward"`
	MinNotional       float64  `json:"min_notional"`
	DecisionMode      string   `json:"decision_mode"`
	LLMDailyBudgetUSD float64  `json:"llm_daily_budget_usd"`
	LLMCostPerCallUSD float64  `json:"llm_cost_per_call_usd"`
	Model             string   `json:"model"`
	Models            []string `json:"models"`
	DBPath            string   `json:"db_path"`
	CacheDir          string   `json:"cache_dir"`
	KillFile          string   `json:"kill_file"`
	EMAFast           int      `json:"ema_fast"`
	EMASlow           int      `json:"ema_slow"`
	ADXMin            float64  `json:"adx_min"`
	ATRStopMult       float64  `json:"atr_stop_mult"`
	ATRTakeMult       float64  `json:"atr_take_mult"`
	PositionPct       float64  `json:"position_pct"`
	RSILong           float64  `json:"rsi_long_reclaim"`
	RSIShort          float64  `json:"rsi_short_reclaim"`
}

// DefaultConfig is the safe paper profile: rules only, no exchange keys.
func DefaultConfig() Config {
	return Config{
		Symbols:           []string{"BTCUSDT", "ETHUSDT"},
		Interval:          "1h",
		InitialEquity:     10000,
		Leverage:          2,
		MaxLeverage:       3,
		FeeBps:            4,
		SlippageBps:       5,
		MaxPositionPct:    25,
		MaxOpenPositions:  2,
		DailyLossPct:      3,
		MinRiskReward:     1.5,
		MinNotional:       10,
		DecisionMode:      "rules",
		LLMDailyBudgetUSD: 0.50,
		LLMCostPerCallUSD: 0.01,
		Model:             "deepseek/deepseek-chat",
		DBPath:            "data/paper.db",
		CacheDir:          "data/cache",
		KillFile:          "data/KILL",
		EMAFast:           20,
		EMASlow:           50,
		ADXMin:            22,
		ATRStopMult:       2,
		ATRTakeMult:       4,
		PositionPct:       25,
	}
}

func (c Config) limits() paper.Limits {
	return paper.Limits{
		MaxPositionPct:   c.MaxPositionPct,
		MaxOpenPositions: c.MaxOpenPositions,
		DailyLossPct:     c.DailyLossPct,
		MaxLeverage:      c.MaxLeverage,
		MinRiskReward:    c.MinRiskReward,
		MinNotional:      c.MinNotional,
	}.Normalized()
}

func (c Config) params() rules.Params {
	return (rules.Params{
		EMAFast:     c.EMAFast,
		EMASlow:     c.EMASlow,
		ADXMin:      c.ADXMin,
		ATRStopMult: c.ATRStopMult,
		ATRTakeMult: c.ATRTakeMult,
		RSILong:     c.RSILong,
		RSIShort:    c.RSIShort,
		Leverage:    c.Leverage,
		PositionPct: c.PositionPct,
	}).Normalize()
}

func loadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		if _, err := os.Stat("paper.json"); err == nil {
			path = "paper.json"
		}
	}
	if path == "" {
		return cfg, nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	if err := json.Unmarshal(body, &cfg); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	if cfg.Interval == "" {
		cfg.Interval = "1h"
	}
	if len(cfg.Symbols) == 0 {
		cfg.Symbols = []string{"BTCUSDT", "ETHUSDT"}
	}
	if cfg.DBPath == "" {
		cfg.DBPath = "data/paper.db"
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = "data/cache"
	}
	if cfg.KillFile == "" {
		cfg.KillFile = "data/KILL"
	}
	if cfg.DecisionMode == "" {
		cfg.DecisionMode = "rules"
	}
	if cfg.InitialEquity <= 0 {
		cfg.InitialEquity = 10000
	}
	if abs, err := filepath.Abs(path); err == nil {
		root := filepath.Dir(abs)
		resolve := func(p string) string {
			if p == "" || filepath.IsAbs(p) {
				return p
			}
			return filepath.Join(root, p)
		}
		cfg.DBPath = resolve(cfg.DBPath)
		cfg.CacheDir = resolve(cfg.CacheDir)
		cfg.KillFile = resolve(cfg.KillFile)
	}
	return cfg, nil
}

func parseDay(s string, end bool) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("date %q: use YYYY-MM-DD", s)
	}
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if end {
		return t.Add(24*time.Hour - time.Millisecond), nil
	}
	return t, nil
}

// defaultBacktestWindow is the previous 24 complete months, ending last month.
func defaultBacktestWindow(now time.Time) (time.Time, time.Time) {
	now = now.UTC()
	endMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Add(-time.Millisecond)
	start := time.Date(endMonth.Year(), endMonth.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(-1, -11, 0)
	return start, endMonth
}
