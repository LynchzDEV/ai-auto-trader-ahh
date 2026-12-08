import { ChevronDown } from 'lucide-react'
import { Card, Dot } from '@/components/ui/primitives'
import { DeskName } from '@/components/DeskName'
import { colorOf, freshOf, isn, longName, nf, sgn, tone, when, type Snapshot, type Version } from '@/lib/data'
import { onLink } from '@/lib/router'
import { cn } from '@/lib/utils'

function Past({ v }: { v: Version }) {
  const T = [...(v.trade_list || [])].sort((a, b) => (b.close_time || 0) - (a.close_time || 0))
  const np = isn(v.net_pnl) ? v.net_pnl : isn(v.end_equity) && isn(v.start_equity) ? v.end_equity - v.start_equity : null
  return (
    <details className="group border-t border-white/5">
      <summary className="flex min-h-14 cursor-pointer list-none items-center gap-3 px-4 py-2 [&::-webkit-details-marker]:hidden">
        <span className="text-[14px] font-medium">v{v.n}</span>
        <span className="min-w-0 flex-1 truncate text-[13px] text-zinc-500">{v.name}</span>
        <span className="num text-[13px] text-zinc-300">{nf(v.end_equity, 2)}</span>
        <span className={cn('num w-16 text-right text-[13px]', tone(np))}>{sgn(np, 2)}</span>
        <ChevronDown className="size-4 text-zinc-600 transition-transform group-open:rotate-180" />
      </summary>
      <div className="px-4 pb-3 text-[12px] text-zinc-500">{when(v.started_ms)} to {when(v.ended_ms)} · {nf(v.trades, 0)} trades{isn(v.win_rate_pct) ? ' · win ' + nf(v.win_rate_pct, 0) + '%' : ''}{v.note ? ' · ' + v.note : ''}</div>
      {T.map((t, k) => (
        <div key={k} className="flex items-center justify-between gap-3 px-4 py-1.5 text-[12px]">
          <span className="truncate text-zinc-300">{t.symbol} <span className="text-zinc-500">{t.side} · {when(t.close_time)}</span></span>
          <span className={cn('num', tone(t.net_pnl))}>{sgn(t.net_pnl, 2)}</span>
        </div>
      ))}
    </details>
  )
}

export function Versions({ snap, now }: { snap: Snapshot; now: number }) {
  return (
    <div className="space-y-3">
      <p className="px-1 pt-1 text-[13px] text-zinc-500">Each reset to 1,000 USDT or redeploy starts a new numbered version. Past versions keep their trades.</p>
      {snap.desks.map((d, i) => {
        const V = d.version || {}, f = freshOf(d, snap, now)
        return (
          <Card key={d.id} id={d.id} className="scroll-mt-20 overflow-hidden">
            <a href={'/grokdesk/' + encodeURIComponent(d.id)} onClick={onLink} className="flex min-h-12 items-center gap-2 px-4 pt-3">
              <span className="size-2.5 rounded-full" style={{ background: colorOf(d, i) }} />
              <DeskName d={d} className="text-[15px] font-semibold" />
              <Dot live={f.live} className="ml-1" />
            </a>
            {d.error ? <div className="px-4 pb-4 text-sm text-zinc-500">No data ({d.error}).</div> : (
              <div className="px-4 pb-3">
                <div className="flex items-baseline justify-between gap-3">
                  <span className="text-[13px] text-zinc-400">v{V.n} current · {V.name}</span>
                  <span className={cn('num text-[15px] font-semibold', tone(V.net_pnl_pct))}>{sgn(V.net_pnl_pct, 2, '%')}</span>
                </div>
                <div className="mt-0.5 text-[12px] text-zinc-500">since {when(V.started_ms)} · {nf(V.trades, 0)} {V.trades === 1 ? 'trade' : 'trades'} · max DD {nf(V.max_drawdown_pct, 1)}%{V.note ? ' · ' + V.note : ''}</div>
              </div>
            )}
            {(d.versions || []).map((v) => <Past key={v.n} v={v} />)}
          </Card>
        )
      })}
    </div>
  )
}
