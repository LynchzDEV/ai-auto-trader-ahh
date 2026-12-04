package store

import (
	"time"
)

// EquitySnapshot represents account equity at a point in time
type EquitySnapshot struct {
	ID            int64     `json:"id"`
	TraderID      string    `json:"trader_id"`
	Timestamp     time.Time `json:"timestamp"`
	TotalEquity   float64   `json:"total_equity"`
	Balance       float64   `json:"balance"`
	UnrealizedPnL float64   `json:"unrealized_pnl"`
	PositionCount int       `json:"position_count"`
	MarginUsagePct float64  `json:"margin_usage_pct"`
}

// EquityStore manages equity snapshot data
type EquityStore struct{}

// NewEquityStore creates a new equity store
func NewEquityStore() *EquityStore {
	return &EquityStore{}
}

// InitTables creates the equity tables
func (s *EquityStore) InitTables() error {
	query := `
	CREATE TABLE IF NOT EXISTS trader_equity_snapshots (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trader_id TEXT NOT NULL,
		timestamp DATETIME NOT NULL,
		total_equity REAL NOT NULL,
		balance REAL,
		unrealized_pnl REAL,
		position_count INTEGER,
		margin_usage_pct REAL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_equity_trader ON trader_equity_snapshots(trader_id);
	CREATE INDEX IF NOT EXISTS idx_equity_timestamp ON trader_equity_snapshots(timestamp);
	CREATE INDEX IF NOT EXISTS idx_equity_trader_time ON trader_equity_snapshots(trader_id, timestamp);
	`
	_, err := db.Exec(query)
	return err
}

// Save records an equity snapshot
func (s *EquityStore) Save(snapshot *EquitySnapshot) error {
	query := `
	INSERT INTO trader_equity_snapshots (
		trader_id, timestamp, total_equity, balance,
		unrealized_pnl, position_count, margin_usage_pct
	) VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	_, err := db.Exec(query,
		snapshot.TraderID, snapshot.Timestamp, snapshot.TotalEquity, snapshot.Balance,
		snapshot.UnrealizedPnL, snapshot.PositionCount, snapshot.MarginUsagePct,
	)
	return err
}

// GetLatest returns the N most recent snapshots (chronological order for plotting)
func (s *EquityStore) GetLatest(traderID string, limit int) ([]EquitySnapshot, error) {
	// Get in reverse order (newest first), then reverse for chronological
	query := `
	SELECT id, trader_id, timestamp, total_equity, COALESCE(balance, 0),
		COALESCE(unrealized_pnl, 0), COALESCE(position_count, 0), COALESCE(margin_usage_pct, 0)
	FROM trader_equity_snapshots
	WHERE trader_id = ?
	ORDER BY timestamp DESC
	LIMIT ?
	`
	rows, err := db.Query(query, traderID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var snapshots []EquitySnapshot
	for rows.Next() {
		var s EquitySnapshot
		err := rows.Scan(
			&s.ID, &s.TraderID, &s.Timestamp, &s.TotalEquity, &s.Balance,
			&s.UnrealizedPnL, &s.PositionCount, &s.MarginUsagePct,
		)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, s)
	}

	// Reverse for chronological order
	for i, j := 0, len(snapshots)-1; i < j; i, j = i+1, j-1 {
		snapshots[i], snapshots[j] = snapshots[j], snapshots[i]
	}

	return snapshots, nil
}







