package grokdesk

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"auto-trader-ahh/paper"
)

// The view is the read-only snapshot behind `grokdesk serve`. Building it never
// writes the ledger, state or bridge files.

// ViewAccount is the account block, marked to the freshest available prices.
type ViewAccount struct {
	Equity        float64 `json:"equity"`
	LedgerEquity  float64 `json:"ledger_equity"`
	Cash          float64 `json:"cash"`
	InitialEquity float64 `json:"initial_equity"`
	RealizedPnL   float64 `json:"realized_pnl"`
	UnrealizedPnL float64 `json:"unrealized_pnl"`
	NetPnL        float64 `json:"net_pnl"`
	NetPnLPct     float64 `json:"net_pnl_pct"`
	FeesPaid      float64 `json:"fees_paid"`
	FundingPaid   float64 `json:"funding_paid"`
	DayStart      float64 `json:"day_start_equity"`
	DayPnL        float64 `json:"day_pnl"`
	DayPnLPct     float64 `json:"day_pnl_pct"`
	PeakEquity    float64 `json:"peak_equity"`
	DrawdownPct   float64 `json:"drawdown_pct"`
	MarginUsed    float64 `json:"margin_used"`
	OpenPositions int     `json:"open_positions"`
	ClosedTrades  int     `json:"closed_trades"`
	Wins          int     `json:"wins"`
	Losses        int     `json:"losses"`
	WinRatePct    float64 `json:"win_rate_pct"`
	Liquidations  int     `json:"liquidations"`
}

// ViewStatus is kill/halt state and desk liveness.
type ViewStatus struct {
	Ledger          string `json:"ledger"` // ok, missing, error
	LedgerError     string `json:"ledger_error,omitempty"`
	LedgerUpdatedAt string `json:"ledger_updated_at,omitempty"`
	Killed          bool   `json:"killed"`
	KillFile        bool   `json:"kill_file"`
	KillLedger      bool   `json:"kill_ledger"`
	KillReason      string `json:"kill_reason,omitempty"`
	Halted          bool   `json:"halted"`
	HaltedUntil     string `json:"halted_until,omitempty"`
	HaltReason      string `json:"halt_reason,omitempty"`
	LastCycle       string `json:"last_cycle,omitempty"`
	LastCycleAgeSec int64  `json:"last_cycle_age_sec"`
	LastCycleError  string `json:"last_cycle_error,omitempty"`
	Cycles          int    `json:"cycles"`
	CycleMinutes    int    `json:"cycle_minutes"`
	DeskStale       bool   `json:"desk_stale"`
	StartedAt       string `json:"started_at,omitempty"`
}

// ViewPosition is an open position with the live mark when one is available.
type ViewPosition struct {
	Symbol        string   `json:"symbol"`
	Side          string   `json:"side"`
	Qty           float64  `json:"qty"`
	Entry         float64  `json:"entry"`
	Mark          float64  `json:"mark"`
	MarkSource    string   `json:"mark_source"` // live or ledger
	LedgerMark    float64  `json:"ledger_mark"`
	Leverage      int      `json:"leverage"`
	Margin        float64  `json:"margin"`
	Notional      float64  `json:"notional"`
	Stop          float64  `json:"stop"`
	Take          float64  `json:"take"`
	Liq           float64  `json:"liquidation"`
	UnrealizedPnL float64  `json:"unrealized_pnl"`
	PnLPricePct   float64  `json:"pnl_price_pct"`
	ROEPct        float64  `json:"roe_pct"`
	PeakROEPct    float64  `json:"peak_roe_pct"`
	Funding       float64  `json:"funding"`
	EntryFee      float64  `json:"entry_fee"`
	OpenTime      int64    `json:"open_time"`
	HeldMins      float64  `json:"held_mins"`
	Confidence    float64  `json:"confidence"`
	Reason        string   `json:"reason,omitempty"`
	RequestID     string   `json:"request_id,omitempty"`
	Trailing      *Trail   `json:"trailing,omitempty"`
	StopDistPct   *float64 `json:"stop_distance_pct,omitempty"`
}

// EquityPoint is one equity sample in ms since epoch.
type EquityPoint struct {
	T      int64   `json:"t"`
	Equity float64 `json:"equity"`
}

// ViewDecision is decisions/latest.json plus how the desk treated it.
type ViewDecision struct {
	File      *DecisionFile `json:"file,omitempty"`
	Error     string        `json:"error,omitempty"`
	Consumed  bool          `json:"consumed"`
	Expired   bool          `json:"expired"`
	ForLatest bool          `json:"for_latest_request"`
}

// ViewRequest summarizes requests/latest.json.
type ViewRequest struct {
	RequestID    string          `json:"request_id"`
	CreatedAt    string          `json:"created_at"`
	ExpiresAt    string          `json:"expires_at"`
	Symbols      []string        `json:"symbols"`
	CustomPrompt string          `json:"custom_prompt,omitempty"`
	RuleEngine   json.RawMessage `json:"rule_engine,omitempty"`
	Error        string          `json:"error,omitempty"`
}

// FileInfo is when a source file was last written.
type FileInfo struct {
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	ModTime string `json:"mod_time,omitempty"`
	AgeSec  int64  `json:"age_sec"`
}

// ViewStrategy is the active strategy as the desk reads it.
type ViewStrategy struct {
	File              string   `json:"file"`
	CustomPrompt      string   `json:"custom_prompt,omitempty"`
	CoinSource        string   `json:"coin_source,omitempty"`
	PrimaryTimeframe  string   `json:"primary_timeframe,omitempty"`
	ConfirmTimeframe  string   `json:"confirmation_timeframe,omitempty"`
	Seeds             []string `json:"seeds"`
	ScannerEnabled    bool     `json:"scanner_enabled"`
	ScannerSelected   []string `json:"scanner_selected"`
	ScannerAgeSec     int64    `json:"scanner_age_sec"`
	ScannerError      string   `json:"scanner_error,omitempty"`
	FeeBps            float64  `json:"fee_bps"`
	SlippageBps       float64  `json:"slippage_bps"`
	DecisionTTLMins   int      `json:"decision_ttl_mins"`
	AcceptPrevRequest int      `json:"accept_prev_requests"`
}

// MarkInfo reports where live marks came from.
type MarkInfo struct {
	Enabled bool   `json:"enabled"`
	At      string `json:"at,omitempty"`
	AgeSec  int64  `json:"age_sec"`
	Source  string `json:"source,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Snapshot is everything the desk UI shows.
type Snapshot struct {
	GeneratedAt    string              `json:"generated_at"`
	Desk           string              `json:"desk"`
	PaperOnly      bool                `json:"paper_only"`
	ReadOnly       bool                `json:"read_only"`
	OpsDir         string              `json:"ops_dir"`
	Account        ViewAccount         `json:"account"`
	Status         ViewStatus          `json:"status"`
	Positions      []ViewPosition      `json:"positions"`
	Pending        []PendingEntry      `json:"pending_entries"`
	Trades         []paper.Trade       `json:"trades"`
	EquityCurve    []EquityPoint       `json:"equity_curve"`
	RealizedCurve  []EquityPoint       `json:"realized_curve"`
	LatestRequest  *ViewRequest        `json:"latest_request,omitempty"`
	LatestDecision ViewDecision        `json:"latest_decision"`
	Results        []Result            `json:"results"`
	ResultCounts   map[string]int      `json:"result_counts"`
	Settings       Settings            `json:"settings"`
	HardCaps       Caps                `json:"hard_caps"`
	Strategy       ViewStrategy        `json:"strategy"`
	Marks          MarkInfo            `json:"marks"`
	Files          map[string]FileInfo `json:"files"`
}

// ViewOptions tunes the snapshot. Zero values are fine.
type ViewOptions struct {
	MaxTrades  int // newest closed trades returned (default 500)
	MaxResults int // newest results returned (default 100)
}

// Viewer builds snapshots and caches per-file parses of the requests archive.
type Viewer struct {
	C    *Config
	Opts ViewOptions

	mu      sync.Mutex
	archive map[string]EquityPoint
	live    []EquityPoint
}

// NewViewer returns a viewer for cfg.
func NewViewer(c *Config, o ViewOptions) *Viewer {
	if o.MaxTrades <= 0 {
		o.MaxTrades = 500
	}
	if o.MaxResults <= 0 {
		o.MaxResults = 100
	}
	return &Viewer{C: c, Opts: o, archive: map[string]EquityPoint{}}
}

// Snapshot reads the desk. marks are live prices by symbol (may be nil).
func (v *Viewer) Snapshot(marks map[string]float64, mi MarkInfo) (*Snapshot, error) {
	c := v.C
	now := time.Now().UTC()
	st, err := loadState(c)
	if err != nil {
		return nil, err
	}
	out := &Snapshot{
		GeneratedAt: now.Format(time.RFC3339), Desk: c.Name, PaperOnly: true, ReadOnly: true, OpsDir: c.OpsDir,
		Positions: []ViewPosition{}, Pending: st.Pending, Trades: []paper.Trade{}, Results: []Result{},
		ResultCounts: map[string]int{}, Settings: st.Settings, HardCaps: c.Caps, Marks: mi, Files: map[string]FileInfo{},
	}
	if out.Pending == nil {
		out.Pending = []PendingEntry{}
	}

	b, lerr := loadLedgerRO(c.DBPath)
	switch {
	case lerr != nil && os.IsNotExist(lerr):
		out.Status.Ledger = "missing"
	case lerr != nil:
		out.Status.Ledger, out.Status.LedgerError = "error", lerr.Error()
	case b == nil:
		out.Status.Ledger = "missing"
	default:
		out.Status.Ledger = "ok"
	}
	if b == nil {
		b = paper.NewBroker(c.InitialEquity, c.FeeBps, c.SlippageBps)
		b.UpdatedAt = time.Time{}
	}

	live := map[string]float64{}
	for sym, pos := range b.Positions {
		if m, ok := marks[sym]; ok && m > 0 {
			live[sym] = m
		} else if pos.Mark > 0 {
			live[sym] = pos.Mark
		}
	}
	eq, unreal := b.Equity(live)
	ledgerEq, _ := b.Equity(b.Marks)
	a := &out.Account
	a.Equity, a.LedgerEquity, a.Cash, a.InitialEquity = eq, ledgerEq, b.Cash, b.Initial
	a.RealizedPnL, a.UnrealizedPnL, a.FeesPaid, a.FundingPaid = b.Realized, unreal, b.Fees, b.FundingPaid
	a.NetPnL = eq - b.Initial
	if b.Initial > 0 {
		a.NetPnLPct = a.NetPnL / b.Initial * 100
	}
	a.DayStart = b.DayStart
	a.DayPnL = eq - b.DayStart
	if b.DayStart > 0 {
		a.DayPnLPct = a.DayPnL / b.DayStart * 100
	}
	a.PeakEquity = st.PeakEquity
	if eq > a.PeakEquity {
		a.PeakEquity = eq
	}
	if a.PeakEquity > 0 {
		a.DrawdownPct = (a.PeakEquity - eq) / a.PeakEquity * 100
	}
	a.OpenPositions, a.ClosedTrades, a.Liquidations = len(b.Positions), len(b.Trades), b.Liquidations
	for _, t := range b.Trades {
		if t.NetPnL > 0 {
			a.Wins++
		} else {
			a.Losses++
		}
	}
	if n := a.Wins + a.Losses; n > 0 {
		a.WinRatePct = float64(a.Wins) / float64(n) * 100
	}

	for _, sym := range sortedKeys(b.Positions) {
		pos := b.Positions[sym]
		mark, src := pos.Mark, "ledger"
		if m, ok := marks[sym]; ok && m > 0 {
			mark, src = m, "live"
		}
		if mark <= 0 {
			mark = pos.Entry
		}
		vp := ViewPosition{Symbol: sym, Side: pos.Side, Qty: pos.Qty, Entry: pos.Entry, Mark: mark, MarkSource: src, LedgerMark: pos.Mark,
			Leverage: pos.Leverage, Margin: pos.Margin, Notional: pos.Qty * mark, Stop: pos.Stop, Take: pos.Take, Liq: pos.Liq,
			UnrealizedPnL: pos.Unrealized(mark), PnLPricePct: favPct(pos.Side, pos.Entry, mark),
			Funding: pos.Funding, EntryFee: pos.EntryFee, OpenTime: pos.OpenTime, HeldMins: float64(now.UnixMilli()-pos.OpenTime) / 60000}
		vp.ROEPct = vp.PnLPricePct * float64(pos.Leverage)
		if pos.Stop > 0 && mark > 0 {
			d := (mark - pos.Stop) / mark * 100
			if pos.Side == "short" {
				d = -d
			}
			vp.StopDistPct = &d
		}
		if m := st.Meta[sym]; m != nil {
			vp.PeakROEPct, vp.Confidence, vp.Reason, vp.RequestID = m.PeakROE, m.Confidence, m.Reason, m.RequestID
			if m.TrailDistance > 0 {
				vp.Trailing = &Trail{ActivatePct: m.TrailActivate, DistancePct: m.TrailDistance}
			}
		}
		a.MarginUsed += pos.Margin
		out.Positions = append(out.Positions, vp)
	}

	trades := b.Trades
	if len(trades) > v.Opts.MaxTrades {
		trades = trades[len(trades)-v.Opts.MaxTrades:]
	}
	for i := len(trades) - 1; i >= 0; i-- {
		out.Trades = append(out.Trades, trades[i])
	}
	out.RealizedCurve = realizedCurve(b, st.Started)

	s := &out.Status
	s.KillFile = killSet(c.KillFile)
	s.KillLedger = b.Killed
	s.Killed = s.KillFile || s.KillLedger
	if s.KillFile {
		if kb, err := os.ReadFile(c.KillFile); err == nil {
			s.KillReason = trunc(strings.TrimSpace(string(kb)), 300)
		}
	}
	if s.KillReason == "" && strings.HasPrefix(st.HaltReason, "killed: ") {
		s.KillReason = strings.TrimPrefix(st.HaltReason, "killed: ")
	}
	if st.HaltUntil > now.UnixMilli() {
		s.Halted = true
		s.HaltedUntil = time.UnixMilli(st.HaltUntil).UTC().Format(time.RFC3339)
	}
	s.HaltReason = st.HaltReason
	if !b.UpdatedAt.IsZero() {
		s.LedgerUpdatedAt = b.UpdatedAt.UTC().Format(time.RFC3339)
	}
	s.CycleMinutes = c.CycleMinutes
	s.Cycles = st.Cycles
	s.LastCycleError = st.LastCycleErr
	if st.LastCycleMS > 0 {
		s.LastCycle = time.UnixMilli(st.LastCycleMS).UTC().Format(time.RFC3339)
		s.LastCycleAgeSec = (now.UnixMilli() - st.LastCycleMS) / 1000
		s.DeskStale = s.LastCycleAgeSec > int64(2*c.CycleMinutes*60+c.CycleDelaySec+60)
	} else {
		s.DeskStale = true
	}
	if st.Started > 0 && fileExists(c.statePath()) {
		s.StartedAt = time.UnixMilli(st.Started).UTC().Format(time.RFC3339)
	}

	out.LatestRequest = readLatestRequest(c.path("requests", "latest.json"))
	out.LatestDecision = readLatestDecision(c.path("decisions", "latest.json"), st, now)
	out.Results = readResults(c.path("results", "log.jsonl"), st.Results, v.Opts.MaxResults)
	for _, r := range out.Results {
		out.ResultCounts[r.Outcome]++
	}

	sc := st.Scanner
	out.Strategy = ViewStrategy{File: c.StrategyFile, CustomPrompt: c.Strategy.Config.CustomPrompt,
		CoinSource: c.Strategy.Config.CoinSource.SourceType, PrimaryTimeframe: c.Strategy.Config.Indicators.PrimaryTimeframe,
		ConfirmTimeframe: c.Strategy.Config.Indicators.ConfirmationTimeframe, Seeds: c.Seeds, ScannerEnabled: c.Scanner.Enabled,
		ScannerSelected: sc.Selected, ScannerError: sc.LastError, FeeBps: c.FeeBps, SlippageBps: c.SlippageBps,
		DecisionTTLMins: c.DecisionTTLMins, AcceptPrevRequest: c.AcceptPrevRequests}
	if out.Strategy.Seeds == nil {
		out.Strategy.Seeds = []string{}
	}
	if out.Strategy.ScannerSelected == nil {
		out.Strategy.ScannerSelected = []string{}
	}
	if sc.UpdatedMS > 0 {
		out.Strategy.ScannerAgeSec = (now.UnixMilli() - sc.UpdatedMS) / 1000
	}

	for k, p := range map[string]string{
		"ledger": c.DBPath, "state": c.statePath(), "request": c.path("requests", "latest.json"),
		"decision": c.path("decisions", "latest.json"), "results": c.path("results", "latest.json"),
		"results_log": c.path("results", "log.jsonl"), "kill": c.KillFile,
	} {
		out.Files[k] = fileInfo(p, now)
	}

	out.EquityCurve = v.equityCurve(eq, now, b)
	return out, nil
}

func loadLedgerRO(path string) (*paper.Broker, error) {
	store, err := paper.OpenStoreReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	b, _, ok, err := store.Load()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return b, nil
}

// realizedCurve is initial equity plus cumulative trade net PnL at each close.
func realizedCurve(b *paper.Broker, started int64) []EquityPoint {
	tr := append([]paper.Trade{}, b.Trades...)
	sort.SliceStable(tr, func(i, j int) bool { return tr[i].CloseTime < tr[j].CloseTime })
	out := []EquityPoint{}
	start := started
	if len(tr) > 0 && (start == 0 || tr[0].OpenTime < start) {
		start = tr[0].OpenTime
	}
	if start > 0 {
		out = append(out, EquityPoint{T: start, Equity: b.Initial})
	}
	eq := b.Initial
	for _, t := range tr {
		eq += t.NetPnL
		out = append(out, EquityPoint{T: t.CloseTime, Equity: round(eq, 4)})
	}
	return out
}

// equityCurve merges the per-cycle equity in the requests archive with samples this
// process has taken, ending at the current mark-to-market equity.
func (v *Viewer) equityCurve(eq float64, now time.Time, b *paper.Broker) []EquityPoint {
	v.mu.Lock()
	defer v.mu.Unlock()
	dir := v.C.path("requests")
	ents, _ := os.ReadDir(dir)
	seen := map[string]bool{}
	for _, e := range ents {
		n := e.Name()
		if !strings.HasSuffix(n, "Z.json") {
			continue
		}
		seen[n] = true
		if _, ok := v.archive[n]; ok {
			continue
		}
		if p, ok := requestEquity(filepath.Join(dir, n)); ok {
			v.archive[n] = p
		}
	}
	for n := range v.archive {
		if !seen[n] {
			delete(v.archive, n)
		}
	}
	pts := make([]EquityPoint, 0, len(v.archive)+len(v.live)+1)
	for _, p := range v.archive {
		pts = append(pts, p)
	}
	if len(b.Positions) > 0 || len(v.live) > 0 {
		cur := EquityPoint{T: now.UnixMilli(), Equity: round(eq, 4)}
		if n := len(v.live); n == 0 || cur.T-v.live[n-1].T >= 15_000 {
			v.live = append(v.live, cur)
			if len(v.live) > 5000 {
				v.live = v.live[len(v.live)-5000:]
			}
		}
	}
	pts = append(pts, v.live...)
	pts = append(pts, EquityPoint{T: now.UnixMilli(), Equity: round(eq, 4)})
	sort.Slice(pts, func(i, j int) bool { return pts[i].T < pts[j].T })
	out := pts[:0]
	for _, p := range pts {
		if n := len(out); n > 0 && out[n-1].T == p.T {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	return out
}

// requestEquity reads created_at and desk.equity_usd from an archived request
// without decoding the (large) candidates array that follows them.
func requestEquity(path string) (EquityPoint, bool) {
	f, err := os.Open(path)
	if err != nil {
		return EquityPoint{}, false
	}
	defer f.Close()
	dec := json.NewDecoder(bufio.NewReader(f))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return EquityPoint{}, false
	}
	var created string
	var desk *struct {
		Equity *float64 `json:"equity_usd"`
	}
	for dec.More() && (created == "" || desk == nil) {
		kt, err := dec.Token()
		if err != nil {
			return EquityPoint{}, false
		}
		switch kt {
		case "created_at":
			if dec.Decode(&created) != nil {
				return EquityPoint{}, false
			}
		case "desk":
			if dec.Decode(&desk) != nil {
				return EquityPoint{}, false
			}
		default:
			var skip json.RawMessage
			if dec.Decode(&skip) != nil {
				return EquityPoint{}, false
			}
		}
	}
	t, err := time.Parse(time.RFC3339, created)
	if err != nil || desk == nil || desk.Equity == nil {
		return EquityPoint{}, false
	}
	return EquityPoint{T: t.UnixMilli(), Equity: *desk.Equity}, true
}

func readLatestRequest(path string) *ViewRequest {
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &ViewRequest{Error: err.Error()}
	}
	var r struct {
		RequestID    string          `json:"request_id"`
		CreatedAt    string          `json:"created_at"`
		ExpiresAt    string          `json:"expires_at"`
		CustomPrompt string          `json:"custom_prompt"`
		RuleEngine   json.RawMessage `json:"rule_engine"`
		Candidates   []struct {
			Symbol string `json:"symbol"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return &ViewRequest{Error: "invalid JSON: " + err.Error()}
	}
	out := &ViewRequest{RequestID: r.RequestID, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, CustomPrompt: r.CustomPrompt,
		RuleEngine: r.RuleEngine, Symbols: []string{}}
	for _, cd := range r.Candidates {
		out.Symbols = append(out.Symbols, cd.Symbol)
	}
	return out
}

func readLatestDecision(path string, st *State, now time.Time) ViewDecision {
	body, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return ViewDecision{Error: err.Error()}
		}
		return ViewDecision{}
	}
	sum := sha256.Sum256(body)
	h := hex.EncodeToString(sum[:8])
	out := ViewDecision{}
	for _, c := range st.Consumed {
		if c == h {
			out.Consumed = true
		}
	}
	var df DecisionFile
	if err := json.Unmarshal(body, &df); err != nil {
		out.Error = "invalid JSON: " + err.Error()
		return out
	}
	if df.Decisions == nil {
		df.Decisions = []Decision{}
	}
	out.File = &df
	if exp, err := time.Parse(time.RFC3339, df.ExpiresAt); err != nil || !exp.After(now) {
		out.Expired = true
	}
	out.ForLatest = df.RequestID != "" && df.RequestID == st.Latest
	return out
}

// readResults returns the newest n results, newest first. It reads only the tail
// of results/log.jsonl and falls back to the results kept in state.json.
func readResults(path string, fallback []Result, n int) []Result {
	var rs []Result
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		const tail = 512 << 10
		if fi, err := f.Stat(); err == nil && fi.Size() > tail {
			_, _ = f.Seek(fi.Size()-tail, io.SeekStart)
		}
		body, _ := io.ReadAll(f)
		lines := bytes.Split(body, []byte("\n"))
		for _, ln := range lines {
			var r Result
			if ln = bytes.TrimSpace(ln); len(ln) == 0 || json.Unmarshal(ln, &r) != nil {
				continue
			}
			rs = append(rs, r)
		}
	} else {
		rs = append(rs, fallback...)
	}
	if len(rs) > n {
		rs = rs[len(rs)-n:]
	}
	out := make([]Result, 0, len(rs))
	for i := len(rs) - 1; i >= 0; i-- {
		out = append(out, rs[i])
	}
	return out
}

func fileInfo(p string, now time.Time) FileInfo {
	fi := FileInfo{Path: p}
	if s, err := os.Stat(p); err == nil {
		fi.Exists = true
		fi.ModTime = s.ModTime().UTC().Format(time.RFC3339)
		fi.AgeSec = int64(now.Sub(s.ModTime()).Seconds())
	}
	return fi
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
