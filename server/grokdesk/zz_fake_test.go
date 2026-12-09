package grokdesk

// Test harness: an in-memory exchange behind http.RoundTripper, so property tests drive the real
// Market/Desk code without any network. TestMain points the shared Binance ban file at a temp path so
// tests can never touch the live desks' pdesk/binance_ban.json.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"auto-trader-ahh/paper"
)

var testBanFile string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "grokdesk-test-ban")
	if err != nil {
		panic(err)
	}
	testBanFile = filepath.Join(dir, "binance_ban.json")
	os.Setenv("GROKDESK_BAN_FILE", testBanFile)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// resetBan clears the ban file and any in-process cache.
func resetBan() {
	os.Remove(testBanFile)
	banMu.Lock()
	banCache, banRead = time.Time{}, time.Time{}
	banMu.Unlock()
}

func writeBan(until time.Time) {
	os.WriteFile(testBanFile, []byte(fmt.Sprintf(`{"until":%d,"code":418,"by":"test"}`, until.UnixMilli())), 0o644)
}

func readBanFile() int64 {
	b, err := os.ReadFile(testBanFile)
	if err != nil {
		return 0
	}
	var v struct {
		Until int64 `json:"until"`
	}
	_ = json.Unmarshal(b, &v)
	return v.Until
}

type fakeResp struct {
	code int
	body string
	hdr  http.Header
}

// fakeMarketEx answers requests by host+path. Unhandled paths return 404.
type fakeMarketEx struct {
	mu      sync.Mutex
	calls   map[string]int // "binance:/fapi/v1/klines" -> count
	handler func(host, path string, q map[string]string, n int) fakeResp
}

func (f *fakeMarketEx) RoundTrip(r *http.Request) (*http.Response, error) {
	host := "gate"
	if strings.Contains(r.URL.Host, "binance") {
		host = "binance"
	}
	q := map[string]string{}
	for k, v := range r.URL.Query() {
		q[k] = v[0]
	}
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	key := host + ":" + r.URL.Path
	f.calls[key]++
	n := f.calls[key]
	f.mu.Unlock()
	res := fakeResp{code: 404, body: "not found"}
	if f.handler != nil {
		res = f.handler(host, r.URL.Path, q, n)
	}
	h := res.hdr
	if h == nil {
		h = http.Header{}
	}
	return &http.Response{StatusCode: res.code, Body: io.NopCloser(strings.NewReader(res.body)), Header: h, Request: r}, nil
}

func (f *fakeMarketEx) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for k, v := range f.calls {
		if strings.HasPrefix(k, prefix) {
			n += v
		}
	}
	return n
}

func newFakeMarket(fx *fakeMarketEx) *Market {
	return &Market{Base: "https://fapi.binance.com", GateBase: "https://api.gateio.ws/api/v4", HTTP: &http.Client{Transport: fx}}
}

// klineJSON renders n closed bars of width stepMS ending before now, prices from px(i).
func klineJSON(n int, stepMS int64, now time.Time, px func(i int) (o, h, l, c float64)) string {
	end := now.UnixMilli() - now.UnixMilli()%stepMS
	var sb strings.Builder
	sb.WriteString("[")
	for i := 0; i < n; i++ {
		t := end - int64(n-i)*stepMS
		o, h, l, c := px(i)
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `[%d,"%g","%g","%g","%g","1000",%d,"%g",10,"500","%g","0"]`, t, o, h, l, c, t+stepMS-1, 1000*c, 500*c)
	}
	sb.WriteString("]")
	return sb.String()
}

// marketHandler serves premium, tickers, 5m klines and OI for the given marks.
func marketHandler(marks map[string]float64) func(host, path string, q map[string]string, n int) fakeResp {
	return func(host, path string, q map[string]string, n int) fakeResp {
		if host != "binance" {
			return fakeResp{code: 404, body: "gate not used"}
		}
		switch path {
		case "/fapi/v1/premiumIndex":
			var rows []string
			for s, m := range marks {
				rows = append(rows, fmt.Sprintf(`{"symbol":"%s","markPrice":"%g","lastFundingRate":"0.0001","nextFundingTime":%d}`, s, m, time.Now().Add(time.Hour).UnixMilli()))
			}
			return fakeResp{code: 200, body: "[" + strings.Join(rows, ",") + "]"}
		case "/fapi/v1/ticker/24hr":
			var rows []string
			for s, m := range marks {
				rows = append(rows, fmt.Sprintf(`{"symbol":"%s","lastPrice":"%g","priceChangePercent":"5","highPrice":"%g","lowPrice":"%g","quoteVolume":"900000000"}`, s, m, m*1.1, m*0.9))
			}
			return fakeResp{code: 200, body: "[" + strings.Join(rows, ",") + "]"}
		case "/fapi/v1/klines":
			m := marks[q["symbol"]]
			lim, _ := strconv.Atoi(q["limit"])
			step := int64(5 * 60 * 1000)
			if q["interval"] == "15m" {
				step = m15
			} else if q["interval"] == "1h" {
				step = 3600 * 1000
			}
			return fakeResp{code: 200, body: klineJSON(lim, step, time.Now(), func(i int) (float64, float64, float64, float64) {
				return m, m * 1.001, m * 0.999, m
			})}
		case "/futures/data/openInterestHist":
			var rows []string
			for i := 0; i < 49; i++ {
				rows = append(rows, fmt.Sprintf(`{"sumOpenInterestValue":"%d","timestamp":%d}`, 1_000_000+i, time.Now().UnixMilli()-int64(49-i)*300000))
			}
			return fakeResp{code: 200, body: "[" + strings.Join(rows, ",") + "]"}
		}
		return fakeResp{code: 404, body: "no route"}
	}
}

// propDesk is a desk with a temp ops dir, a fake market and random-ish caps.
func propDesk(t *testing.T, fx *fakeMarketEx, caps Caps) *Desk {
	t.Helper()
	dir := t.TempDir()
	for _, p := range []string{"results", "requests", "decisions", "state", "logs"} {
		os.MkdirAll(filepath.Join(dir, p), 0o755)
	}
	c := &Config{OpsDir: dir, KillFile: filepath.Join(dir, "KILL"), Caps: caps, FeeBps: 4, SlippageBps: 3}
	s := DefaultSettings(c)
	return &Desk{C: c, Ind: defaultInd(c), S: &State{Settings: s, Meta: map[string]*PosMeta{}, NextFunding: map[string]int64{}, Watch: map[string]int64{}},
		M: newFakeMarket(fx), B: paper.NewBroker(1000, 4, 3), prem: map[string]Premium{}, tick: map[string]Ticker{}, oiCache: map[string]oiEntry{},
		logger: log.New(io.Discard, "", 0)}
}
