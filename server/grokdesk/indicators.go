package grokdesk

import (
	"math"
	"sort"
	"strconv"

	"auto-trader-ahh/feed"
)

// F is a float that marshals with 7 significant digits so prices of any scale stay compact.
type F float64

func (f F) MarshalJSON() ([]byte, error) {
	v := float64(f)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return []byte("null"), nil
	}
	return []byte(strconv.FormatFloat(v, 'g', 7, 64)), nil
}

func emaSeries(v []float64, n int) []float64 {
	out := make([]float64, len(v))
	if n <= 0 || len(v) < n {
		return out
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += v[i]
	}
	prev := sum / float64(n)
	out[n-1] = prev
	k := 2.0 / float64(n+1)
	for i := n; i < len(v); i++ {
		prev = v[i]*k + prev*(1-k)
		out[i] = prev
	}
	return out
}

func rsiWilder(c []float64, n int) []float64 {
	out := make([]float64, len(c))
	if len(c) <= n {
		return out
	}
	var g, l float64
	for i := 1; i <= n; i++ {
		d := c[i] - c[i-1]
		if d > 0 {
			g += d
		} else {
			l -= d
		}
	}
	g /= float64(n)
	l /= float64(n)
	out[n] = rsiFrom(g, l)
	for i := n + 1; i < len(c); i++ {
		d := c[i] - c[i-1]
		up, dn := 0.0, 0.0
		if d > 0 {
			up = d
		} else {
			dn = -d
		}
		g = (g*float64(n-1) + up) / float64(n)
		l = (l*float64(n-1) + dn) / float64(n)
		out[i] = rsiFrom(g, l)
	}
	return out
}

func rsiFrom(g, l float64) float64 {
	if l == 0 {
		if g == 0 {
			return 50
		}
		return 100
	}
	return 100 - 100/(1+g/l)
}

func atrWilder(h, l, c []float64, n int) []float64 {
	out := make([]float64, len(c))
	if len(c) <= n {
		return out
	}
	tr := func(i int) float64 {
		a := h[i] - l[i]
		b := math.Abs(h[i] - c[i-1])
		d := math.Abs(l[i] - c[i-1])
		return math.Max(a, math.Max(b, d))
	}
	sum := 0.0
	for i := 1; i <= n; i++ {
		sum += tr(i)
	}
	prev := sum / float64(n)
	out[n] = prev
	for i := n + 1; i < len(c); i++ {
		prev = (prev*float64(n-1) + tr(i)) / float64(n)
		out[i] = prev
	}
	return out
}

func macdSeries(c []float64, fast, slow, sig int) (macd, signal, hist []float64) {
	n := len(c)
	macd, signal, hist = make([]float64, n), make([]float64, n), make([]float64, n)
	ef, es := emaSeries(c, fast), emaSeries(c, slow)
	if n < slow+sig {
		return
	}
	for i := slow - 1; i < n; i++ {
		macd[i] = ef[i] - es[i]
	}
	s := emaSeries(macd[slow-1:], sig)
	for i := range s {
		signal[slow-1+i] = s[i]
	}
	for i := slow - 1 + sig - 1; i < n; i++ {
		hist[i] = macd[i] - signal[i]
	}
	return
}

// aggregate builds complete higher-timeframe bars from closed lower bars.
func aggregate(cs []feed.Candle, stepMS int64, per int) []feed.Candle {
	var out []feed.Candle
	i := 0
	for i < len(cs) {
		b := cs[i].OpenTime - cs[i].OpenTime%stepMS
		if cs[i].OpenTime != b {
			i++
			continue
		}
		if i+per > len(cs) {
			break
		}
		g := cs[i : i+per]
		ok := true
		for j := 1; j < per; j++ {
			if g[j].OpenTime != g[j-1].OpenTime+stepMS/int64(per) {
				ok = false
			}
		}
		if !ok {
			i++
			continue
		}
		c := feed.Candle{OpenTime: b, Open: g[0].Open, High: g[0].High, Low: g[0].Low, Close: g[per-1].Close, CloseTime: g[per-1].CloseTime}
		for _, x := range g {
			c.High = math.Max(c.High, x.High)
			c.Low = math.Min(c.Low, x.Low)
			c.Volume += x.Volume
		}
		out = append(out, c)
		i += per
	}
	return out
}

// Bar is a compact candle row: [open_time_sec, o, h, l, c, v].
type Bar [6]float64

func (b Bar) MarshalJSON() ([]byte, error) {
	out := []byte("[" + strconv.FormatInt(int64(b[0]), 10))
	for _, v := range b[1:] {
		out = append(out, ',')
		f, _ := F(v).MarshalJSON()
		out = append(out, f...)
	}
	return append(out, ']'), nil
}

// TF holds indicators for one timeframe, computed on closed bars only.
type TF struct {
	Interval     string `json:"interval"`
	Bars         int    `json:"bars"`
	LastClose    F      `json:"last_close"`
	EMA9         F      `json:"ema9"`
	EMA21        F      `json:"ema21"`
	EMASpreadPct F      `json:"ema_spread_pct"` // (ema9-ema21)/ema21*100, signed
	PxVsEMA21Pct F      `json:"price_vs_ema21_pct"`
	MACD         F      `json:"macd"`
	MACDSignal   F      `json:"macd_signal"`
	MACDHist     F      `json:"macd_hist"`
	MACDHistPrev F      `json:"macd_hist_prev"`
	RSI          F      `json:"rsi"`
	ATR          F      `json:"atr"`
	ATRPct       F      `json:"atr_pct"`
	VolRatioPct  F      `json:"vol_ratio_pct"` // last closed volume vs median of prior 5, %
	High40       F      `json:"high_40"`
	Low40        F      `json:"low_40"`
	WickUp5      int    `json:"upper_wick_rejections_last5"`
	WickDown5    int    `json:"lower_wick_rejections_last5"`
	Trend        string `json:"trend"` // UP, DOWN, FLAT
	LongScore    int    `json:"long_score"`
	ShortScore   int    `json:"short_score"`
	Recent       []Bar  `json:"recent"`
}

// IndParams are the indicator periods.
type IndParams struct{ EMAFast, EMASlow, RSI, ATR, MACDF, MACDS, MACDSig int }

func defaultInd(c *Config) IndParams {
	in := c.Strategy.Config.Indicators
	p := IndParams{EMAFast: 9, EMASlow: 21, RSI: orInt(in.RSIPeriod, 14), ATR: orInt(in.ATRPeriod, 14),
		MACDF: orInt(in.MACDFast, 12), MACDS: orInt(in.MACDSlow, 26), MACDSig: orInt(in.MACDSignal, 9)}
	if len(in.EMAPeriods) >= 2 {
		p.EMAFast, p.EMASlow = in.EMAPeriods[0], in.EMAPeriods[1]
	}
	return p
}

func computeTF(interval string, cs []feed.Candle, p IndParams, minVolRatio float64, recent int) *TF {
	n := len(cs)
	tf := &TF{Interval: interval, Bars: n}
	if n < p.MACDS+p.MACDSig+2 {
		return tf
	}
	cl, hi, lo, vol := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	for i, c := range cs {
		cl[i], hi[i], lo[i], vol[i] = c.Close, c.High, c.Low, c.Volume
	}
	e1, e2 := emaSeries(cl, p.EMAFast), emaSeries(cl, p.EMASlow)
	m, sg, h := macdSeries(cl, p.MACDF, p.MACDS, p.MACDSig)
	rs := rsiWilder(cl, p.RSI)
	at := atrWilder(hi, lo, cl, p.ATR)
	i := n - 1
	tf.LastClose = F(cl[i])
	tf.EMA9, tf.EMA21 = F(e1[i]), F(e2[i])
	if e2[i] > 0 {
		tf.EMASpreadPct = F((e1[i] - e2[i]) / e2[i] * 100)
		tf.PxVsEMA21Pct = F((cl[i] - e2[i]) / e2[i] * 100)
	}
	tf.MACD, tf.MACDSignal, tf.MACDHist, tf.MACDHistPrev = F(m[i]), F(sg[i]), F(h[i]), F(h[i-1])
	tf.RSI = F(rs[i])
	tf.ATR = F(at[i])
	if cl[i] > 0 {
		tf.ATRPct = F(at[i] / cl[i] * 100)
	}
	if n >= 7 {
		w := append([]float64(nil), vol[n-6:n-1]...)
		sort.Float64s(w)
		if w[2] > 0 {
			tf.VolRatioPct = F(vol[i] / w[2] * 100)
		}
	}
	lim := 40
	if n < lim {
		lim = n
	}
	tf.High40, tf.Low40 = F(hi[n-lim]), F(lo[n-lim])
	for _, c := range cs[n-lim:] {
		tf.High40 = F(math.Max(float64(tf.High40), c.High))
		tf.Low40 = F(math.Min(float64(tf.Low40), c.Low))
	}
	for _, c := range cs[n-5:] {
		body := math.Abs(c.Close - c.Open)
		if body <= 0 {
			continue
		}
		if c.High-math.Max(c.Open, c.Close) > body*0.5 {
			tf.WickUp5++
		}
		if math.Min(c.Open, c.Close)-c.Low > body*0.5 {
			tf.WickDown5++
		}
	}
	switch {
	case e1[i] > e2[i] && cl[i] > e2[i]:
		tf.Trend = "UP"
	case e1[i] < e2[i] && cl[i] < e2[i]:
		tf.Trend = "DOWN"
	default:
		tf.Trend = "FLAT"
	}
	volOK := float64(tf.VolRatioPct) >= minVolRatio
	if tf.Trend == "UP" {
		tf.LongScore++
	}
	if h[i] > 0 {
		tf.LongScore++
	} else if h[i] < 0 {
		tf.ShortScore++
	}
	if rs[i] > 50 && rs[i] <= 85 {
		tf.LongScore++
	}
	if rs[i] < 50 && rs[i] >= 15 {
		tf.ShortScore++
	}
	if tf.Trend == "DOWN" {
		tf.ShortScore++
	}
	if volOK {
		if tf.LongScore > 0 || tf.Trend == "UP" {
			tf.LongScore++
		}
		if tf.ShortScore > 0 || tf.Trend == "DOWN" {
			tf.ShortScore++
		}
	}
	if recent > n {
		recent = n
	}
	for _, c := range cs[n-recent:] {
		tf.Recent = append(tf.Recent, Bar{float64(c.OpenTime / 1000), c.Open, c.High, c.Low, c.Close, c.Volume})
	}
	return tf
}
