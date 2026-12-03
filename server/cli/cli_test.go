package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

func TestStatusJSONWhenLedgerMissing(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.DBPath = filepath.Join(dir, "missing.db")
	cfg.KillFile = filepath.Join(dir, "KILL")
	st, err := statusFrom(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if st.Ledger != "missing" || st.Mode != "paper" || st.Killed {
		t.Fatalf("%+v", st)
	}
	var buf bytes.Buffer
	if err := writeJSON(&buf, st); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"positions", "realized_pnl", "unrealized_pnl", "equity", "killed", "open_positions"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing %s in %s", key, buf.String())
		}
	}
}

func TestStatusReadsLedgerAndKillFile(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "paper.db")
	store, err := paper.OpenStore(db)
	if err != nil {
		t.Fatal(err)
	}
	b := paper.NewBroker(10000, 4, 5)
	if _, err := b.Open("BTCUSDT", "long", 1000, 50000, 2, 48000, 56000, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	b.Mark(map[string]float64{"BTCUSDT": 51000})
	if err := store.Save(b, paper.SessionState{Regimes: map[string]string{}, Pending: map[string]paper.Pending{}, LastBars: map[string]int64{}}); err != nil {
		t.Fatal(err)
	}
	store.Close()
	kill := filepath.Join(dir, "KILL")
	if err := os.WriteFile(kill, []byte("kill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.DBPath = db
	cfg.KillFile = kill
	st, err := statusFrom(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Killed || !st.KillSwitchFile || st.OpenPositions != 1 || st.RealizedPnL != 0 {
		t.Fatalf("%+v", st)
	}
	if st.UnrealizedPnL <= 0 {
		t.Fatalf("unrealized %v", st.UnrealizedPnL)
	}
}

func TestDefaultWindowIsTwoYearsEndingLastMonth(t *testing.T) {
	from, to := defaultBacktestWindow(time.Date(2026, 12, 3, 3, 0, 0, 0, time.UTC))
	if from.Format("2006-01-02") != "2024-12-01" {
		t.Fatal(from)
	}
	if to.Before(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)) || to.After(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal(to)
	}
}

func TestNextBarDeadline(t *testing.T) {
	step := 4 * time.Hour
	cases := []struct {
		now, want string
	}{
		{"2026-12-03T05:58:49Z", "2026-12-03T08:00:05Z"},
		{"2026-12-03T08:00:00Z", "2026-12-03T12:00:05Z"},
		{"2026-12-03T08:00:04Z", "2026-12-03T12:00:05Z"},
		{"2026-12-03T12:00:05Z", "2026-12-03T16:00:05Z"},
		{"2026-12-03T14:12:00Z", "2026-12-03T16:00:05Z"},
	}
	for _, c := range cases {
		now, err := time.Parse(time.RFC3339, c.now)
		if err != nil {
			t.Fatal(err)
		}
		got := nextBarDeadline(now, step).Format(time.RFC3339)
		if got != c.want {
			t.Fatalf("now=%s got=%s want=%s", c.now, got, c.want)
		}
	}
}

func TestSleepUntilNextRespectsCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := sleepUntilNext(ctx, "4h"); err == nil {
		t.Fatal("expected cancel")
	}
	if time.Since(start) > time.Second {
		t.Fatal("slept too long")
	}
}
