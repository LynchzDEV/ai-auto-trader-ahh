package rules

import "math"

func emaSeries(values []float64, period int) []float64 {
	out := make([]float64, len(values))
	if period <= 0 || len(values) < period {
		return out
	}
	sum := 0.0
	for i := 0; i < period; i++ {
		sum += values[i]
	}
	out[period-1] = sum / float64(period)
	k := 2.0 / float64(period+1)
	for i := period; i < len(values); i++ {
		out[i] = values[i]*k + out[i-1]*(1-k)
	}
	return out
}

func rsiSeries(closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	if period <= 0 || len(closes) <= period {
		return out
	}
	var gain, loss float64
	for i := 1; i <= period; i++ {
		d := closes[i] - closes[i-1]
		if d >= 0 {
			gain += d
		} else {
			loss -= d
		}
	}
	avgG := gain / float64(period)
	avgL := loss / float64(period)
	out[period] = rsiFrom(avgG, avgL)
	for i := period + 1; i < len(closes); i++ {
		d := closes[i] - closes[i-1]
		g, l := 0.0, 0.0
		if d >= 0 {
			g = d
		} else {
			l = -d
		}
		avgG = (avgG*float64(period-1) + g) / float64(period)
		avgL = (avgL*float64(period-1) + l) / float64(period)
		out[i] = rsiFrom(avgG, avgL)
	}
	return out
}

func rsiFrom(avgG, avgL float64) float64 {
	if avgL == 0 {
		if avgG == 0 {
			return 50
		}
		return 100
	}
	rs := avgG / avgL
	return 100 - (100 / (1 + rs))
}

func trAt(high, low, prevClose, high0, low0 float64, first bool) float64 {
	if first {
		return high0 - low0
	}
	return math.Max(high-low, math.Max(math.Abs(high-prevClose), math.Abs(low-prevClose)))
}

func atrSeries(high, low, close []float64, period int) []float64 {
	n := len(close)
	out := make([]float64, n)
	if period <= 0 || n <= period {
		return out
	}
	tr := make([]float64, n)
	tr[0] = high[0] - low[0]
	for i := 1; i < n; i++ {
		tr[i] = trAt(high[i], low[i], close[i-1], high[0], low[0], false)
	}
	sum := 0.0
	for i := 1; i <= period; i++ {
		sum += tr[i]
	}
	out[period] = sum / float64(period)
	for i := period + 1; i < n; i++ {
		out[i] = (out[i-1]*float64(period-1) + tr[i]) / float64(period)
	}
	return out
}

func adxSeries(high, low, close []float64, period int) []float64 {
	n := len(close)
	out := make([]float64, n)
	if period <= 0 || n <= period*2 {
		return out
	}
	tr := make([]float64, n)
	plusDM := make([]float64, n)
	minusDM := make([]float64, n)
	for i := 1; i < n; i++ {
		up := high[i] - high[i-1]
		down := low[i-1] - low[i]
		if up > down && up > 0 {
			plusDM[i] = up
		}
		if down > up && down > 0 {
			minusDM[i] = down
		}
		tr[i] = math.Max(high[i]-low[i], math.Max(math.Abs(high[i]-close[i-1]), math.Abs(low[i]-close[i-1])))
	}
	var str, sp, sm float64
	for i := 1; i <= period; i++ {
		str += tr[i]
		sp += plusDM[i]
		sm += minusDM[i]
	}
	dx := make([]float64, n)
	dx[period] = dxValue(sp, sm, str)
	for i := period + 1; i < n; i++ {
		str = str - str/float64(period) + tr[i]
		sp = sp - sp/float64(period) + plusDM[i]
		sm = sm - sm/float64(period) + minusDM[i]
		dx[i] = dxValue(sp, sm, str)
	}
	end := period*2 - 1
	if end >= n {
		return out
	}
	sum := 0.0
	for i := period; i <= end; i++ {
		sum += dx[i]
	}
	out[end] = sum / float64(period)
	for i := end + 1; i < n; i++ {
		out[i] = (out[i-1]*float64(period-1) + dx[i]) / float64(period)
	}
	return out
}

func dxValue(plusDM, minusDM, tr float64) float64 {
	if tr <= 0 {
		return 0
	}
	pdi := 100 * plusDM / tr
	mdi := 100 * minusDM / tr
	den := pdi + mdi
	if den == 0 {
		return 0
	}
	return 100 * math.Abs(pdi-mdi) / den
}
