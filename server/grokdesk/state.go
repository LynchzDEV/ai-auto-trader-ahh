package grokdesk

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Trail is an optional per-trade trailing stop in price percent.
type Trail struct {
	ActivatePct float64 `json:"activate_pct"`
	DistancePct float64 `json:"distance_pct"`
}

// Decision is one symbol's call from the external decider.
type Decision struct {
	Symbol     string  `json:"symbol"`
	Action     string  `json:"action"` // LONG SHORT CLOSE HOLD
	Confidence float64 `json:"confidence"`
	Leverage   int     `json:"leverage,omitempty"`
	SizePct    float64 `json:"size_pct,omitempty"` // margin as % of equity
	SLPct      float64 `json:"sl_pct,omitempty"`   // price distance from entry, percent
	TPPct      float64 `json:"tp_pct,omitempty"`
	SL         float64 `json:"sl,omitempty"` // absolute price, used if sl_pct is 0
	TP         float64 `json:"tp,omitempty"`
	Trailing   *Trail  `json:"trailing,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	// Mirror marks an entry copied from another desk's open position (skips min_risk_reward: the
	// remaining distance of a trade already under way is not a fresh setup).
	Mirror bool `json:"-"`
}

// DecisionFile is decisions/latest.json.
type DecisionFile struct {
	RequestID string                     `json:"request_id"`
	DecidedAt string                     `json:"decided_at"`
	ExpiresAt string                     `json:"expires_at"`
	Settings  map[string]json.RawMessage `json:"settings,omitempty"`
	Watch     []string                   `json:"watch,omitempty"`
	Decisions []Decision                 `json:"decisions"`
	Note      string                     `json:"note,omitempty"`
}

// PosMeta is desk-side bookkeeping for an open position.
type PosMeta struct {
	PeakPrice     float64 `json:"peak_price"`
	PeakROE       float64 `json:"peak_roe_pct"`
	TrailActivate float64 `json:"trail_activate_pct"`
	TrailDistance float64 `json:"trail_distance_pct"`
	Confidence    float64 `json:"confidence"`
	Reason        string  `json:"reason"`
	RequestID     string  `json:"request_id"`
	OpenedAt      int64   `json:"opened_at_ms"`
	LastBar       int64   `json:"last_bar_open_ms"`
	HoldUntil     int64   `json:"hold_until_ms,omitempty"` // rule entries: close at this time
	RuleInterval  string  `json:"rule_interval,omitempty"` // rule entries: "15m" or "1h"
	Trailed       bool    `json:"trailed,omitempty"`       // the trailing stop has moved the stop at least once
}

// PendingEntry is an accepted entry waiting for signal confirmation.
type PendingEntry struct {
	Key        string   `json:"key"`
	RequestID  string   `json:"request_id"`
	D          Decision `json:"decision"`
	AcceptedAt int64    `json:"accepted_at_ms"`
	ExecuteAt  int64    `json:"execute_at_ms"`
	RefPrice   float64  `json:"ref_price"`
}

// Result is the outcome of one decision, written to results/latest.json.
type Result struct {
	At        string  `json:"at"`
	RequestID string  `json:"request_id"`
	Symbol    string  `json:"symbol"`
	Action    string  `json:"action"`
	Outcome   string  `json:"outcome"` // executed, rejected, ignored, pending, noop
	Reason    string  `json:"reason"`
	Notional  float64 `json:"notional,omitempty"`
	Margin    float64 `json:"margin,omitempty"`
	Leverage  int     `json:"leverage,omitempty"`
	Entry     float64 `json:"entry,omitempty"`
	Stop      float64 `json:"stop,omitempty"`
	Take      float64 `json:"take,omitempty"`
}

// ScanEntry is one ranked coin from the scanner.
type ScanEntry struct {
	Rank        int    `json:"rank"`
	Symbol      string `json:"symbol"`
	Price       F      `json:"price"`
	QuoteVolUSD F      `json:"quote_volume_usd_24h"`
	Chg24Pct    F      `json:"change_24h_pct"`
	Range24Pct  F      `json:"range_24h_pct"`
	OI1hPct     F      `json:"oi_change_1h_pct"`
	OI4hPct     F      `json:"oi_change_4h_pct"`
	Score       F      `json:"score"`
	Seed        bool   `json:"seed"`
	Selected    bool   `json:"selected"`
}

// ScannerState is the cached scan.
type ScannerState struct {
	UpdatedMS int64       `json:"updated_ms"`
	Universe  int         `json:"universe"`
	Ranking   []ScanEntry `json:"ranking"`
	Selected  []string    `json:"selected"`
	LastError string      `json:"last_error,omitempty"`
}

// State is persisted to state/state.json.
type State struct {
	Settings     Settings            `json:"settings"`
	Latest       string              `json:"latest_request_id"`
	PrevRequests []string            `json:"prev_request_ids"`
	Consumed     []string            `json:"consumed_decisions"`
	HaltUntil    int64               `json:"halt_until_ms"`
	HaltReason   string              `json:"halt_reason,omitempty"`
	PeakEquity   float64             `json:"peak_equity"`
	Meta         map[string]*PosMeta `json:"position_meta"`
	NextFunding  map[string]int64    `json:"next_funding_ms"`
	Pending      []PendingEntry      `json:"pending_entries"`
	Scanner      ScannerState        `json:"scanner"`
	Watch        map[string]int64    `json:"watch_until_ms"`
	LastCycleMS  int64               `json:"last_cycle_ms"`
	LastCycleErr string              `json:"last_cycle_error,omitempty"`
	Cycles       int                 `json:"cycles"`
	Results      []Result            `json:"recent_results"`
	Started      int64               `json:"started_ms"`
	Rules        RulesState          `json:"rules"`
	// MirrorSeen: mirrored source positions already handled (key symbol|open_ms -> attempts).
	MirrorSeen map[string]int `json:"mirror_seen,omitempty"`
}

func (c *Config) statePath() string { return c.path("state", "state.json") }

func loadState(c *Config) (*State, error) {
	st := &State{}
	b, err := os.ReadFile(c.statePath())
	if err == nil {
		if err := json.Unmarshal(b, st); err != nil {
			return nil, fmt.Errorf("state: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if st.Settings.MaxPositions == 0 {
		st.Settings = DefaultSettings(c)
	}
	// Re-apply desk.json settings_defaults on every load so operator overrides
	// (e.g. min_confidence, safety_penalty_scale) survive a restart with the ledger intact.
	if len(c.SettingsDefaults) > 0 {
		ns, _, err := st.Settings.Merge(c.SettingsDefaults, c.Caps)
		if err != nil {
			return nil, fmt.Errorf("settings_defaults: %w", err)
		}
		st.Settings = ns
	}
	st.Settings = st.Settings.Clamp(c.Caps)
	if st.Meta == nil {
		st.Meta = map[string]*PosMeta{}
	}
	if st.NextFunding == nil {
		st.NextFunding = map[string]int64{}
	}
	if st.Watch == nil {
		st.Watch = map[string]int64{}
	}
	if st.Started == 0 {
		st.Started = time.Now().UnixMilli()
	}
	return st, nil
}

func (s *State) save(c *Config) error {
	return writeJSONAtomic(c.statePath(), s)
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp%d", path, os.Getpid())
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
