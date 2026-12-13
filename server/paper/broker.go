// Package paper is a perpetual-futures paper broker.
// Fills pay taker fees and adverse slippage. Funding is applied when a
// position is open. State can be stored in SQLite.
package paper

import (
	"fmt"
	"time"
)

// Position is one open perp. One position per symbol.
type Position struct {
	Symbol      string  `json:"symbol"`
	Side        string  `json:"side"`
	Qty         float64 `json:"qty"`
	Entry       float64 `json:"entry"`
	Leverage    int     `json:"leverage"`
	Margin      float64 `json:"margin"`
	Stop        float64 `json:"stop"`
	Take        float64 `json:"take"`
	Liq         float64 `json:"liq"`
	OpenTime    int64   `json:"open_time"`
	EntryFee    float64 `json:"entry_fee"`
	Funding     float64 `json:"funding"`
	LastFunding int64   `json:"last_funding"`
	Mark        float64 `json:"mark"`
}

// Trade is a closed round trip. NetPnL includes fees and funding allocated to it.
type Trade struct {
	Symbol    string  `json:"symbol"`
	Side      string  `json:"side"`
	Qty       float64 `json:"qty"`
	Entry     float64 `json:"entry"`
	Exit      float64 `json:"exit"`
	OpenTime  int64   `json:"open_time"`
	CloseTime int64   `json:"close_time"`
	NetPnL    float64 `json:"net_pnl"`
	Fees      float64 `json:"fees"`
	Funding   float64 `json:"funding"`
	Reason    string  `json:"reason"`
}

// Pending is an order scheduled for a later bar's open.
type Pending struct {
	Symbol    string  `json:"symbol"`
	Kind      string  `json:"kind"` // open or close
	Side      string  `json:"side"`
	Notional  float64 `json:"notional"`
	Leverage  int     `json:"leverage"`
	Stop      float64 `json:"stop"`
	Take      float64 `json:"take"`
	ExecuteAt int64   `json:"execute_at"`
	Reason    string  `json:"reason"`
}

// Broker is the in-memory ledger.
type Broker struct {
	Initial      float64
	Cash         float64
	Realized     float64
	Fees         float64
	FundingPaid  float64
	FeeRate      float64
	Slippage     float64
	Positions    map[string]*Position
	Trades       []Trade
	DayKey       string
	dayNum       int64
	DayStart     float64
	Halted       bool
	Killed       bool
	Marks        map[string]float64
	UpdatedAt    time.Time
	Liquidations int
	// TakeThrough (fraction, e.g. 0.0002 = 2 bps) makes the take-profit need a trade-through: the price must go
	// this far past the target. Set by a live desk whose exchange target is a resting limit; not persisted.
	TakeThrough float64 `json:"-"`
	// Real holds the live-execution model of a paper desk (see Realism). Nil keeps the legacy model
	// (fee_bps + slippage_bps on every fill). Not persisted: the desk sets it from its config at start.
	Real *Realism `json:"-"`
}

// Realism models how live-c's real Binance orders fill, measured on its real fills (pass 43, Dec 8 2026):
// market entries and stop exits pay the taker fee, the reduce-only post-only take-profit limit pays the maker
// fee and fills exactly at the target (only once price trades through it), stop exits fill StopSlip worse than
// the trigger, other market exits (time limit, signal, kill) pay ExitSlip.
type Realism struct {
	TakerRate float64 // fraction, e.g. 0.0005 = 5 bps
	MakerRate float64 // fraction, e.g. 0.0002 = 2 bps
	EntrySlip float64 // fraction, adverse on market entries
	StopSlip  float64 // fraction, adverse past the stop trigger (or past a gapped open)
	ExitSlip  float64 // fraction, adverse on other market exits
}

// exitFill returns the exit price and fee rate for a close at mid with this reason.
func (b *Broker) exitFill(side string, mid float64, reason string) (float64, float64) {
	r := b.Real
	if r == nil {
		return adverse(mid, side, false, b.Slippage), b.FeeRate
	}
	switch reason {
	case "take_profit":
		return mid, r.MakerRate // resting limit at the target: exact price, maker fee
	case "stop_loss", "trailing_stop":
		return adverse(mid, side, false, r.StopSlip), r.TakerRate
	case "liquidation":
		return mid, r.TakerRate
	}
	return adverse(mid, side, false, r.ExitSlip), r.TakerRate
}

// NewBroker creates a flat account. feeBps and slippageBps are basis points.
func NewBroker(equity, feeBps, slippageBps float64) *Broker {
	if equity <= 0 {
		equity = 10000
	}
	return &Broker{
		Initial:   equity,
		Cash:      equity,
		FeeRate:   feeBps / 10000,
		Slippage:  slippageBps / 10000,
		Positions: map[string]*Position{},
		Marks:     map[string]float64{},
		DayStart:  equity,
		UpdatedAt: time.Now().UTC(),
	}
}

// Equity returns mark-to-market equity and unrealized PnL.
// Two or fewer positions are summed in symbol order without a heap allocation.
func (b *Broker) Equity(marks map[string]float64) (float64, float64) {
	switch len(b.Positions) {
	case 0:
		return b.Cash, 0
	case 1:
		for sym, pos := range b.Positions {
			u := pos.mtm(marks, sym)
			eq := b.Cash
			eq += pos.Margin + u
			return eq, u
		}
	case 2:
		var s1, s2 string
		var p1, p2 *Position
		i := 0
		for sym, pos := range b.Positions {
			if i == 0 {
				s1, p1 = sym, pos
			} else {
				s2, p2 = sym, pos
			}
			i++
		}
		if s1 > s2 {
			s1, s2 = s2, s1
			p1, p2 = p2, p1
		}
		u1 := p1.mtm(marks, s1)
		u2 := p2.mtm(marks, s2)
		eq := b.Cash
		eq += p1.Margin + u1
		eq += p2.Margin + u2
		return eq, u1 + u2
	default:
		eq := b.Cash
		var unreal float64
		for _, sym := range b.symbols() {
			pos := b.Positions[sym]
			u := pos.mtm(marks, sym)
			unreal += u
			eq += pos.Margin + u
		}
		return eq, unreal
	}
	return b.Cash, 0
}

func (p *Position) mtm(marks map[string]float64, sym string) float64 {
	px := p.Entry
	if marks != nil {
		if v, ok := marks[sym]; ok && v > 0 {
			px = v
		}
	} else if p.Mark > 0 {
		px = p.Mark
	}
	return p.Unrealized(px)
}

func (b *Broker) symbols() []string {
	n := len(b.Positions)
	if n == 0 {
		return nil
	}
	if n == 1 {
		for s := range b.Positions {
			return []string{s}
		}
	}
	if n == 2 {
		var a, c string
		i := 0
		for s := range b.Positions {
			if i == 0 {
				a = s
			} else {
				c = s
			}
			i++
		}
		if a > c {
			a, c = c, a
		}
		return []string{a, c}
	}
	syms := make([]string, 0, n)
	for s := range b.Positions {
		syms = append(syms, s)
	}
	for i := 1; i < len(syms); i++ {
		j := i
		for j > 0 && syms[j] < syms[j-1] {
			syms[j], syms[j-1] = syms[j-1], syms[j]
			j--
		}
	}
	return syms
}

// Unrealized is the open gross PnL at mid price, before exit costs.
func (p *Position) Unrealized(mid float64) float64 {
	if p.Side == "short" {
		return (p.Entry - mid) * p.Qty
	}
	return (mid - p.Entry) * p.Qty
}

// Open establishes a position. notional is the target filled notional.
func (b *Broker) Open(symbol, side string, notional, mid float64, leverage int, stop, take float64, ts int64) (*Position, error) {
	if b.Killed {
		return nil, fmt.Errorf("kill switch is on")
	}
	if b.Halted {
		return nil, fmt.Errorf("daily loss stop is on")
	}
	if side != "long" && side != "short" {
		return nil, fmt.Errorf("side must be long or short")
	}
	if _, ok := b.Positions[symbol]; ok {
		return nil, fmt.Errorf("position already open on %s", symbol)
	}
	if notional <= 0 || mid <= 0 {
		return nil, fmt.Errorf("notional and price must be positive")
	}
	if leverage <= 0 {
		leverage = 1
	}
	slip, rate := b.Slippage, b.FeeRate
	if b.Real != nil {
		slip, rate = b.Real.EntrySlip, b.Real.TakerRate
	}
	fill := adverse(mid, side, true, slip)
	qty := notional / fill
	margin := notional / float64(leverage)
	fee := notional * rate
	if margin+fee > b.Cash+1e-8 {
		return nil, fmt.Errorf("insufficient cash: need %.2f have %.2f", margin+fee, b.Cash)
	}
	b.Cash -= margin + fee
	b.Fees += fee
	pos := &Position{
		Symbol:   symbol,
		Side:     side,
		Qty:      qty,
		Entry:    fill,
		Leverage: leverage,
		Margin:   margin,
		Stop:     stop,
		Take:     take,
		Liq:      liquidationPrice(fill, leverage, side),
		OpenTime: ts,
		EntryFee: fee,
		Mark:     mid,
	}
	b.Positions[symbol] = pos
	b.Marks[symbol] = mid
	b.UpdatedAt = time.UnixMilli(ts).UTC()
	return pos, nil
}

// Close exits at mid, then applies adverse slippage. reason is stored on the trade.
func (b *Broker) Close(symbol string, mid float64, ts int64, reason string) (*Trade, error) {
	pos, ok := b.Positions[symbol]
	if !ok {
		return nil, fmt.Errorf("no position on %s", symbol)
	}
	if mid <= 0 {
		return nil, fmt.Errorf("price must be positive")
	}
	exit, exitRate := b.exitFill(pos.Side, mid, reason)
	var gross float64
	if pos.Side == "long" {
		gross = (exit - pos.Entry) * pos.Qty
	} else {
		gross = (pos.Entry - exit) * pos.Qty
	}
	exitFee := exit * pos.Qty * exitRate
	net := gross - pos.EntryFee - exitFee - pos.Funding
	b.Cash += pos.Margin + gross - exitFee
	b.Fees += exitFee
	b.Realized += net
	if reason == "liquidation" {
		b.Liquidations++
	}
	tr := Trade{
		Symbol:    symbol,
		Side:      pos.Side,
		Qty:       pos.Qty,
		Entry:     pos.Entry,
		Exit:      exit,
		OpenTime:  pos.OpenTime,
		CloseTime: ts,
		NetPnL:    net,
		Fees:      pos.EntryFee + exitFee,
		Funding:   pos.Funding,
		Reason:    reason,
	}
	delete(b.Positions, symbol)
	b.Trades = append(b.Trades, tr)
	b.Marks[symbol] = mid
	b.UpdatedAt = time.UnixMilli(ts).UTC()
	return &tr, nil
}

// ApplyFunding charges or credits funding for an open position.
// A positive rate makes longs pay and shorts receive. Notional uses the mark.
func (b *Broker) ApplyFunding(symbol string, mark, rate float64, ts int64) {
	pos := b.Positions[symbol]
	if pos == nil || ts < pos.OpenTime || ts <= pos.LastFunding || mark <= 0 {
		return
	}
	pay := mark * pos.Qty * rate
	if pos.Side == "short" {
		pay = -pay
	}
	b.Cash -= pay
	pos.Funding += pay
	b.FundingPaid += pay
	pos.LastFunding = ts
	pos.Mark = mark
	b.Marks[symbol] = mark
}

// Intrabar exits a position if this bar's open/high/low reaches liquidation,
// the stop, or the target. If stop and target are both inside the bar, the
// stop is taken.
func (b *Broker) Intrabar(symbol string, open, high, low float64, ts int64) (*Trade, error) {
	pos := b.Positions[symbol]
	if pos == nil {
		return nil, nil
	}
	px, reason, hit := stopExitThrough(pos, open, high, low, b.TakeThrough)
	if !hit {
		return nil, nil
	}
	return b.Close(symbol, px, ts, reason)
}

// Mark stores the latest mid prices.
func (b *Broker) Mark(marks map[string]float64) {
	if b.Marks == nil {
		b.Marks = map[string]float64{}
	}
	for sym, px := range marks {
		if px <= 0 {
			continue
		}
		b.Marks[sym] = px
		if pos := b.Positions[sym]; pos != nil {
			pos.Mark = px
		}
	}
}

// RollDay resets the daily-loss latch on a new UTC day and halts entries
// once equity is down dailyLossPct from the day-start equity.
func (b *Broker) RollDay(ts int64, dailyLossPct float64) {
	eq, _ := b.Equity(b.Marks)
	// Integer UTC day avoids formatting a date on every bar. The formatted
	// key is refreshed only when the day number changes, and it matches
	// time.UnixMilli(ts).UTC().Format("2006-01-02").
	dayNum := ts / 86_400_000
	if dayNum != b.dayNum || b.DayKey == "" {
		day := time.UnixMilli(ts).UTC().Format("2006-01-02")
		b.dayNum = dayNum
		if b.DayKey != day {
			b.DayKey = day
			b.DayStart = eq
			b.Halted = false
		}
	}
	if b.Killed || dailyLossPct <= 0 || b.DayStart <= 0 {
		return
	}
	if (eq-b.DayStart)/b.DayStart <= -dailyLossPct/100 {
		b.Halted = true
	}
}

// Flatten closes every position at the given mids.
func (b *Broker) Flatten(marks map[string]float64, ts int64, reason string) {
	syms := make([]string, 0, len(b.Positions))
	for s := range b.Positions {
		syms = append(syms, s)
	}
	for _, s := range syms {
		px := marks[s]
		if px <= 0 {
			px = b.Positions[s].Mark
		}
		if px <= 0 {
			px = b.Positions[s].Entry
		}
		_, _ = b.Close(s, px, ts, reason)
	}
}

func adverse(mid float64, side string, opening bool, slip float64) float64 {
	buy := (opening && side == "long") || (!opening && side == "short")
	if buy {
		return mid * (1 + slip)
	}
	return mid * (1 - slip)
}

func liquidationPrice(entry float64, lev int, side string) float64 {
	if lev <= 1 {
		if side == "long" {
			return entry * 0.05
		}
		return entry * 5
	}
	m := 0.9 / float64(lev)
	if side == "long" {
		return entry * (1 - m)
	}
	return entry * (1 + m)
}

func stopExit(pos *Position, open, high, low float64) (float64, string, bool) {
	return stopExitThrough(pos, open, high, low, 0)
}

// TakeHit reports whether px reached the target, needing a trade-through of thr (fraction) past it.
func TakeHit(side string, take, px, thr float64) bool {
	if take <= 0 {
		return false
	}
	if side == "long" {
		return px >= take*(1+thr)
	}
	return px <= take*(1-thr)
}

// stopExitThrough is stopExit with a take-profit trade-through threshold (0 = touch).
func stopExitThrough(pos *Position, open, high, low, thr float64) (float64, string, bool) {
	if pos.Side == "long" {
		if pos.Liq > 0 && open <= pos.Liq {
			return open, "liquidation", true
		}
		if pos.Stop > 0 && open <= pos.Stop {
			return open, "stop_loss", true
		}
		if TakeHit("long", pos.Take, open, thr) { // AT-17: a gap through the target at the open fills first
			return open, "take_profit", true
		}
		// The open has not gapped through the stop or liquidation. Price falls
		// from the open, so the higher level is first: the stop when it lies
		// between the open and liquidation, and liquidation only when it is
		// closer or there is no stop.
		if px, reason, ok := nearerAdverse(pos, low, true); ok {
			return px, reason, true
		}
		if TakeHit("long", pos.Take, high, thr) {
			return pos.Take, "take_profit", true
		}
		return 0, "", false
	}
	if pos.Liq > 0 && open >= pos.Liq {
		return open, "liquidation", true
	}
	if pos.Stop > 0 && open >= pos.Stop {
		return open, "stop_loss", true
	}
	if TakeHit("short", pos.Take, open, thr) { // AT-17: a gap through the target at the open fills first
		return open, "take_profit", true
	}
	// The open has not gapped through the stop or liquidation. Price rises
	// from the open, so the lower level is first.
	if px, reason, ok := nearerAdverse(pos, high, false); ok {
		return px, reason, true
	}
	if TakeHit("short", pos.Take, low, thr) {
		return pos.Take, "take_profit", true
	}
	return 0, "", false
}

// nearerAdverse is the stop or liquidation price reaches first while travelling
// from the open to extreme. down is a long (extreme is the bar's low). The
// caller has already returned if the open gapped through either level, so both
// levels that exist sit on the adverse side of the open. The stop fills when it
// is nearer (the normal case: it lies between the open and liquidation).
// Liquidation fills when it is nearer, or there is no stop.
func nearerAdverse(pos *Position, extreme float64, down bool) (float64, string, bool) {
	var stopHit, liqHit bool
	if down {
		stopHit = pos.Stop > 0 && extreme <= pos.Stop
		liqHit = pos.Liq > 0 && extreme <= pos.Liq
	} else {
		stopHit = pos.Stop > 0 && extreme >= pos.Stop
		liqHit = pos.Liq > 0 && extreme >= pos.Liq
	}
	// Closer to the open: higher price for a long, lower price for a short.
	stopCloser := pos.Stop > 0 && (pos.Liq <= 0 || (down && pos.Stop >= pos.Liq) || (!down && pos.Stop <= pos.Liq))
	if stopHit && stopCloser {
		return pos.Stop, "stop_loss", true
	}
	if liqHit {
		return pos.Liq, "liquidation", true
	}
	if stopHit {
		return pos.Stop, "stop_loss", true
	}
	return 0, "", false
}
