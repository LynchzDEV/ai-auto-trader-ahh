package grokdesk

import (
	"context"
	"os"
	"testing"
	"time"
)

// pass 48: adverse cut on roll positions (>= AdverseCutMins old and a 1m close >= AdverseCutR x stop distance against).
func TestRollAdverseCut(t *testing.T) {
	os.Setenv("GROKDESK_BAN_FILE", t.TempDir()+"/ban.json")
	defer os.Unsetenv("GROKDESK_BAN_FILE")
	now := time.Now().UTC().Truncate(time.Minute).Add(2 * time.Second)
	closeMS := now.UnixMilli() - now.UnixMilli()%60000
	run := func(ageMin int, closePx float64, inScan bool, cutMins float64) (closed bool, reason string) {
		d := rollTestDesk(t)
		d.C.Rules.Roll.AdverseCutMins, d.C.Rules.Roll.AdverseCutR = cutMins, 0.5
		d.S.Scanner.Ranking = d.S.Scanner.Ranking[:1] // only AUSDT scanned
		t0 := closeMS - int64(ageMin)*60000
		// short at 100, stop 108 (8%): cut level = close >= 104
		if _, err := d.B.Open("ZUSDT", "short", 30, 100, 2, 108, 84, t0); err != nil {
			t.Fatal(err)
		}
		d.meta("ZUSDT", d.B.Positions["ZUSDT"]).RuleInterval = "roll"
		bar := qbar{float64(closeMS - 60000), closePx, closePx, closePx, closePx, 1000}
		hist := map[string][]qbar{"AUSDT": mk1m(closeMS-600*60000, 600)}
		if inScan {
			hist["ZUSDT"] = []qbar{bar}
		}
		d.roll = &rollState{hist: hist, fetch: func(_ context.Context, sym string, limit int, end int64) ([]qbar, error) {
			if sym == "ZUSDT" {
				return []qbar{{float64(closeMS - 120000), 100, 100, 100, 100, 1}, bar, {float64(closeMS), 1, 1, 1, 1, 1}}, nil
			}
			return mk1m(closeMS-int64(limit)*60000, limit), nil
		}}
		d.rollAdverseCut(context.Background(), d.C.Rules.Roll.withDefaults(), closeMS, now)
		if d.B.Positions["ZUSDT"] != nil {
			return false, ""
		}
		return true, d.B.Trades[len(d.B.Trades)-1].Reason
	}
	if c, r := run(61, 104.2, true, 60); !c || r != "rule_adverse_cut" {
		t.Fatalf("61 min old, 4.2%% against (>= 0.5 x 8%%): must cut, got %v %q", c, r)
	}
	if c, r := run(61, 104.2, false, 60); !c || r != "rule_adverse_cut" {
		t.Fatalf("coin outside the scan set: close from a small kline call, must cut, got %v %q", c, r)
	}
	if c, _ := run(30, 106, true, 60); c {
		t.Fatal("30 min old: too young to cut")
	}
	if c, _ := run(61, 103.5, true, 60); c {
		t.Fatal("3.5% against < 4%: keep")
	}
	if c, _ := run(61, 95, true, 60); c {
		t.Fatal("in profit: keep")
	}
	if c, _ := run(300, 107, true, 0); c {
		t.Fatal("adverse_cut_mins 0 = off")
	}
}
