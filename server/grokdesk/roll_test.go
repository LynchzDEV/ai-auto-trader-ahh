package grokdesk

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

type rollFixCase struct {
	Rows [][]float64      `json:"rows"`
	Legs []map[string]any `json:"legs"`
}

func rfnum(m map[string]any, k string) float64 { v, _ := m[k].(float64); return v }

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

// Parity with the paper desk6 Python code (testdata/gen_roll_fixture.py runs pdesk strats.Wick + engine_roll.bars_from_1m).
func TestRollParityWithPythonDesk6(t *testing.T) {
	f, err := os.Open("testdata/roll_fixture.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var cases []rollFixCase
	if err := json.NewDecoder(zr).Decode(&cases); err != nil {
		t.Fatal(err)
	}
	nsig := 0
	for ci, c := range cases {
		rows := make([]qbar, len(c.Rows))
		for i, r := range c.Rows {
			rows[i] = qbar{r[0], r[1], r[2], r[3], r[4], r[5]}
		}
		for _, lg := range c.Legs {
			l := RollLeg{Name: lg["name"].(string), BarMins: int(rfnum(lg, "bar_mins")), MinBars: int(rfnum(lg, "min_bars")), Side: "both",
				WickATR: rfnum(lg, "w"), VolRatio: rfnum(lg, "v"), RSIOffset: rfnum(lg, "r"), SLATR: 3, RR: 2, HoldMins: 480}
			b := barsFrom1m(rows, l.BarMins)
			if len(b) != int(rfnum(lg, "nbars")) {
				t.Fatalf("case %d %s: %d bars, python %v", ci, l.Name, len(b), lg["nbars"])
			}
			if len(b) == 0 {
				continue
			}
			if b[len(b)-1].t != rfnum(lg, "last_open") || !near(b[len(b)-1].qv, rfnum(lg, "last_qv")) {
				t.Fatalf("case %d %s: last bar %+v vs python open %v qv %v", ci, l.Name, b[len(b)-1], lg["last_open"], lg["last_qv"])
			}
			side, ft, sl := rollEval(l, b)
			if rfnum(lg, "atr") != 0 {
				for _, x := range [][3]any{{"atr", ft.atr, rfnum(lg, "atr")}, {"rsi", ft.rsi, rfnum(lg, "rsi")}, {"vr", ft.vr, rfnum(lg, "vr")},
					{"lw", ft.lw, rfnum(lg, "lw")}, {"uw", ft.uw, rfnum(lg, "uw")}, {"pos", ft.pos, rfnum(lg, "pos")}} {
					if !near(x[1].(float64), x[2].(float64)) && len(b) >= l.MinBars {
						t.Fatalf("case %d %s: %s go %v python %v", ci, l.Name, x[0], x[1], x[2])
					}
				}
			}
			if float64(side) != rfnum(lg, "side") {
				t.Fatalf("case %d %s: side go %d python %v (feats %+v)", ci, l.Name, side, lg["side"], ft)
			}
			if side != 0 {
				nsig++
				if !near(sl, rfnum(lg, "sl")) {
					t.Fatalf("case %d %s: sl go %v python %v", ci, l.Name, sl, lg["sl"])
				}
			}
		}
	}
	if nsig < 4 {
		t.Fatalf("fixture should contain signals, got %d", nsig)
	}
}

func mk1m(t0 int64, n int) []qbar {
	out := make([]qbar, n)
	for i := range out {
		p := 100 + math.Sin(float64(i)/7)
		out[i] = qbar{float64(t0 + int64(i)*60000), p, p + 0.2, p - 0.2, p + 0.05, 1000}
	}
	return out
}

func TestBarsFrom1mAlignmentAndGaps(t *testing.T) {
	a := mk1m(0, 47)
	b := barsFrom1m(a, 15)
	if len(b) != 3 || b[0].t != 2*60000 || b[2].c != a[46].c || b[2].qv != 15000 {
		t.Fatalf("bars must end at the last minute: %+v", b)
	}
	// a gap: only the suffix after it counts
	g := append(mk1m(0, 20), mk1m(30*60000, 31)...)
	if b := barsFrom1m(g, 15); len(b) != 2 || b[0].t != float64(31*60000) {
		t.Fatalf("gap suffix: %+v", b)
	}
	if barsFrom1m(a[:10], 15) != nil {
		t.Fatal("too short must be nil")
	}
}

func TestMergeClosedDropsFormingAndDup(t *testing.T) {
	h := mk1m(0, 5)
	rows := mk1m(3*60000, 4) // minutes 3..6, minute 6 still forming at close 6*60000
	out := mergeClosed(h, rows, 6*60000, 100)
	if len(out) != 6 || out[5].t != 5*60000 {
		t.Fatalf("got %d rows, last %v", len(out), out[len(out)-1].t)
	}
}

func rollTestDesk(t *testing.T) *Desk {
	d := testDesk(t)
	d.C.Rules.Roll = &RollConfig{Enabled: true, RiskPct: 1.5, TopN: 2, MaxBackfillPerMin: 1, Legs: []RollLeg{
		{Name: "W15", BarMins: 15, MinBars: 30, Side: "both", WickATR: 3, VolRatio: 6, RSIOffset: 10, SLATR: 3, RR: 2, HoldMins: 480}}}
	d.S.Scanner.Ranking = []ScanEntry{{Rank: 1, Symbol: "AUSDT"}, {Rank: 2, Symbol: "BUSDT"}, {Rank: 3, Symbol: "CUSDT"}}
	return d
}

func TestRollStepBudgetAndIncremental(t *testing.T) {
	os.Setenv("GROKDESK_BAN_FILE", t.TempDir()+"/ban.json")
	defer os.Unsetenv("GROKDESK_BAN_FILE")
	d := rollTestDesk(t)
	calls := map[string][]int{}
	now := time.Now().UTC().Truncate(time.Minute).Add(2 * time.Second)
	closeMS := now.UnixMilli() - now.UnixMilli()%60000
	d.roll = &rollState{hist: map[string][]qbar{}, fetch: func(_ context.Context, sym string, limit int, end int64) ([]qbar, error) {
		calls[sym] = append(calls[sym], limit)
		last := closeMS // includes the forming minute, which must be dropped
		if end > 0 {
			last = end - end%60000
		}
		n := limit
		return mk1m(last-int64(n-1)*60000, n), nil
	}}
	d.rollStep(context.Background(), now)
	if len(calls["CUSDT"]) != 0 {
		t.Fatal("rank 3 is outside top_n 2")
	}
	if len(calls["AUSDT"]) == 0 || len(calls["BUSDT"]) != 0 {
		t.Fatalf("one backfill per minute: %v", calls)
	}
	if h := d.roll.hist["AUSDT"]; int64(h[len(h)-1].t)+60000 != closeMS {
		t.Fatal("history must end at the minute that just closed")
	}
	calls = map[string][]int{}
	now2 := now.Add(time.Minute)
	closeMS = now2.UnixMilli() - now2.UnixMilli()%60000
	d.rollStep(context.Background(), now2)
	if c := calls["AUSDT"]; len(c) != 1 || c[0] > 3 {
		t.Fatalf("steady state is one small call (weight 1): %v", c)
	}
	if len(calls["BUSDT"]) == 0 {
		t.Fatal("B is backfilled the next minute")
	}
	// same minute again: nothing
	calls = map[string][]int{}
	d.rollStep(context.Background(), now2.Add(10*time.Second))
	if len(calls) != 0 {
		t.Fatalf("a minute is processed once: %v", calls)
	}
}

func TestRollSignalGoesThroughRuleEntryChecks(t *testing.T) {
	os.Setenv("GROKDESK_BAN_FILE", t.TempDir()+"/ban.json")
	defer os.Unsetenv("GROKDESK_BAN_FILE")
	d := rollTestDesk(t)
	d.B.Killed = true // the entry must stop at preCheckEntry (no network in tests)
	now := time.Now().UTC().Truncate(time.Minute).Add(2 * time.Second)
	closeMS := now.UnixMilli() - now.UnixMilli()%60000
	base := mk1m(closeMS-600*60000, 600)
	// last 15 minutes: falling into a big lower wick on heavy volume, close near the high
	for i := 400; i < 585; i++ {
		p := 100 - float64(i-400)*0.05
		base[i] = qbar{base[i].t, p + 0.02, p + 0.05, p - 0.05, p, 1000}
	}
	for i := 585; i < 600; i++ {
		base[i].o, base[i].h, base[i].l, base[i].c, base[i].qv = 90.8, 90.9, 90.7, 90.8, 20000
	}
	base[592].l = 85
	base[599].c = 90.9
	d.roll = &rollState{hist: map[string][]qbar{"AUSDT": base, "BUSDT": base}, fetch: func(context.Context, string, int, int64) ([]qbar, error) {
		return nil, nil
	}}
	d.S.Scanner.Ranking = d.S.Scanner.Ranking[:1]
	d.rollStep(context.Background(), now)
	st := d.S.Rules.ByInterval["roll"]
	if st == nil || len(st.Signals) != 1 || st.Signals[0].Signal != "LONG" || !strings.Contains(st.Signals[0].Outcome, "kill switch") {
		t.Fatalf("expected one LONG stopped by the kill switch, got %+v", st)
	}
	if float64(st.Signals[0].RiskPct) != 1.5 || st.Signals[0].Interval != "roll" {
		t.Fatalf("risk/interval: %+v", st.Signals[0])
	}
}

func TestRollDisabledIsNeverDue(t *testing.T) {
	d := testDesk(t)
	if d.rollDue(time.Now()) || d.rollWake(time.Now()) < time.Minute {
		t.Fatal("no roll config: never due, no early wake")
	}
	d.C.Rules.Roll = &RollConfig{Enabled: false, Legs: []RollLeg{{BarMins: 15}}}
	if d.rollDue(time.Now()) {
		t.Fatal("disabled: never due")
	}
}

// pass 29: live-c roll risk 1.5 x0.75 = 1.125; pass 40 (Dec 8 2026) x1.5 = 1.6875
func TestLiveCConfigHasDesk6RollLegs(t *testing.T) {
	c, err := LoadConfig("../../ops/live-c/live-c.json")
	if err != nil {
		t.Fatal(err)
	}
	r := c.Rules.Roll
	if r == nil || !r.Enabled || len(r.Legs) != 2 || r.RiskPct != 1.6875 || r.Legs[1].WickATR != 2.5 || r.need() != 6060 {
		t.Fatalf("live-c rules.roll: %+v", r)
	}
}
