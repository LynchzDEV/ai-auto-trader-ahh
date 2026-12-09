// Time charts on TradingView lightweight-charts v5 (canvas). Touch: drag a finger to scrub (no long-press),
// vertical swipes still scroll the page.
import { useEffect, useMemo, useRef } from 'react'
import {
  AreaSeries, BaselineSeries, ColorType, CrosshairMode, HistogramSeries, LineSeries, LineStyle, TickMarkType, createChart, createSeriesMarkers,
  type IChartApi, type ISeriesApi, type SeriesType, type Time, type UTCTimestamp,
} from 'lightweight-charts'
import { activeCurve, baseOf, colorOf, curveFor, curveOf, fromChartTime, isLive, isn, shortName, toChartTime, uniq, type Desk, type Mode, type Pt, type Snapshot } from '@/lib/data'

export type Range = '24h' | '3d' | '1w' | 'all'
export const RANGES: { v: Range; label: string }[] = [{ v: '24h', label: '24H' }, { v: '3d', label: '3D' }, { v: '1w', label: '1W' }, { v: 'all', label: 'All' }]
const RMS: Record<Range, number> = { '24h': 864e5, '3d': 3 * 864e5, '1w': 7 * 864e5, all: Infinity }

/** Points inside the range, plus the last point before it so the line starts at the left edge. */
export function clip(C: Pt[], r: Range, now = Date.now()) {
  if (r === 'all' || !C.length) return C
  const from = now - RMS[r], i = C.findIndex((p) => p.t >= from)
  if (i < 0) return C.slice(-1)
  return i > 0 ? [{ t: from, equity: C[i - 1].equity }, ...C.slice(i)] : C
}

function base(el: HTMLElement, extra: Parameters<typeof createChart>[1] = {}): IChartApi {
  return createChart(el, {
    autoSize: true,
    layout: { attributionLogo: false, background: { type: ColorType.Solid, color: 'transparent' }, textColor: '#71717a', fontSize: 11, fontFamily: 'ui-sans-serif, system-ui, -apple-system, sans-serif', panes: { separatorColor: 'rgba(255,255,255,0.06)', enableResize: false } },
    grid: { vertLines: { visible: false }, horzLines: { color: 'rgba(255,255,255,0.04)' } },
    rightPriceScale: { borderVisible: false },
    timeScale: {
      borderVisible: false, timeVisible: true, secondsVisible: false, fixLeftEdge: true, fixRightEdge: true, lockVisibleTimeRangeOnResize: true,
      tickMarkFormatter: (t: Time, kind: TickMarkType) => {
        const d = new Date(fromChartTime(t as number))
        if (kind === TickMarkType.Year) return String(d.getFullYear())
        if (kind === TickMarkType.Month) return d.toLocaleString('en-GB', { month: 'short' })
        if (kind === TickMarkType.DayOfMonth) return d.toLocaleString('en-GB', { day: 'numeric', month: 'short' })
        return d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false })
      },
    },
    crosshair: { mode: CrosshairMode.Magnet, vertLine: { color: 'rgba(255,255,255,0.25)', labelBackgroundColor: '#27272a', style: LineStyle.Solid, width: 1 }, horzLine: { visible: false, labelVisible: false } },
    handleScroll: false,
    handleScale: false,
    ...extra,
  })
}

/** Mouse crosshair + finger scrub both report a time (ms, real clock) or null. */
function useScrub(el: React.RefObject<HTMLDivElement | null>, chart: React.RefObject<IChartApi | null>, cb: React.RefObject<(t: number | null) => void>, anchor: React.RefObject<ISeriesApi<SeriesType> | null>) {
  useEffect(() => {
    const c = chart.current, box = el.current
    if (!c || !box) return
    const onMove = (p: { time?: Time; point?: { x: number } }) => {
      if (p.time == null || !p.point) cb.current?.(null)
      else cb.current?.(fromChartTime(p.time as number))
    }
    c.subscribeCrosshairMove(onMove)
    let startX = 0, startY = 0, scrubbing = false
    const ts = (e: TouchEvent) => { startX = e.touches[0].clientX; startY = e.touches[0].clientY; scrubbing = false }
    const tm = (e: TouchEvent) => {
      const t0 = e.touches[0], r = box.getBoundingClientRect()
      if (!scrubbing && Math.abs(t0.clientX - startX) < 6 && Math.abs(t0.clientY - startY) < 6) return
      if (!scrubbing && Math.abs(t0.clientY - startY) > Math.abs(t0.clientX - startX)) return
      scrubbing = true
      const x = Math.max(0, Math.min(r.width - 1, t0.clientX - r.left))
      const time = c.timeScale().coordinateToTime(x)
      const s = anchor.current
      if (time == null || !s) return
      const price = s.coordinateToPrice(t0.clientY - r.top)
      if (price != null) c.setCrosshairPosition(price as number, time, s)
      cb.current?.(fromChartTime(time as number))
    }
    const te = () => { if (scrubbing) { c.clearCrosshairPosition(); cb.current?.(null) } scrubbing = false }
    box.addEventListener('touchstart', ts, { passive: true })
    box.addEventListener('touchmove', tm, { passive: true })
    box.addEventListener('touchend', te)
    box.addEventListener('touchcancel', te)
    return () => {
      c.unsubscribeCrosshairMove(onMove)
      box.removeEventListener('touchstart', ts); box.removeEventListener('touchmove', tm); box.removeEventListener('touchend', te); box.removeEventListener('touchcancel', te)
    }
  }, [el, chart, cb, anchor])
}

export const valueAt = (C: Pt[], t: number) => {
  if (!C.length) return null
  let lo = 0, hi = C.length - 1
  if (t <= C[0].t) return C[0]
  if (t >= C[hi].t) return C[hi]
  while (hi - lo > 1) { const m = (lo + hi) >> 1; if (C[m].t <= t) lo = m; else hi = m }
  return C[lo]
}

/** Real-money live-c line colour (red, like the REAL MONEY badge). */
export const REAL_MONEY_COLOR = '#ef4444'

/** Overview: every desk's % return on one chart. Flat/waiting desks are kept off the plot so they don't stack on 0%. */
export function CompareChart({ snap, desks, range, goal, hidden, mode, onScrub, height = 260 }: { snap: Snapshot; mode: Mode; desks: Desk[]; range: Range; goal: boolean; hidden: Set<string>; onScrub: (t: number | null) => void; height?: number }) {
  const el = useRef<HTMLDivElement>(null), chart = useRef<IChartApi | null>(null), anchor = useRef<ISeriesApi<SeriesType> | null>(null), cb = useRef(onScrub)
  cb.current = onScrub
  const lines = useMemo(() => desks.filter((d) => !d.error && d.account && !hidden.has(d.id)).map((d) => {
    const i = desks.indexOf(d), b = baseOf(d)
    const data = uniq(clip(activeCurve(d, snap.pushed_at, mode), range).map((p) => ({ time: toChartTime(p.t), value: 100 * (p.equity / b - 1) })))
    return { d, color: isLive(d) ? REAL_MONEY_COLOR : colorOf(d, i), live: isLive(d), data }
  }).filter((l) => l.data.length >= 2), [desks, snap, range, hidden, mode])
  useEffect(() => {
    if (!el.current) return
    // Extra bottom margin so the lowest price label is not clipped (the old forced -1%/-5% scale caused a cut-off "-2.5%").
    chart.current = base(el.current, { rightPriceScale: { borderVisible: false, scaleMargins: { top: 0.14, bottom: 0.16 } } })
    return () => { chart.current?.remove(); chart.current = null; anchor.current = null }
  }, [])
  useEffect(() => {
    const c = chart.current
    if (!c) return
    for (const s of [...(c.panes()[0]?.getSeries() || [])]) c.removeSeries(s)
    anchor.current = null
    const times = lines.flatMap((l) => l.data.map((p) => p.time))
    const t0 = times.length ? Math.min(...times) : toChartTime(Date.now() - 3600e3)
    const t1 = times.length ? Math.max(...times) : toChartTime(Date.now())
    const fmt = { type: 'custom' as const, formatter: (v: number) => (v > 0 ? '+' : v < 0 ? '' : '') + v.toFixed(1) + '%', minMove: 0.01 }
    const scale = (orig: () => { priceRange: { minValue: number; maxValue: number } } | null) => {
      const r = orig()
      const vals = lines.flatMap((l) => l.data.map((p) => p.value))
      let min = vals.length ? Math.min(0, ...vals) : 0
      let max = vals.length ? Math.max(0, ...vals) : 1
      if (r) { min = Math.min(min, r.priceRange.minValue); max = Math.max(max, r.priceRange.maxValue) }
      if (goal) max = Math.max(max, 100)
      if (max - min < 2) { max += 1; min -= 0.4 }
      const pad = Math.max((max - min) * 0.08, 0.4)
      // Pad down only a little, and never invent a large empty negative band.
      return { priceRange: { minValue: min < 0 ? min - pad : -pad * 0.4, maxValue: max + pad } }
    }
    // One subtle neutral 0% baseline across the visible window (not a stack of coloured flat lines).
    const zero = c.addSeries(LineSeries, {
      color: 'rgba(161,161,170,0.4)', lineWidth: 1, lineStyle: LineStyle.Solid, priceLineVisible: false, lastValueVisible: false,
      crosshairMarkerVisible: false, crosshairMarkerRadius: 0, priceFormat: fmt, autoscaleInfoProvider: scale,
    })
    zero.setData([{ time: t0 as UTCTimestamp, value: 0 }, { time: t1 as UTCTimestamp, value: 0 }])
    anchor.current = zero
    if (goal) zero.createPriceLine({ price: 100, color: '#fbbf24', lineStyle: LineStyle.Dashed, lineWidth: 1, axisLabelVisible: true, title: 'goal' })
    // Paper desks first, the real-money live-c line last so it is drawn on top.
    ;[...lines.filter((l) => !l.live), ...lines.filter((l) => l.live)].forEach((l) => {
      const s = c.addSeries(LineSeries, {
        color: l.color, lineWidth: l.live ? 3 : 2, priceLineVisible: false, lastValueVisible: false, crosshairMarkerRadius: 4,
        priceFormat: fmt, autoscaleInfoProvider: scale,
      })
      s.setData(l.data.map((p) => ({ time: p.time as UTCTimestamp, value: p.value })))
    })
    c.timeScale().fitContent()
  }, [lines, goal])
  useScrub(el, chart, cb, anchor)
  return <div ref={el} className="chart-touch w-full" style={{ height }} aria-label="Percent return of every desk since its start" />
}

/** Desk: equity as a baseline area (green above the start, red below), trade markers, drawdown pane, per-trade bars pane. */
export function EquityChart({ desk, snap, range, mode, onScrub, height = 340 }: { desk: Desk; snap: Snapshot; mode: Mode; range: Range; onScrub: (t: number | null) => void; height?: number }) {
  const el = useRef<HTMLDivElement>(null), chart = useRef<IChartApi | null>(null), anchor = useRef<ISeriesApi<SeriesType> | null>(null), cb = useRef(onScrub)
  cb.current = onScrub
  const b = baseOf(desk)
  const model = useMemo(() => {
    const all = curveFor(desk, snap.pushed_at, mode), C = clip(all, range)
    const from = C.length ? C[0].t : 0
    const eq = uniq(C.map((p) => ({ time: toChartTime(p.t), value: p.equity })))
    let peak = -Infinity
    const dd = uniq(all.map((p) => { peak = Math.max(peak, p.equity); return { t: p.t, time: toChartTime(p.t), value: 100 * (p.equity / peak - 1) } }).filter((p) => p.t >= from).map(({ time, value }) => ({ time, value })))
    const T = (desk.trades || []).filter((t) => isn(t.close_time) && t.close_time >= from)
    const bars = uniq(T.map((t) => ({ time: toChartTime(t.close_time), value: t.net_pnl, color: t.net_pnl >= 0 ? 'rgba(52,211,153,0.85)' : 'rgba(248,113,113,0.85)' })))
    const times = eq.map((p) => p.time)
    const near = (x: number) => { let best = times[0]; for (const y of times) if (Math.abs(y - x) < Math.abs(best - x)) best = y; return best }
    const marks = times.length ? T.map((t) => ({ time: near(toChartTime(t.close_time)) as UTCTimestamp, position: (t.net_pnl >= 0 ? 'belowBar' : 'aboveBar') as 'aboveBar' | 'belowBar', shape: (t.net_pnl >= 0 ? 'arrowUp' : 'arrowDown') as 'arrowUp' | 'arrowDown', size: 0.7, color: t.net_pnl >= 0 ? '#bbf7d0' : '#fca5a5' })).sort((a, b2) => a.time - b2.time) : []
    return { eq, dd, bars, marks }
  }, [desk, snap, range, mode])
  useEffect(() => {
    if (!el.current) return
    chart.current = base(el.current)
    return () => { chart.current?.remove(); chart.current = null; anchor.current = null }
  }, [])
  useEffect(() => {
    const c = chart.current
    if (!c) return
    for (const p of [...c.panes()].reverse()) for (const s of [...p.getSeries()]) c.removeSeries(s)
    const s = c.addSeries(BaselineSeries, {
      baseValue: { type: 'price', price: b }, lineWidth: 2,
      topLineColor: '#34d399', topFillColor1: 'rgba(52,211,153,0.28)', topFillColor2: 'rgba(52,211,153,0.02)',
      bottomLineColor: '#f87171', bottomFillColor1: 'rgba(248,113,113,0.02)', bottomFillColor2: 'rgba(248,113,113,0.28)',
      priceLineVisible: false, crosshairMarkerRadius: 4, priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
    })
    s.setData(model.eq.map((p) => ({ time: p.time as UTCTimestamp, value: p.value })))
    s.createPriceLine({ price: b, color: 'rgba(161,161,170,0.5)', lineStyle: LineStyle.Dashed, lineWidth: 1, axisLabelVisible: false, title: '' })
    createSeriesMarkers(s, model.marks)
    anchor.current = s
    const d = c.addSeries(AreaSeries, { lineColor: 'rgba(248,113,113,0.8)', topColor: 'rgba(248,113,113,0.05)', bottomColor: 'rgba(248,113,113,0.3)', lineWidth: 1, priceLineVisible: false, lastValueVisible: false, crosshairMarkerVisible: false, invertFilledArea: true, priceFormat: { type: 'custom', formatter: (v: number) => v.toFixed(1) + '%', minMove: 0.01 } } as never, 1)
    d.setData(model.dd.map((p) => ({ time: p.time as UTCTimestamp, value: p.value })))
    const h = c.addSeries(HistogramSeries, { priceLineVisible: false, lastValueVisible: false, priceFormat: { type: 'price', precision: 2, minMove: 0.01 } }, 2)
    h.setData(model.bars.map((p) => ({ time: p.time as UTCTimestamp, value: p.value, color: p.color })))
    const P = c.panes()
    const small = Math.max(48, Math.round(height * 0.17))
    P[1]?.setHeight(small); P[2]?.setHeight(small)
    c.timeScale().fitContent()
  }, [model, b, height])
  useScrub(el, chart, cb, anchor)
  return <div ref={el} className="chart-touch w-full" style={{ height }} aria-label={'Equity curve of ' + shortName(desk)} />
}

/** Tiny SVG area for desk cards (cheap enough to draw many). Green above the start, red below. */
export function Sparkline({ desk, snap, className }: { desk: Desk; snap: Snapshot; className?: string }) {
  const C = curveOf(desk, snap.pushed_at), b = baseOf(desk)
  if (C.length < 2) return <div className={className} />
  const W = 300, H = 64
  let lo = b, hi = b
  for (const p of C) { lo = Math.min(lo, p.equity); hi = Math.max(hi, p.equity) }
  const pad = Math.max((hi - lo) * 0.1, b * 0.002); lo -= pad; hi += pad
  const t0 = C[0].t, t1 = C[C.length - 1].t
  const X = (t: number) => ((t - t0) / Math.max(1, t1 - t0)) * W, Y = (v: number) => H - ((v - lo) / (hi - lo)) * H
  const line = C.map((p, i) => (i ? 'L' : 'M') + X(p.t).toFixed(1) + ' ' + Y(p.equity).toFixed(1)).join(' ')
  const up = C[C.length - 1].equity >= b, col = up ? '#34d399' : '#f87171', yb = Y(b).toFixed(1), gid = 'sp-' + desk.id
  return (
    <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className={className} aria-hidden>
      <defs><linearGradient id={gid} x1="0" x2="0" y1="0" y2="1"><stop offset="0" stopColor={col} stopOpacity="0.35" /><stop offset="1" stopColor={col} stopOpacity="0" /></linearGradient></defs>
      <path d={`${line} L ${W} ${H} L 0 ${H} Z`} fill={`url(#${gid})`} />
      <line x1="0" x2={W} y1={yb} y2={yb} stroke="rgba(161,161,170,0.35)" strokeDasharray="3 4" vectorEffect="non-scaling-stroke" />
      <path d={line} fill="none" stroke={col} strokeWidth="1.8" vectorEffect="non-scaling-stroke" strokeLinejoin="round" />
    </svg>
  )
}
