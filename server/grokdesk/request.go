package grokdesk

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"auto-trader-ahh/paper"
)

// Candidate is one symbol in a request.
type Candidate struct {
	Symbol      string      `json:"symbol"`
	Sources     []string    `json:"sources"`
	Rank        int         `json:"scanner_rank,omitempty"`
	Price       F           `json:"price"`
	Chg24Pct    F           `json:"change_24h_pct,omitempty"`
	Range24Pct  F           `json:"range_24h_pct,omitempty"`
	QuoteVolUSD F           `json:"quote_volume_usd_24h,omitempty"`
	FundingRate F           `json:"funding_rate"`
	NextFunding int64       `json:"next_funding_ms"`
	OI          *OIInfo     `json:"oi,omitempty"`
	TF5         *TF         `json:"tf_5m,omitempty"`
	TF15        *TF         `json:"tf_15m,omitempty"`
	HTFAgrees   string      `json:"htf_15m_agrees,omitempty"` // LONG, SHORT, NONE
	SafetyLong  *SafetyView `json:"entry_safety_long,omitempty"`
	SafetyShort *SafetyView `json:"entry_safety_short,omitempty"`
	DataSource  string      `json:"data_source,omitempty"`
	DataError   string      `json:"data_error,omitempty"`
}

// PosView is an open position as the decider sees it.
type PosView struct {
	Symbol       string  `json:"symbol"`
	Side         string  `json:"side"`
	Entry        F       `json:"entry"`
	Mark         F       `json:"mark"`
	Qty          F       `json:"qty"`
	Leverage     int     `json:"leverage"`
	Margin       F       `json:"margin_usd"`
	Notional     F       `json:"notional_usd"`
	Stop         F       `json:"stop"`
	Take         F       `json:"take"`
	Liq          F       `json:"liquidation"`
	PnLUSD       F       `json:"unrealized_pnl_usd"`
	PnLPricePct  F       `json:"pnl_price_pct"`
	ROEPct       F       `json:"roe_pct"`
	PeakPricePct F       `json:"peak_price_pct"`
	PeakROEPct   F       `json:"peak_roe_pct"`
	HeldMins     F       `json:"held_mins"`
	TrailActive  *Trail  `json:"trailing,omitempty"`
	Confidence   float64 `json:"entry_confidence"`
	Reason       string  `json:"entry_reason"`
}

// Request is requests/latest.json.
type Request struct {
	Schema       string         `json:"schema"`
	RequestID    string         `json:"request_id"`
	CreatedAt    string         `json:"created_at"`
	ExpiresAt    string         `json:"expires_at"`
	PaperOnly    bool           `json:"paper_only"`
	CycleMins    int            `json:"cycle_minutes"`
	Desk         map[string]any `json:"desk"`
	Settings     Settings       `json:"settings"`
	HardCaps     Caps           `json:"hard_caps"`
	Positions    []PosView      `json:"positions"`
	Candidates   []Candidate    `json:"candidates"`
	Scanner      ScannerState   `json:"scanner"`
	RecentTrades []paper.Trade  `json:"recent_trades"`
	LastResults  []Result       `json:"last_decision_results"`
	CustomPrompt string         `json:"custom_prompt"`
	Rules        []string       `json:"rules"`
	RuleEngine   map[string]any `json:"rule_engine,omitempty"`
	Response     any            `json:"response_schema"`
}

func (d *Desk) buildRequest(now time.Time, syms []string, src map[string][]string, data map[string]*symData) *Request {
	b, s := d.B, d.S.Settings
	eq, un := b.Equity(b.Marks)
	id := now.Format("20060102T150405Z")
	exp := now.Add(time.Duration(d.C.DecisionTTLMins) * time.Minute)
	dd := 0.0
	if d.S.PeakEquity > 0 {
		dd = (d.S.PeakEquity - eq) / d.S.PeakEquity * 100
	}
	dayPct := 0.0
	if b.DayStart > 0 {
		dayPct = (eq - b.DayStart) / b.DayStart * 100
	}
	haltTxt := ""
	if b.Halted {
		haltTxt = time.UnixMilli(d.S.HaltUntil).UTC().Format(time.RFC3339)
	}
	r := &Request{
		Schema: "grokdesk.request.v1", RequestID: id, CreatedAt: now.Format(time.RFC3339), ExpiresAt: exp.Format(time.RFC3339),
		PaperOnly: true, CycleMins: d.C.CycleMinutes, Settings: s, HardCaps: d.C.Caps, Scanner: d.S.Scanner,
		CustomPrompt: d.C.Strategy.Config.CustomPrompt,
		Desk: map[string]any{
			"name": d.C.Name, "equity_usd": round(eq, 2), "cash_usd": round(b.Cash, 2), "unrealized_pnl_usd": round(un, 2),
			"realized_pnl_usd": round(b.Realized, 2), "initial_equity_usd": b.Initial, "day_start_equity_usd": round(b.DayStart, 2),
			"day_pnl_pct": round(dayPct, 2), "peak_equity_usd": round(d.S.PeakEquity, 2), "drawdown_pct": round(dd, 2),
			"entries_halted_until": haltTxt, "halt_reason": d.S.HaltReason, "killed": b.Killed, "open_positions": len(b.Positions),
			"closed_trades": len(b.Trades), "fees_paid_usd": round(b.Fees, 2), "funding_paid_usd": round(b.FundingPaid, 4),
			"slots_free": s.MaxPositions - len(b.Positions), "pending_entries": len(d.S.Pending),
		},
		Positions:    []PosView{},
		Candidates:   []Candidate{},
		RecentTrades: lastTrades(b.Trades, 6),
		LastResults:  lastResults(d.S.Results, 8),
	}
	for _, sym := range d.positionSymbols() {
		pos := b.Positions[sym]
		mark := d.prem[sym].Mark
		if mark <= 0 {
			mark = pos.Mark
		}
		m := d.meta(sym, pos)
		pv := PosView{Symbol: sym, Side: pos.Side, Entry: F(pos.Entry), Mark: F(mark), Qty: F(pos.Qty), Leverage: pos.Leverage,
			Margin: F(pos.Margin), Notional: F(pos.Qty * pos.Entry), Stop: F(pos.Stop), Take: F(pos.Take), Liq: F(pos.Liq),
			PnLUSD: F(pos.Unrealized(mark)), PnLPricePct: F(favPct(pos.Side, pos.Entry, mark)),
			ROEPct: F(favPct(pos.Side, pos.Entry, mark) * float64(pos.Leverage)), PeakPricePct: F(favPct(pos.Side, pos.Entry, m.PeakPrice)),
			PeakROEPct: F(m.PeakROE), HeldMins: F(float64(now.UnixMilli()-pos.OpenTime) / 60000), Confidence: m.Confidence, Reason: m.Reason}
		if m.TrailDistance > 0 {
			pv.TrailActive = &Trail{m.TrailActivate, m.TrailDistance}
		}
		r.Positions = append(r.Positions, pv)
	}
	rank := map[string]ScanEntry{}
	for _, e := range d.S.Scanner.Ranking {
		rank[e.Symbol] = e
	}
	for _, sym := range syms {
		p := d.prem[sym]
		c := Candidate{Symbol: sym, Sources: src[sym], Price: F(p.Mark), FundingRate: F(p.FundingRate), NextFunding: p.NextFunding}
		if e, ok := rank[sym]; ok {
			c.Rank, c.Chg24Pct, c.Range24Pct, c.QuoteVolUSD = e.Rank, e.Chg24Pct, e.Range24Pct, e.QuoteVolUSD
		} else if t, ok := d.tick[sym]; ok && t.Low > 0 {
			c.Chg24Pct, c.Range24Pct, c.QuoteVolUSD = F(t.ChangePct), F((t.High-t.Low)/t.Low*100), F(t.QuoteVolume)
		}
		sd := data[sym]
		c.DataSource = d.M.Sources["klines:"+sym]
		if sd == nil || sd.err != "" {
			c.DataError = errOf(sd)
		}
		if sd != nil && sd.tf5 != nil {
			c.TF5, c.TF15, c.OI = sd.tf5, sd.tf15, sd.oi
			l := entrySafety(true, sd.tf5, sd.oi, p.Mark, s)
			sh := entrySafety(false, sd.tf5, sd.oi, p.Mark, s)
			c.SafetyLong, c.SafetyShort = &l, &sh
			c.HTFAgrees = "NONE"
			if sd.tf15 != nil && sd.tf15.Bars > 0 {
				if sd.tf15.Trend == "UP" && sd.tf5.Trend == "UP" {
					c.HTFAgrees = "LONG"
				} else if sd.tf15.Trend == "DOWN" && sd.tf5.Trend == "DOWN" {
					c.HTFAgrees = "SHORT"
				}
			}
		}
		r.Candidates = append(r.Candidates, c)
	}
	r.Rules = []string{
		"Paper money only. Entries happen ONLY from decisions; the desk manages SL/TP/trailing/guaranteed-profit between decisions.",
		"A decision file is accepted only if request_id is this request (or, when accept_prev_requests>0, a recent one) and expires_at is in the future.",
		"size_pct = margin as % of equity (notional = margin x leverage). Per-trade loss at the stop is capped at settings.max_risk_per_trade_pct of equity; size is scaled down if needed.",
		"SL is mandatory (sl_pct = price distance in %, or absolute sl). SL is clamped to [min_sl_pct, max_sl_pct] and to 90% of the liquidation distance (90/leverage %).",
		"TP optional only if trailing {activate_pct, distance_pct} is given (let winners run). Otherwise tp_pct must give reward/risk >= settings.min_risk_reward.",
		fmt.Sprintf("entry_safety warnings still appear, but only %.0f%% of their penalty points are subtracted from confidence (unless price already moved against the trade by more than %.2f%% in the confirm window, in which case the full penalty applies). Result must be >= min_confidence (now %.0f).", s.SafetyPenaltyScale*100, s.PriceStabilityPct, s.MinConfidence),
		fmt.Sprintf("Signal confirmation: confidence < %.0f waits %ds, then hard-rejects only if price moved AGAINST the trade by more than %.2f%% (a same-size move in our favor is allowed).", s.HighConfThreshold, s.ConfirmDelaySec, s.PriceStabilityPct),
		fmt.Sprintf("Guaranteed profit (%s): once the peak gain reaches %.2f%% the desk closes if gain falls to %.2f%%.", s.GPUnit, s.GPActivate, s.GPMin),
		"CLOSE inside the noise zone (pnl between lower/upper bound) is blocked unless confidence >= high_confidence_close_threshold, or the loss is beyond the lower bound / profit above the upper bound.",
		"Optional top-level 'settings' (partial) retunes settings within hard_caps; optional 'watch' (<=4 symbols) adds symbols to the next requests for 6h. Any listed USDT perp with enough 24h volume can be traded; the desk fetches its data on demand.",
		"long_score/short_score (0-4): trend(EMA9/21+price), MACD hist sign, RSI side (not extreme), volume ratio >= min.",
	}
	if rc := d.C.Rules; rc.Enabled {
		r.RuleEngine = map[string]any{
			"strategy": rc.Name, "active": true, "config": rc,
			"note":         "The desk opens rule entries ITSELF at each 15m and 1h close (see STRATEGY.md). The decider must NOT open discretionary LONG/SHORT; write HOLD.",
			"last_scan_at": d.S.Rules.ScannedAt, "last_bar_close_ms": d.S.Rules.LastBarClose, "signals": d.S.Rules.Signals,
			"by_interval": d.S.Rules.ByInterval,
		}
		r.Rules = append([]string{fmt.Sprintf("RULE ENGINE ACTIVE (%s): entries are mechanical and made by the desk at each 15m and 1h bar close; decider writes HOLD only (no LONG/SHORT, no settings changes) unless Palm says otherwise.", rc.Name)}, r.Rules...)
	}
	r.Response = map[string]any{
		"request_id": id, "decided_at": "RFC3339", "expires_at": "RFC3339 (<= now+30m)",
		"settings": map[string]any{"max_positions": 3}, "watch": []string{"SYMBOLUSDT"},
		"decisions": []Decision{{Symbol: "SYMBOLUSDT", Action: "LONG|SHORT|CLOSE|HOLD", Confidence: 80, Leverage: 10, SizePct: 20, SLPct: 3, TPPct: 12,
			Trailing: &Trail{ActivatePct: 2, DistancePct: 1}, Reason: "short why"}},
	}
	return r
}

func lastTrades(t []paper.Trade, n int) []paper.Trade {
	if len(t) > n {
		t = t[len(t)-n:]
	}
	return append([]paper.Trade{}, t...)
}

func lastResults(r []Result, n int) []Result {
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return append([]Result{}, r...)
}

func (d *Desk) writeRequest(r *Request) error {
	dir := d.C.path("requests")
	if err := writeJSONAtomic(filepath.Join(dir, r.RequestID+".json"), r); err != nil {
		return err
	}
	if err := writeJSONAtomic(filepath.Join(dir, "latest.json"), r); err != nil {
		return err
	}
	d.S.PrevRequests = append([]string{d.S.Latest}, d.S.PrevRequests...)
	if d.S.Latest == "" {
		d.S.PrevRequests = d.S.PrevRequests[1:]
	}
	if len(d.S.PrevRequests) > 6 {
		d.S.PrevRequests = d.S.PrevRequests[:6]
	}
	d.S.Latest = r.RequestID
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), "Z.json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > 300 {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
	return nil
}
