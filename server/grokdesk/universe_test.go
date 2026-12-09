package grokdesk

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// writeUni points the guard at a temp universe file and ban file (never the real ones).
func writeUni(t *testing.T, syms ...string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GROKDESK_BAN_FILE", filepath.Join(dir, "ban.json"))
	p := filepath.Join(dir, "u.json")
	t.Setenv("GROKDESK_UNIVERSE_FILE", p)
	if syms != nil {
		raw, _ := json.Marshal(universeFile{FetchedMS: time.Now().UnixMilli(), Symbols: syms})
		os.WriteFile(p, raw, 0o644)
	}
	return p
}

// gateServer fakes Gate.io: tickers for BTC, BVOL, MNT; candles for anything. hits counts requests.
func gateServer(t *testing.T, hits *int32) *Market {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/futures/usdt/tickers", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		all := `[{"contract":"BTC_USDT","last":"100000","change_percentage":"1","high_24h":"101000","low_24h":"99000","volume_24h_quote":"5000000000","mark_price":"100001","funding_rate":"0.0001"},
		{"contract":"BVOL_USDT","last":"106","change_percentage":"9","high_24h":"140","low_24h":"100","volume_24h_quote":"900000000","mark_price":"106.1","funding_rate":"0"},
		{"contract":"MNT_USDT","last":"0.2445","change_percentage":"-3","high_24h":"0.27","low_24h":"0.24","volume_24h_quote":"900000000","mark_price":"0.2446","funding_rate":"0"}]`
		if c := r.URL.Query().Get("contract"); c != "" {
			var rows []map[string]any
			json.Unmarshal([]byte(all), &rows)
			for _, x := range rows {
				if x["contract"] == c {
					b, _ := json.Marshal([]any{x})
					w.Write(b)
					return
				}
			}
			w.Write([]byte("[]"))
			return
		}
		w.Write([]byte(all))
	})
	mux.HandleFunc("/futures/usdt/candlesticks", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		w.Write([]byte(`[{"t":1796420000,"o":"1","h":"2","l":"0.5","c":"1.5","sum":"1000"}]`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Market{Base: "http://127.0.0.1:1", GateBase: srv.URL}
}

func TestGateFallbackRejectsNonBinanceSymbols(t *testing.T) {
	writeUni(t, "BTCUSDT", "ETHUSDT")
	var hits int32
	m := gateServer(t, &hits)
	ctx := context.Background()
	for _, sym := range []string{"BVOLUSDT", "MNTUSDT"} {
		if _, err := m.gateKlines(ctx, sym, "5m", 10); err == nil || !strings.Contains(err.Error(), "universe guard") {
			t.Fatalf("%s klines should be rejected by the universe guard, got %v", sym, err)
		}
		if _, _, err := m.gateOIHist(ctx, sym); err == nil || !strings.Contains(err.Error(), "universe guard") {
			t.Fatalf("%s oi should be rejected, got %v", sym, err)
		}
	}
	if hits != 0 {
		t.Fatalf("rejected symbols must not even reach Gate, got %d requests", hits)
	}
	if _, err := m.gateKlines(ctx, "BTCUSDT", "5m", 10); err != nil {
		t.Fatalf("BTC should pass: %v", err)
	}
	prem, err := m.gatePremium(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := prem["BTCUSDT"]; !ok || len(prem) != 1 {
		t.Fatalf("gate premium must hold only BTC, got %v", prem)
	}
	tk, err := m.gateTickerList(ctx)
	if err != nil || len(tk) != 1 || tk[0].Symbol != "BTCUSDT" {
		t.Fatalf("gate tickers must hold only BTC, got %v %v", tk, err)
	}
}

func TestGateFailsClosedWithoutUniverse(t *testing.T) {
	writeUni(t) // no file
	var hits int32
	m := gateServer(t, &hits)
	if _, err := m.gateKlines(context.Background(), "BTCUSDT", "5m", 10); err == nil {
		t.Fatal("with no universe list the gate path must refuse everything")
	}
	if prem, _ := m.gatePremium(context.Background()); len(prem) != 0 {
		t.Fatalf("no list -> no gate premium, got %v", prem)
	}
}

func TestKlinesFallbackToGateStaysGuarded(t *testing.T) {
	writeUni(t, "BTCUSDT")
	var hits int32
	m := gateServer(t, &hits)
	// Binance "banned": write the shared ban file so Klines() goes straight to Gate.
	until := time.Now().Add(time.Hour).UnixMilli()
	raw, _ := json.Marshal(map[string]any{"until": until})
	os.WriteFile(banFilePath(), raw, 0o644)
	banMu.Lock()
	banRead = time.Time{}
	banMu.Unlock()
	if _, err := m.Klines(context.Background(), "BVOLUSDT", "5m", 10); err == nil {
		t.Fatal("BVOL klines via Gate fallback must fail")
	}
	if _, err := m.Klines(context.Background(), "BTCUSDT", "5m", 10); err != nil {
		t.Fatalf("BTC via Gate fallback should work: %v", err)
	}
}

func TestRefreshUniverseWritesFiltersAndKeepsCacheOnFailure(t *testing.T) {
	p := writeUni(t)
	var fail atomic.Bool
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if fail.Load() {
			w.WriteHeader(418)
			w.Write([]byte(`{"code":-1003,"msg":"banned until 1"}`))
			return
		}
		var rows []exInfoSym
		for i := 0; i < 60; i++ {
			rows = append(rows, exInfoSym{Symbol: "C" + string(rune('A'+i/26)) + string(rune('A'+i%26)) + "USDT", Status: "TRADING", ContractType: "PERPETUAL", QuoteAsset: "USDT"})
		}
		rows = append(rows,
			exInfoSym{"BTCUSDT", "TRADING", "PERPETUAL", "USDT"},
			exInfoSym{"OLDUSDT", "BREAK", "PERPETUAL", "USDT"},
			exInfoSym{"BTCUSDT_261225", "TRADING", "CURRENT_QUARTER", "USDT"},
			exInfoSym{"BTCUSDC", "TRADING", "PERPETUAL", "USDC"})
		json.NewEncoder(w).Encode(map[string]any{"symbols": rows})
	}))
	defer srv.Close()
	m := &Market{Base: srv.URL}
	if err := m.RefreshUniverse(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := tradableSet()
	if !s["BTCUSDT"] || s["OLDUSDT"] || s["BTCUSDT_261225"] || s["BTCUSDC"] || s["BVOLUSDT"] || s["MNTUSDT"] {
		t.Fatalf("filter wrong: %d symbols", len(s))
	}
	// age the file so a refresh is due, then make the source fail: cached copy must survive.
	raw, _ := os.ReadFile(p)
	var f universeFile
	json.Unmarshal(raw, &f)
	f.FetchedMS = time.Now().Add(-48 * time.Hour).UnixMilli()
	raw, _ = json.Marshal(f)
	os.WriteFile(p, raw, 0o644)
	os.Chtimes(p, time.Now().Add(time.Minute), time.Now().Add(time.Minute))
	uni.Lock()
	uni.lastTry = time.Time{}
	uni.Unlock()
	fail.Store(true)
	if err := m.RefreshUniverse(context.Background()); err == nil {
		t.Fatal("expected refresh error")
	}
	if s2 := tradableSet(); !s2["BTCUSDT"] || len(s2) != len(s) {
		t.Fatal("stale cache must be kept when refresh fails")
	}
	before := atomic.LoadInt32(&calls)
	m.RefreshUniverse(context.Background()) // within retry window: no new call
	if atomic.LoadInt32(&calls) != before {
		t.Fatal("refresh must not retry within the back-off window")
	}
}

func TestMarkoutClosesNonBinancePositionsAtGateMark(t *testing.T) {
	writeUni(t, "BTCUSDT", "AGTUSDT")
	var hits int32
	d := testDesk(t)
	d.M = gateServer(t, &hits)
	d.C.OpsDir = t.TempDir()
	os.MkdirAll(d.C.path("state"), 0o755)
	d.B.Open("MNTUSDT", "long", 125, 0.2623, 1, 0.24, 0.34, time.Now().Add(-time.Hour).UnixMilli())
	d.B.Open("AGTUSDT", "long", 100, 0.02, 2, 0.018, 0, time.Now().Add(-time.Hour).UnixMilli())
	d.markoutNonBinance(context.Background(), time.Now())
	if _, ok := d.B.Positions["MNTUSDT"]; ok {
		t.Fatal("MNT position must be marked out")
	}
	if _, ok := d.B.Positions["AGTUSDT"]; !ok {
		t.Fatal("Binance symbol must be left alone")
	}
	tr := d.B.Trades[len(d.B.Trades)-1]
	if tr.Reason != "non_binance_markout" || tr.NetPnL >= 0 {
		t.Fatalf("unexpected trade %+v", tr)
	}
	if tr.Exit > 0.2446 || tr.Exit < 0.2440 { // long: Gate mark 0.2446 minus adverse slippage (0 in testDesk)
		t.Fatalf("exit should be the Gate mark, got %v", tr.Exit)
	}
	raw, err := os.ReadFile(d.C.path("state", "ledger_notes.jsonl"))
	if err != nil || !strings.Contains(string(raw), `"price_source":"gate_mark"`) {
		t.Fatalf("ledger note missing: %v %s", err, raw)
	}
}

func TestPreCheckEntryRejectsNonBinance(t *testing.T) {
	writeUni(t, "BTCUSDT")
	d := testDesk(t)
	d.prem["BVOLUSDT"] = Premium{Mark: 106}
	if err := d.preCheckEntry(Decision{Symbol: "BVOLUSDT", Action: "LONG", SLPct: 2}); err == nil || !strings.Contains(err.Error(), "not a TRADING USDT-M perpetual") {
		t.Fatalf("entry on BVOL must be rejected even if the data source has a mark, got %v", err)
	}
}
