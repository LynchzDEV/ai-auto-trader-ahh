// Main overview table (v2, Dec 9 2026; Palm: "optimize the main table" -> plain, real data, easy to read at a glance).
// Real-money live-c pinned on top, then "Paper copies of the real desk", then "Other paper desks". Same columns everywhere; sortable.
import { useMemo, useState, type ReactNode } from 'react'
import { closeReasonText, deskName, isLive, isn, nf, sgn, startOf, tone, type Desk, type Snapshot, type Trade } from '@/lib/data'
import { onLink } from '@/lib/router'
import { cn } from '@/lib/utils'

type Verdict = { so_far?: number | null; needed?: number | null; what?: string; verdict?: string; since?: string }
type DeskX = Desk & { today_pnl_ict?: number | null; last_changed?: string | null; started_ms?: number | null; verdict?: Verdict }

const COPIES = ['livec-twin', 'livec-aiveto', 'livec-router', 'trial-skip2023', 'trial-strict125', 'trial-skip-x125', 'trial-sqz1h']

const ict = (ms: number, withDate = true) => {
  const d = new Date(ms + 7 * 3600e3)
  const s = d.toISOString()
  return withDate ? `${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][+s.slice(5, 7) - 1]} ${+s.slice(8, 10)} ${s.slice(11, 16)}` : s.slice(11, 16)
}

type Row = {
  d: DeskX; live: boolean; name: string; eq: number | null; start: number; pnl: number | null; pct: number | null; progress: number | null
  today: number | null; closed: number; win: number | null; open: number; last: Trade | null; vsTwin: number | null; vsTwinPct: number | null
  since: number | null
}

function mkRow(d: DeskX, twin: DeskX | undefined): Row {
  const a = d.account || {}
  const start = startOf(d)
  const eq = isn(a.equity) ? a.equity : null
  const pnl = eq == null ? null : eq - start
  const pct = eq == null ? null : 100 * (eq / start - 1)
  const trades = [...(d.trades || [])].sort((x, y) => (x.close_time || 0) - (y.close_time || 0))
  const closed = isn(a.closed_trades) ? a.closed_trades : trades.length
  const wins = trades.filter((t) => t.net_pnl > 0).length
  const win = isn(a.win_rate_pct) && closed > 0 ? a.win_rate_pct : closed > 0 ? (100 * wins) / Math.max(trades.length, 1) : null
  let vsTwin: number | null = null, vsTwinPct: number | null = null
  if (twin && twin !== d && COPIES.includes(d.id)) {
    const ts = startOf(twin), te = twin.account?.equity
    if (pnl != null && isn(te)) { vsTwin = pnl - (te - ts); vsTwinPct = pct! - 100 * (te / ts - 1) }
  }
  return { d, live: isLive(d), name: deskName(d), eq, start, pnl, pct, progress: pct == null ? null : pct, today: isn(d.today_pnl_ict) ? d.today_pnl_ict : null,
    closed, win, open: a.open_positions ?? (d.positions || []).length, last: trades.length ? trades[trades.length - 1] : null, vsTwin, vsTwinPct,
    since: d.started_ms || d.version?.started_ms || null }
}

type Key = 'name' | 'eq' | 'pnl' | 'pct' | 'today' | 'closed' | 'win' | 'open' | 'vsTwin'
const COLS: { k: Key; label: string; right?: boolean; title?: string }[] = [
  { k: 'name', label: 'Desk' },
  { k: 'eq', label: 'Equity', right: true },
  { k: 'pnl', label: 'P&L since start', right: true, title: 'USDT and % vs the desk start (paper desks: since the reset / their start)' },
  { k: 'pct', label: 'To +100% goal', right: true, title: 'Share of the way from start to 2x start' },
  { k: 'today', label: 'Today (ICT)', right: true, title: 'Equity now minus equity at 00:00 Bangkok time today' },
  { k: 'closed', label: 'Closed', right: true },
  { k: 'win', label: 'Win rate', right: true },
  { k: 'open', label: 'Open', right: true },
]

function LastTrade({ r }: { r: Row }) {
  if (!r.last) return <span className="text-zinc-500">{r.closed === 0 ? (r.open > 0 ? 'position open, none closed yet' : 'no trades yet, checked, no setup yet') : '–'}</span>
  const t = r.last
  return (
    <span className="whitespace-nowrap">
      <span className="font-medium text-zinc-200">{t.symbol.replace(/USDT$/, '')}</span> <span className="text-zinc-400">{t.side}</span>{' '}
      <span className="text-zinc-300">{closeReasonText(t)}</span>{' '}
      <span className={cn('num', tone(t.net_pnl))}>{sgn(t.net_pnl, 2)}</span> <span className="num text-zinc-500">{ict(t.close_time)} ICT</span>
    </span>
  )
}

function VerdictCell({ r }: { r: Row }) {
  const v = r.d.verdict
  if (r.d.id === 'livec-twin') return <span className="text-zinc-500">baseline</span>
  if (!v) return <span className="text-zinc-600">–</span>
  const cnt = v.needed ? `${v.so_far ?? 0}/${v.needed}` : `${v.so_far ?? 0}`
  return (
    <span title={v.what}>
      <span className="num text-zinc-200">{cnt}</span> <span className="text-zinc-500">{v.what}</span>
      {v.verdict && <span className="ml-1 text-zinc-400">· {v.verdict === 'WAIT' || v.verdict === 'HOLD' ? 'waiting' : v.verdict.toLowerCase()}</span>}
    </span>
  )
}

function Goal({ r }: { r: Row }) {
  if (r.progress == null) return <span>–</span>
  const w = Math.max(0, Math.min(100, r.progress))
  return (
    <div className="flex items-center justify-end gap-2">
      <div className="h-1.5 w-16 overflow-hidden rounded-full bg-white/[0.07]"><div className="h-full rounded-full bg-zinc-400" style={{ width: w + '%' }} /></div>
      <span className="num w-10 text-right text-zinc-300">{nf(Math.max(0, r.progress), 0)}%</span>
    </div>
  )
}


function Since({ r }: { r: Row }) {
  return <>{r.live ? 'real money since ' : r.since && r.since > Date.UTC(2026, 11, 8, 13, 0) ? 'started ' : 'since reset '}{r.since ? ict(r.since) + ' ICT' : '–'}</>
}

// Phone: one plain card per desk (same fields as the table columns), so nothing needs sideways scrolling.
function Card({ r, copies }: { r: Row; copies: boolean }) {
  const cell = (label: string, val: ReactNode) => (
    <div className="min-w-0"><div className="text-[10px] text-zinc-500">{label}</div><div className="num text-[13px] text-zinc-200">{val}</div></div>
  )
  return (
    <div className={cn('border-b border-white/[0.06] px-3 py-2.5', r.live && 'bg-red-500/[0.06]')}>
      <a href={'/grokdesk/' + encodeURIComponent(r.d.id)} onClick={onLink} className="block">
        <div className="flex flex-wrap items-center gap-1.5">
          {r.live && <span className="rounded bg-red-600 px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-white">REAL MONEY</span>}
          <span className={cn('text-[13px] font-medium', r.live ? 'text-zinc-50' : 'text-zinc-200')}>{r.name.replace(/^REAL MONEY:\s*/, '')}</span>
        </div>
        <div className="text-[11px] text-zinc-500"><Since r={r} /></div>
      </a>
      <div className="mt-1.5 grid grid-cols-3 gap-x-3 gap-y-1.5">
        {cell('Equity', <span className="text-zinc-100">{nf(r.eq, 2)}</span>)}
        {cell('P&L since start', <><span className={tone(r.pnl)}>{sgn(r.pnl, 2)}</span> <span className={cn('text-[11px]', tone(r.pct))}>({sgn(r.pct, 1, '%')})</span></>)}
        {cell('To +100% goal', <Goal r={r} />)}
        {cell('Today (ICT)', <span className={tone(r.today)}>{sgn(r.today, 2)}</span>)}
        {cell('Closed · win rate', <>{r.closed} · {r.win == null ? '–' : nf(r.win, 0) + '%'}</>)}
        {cell('Open', r.open)}
        {copies && cell('vs twin', r.d.id === 'livec-twin' ? <span className="text-zinc-500">baseline</span> : <><span className={tone(r.vsTwin)}>{sgn(r.vsTwin, 2)}</span> <span className={cn('text-[11px]', tone(r.vsTwinPct))}>({sgn(r.vsTwinPct, 1, '%')})</span></>)}
        {copies && r.d.id !== 'livec-twin' && <div className="col-span-2 min-w-0"><div className="text-[10px] text-zinc-500">Trades for verdict</div><div className="text-[12px]"><VerdictCell r={r} /></div></div>}
      </div>
      <div className="mt-1.5 text-[12px]"><span className="text-zinc-500">Last trade: </span><LastTrade r={r} /></div>
      {r.live && r.d.last_changed && <div className="mt-1 text-[11px] text-zinc-400">{r.d.last_changed}</div>}
    </div>
  )
}

export function MainTable({ snap }: { snap: Snapshot }) {
  const desks = snap.desks as DeskX[]
  const twin = desks.find((d) => d.id === 'livec-twin')
  const [sort, setSort] = useState<{ k: Key; dir: 1 | -1 } | null>(null)
  const groups = useMemo(() => {
    const live = desks.filter(isLive).map((d) => mkRow(d, twin))
    const copies = COPIES.map((id) => desks.find((d) => d.id === id)).filter(Boolean).map((d) => mkRow(d as DeskX, twin))
    const other = desks.filter((d) => !isLive(d) && !COPIES.includes(d.id)).map((d) => mkRow(d, twin))
    const cmp = (a: Row, b: Row) => {
      if (!sort) return 0
      const va = a[sort.k], vb = b[sort.k]
      if (typeof va === 'string' || typeof vb === 'string') return sort.dir * String(va ?? '').localeCompare(String(vb ?? ''))
      return sort.dir * (((va as number | null) ?? -1e18) - ((vb as number | null) ?? -1e18))
    }
    return { live, copies: [...copies].sort(cmp), other: [...other].sort(cmp) }
  }, [desks, twin, sort])
  const click = (k: Key) => setSort((s) => (s && s.k === k ? (s.dir === -1 ? { k, dir: 1 } : null) : { k, dir: -1 }))
  const arrow = (k: Key) => (sort && sort.k === k ? (sort.dir === -1 ? ' ↓' : ' ↑') : '')

  const head = (copies: boolean) => (
    <tr className="border-b border-white/[0.08] text-[11px] text-zinc-500">
      {COLS.map((c) => (
        <th key={c.k} title={c.title} onClick={() => click(c.k)} className={cn('cursor-pointer select-none whitespace-nowrap px-2 py-2 font-medium hover:text-zinc-300', c.right ? 'text-right' : 'text-left', c.k === 'name' && 'sticky left-0 z-10 bg-zinc-950')}>
          {c.label}{arrow(c.k)}
        </th>
      ))}
      <th className="whitespace-nowrap px-2 py-2 text-left font-medium">Last trade</th>
      {copies && <th className="whitespace-nowrap px-2 py-2 text-right font-medium" title="This desk's P&L since its start minus the twin's P&L since its start">vs twin</th>}
      {copies && <th className="whitespace-nowrap px-2 py-2 text-left font-medium" title="Pre-registered rule: trades so far / needed before a promote/drop verdict">Trades for verdict</th>}
    </tr>
  )

  const body = (rows: Row[], copies: boolean) => rows.map((r) => {
    const span = 9 + (copies ? 2 : 0)
    return [
      <tr key={r.d.id} className={cn('border-b border-white/[0.04] align-top text-[13px]', r.live && 'bg-red-500/[0.06]')}>
        <td className={cn('sticky left-0 z-10 px-2 py-2', r.live ? 'bg-[#1a0f11]' : 'bg-zinc-950')}>
          <a href={'/grokdesk/' + encodeURIComponent(r.d.id)} onClick={onLink} className="flex flex-col gap-0.5">
            <span className="flex items-center gap-1.5 whitespace-nowrap">
              {r.live && <span className="rounded bg-red-600 px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-white">REAL MONEY</span>}
              <span className={cn('font-medium', r.live ? 'text-zinc-50' : 'text-zinc-200')}>{r.name.replace(/^REAL MONEY:\s*/, '')}</span>
            </span>
            <span className="whitespace-nowrap text-[11px] text-zinc-500">
              {r.live ? 'real money since ' : r.since && r.since > Date.UTC(2026, 11, 8, 13, 0) ? 'started ' : 'since reset '}{r.since ? ict(r.since) + ' ICT' : '–'}
            </span>
          </a>
        </td>
        <td className="num whitespace-nowrap px-2 py-2 text-right text-zinc-100">{nf(r.eq, 2)}</td>
        <td className="num whitespace-nowrap px-2 py-2 text-right"><span className={tone(r.pnl)}>{sgn(r.pnl, 2)}</span> <span className={cn('text-[12px]', tone(r.pct))}>({sgn(r.pct, 1, '%')})</span></td>
        <td className="whitespace-nowrap px-2 py-2 text-right"><Goal r={r} /></td>
        <td className={cn('num whitespace-nowrap px-2 py-2 text-right', tone(r.today))}>{sgn(r.today, 2)}</td>
        <td className="num whitespace-nowrap px-2 py-2 text-right text-zinc-300">{r.closed}</td>
        <td className="num whitespace-nowrap px-2 py-2 text-right text-zinc-300">{r.win == null ? '–' : nf(r.win, 0) + '%'}</td>
        <td className="num whitespace-nowrap px-2 py-2 text-right text-zinc-300">{r.open}</td>
        <td className="px-2 py-2 text-[12px]"><LastTrade r={r} /></td>
        {copies && <td className={cn('num whitespace-nowrap px-2 py-2 text-right', r.d.id === 'livec-twin' ? 'text-zinc-600' : tone(r.vsTwin))}>{r.d.id === 'livec-twin' ? '–' : <>{sgn(r.vsTwin, 2)} <span className="text-[12px]">({sgn(r.vsTwinPct, 1, '%')})</span></>}</td>}
        {copies && <td className="px-2 py-2 text-[12px]"><VerdictCell r={r} /></td>}
      </tr>,
      r.live && r.d.last_changed ? (
        <tr key={r.d.id + '-lc'} className="border-b border-white/[0.04] bg-red-500/[0.06]"><td colSpan={span} className="px-2 pb-2 text-[11px] text-zinc-400">{r.d.last_changed}</td></tr>
      ) : null,
    ]
  })

  const section = (title: string, rows: Row[], copies: boolean, note?: string) => (
    <div className="mt-4">
      <div className="mb-1 flex flex-wrap items-baseline justify-between gap-2 px-1">
        <h2 className="text-[14px] font-semibold text-zinc-100">{title}</h2>
        {note && <span className="text-[11px] text-zinc-500">{note}</span>}
      </div>
      <div className="hidden overflow-x-auto rounded-xl border border-white/[0.06] md:block">
        <table className="w-full min-w-[900px] border-collapse">
          <thead>{head(copies)}</thead>
          <tbody>{body(rows, copies)}</tbody>
        </table>
      </div>
      <div className="rounded-xl border border-white/[0.06] md:hidden [&>div:last-child]:border-b-0">{rows.map((r) => <Card key={r.d.id} r={r} copies={copies} />)}</div>
    </div>
  )

  return (
    <div>
      {groups.live.length > 0 && section('Real money', groups.live, false, 'Binance USDT-M futures · goal 153.60 → 307.20 USDT')}
      {section('Paper copies of the real desk', groups.copies, true, 'each = the real desk plus at most one change · "vs twin" = P&L difference to the plain copy')}
      {section('Other paper desks', groups.other, false, 'separate strategies · paper reset Dec 8 19:37 ICT to 150 USDT')}
      <div className="mt-3 flex items-center gap-2 px-1 text-[12px] text-zinc-500 md:hidden">
        <label htmlFor="mt-sort">Sort by</label>
        <select id="mt-sort" className="rounded border border-white/[0.1] bg-zinc-900 px-2 py-1 text-[12px] text-zinc-200"
          value={sort ? sort.k + (sort.dir === -1 ? ':d' : ':a') : ''}
          onChange={(e) => { const v = e.target.value; setSort(v ? { k: v.split(':')[0] as Key, dir: v.endsWith(':d') ? -1 : 1 } : null) }}>
          <option value="">default order</option>
          <option value="pnl:d">P&amp;L since start (best first)</option>
          <option value="today:d">Today (best first)</option>
          <option value="eq:d">Equity (high first)</option>
          <option value="closed:d">Closed trades (most first)</option>
          <option value="vsTwin:d">vs twin (best first)</option>
        </select>
      </div>
      <p className="mt-2 px-1 text-[11px] text-zinc-600"><span className="hidden md:inline">Click a column title to sort (within each group). </span> Today = since 00:00 ICT. Paper % is since each desk's reset/start, not older runs. Read-only.</p>
    </div>
  )
}
