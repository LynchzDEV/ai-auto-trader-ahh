package store

import (
	"database/sql"
	"time"
)

// PositionStatus constants
const (
	PositionStatusOpen   = "OPEN"
	PositionStatusClosed = "CLOSED"
)

// PositionSource constants
const (
	PositionSourceSystem = "system"
	PositionSourceManual = "manual"
	PositionSourceSync   = "sync"
)

// TraderPosition represents a complete position lifecycle
type TraderPosition struct {
	ID                 int64     `json:"id"`
	TraderID           string    `json:"trader_id"`
	ExchangeID         string    `json:"exchange_id"`
	ExchangeType       string    `json:"exchange_type"`
	ExchangePositionID string    `json:"exchange_position_id"`
	Symbol             string    `json:"symbol"`
	Side               string    `json:"side"` // "long" or "short"
	EntryQuantity      float64   `json:"entry_quantity"`
	Quantity           float64   `json:"quantity"` // current remaining
	EntryPrice         float64   `json:"entry_price"`
	ExitPrice          float64   `json:"exit_price"`
	EntryOrderID       string    `json:"entry_order_id"`
	ExitOrderID        string    `json:"exit_order_id"`
	EntryTime          time.Time `json:"entry_time"`
	ExitTime           time.Time `json:"exit_time"`
	RealizedPnL        float64   `json:"realized_pnl"`
	Fee                float64   `json:"fee"`
	Leverage           int       `json:"leverage"`
	Status             string    `json:"status"`       // OPEN, CLOSED
	EntryReason        string    `json:"entry_reason"` // AI's reasoning for opening
	CloseReason        string    `json:"close_reason"`
	Source             string    `json:"source"` // system, manual, sync
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// TraderStats represents trading performance metrics
type TraderStats struct {
	TotalTrades    int     `json:"total_trades"`
	WinTrades      int     `json:"win_trades"`
	LossTrades     int     `json:"loss_trades"`
	WinRate        float64 `json:"win_rate"`
	ProfitFactor   float64 `json:"profit_factor"`
	SharpeRatio    float64 `json:"sharpe_ratio"`
	TotalPnL       float64 `json:"total_pnl"`
	TotalFees      float64 `json:"total_fees"`
	AvgWin         float64 `json:"avg_win"`
	AvgLoss        float64 `json:"avg_loss"`
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`
}

// SymbolStats represents per-symbol performance
type SymbolStats struct {
	Symbol      string  `json:"symbol"`
	TotalTrades int     `json:"total_trades"`
	WinTrades   int     `json:"win_trades"`
	WinRate     float64 `json:"win_rate"`
	TotalPnL    float64 `json:"total_pnl"`
	AvgPnL      float64 `json:"avg_pnl"`
	AvgHoldMins float64 `json:"avg_hold_mins"`
}

// DirectionStats represents long vs short comparison
type DirectionStats struct {
	Side       string  `json:"side"`
	TradeCount int     `json:"trade_count"`
	WinRate    float64 `json:"win_rate"`
	TotalPnL   float64 `json:"total_pnl"`
	AvgPnL     float64 `json:"avg_pnl"`
}

// HoldingTimeStats represents performance by holding duration
type HoldingTimeStats struct {
	Bucket     string  `json:"bucket"` // <1h, 1-4h, 4-24h, >24h
	TradeCount int     `json:"trade_count"`
	WinRate    float64 `json:"win_rate"`
	AvgPnL     float64 `json:"avg_pnl"`
}

// HistorySummary is comprehensive AI context
type HistorySummary struct {
	OverallStats  TraderStats        `json:"overall_stats"`
	BestSymbols   []SymbolStats      `json:"best_symbols"`
	WorstSymbols  []SymbolStats      `json:"worst_symbols"`
	LongStats     DirectionStats     `json:"long_stats"`
	ShortStats    DirectionStats     `json:"short_stats"`
	HoldingTime   []HoldingTimeStats `json:"holding_time"`
	AvgHoldMins   float64            `json:"avg_hold_mins"`
	RecentWinRate float64            `json:"recent_win_rate"`
	WinStreak     int                `json:"win_streak"`
	LoseStreak    int                `json:"lose_streak"`
	CurrentStreak int                `json:"current_streak"`
}

// PositionStore manages position data
type PositionStore struct{}

// NewPositionStore creates a new position store
func NewPositionStore() *PositionStore {
	return &PositionStore{}
}

// InitTables creates the position tables
func (s *PositionStore) InitTables() error {
	query := `
	CREATE TABLE IF NOT EXISTS trader_positions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trader_id TEXT NOT NULL,
		exchange_id TEXT,
		exchange_type TEXT,
		exchange_position_id TEXT,
		symbol TEXT NOT NULL,
		side TEXT NOT NULL,
		entry_quantity REAL NOT NULL,
		quantity REAL NOT NULL,
		entry_price REAL NOT NULL,
		exit_price REAL DEFAULT 0,
		entry_order_id TEXT,
		exit_order_id TEXT,
		entry_time DATETIME NOT NULL,
		exit_time DATETIME,
		realized_pnl REAL DEFAULT 0,
		fee REAL DEFAULT 0,
		leverage INTEGER DEFAULT 1,
		status TEXT NOT NULL DEFAULT 'OPEN',
		entry_reason TEXT,
		close_reason TEXT,
		source TEXT DEFAULT 'system',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_positions_trader ON trader_positions(trader_id);
	CREATE INDEX IF NOT EXISTS idx_positions_symbol ON trader_positions(symbol);
	CREATE INDEX IF NOT EXISTS idx_positions_status ON trader_positions(status);
	CREATE INDEX IF NOT EXISTS idx_positions_exchange ON trader_positions(exchange_id, exchange_position_id);
	`
	_, err := db.Exec(query)
	return err
}

// Create creates a new position
func (s *PositionStore) Create(pos *TraderPosition) (int64, error) {
	query := `
	INSERT INTO trader_positions (
		trader_id, exchange_id, exchange_type, exchange_position_id,
		symbol, side, entry_quantity, quantity, entry_price,
		entry_order_id, entry_time, leverage, status, entry_reason, source
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	result, err := db.Exec(query,
		pos.TraderID, pos.ExchangeID, pos.ExchangeType, pos.ExchangePositionID,
		pos.Symbol, pos.Side, pos.EntryQuantity, pos.Quantity, pos.EntryPrice,
		pos.EntryOrderID, pos.EntryTime, pos.Leverage, PositionStatusOpen, pos.EntryReason, pos.Source,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// ClosePosition marks a position as closed
func (s *PositionStore) ClosePosition(id int64, exitPrice, fee, pnl float64, reason string) error {
	// Restore quantity to entry_quantity for historical display
	query := `
	UPDATE trader_positions
	SET status = ?, exit_price = ?, exit_time = ?, fee = fee + ?,
		realized_pnl = realized_pnl + ?, close_reason = ?,
		quantity = entry_quantity, updated_at = CURRENT_TIMESTAMP
	WHERE id = ?
	`
	_, err := db.Exec(query, PositionStatusClosed, exitPrice, time.Now(), fee, pnl, reason, id)
	return err
}

// GetOpenPositionBySymbol returns open position for a symbol
func (s *PositionStore) GetOpenPositionBySymbol(traderID, symbol, side string) (*TraderPosition, error) {
	query := `
	SELECT id, trader_id, exchange_id, exchange_type, exchange_position_id,
		symbol, side, entry_quantity, quantity, entry_price, exit_price,
		entry_order_id, exit_order_id, entry_time, COALESCE(exit_time, ''),
		realized_pnl, fee, leverage, status, close_reason, source, created_at, updated_at
	FROM trader_positions
	WHERE trader_id = ? AND symbol = ? AND side = ? AND status = ?
	`
	var pos TraderPosition
	var exitTimeStr string
	err := db.QueryRow(query, traderID, symbol, side, PositionStatusOpen).Scan(
		&pos.ID, &pos.TraderID, &pos.ExchangeID, &pos.ExchangeType, &pos.ExchangePositionID,
		&pos.Symbol, &pos.Side, &pos.EntryQuantity, &pos.Quantity, &pos.EntryPrice, &pos.ExitPrice,
		&pos.EntryOrderID, &pos.ExitOrderID, &pos.EntryTime, &exitTimeStr,
		&pos.RealizedPnL, &pos.Fee, &pos.Leverage, &pos.Status, &pos.CloseReason, &pos.Source,
		&pos.CreatedAt, &pos.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if exitTimeStr != "" {
		pos.ExitTime, _ = time.Parse(time.RFC3339, exitTimeStr)
	}
	return &pos, nil
}

// SymbolHistory24h represents a symbol's trading history in the last 24 hours
type SymbolHistory24h struct {
	Symbol     string  `json:"symbol"`
	TradeCount int     `json:"trade_count"`
	TotalPnL   float64 `json:"total_pnl"`
	WinCount   int     `json:"win_count"`
	LossCount  int     `json:"loss_count"`
	WinRate    float64 `json:"win_rate"`
}

// GetSymbolHistory24h returns the past 24h trading history for a specific symbol with close_reason
// This is used to provide AI with historical context about recent performance on this symbol
func (s *PositionStore) GetSymbolHistory24h(traderID, symbol string) ([]map[string]interface{}, error) {
	twentyFourHoursAgo := time.Now().Add(-24 * time.Hour)

	query := `
	SELECT id, symbol, side, entry_price, exit_price, realized_pnl, 
		entry_time, exit_time, COALESCE(entry_reason, ''), COALESCE(close_reason, '')
	FROM trader_positions
	WHERE trader_id = ? AND symbol = ? AND status = 'CLOSED' 
		AND exit_time > ?
	ORDER BY exit_time DESC
	`
	rows, err := db.Query(query, traderID, symbol, twentyFourHoursAgo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []map[string]interface{}
	for rows.Next() {
		var id int64
		var sym, side, entryReason, closeReason string
		var entryPrice, exitPrice, realizedPnL float64
		var entryTime, exitTime time.Time

		if err := rows.Scan(&id, &sym, &side, &entryPrice, &exitPrice, &realizedPnL,
			&entryTime, &exitTime, &entryReason, &closeReason); err != nil {
			return nil, err
		}

		result = append(result, map[string]interface{}{
			"symbol":       sym,
			"side":         side,
			"entry_price":  entryPrice,
			"exit_price":   exitPrice,
			"realized_pnl": realizedPnL,
			"entry_time":   entryTime.Format(time.RFC3339),
			"exit_time":    exitTime.Format(time.RFC3339),
			"entry_reason": entryReason, // Why AI opened this position
			"close_reason": closeReason, // Why position was closed
		})
	}
	return result, nil
}

// GetWorstSymbols24h returns symbols with the most losses in the last 24 hours
// This is used to auto-avoid trading symbols that have been consistently losing
func (s *PositionStore) GetWorstSymbols24h(traderID string, minLoss float64) ([]SymbolHistory24h, error) {
	twentyFourHoursAgo := time.Now().Add(-24 * time.Hour)

	query := `
	SELECT symbol,
		COUNT(*) as trade_count,
		COALESCE(SUM(realized_pnl), 0) as total_pnl,
		SUM(CASE WHEN realized_pnl > 0 THEN 1 ELSE 0 END) as win_count,
		SUM(CASE WHEN realized_pnl < 0 THEN 1 ELSE 0 END) as loss_count
	FROM trader_positions
	WHERE trader_id = ? AND status = 'CLOSED' AND exit_time > ?
	GROUP BY symbol
	HAVING total_pnl < ?
	ORDER BY total_pnl ASC
	`
	rows, err := db.Query(query, traderID, twentyFourHoursAgo, -minLoss)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []SymbolHistory24h
	for rows.Next() {
		var h SymbolHistory24h
		if err := rows.Scan(&h.Symbol, &h.TradeCount, &h.TotalPnL, &h.WinCount, &h.LossCount); err != nil {
			return nil, err
		}
		if h.TradeCount > 0 {
			h.WinRate = float64(h.WinCount) / float64(h.TradeCount) * 100
		}
		result = append(result, h)
	}
	return result, nil
}
