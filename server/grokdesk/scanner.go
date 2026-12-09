package grokdesk

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type oiEntry struct {
	at   time.Time
	info *OIInfo
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// scan ranks liquid USDT perps by 24h volatility, move, volume and open-interest change
// (the desk's version of smart_find with OI). Seeds are kept when they rank.
func (d *Desk) scan(ctx context.Context) error {
	sc := d.C.Scanner
	ticks, err := d.M.Tickers(ctx)
	if err != nil {
		return fmt.Errorf("tickers: %w", err)
	}
	excl := map[string]bool{}
	for _, s := range sc.ExcludeSymbols {
		excl[strings.ToUpper(s)] = true
	}
	d.tick = map[string]Ticker{}
	var tradable map[string]bool
	if d.Tradable != nil {
		if m, err := d.Tradable(ctx); err != nil {
			d.logf("scanner: order-exchange symbol list unavailable, ranking unfiltered: %v", err)
		} else {
			tradable = m
		}
	}
	dropped := 0
	type row struct {
		t     Ticker
		rng   float64
		pre   float64
		oi1h  float64
		oi4h  float64
		score float64
	}
	var rows []*row
	for _, t := range ticks {
		d.tick[t.Symbol] = t
		if !strings.HasSuffix(t.Symbol, "USDT") || excl[t.Symbol] || t.Last <= 0 || t.Low <= 0 || t.QuoteVolume < sc.MinQuoteVolUSD {
			continue
		}
		if _, ok := d.prem[t.Symbol]; !ok {
			continue
		}
		if tradable != nil && !tradable[t.Symbol] {
			dropped++
			continue
		}
		r := &row{t: t, rng: (t.High - t.Low) / t.Low * 100}
		r.pre = 0.5*clamp(r.rng, 0, 80) + 0.3*clamp(math.Abs(t.ChangePct), 0, 50) + 3*math.Log10(t.QuoteVolume/1e6)
		if sc.ScoreMode == "plain" {
			r.pre = 0.5*r.rng + 0.3*math.Abs(t.ChangePct) + 3*math.Log10(t.QuoteVolume/1e6)
		}
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return fmt.Errorf("scanner universe empty")
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].pre > rows[j].pre })
	pf := sc.OIPrefilter
	if pf > len(rows) {
		pf = len(rows)
	}
	pool := rows[:pf]
	seed := map[string]bool{}
	for _, s := range d.C.Seeds {
		seed[s] = true
	}
	for i := pf; i < len(rows) && i < sc.SeedRankLimit; i++ {
		if seed[rows[i].t.Symbol] {
			pool = append(pool, rows[i])
		}
	}
	for _, r := range pool {
		if sc.ScoreMode == "plain" {
			r.score = r.pre
			continue
		}
		vals, ts, err := d.M.OIHist(ctx, r.t.Symbol)
		if err == nil {
			pc := 0.0
			if len(vals) > 0 {
				pc = r.t.ChangePct
			}
			info := oiFromHist(vals, ts, pc)
			r.oi1h, r.oi4h = float64(info.Change1hPct), float64(info.Change4hPct)
		}
		time.Sleep(120 * time.Millisecond)
		r.score = r.pre + 0.4*clamp(r.oi1h, -15, 25) + 0.2*clamp(r.oi4h, -20, 40)
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i].score > pool[j].score })
	rank := make([]ScanEntry, 0, len(pool))
	var selected []string
	seeds := 0
	for i, r := range pool {
		e := ScanEntry{Rank: i + 1, Symbol: r.t.Symbol, Price: F(r.t.Last), QuoteVolUSD: F(r.t.QuoteVolume), Chg24Pct: F(r.t.ChangePct),
			Range24Pct: F(r.rng), OI1hPct: F(r.oi1h), OI4hPct: F(r.oi4h), Score: F(r.score), Seed: seed[r.t.Symbol]}
		if i < sc.TopN {
			e.Selected = true
		} else if e.Seed && i < sc.SeedRankLimit && seeds < 4 {
			e.Selected = true
			seeds++
		}
		if e.Selected {
			selected = append(selected, e.Symbol)
		}
		if i < 30 || e.Selected {
			rank = append(rank, e)
		}
	}
	d.S.Scanner = ScannerState{UpdatedMS: time.Now().UnixMilli(), Universe: len(rows), Ranking: rank, Selected: selected}
	if tradable != nil {
		d.logf("scanner: universe=%d (dropped %d not tradable on the order exchange) selected=%v", len(rows), dropped, selected)
	} else {
		d.logf("scanner: universe=%d selected=%v", len(rows), selected)
	}
	return nil
}

func (d *Desk) scannerDue() bool {
	if !d.C.Scanner.Enabled {
		return len(d.S.Scanner.Selected) == 0
	}
	age := time.Since(time.UnixMilli(d.S.Scanner.UpdatedMS))
	if rr := d.C.Scanner.RerankMins; rr > 0 && age >= time.Duration(rr)*time.Minute-rerankSlack {
		return true
	}
	return d.S.Scanner.UpdatedMS == 0 || age >= time.Duration(d.C.Scanner.RefreshMins)*time.Minute
}

// rerankSlack lets a cycle that fires a few seconds early (cycle_delay jitter) still count as a full RerankMins.
const rerankSlack = 20 * time.Second

// requestSymbols is scanner picks + open positions + decider watchlist + seeds when the scanner is off.
func (d *Desk) requestSymbols(now time.Time) (syms []string, src map[string][]string) {
	src = map[string][]string{}
	add := func(s, why string) {
		if _, ok := d.prem[s]; !ok {
			return
		}
		if len(src[s]) == 0 {
			syms = append(syms, s)
		}
		src[s] = append(src[s], why)
	}
	for s := range d.B.Positions {
		add(s, "position")
	}
	for _, s := range d.S.Scanner.Selected {
		add(s, "scanner")
	}
	if !d.C.Scanner.Enabled || len(d.S.Scanner.Selected) == 0 {
		for _, s := range d.C.Seeds {
			add(s, "seed")
		}
	}
	for s, until := range d.S.Watch {
		if until < now.UnixMilli() {
			delete(d.S.Watch, s)
			continue
		}
		add(s, "watch")
	}
	for _, s := range d.C.Seeds {
		if len(src[s]) > 0 {
			src[s] = append(src[s], "seed")
		}
	}
	if len(syms) > d.C.Scanner.MaxRequestSymbol {
		syms = syms[:d.C.Scanner.MaxRequestSymbol]
	}
	return
}
