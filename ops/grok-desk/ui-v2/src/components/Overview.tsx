import { useEffect, useMemo, useRef, useState } from 'react'
import { motion, useReducedMotion } from 'motion/react'
import { ChevronRight } from 'lucide-react'
import { CompareChart, REAL_MONEY_COLOR, RANGES, valueAt, type Range } from '@/components/charts'
import { Sparkline } from '@/components/charts'
import { BorderBeam } from '@/components/ui/border-beam'
import { Badge, Card, Dot, Progress, Segmented, SectionTitle } from '@/components/ui/primitives'
import { DeskName } from '@/components/DeskName'
import { MODES, baseOf, colorOf, curveFor, curveOf, firstActivity, freshOf, isLive, isWaiting, liveDesks, liveModeOf, maxDD, nf, paperDesks, pctNow, pctOf, sgn, shortName, deskName, tone, useEquityMode, type Desk, type Snapshot } from '@/lib/data'
import { ScanTicker } from '@/components/ScanTicker'
import { onLink } from '@/lib/router'
import { cn } from '@/lib/utils'

export function useRanked(snap: Snapshot) {
  return useMemo(() => {
    const ok = paperDesks(snap.desks).filter((d) => !d.error && d.account)
    return [...ok].sort((a, b) => (pctOf(b) ?? -1e9) - (pctOf(a) ?? -1e9))
  }, [snap])
}

function usePulses(snap: Snapshot) {
  const prev = useRef<Record<string, string>>({})
  const [pulses, setPulses] = useState<Record<string, number>>({})
  useEffect(() => {
    const now = Date.now(), hit: Record<string, number> = {}
    for (const d of snap.desks) {
      const last = (d.trades || [])[d.trades?.length ? d.trades.length - 1 : 0]
      const sig = [d.account?.closed_trades ?? 0, last?.close_time ?? 0, d.account?.open_positions ?? 0, d.account?.equity ?? 0].join(':')
      if (prev.current[d.id] && prev.current[d.id] !== sig) hit[d.id] = now
      prev.current[d.id] = sig
    }
    if (Object.keys(hit).length) setPulses((p) => ({ ...p, ...hit }))
  }, [snap])
  return pulses
}

function ChartReveal({ children }: { children: React.ReactNode }) {
  const reduce = useReducedMotion()
  return (
    <motion.div
      initial={reduce ? false : { clipPath: 'inset(0 100% 0 0)', opacity: 0.35 }}
      animate={{ clipPath: 'inset(0 0% 0 0)', opacity: 1 }}
      transition={{ duration: 0.75, ease: [0.16, 1, 0.3, 1] }}
    >
      {children}
    </motion.div>
  )
}

export function RaceChart({ snap, compact }: { snap: Snapshot; compact?: boolean }) {
  const [range, setRange] = useState<Range>('all')
  const [goal, setGoal] = useState(false)
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [scrubT, setScrubT] = useState<number | null>(null)
  const [mode, setMode] = useEquityMode()
  const ranked = useRanked(snap)
  const live = liveDesks(snap.desks).filter((d) => !d.error && d.account)
  const legend = [...live, ...ranked]
  const chartDesks = [...live, ...paperDesks(snap.desks)]
  return (
    <Card className="@container overflow-hidden">
      <div className="flex items-start justify-between gap-3 px-4 pt-4">
        <div>
          <div className="text-[13px] text-zinc-500">Race to +100%</div>
          <div className="text-[15px] font-medium text-zinc-200">{scrubT == null ? 'Return since start' : new Date(scrubT).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</div>
        </div>
        <button onClick={() => setGoal(!goal)} className={cn('min-h-9 shrink-0 whitespace-nowrap rounded-lg px-3 text-[12px] font-medium ring-1 transition-colors', goal ? 'bg-amber-400/10 text-amber-300 ring-amber-400/30' : 'text-zinc-400 ring-white/10')}>
          {goal ? 'Fit' : 'Show goal'}
        </button>
      </div>
      <div className="px-3 pt-3"><Segmented id="race-mode" value={mode} options={MODES} onChange={setMode} className="w-full justify-between" /></div>
      <div className="mt-2">
        <ChartReveal>
          <CompareChart snap={snap} desks={chartDesks} range={range} mode={mode} goal={goal} hidden={hidden} onScrub={setScrubT} height={compact ? 230 : 280} />
        </ChartReveal>
      </div>
      <div className="grid grid-cols-2 gap-x-2 gap-y-0.5 px-2 pb-3 pt-2 @lg:grid-cols-3 @3xl:grid-cols-4">
        {legend.map((d) => {
          const i = snap.desks.indexOf(d), off = hidden.has(d.id), waiting = isWaiting(d, snap.pushed_at), isRm = isLive(d)
          const act = firstActivity(d, snap.pushed_at)
          let label = 'waiting', cls = 'text-zinc-500'
          if (!waiting) {
            const tooEarly = scrubT != null && act != null && scrubT < act
            if (tooEarly) { label = '—'; cls = 'text-zinc-500' }
            else {
              const v = scrubT == null ? pctNow(d, mode) : (() => { const p = valueAt(curveFor(d, snap.pushed_at, mode), scrubT); return p ? 100 * (p.equity / baseOf(d) - 1) : null })()
              label = sgn(v, 2, '%'); cls = tone(v)
            }
          }
          return (
            <button key={d.id} onClick={() => { const n = new Set(hidden); if (off) n.delete(d.id); else n.add(d.id); setHidden(n) }}
              className={cn('flex min-h-10 w-full items-center gap-2 rounded-lg px-2 text-[13px] transition-opacity active:bg-white/5', off && 'opacity-40', isRm && 'col-span-full')}>
              <span className={cn('shrink-0 rounded-full', isRm ? 'h-1 w-4' : 'size-2')} style={{ background: isRm ? REAL_MONEY_COLOR : colorOf(d, i) }} />
              {isRm
                ? <span className="min-w-0 flex-1 text-left font-semibold text-zinc-100">{deskName(d)}</span>
                : <DeskName d={d} className="min-w-0 flex-1 text-left text-zinc-300" />}
              <span className={cn('num shrink-0 font-medium tabular-nums', cls)}>{label}</span>
            </button>
          )
        })}
      </div>
      <div className="border-t border-white/5 px-3 py-2"><Segmented id="race-range" value={range} options={RANGES} onChange={setRange} className="w-full justify-between" /></div>
    </Card>
  )
}

export function DeskCard({ d, snap, now, leader, i, pulse, delay = 0 }: { d: Desk; snap: Snapshot; now: number; leader: boolean; i: number; pulse?: boolean; delay?: number }) {
  const p = pctOf(d), f = freshOf(d, snap, now), a = d.account || {}
  return (
    <motion.a href={'/grokdesk/' + encodeURIComponent(d.id)} onClick={onLink} whileTap={{ scale: 0.98 }}
      initial={{ opacity: 0, y: 16 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.4, delay, ease: [0.16, 1, 0.3, 1] }}
      className={cn('relative block w-[82%] max-w-[340px] shrink-0 overflow-hidden rounded-2xl border border-white/[0.06] bg-zinc-900/60 p-4', pulse && 'pulse-new')}>
      {leader && <BorderBeam size={90} duration={7} colorFrom="#34d399" colorTo="#8b9dff" borderWidth={1.5} />}
      <div className="flex items-center gap-2">
        <span className="size-2.5 rounded-full" style={{ background: colorOf(d, i) }} />
        <DeskName d={d} className="text-[15px] font-semibold" />
        {leader && <Badge className="bg-emerald-400/10 text-emerald-300">Leading</Badge>}
        {f.flag && <Badge tone="bad">{f.flag}</Badge>}
        <span className="ml-auto"><Dot live={f.live} /></span>
      </div>
      <div className="mt-3 flex items-baseline justify-between">
        <span className={cn('num text-3xl font-semibold tracking-tight', tone(p))}>{sgn(p, 2, '%')}</span>
        <span className="num text-[13px] text-zinc-400">{nf(a.equity, 2)}</span>
      </div>
      <Sparkline desk={d} snap={snap} className="mt-2 h-16 w-full" />
      <div className="mt-3"><Progress pct={p} color={colorOf(d, i)} /></div>
      <div className="mt-2 flex justify-between text-[12px] text-zinc-500">
        <span>{nf(Math.max(0, p || 0), 1)}% to goal</span>
        <span className="num">{a.open_positions ?? 0} open · {a.closed_trades ?? 0} trades · DD {nf(maxDD(d), 1)}%</span>
      </div>
      <ScanTicker d={d} now={now} className="mt-2" />
    </motion.a>
  )
}

export function DeskRow({ d, snap, now, rank, i, active, pulse, delay = 0 }: { d: Desk; snap: Snapshot; now: number; rank: number; i: number; active?: boolean; pulse?: boolean; delay?: number }) {
  const p = pctOf(d), f = freshOf(d, snap, now)
  return (
    <motion.a href={'/grokdesk/' + encodeURIComponent(d.id)} onClick={onLink} aria-current={active ? 'page' : undefined}
      initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.35, delay, ease: [0.16, 1, 0.3, 1] }}
      className={cn('flex min-h-16 items-start gap-3 rounded-xl px-3 py-2.5 transition-colors active:bg-white/5', active ? 'bg-white/[0.06]' : 'hover:bg-white/[0.03]', pulse && 'pulse-new')}>
      <span className="num w-4 text-center text-[13px] text-zinc-500">{rank}</span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="size-2 rounded-full" style={{ background: colorOf(d, i) }} />
          <DeskName d={d} className="text-[15px] font-medium" />
          <Dot live={f.live} className="ml-0.5" />
          {f.flag && <Badge tone="bad">{f.flag}</Badge>}
        </div>
        <div className="mt-1.5"><Progress pct={p} color={colorOf(d, i)} /></div>
        <ScanTicker d={d} now={now} className="mt-1.5" />
      </div>
      <div className="text-right">
        <div className={cn('num text-[15px] font-semibold', tone(p))}>{sgn(p, 2, '%')}</div>
        <div className="num text-[12px] text-zinc-500">{nf(d.account?.equity, 2)}</div>
      </div>
      <ChevronRight className="size-4 text-zinc-600" />
    </motion.a>
  )
}

export function Overview({ snap, now, dual, activeId }: { snap: Snapshot; now: number; dual?: boolean; activeId?: string }) {
  const ranked = useRanked(snap)
  const pulses = usePulses(snap)
  const reduce = useReducedMotion()
  const idx = (d: Desk) => snap.desks.indexOf(d)
  const bad = paperDesks(snap.desks).filter((d) => d.error || !d.account)
  const live = liveDesks(snap.desks)
  const freshly = (id: string) => (pulses[id] || 0) > Date.now() - 2500
  const stag = (k: number) => (reduce ? 0 : 0.04 * k)
  return (
    <div className="space-y-1">
      {live.length > 0 && (
        <div className="mb-3 rounded-xl border border-red-500/50 bg-red-500/5 p-2">
          <div className="flex items-center gap-2 px-1 pt-1">
            <span className="rounded bg-red-600 px-2 py-0.5 text-[11px] font-bold tracking-wide text-white">REAL MONEY</span>
            <span className="text-[13px] font-semibold text-red-300">Live Binance USDT-M futures</span>
          </div>
          <p className="px-1 pb-2 pt-1 text-[12px] text-zinc-400">Real money since Dec 7 2026, separate from the paper desks below and not in the paper totals. Read-only; no controls.</p>
          <Card className="p-1">
            {live.map((d, k) => <LiveRow key={d.id} d={d} snap={snap} now={now} i={idx(d)} active={activeId === d.id} pulse={freshly(d.id)} delay={stag(k)} />)}
          </Card>
        </div>
      )}
      <RaceChart snap={snap} compact={dual} />
      {!dual && (
        <>
          <SectionTitle>Desks</SectionTitle>
          <div className="snap-row no-scrollbar -mx-4 flex gap-3 overflow-x-auto px-4 pb-1">
            {ranked.map((d, k) => <DeskCard key={d.id} d={d} snap={snap} now={now} leader={k === 0 && (pctOf(d) || 0) > 0} i={idx(d)} pulse={freshly(d.id)} delay={stag(k)} />)}
          </div>
        </>
      )}
      <SectionTitle>Standings</SectionTitle>
      <p className="px-1 pb-2 text-[12px] text-zinc-500">Paper desks only. Equity incl. unrealized, vs each desk&apos;s start (150 USDT since the Dec 8 reset). The real-money desk is listed separately at the top and is not in this total.</p>
      <Card className="p-1">
        {ranked.map((d, k) => <DeskRow key={d.id} d={d} snap={snap} now={now} rank={k + 1} i={idx(d)} active={activeId === d.id} pulse={freshly(d.id)} delay={stag(k)} />)}
        {bad.map((d) => (
          <a key={d.id} href={'/grokdesk/' + d.id} onClick={onLink} className="flex min-h-14 items-center gap-3 px-3 text-sm text-zinc-500">
            <Dot live={false} /> {shortName(d)} · no data ({d.error || 'empty'})
          </a>
        ))}
      </Card>
      <p className="px-1 pt-3 text-[12px] leading-relaxed text-zinc-600">Each paper desk is its own 150 USDT paper pool racing to 300, filled and sized like the real-money desk. The real-money desk is separate. Read-only. Charts by <a href="https://www.tradingview.com/" target="_blank" rel="noreferrer" className="underline underline-offset-4">TradingView</a>.</p>
    </div>
  )
}

function LiveRow({ d, snap, now, i, active, pulse, delay = 0 }: { d: Desk; snap: Snapshot; now: number; i: number; active?: boolean; pulse?: boolean; delay?: number }) {
  const p = pctOf(d)
  const mode = liveModeOf(d)
  const f = freshOf(d, snap, now)
  return (
    <motion.a
      href={'/grokdesk/' + encodeURIComponent(d.id)}
      onClick={onLink}
      initial={delay ? { opacity: 0, y: 6 } : false}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.25, delay }}
      className={cn('flex min-h-14 items-start gap-3 rounded-lg px-3 py-2.5 text-sm transition-colors hover:bg-white/5', active && 'bg-white/5', pulse && 'ring-1 ring-amber-400/40')}
    >
      <Dot live={f.live} />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="min-w-0 break-words font-medium text-zinc-200">{deskName(d)}</span>
          {mode && <Badge tone={mode === 'LIVE' ? 'bad' : mode === 'TESTNET' ? 'warn' : 'neutral'}>{mode}</Badge>}
          {f.flag && <Badge tone="bad">{f.flag}</Badge>}
          {d.error && <Badge tone="bad">no data</Badge>}
        </div>
        <div className="text-[12px] text-zinc-500">{d.account?.open_positions ?? 0} open · {d.account?.closed_trades ?? 0} closed · fees {nf(d.account?.fees_paid, 2)}</div>
        <ScanTicker d={d} now={now} className="mt-1.5" />
        {d.last_changed && <div className="mt-1 text-[12px] text-zinc-400">{d.last_changed}</div>}
      </div>
      <div className="text-right">
        <div className={cn('num text-[15px] font-semibold', tone(p))}>{sgn(p, 2, '%')}</div>
        <div className="num text-[12px] text-zinc-500">{nf(d.account?.equity, 2)} / {nf(d.account?.initial_equity, 2)}</div>
      </div>
      <ChevronRight className="size-4 text-zinc-600" />
    </motion.a>
  )
}

