// Package grokdesk is a paper desk whose decision-maker is an external agent.
// Each cycle it writes a request file with market data and reads decisions
// from a file. It never talks to an LLM API and never holds exchange keys.
package grokdesk

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StrategyFile is the subset of Palm's exported strategy that this desk reads.
type StrategyFile struct {
	Config struct {
		CoinSource struct {
			SourceType  string   `json:"source_type"`
			StaticCoins []string `json:"static_coins"`
		} `json:"coin_source"`
		Indicators struct {
			PrimaryTimeframe      string `json:"primary_timeframe"`
			KlineCount            int    `json:"kline_count"`
			EMAPeriods            []int  `json:"ema_periods"`
			RSIPeriod             int    `json:"rsi_period"`
			ATRPeriod             int    `json:"atr_period"`
			MACDFast              int    `json:"macd_fast"`
			MACDSlow              int    `json:"macd_slow"`
			MACDSignal            int    `json:"macd_signal"`
			EnableMultiTF         bool   `json:"enable_multi_tf"`
			ConfirmationTimeframe string `json:"confirmation_timeframe"`
		} `json:"indicators"`
		RiskControl     RiskControl `json:"risk_control"`
		CustomPrompt    string      `json:"custom_prompt"`
		TradingInterval int         `json:"trading_interval"`
		SmartFindMins   int         `json:"smart_find_refresh_mins"`
		SmartFindOI     bool        `json:"smart_find_use_oi"`
	} `json:"config"`
}

// RiskControl lists the risk_control keys the desk maps. Everything else in the file is ignored.
type RiskControl struct {
	MaxPositions               int     `json:"max_positions"`
	MaxLeverage                int     `json:"max_leverage"`
	MaxPositionPercent         float64 `json:"max_position_percent"`
	MinPositionUSD             float64 `json:"min_position_usd"`
	MinConfidence              float64 `json:"min_confidence"`
	MinRiskRewardRatio         float64 `json:"min_risk_reward_ratio"`
	HighConfidenceCloseThr     float64 `json:"high_confidence_close_threshold"`
	MinTPPercent               float64 `json:"min_tp_percent"`
	MinSLPercent               float64 `json:"min_sl_percent"`
	MaxSLPercent               float64 `json:"max_sl_percent"`
	EnableNoiseZone            bool    `json:"enable_noise_zone_protection"`
	NoiseLower                 float64 `json:"noise_zone_lower_bound"`
	NoiseUpper                 float64 `json:"noise_zone_upper_bound"`
	MinHoldBeforeClose         float64 `json:"min_hold_before_close"`
	MaxDailyLossPct            float64 `json:"max_daily_loss_pct"`
	MaxDrawdownPct             float64 `json:"max_drawdown_pct"`
	StopTradingMins            int     `json:"stop_trading_mins"`
	ClosePositionsOnDailyLoss  bool    `json:"close_positions_on_daily_loss"`
	DrawdownCloseThreshold     float64 `json:"drawdown_close_threshold"`
	MinProfitForDrawdown       float64 `json:"min_profit_for_drawdown"`
	EnableEmergencyShutdown    bool    `json:"enable_emergency_shutdown"`
	EmergencyMinBalance        float64 `json:"emergency_min_balance"`
	EnableTrailingStop         bool    `json:"enable_trailing_stop"`
	TrailingActivatePct        float64 `json:"trailing_stop_activate_pct"`
	TrailingDistancePct        float64 `json:"trailing_stop_distance_pct"`
	EnableGuaranteedProfit     bool    `json:"enable_guaranteed_profit"`
	GuaranteedActivatePct      float64 `json:"guaranteed_profit_activate_pct"`
	GuaranteedMinProfitPct     float64 `json:"guaranteed_min_profit_pct"`
	EnableMaxHold              bool    `json:"enable_max_hold_duration"`
	MaxHoldMins                float64 `json:"max_hold_duration_mins"`
	EnableSignalConfirmation   bool    `json:"enable_signal_confirmation"`
	SignalConfirmationDelaySec int     `json:"signal_confirmation_delay_sec"`
	HighConfidenceThreshold    float64 `json:"high_confidence_threshold"`
	PriceStabilityCheckPct     float64 `json:"price_stability_check_pct"`
	EnableEntrySafetyChecks    bool    `json:"enable_entry_safety_checks"`
	MinEMASpreadPct            float64 `json:"min_ema_spread_pct"`
	MinVolumeRatioPct          float64 `json:"min_volume_ratio_pct"`
	MaxWickRejectionCount      int     `json:"max_wick_rejection_count"`
	ResistanceSupportPct       float64 `json:"resistance_support_pct"`
}

// Caps are hard limits the decider cannot raise.
type Caps struct {
	MaxLeverage        int     `json:"max_leverage"`
	MaxPositionPct     float64 `json:"max_position_pct"`
	MaxPositions       int     `json:"max_positions"`
	MaxRiskPerTradePct float64 `json:"max_risk_per_trade_pct"`
	DailyLossPct       float64 `json:"daily_loss_pct"`
	MaxDrawdownPct     float64 `json:"max_drawdown_pct"`
	MinSLPctFloor      float64 `json:"min_sl_pct_floor"`
	MaxTPPct           float64 `json:"max_tp_pct"`
	MaxDecisionTTLMins int     `json:"max_decision_ttl_mins"`
}

// ScannerConfig mirrors Palm's smart_find: OI-aware ranking of volatile USDT perps.
type ScannerConfig struct {
	Enabled     bool `json:"enabled"`
	RefreshMins int  `json:"refresh_mins"`
	// RerankMins > 0 re-ranks the scanner at every cycle that is at least RerankMins old (one ticker call), so a coin that
	// just crossed the 24h volume / range cut is judged within one cycle instead of waiting for the next 15m close
	// (entry-gap fix, SOMI 2026-12-08). 0 keeps the old schedule (15m close + 5m, else RefreshMins).
	RerankMins       int      `json:"rerank_mins,omitempty"`
	TopN             int      `json:"top_n"`
	OIPrefilter      int      `json:"oi_prefilter"`
	MinQuoteVolUSD   float64  `json:"min_quote_volume_usd"`
	SeedRankLimit    int      `json:"seed_rank_limit"`
	ExcludeSymbols   []string `json:"exclude_symbols"`
	MaxRequestSymbol int      `json:"max_request_symbols"`
	// ScoreMode "plain": rank by 0.5*range24 + 0.3*|chg24| + 3*log10(qv24/1e6), no clamps and no OI (matches the backtest universe).
	ScoreMode string `json:"score_mode"`
	// OrderExchangeOnly: when the runner has an order exchange with fewer coins (testnet), rank only
	// coins tradable there. Off keeps the full production ranking (same coins as the paper desk).
	OrderExchangeOnly bool `json:"order_exchange_only,omitempty"`
}

// Config is the desk file (desk.json).
type Config struct {
	Name               string        `json:"name"`
	StrategyFile       string        `json:"strategy_file"`
	OpsDir             string        `json:"ops_dir"`
	DBPath             string        `json:"db_path"`
	KillFile           string        `json:"kill_file"`
	InitialEquity      float64       `json:"initial_equity"`
	FeeBps             float64       `json:"fee_bps"`
	SlippageBps        float64       `json:"slippage_bps"`
	Seeds              []string      `json:"seeds"`
	CycleMinutes       int           `json:"cycle_minutes"`
	CycleDelaySec      int           `json:"cycle_delay_sec"`
	DecisionTTLMins    int           `json:"decision_ttl_mins"`
	AcceptPrevRequests int           `json:"accept_prev_requests"`
	MinLiquidityUSD    float64       `json:"min_liquidity_usd"`
	BaseURL            string        `json:"base_url"`
	Scanner            ScannerConfig `json:"scanner"`
	Rules              RulesConfig   `json:"rules"`
	Caps               Caps          `json:"caps"`
	Live               LiveConfig    `json:"live"`
	Mirror             MirrorConfig  `json:"mirror"`
	Realism            RealismConfig `json:"realism"`
	// SettingsDefaults overrides the settings derived from the strategy file (same keys as Settings).
	SettingsDefaults map[string]json.RawMessage `json:"settings_defaults"`

	Strategy StrategyFile `json:"-"`
}

func (c *Config) path(parts ...string) string {
	return filepath.Join(append([]string{c.OpsDir}, parts...)...)
}

// LoadConfig reads desk.json, then the strategy file it points to, and fills defaults.
func LoadConfig(path string) (*Config, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &Config{}
	if err := json.Unmarshal(body, cfg); err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	if cfg.OpsDir == "" {
		cfg.OpsDir = dir
	}
	if cfg.StrategyFile != "" {
		if !filepath.IsAbs(cfg.StrategyFile) {
			cfg.StrategyFile = filepath.Join(dir, cfg.StrategyFile)
		}
		sb, err := os.ReadFile(cfg.StrategyFile)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(sb, &cfg.Strategy); err != nil {
			return nil, fmt.Errorf("strategy %s: %w", cfg.StrategyFile, err)
		}
	}
	if cfg.Name == "" {
		cfg.Name = "grok"
	}
	rel := func(p, def string) string {
		if p == "" {
			p = def
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(cfg.OpsDir, p)
		}
		return p
	}
	cfg.DBPath = rel(cfg.DBPath, "state/paper-grok.db")
	cfg.KillFile = rel(cfg.KillFile, "state/KILL")
	def := func(v *float64, d float64) {
		if *v <= 0 {
			*v = d
		}
	}
	defI := func(v *int, d int) {
		if *v <= 0 {
			*v = d
		}
	}
	def(&cfg.InitialEquity, 1000)
	def(&cfg.FeeBps, 4)
	def(&cfg.SlippageBps, 8)
	defI(&cfg.CycleMinutes, 5)
	defI(&cfg.CycleDelaySec, 8)
	defI(&cfg.DecisionTTLMins, 12)
	def(&cfg.MinLiquidityUSD, 3_000_000)
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://www.binance.com"
	}
	if cfg.AcceptPrevRequests < 0 {
		cfg.AcceptPrevRequests = 0
	}
	if len(cfg.Seeds) == 0 {
		cfg.Seeds = cfg.Strategy.Config.CoinSource.StaticCoins
	}
	for i := range cfg.Seeds {
		cfg.Seeds[i] = strings.ToUpper(strings.TrimSpace(cfg.Seeds[i]))
	}
	sc := &cfg.Scanner
	defI(&sc.RefreshMins, orInt(cfg.Strategy.Config.SmartFindMins, 60))
	defI(&sc.TopN, 10)
	defI(&sc.OIPrefilter, 30)
	def(&sc.MinQuoteVolUSD, 10_000_000)
	defI(&sc.SeedRankLimit, 30)
	defI(&sc.MaxRequestSymbol, 18)
	rc := &cfg.Rules
	if rc.Name == "" {
		rc.Name = "wick_combo"
	}
	def(&rc.RiskPct, 2.5)
	def(&rc.MaxMarginPct, 20)
	defI(&rc.MinBars, 220)
	defI(&rc.TopN, sc.TopN)
	for i := range rc.Legs {
		l := &rc.Legs[i]
		if l.Side == "" {
			l.Side = "both"
		}
		if l.Name == "" {
			l.Name = fmt.Sprintf("leg%d", i+1)
		}
		def(&l.SLATR, 3)
	}
	if rc.Enabled && len(rc.Legs) == 0 {
		return nil, fmt.Errorf("rules.enabled but no rules.legs")
	}
	k := &cfg.Caps
	defI(&k.MaxLeverage, 20)
	def(&k.MaxPositionPct, 50)
	defI(&k.MaxPositions, 4)
	def(&k.MaxRiskPerTradePct, 25)
	def(&k.DailyLossPct, 20)
	def(&k.MaxDrawdownPct, 40)
	def(&k.MinSLPctFloor, 0.5)
	def(&k.MaxTPPct, 100)
	defI(&k.MaxDecisionTTLMins, 30)
	cfg.Live.normalize()
	cfg.Realism.normalize()
	return cfg, nil
}

func orInt(v, d int) int {
	if v > 0 {
		return v
	}
	return d
}
