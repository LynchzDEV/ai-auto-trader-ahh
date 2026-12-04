import { useMemo, useState } from 'react'
import { motion } from 'motion/react'
import { ChevronRight } from 'lucide-react'
import { CompareChart, RANGES, valueAt, type Range } from '@/components/charts'
import { Sparkline } from '@/components/charts'
import { BorderBeam } from '@/components/ui/border-beam'
import { Badge, Card, Dot, Progress, Segmented, SectionTitle } from '@/components/ui/primitives'
import { baseOf, colorOf, curveOf, freshOf, maxDD, nf, pctOf, sgn, shortName, tone, type Desk, type Snapshot } from '@/lib/data'
import { onLink } from '@/lib/router'
import { cn } from '@/lib/utils'

export function useRanked(snap: Snapshot) {
  return useMemo(() => {
    const ok = snap.desks.filter((d) => !d.error && d.account)
    return [...ok].sort((a, b) => (pctOf(b) ?? -1e9) - (pctOf(a) ?? -1e9))
  }, [snap])
}

export function RaceChart({ snap, compact }: { snap: Snapshot; compact?: boolean }) {
  const [range, setRange] = useState<Range>('all')
  const [goal, setGoal] = useState(false)
  const [hidden, setHidden] = useState<Set<string>>(new Set())
  const [scrubT, setScrubT] = useState<number | null>(null)
  const desks = snap.desks
  const vals = useMemo(() => desks.map((d) => {
    if (d.error || !d.account) return null
    if (scrubT == null) return pctOf(d)
    const p = valueAt(curveOf(d, snap.pushed_at), scrubT)
    return p ? 100 * (p.equity / baseOf(d) - 1) : null
  }), [desks, scrubT, snap])
  return (
    <Card className="overflow-hidden">
      <div className="flex items-start justify-between gap-3 px-4 pt-4">
        <div>
          <div className="text-[13px] text-zinc-500">Race to +100%</div>
          <div className="text-[15px] font-medium text-zinc-200">{scrubT == null ? 'Return since start' : new Date(scrubT).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</div>
        </div>
        <button onClick={() => setGoal(!goal)} className={cn('min-h-9 shrink-0 whitespace-nowrap rounded-lg px-3 text-[12px] font-medium ring-1 transition-colors', goal ? 'bg-amber-400/10 text-amber-300 ring-amber-400/30' : 'text-zinc-400 ring-white/10')}>
          {goal ? 'Fit' : 'Show goal'}
        </button>
      </div>
      <div className="mt-2"><CompareChart snap={snap} desks={desks} range={range} goal={goal} hidden={hidden} onScrub={setScrubT} height={compact ? 230 : 280} /></div>
      <div className="flex flex-wrap gap-2 px-3 pb-3 pt-1">
        {desks.map((d, i) => {
          const off = hidden.has(d.id), v = vals[i]
          return (
            <button key={d.id} onClick={() => { const n = new Set(hidden); if (off) n.delete(d.id); else n.add(d.id); setHidden(n) }}
              className={cn('flex min-h-9 items-center gap-1.5 rounded-full px-3 text-[12px] ring-1 ring-white/10 transition-opacity', off && 'opacity-40')}>
              <span className="size-2 rounded-full" style={{ background: colorOf(d, i) }} />
              <span className="text-zinc-300">{shortName(d)}</span>
              <span className={cn('num font-medium', tone(v))}>{sgn(v, 1, '%')}</span>
            </button>
          )
        })}
      </div>
      <div className="border-t border-white/5 px-3 py-2"><Segmented id="race-range" value={range} options={RANGES} onChange={setRange} className="w-full justify-between" /></div>
    </Card>
  )
}

export function DeskCard({ d, snap, now, leader, i }: { d: Desk; snap: Snapshot; now: number; leader: boolean; i: number }) {
  const p = pctOf(d), f = freshOf(d, snap, now), a = d.account || {}
  return (
    <motion.a href={'/grokdesk/' + encodeURIComponent(d.id)} onClick={onLink} whileTap={{ scale: 0.98 }}
      className="relative block w-[82%] max-w-[340px] shrink-0 overflow-hidden rounded-2xl border border-white/[0.06] bg-zinc-900/60 p-4">
      {leader && <BorderBeam size={90} duration={7} colorFrom="#34d399" colorTo="#8b9dff" borderWidth={1.5} />}
      <div className="flex items-center gap-2">
        <span className="size-2.5 rounded-full" style={{ background: colorOf(d, i) }} />
        <span className="truncate text-[15px] font-semibold">{shortName(d)}</span>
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
    </motion.a>
  )
}

export function DeskRow({ d, snap, now, rank, i, active }: { d: Desk; snap: Snapshot; now: number; rank: number; i: number; active?: boolean }) {
  const p = pctOf(d), f = freshOf(d, snap, now)
  return (
    <a href={'/grokdesk/' + encodeURIComponent(d.id)} onClick={onLink} aria-current={active ? 'page' : undefined}
      className={cn('flex min-h-16 items-center gap-3 rounded-xl px-3 py-2.5 transition-colors active:bg-white/5', active ? 'bg-white/[0.06]' : 'hover:bg-white/[0.03]')}>
      <span className="num w-4 text-center text-[13px] text-zinc-500">{rank}</span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="size-2 rounded-full" style={{ background: colorOf(d, i) }} />
          <span className="truncate text-[15px] font-medium">{shortName(d)}</span>
          <Dot live={f.live} className="ml-0.5" />
          {f.flag && <Badge tone="bad">{f.flag}</Badge>}
        </div>
        <div className="mt-1.5"><Progress pct={p} color={colorOf(d, i)} /></div>
      </div>
      <div className="text-right">
        <div className={cn('num text-[15px] font-semibold', tone(p))}>{sgn(p, 2, '%')}</div>
        <div className="num text-[12px] text-zinc-500">{nf(d.account?.equity, 2)}</div>
      </div>
      <ChevronRight className="size-4 text-zinc-600" />
    </a>
  )
}

export function Overview({ snap, now, dual, activeId }: { snap: Snapshot; now: number; dual?: boolean; activeId?: string }) {
  const ranked = useRanked(snap)
  const idx = (d: Desk) => snap.desks.indexOf(d)
  const bad = snap.desks.filter((d) => d.error || !d.account)
  return (
    <div className="space-y-1">
      <RaceChart snap={snap} compact={dual} />
      {!dual && (
        <>
          <SectionTitle>Desks</SectionTitle>
          <div className="snap-row no-scrollbar -mx-4 flex gap-3 overflow-x-auto px-4 pb-1">
            {ranked.map((d, k) => <DeskCard key={d.id} d={d} snap={snap} now={now} leader={k === 0 && (pctOf(d) || 0) > 0} i={idx(d)} />)}
          </div>
        </>
      )}
      <SectionTitle>Standings</SectionTitle>
      <Card className="p-1">
        {ranked.map((d, k) => <DeskRow key={d.id} d={d} snap={snap} now={now} rank={k + 1} i={idx(d)} active={activeId === d.id} />)}
        {bad.map((d) => (
          <a key={d.id} href={'/grokdesk/' + d.id} onClick={onLink} className="flex min-h-14 items-center gap-3 px-3 text-sm text-zinc-500">
            <Dot live={false} /> {shortName(d)} · no data ({d.error || 'empty'})
          </a>
        ))}
      </Card>
      <p className="px-1 pt-3 text-[12px] leading-relaxed text-zinc-600">Each desk is its own 1,000 USDT paper pool racing to 2,000. Paper trading only, read-only. Charts by <a href="https://www.tradingview.com/" target="_blank" rel="noreferrer" className="underline underline-offset-4">TradingView</a>.</p>
    </div>
  )
}
