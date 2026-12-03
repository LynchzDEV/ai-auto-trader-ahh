package feed

import (
	"strings"
	"testing"
	"time"
)

func TestParseBinanceKlineAndFundingCSV(t *testing.T) {
	csv := "open_time,open,high,low,close,volume,close_time,quote_volume,count,taker_buy_volume,taker_buy_quote_volume,ignore\n" +
		"1717200000000,67577.90,67729.90,67535.40,67690.00,3025.451,1717203599999,1,1,1,1,0\n" +
		"1717203600000,67690.10,67742.10,67480.00,67600.00,3219.815,1717207199999,1,1,1,1,0\n"
	cs, err := ParseBinanceKlineCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].Close != 67690 || cs[1].OpenTime != 1717203600000 {
		t.Fatalf("candles %+v", cs)
	}
	fund := "calc_time,funding_interval_hours,last_funding_rate\n1717200000000,8,0.00010000\n"
	fs, err := ParseFundingCSV(strings.NewReader(fund))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 || fs[0].Rate != 0.0001 {
		t.Fatalf("funding %+v", fs)
	}
}

func TestParsePublicJSON(t *testing.T) {
	binance := `[[1717200000000,"100","110","90","105","12",1717203599999,"0",1,"0","0","0"]]`
	cs, err := ParseBinanceKlineJSON([]byte(binance))
	if err != nil || len(cs) != 1 || cs[0].Close != 105 {
		t.Fatalf("binance %+v %v", cs, err)
	}
	okx := `{"code":"0","data":[["1717203600000","2","3","1","2.5","9","0","0","1"],["1717200000000","1","2","0.5","1.5","8","0","0","0"]],"msg":""}`
	cs, err = ParseOKXCandles([]byte(okx))
	if err != nil || len(cs) != 2 || cs[0].OpenTime != 1717200000000 || !cs[0].Forming {
		t.Fatalf("okx %+v %v", cs, err)
	}
	bybit := `{"retCode":0,"retMsg":"OK","result":{"list":[["1717200000000","100","110","90","105","12","0"]]}}`
	cs, err = ParseBybitKlines([]byte(bybit))
	if err != nil || len(cs) != 1 || cs[0].High != 110 {
		t.Fatalf("bybit %+v %v", cs, err)
	}
	okxFund := `{"code":"0","data":[{"fundingRate":"0.0001","fundingTime":"1717200000000"}],"msg":""}`
	fs, err := ParseOKXFunding([]byte(okxFund))
	if err != nil || len(fs) != 1 || fs[0].Rate != 0.0001 {
		t.Fatalf("okx funding %+v %v", fs, err)
	}
}

func TestSplitFormingAndMonths(t *testing.T) {
	cs := []Candle{
		{OpenTime: 0, CloseTime: 10, Open: 1, High: 1, Low: 1, Close: 1},
		{OpenTime: 10, CloseTime: 20, Open: 1, High: 1, Low: 1, Close: 1, Forming: true},
	}
	// OpenTime 0 is dropped by Sort but SplitForming does not sort.
	closed, forming := SplitForming(cs, time.UnixMilli(15))
	if len(closed) != 1 || forming == nil || !forming.Forming {
		t.Fatalf("split closed=%d forming=%v", len(closed), forming)
	}
	months := Months(time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), time.Date(2024, 3, 2, 0, 0, 0, 0, time.UTC))
	if strings.Join(months, ",") != "2024-01,2024-02,2024-03" {
		t.Fatal(months)
	}
	if OKXInst("BTCUSDT") != "BTC-USDT-SWAP" {
		t.Fatal(OKXInst("BTCUSDT"))
	}
}

func TestHTTPStatusUnavailable(t *testing.T) {
	err := &HTTPStatusError{Status: 451, URL: "https://fapi.binance.com"}
	if !strings.Contains(err.Error(), "451") {
		t.Fatal(err)
	}
	if !errorsIsUnavailable(err) {
		t.Fatal("451 should be unavailable")
	}
}

func errorsIsUnavailable(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "451") || strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "404"))
}
