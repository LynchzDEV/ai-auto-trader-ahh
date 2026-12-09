// Types and derivations for /api/grokdesk/desks (the pusher payload; see cf-worker/pusher.py desk_snapshot).
import { useEffect, useState, useSyncExternalStore } from 'react'

export type Pt = { t: number; equity: number }
export type Trade = { symbol: string; side: string; qty?: number; entry?: number; exit?: number; open_time?: number; close_time: number; net_pnl: number; fees?: number; reason?: string }
export type Position = { symbol: string; side: string; qty?: number; entry?: number; mark?: number | null; leverage?: number; notional?: number; stop?: number; take?: number; unrealized_pnl?: number | null; roe_pct?: number | null; pnl_price_pct?: number | null; mark_source?: string; open_time?: number; held_mins?: number; reason?: string }
export type Version = { n?: number; name?: string; config_name?: string; started_ms?: number; ended_ms?: number | null; start_equity?: number; end_equity?: number; equity?: number; net_pnl?: number; net_pnl_pct?: number; trades?: number; win_rate_pct?: number | null; max_drawdown_pct?: number; note?: string; trade_list?: Trade[] }
export type Account = { equity?: number; ledger_equity?: number; initial_equity?: number; realized_pnl?: number; unrealized_pnl?: number; day_pnl?: number; fees_paid?: number; drawdown_pct?: number; peak_equity?: number; open_positions?: number; closed_trades?: number; win_rate_pct?: number; killed?: boolean; target_equity?: number }
export type CoinScan = { at?: string; symbol: string; leg?: string; result?: string }
export type Status = { killed?: boolean; halted?: boolean; desk_stale?: boolean; last_cycle?: string; last_cycle_age_sec?: number; cycle_minutes?: number; live_mode?: string; binance_env?: string; stopped?: string; last_scans?: CoinScan[]; last_scan_at?: string }
export type Desk = {
  id: string; label?: string; color?: string; error?: string; generated_at?: string; strategy?: string; legs?: string[]
  kind?: string; live_mode?: string; binance_env?: string
  last_changed?: string | null
  account?: Account; status?: Status; last_scans?: CoinScan[]; positions?: Position[]; trades?: Trade[]; closed_trades_version?: number
  equity_curve?: Pt[]; realized_curve?: Pt[]; version?: Version; versions?: Version[]
}
export type Snapshot = { pushed_at?: string; desks: Desk[] }

export const isn = (x: unknown): x is number => typeof x === 'number' && Number.isFinite(x)
const PALETTE = ['#60a5fa', '#34d399', '#f472b6', '#fbbf24', '#a78bfa', '#22d3ee', '#fb923c', '#a3e635']
export const colorOf = (d: Desk, i = 0) => d.color || PALETTE[i % PALETTE.length]
/** Full desk label as sent by the pusher (e.g. "High Risk + Frequent (wide)"), so look-alike desks stay distinguishable. */
export const deskName = (d: Desk) => String(d.label || d.id).trim()
export const shortName = deskName
export const longName = deskName

/** Plain-words close reason for a closed trade (display only; the stored reason code is unchanged). */
export function closeReasonText(t: Trade): string {
  const r = String(t.reason || '').trim()
  const code = r.toLowerCase()
  if (!code) return ''
  if (code === 'exchange_exit') return exchangeExitText(t)
  const map: Record<string, string> = {
    take_profit: 'target hit', tp: 'target hit',
    stop_loss: 'stop hit', sl: 'stop hit', stop_gap: 'stop hit (price gapped)',
    trailing_stop: 'trailing stop hit', trail_stop: 'trailing stop hit',
    max_hold: 'time limit', rule_max_hold: 'time limit', time_exit: 'time limit', hold_limit: 'time limit',
    redeploy_close: 'closed on redeploy',
    non_binance_markout: 'closed, coin not on Binance',
    kill_file: 'desk stopped', kill: 'desk stopped', kill_switch: 'desk stopped',
    daily_halt: 'daily loss limit', liquidation: 'liquidated', liquidated: 'liquidated',
    manual: 'closed by hand', manual_close: 'closed by hand',
  }
  return map[code] || r.replace(/_/g, ' ')
}

type TradeLevels = Trade & { stop?: number | null; take?: number | null; sl?: number | null; tp?: number | null; stop_price?: number | null; take_price?: number | null }

/** Binance filled the resting stop/target itself: say which one, if the trade carries those levels; else a neutral phrase. */
function exchangeExitText(t: Trade): string {
  const x = t as TradeLevels
  const stop = [x.stop, x.sl, x.stop_price].find(pos)
  const take = [x.take, x.tp, x.take_price].find(pos)
  if (pos(t.exit) && pos(stop) && pos(take)) return Math.abs(t.exit - stop) <= Math.abs(t.exit - take) ? 'stop hit' : 'target hit'
  // No stop/target known: the exchange only closes a position through its stop or its target, so use the realized result.
  if (isn(t.net_pnl) && t.net_pnl !== 0) return t.net_pnl < 0 ? 'stop hit' : 'target hit'
  return 'closed on exchange'
}

const pos = (v: unknown): v is number => isn(v) && v > 0

/** Plain-words scan result for the ticker. */
export function scanResultText(result?: string): string {
  const r = String(result || '').trim()
  const low = r.toLowerCase()
  if (!low || low === 'no signal') return 'checked, no setup yet'
  if (low === 'signal') return 'setup found'
  if (low.startsWith('skipped')) return /context canceled|timeout|deadline/i.test(r) ? 'skipped, price data timed out' : 'skipped'
  if (low.startsWith('rejected')) return 'setup rejected'
  return r
}
/** Real-money / testnet runner. Kept out of the paper standings and the pooled paper total. */
export const isLive = (d: Desk) => d.kind === 'live' || d.id === 'live-c' || /^REAL:/.test(d.label || '')
export const paperDesks = (desks: Desk[]) => desks.filter((d) => !isLive(d))
export const liveDesks = (desks: Desk[]) => desks.filter(isLive)
export const liveModeOf = (d: Desk) => d.live_mode || d.status?.live_mode || ''
export const startOf = (d: Desk) => {
  const a = d.account || {}, s = d.version?.start_equity
  return isn(a.initial_equity) && a.initial_equity > 0 ? a.initial_equity : isn(s) && s > 0 ? s : 1000
}
export const pctOf = (d: Desk) => (isn(d.account?.equity) ? 100 * (d.account!.equity! / startOf(d) - 1) : null)
export const maxDD = (d: Desk) => {
  const x = [d.version?.max_drawdown_pct, d.account?.drawdown_pct].filter(isn)
  return x.length ? Math.max(...x) : null
}
export const winRate = (d: Desk) => {
  const T = d.trades || []
  if (!T.length) return null
  return (100 * T.filter((t) => t.net_pnl > 0).length) / T.length
}

/** Equity points for the full run, plus the live point. Not rebased onto the current version's start equity. */
export function curveOf(d: Desk, pushedAt?: string): Pt[] {
  const a = d.account || {}
  const gen = Date.parse(d.generated_at || pushedAt || '') || Date.now()
  let C = (d.equity_curve || []).filter((p) => isn(p.equity) && isn(p.t))
  if (isn(a.equity) && (!C.length || C[C.length - 1].t < gen)) C = [...C, { t: gen, equity: a.equity }]
  return C
}
/** Baseline for "% since start": the desk's original 1,000 USDT, never the current version's start equity. */
export const baseOf = (d: Desk) => startOf(d)

/** Chart basis. 'realized' = start equity + closed-trade PnL only; 'mtm' = account equity incl. unrealized PnL on open positions (mark-to-market). */
export type Mode = 'realized' | 'mtm'
export const MODES: { v: Mode; label: string }[] = [{ v: 'realized', label: 'Realized' }, { v: 'mtm', label: 'Realized + Unrealized' }]
const MODE_KEY = 'grokdesk.equityMode'
const readMode = (): Mode => { try { return localStorage.getItem(MODE_KEY) === 'mtm' ? 'mtm' : 'realized' } catch { return 'realized' } }
let curMode: Mode = readMode()
const modeSubs = new Set<() => void>()
export function setEquityMode(m: Mode) {
  curMode = m
  try { localStorage.setItem(MODE_KEY, m) } catch { /* private mode: keep it in memory */ }
  modeSubs.forEach((f) => f())
}
const subMode = (f: () => void) => {
  modeSubs.add(f)
  const onStorage = (e: StorageEvent) => { if (e.key === MODE_KEY) { curMode = readMode(); f() } }
  window.addEventListener('storage', onStorage)
  return () => { modeSubs.delete(f); window.removeEventListener('storage', onStorage) }
}
/** Chart basis shared by every chart; default Realized, remembered in localStorage. */
export const useEquityMode = () => [useSyncExternalStore(subMode, () => curMode, () => 'realized' as Mode), setEquityMode] as const

/** Realized-only equity points vs the 1,000 start: the pushed realized_curve, or (older snapshots) initial + closed-trade PnL. Ends at the snapshot time at the last realized value. Never rebased to the current version. */
export function realizedOf(d: Desk, pushedAt?: string): Pt[] {
  const b = startOf(d)
  const gen = Date.parse(d.generated_at || pushedAt || '') || Date.now()
  let R = (d.realized_curve || []).filter((p) => isn(p.equity) && isn(p.t))
  if (!R.length) {
    let run = b
    R = [{ t: (d.trades || []).reduce((m, t) => Math.min(m, isn(t.open_time) ? t.open_time : isn(t.close_time) ? t.close_time : m), Infinity), equity: b }]
    if (!Number.isFinite(R[0].t)) R = []
    R = R.concat([...(d.trades || [])].filter((t) => isn(t.close_time)).sort((x, y) => x.close_time - y.close_time).map((t) => ({ t: t.close_time, equity: (run += isn(t.net_pnl) ? t.net_pnl : 0) })))
  }
  const last = R.length ? R[R.length - 1].equity : (isn(d.account?.realized_pnl) ? b + d.account!.realized_pnl! : null)
  if (R.length && R[R.length - 1].t < gen) R = [...R, { t: gen, equity: R[R.length - 1].equity }]
  else if (!R.length && isn(last)) R = [{ t: gen, equity: last }]
  return R
}
export const curveFor = (d: Desk, pushedAt: string | undefined, mode: Mode): Pt[] => (mode === 'realized' ? realizedOf(d, pushedAt) : curveOf(d, pushedAt))
/** Current equity on the chosen basis, always vs the original start (not the current version). */
export function equityNow(d: Desk, mode: Mode): number | null {
  const a = d.account || {}, b = startOf(d)
  if (mode === 'mtm') return isn(a.equity) ? a.equity : null
  if (isn(a.realized_pnl)) return b + a.realized_pnl
  if (isn(a.equity) && isn(a.unrealized_pnl)) return a.equity - a.unrealized_pnl
  const R = realizedOf(d)
  return R.length ? R[R.length - 1].equity : null
}
export const pctNow = (d: Desk, mode: Mode) => { const e = equityNow(d, mode); return e == null ? null : 100 * (e / startOf(d) - 1) }

/** First moment this desk left its start equity, opened a position, or closed a trade. Null if it is still waiting. */
export function firstActivity(d: Desk, pushedAt?: string): number | null {
  const b = baseOf(d), C = curveOf(d, pushedAt), eps = Math.max(b * 0.0002, 0.05)
  const hit = C.find((p) => Math.abs(p.equity - b) > eps)
  let trade = Infinity
  for (const t of d.trades || []) {
    const x = isn(t.open_time) ? t.open_time : t.close_time
    if (isn(x) && x < trade) trade = x
  }
  for (const p of d.positions || []) if (isn(p.open_time) && p.open_time < trade) trade = p.open_time
  const ts = [hit?.t, Number.isFinite(trade) ? trade : null].filter(isn)
  return ts.length ? Math.min(...ts) : null
}
export const isWaiting = (d: Desk, pushedAt?: string) => firstActivity(d, pushedAt) == null

/** Equity points starting at the last 0% sample before the first move, so the line leaves the baseline instead of sitting on it. */
export function activeCurve(d: Desk, pushedAt?: string, mode: Mode = 'mtm'): Pt[] {
  const b = baseOf(d), C = curveFor(d, pushedAt, mode), eps = Math.max(b * 0.0002, 0.05)
  const i = C.findIndex((p) => Math.abs(p.equity - b) > eps)
  if (i < 0) return []
  return i > 0 ? C.slice(i - 1) : [{ t: C[i].t, equity: b }, ...C.slice(i)]
}

export type Fresh = { live: boolean; text: string; ageMs: number; flag: '' | 'killed' | 'halted' }
export function freshOf(d: Desk, snap: Snapshot, now = Date.now()): Fresh {
  if (d.error || !d.account) return { live: false, text: 'no data', ageMs: 0, flag: '' }
  const push = Date.parse(snap.pushed_at || '') || 0, gen = Date.parse(d.generated_at || '') || push, st = d.status || {}
  const age = now - Math.max(push, gen), cm = isn(st.cycle_minutes) ? st.cycle_minutes : 15
  const cyc = isn(st.last_cycle_age_sec) ? st.last_cycle_age_sec * 1000 + (now - gen) : 0
  const killed = !!(st.killed || d.account.killed), halted = !!st.halted
  const why = killed ? 'killed' : halted ? 'halted' : st.desk_stale ? 'desk stale' : age > 15 * 60e3 ? 'no recent push' : cyc > Math.max(3 * cm, 15) * 60e3 ? 'no recent cycle' : ''
  return { live: !why, text: why || 'live', ageMs: age, flag: killed ? 'killed' : halted ? 'halted' : '' }
}

export const nf = (x: unknown, d = 2) => (isn(x) ? x.toLocaleString('en-US', { minimumFractionDigits: d, maximumFractionDigits: d }) : '–')
export const sgn = (x: unknown, d = 2, suf = '') => (isn(x) ? (Number(x.toFixed(d)) > 0 ? '+' : '') + nf(x, d) + suf : '–')
export const tone = (x: unknown) => (isn(x) ? (Number(x.toFixed(2)) > 0 ? 'text-up' : Number(x.toFixed(2)) < 0 ? 'text-down' : 'text-zinc-400') : 'text-zinc-500')
export const px = (x: unknown) => {
  if (!isn(x)) return '–'
  const a = Math.abs(x)
  if (a >= 1000) return nf(x, 2)
  if (a >= 1) return nf(x, 4)
  if (a === 0) return '0'
  return Number(x.toPrecision(4)).toLocaleString('en-US', { maximumFractionDigits: 10 })
}
export const ago = (ms: number) => {
  const s = Math.max(0, Math.round(ms / 1000))
  if (s < 90) return s + 's'
  const m = Math.round(s / 60)
  if (m < 90) return m + 'm'
  const h = Math.round(m / 60)
  return h < 48 ? h + 'h' : Math.round(h / 24) + 'd'
}
export const dur = (mins: unknown) => (!isn(mins) ? '–' : mins < 90 ? Math.round(mins) + 'm' : mins < 2880 ? (mins / 60).toFixed(1) + 'h' : (mins / 1440).toFixed(1) + 'd')
export const when = (ms: unknown) => (isn(ms) && ms ? new Date(ms).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false }) : '–')

/** lightweight-charts draws in UTC; shift to the viewer's local clock. Seconds, as the library wants. */
export const toChartTime = (ms: number) => Math.floor((ms - new Date(ms).getTimezoneOffset() * 60000) / 1000)
export const fromChartTime = (s: number) => {
  const guess = s * 1000
  return guess + new Date(guess).getTimezoneOffset() * 60000
}
/** Strictly increasing unique times (keeps the last value per second). */
export function uniq<T extends { time: number }>(rows: T[]): T[] {
  const out: T[] = []
  for (const r of rows.sort((a, b) => a.time - b.time)) {
    if (out.length && out[out.length - 1].time === r.time) out[out.length - 1] = r
    else out.push(r)
  }
  return out
}


/** Last coins the desk evaluated, newest last. */
export function lastScansOf(d: Desk): CoinScan[] {
  const s = d.last_scans || d.status?.last_scans || []
  return Array.isArray(s) ? s.filter((x) => x && x.symbol) : []
}
export type ScanFresh = { ageMs: number; at: number; tone: 'fresh' | 'stale' | 'old'; text: string }
export function scanFreshOf(d: Desk, now = Date.now()): ScanFresh | null {
  const scans = lastScansOf(d)
  const raw = d.status?.last_scan_at || scans[scans.length - 1]?.at
  const at = Date.parse(raw || '')
  if (!Number.isFinite(at) || at <= 0) return null
  const ageMs = Math.max(0, now - at)
  const tone = ageMs > 6 * 60e3 ? 'old' : ageMs > 2 * 60e3 ? 'stale' : 'fresh'
  return { ageMs, at, tone, text: 'last scan ' + ago(ageMs) + ' ago' }
}
export const scanTime = (iso?: string) => {
  const t = Date.parse(iso || '')
  if (!Number.isFinite(t)) return ''
  return new Date(t).toLocaleTimeString('en-GB', { timeZone: 'Asia/Bangkok', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
}

const POLL = 20000
export function useSnapshot() {
  const [snap, setSnap] = useState<Snapshot | null>(null)
  const [err, setErr] = useState('')
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    let dead = false
    const load = () => {
      if (document.hidden) return
      fetch('/api/grokdesk/desks', { cache: 'no-store' })
        .then((r) => (r.ok ? r.json() : Promise.reject(new Error('HTTP ' + r.status))))
        .then((s: Snapshot) => { if (!dead) { setSnap(s); setErr('') } })
        .catch((e: Error) => { if (!dead) setErr(e.message) })
    }
    load()
    const a = setInterval(load, POLL), b = setInterval(() => setNow(Date.now()), 5000)
    const v = () => { if (!document.hidden) load() }
    document.addEventListener('visibilitychange', v)
    return () => { dead = true; clearInterval(a); clearInterval(b); document.removeEventListener('visibilitychange', v) }
  }, [])
  return { snap, err, now }
}
