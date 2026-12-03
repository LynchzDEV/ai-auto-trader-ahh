package feed

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseBinanceKlineCSV parses a Binance vision kline CSV (with or without a header).
func ParseBinanceKlineCSV(r io.Reader) ([]Candle, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = false
	var out []Candle
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rec) < 6 {
			continue
		}
		openTime, err := strconv.ParseInt(strings.TrimSpace(rec[0]), 10, 64)
		if err != nil {
			continue // header
		}
		c, err := candleFromStrings(openTime, rec[1], rec[2], rec[3], rec[4], rec[5])
		if err != nil {
			return nil, fmt.Errorf("kline csv %d: %w", openTime, err)
		}
		if len(rec) > 6 {
			if ct, err := strconv.ParseInt(strings.TrimSpace(rec[6]), 10, 64); err == nil {
				c.CloseTime = ct
			}
		}
		out = append(out, c)
	}
	return SortDedupCandles(out), nil
}

// ParseFundingCSV parses Binance vision fundingRate CSVs.
func ParseFundingCSV(r io.Reader) ([]Funding, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	var out []Funding
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(rec) < 2 {
			continue
		}
		ts, err := strconv.ParseInt(strings.TrimSpace(rec[0]), 10, 64)
		if err != nil {
			continue
		}
		rateField := rec[len(rec)-1]
		if len(rec) >= 3 {
			rateField = rec[2]
		}
		rate, err := strconv.ParseFloat(strings.TrimSpace(rateField), 64)
		if err != nil {
			return nil, fmt.Errorf("funding %d: %w", ts, err)
		}
		out = append(out, Funding{Time: ts, Rate: rate})
	}
	return SortDedupFunding(out), nil
}

// ParseBinanceKlineJSON parses the REST kline array returned by Binance-compatible APIs.
func ParseBinanceKlineJSON(body []byte) ([]Candle, error) {
	var raw [][]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("binance kline json: %w", err)
	}
	out := make([]Candle, 0, len(raw))
	for _, row := range raw {
		if len(row) < 6 {
			continue
		}
		c, err := candleFromStrings(rawInt(row[0]), rawString(row[1]), rawString(row[2]), rawString(row[3]), rawString(row[4]), rawString(row[5]))
		if err != nil {
			return nil, err
		}
		if len(row) > 6 {
			c.CloseTime = rawInt(row[6])
		}
		out = append(out, c)
	}
	return SortDedupCandles(out), nil
}

// ParseOKXCandles parses OKX market candle payloads (newest first).
func ParseOKXCandles(body []byte) ([]Candle, error) {
	var payload struct {
		Code string     `json:"code"`
		Msg  string     `json:"msg"`
		Data [][]string `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("okx candles: %w", err)
	}
	if payload.Code != "0" {
		return nil, fmt.Errorf("okx candles code %s: %s", payload.Code, payload.Msg)
	}
	out := make([]Candle, 0, len(payload.Data))
	for _, row := range payload.Data {
		if len(row) < 6 {
			continue
		}
		ts, err := strconv.ParseInt(row[0], 10, 64)
		if err != nil {
			return nil, err
		}
		c, err := candleFromStrings(ts, row[1], row[2], row[3], row[4], row[5])
		if err != nil {
			return nil, err
		}
		if len(row) > 8 && row[8] == "0" {
			c.Forming = true
		}
		out = append(out, c)
	}
	return SortDedupCandles(out), nil
}

// ParseOKXFunding parses OKX funding-rate-history payloads.
func ParseOKXFunding(body []byte) ([]Funding, error) {
	var payload struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
		Data []struct {
			FundingRate string `json:"fundingRate"`
			FundingTime string `json:"fundingTime"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("okx funding: %w", err)
	}
	if payload.Code != "0" {
		return nil, fmt.Errorf("okx funding code %s: %s", payload.Code, payload.Msg)
	}
	out := make([]Funding, 0, len(payload.Data))
	for _, row := range payload.Data {
		ts, err := strconv.ParseInt(row.FundingTime, 10, 64)
		if err != nil {
			return nil, err
		}
		rate, err := strconv.ParseFloat(row.FundingRate, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, Funding{Time: ts, Rate: rate})
	}
	return SortDedupFunding(out), nil
}

// ParseBybitKlines parses Bybit v5 market kline payloads (newest first).
func ParseBybitKlines(body []byte) ([]Candle, error) {
	var payload struct {
		RetCode int    `json:"retCode"`
		RetMsg  string `json:"retMsg"`
		Result  struct {
			List [][]string `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("bybit klines: %w", err)
	}
	if payload.RetCode != 0 {
		return nil, fmt.Errorf("bybit retCode %d: %s", payload.RetCode, payload.RetMsg)
	}
	out := make([]Candle, 0, len(payload.Result.List))
	for _, row := range payload.Result.List {
		if len(row) < 6 {
			continue
		}
		ts, err := strconv.ParseInt(row[0], 10, 64)
		if err != nil {
			return nil, err
		}
		c, err := candleFromStrings(ts, row[1], row[2], row[3], row[4], row[5])
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return SortDedupCandles(out), nil
}

func candleFromStrings(openTime int64, o, h, l, c, v string) (Candle, error) {
	op, err := strconv.ParseFloat(strings.TrimSpace(o), 64)
	if err != nil {
		return Candle{}, err
	}
	hi, err := strconv.ParseFloat(strings.TrimSpace(h), 64)
	if err != nil {
		return Candle{}, err
	}
	lo, err := strconv.ParseFloat(strings.TrimSpace(l), 64)
	if err != nil {
		return Candle{}, err
	}
	cl, err := strconv.ParseFloat(strings.TrimSpace(c), 64)
	if err != nil {
		return Candle{}, err
	}
	vol, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return Candle{}, err
	}
	return Candle{OpenTime: openTime, Open: op, High: hi, Low: lo, Close: cl, Volume: vol}, nil
}

func rawString(m json.RawMessage) string {
	m = bytes.TrimSpace(m)
	var s string
	if err := json.Unmarshal(m, &s); err == nil {
		return s
	}
	return string(m)
}

func rawInt(m json.RawMessage) int64 {
	m = bytes.TrimSpace(m)
	var n int64
	if err := json.Unmarshal(m, &n); err == nil {
		return n
	}
	var s string
	if err := json.Unmarshal(m, &s); err == nil {
		n, _ = strconv.ParseInt(s, 10, 64)
		return n
	}
	return 0
}
