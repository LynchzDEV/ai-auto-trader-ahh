package grokdesk

import (
	"os"
	"time"

	"auto-trader-ahh/paper"
)

// StatusOut is the machine-readable desk status.
type StatusOut struct {
	paper.Status
	Desk         string              `json:"desk"`
	Settings     Settings            `json:"settings"`
	HardCaps     Caps                `json:"hard_caps"`
	PeakEquity   float64             `json:"peak_equity"`
	DrawdownPct  float64             `json:"drawdown_pct"`
	HaltUntil    string              `json:"entries_halted_until,omitempty"`
	HaltReason   string              `json:"halt_reason,omitempty"`
	LatestReq    string              `json:"latest_request_id"`
	LastCycle    string              `json:"last_cycle"`
	LastCycleAge int64               `json:"last_cycle_age_sec"`
	LastCycleErr string              `json:"last_cycle_error,omitempty"`
	Cycles       int                 `json:"cycles"`
	Pending      []PendingEntry      `json:"pending_entries"`
	PosMeta      map[string]*PosMeta `json:"position_meta"`
	Scanner      []string            `json:"scanner_selected"`
	ScannerAge   int64               `json:"scanner_age_sec"`
	Recent       []Result            `json:"recent_results"`
	Pos          []Result            `json:"-"`
}

// Status reads the ledger and state files without taking the desk's lock; safe while it runs.
func Status(c *Config) (*StatusOut, error) {
	st, err := loadState(c)
	if err != nil {
		return nil, err
	}
	var b *paper.Broker
	if _, err := os.Stat(c.DBPath); err == nil {
		store, err := paper.OpenStore(c.DBPath)
		if err != nil {
			return nil, err
		}
		defer store.Close()
		if bb, _, ok, err := store.Load(); err != nil {
			return nil, err
		} else if ok {
			b = bb
		}
	}
	kill := killSet(c.KillFile)
	out := &StatusOut{Status: paper.StatusOf(b, "paper-grok", kill, 0), Desk: c.Name, Settings: st.Settings, HardCaps: c.Caps,
		PeakEquity: st.PeakEquity, HaltReason: st.HaltReason, LatestReq: st.Latest, LastCycleErr: st.LastCycleErr, Cycles: st.Cycles,
		Pending: st.Pending, PosMeta: st.Meta, Scanner: st.Scanner.Selected, Recent: lastResults(st.Results, 8)}
	if out.PeakEquity > 0 {
		out.DrawdownPct = (out.PeakEquity - out.Equity) / out.PeakEquity * 100
	}
	if st.HaltUntil > time.Now().UnixMilli() {
		out.HaltUntil = time.UnixMilli(st.HaltUntil).UTC().Format(time.RFC3339)
	}
	if st.LastCycleMS > 0 {
		out.LastCycle = time.UnixMilli(st.LastCycleMS).UTC().Format(time.RFC3339)
		out.LastCycleAge = (time.Now().UnixMilli() - st.LastCycleMS) / 1000
	}
	if st.Scanner.UpdatedMS > 0 {
		out.ScannerAge = (time.Now().UnixMilli() - st.Scanner.UpdatedMS) / 1000
	}
	return out, nil
}

// Unkill clears the kill file, the ledger latch, and resets the drawdown peak to current equity.
func Unkill(c *Config) error {
	_ = os.Remove(c.KillFile)
	if _, err := os.Stat(c.DBPath); err != nil {
		return nil
	}
	store, err := paper.OpenStore(c.DBPath)
	if err != nil {
		return err
	}
	defer store.Close()
	b, _, ok, err := store.Load()
	if err != nil || !ok {
		return err
	}
	if err := store.SetKilled(false); err != nil {
		return err
	}
	st, err := loadState(c)
	if err != nil {
		return err
	}
	st.PeakEquity, _ = b.Equity(b.Marks)
	st.HaltReason = ""
	return st.save(c)
}
