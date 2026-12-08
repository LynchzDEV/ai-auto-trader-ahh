import { lastScansOf, scanFreshOf, scanResultText, scanTime, type Desk } from '@/lib/data'
import { cn } from '@/lib/utils'

function resultClass(result?: string) {
  const r = String(result || '').toLowerCase()
  if (r === 'signal' || r.startsWith('signal ')) return 'text-emerald-300'
  if (r.startsWith('skipped') || r.startsWith('rejected')) return 'text-amber-300/90'
  return 'text-zinc-500'
}

function Chip({ symbol, at, result, leg }: { symbol: string; at?: string; result?: string; leg?: string }) {
  const time = scanTime(at)
  return (
    <span className="inline-flex shrink-0 items-baseline gap-1.5 pr-5 text-[11px] leading-none sm:text-[12px]">
      <span className="font-medium tracking-wide text-zinc-200">{symbol.replace(/USDT$/, '')}</span>
      {time && <span className="num text-zinc-500">{time}</span>}
      <span className={cn('truncate', resultClass(result))}>{scanResultText(result)}</span>
      {leg && <span className="hidden text-zinc-600 sm:inline">{leg}</span>}
    </span>
  )
}

export function ScanFresh({ d, now, className }: { d: Desk; now: number; className?: string }) {
  const f = scanFreshOf(d, now)
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-[11px] text-zinc-500 sm:text-[12px]', className)}>
      <span className={cn('size-1.5 shrink-0 rounded-full', f ? 'scan-dot-' + f.tone : 'bg-zinc-600')} />
      <span>{f ? f.text : 'no scans yet'}</span>
    </span>
  )
}

/** Most recent scan batch, signals first, then evaluated coins, so a warmup skip at the end of the list doesn't hide a healthy scan. */
export function lastFiveScans(scans: ReturnType<typeof lastScansOf>) {
  if (!scans.length) return []
  const latest = scans[scans.length - 1]?.at
  const src = latest ? scans.filter((s) => s.at === latest) : scans
  const batch = src.length ? src : scans
  const isSkip = (s: (typeof batch)[number]) => /^(skipped|rejected)/i.test(s.result || '')
  const isSig = (s: (typeof batch)[number]) => /^(signal)\b/i.test(s.result || '')
  return [...batch.filter(isSig), ...batch.filter((s) => !isSig(s) && !isSkip(s)), ...batch.filter(isSkip)].slice(0, 5)
}

export function ScanTicker({ d, now, className }: { d: Desk; now: number; className?: string }) {
  const all = lastScansOf(d)
  const items = lastFiveScans(all)
  if (!items.length) {
    return (
      <div className={cn('min-w-0', className)}>
        <ScanFresh d={d} now={now} />
        <div className="mt-1 text-[11px] text-zinc-600">Waiting for the next coin scan.</div>
      </div>
    )
  }
  const loop = items.length >= 2 ? [...items, ...items] : items
  return (
    <div className={cn('min-w-0', className)} aria-label="Last coins scanned">
      <ScanFresh d={d} now={now} />
      <div className="scan-marquee mt-1.5">
        <div className={cn('scan-marquee-track', items.length < 2 && 'animate-none')}>
          {loop.map((s, i) => (
            <Chip key={i + s.symbol + (s.at || '')} symbol={s.symbol} at={s.at} result={s.result} leg={s.leg} />
          ))}
        </div>
      </div>
    </div>
  )
}
