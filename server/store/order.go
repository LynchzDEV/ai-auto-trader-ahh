package store

import (
	"time"
)

// Order status constants
const (
	OrderStatusNew             = "NEW"
	OrderStatusPartiallyFilled = "PARTIALLY_FILLED"
	OrderStatusFilled          = "FILLED"
	OrderStatusCanceled        = "CANCELED"
	OrderStatusRejected        = "REJECTED"
	OrderStatusExpired         = "EXPIRED"
)

// Order type constants
const (
	OrderTypeMarket     = "MARKET"
	OrderTypeLimit      = "LIMIT"
	OrderTypeStopMarket = "STOP_MARKET"
	OrderTypeStopLimit  = "STOP_LIMIT"
	OrderTypeTakeProfit = "TAKE_PROFIT"
)

// TraderOrder represents a complete order record
type TraderOrder struct {
	ID              int64     `json:"id"`
	TraderID        string    `json:"trader_id"`
	ExchangeID      string    `json:"exchange_id"`
	ExchangeType    string    `json:"exchange_type"`
	ExchangeOrderID string    `json:"exchange_order_id"`
	ClientOrderID   string    `json:"client_order_id"`
	Symbol          string    `json:"symbol"`
	Side            string    `json:"side"`          // BUY, SELL
	PositionSide    string    `json:"position_side"` // LONG, SHORT
	Type            string    `json:"type"`          // MARKET, LIMIT, STOP, etc.
	TimeInForce     string    `json:"time_in_force"` // GTC, IOC, FOK
	Quantity        float64   `json:"quantity"`
	Price           float64   `json:"price"`
	StopPrice       float64   `json:"stop_price"`
	Status          string    `json:"status"`
	FilledQuantity  float64   `json:"filled_quantity"`
	AvgFillPrice    float64   `json:"avg_fill_price"`
	Commission      float64   `json:"commission"`
	Leverage        int       `json:"leverage"`
	ReduceOnly      bool      `json:"reduce_only"`
	ClosePosition   bool      `json:"close_position"`
	WorkingType     string    `json:"working_type"` // MARK_PRICE, CONTRACT_PRICE
	PriceProtect    bool      `json:"price_protect"`
	OrderAction     string    `json:"order_action"` // OPEN, CLOSE, ADD, REDUCE
	PositionID      int64     `json:"position_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	FilledAt        time.Time `json:"filled_at"`
}

// TraderFill represents an individual fill record
type TraderFill struct {
	ID              int64     `json:"id"`
	TraderID        string    `json:"trader_id"`
	OrderID         int64     `json:"order_id"`
	ExchangeID      string    `json:"exchange_id"`
	ExchangeTradeID string    `json:"exchange_trade_id"`
	Symbol          string    `json:"symbol"`
	Side            string    `json:"side"`
	Price           float64   `json:"price"`
	Quantity        float64   `json:"quantity"`
	QuoteQuantity   float64   `json:"quote_quantity"`
	Commission      float64   `json:"commission"`
	RealizedPnL     float64   `json:"realized_pnl"`
	IsMaker         bool      `json:"is_maker"`
	Timestamp       time.Time `json:"timestamp"`
	CreatedAt       time.Time `json:"created_at"`
}

// OrderStore manages order data
type OrderStore struct{}

// NewOrderStore creates a new order store
func NewOrderStore() *OrderStore {
	return &OrderStore{}
}

// InitTables creates the order tables
func (s *OrderStore) InitTables() error {
	query := `
	CREATE TABLE IF NOT EXISTS trader_orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trader_id TEXT NOT NULL,
		exchange_id TEXT,
		exchange_type TEXT,
		exchange_order_id TEXT,
		client_order_id TEXT,
		symbol TEXT NOT NULL,
		side TEXT NOT NULL,
		position_side TEXT,
		type TEXT NOT NULL,
		time_in_force TEXT,
		quantity REAL NOT NULL,
		price REAL,
		stop_price REAL,
		status TEXT NOT NULL,
		filled_quantity REAL DEFAULT 0,
		avg_fill_price REAL DEFAULT 0,
		commission REAL DEFAULT 0,
		leverage INTEGER DEFAULT 1,
		reduce_only BOOLEAN DEFAULT 0,
		close_position BOOLEAN DEFAULT 0,
		working_type TEXT,
		price_protect BOOLEAN DEFAULT 0,
		order_action TEXT,
		position_id INTEGER,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		filled_at DATETIME,
		UNIQUE(exchange_id, exchange_order_id)
	);

	CREATE INDEX IF NOT EXISTS idx_orders_trader ON trader_orders(trader_id);
	CREATE INDEX IF NOT EXISTS idx_orders_symbol ON trader_orders(symbol);
	CREATE INDEX IF NOT EXISTS idx_orders_status ON trader_orders(status);
	CREATE INDEX IF NOT EXISTS idx_orders_exchange ON trader_orders(exchange_id, exchange_order_id);

	CREATE TABLE IF NOT EXISTS trader_fills (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		trader_id TEXT NOT NULL,
		order_id INTEGER,
		exchange_id TEXT,
		exchange_trade_id TEXT,
		symbol TEXT NOT NULL,
		side TEXT NOT NULL,
		price REAL NOT NULL,
		quantity REAL NOT NULL,
		quote_quantity REAL,
		commission REAL DEFAULT 0,
		realized_pnl REAL DEFAULT 0,
		is_maker BOOLEAN DEFAULT 0,
		timestamp DATETIME NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(exchange_id, exchange_trade_id)
	);

	CREATE INDEX IF NOT EXISTS idx_fills_trader ON trader_fills(trader_id);
	CREATE INDEX IF NOT EXISTS idx_fills_order ON trader_fills(order_id);
	CREATE INDEX IF NOT EXISTS idx_fills_symbol ON trader_fills(symbol);
	`
	_, err := db.Exec(query)
	return err
}
