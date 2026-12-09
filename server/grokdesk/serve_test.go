package grokdesk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

type fixture struct {
	dir string
	cfg *Config
	t0  int64
}

// newFixture lays out an ops dir the way a running desk leaves it: ledger with one open
// long and two closed trades, state.json, archived requests, a decision and a results log.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	desk := `{"name":"grok","db_path":"state/paper-grok.db","initial_equity":1000,"cycle_minutes":5,"seeds":["FHEUSDT"]}`
	if err := os.WriteFile(filepath.Join(dir, "desk.json"), []byte(desk), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(filepath.Join(dir, "desk.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	t0 := now.Add(-3 * time.Hour).UnixMilli()

	b := paper.NewBroker(1000, 4, 0)
	b.Trades = []paper.Trade{
		{Symbol: "AUSDT", Side: "long", Qty: 10, Entry: 1, Exit: 1.2, OpenTime: t0, CloseTime: t0 + 60_000, NetPnL: 2, Reason: "take_profit"},
		{Symbol: "BUSDT", Side: "short", Qty: 5, Entry: 2, Exit: 2.1, OpenTime: t0 + 120_000, CloseTime: t0 + 180_000, NetPnL: -0.5, Reason: "stop_loss"},
	}
	b.Cash, b.Realized = 1001.5, 1.5
	if _, err := b.Open("XUSDT", "long", 1000, 100, 10, 95, 120, now.Add(-30*time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	b.Mark(map[string]float64{"XUSDT": 101})
	store, err := paper.OpenStore(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(b, paper.SessionState{}); err != nil {
		t.Fatal(err)
	}
	store.Close()

	decision := []byte(`{"request_id":"REQ2","decided_at":"2026-12-03T16:10:19Z","expires_at":"2000-01-01T00:00:00Z","decisions":[{"symbol":"XUSDT","action":"HOLD","reason":"let it run"}]}`)
	sum := sha256.Sum256(decision)
	st := &State{Settings: DefaultSettings(cfg), Latest: "REQ2", Consumed: []string{hex.EncodeToString(sum[:8])},
		PeakEquity: 1010, LastCycleMS: now.Add(-time.Minute).UnixMilli(), Cycles: 7, Started: t0,
		Meta:    map[string]*PosMeta{"XUSDT": {Confidence: 80, Reason: "breakout", PeakROE: 12, TrailActivate: 2, TrailDistance: 1}},
		Results: []Result{{At: "x", Outcome: "noop", Reason: "from state"}}}
	if err := st.save(cfg); err != nil {
		t.Fatal(err)
	}
	for i, eq := range []float64{1000, 1002, 1001.5} {
		id := now.Add(time.Duration(i-3) * 5 * time.Minute).Format("20060102T150405Z")
		req := map[string]any{"schema": "grokdesk.request.v1", "request_id": id, "created_at": now.Add(time.Duration(i-3) * 5 * time.Minute).Format(time.RFC3339),
			"desk": map[string]any{"equity_usd": eq}, "candidates": []map[string]any{{"symbol": "XUSDT"}, {"symbol": "FHEUSDT"}},
			"custom_prompt": "rule mode", "rule_engine": map[string]any{"active": true}}
		if err := writeJSONAtomic(filepath.Join(dir, "requests", id+".json"), req); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			if err := writeJSONAtomic(filepath.Join(dir, "requests", "latest.json"), req); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "decisions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "decisions", "latest.json"), decision, 0o644); err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	for i, o := range []string{"noop", "rejected", "executed", "rejected"} {
		bb, _ := json.Marshal(Result{At: fmt.Sprintf("2026-12-03T15:0%d:00Z", i), Symbol: "XUSDT", Action: "LONG", Outcome: o, Reason: fmt.Sprintf("r%d", i)})
		log.Write(append(bb, '\n'))
	}
	if err := writeJSONAtomic(filepath.Join(dir, "results", "latest.json"), map[string]any{"results": []Result{}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results", "log.jsonl"), []byte(log.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return &fixture{dir: dir, cfg: cfg, t0: t0}
}

func getSnapshot(t *testing.T, h http.Handler) *Snapshot {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/grokdesk/snapshot", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("snapshot status %d: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	var s Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func nearServe(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestSnapshotAPI(t *testing.T) {
	f := newFixture(t)
	srv := NewViewServer(f.cfg, ServeOptions{})
	s := getSnapshot(t, srv.Handler())

	if !s.PaperOnly || !s.ReadOnly || s.Desk != "grok" {
		t.Fatalf("header fields: %+v", s)
	}
	if s.Status.Ledger != "ok" || s.Status.Cycles != 7 || s.Status.DeskStale || s.Status.Killed {
		t.Fatalf("status: %+v", s.Status)
	}
	a := s.Account
	if a.ClosedTrades != 2 || a.Wins != 1 || a.Losses != 1 || !nearServe(a.WinRatePct, 50) || a.OpenPositions != 1 {
		t.Fatalf("account counts: %+v", a)
	}
	// Ledger mark 101 on 10 qty from entry ~100: uPnL = (101-entry)*qty.
	p := s.Positions[0]
	if p.Symbol != "XUSDT" || p.MarkSource != "ledger" || p.Mark != 101 || p.Confidence != 80 || p.Trailing == nil || p.StopDistPct == nil {
		t.Fatalf("position: %+v", p)
	}
	if !nearServe(p.UnrealizedPnL, (101-p.Entry)*p.Qty) || !nearServe(a.UnrealizedPnL, p.UnrealizedPnL) {
		t.Fatalf("uPnL %v vs account %v", p.UnrealizedPnL, a.UnrealizedPnL)
	}
	if !nearServe(a.NetPnL, a.Equity-1000) || !nearServe(a.Equity, a.Cash+p.Margin+p.UnrealizedPnL) || a.PeakEquity != math.Max(1010, a.Equity) {
		t.Fatalf("equity math: %+v", a)
	}
	if s.Trades[0].Symbol != "BUSDT" || s.Trades[1].Symbol != "AUSDT" {
		t.Fatalf("trades not newest first: %+v", s.Trades)
	}
	if len(s.RealizedCurve) != 3 || s.RealizedCurve[0].Equity != 1000 || s.RealizedCurve[2].Equity != 1001.5 {
		t.Fatalf("realized curve: %+v", s.RealizedCurve)
	}
	if len(s.EquityCurve) < 4 || s.EquityCurve[0].Equity != 1000 || s.EquityCurve[1].Equity != 1002 {
		t.Fatalf("equity curve: %+v", s.EquityCurve)
	}
	for i := 1; i < len(s.EquityCurve); i++ {
		if s.EquityCurve[i].T <= s.EquityCurve[i-1].T {
			t.Fatalf("equity curve not strictly increasing at %d: %+v", i, s.EquityCurve)
		}
	}
	if last := s.EquityCurve[len(s.EquityCurve)-1]; !nearServe(last.Equity, round(a.Equity, 4)) {
		t.Fatalf("curve should end at live equity %v, got %v", a.Equity, last)
	}
	if len(s.Results) != 4 || s.Results[0].Reason != "r3" || s.ResultCounts["rejected"] != 2 || s.ResultCounts["executed"] != 1 {
		t.Fatalf("results: %+v counts %+v", s.Results, s.ResultCounts)
	}
	d := s.LatestDecision
	if d.File == nil || d.File.RequestID != "REQ2" || !d.Consumed || !d.Expired || !d.ForLatest || d.File.Decisions[0].Reason != "let it run" {
		t.Fatalf("decision: %+v", d)
	}
	if r := s.LatestRequest; r == nil || len(r.Symbols) != 2 || r.CustomPrompt != "rule mode" || !strings.Contains(string(r.RuleEngine), "active") {
		t.Fatalf("request: %+v", r)
	}
	if s.Settings.MaxPositions == 0 || s.HardCaps.MaxLeverage != 20 {
		t.Fatalf("settings/caps: %+v %+v", s.Settings, s.HardCaps)
	}
	if !s.Files["ledger"].Exists || !s.Files["decision"].Exists || s.Files["kill"].Exists {
		t.Fatalf("files: %+v", s.Files)
	}
}

func TestSnapshotLiveMarks(t *testing.T) {
	f := newFixture(t)
	var calls atomic.Int32
	srv := NewViewServer(f.cfg, ServeOptions{MarkInterval: time.Millisecond, Marks: func(ctx context.Context) (map[string]float64, string, error) {
		calls.Add(1)
		return map[string]float64{"XUSDT": 110, "OTHERUSDT": 1}, "binance", nil
	}})
	h := srv.Handler()
	first := getSnapshot(t, h)
	if first.Positions[0].MarkSource != "ledger" || !first.Marks.Enabled {
		t.Fatalf("first snapshot should use the ledger mark while marks load: %+v", first.Positions[0])
	}
	deadline := time.Now().Add(2 * time.Second)
	var s *Snapshot
	for time.Now().Before(deadline) {
		s = getSnapshot(t, h)
		if s.Positions[0].MarkSource == "live" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	p := s.Positions[0]
	if p.MarkSource != "live" || p.Mark != 110 || p.LedgerMark != 101 || s.Marks.Source != "binance" {
		t.Fatalf("live mark not applied: %+v marks=%+v", p, s.Marks)
	}
	if !nearServe(p.UnrealizedPnL, (110-p.Entry)*p.Qty) || !nearServe(s.Account.UnrealizedPnL, p.UnrealizedPnL) || s.Account.Equity <= s.Account.LedgerEquity {
		t.Fatalf("live uPnL/equity: %+v %+v", p, s.Account)
	}
	if calls.Load() == 0 {
		t.Fatal("mark func never called")
	}
}

func TestMarksSkippedWhenFlat(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "desk.json"), []byte(`{"name":"grok"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(filepath.Join(dir, "desk.json"))
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv := NewViewServer(cfg, ServeOptions{MarkInterval: time.Millisecond, Marks: func(ctx context.Context) (map[string]float64, string, error) {
		calls.Add(1)
		return nil, "", nil
	}})
	for i := 0; i < 3; i++ {
		getSnapshot(t, srv.Handler())
		time.Sleep(5 * time.Millisecond)
	}
	if calls.Load() != 0 {
		t.Fatalf("no positions, but marks were fetched %d times", calls.Load())
	}
}

func TestSnapshotMissingLedgerCreatesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "desk.json"), []byte(`{"name":"grok","initial_equity":500}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(filepath.Join(dir, "desk.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := getSnapshot(t, NewViewServer(cfg, ServeOptions{}).Handler())
	if s.Status.Ledger != "missing" || s.Account.Equity != 500 || !s.Status.DeskStale || len(s.Positions) != 0 || s.LatestRequest != nil {
		t.Fatalf("empty desk snapshot: %+v", s)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Fatalf("serve must not create files, found %v", ents)
	}
}

func TestKillAndHaltState(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(f.cfg.KillFile, []byte("drawdown 41.0% >= 40%\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := loadState(f.cfg)
	st.HaltUntil = time.Now().Add(time.Hour).UnixMilli()
	st.HaltReason = "daily loss -21.0% <= -20%"
	st.LastCycleMS = time.Now().Add(-time.Hour).UnixMilli()
	if err := st.save(f.cfg); err != nil {
		t.Fatal(err)
	}
	s := getSnapshot(t, NewViewServer(f.cfg, ServeOptions{}).Handler())
	if !s.Status.Killed || !s.Status.KillFile || s.Status.KillReason != "drawdown 41.0% >= 40%" {
		t.Fatalf("kill: %+v", s.Status)
	}
	if !s.Status.Halted || s.Status.HaltedUntil == "" || !strings.Contains(s.Status.HaltReason, "daily loss") || !s.Status.DeskStale {
		t.Fatalf("halt/stale: %+v", s.Status)
	}
}

func TestServeIsReadOnly(t *testing.T) {
	f := newFixture(t)
	before := treeHash(t, f.dir)
	h := NewViewServer(f.cfg, ServeOptions{}).Handler()
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		for _, p := range []string{"/api/grokdesk/snapshot", "/api/grokdesk/kill", "/"} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(m, p, strings.NewReader(`{}`)))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 405", m, p, rec.Code)
			}
		}
	}
	for i := 0; i < 3; i++ {
		getSnapshot(t, h)
	}
	if after := treeHash(t, f.dir); after != before {
		t.Fatalf("ops dir changed while serving:\n%s\n---\n%s", before, after)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/grokdesk/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown api path = %d", rec.Code)
	}
}

func treeHash(t *testing.T, dir string) string {
	t.Helper()
	var sb strings.Builder
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fi, _ := d.Info()
		sum := sha256.Sum256(b)
		fmt.Fprintf(&sb, "%s %x %d\n", strings.TrimPrefix(p, dir), sum[:6], fi.ModTime().UnixNano())
		return nil
	})
	return sb.String()
}

func TestStaticUI(t *testing.T) {
	f := newFixture(t)
	static := t.TempDir()
	if err := os.MkdirAll(filepath.Join(static, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(static, "index.html"), []byte("<html>desk</html>"), 0o644)
	_ = os.WriteFile(filepath.Join(static, "assets", "app.js"), []byte("console.log(1)"), 0o644)
	h := NewViewServer(f.cfg, ServeOptions{StaticDir: static}).Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/grokdesk" {
		t.Fatalf("/ = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	for _, p := range []string{"/grokdesk", "/grokdesk/anything"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "desk") {
			t.Fatalf("%s = %d %q", p, rec.Code, rec.Body.String())
		}
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset = %d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/../desk.json", nil))
	if strings.Contains(rec.Body.String(), "initial_equity") {
		t.Fatal("path traversal served a file outside the static dir")
	}
	s := getSnapshot(t, h)
	if s.Desk != "grok" {
		t.Fatal("API must still work alongside the static UI")
	}
}

func TestRequestEquityPartialParse(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "20261203T161011Z.json")
	body := `{"schema":"grokdesk.request.v1","request_id":"x","created_at":"2026-12-03T16:10:11Z","paper_only":true,"desk":{"equity_usd":987.65,"cash_usd":1},"candidates":[` + strings.Repeat(`{"symbol":"AUSDT"},`, 1000) + `{"symbol":"B"}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt, ok := requestEquity(p)
	if !ok || pt.Equity != 987.65 || pt.T != time.Date(2026, 12, 3, 16, 10, 11, 0, time.UTC).UnixMilli() {
		t.Fatalf("got %+v %v", pt, ok)
	}
	_ = os.WriteFile(p, []byte(`{"created_at":"2026-12-03T16:10:11Z"}`), 0o644)
	if _, ok := requestEquity(p); ok {
		t.Fatal("file without desk.equity_usd should be skipped")
	}
}
