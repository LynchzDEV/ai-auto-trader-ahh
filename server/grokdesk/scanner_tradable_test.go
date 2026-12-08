package grokdesk

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func tradableScanDesk(t *testing.T) *Desk {
	t.Helper()
	writeUni(t, "AUSDT", "BUSDT", "CUSDT", "DUSDT")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// ranked by plain score: A (widest range) > B > C > D
		w.Write([]byte(`[{"symbol":"AUSDT","lastPrice":"1","priceChangePercent":"40","highPrice":"2","lowPrice":"1","quoteVolume":"50000000"},
		{"symbol":"BUSDT","lastPrice":"1","priceChangePercent":"20","highPrice":"1.5","lowPrice":"1","quoteVolume":"50000000"},
		{"symbol":"CUSDT","lastPrice":"1","priceChangePercent":"10","highPrice":"1.2","lowPrice":"1","quoteVolume":"50000000"},
		{"symbol":"DUSDT","lastPrice":"1","priceChangePercent":"5","highPrice":"1.1","lowPrice":"1","quoteVolume":"50000000"}]`))
	}))
	t.Cleanup(srv.Close)
	c := &Config{Scanner: ScannerConfig{Enabled: true, TopN: 2, OIPrefilter: 10, MinQuoteVolUSD: 1e7, SeedRankLimit: 10, ScoreMode: "plain"}}
	prem := map[string]Premium{}
	for _, s := range []string{"AUSDT", "BUSDT", "CUSDT", "DUSDT"} {
		prem[s] = Premium{}
	}
	return &Desk{C: c, S: &State{}, M: &Market{Base: srv.URL, Tries: 1}, prem: prem, logger: log.New(io.Discard, "", 0)}
}

func TestScannerFillsTopNWithTradableSymbols(t *testing.T) {
	d := tradableScanDesk(t)
	d.Tradable = func(context.Context) (map[string]bool, error) {
		return map[string]bool{"BUSDT": true, "DUSDT": true, "CUSDT": true}, nil // A is not listed on the order exchange
	}
	if err := d.scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := d.S.Scanner.Selected; !reflect.DeepEqual(got, []string{"BUSDT", "CUSDT"}) {
		t.Fatalf("selected %v, want [BUSDT CUSDT]", got)
	}
	for _, e := range d.S.Scanner.Ranking {
		if e.Symbol == "AUSDT" {
			t.Fatal("untradable symbol must not be ranked (rules trade by rank)")
		}
	}
}

func TestScannerUnfilteredWhenSymbolListFails(t *testing.T) {
	d := tradableScanDesk(t)
	d.Tradable = func(context.Context) (map[string]bool, error) { return nil, errors.New("down") }
	if err := d.scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := d.S.Scanner.Selected; !reflect.DeepEqual(got, []string{"AUSDT", "BUSDT"}) {
		t.Fatalf("selected %v, want [AUSDT BUSDT]", got)
	}
}

func TestScannerDueRerankMins(t *testing.T) {
	c := &Config{Scanner: ScannerConfig{Enabled: true, RefreshMins: 60}}
	d := &Desk{C: c, S: &State{}}
	d.S.Scanner.UpdatedMS = time.Now().Add(-4*time.Minute - 50*time.Second).UnixMilli()
	if d.scannerDue() {
		t.Fatal("rerank off: a 4m50s old ranking must not be due (refresh 60m)")
	}
	c.Scanner.RerankMins = 5
	if !d.scannerDue() {
		t.Fatal("rerank 5m: a 4m50s old ranking (cycle jitter) must be due")
	}
	d.S.Scanner.UpdatedMS = time.Now().Add(-2 * time.Minute).UnixMilli()
	if d.scannerDue() {
		t.Fatal("rerank 5m: a 2m old ranking must not be due")
	}
}
