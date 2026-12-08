package grokdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Tradable universe: only symbols that are TRADING USDT-M perpetuals on Binance (exchangeInfo) may be
// traded, whichever source (Binance or the Gate.io fallback) supplies the data. Gate lists coins that
// Binance does not (BVOL, MNT, ...) and prices them differently, so during the Dec 5 2026 Binance 418 ban
// the desks traded phantom symbols. The list is cached on disk (shared with pdesk, same dir as the ban file),
// refreshed at most once a day with a single non-retried call, and the last cached copy is kept if a refresh
// fails. With no list at all the Gate path fails closed (it never means "all Gate symbols").

const (
	// One exchangeInfo call per hour (weight 1) so delisted or halted coins drop out the same hour (was 24h).
	universeMaxAge   = time.Hour
	universeMinRetry = 10 * time.Minute
)

func universePath() string {
	if p := os.Getenv("GROKDESK_UNIVERSE_FILE"); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(banFilePath()), "binance_universe.json")
}

type universeFile struct {
	FetchedMS int64    `json:"fetched_ms"`
	Source    string   `json:"source"`
	Filter    string   `json:"filter"`
	Symbols   []string `json:"symbols"`
	// Rules are the exchange filters of each listed symbol (tick, lot step, min qty/notional). The paper
	// realism model rounds orders with them exactly like the live runner. Absent in files written before Dec 8 2026.
	Rules map[string]uniRule `json:"rules,omitempty"`
}

type uniRule struct {
	Tick        float64 `json:"tick"`
	Step        float64 `json:"step"`
	MinQty      float64 `json:"min_qty"`
	MaxQty      float64 `json:"max_qty"`
	MinNotional float64 `json:"min_notional"`
}

var uni struct {
	sync.Mutex
	path     string
	mod      time.Time
	size     int64
	set      map[string]bool
	rules    map[string]uniRule
	fetched  int64
	lastTry  time.Time
	triedFor string
}

// loadUniverse returns the cached set (nil when there is no usable list) and when it was fetched (ms).
func loadUniverse() (map[string]bool, int64) {
	uni.Lock()
	defer uni.Unlock()
	p := universePath()
	fi, err := os.Stat(p)
	if err != nil {
		if uni.path == p && uni.set != nil {
			return uni.set, uni.fetched // file vanished: keep what we have in memory
		}
		return nil, 0
	}
	if uni.path == p && uni.set != nil && fi.ModTime().Equal(uni.mod) && fi.Size() == uni.size {
		return uni.set, uni.fetched
	}
	b, err := os.ReadFile(p)
	var f universeFile
	if err != nil || json.Unmarshal(b, &f) != nil || len(f.Symbols) == 0 {
		if uni.path == p && uni.set != nil {
			return uni.set, uni.fetched // unreadable/corrupt: keep the last good copy
		}
		return nil, 0
	}
	set := make(map[string]bool, len(f.Symbols))
	for _, s := range f.Symbols {
		set[s] = true
	}
	uni.path, uni.mod, uni.size, uni.set, uni.fetched, uni.rules = p, fi.ModTime(), fi.Size(), set, f.FetchedMS, f.Rules
	return set, f.FetchedMS
}

// symRulesCached returns the cached exchange filters of sym from the universe file (ok=false when unknown).
func symRulesCached(sym string) (SymRules, bool) {
	loadUniverse()
	uni.Lock()
	defer uni.Unlock()
	r, ok := uni.rules[sym]
	if !ok || !uni.set[sym] {
		return SymRules{}, false
	}
	return SymRules{Symbol: sym, Status: "TRADING", Step: r.Step, MinQty: r.MinQty, MaxQty: r.MaxQty, Tick: r.Tick, MinNotional: r.MinNotional}, true
}

// tradableSet is nil when no list is available.
func tradableSet() map[string]bool { s, _ := loadUniverse(); return s }

// strictTradable is the Gate-path guard: no list means nothing is tradable.
func strictTradable(sym string) bool {
	s := tradableSet()
	return s != nil && s[sym]
}

func notTradableErr(sym string) error {
	return fmt.Errorf("%s is not a TRADING USDT-M perpetual on Binance (universe guard)", sym)
}

// parseExchangeInfo extracts TRADING USDT-M perpetual symbols (PERPETUAL and Binance's TRADIFI_PERPETUAL).
func parseExchangeInfo(rows []exInfoSym) []string {
	var out []string
	for _, r := range rows {
		if r.Status == "TRADING" && r.QuoteAsset == "USDT" && (r.ContractType == "PERPETUAL" || r.ContractType == "TRADIFI_PERPETUAL") && !strings.Contains(r.Symbol, "_") {
			out = append(out, r.Symbol)
		}
	}
	sort.Strings(out)
	return out
}

type exInfoSym struct {
	Symbol       string `json:"symbol"`
	Status       string `json:"status"`
	ContractType string `json:"contractType"`
	QuoteAsset   string `json:"quoteAsset"`
}

// RefreshUniverse refreshes the on-disk list when it is missing or older than 24h. One attempt, no retries;
// a 418/429 is recorded in the shared ban file by get() and is final. Any failure keeps the cached copy.
func (m *Market) RefreshUniverse(ctx context.Context) error {
	set, fetched := loadUniverse()
	if set != nil && time.Since(time.UnixMilli(fetched)) < universeMaxAge {
		return nil
	}
	uni.Lock()
	if time.Since(uni.lastTry) < universeMinRetry {
		uni.Unlock()
		return nil
	}
	uni.lastTry = time.Now()
	uni.Unlock()
	b := &Market{Base: m.Base, HTTP: m.HTTP, Tries: 1}
	var raw json.RawMessage
	if err := b.get(ctx, "/fapi/v1/exchangeInfo", url.Values{}, &raw); err != nil {
		return fmt.Errorf("exchangeInfo (keeping cached universe): %w", err)
	}
	var info struct {
		Symbols []exInfoSym `json:"symbols"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return fmt.Errorf("exchangeInfo decode (keeping cached universe): %w", err)
	}
	syms := parseExchangeInfo(info.Symbols)
	if len(syms) < 50 {
		return fmt.Errorf("exchangeInfo returned only %d tradable perps; keeping cached universe", len(syms))
	}
	f := universeFile{FetchedMS: time.Now().UnixMilli(), Source: m.Base + "/fapi/v1/exchangeInfo",
		Filter: "contractType in (PERPETUAL,TRADIFI_PERPETUAL), status=TRADING, quoteAsset=USDT", Symbols: syms,
		Rules: universeRules(raw, syms)}
	out, _ := json.Marshal(f)
	p := universePath()
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// universeRules keeps the exchange filters of the listed symbols (nil if exchangeInfo cannot be parsed for rules).
func universeRules(raw []byte, syms []string) map[string]uniRule {
	all, err := parseRules(raw)
	if err != nil {
		return nil
	}
	out := make(map[string]uniRule, len(syms))
	for _, s := range syms {
		if r, ok := all[s]; ok {
			out[s] = uniRule{Tick: r.Tick, Step: r.Step, MinQty: r.MinQty, MaxQty: r.MaxQty, MinNotional: r.MinNotional}
		}
	}
	return out
}

// markoutPrice picks a sane exit price for a position on a non-Binance symbol: Binance mark if it has one,
// else the Gate mark/last, else the last mark we held, else the entry. Returns the price and its source.
func (d *Desk) markoutPrice(ctx context.Context, sym string, entry, lastMark float64) (float64, string) {
	var bp []struct {
		Mark string `json:"markPrice"`
	}
	b := &Market{Base: d.M.Base, HTTP: d.M.HTTP, Tries: 1}
	if err := b.get(ctx, "/fapi/v1/premiumIndex", url.Values{"symbol": {sym}}, &bp); err == nil && len(bp) > 0 {
		var v float64
		fmt.Sscan(bp[0].Mark, &v)
		if v > 0 {
			return v, "binance_mark"
		}
	}
	if c, ok := gateContract(sym); ok {
		var rows []gateTicker
		if err := d.M.gateGet(ctx, "/futures/usdt/tickers", url.Values{"contract": {c}}, &rows); err == nil && len(rows) > 0 {
			var mk, last float64
			fmt.Sscan(rows[0].Mark, &mk)
			fmt.Sscan(rows[0].Last, &last)
			if mk > 0 {
				return mk, "gate_mark"
			}
			if last > 0 {
				return last, "gate_last"
			}
		}
	}
	if lastMark > 0 {
		return lastMark, "last_held_mark"
	}
	return entry, "entry"
}

// markoutNonBinance closes (at a sane price, reason "non_binance_markout") any open position whose symbol is not in
// the Binance universe and flags it in state/ledger_notes.jsonl. History is never edited. No list -> do nothing.
func (d *Desk) markoutNonBinance(ctx context.Context, now time.Time) {
	set := tradableSet()
	if set == nil {
		return
	}
	for _, sym := range d.positionSymbols() {
		if set[sym] {
			continue
		}
		pos := d.B.Positions[sym]
		px, src := d.markoutPrice(ctx, sym, pos.Entry, d.B.Marks[sym])
		d.logf("WARN %s is not a TRADING USDT-M perp on Binance: marking out %s at %.6g (%s)", sym, pos.Side, px, src)
		before := len(d.B.Trades)
		d.closePos(sym, px, now.UnixMilli(), "non_binance_markout")
		note := map[string]any{"at": now.Format(time.RFC3339), "symbol": sym, "side": pos.Side, "entry": pos.Entry, "exit_mid": px, "price_source": src,
			"note": "opened on a non-Binance symbol during the Dec 5 Binance ban (Gate fallback); marked out by the universe guard"}
		if len(d.B.Trades) > before {
			note["net_pnl"] = d.B.Trades[len(d.B.Trades)-1].NetPnL
		}
		if raw, err := json.Marshal(note); err == nil {
			if f, err := os.OpenFile(d.C.path("state", "ledger_notes.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				f.Write(append(raw, '\n'))
				f.Close()
			}
		}
		if d.Store != nil {
			d.persist()
		}
	}
}
