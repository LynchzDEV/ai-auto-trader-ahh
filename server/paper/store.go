package paper

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SessionState is the replay cursor saved next to the ledger.
type SessionState struct {
	Regimes  map[string]string  `json:"regimes"`
	Pending  map[string]Pending `json:"pending"`
	LastBars map[string]int64   `json:"last_bars"`
}

// CostRow is one LLM spend record.
type CostRow struct {
	TS     time.Time
	USD    float64
	Symbol string
	Reason string
	Model  string
	Cached bool
	Called bool
}

// Status is the assistant-facing account snapshot.
type Status struct {
	Mode            string         `json:"mode"`
	Ledger          string         `json:"ledger"`
	Killed          bool           `json:"killed"`
	Halted          bool           `json:"halted"`
	KillSwitchFile  bool           `json:"kill_switch_file"`
	Equity          float64        `json:"equity"`
	Cash            float64        `json:"cash"`
	RealizedPnL     float64        `json:"realized_pnl"`
	UnrealizedPnL   float64        `json:"unrealized_pnl"`
	DayPnL          float64        `json:"day_pnl"`
	DayPnLPct       float64        `json:"day_pnl_pct"`
	FeesPaid        float64        `json:"fees_paid"`
	FundingPaid     float64        `json:"funding_paid"`
	InitialEquity   float64        `json:"initial_equity"`
	NetPnL          float64        `json:"net_pnl"`
	NetPnLPct       float64        `json:"net_pnl_pct"`
	Positions       []PositionView `json:"positions"`
	OpenPositions   int            `json:"open_positions"`
	ClosedTrades    int            `json:"closed_trades"`
	LLMCostTodayUSD float64        `json:"llm_cost_today_usd"`
	UpdatedAt       string         `json:"updated_at"`
}

// PositionView is one open position with unrealized PnL at the stored mark.
type PositionView struct {
	Symbol        string  `json:"symbol"`
	Side          string  `json:"side"`
	Qty           float64 `json:"qty"`
	Entry         float64 `json:"entry"`
	Mark          float64 `json:"mark"`
	Leverage      int     `json:"leverage"`
	UnrealizedPnL float64 `json:"unrealized_pnl"`
	Stop          float64 `json:"stop"`
	Take          float64 `json:"take"`
	OpenTime      int64   `json:"open_time"`
}

// Store persists the paper ledger in SQLite.
type Store struct {
	db   *sql.DB
	path string
}

// OpenStore opens or creates the ledger at path.
func OpenStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// Readers (UI, guardian backups, live-c push_mirror) share this file: wait for their
	// short read locks instead of failing at once with SQLITE_BUSY.
	if _, err := db.Exec(`PRAGMA busy_timeout = 15000`); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, path: path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// OpenStoreReadOnly opens an existing ledger without creating or migrating it.
// Writes through the returned store fail at the SQLite level.
func OpenStoreReadOnly(path string) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	esc := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(abs))
	db, err := sql.Open("sqlite", "file:"+esc+"?mode=ro&_pragma=busy_timeout(3000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS account (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  initial REAL NOT NULL,
  cash REAL NOT NULL,
  realized REAL NOT NULL,
  fees REAL NOT NULL,
  funding REAL NOT NULL,
  fee_bps REAL NOT NULL,
  slippage_bps REAL NOT NULL,
  day_key TEXT NOT NULL,
  day_start REAL NOT NULL,
  halted INTEGER NOT NULL,
  killed INTEGER NOT NULL,
  liquidations INTEGER NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS positions (
  symbol TEXT PRIMARY KEY,
  payload TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS trades (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  payload TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS session_state (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  payload TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS llm_costs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts TEXT NOT NULL,
  usd REAL NOT NULL,
  symbol TEXT NOT NULL,
  reason TEXT NOT NULL,
  model TEXT NOT NULL,
  cached INTEGER NOT NULL,
  called INTEGER NOT NULL
);
`)
	return err
}

// Save writes the broker, replacing positions and trades.
func (s *Store) Save(b *Broker, state SessionState) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM account`); err != nil {
		return err
	}
	updated := b.UpdatedAt
	if updated.IsZero() {
		updated = time.Now().UTC()
	}
	halt, kill := 0, 0
	if b.Halted {
		halt = 1
	}
	if b.Killed {
		kill = 1
	}
	_, err = tx.Exec(`INSERT INTO account (id, initial, cash, realized, fees, funding, fee_bps, slippage_bps, day_key, day_start, halted, killed, liquidations, updated_at)
		VALUES (1,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.Initial, b.Cash, b.Realized, b.Fees, b.FundingPaid, b.FeeRate*10000, b.Slippage*10000,
		b.DayKey, b.DayStart, halt, kill, b.Liquidations, updated.Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM positions`); err != nil {
		return err
	}
	for _, pos := range b.Positions {
		raw, err := json.Marshal(pos)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO positions (symbol, payload) VALUES (?, ?)`, pos.Symbol, string(raw)); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM trades`); err != nil {
		return err
	}
	for _, tr := range b.Trades {
		raw, err := json.Marshal(tr)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO trades (payload) VALUES (?)`, string(raw)); err != nil {
			return err
		}
	}
	if state.Regimes == nil {
		state.Regimes = map[string]string{}
	}
	if state.Pending == nil {
		state.Pending = map[string]Pending{}
	}
	if state.LastBars == nil {
		state.LastBars = map[string]int64{}
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM session_state`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO session_state (id, payload) VALUES (1, ?)`, string(raw)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		// A failed COMMIT (e.g. SQLITE_BUSY) can leave SQLite's transaction open while
		// database/sql treats the Tx as finished, so every later Begin fails with
		// "cannot start a transaction within a transaction". Roll back on the single
		// pooled connection so the next Save starts clean.
		_, _ = s.db.Exec(`ROLLBACK`)
		return err
	}
	return nil
}

// Load reads the ledger. ok is false when no account has been saved yet.
func (s *Store) Load() (*Broker, SessionState, bool, error) {
	var (
		b          Broker
		feeBps     float64
		slipBps    float64
		halt, kill int
		updated    string
	)
	b.Positions = map[string]*Position{}
	b.Marks = map[string]float64{}
	err := s.db.QueryRow(`SELECT initial, cash, realized, fees, funding, fee_bps, slippage_bps, day_key, day_start, halted, killed, liquidations, updated_at FROM account WHERE id=1`).
		Scan(&b.Initial, &b.Cash, &b.Realized, &b.Fees, &b.FundingPaid, &feeBps, &slipBps, &b.DayKey, &b.DayStart, &halt, &kill, &b.Liquidations, &updated)
	if err == sql.ErrNoRows {
		return nil, SessionState{}, false, nil
	}
	if err != nil {
		return nil, SessionState{}, false, err
	}
	b.FeeRate = feeBps / 10000
	b.Slippage = slipBps / 10000
	b.Halted = halt == 1
	b.Killed = kill == 1
	if t, err := time.Parse(time.RFC3339Nano, updated); err == nil {
		b.UpdatedAt = t
	}
	rows, err := s.db.Query(`SELECT payload FROM positions`)
	if err != nil {
		return nil, SessionState{}, false, err
	}
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			rows.Close()
			return nil, SessionState{}, false, err
		}
		var pos Position
		if err := json.Unmarshal([]byte(payload), &pos); err != nil {
			rows.Close()
			return nil, SessionState{}, false, err
		}
		b.Positions[pos.Symbol] = &pos
		if pos.Mark > 0 {
			b.Marks[pos.Symbol] = pos.Mark
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, SessionState{}, false, err
	}
	rows.Close()
	trows, err := s.db.Query(`SELECT payload FROM trades ORDER BY id`)
	if err != nil {
		return nil, SessionState{}, false, err
	}
	for trows.Next() {
		var payload string
		if err := trows.Scan(&payload); err != nil {
			trows.Close()
			return nil, SessionState{}, false, err
		}
		var tr Trade
		if err := json.Unmarshal([]byte(payload), &tr); err != nil {
			trows.Close()
			return nil, SessionState{}, false, err
		}
		b.Trades = append(b.Trades, tr)
	}
	if err := trows.Err(); err != nil {
		trows.Close()
		return nil, SessionState{}, false, err
	}
	trows.Close()
	state := SessionState{Regimes: map[string]string{}, Pending: map[string]Pending{}, LastBars: map[string]int64{}}
	var blob string
	err = s.db.QueryRow(`SELECT payload FROM session_state WHERE id=1`).Scan(&blob)
	if err != nil && err != sql.ErrNoRows {
		return nil, SessionState{}, false, err
	}
	if err == nil && blob != "" {
		if err := json.Unmarshal([]byte(blob), &state); err != nil {
			return nil, SessionState{}, false, err
		}
	}
	if state.Regimes == nil {
		state.Regimes = map[string]string{}
	}
	if state.Pending == nil {
		state.Pending = map[string]Pending{}
	}
	if state.LastBars == nil {
		state.LastBars = map[string]int64{}
	}
	return &b, state, true, nil
}

// AddCosts appends LLM cost rows.
func (s *Store) AddCosts(rows []CostRow) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range rows {
		c, called := 0, 0
		if r.Cached {
			c = 1
		}
		if r.Called {
			called = 1
		}
		if _, err := tx.Exec(`INSERT INTO llm_costs (ts, usd, symbol, reason, model, cached, called) VALUES (?,?,?,?,?,?,?)`,
			r.TS.UTC().Format(time.RFC3339Nano), r.USD, r.Symbol, r.Reason, r.Model, c, called); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SpentSince sums called, non-cached LLM cost at or after t.
func (s *Store) SpentSince(t time.Time) (float64, error) {
	var sum sql.NullFloat64
	err := s.db.QueryRow(`SELECT SUM(usd) FROM llm_costs WHERE called=1 AND cached=0 AND ts >= ?`, t.UTC().Format(time.RFC3339Nano)).Scan(&sum)
	if err != nil {
		return 0, err
	}
	if !sum.Valid {
		return 0, nil
	}
	return sum.Float64, nil
}

// SetKilled updates the kill flag when an account row exists.
func (s *Store) SetKilled(killed bool) error {
	k := 0
	if killed {
		k = 1
	}
	res, err := s.db.Exec(`UPDATE account SET killed=? WHERE id=1`, k)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("no paper ledger to update")
	}
	return nil
}

// Status builds the JSON snapshot. killFile is reported separately from the ledger flag.
func StatusOf(b *Broker, mode string, killFile bool, llmToday float64) Status {
	if b == nil {
		return Status{
			Mode:            mode,
			Ledger:          "missing",
			KillSwitchFile:  killFile,
			Killed:          killFile,
			Positions:       []PositionView{},
			LLMCostTodayUSD: llmToday,
			UpdatedAt:       time.Now().UTC().Format(time.RFC3339),
		}
	}
	eq, unreal := b.Equity(b.Marks)
	dayPnL := eq - b.DayStart
	dayPct := 0.0
	if b.DayStart > 0 {
		dayPct = dayPnL / b.DayStart * 100
	}
	views := make([]PositionView, 0, len(b.Positions))
	for _, pos := range b.Positions {
		mark := pos.Mark
		if mark <= 0 {
			mark = pos.Entry
		}
		views = append(views, PositionView{
			Symbol:        pos.Symbol,
			Side:          pos.Side,
			Qty:           pos.Qty,
			Entry:         pos.Entry,
			Mark:          mark,
			Leverage:      pos.Leverage,
			UnrealizedPnL: pos.Unrealized(mark),
			Stop:          pos.Stop,
			Take:          pos.Take,
			OpenTime:      pos.OpenTime,
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Symbol < views[j].Symbol })
	net := eq - b.Initial
	netPct := 0.0
	if b.Initial > 0 {
		netPct = net / b.Initial * 100
	}
	updated := b.UpdatedAt
	if updated.IsZero() {
		updated = time.Now().UTC()
	}
	return Status{
		Mode:            mode,
		Ledger:          "ok",
		Killed:          b.Killed || killFile,
		Halted:          b.Halted,
		KillSwitchFile:  killFile,
		Equity:          eq,
		Cash:            b.Cash,
		RealizedPnL:     b.Realized,
		UnrealizedPnL:   unreal,
		DayPnL:          dayPnL,
		DayPnLPct:       dayPct,
		FeesPaid:        b.Fees,
		FundingPaid:     b.FundingPaid,
		InitialEquity:   b.Initial,
		NetPnL:          net,
		NetPnLPct:       netPct,
		Positions:       views,
		OpenPositions:   len(views),
		ClosedTrades:    len(b.Trades),
		LLMCostTodayUSD: llmToday,
		UpdatedAt:       updated.Format(time.RFC3339),
	}
}
