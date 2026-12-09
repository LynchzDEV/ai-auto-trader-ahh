package debate

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"os"
	"testing"
)

// INV-DP1: however a valid decision array is wrapped (raw, ```json fence, <decision> tag, prose around it, zero-width
// runes between tokens), parseDecisions returns exactly the decisions in it. Covers 854fe8d / eb849af (markdown and
// code-fence stripping) and the NOFX-style robust parsing in 0e3c7fa.
func TestPropParseDecisionsWrappingInvariant(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	reasons := []string{"plain", "breakout above 1.2k", "uses [brackets] and {braces}", "ends with }] inside", "price “breakout”", "rsi：70，hot", `quote \"x\"`, "multi\nline"}
	for seed := int64(0); seed < 3000; seed++ {
		r := rand.New(rand.NewSource(seed))
		n := 1 + r.Intn(3)
		type raw struct {
			Symbol     string  `json:"symbol"`
			Action     string  `json:"action"`
			Confidence int     `json:"confidence"`
			Leverage   int     `json:"leverage"`
			PosPct     float64 `json:"position_pct"`
			StopLoss   float64 `json:"stop_loss"`
			TakeProfit float64 `json:"take_profit"`
			Reasoning  string  `json:"reasoning"`
		}
		want := make([]raw, n)
		for i := range want {
			want[i] = raw{Symbol: fmt.Sprintf("S%dUSDT", r.Intn(50)), Action: []string{"open_long", "open_short", "close_long", "wait"}[r.Intn(4)],
				Confidence: r.Intn(101), Leverage: 1 + r.Intn(20), PosPct: 0.05 + r.Float64()/2, StopLoss: 1 + r.Float64()*100, TakeProfit: 1 + r.Float64()*100,
				Reasoning: reasons[r.Intn(len(reasons))]}
		}
		b, _ := json.Marshal(want)
		if r.Intn(2) == 0 {
			b, _ = json.MarshalIndent(want, "", "  ")
		}
		body := string(b)
		switch r.Intn(4) {
		case 1:
			body = "```json\n" + body + "\n```"
		case 2:
			body = "<reasoning>bull case: [1,2] {x}</reasoning>\n<decision>\n" + body + "\n</decision>"
		case 3:
			body = "Here is my answer:\n" + body + "\nThanks."
		}
		if r.Intn(3) == 0 {
			body = "\u200b" + body + "\ufeff"
		}
		got, _ := parseDecisions(body)
		if len(got) != n {
			t.Fatalf("seed %d: got %d decisions, want %d\ninput: %s\nfirst: %+v", seed, len(got), n, body, got[0])
		}
		for i, g := range got {
			w := want[i]
			if g.Symbol != w.Symbol || g.Action != w.Action || g.Confidence != w.Confidence || g.Leverage != w.Leverage ||
				g.StopLoss != w.StopLoss || g.TakeProfit != w.TakeProfit || g.PositionPct != w.PosPct || g.Reasoning != w.Reasoning {
				t.Fatalf("seed %d: decision %d = %+v, want %+v\ninput: %s", seed, i, *g, w, body)
			}
		}
	}
}

// INV-DP2: text with no JSON array is a safe "wait" (never an entry).
func TestPropParseDecisionsNoJSONIsWait(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	for seed := int64(0); seed < 2000; seed++ {
		r := rand.New(rand.NewSource(seed))
		buf := make([]rune, r.Intn(300))
		alpha := []rune("abc LONG open_long BUY {}:,\"\n“”[1]")
		for i := range buf {
			buf[i] = alpha[r.Intn(len(alpha))]
		}
		got, _ := parseDecisions(string(buf))
		for _, d := range got {
			if d.Action == "open_long" || d.Action == "open_short" {
				// only a well-formed JSON object array may produce an entry
				var probe []map[string]any
				if json.Unmarshal([]byte(string(buf)), &probe) != nil && !reJSONArray.MatchString(string(buf)) {
					t.Fatalf("seed %d: entry from non-JSON text %q", seed, string(buf))
				}
			}
		}
	}
}
