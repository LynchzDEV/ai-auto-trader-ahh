package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"auto-trader-ahh/feed"
	"auto-trader-ahh/rules"
)

type fileCfg struct {
	Symbols     []string `json:"symbols"`
	Interval    string   `json:"interval"`
	EMAFast     int      `json:"ema_fast"`
	EMASlow     int      `json:"ema_slow"`
	ADXMin      float64  `json:"adx_min"`
	ATRStopMult float64  `json:"atr_stop_mult"`
	ATRTakeMult float64  `json:"atr_take_mult"`
	RSILong     float64  `json:"rsi_long_reclaim"`
	RSIShort    float64  `json:"rsi_short_reclaim"`
	Leverage    int      `json:"leverage"`
	PositionPct float64  `json:"position_pct"`
}

func main() {
	ctx := context.Background()
	now := time.Now().UTC()
	paths := []string{"/home/box/ahh/server/paper.json", "/home/box/ahh/server/paper-meme.json"}
	if len(os.Args) > 1 {
		paths = os.Args[1:]
	}
	for _, path := range paths {
		if err := dump(ctx, path, now); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
		}
	}
}

func dump(ctx context.Context, path string, now time.Time) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cfg fileCfg
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	p := (rules.Params{
		EMAFast:     cfg.EMAFast,
		EMASlow:     cfg.EMASlow,
		ADXMin:      cfg.ADXMin,
		ATRStopMult: cfg.ATRStopMult,
		ATRTakeMult: cfg.ATRTakeMult,
		RSILong:     cfg.RSILong,
		RSIShort:    cfg.RSIShort,
		Leverage:    cfg.Leverage,
		PositionPct: cfg.PositionPct,
	}).Normalize()
	fmt.Printf("=== %s interval=%s adx_min=%.2f rsi_long=%.1f rsi_short=%.1f ema=%d/%d ===\n",
		path, cfg.Interval, p.ADXMin, p.RSILong, p.RSIShort, p.EMAFast, p.EMASlow)
	for _, sym := range cfg.Symbols {
		cs, src, err := feed.LoadRecent(ctx, sym, cfg.Interval, 400, nil, nil)
		if err != nil {
			fmt.Printf("%s LOAD_ERROR %v\n", sym, err)
			continue
		}
		closed, _ := feed.SplitForming(cs, now)
		if len(closed) < 3 {
			fmt.Printf("%s too few closed bars via %s (%d)\n", sym, src, len(closed))
			continue
		}
		ser := rules.Prepare(closed, p)
		newest := time.UnixMilli(closed[len(closed)-1].OpenTime).UTC().Format(time.RFC3339)
		fmt.Printf("-- %s via %s newest_closed=%s --\n", sym, src, newest)
		for _, idx := range []int{len(closed) - 2, len(closed) - 1} {
			c := closed[idx]
			snap := ser.At(idx)
			prevRSI := 0.0
			if idx > 0 {
				prevRSI = ser.RSI[idx-1]
			}
			spread := 0.0
			if snap.Price > 0 {
				spread = abs(snap.EMAFast-snap.EMASlow) / snap.Price
			}
			dec := rules.Eval(sym, "", 1000, snap, p)
			bar := time.UnixMilli(c.OpenTime).UTC().Format(time.RFC3339)
			fmt.Printf("  bar=%s close=%.6g ready=%t regime=%s signal=%s adx=%.2f rsi=%.2f prev_rsi=%.2f ema=%.6g/%.6g spread_pct=%.4f atr=%.6g px=%.6g -> %s (%s) | %s\n",
				bar, c.Close, snap.Ready, snap.Regime, snap.Signal, snap.ADX, snap.RSI, prevRSI, snap.EMAFast, snap.EMASlow, spread*100, snap.ATR, snap.Price, dec.Action, dec.Reasoning, distance(snap, prevRSI, spread, p))
		}
	}
	return nil
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func distance(s rules.Snapshot, prevRSI, spread float64, p rules.Params) string {
	if !s.Ready {
		return "not-ready"
	}
	out := ""
	if s.ADX < p.ADXMin {
		out += fmt.Sprintf("ADX %.2f need >= %.2f (%+.2f); ", s.ADX, p.ADXMin, s.ADX-p.ADXMin)
	} else {
		out += fmt.Sprintf("ADX %.2f ok (>= %.2f); ", s.ADX, p.ADXMin)
	}
	if spread < 0.001 {
		out += fmt.Sprintf("EMA spread %.4f%% need >= 0.10%%; ", spread*100)
	} else {
		out += fmt.Sprintf("EMA spread %.4f%% ok; ", spread*100)
	}
	pxVsFast, pxVsSlow := 0.0, 0.0
	if s.EMAFast > 0 {
		pxVsFast = (s.Price - s.EMAFast) / s.EMAFast * 100
	}
	if s.EMASlow > 0 {
		pxVsSlow = (s.Price - s.EMASlow) / s.EMASlow * 100
	}
	out += fmt.Sprintf("px vs emaFast %+.3f%% vs emaSlow %+.3f%%; ", pxVsFast, pxVsSlow)
	out += fmt.Sprintf("RSI %.2f (prev %.2f) long-reclaim prev<%.0f and now>=%.0f; short-reclaim prev>%.0f and now<=%.0f",
		s.RSI, prevRSI, p.RSILong, p.RSILong, p.RSIShort, p.RSIShort)
	if s.Signal != "flat" {
		out += "; ENTRY SIGNAL"
	}
	return out
}
