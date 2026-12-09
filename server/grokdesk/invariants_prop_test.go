package grokdesk

// Property tests for the grok desk (INVARIANTS.md, section "grok desk"). Seed-driven via testing/quick.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/quick"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/paper"
)

// ---------- shared Binance ban file ----------

// INV-B1: no request reaches Binance while the shared ban file says banned, including a ban that
// another process wrote a moment ago. Pre-fix, a 3 s in-process cache let calls through after another
// desk recorded a ban (counterexample: read with no ban, other desk writes ban, call within 3 s).
func TestPropNoBinanceRequestWhileBanned(t *testing.T) {
	f := func(seed int64) bool {
		resetBan()
		r := rand.New(rand.NewSource(seed))
		fx := &fakeMarketEx{handler: func(host, path string, q map[string]string, n int) fakeResp { return fakeResp{code: 200, body: "[]"} }}
		m := newFakeMarket(fx)
		for i := 0; i < 25; i++ {
			switch r.Intn(5) {
			case 0:
				writeBan(time.Now().Add(time.Duration(r.Intn(1200)-300) * time.Second))
			case 1:
				os.Remove(testBanFile)
			case 2:
				os.WriteFile(testBanFile, []byte("{not json"), 0o644)
			default:
				banned := readBanFile() > time.Now().UnixMilli()
				before := fx.count("binance:")
				var out []any
				err := m.get(context.Background(), "/fapi/v1/ticker/price", nil, &out)
				sent := fx.count("binance:") - before
				if banned && (sent != 0 || err == nil) {
					t.Logf("seed %d step %d: banned but sent=%d err=%v", seed, i, sent, err)
					return false
				}
				if !banned && sent != 1 {
					return false
				}
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

// INV-B2: the ban file only ever extends. Pre-fix, sharedBanRecord compared with an in-memory copy, so a
// stale copy overwrote another desk's longer ban with a shorter one.
func TestPropBanRecordOnlyExtends(t *testing.T) {
	f := func(seed int64) bool {
		resetBan()
		r := rand.New(rand.NewSource(seed))
		now := time.Now()
		_ = sharedBanUntil() // a desk reads the file (possibly empty) ...
		prev := now.Add(time.Duration(r.Intn(3600)) * time.Second)
		writeBan(prev) // ... then another desk records a ban
		body := `{"code":-1003,"msg":"Way too many requests; IP banned until ` + fmt.Sprint(now.Add(time.Duration(r.Intn(600))*time.Second).UnixMilli()) + `."}`
		switch r.Intn(3) {
		case 1:
			body = "rate limited"
		case 2:
			body = ""
		}
		code := 418
		if r.Intn(2) == 0 {
			code = 429
		}
		sharedBanRecord(code, body, fmt.Sprint(r.Intn(300)))
		got := readBanFile()
		if got < prev.UnixMilli() {
			t.Logf("seed %d: ban shortened from %d to %d (body %q)", seed, prev.UnixMilli(), got, body)
			return false
		}
		return got > now.UnixMilli()
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

// INV-B3: a "banned until" time written in seconds (10 digits) is honoured. Pre-fix it was read as
// milliseconds (1970), so no ban was recorded and the other desks kept calling Binance.
func TestPropBanUntilSecondsOrMillis(t *testing.T) {
	f := func(secs uint16, millis bool) bool {
		resetBan()
		until := time.Now().Add(time.Duration(60+int(secs)%3600) * time.Second)
		v := until.Unix()
		if millis {
			v = until.UnixMilli()
		}
		sharedBanRecord(418, fmt.Sprintf("IP banned until %d.", v), "")
		return readBanFile() >= until.UnixMilli()-1000
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

// INV-B4: a Binance 418/429 is final: exactly one request, and the ban is recorded for every desk.
// (Bug fixed 2026-12-04 AT-10: the Go desks retried Binance during a 418, which extends the ban.)
func TestProp418IsFinal(t *testing.T) {
	for _, code := range []int{418, 429} {
		resetBan()
		fx := &fakeMarketEx{handler: func(host, path string, q map[string]string, n int) fakeResp {
			return fakeResp{code: code, body: `{"code":-1003,"msg":"banned"}`}
		}}
		m := newFakeMarket(fx)
		var out []any
		if err := m.get(context.Background(), "/fapi/v1/klines", nil, &out); err == nil {
			t.Fatal("expected error")
		}
		if n := fx.count("binance:"); n != 1 {
			t.Fatalf("%d: %d requests, want exactly 1", code, n)
		}
		if readBanFile() <= time.Now().UnixMilli() {
			t.Fatalf("%d: ban not recorded", code)
		}
		// and nothing more is sent while it lasts, on any path
		_ = m.get(context.Background(), "/fapi/v1/premiumIndex", nil, &out)
		_, _ = m.Tickers(context.Background())
		_, _ = m.Klines(context.Background(), "XUSDT", "5m", 10)
		if n := fx.count("binance:"); n != 1 {
			t.Fatalf("%d: %d binance requests during the ban", code, n)
		}
	}
	resetBan()
}

// ---------- Binance retries before the Gate fallback (31f57c6, fix2 14:01 ICT) ----------

// INV-S1: the rule klines and the scanner tickers retry Binance up to 4 times on transient errors
// before falling back to Gate, and never fall back while a retry can still succeed. Exhaustive over
// the number of failures 0..5.
func TestBinanceRetriedFourTimesBeforeGate(t *testing.T) {
	// The stack's Gate-path universe guard (strictTradable) refuses Gate data when no universe list is
	// available, so give the test a list that contains XUSDT; the retry-before-Gate behaviour is unchanged.
	uf := filepath.Join(t.TempDir(), "binance_universe.json")
	if err := os.WriteFile(uf, []byte(fmt.Sprintf(`{"fetched_ms":%d,"symbols":["XUSDT"]}`, time.Now().UnixMilli())), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GROKDESK_UNIVERSE_FILE", uf)
	for fails := 0; fails <= 5; fails++ {
		resetBan()
		fx := &fakeMarketEx{handler: func(host, path string, q map[string]string, n int) fakeResp {
			if host == "binance" {
				if n <= fails {
					return fakeResp{code: 503, body: "busy"}
				}
				if path == "/fapi/v1/klines" {
					return fakeResp{code: 200, body: klineJSON(30, m15, time.Now(), func(int) (float64, float64, float64, float64) { return 1, 1.1, 0.9, 1 })}
				}
				return fakeResp{code: 200, body: `[{"symbol":"XUSDT","lastPrice":"1","priceChangePercent":"1","highPrice":"1.1","lowPrice":"0.9","quoteVolume":"1e9"}]`}
			}
			if strings.HasSuffix(path, "/futures/usdt/candlesticks") {
				return fakeResp{code: 200, body: `[{"t":1,"o":"1","h":"1","l":"1","c":"1","sum":"1"}]`}
			}
			return fakeResp{code: 200, body: `[{"contract":"X_USDT","last":"1","change_percentage":"1","high_24h":"1","low_24h":"1","volume_24h_quote":"1e9","mark_price":"1"}]`}
		}}
		d := propDesk(t, fx, Caps{MaxLeverage: 10, MaxPositionPct: 50, MaxPositions: 4, MaxRiskPerTradePct: 10, MinSLPctFloor: 0.5, MaxTPPct: 100})
		_, src, err := d.klinesQ(context.Background(), "XUSDT", "15m", 30)
		want := "binance"
		if fails >= 4 {
			want = "gate"
		}
		if err != nil || src != want {
			t.Fatalf("klines: %d transient failures -> source %q err %v, want %q", fails, src, err, want)
		}
		fx2 := &fakeMarketEx{handler: fx.handler}
		d.M = newFakeMarket(fx2)
		if _, err := d.M.Tickers(context.Background()); err != nil {
			t.Fatal(err)
		}
		gotBin := fx2.count("binance:")
		if fails < 4 && fx2.count("gate:") != 0 || gotBin != min(fails+1, 4) {
			t.Fatalf("tickers: %d failures -> %d binance calls, %d gate calls", fails, gotBin, fx2.count("gate:"))
		}
	}
	resetBan()
}

// ---------- rules scan ----------

// INV-S2: trailingRun returns a gap-free suffix ending at the last bar, for any input, including empty.
// Counterexample found (fixed): an empty kline list made the inline code index closed[-1:] and panic,
// which crashes the desk process mid-cycle.
func TestPropTrailingRun(t *testing.T) {
	f := func(seed int64, n uint8) bool {
		r := rand.New(rand.NewSource(seed))
		step := int64(900_000)
		var bs []qbar
		tt := int64(0)
		for i := 0; i < int(n%40); i++ {
			tt += step * int64(1+r.Intn(3)/2*r.Intn(3))
			bs = append(bs, qbar{t: float64(tt)})
		}
		out := trailingRun(bs, step)
		if len(bs) == 0 {
			return len(out) == 0
		}
		if len(out) == 0 || out[len(out)-1] != bs[len(bs)-1] {
			return false
		}
		for i := 1; i < len(out); i++ {
			if int64(out[i].t-out[i-1].t) != step {
				return false
			}
		}
		// maximal: the bar before the run (if any) is not consecutive
		k := len(bs) - len(out)
		return k == 0 || int64(bs[k].t-bs[k-1].t) != step
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 2000}); err != nil {
		t.Fatal(err)
	}
}

// End to end: a scanner coin whose kline call returns an empty list must not crash the rules scan.
func TestRulesScanEmptyKlinesNoPanic(t *testing.T) {
	resetBan()
	fx := &fakeMarketEx{handler: func(host, path string, q map[string]string, n int) fakeResp { return fakeResp{code: 200, body: "[]"} }}
	d := propDesk(t, fx, Caps{MaxLeverage: 10, MaxPositionPct: 50, MaxPositions: 4, MaxRiskPerTradePct: 10, MinSLPctFloor: 0.5, MaxTPPct: 100})
	d.C.Rules = RulesConfig{Enabled: true, TopN: 5, RiskPct: 1, MaxMarginPct: 25, MinBars: 50, Legs: []RuleLeg{{Name: "A", Side: "both", WickATR: 2, VolRatio: 3, SLATR: 3, RR: 2}}}
	d.S.Scanner.Ranking = append(d.S.Scanner.Ranking, ScanEntry{Symbol: "XUSDT", Rank: 1})
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("rules scan panicked on empty klines: %v", p)
		}
	}()
	d.runRulesTF(context.Background(), time.Now(), false, "15m")
}

// INV-S3: ruleIntervals lists each configured leg interval exactly once, 15m before 1h.
// 759bc60 fixed the rules-scan endpoint that listed only 15m. Counterexample (documented, not fixed):
// a leg with an unsupported interval such as "30m" is silently never evaluated.
func TestPropRuleIntervals(t *testing.T) {
	ivs := []string{"", "5m", "15m", "1h"}
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		var rc RulesConfig
		want := map[string]bool{}
		for i := 0; i < 1+r.Intn(5); i++ {
			iv := ivs[r.Intn(len(ivs))]
			rc.Legs = append(rc.Legs, RuleLeg{Interval: iv})
			want[legInterval(RuleLeg{Interval: iv})] = true
		}
		got := rc.ruleIntervals()
		seen := map[string]bool{}
		for _, g := range got {
			if seen[g] || !want[g] {
				return false
			}
			seen[g] = true
		}
		return len(seen) == len(want)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 500}); err != nil {
		t.Fatal(err)
	}
}

func TestUnsupportedLegIntervalIsDropped(t *testing.T) {
	rc := RulesConfig{Legs: []RuleLeg{{Interval: "30m"}}}
	if got := rc.ruleIntervals(); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	t.Log("documented counterexample: interval \"30m\" passes config loading but is never scanned")
}

// ---------- kill switch ----------

// INV-K1: while the kill file exists, no entry is accepted, from a decision or a rule, even before the
// next cycle notices it. Counterexample found (fixed): preCheckEntry looked only at B.Killed, which the
// cycle sets every 5 minutes, so a decision in between opened a position with the kill file present.
func TestPropKillFileBlocksEntries(t *testing.T) {
	f := func(seed int64) bool {
		resetBan()
		r := rand.New(rand.NewSource(seed))
		marks := map[string]float64{"AAAUSDT": 1 + r.Float64()*100, "BBBUSDT": 1 + r.Float64()*100}
		fx := &fakeMarketEx{handler: marketHandler(marks)}
		d := propDesk(t, fx, Caps{MaxLeverage: 20, MaxPositionPct: 50, MaxPositions: 6, MaxRiskPerTradePct: 10, MinSLPctFloor: 0.5, MaxTPPct: 100})
		d.S.Settings.EntrySafety = false
		_ = d.refreshPremium(context.Background())
		os.WriteFile(d.C.KillFile, []byte("stop"), 0o644)
		dc := Decision{Symbol: "AAAUSDT", Action: "LONG", Confidence: 99, SLPct: 2, TPPct: 4}
		if r.Intn(2) == 0 {
			dc.Action = "SHORT"
		}
		if err := d.preCheckEntry(dc); err == nil {
			d.execEntry(context.Background(), PendingEntry{RequestID: "x", D: dc, AcceptedAt: 1, ExecuteAt: 1})
		}
		out := d.ruleEntry(context.Background(), RuleSignal{Symbol: "BBBUSDT", Signal: "LONG", SLPct: 2, TPPct: 4, RiskPct: 1, Interval: "15m"}, time.Now().UnixMilli(), time.Now())
		return len(d.B.Positions) == 0 && out != ""
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 20}); err != nil {
		t.Fatal(err)
	}
}

// ---------- entry sizing, slots, stops ----------

// INV-E1..E6 for every position the desk opens from random decisions and rule signals:
// E1 at most Settings.MaxPositions open (<= Caps.MaxPositions), E2 per-interval rule cap,
// E3 one position per symbol, E4 leverage <= Settings.MaxLeverage, E5 stop strictly on the losing side
// of the entry and target on the winning side, E6 loss at the stop including fees and slippage
// <= MaxRiskPerTradePct of equity; for rule entries the price-move loss at the stop <= risk_pct.
func TestPropEntrySizingSlotsStops(t *testing.T) {
	syms := []string{"AAAUSDT", "BBBUSDT", "CCCUSDT", "DDDUSDT", "EEEUSDT", "FFFUSDT", "GGGUSDT"}
	f := func(seed int64) bool {
		resetBan()
		r := rand.New(rand.NewSource(seed))
		marks := map[string]float64{}
		for _, s := range syms {
			marks[s] = math.Pow(10, r.Float64()*6-3)
		}
		fx := &fakeMarketEx{handler: marketHandler(marks)}
		caps := Caps{MaxLeverage: 1 + r.Intn(25), MaxPositionPct: 10 + r.Float64()*90, MaxPositions: 1 + r.Intn(8), MaxRiskPerTradePct: 1 + r.Float64()*9, MinSLPctFloor: 0.3 + r.Float64(), MaxTPPct: 100}
		d := propDesk(t, fx, caps)
		d.S.Settings.EntrySafety = false
		d.S.Settings.MaxPositions = 1 + r.Intn(caps.MaxPositions)
		d.S.Settings = d.S.Settings.Clamp(caps)
		d.C.Rules = RulesConfig{RiskPct: 0.5 + r.Float64()*3, MaxMarginPct: 5 + r.Float64()*45, MaxOpen: map[string]int{"15m": 1 + r.Intn(4), "1h": 1 + r.Intn(4)}}
		_ = d.refreshPremium(context.Background())
		for step := 0; step < 12; step++ {
			s := syms[r.Intn(len(syms))]
			eq, _ := d.B.Equity(d.B.Marks)
			had := d.B.Positions[s] != nil
			isRule := r.Intn(2) == 0
			risk := 0.0
			if isRule {
				iv := []string{"15m", "1h"}[r.Intn(2)]
				sig := RuleSignal{Symbol: s, Signal: []string{"LONG", "SHORT"}[r.Intn(2)], SLPct: F(0.2 + r.Float64()*10), Interval: iv}
				sig.TPPct = sig.SLPct * F(1+r.Float64()*2)
				sig.RiskPct = F(r.Float64() * 4)
				risk = float64(sig.RiskPct)
				if risk <= 0 {
					risk = d.C.Rules.RiskPct
				}
				d.ruleEntry(context.Background(), sig, time.Now().UnixMilli(), time.Now())
			} else {
				dc := Decision{Symbol: s, Action: []string{"LONG", "SHORT"}[r.Intn(2)], Confidence: 99, Leverage: r.Intn(40), SizePct: r.Float64() * 120,
					SLPct: r.Float64() * 25, TPPct: r.Float64() * 30}
				if r.Intn(4) == 0 {
					dc.SLPct = 0
					dc.SL = marks[s] * (0.5 + r.Float64())
				}
				if r.Intn(4) == 0 {
					dc.Trailing = &Trail{ActivatePct: r.Float64() * 5, DistancePct: r.Float64() * 5}
				}
				if err := d.preCheckEntry(dc); err == nil {
					d.execEntry(context.Background(), PendingEntry{RequestID: "p", D: dc, AcceptedAt: 1, ExecuteAt: 1})
				}
			}
			if len(d.B.Positions) > d.S.Settings.MaxPositions || d.S.Settings.MaxPositions > caps.MaxPositions {
				t.Logf("seed %d: %d positions > max %d", seed, len(d.B.Positions), d.S.Settings.MaxPositions)
				return false
			}
			for _, iv := range []string{"15m", "1h"} {
				if d.ruleOpen(iv) > d.C.Rules.MaxOpen[iv] {
					return false
				}
			}
			p := d.B.Positions[s]
			if p == nil || had {
				// occasionally close something to free slots
				if r.Intn(3) == 0 {
					for sym := range d.B.Positions {
						d.closePos(sym, marks[sym], time.Now().UnixMilli(), "test")
						break
					}
				}
				continue
			}
			dir := 1.0
			if p.Side == "short" {
				dir = -1
			}
			if p.Leverage > d.S.Settings.MaxLeverage || p.Leverage < 1 {
				return false
			}
			if dir*(p.Entry-p.Stop) <= 0 || (p.Take > 0 && dir*(p.Take-p.Entry) <= 0) {
				t.Logf("seed %d: %s stop %.6g / take %.6g on the wrong side of entry %.6g", seed, p.Side, p.Stop, p.Take, p.Entry)
				return false
			}
			notional := p.Qty * p.Entry
			stopFill := p.Stop * (1 - dir*d.B.Slippage)
			loss := dir*(p.Entry-stopFill)*p.Qty + p.EntryFee + stopFill*p.Qty*d.B.FeeRate
			if loss > eq*d.S.Settings.MaxRiskPerTradePct/100*(1+1e-6) {
				t.Logf("seed %d: loss at stop %.4f > %.2f%% of equity %.2f (notional %.2f)", seed, loss, d.S.Settings.MaxRiskPerTradePct, eq, notional)
				return false
			}
			if isRule {
				mark := marks[s]
				moveLoss := math.Abs(mark-p.Stop) / mark * notional / (1 + d.B.Slippage)
				if moveLoss > eq*risk/100*(1+2e-3)+1e-9 {
					t.Logf("seed %d: rule price-move loss %.4f > risk %.2f%% of %.2f", seed, moveLoss, risk, eq)
					return false
				}
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 60}); err != nil {
		t.Fatal(err)
	}
}

// ---------- position management ----------

// INV-M1..M4 over random bar paths (bar path only; the live mark is disabled):
// M1 the stop only ever moves in the trade's favour (trailing ratchets, never loosens),
// M2 a stop exit is labelled trailing_stop iff the trail had moved the stop (1343880 mislabel fix),
// M3 bars at or before the entry bar never close the position (their range may predate the fill),
// M4 the ledger identity holds after every bar.
func TestPropManagePositionBars(t *testing.T) {
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		d := testDesk(t)
		d.S.Settings.GuaranteedProfit = r.Intn(2) == 0
		side := []string{"long", "short"}[r.Intn(2)]
		dir := 1.0
		if side == "short" {
			dir = -1
		}
		mid := math.Pow(10, r.Float64()*4-2)
		sl := 0.005 + r.Float64()*0.05
		t0 := time.Now().UnixMilli() - 200*barMS
		lev := 1 + r.Intn(10)
		stop0 := mid * (1 - dir*sl)
		take := 0.0
		if r.Intn(2) == 0 {
			take = mid * (1 + dir*sl*(1+r.Float64()*3))
		}
		if _, err := d.B.Open("XUSDT", side, 100+r.Float64()*500, mid, lev, stop0, take, t0); err != nil {
			return true
		}
		m := d.meta("XUSDT", d.B.Positions["XUSDT"])
		if r.Intn(3) > 0 {
			m.TrailActivate, m.TrailDistance = r.Float64()*sl*100*2, 0.1+r.Float64()*sl*100
		}
		// M3: the entry bar and earlier bars, however extreme, are ignored.
		eb := t0 - t0%barMS
		d.managePosition("XUSDT", []feed.Candle{bar(eb-barMS, mid, mid*3, mid/3, mid), bar(eb, mid, mid*3, mid/3, mid)}, time.Now())
		if d.B.Positions["XUSDT"] == nil {
			t.Logf("seed %d: closed by a bar at/before the entry bar", seed)
			return false
		}
		px := mid
		for i := 1; i < 150; i++ {
			pos := d.B.Positions["XUSDT"]
			if pos == nil {
				break
			}
			stopBefore := pos.Stop
			o := px
			c := o * math.Exp(r.NormFloat64()*sl/3)
			h := math.Max(o, c) * (1 + r.Float64()*sl/2)
			l := math.Min(o, c) * (1 - r.Float64()*sl/2)
			px = c
			n := len(d.B.Trades)
			d.managePosition("XUSDT", []feed.Candle{bar(eb+int64(i)*barMS, o, h, l, c)}, time.Now())
			if !paperIdentity(d.B) {
				return false
			}
			if pos2 := d.B.Positions["XUSDT"]; pos2 != nil {
				if dir*(pos2.Stop-stopBefore) < -1e-12 {
					t.Logf("seed %d: stop loosened %.8g -> %.8g", seed, stopBefore, pos2.Stop)
					return false
				}
				continue
			}
			if len(d.B.Trades) != n+1 {
				return false
			}
			tr := d.B.Trades[n]
			moved := math.Abs(stopBefore-stop0) > 1e-12
			switch tr.Reason {
			case "trailing_stop":
				if !moved {
					t.Logf("seed %d: trailing_stop label but the stop never moved", seed)
					return false
				}
			case "stop_loss":
				if moved {
					t.Logf("seed %d: stop_loss label after the trail moved the stop %.8g -> %.8g (exit %.8g)", seed, stop0, stopBefore, tr.Exit)
					return false
				}
			case "take_profit", "liquidation", "guaranteed_profit":
			default:
				t.Logf("seed %d: unexpected reason %q", seed, tr.Reason)
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 600}); err != nil {
		t.Fatal(err)
	}
}

func paperIdentity(b *paper.Broker) bool {
	eq, un := b.Equity(b.Marks)
	net := 0.0
	for _, tr := range b.Trades {
		net += tr.NetPnL
	}
	open := 0.0
	for _, p := range b.Positions {
		open += p.EntryFee + p.Funding
	}
	return math.Abs(eq-(b.Initial+net+un-open)) < 1e-6*(1+math.Abs(eq)) && math.Abs(b.Realized-net) < 1e-6*(1+math.Abs(net))
}

// ---------- safety gate (6875c6d loosened the confirmation gate) ----------

// INV-G1: 0 <= applied penalty <= raw penalty; the full raw penalty applies whenever the adverse move
// during confirmation exceeded the stability threshold; adverseMovePct is >= 0 and 0 when favourable.
func TestPropSafetyPenaltyBounds(t *testing.T) {
	f := func(raw, scale, adv, thr float64, long bool, ref, mark uint32) bool {
		raw, scale, adv, thr = math.Abs(math.Mod(raw, 200)), math.Mod(scale, 3), math.Abs(math.Mod(adv, 10)), math.Abs(math.Mod(thr, 10))
		if math.IsNaN(raw + scale + adv + thr) {
			return true
		}
		a := appliedSafetyPenalty(raw, scale, adv, thr)
		if a < -1e-12 || a > raw+1e-12 {
			return false
		}
		if thr > 0 && adv > thr && a != raw {
			return false
		}
		rp, mp := float64(ref%100000)/100, float64(mark%100000)/100
		am := adverseMovePct(long, rp, mp)
		fav := (long && mp >= rp) || (!long && mp <= rp)
		return am >= 0 && (!fav || am == 0)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 3000}); err != nil {
		t.Fatal(err)
	}
}

// INV-C1: whatever a decision file's settings patch says, the merged settings stay inside the hard caps.
func TestPropSettingsMergeWithinCaps(t *testing.T) {
	caps := Caps{MaxLeverage: 20, MaxPositionPct: 50, MaxPositions: 6, MaxRiskPerTradePct: 5, MinSLPctFloor: 0.5, MaxTPPct: 100}
	keys := []string{"max_positions", "max_leverage", "max_position_pct", "max_risk_per_trade_pct", "min_sl_pct", "max_sl_pct", "min_confidence", "min_tp_pct"}
	f := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		d := testDesk(t)
		d.S.Settings = d.S.Settings.Clamp(caps)
		patch := map[string]json.RawMessage{}
		for _, k := range keys {
			if r.Intn(2) == 0 {
				patch[k] = json.RawMessage(fmt.Sprint(int(r.NormFloat64() * 1000)))
			}
		}
		s, _, err := d.S.Settings.Merge(patch, caps)
		if err != nil {
			return true
		}
		return s.MaxPositions >= 1 && s.MaxPositions <= caps.MaxPositions && s.MaxLeverage >= 1 && s.MaxLeverage <= caps.MaxLeverage &&
			s.MaxPositionPct <= caps.MaxPositionPct && s.MaxRiskPerTradePct <= caps.MaxRiskPerTradePct && s.MinSLPct >= caps.MinSLPctFloor && s.MaxSLPct >= s.MinSLPct
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 1000}); err != nil {
		t.Fatal(err)
	}
}

// INV-F1 (refuted, documented, not fixed): every funding settlement while a position is open is charged once.
// applyFunding charges at most ONE settlement per call, so when the desk sleeps across several settlements
// (the box VM pauses between agent runs; 1h/4h-interval perps settle often) the missed ones are never charged.
// It also uses premiumIndex.lastFundingRate and the current mark, not the settled rate/mark. This test pins
// the current behaviour so a fix shows up as a deliberate change.
func TestCounterexampleFundingMissedSettlements(t *testing.T) {
	resetBan()
	d := propDesk(t, &fakeMarketEx{calls: map[string]int{}, handler: func(h, p string, q map[string]string, n int) fakeResp { return fakeResp{code: 404} }}, Caps{MaxLeverage: 10, MaxPositionPct: 50, MaxPositions: 4, MaxRiskPerTradePct: 10, MinSLPctFloor: 0.5, MaxTPPct: 100})
	t0 := int64(1_800_000_000_000)
	if _, err := d.B.Open("XUSDT", "long", 100, 100, 5, 90, 0, t0-1000); err != nil {
		t.Fatal(err)
	}
	h := int64(3600_000)
	d.S.NextFunding["XUSDT"] = t0                                                   // settlements at t0, t0+1h, t0+2h, t0+3h (1h perp)
	d.prem["XUSDT"] = Premium{Mark: 100, FundingRate: 0.001, NextFunding: t0 + 4*h} // desk wakes after 3h59m
	d.applyFunding(time.UnixMilli(t0 + 4*h - 60_000))
	got := d.B.Positions["XUSDT"].Funding
	one := 0.001 * d.B.Positions["XUSDT"].Qty * 100
	if math.Abs(got-one) > 1e-9 {
		t.Fatalf("behaviour changed: funding %v (one settlement = %v, four = %v); update INVARIANTS.md", got, one, 4*one)
	}
}
