import { Suspense, lazy, useMemo, useState } from 'react'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { EquityChart, RANGES, valueAt, type Range } from '@/components/charts'
import { NumberTicker } from '@/components/ui/number-ticker'
import { Badge, Card, Dot, Progress, Segmented, SectionTitle } from '@/components/ui/primitives'
import { MODES, ago, baseOf, colorOf, curveFor, dur, equityNow, freshOf, isLive, isn, liveModeOf, longName, deskName, closeReasonText, maxDD, nf, pctNow, pctOf, px, sgn, startOf, tone, useEquityMode, when, type Desk, type Position, type Snapshot, type Trade } from '@/lib/data'
import { ScanFresh, ScanTicker } from '@/components/ScanTicker'
import { DeskName } from '@/components/DeskName'
import { onLink } from '@/lib/router'
import { cn } from '@/lib/utils'

const PnlHistogram = lazy(() => import('@/components/PnlHistogram'))

function Stat({ k, v, cls }: { k: string; v: React.ReactNode; cls?: string }) {
  return (
    <div data-stat={k} className="rounded-xl bg-white/[0.03] px-3.5 py-3">
      <div className="text-[12px] text-zinc-500">{k}</div>
      <div className={cn('num mt-0.5 text-[17px] font-medium', cls)}>{v}</div>
    </div>
  )
}

/** Price move % since entry (P/L over entry notional, before leverage). Falls back to deriving it from P/L and size. */
function pricePct(p: Position): number | null {
  if (isn(p.pnl_price_pct)) return p.pnl_price_pct
  const notional = isn(p.notional) && p.notional > 0 ? p.notional : isn(p.qty) && isn(p.entry) ? Math.abs(p.qty) * p.entry : null
  if (isn(p.unrealized_pnl) && notional) return (100 * p.unrealized_pnl) / notional
  if (isn(p.roe_pct) && isn(p.leverage) && p.leverage > 0) return p.roe_pct / p.leverage
  return null
}

function PositionCard({ p }: { p: Position }) {
  const held = isn(p.held_mins) ? p.held_mins : isn(p.open_time) ? (Date.now() - p.open_time) / 60000 : null
  const reason = String(p.reason || '')
  return (
    <div data-pos className="rounded-xl bg-white/[0.03] px-3.5 py-3">
      <div className="min-w-0 truncate text-[15px] font-semibold">{p.symbol} <span className={cn('ml-1 text-[12px] font-medium', p.side === 'long' ? 'text-emerald-300/80' : 'text-rose-300/80')}>{p.side}{isn(p.leverage) ? ' ' + p.leverage + 'x' : ''}</span></div>
      <div data-pnl className="mt-1.5 flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <span className="text-[12px] text-zinc-500">P/L</span>
        <span className={cn('num text-[15px] font-semibold', tone(p.unrealized_pnl))}>{isn(p.unrealized_pnl) ? sgn(p.unrealized_pnl, 2) + ' USDT' : '—'}</span>
        {isn(pricePct(p)) && <span className={cn('num text-[12px]', tone(pricePct(p)))}>{sgn(pricePct(p), 2, '%') + ' price'}</span>}
        {isn(p.leverage) && p.leverage > 1 && <span className={cn('num text-[12px]', tone(p.roe_pct))}>{isn(p.roe_pct) ? '· ROE ' + sgn(p.roe_pct, 1, '%') : ''}</span>}
      </div>
      <div className="num mt-1.5 grid grid-cols-2 gap-x-3 gap-y-0.5 text-[12px] text-zinc-400">
        <span>Entry {px(p.entry)}</span><span>Mark {isn(p.mark) ? px(p.mark) : '—'}</span>
        <span>Stop {px(p.stop)}</span><span>Target {px(p.take)}</span>
        <span>Size {nf(p.notional, 0)}</span><span>Held {dur(held)}</span>
      </div>
      {reason && <div className="mt-1.5 line-clamp-2 text-[12px] text-zinc-500">{reason}</div>}
    </div>
  )
}

function TradeRow({ t }: { t: Trade }) {
  // open_time 0 = unknown (live-c round trips before the poller attached it): hide the held time instead of showing ~20,000 days.
  const held = isn(t.close_time) && isn(t.open_time) && t.open_time > 0 && t.open_time <= t.close_time ? (t.close_time - t.open_time) / 60000 : null
  return (
    <div className="flex min-h-14 items-center gap-3 border-b border-white/5 px-3.5 py-2.5 last:border-0">
      <span className={cn('h-8 w-1 shrink-0 rounded-full', t.net_pnl >= 0 ? 'bg-up' : 'bg-down')} />
      <div className="min-w-0 flex-1">
        <div className="truncate text-[14px] font-medium">{t.symbol} <span className="text-[12px] text-zinc-500">{t.side}</span></div>
        <div className="truncate text-[12px] text-zinc-500">{[closeReasonText(t), held != null ? dur(held) : '', when(t.close_time)].filter(Boolean).join(' · ')}</div>
      </div>
      <div className={cn('num text-[14px] font-semibold', tone(t.net_pnl))}>{sgn(t.net_pnl, 2)}</div>
    </div>
  )
}

export function DeskSwitcher({ snap, id }: { snap: Snapshot; id: string }) {
  return (
    <div className="no-scrollbar -mx-4 flex gap-2 overflow-x-auto px-4 py-2">
      {snap.desks.map((d, i) => {
        const on = d.id === id, p = pctOf(d)
        return (
          <a key={d.id} href={'/grokdesk/' + encodeURIComponent(d.id)} onClick={onLink} aria-current={on ? 'page' : undefined}
            className={cn('relative flex min-h-10 shrink-0 items-center gap-2 rounded-full px-3.5 text-[13px] ring-1 transition-colors', on ? 'bg-white/10 text-zinc-50 ring-white/15' : 'text-zinc-400 ring-white/[0.06]')}>
            <span className="size-2 rounded-full" style={{ background: colorOf(d, i) }} />
            {deskName(d)}
            <span className={cn('num text-[12px]', tone(p))}>{sgn(p, 1, '%')}</span>
          </a>
        )
      })}
    </div>
  )
}

export function DeskDetail({ snap, id, now }: { snap: Snapshot; id: string; now: number }) {
  const d = snap.desks.find((x) => x.id === id)
  const [range, setRange] = useState<Range>('all')
  const [scrubT, setScrubT] = useState<number | null>(null)
  const [all, setAll] = useState(false)
  const [mode, setMode] = useEquityMode()
  const curve = useMemo(() => (d ? curveFor(d, snap.pushed_at, mode) : []), [d, snap, mode])
  if (!d) return <div className="py-16 text-center text-zinc-500">No desk called “{id}” in the latest snapshot. <a className="underline" href="/grokdesk/all" onClick={onLink}>Back to overview</a></div>
  const i = snap.desks.indexOf(d), f = freshOf(d, snap, now)
  if (d.error || !d.account) return <div className="py-16 text-center text-zinc-500"><Dot live={false} /> {longName(d)}: no data ({d.error || 'empty'})</div>
  const a = d.account, V = d.version || {}, st = d.status || {}, s0 = startOf(d), b = baseOf(d), p = pctOf(d)
  const sp = scrubT != null ? valueAt(curve, scrubT) : null
  const shownEq = sp ? sp.equity : (equityNow(d, mode) ?? a.equity!), shownPct = sp ? 100 * (sp.equity / b - 1) : pctNow(d, mode)
  const T = [...(d.trades || [])].sort((x, y) => (y.close_time || 0) - (x.close_time || 0))
  const P = [...(d.positions || [])].sort((x, y) => (y.open_time || 0) - (x.open_time || 0))
  const nTr = isn(d.closed_trades_version) ? d.closed_trades_version : T.length
  const wr = !nTr ? null : isn(V.win_rate_pct) ? V.win_rate_pct : T.length ? (100 * T.filter((t) => t.net_pnl > 0).length) / T.length : null
  const lc = Date.parse(st.last_cycle || '')
  return (
    <motion.div key={d.id} className="@container" initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.2 }}>
      <div className="flex items-center gap-2 px-1 pt-2">
        <span className="size-2.5 rounded-full" style={{ background: colorOf(d, i) }} />
        <h1 className="flex min-w-0 text-[17px] font-semibold"><DeskName d={d} badgeShown={isLive(d) && !!liveModeOf(d)} /></h1>
        {isLive(d) && liveModeOf(d) && <Badge tone={liveModeOf(d) === 'LIVE' ? 'bad' : liveModeOf(d) === 'TESTNET' ? 'warn' : 'neutral'}>{liveModeOf(d)}</Badge>}
        {f.flag && <Badge tone="bad">{f.flag}</Badge>}
        <span className="ml-auto flex shrink-0 flex-col items-end gap-0.5 whitespace-nowrap text-[12px] text-zinc-500 sm:flex-row sm:items-center sm:gap-2">
          <span className="inline-flex items-center gap-1.5"><Dot live={f.live} />{f.live ? ago(f.ageMs) : f.text}</span>
          <ScanFresh d={d} now={now} />
        </span>
      </div>
      <div className="px-1 text-[12px] text-zinc-500">{d.strategy}</div>
      <div className="px-1 pt-4">
        <div data-equity className="num text-[40px] font-semibold leading-none tracking-tight">
          {sp ? nf(shownEq, 2) : <NumberTicker value={shownEq} startValue={s0} decimalPlaces={2} className="tracking-tight text-zinc-50" />}
          <span className="ml-1.5 text-[15px] font-normal text-zinc-500">USDT</span>
        </div>
        <div className="mt-1.5 flex items-center gap-2 text-[14px]">
          <span className={cn('num font-medium', tone(shownPct))}>{sgn(shownEq - b, 2)} ({sgn(shownPct, 2, '%')})</span>
          <AnimatePresence mode="wait"><motion.span key={sp ? 's' : 'n'} initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} className="text-zinc-500">{sp ? when(sp.t) : 'vs ' + nf(b, 0) + ' start · ' + (mode === 'realized' ? 'realized only' : 'incl. unrealized')}</motion.span></AnimatePresence>
        </div>
      </div>
      <Card className="mt-4 overflow-hidden">
        <motion.div initial={{ clipPath: 'inset(0 100% 0 0)', opacity: 0.35 }} animate={{ clipPath: 'inset(0 0% 0 0)', opacity: 1 }} transition={{ duration: 0.7, ease: [0.16, 1, 0.3, 1] }}>
          <EquityChart desk={d} snap={snap} range={range} mode={mode} onScrub={setScrubT} height={360} />
        </motion.div>
        <div className="flex items-center justify-between gap-2 border-t border-white/5 px-3 py-2">
          <Segmented id="desk-mode" value={mode} options={MODES} onChange={setMode} className="w-full justify-between @lg:w-auto" />
        </div>
        <div className="flex items-center justify-between gap-2 border-t border-white/5 px-3 py-2">
          <div className="hidden gap-3 text-[11px] text-zinc-500 @lg:flex"><span>Equity + trades</span><span>Drawdown</span><span>PnL per trade</span></div>
          <Segmented id={'desk-range'} value={range} options={RANGES} onChange={setRange} className="w-full justify-between @lg:w-auto" />
        </div>
      </Card>
      <div className="mt-4 px-1">
        <div className="mb-1.5 flex justify-between text-[12px] text-zinc-500"><span>{nf(Math.max(0, p || 0), 1)}% of the way to +100%</span><span className="num">goal {nf(2 * s0, 0)}</span></div>
        <Progress pct={p} color={colorOf(d, i)} />
      </div>
      <div className="mt-4 grid grid-cols-2 gap-2 @xl:grid-cols-4">
        <Stat k="Realized" v={sgn(a.realized_pnl, 2)} cls={tone(a.realized_pnl)} />
        <Stat k="Unrealized" v={sgn(a.unrealized_pnl, 2)} cls={tone(a.unrealized_pnl)} />
        <Stat k="Today" v={sgn(a.day_pnl, 2)} cls={tone(a.day_pnl)} />
        <Stat k="Max drawdown" v={nf(maxDD(d), 1) + '%'} />
        <Stat k="Open" v={nf(a.open_positions, 0)} />
        <Stat k="Closed trades" v={nf(a.closed_trades, 0)} />
        <Stat k="Win rate" v={wr == null ? '–' : nf(wr, 0) + '%'} />
        <Stat k="Fees paid" v={nf(a.fees_paid, 2)} />
      </div>
      <Card className="mt-4 px-3.5 py-3">
        <div className="mb-1.5 text-[12px] font-medium text-zinc-400">Last coins scanned</div>
        <ScanTicker d={d} now={now} />
      </Card>
      <SectionTitle right={<span className="text-[12px] text-zinc-500">{P.length}</span>}>Open positions</SectionTitle>
      {P.length ? <div className="grid gap-2 @3xl:grid-cols-2">{P.map((x) => <PositionCard key={x.symbol + x.open_time} p={x} />)}</div> : <Card className="px-4 py-5 text-sm text-zinc-500">No open positions.</Card>}
      <SectionTitle right={<span className="text-[12px] text-zinc-500">{nTr}</span>}>Closed trades</SectionTitle>
      <Card>
        {T.length ? (all ? T : T.slice(0, 12)).map((t, k) => <TradeRow key={k + t.symbol + t.close_time} t={t} />) : <div className="px-4 py-5 text-sm text-zinc-500">No closed trades in this version yet.</div>}
        {T.length > 12 && <button onClick={() => setAll(!all)} className="min-h-12 w-full border-t border-white/5 text-[13px] text-zinc-400">{all ? 'Show fewer' : 'Show all ' + T.length}</button>}
      </Card>
      <SectionTitle>PnL per trade</SectionTitle>
      <Card><Suspense fallback={<div className="h-44" />}><PnlHistogram trades={T} /></Suspense></Card>
      <SectionTitle>Setup</SectionTitle>
      <Card className="divide-y divide-white/5 text-[14px]">
        {([
          ['Strategy', d.strategy || '–'],
          ['Legs', (d.legs || []).join('\n') || '–'],
          ['Version', V.n ? 'v' + V.n + ' since ' + when(V.started_ms) + (V.note ? '\n' + V.note : '') : '–'],
          ['Cycle', (isn(st.cycle_minutes) ? 'every ' + st.cycle_minutes + ' min' : '–') + (lc ? ' · last ' + ago(now - lc) + ' ago' : '')],
          // Go desks: ledger_equity is the ledger marked at the last cycle (what status.sh prints). pdesk desks (target_equity set) report cash there, so skip.
          ...(!isn(a.target_equity) && isn(a.ledger_equity) && isn(a.equity) && Math.abs(a.ledger_equity - a.equity) > 0.005 ? [['Ledger', nf(a.ledger_equity, 2) + ' at the last cycle (status.sh). Figures above use live marks.']] : []),
          ['Status', f.text + (f.live ? ', updated ' + ago(f.ageMs) + ' ago' : '')],
        ] as [string, string][]).map(([k, v]) => (
          <div key={k} data-kv={k} className="grid grid-cols-[88px_1fr] gap-3 px-4 py-3">
            <div className="text-zinc-500">{k}</div><div className="min-w-0 whitespace-pre-line break-words text-zinc-200">{v}</div>
          </div>
        ))}
      </Card>
      <div className="px-1 pt-4 text-[12px]"><a href={'/grokdesk/versions#' + d.id} onClick={onLink} className="text-zinc-400 underline underline-offset-4">Past versions</a><span className="float-right text-zinc-600">Charts by <a href="https://www.tradingview.com/" target="_blank" rel="noreferrer" className="underline underline-offset-4">TradingView</a></span></div>
    </motion.div>
  )
}
