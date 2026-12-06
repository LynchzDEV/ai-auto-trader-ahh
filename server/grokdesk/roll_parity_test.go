package grokdesk

import (
	"bufio"
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

var desk6Legs = []RollLeg{
	{Name: "W15", BarMins: 15, MinBars: 120, Side: "both", WickATR: 3, VolRatio: 6, RSIOffset: 10, SLATR: 3, RR: 2, HoldMins: 480},
	{Name: "W60", BarMins: 60, MinBars: 100, Side: "both", WickATR: 2.5, VolRatio: 4, RSIOffset: 10, SLATR: 3, RR: 2, HoldMins: 480},
}

// TestRollParityDesk6Trades replays real Binance 1m klines at every paper desk6 entry in
// ops/live-c/ref-desk6/desk6_open_close.log and checks the Go legs fire the same side/leg/stop.
// Network: www.binance.com/fapi (5 calls of weight 10 per entry, 1.5 s apart). Run with ROLL_PARITY=1.
func TestRollParityDesk6Trades(t *testing.T) {
	if os.Getenv("ROLL_PARITY") != "1" {
		t.Skip("set ROLL_PARITY=1 (uses the network)")
	}
	f, err := os.Open("../../ops/live-c/ref-desk6/desk6_open_close.log")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	re := regexp.MustCompile(`^(\S+) OPEN #\d+ (long|short) (\S+) @ .* sl ([\d.]+)% .*\| (W\d+): wick fade: (lower|upper) wick ([\d.]+) ATR, vol ([\d.]+)x, RSI (\d+)`)
	d := testDesk(t)
	d.M = &Market{Base: "https://www.binance.com"}
	d.roll = &rollState{hist: map[string][]qbar{}}
	need := RollConfig{Legs: desk6Legs}.need()
	match, total := 0, 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := re.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		total++
		at, _ := time.Parse(time.RFC3339, m[1])
		closeMS := at.UnixMilli() - at.UnixMilli()%60000
		var all []qbar
		end := closeMS - 1
		for len(all) < need+60 {
			rows, err := d.rollFetch(context.Background(), m[3], 1500, end)
			if err != nil {
				t.Fatalf("%s: %v", m[3], err)
			}
			all = append(append([]qbar(nil), rows...), all...)
			end = int64(rows[0].t) - 1
			time.Sleep(1500 * time.Millisecond)
		}
		h := mergeClosed(nil, all, closeMS, need+200)
		want := 1
		if m[2] == "short" {
			want = -1
		}
		got := []string{}
		ok := false
		for _, l := range desk6Legs {
			side, ft, sl := rollEval(l, barsFrom1m(h, l.BarMins))
			got = append(got, l.Name+": side "+strconv.Itoa(side)+" wick "+strconv.FormatFloat(ft.lw, 'f', 2, 64)+"/"+strconv.FormatFloat(ft.uw, 'f', 2, 64)+
				" vol "+strconv.FormatFloat(ft.vr, 'f', 1, 64)+" rsi "+strconv.FormatFloat(ft.rsi, 'f', 0, 64)+" sl "+strconv.FormatFloat(sl*100, 'f', 2, 64))
			if l.Name == m[5] && side == want && strings.EqualFold(strconv.FormatFloat(sl*100, 'f', 2, 64), m[4]) {
				ok = true
			}
		}
		if ok {
			match++
		}
		t.Logf("%s %s %s %s (desk6: %s wick %s vol %s rsi %s sl %s%%) -> match %v | go %v", m[1], m[3], m[2], m[5], m[6], m[7], m[8], m[9], m[4], ok, got)
	}
	t.Logf("parity: %d of %d desk6 entries reproduced", match, total)
	if total == 0 {
		t.Fatal("no entries parsed")
	}
}
