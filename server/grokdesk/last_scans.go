package grokdesk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const lastScansKeep = 20

// CoinScan is one evaluated coin in the desk's scan ring (last ~20), shown on the dashboard ticker.
type CoinScan struct {
	At     string `json:"at"`     // UTC RFC3339
	Symbol string `json:"symbol"`
	Leg    string `json:"leg"`    // e.g. "1m roll", "5m rules"
	Result string `json:"result"` // "no signal", "signal", "skipped: ..."
}

type scanRing struct {
	mu     sync.Mutex
	loaded bool
	items  []CoinScan
}

func lastScansPath(opsDir string) string {
	if opsDir == "" {
		return ""
	}
	return filepath.Join(opsDir, "state", "last_scans.json")
}

func readLastScans(path string) []CoinScan {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var items []CoinScan
	if json.Unmarshal(b, &items) != nil {
		var wrap struct {
			Scans []CoinScan `json:"scans"`
		}
		if json.Unmarshal(b, &wrap) != nil {
			return nil
		}
		items = wrap.Scans
	}
	return trimLastScans(items)
}

func writeLastScans(path string, items []CoinScan) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(trimLastScans(items), "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func trimLastScans(items []CoinScan) []CoinScan {
	if len(items) <= lastScansKeep {
		if items == nil {
			return []CoinScan{}
		}
		out := make([]CoinScan, len(items))
		copy(out, items)
		return out
	}
	out := make([]CoinScan, lastScansKeep)
	copy(out, items[len(items)-lastScansKeep:])
	return out
}

func rulesLegLabel(iv string) string {
	if iv == "roll" {
		return "1m roll"
	}
	if iv == "" {
		return "rules"
	}
	return iv + " rules"
}

func coinScanResult(signal, outcome, errStr string) string {
	out := strings.TrimSpace(outcome)
	if out != "" {
		low := strings.ToLower(out)
		if strings.HasPrefix(low, "skipped") || strings.HasPrefix(low, "rejected") {
			return out
		}
		if strings.HasPrefix(low, "executed") {
			return "signal"
		}
	}
	sig := strings.ToUpper(strings.TrimSpace(signal))
	if errStr != "" && (sig == "" || sig == "NONE") {
		return "skipped: " + errStr
	}
	if sig == "" || sig == "NONE" {
		return "no signal"
	}
	return "signal"
}

func (r *scanRing) append(opsDir string, xs ...CoinScan) []CoinScan {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.loaded {
		r.items = readLastScans(lastScansPath(opsDir))
		r.loaded = true
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for i := range xs {
		if xs[i].At == "" {
			xs[i].At = now
		}
	}
	r.items = append(r.items, xs...)
	r.items = trimLastScans(r.items)
	out := trimLastScans(r.items)
	_ = writeLastScans(lastScansPath(opsDir), out)
	return out
}

func (r *scanRing) snapshot(opsDir string) []CoinScan {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.loaded {
		r.items = readLastScans(lastScansPath(opsDir))
		r.loaded = true
	}
	return trimLastScans(r.items)
}

// recordCoinScans appends evaluated coins to the last-20 ring and persists state/last_scans.json.
func (d *Desk) recordCoinScans(items []CoinScan) {
	if d == nil || len(items) == 0 {
		return
	}
	ops := ""
	if d.C != nil {
		ops = d.C.OpsDir
	}
	d.scans.append(ops, items...)
}

func (d *Desk) lastCoinScans() []CoinScan {
	if d == nil {
		return nil
	}
	ops := ""
	if d.C != nil {
		ops = d.C.OpsDir
	}
	return d.scans.snapshot(ops)
}
