// Signal router page, v2 (Palm: "dont make it too fancy. i want real data visualization").
// Plain tables/bars of real data from /api/grokdesk/router (router/state/view.json, written by router/router_live.py).
import { useEffect, useState } from 'react'
import { onLink } from '@/lib/router'

type Coin = { symbol: string; lower_wick?: number; upper_wick?: number; wick: number; vr: number; rsi?: number | null; close_pos?: number | null; lean?: string; rsi_ok?: boolean; close_ok?: boolean; closeness?: number; status: string }
type Bucket = { level: string; level_name: string; side: string; pattern: string; traded: boolean; n: number; win: number | null; avgR: number | null; live_n: number; live_avgR: number | null; verdict: string; why: string }
type Outcome = { R: number; net: number; result: string; close_ms: number }
type Decision = { ts_ms: number; at: string; symbol: string; side: string; leg: string; verdict: 'TAKE' | 'SKIP'; mode: 'sharp' | 'split'; match: string; n: number; win: number | null; avgR: number | null; ai?: { final?: string } | null; outcome?: { paper?: Outcome; real?: Outcome } | null; twin_status?: { result: string; R: number | null; source: string | null } | null }
type Today = { day: string; scans_today: number; coins_checked: number; signals: number; taken: number; skipped: number; sharp: number; split: number; skipped_twin: { symbol: string; side: string; result: string; R: number | null }[]; skipped_twin_closed: number; skipped_twin_sumR: number | null; skipped_twin_wins: number }
type View = {
  generated_ms: number; mode: string; params: { n_min: number; win_skip: number; r_skip: number; window_days: number | null; levels: string }
  counts: { coins_checked: number; signals: number; taken: number; skipped: number; sharp: number; split: number }
  history: { backtest: number; live: number }
  twin: { bar_close_ms: number | null; bar_at: string | null; coins: Coin[] } | null
  real: { label: string; last_scan_at?: string; checked: { symbol: string; result: string }[] }
  buckets?: Bucket[]; today?: Today; decisions: Decision[]; trial: { label: string }
}

const LEVELS = [
  { k: 'side,wick', label: 'Side + wick size' },
  { k: 'side,wick,vol,btc', label: 'Side + wick + volume + BTC trend' },
  { k: 'side,move24,btc', label: 'Side + 24h move + BTC trend' },
  { k: 'side,wick,vol,atr,btc', label: 'Side + wick + volume + volatility + BTC trend' },
  { k: 'side,btc', label: 'Side + BTC trend' },
]
const pct = (x: number | null | undefined) => (x == null ? '–' : Math.round(x * 100) + '%')
const r2 = (x: number | null | undefined) => (x == null ? '–' : (x >= 0 ? '+' : '') + x.toFixed(2) + 'R')
const ict = (ms: number) => new Date(ms + 7 * 3600e3).toISOString().slice(11, 16)
const coin = (s: string) => s.replace(/USDT$/, '')

function useRouter() {
  const [v, setV] = useState<View | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    let dead = false
    const load = () => {
      if (document.hidden) return
      fetch('/api/grokdesk/router', { cache: 'no-store' })
        .then((r) => (r.ok ? r.json() : Promise.reject(new Error('HTTP ' + r.status))))
        .then((x: View) => { if (!dead) { setV(x); setErr('') } })
        .catch((e: Error) => { if (!dead) setErr(e.message) })
    }
    load()
    const t = setInterval(load, 15000)
    return () => { dead = true; clearInterval(t) }
  }, [])
  return { v, err }
}

function Card({ title, sub, children }: { title: string; sub?: React.ReactNode; children: React.ReactNode }) {
  return (
    <section className="mt-4 rounded-2xl border border-white/[0.06] bg-white/[0.02] p-3 sm:p-4">
      <div className="mb-2 flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <h2 className="text-[14px] font-semibold text-zinc-100">{title}</h2>
        {sub && <span className="text-[12px] text-zinc-500">{sub}</span>}
      </div>
      {children}
    </section>
  )
}

/** Horizontal bar with dashed threshold line(s). scale = value at the right edge. */
function Bar({ value, scale, lines, color }: { value: number; scale: number; lines: { at: number; label?: string }[]; color: string }) {
  const w = Math.max(0, Math.min(100, (value / scale) * 100))
  return (
    <div className="relative h-3.5 w-full rounded-sm bg-white/[0.05]">
      <div className="absolute inset-y-0 left-0 rounded-sm" style={{ width: w + '%', background: color }} />
      {lines.map((l) => (
        <span key={l.at} className="absolute -inset-y-0.5 border-l border-dashed border-zinc-300/70" style={{ left: Math.min(100, (l.at / scale) * 100) + '%' }} />
      ))}
    </div>
  )
}

function Coins({ v }: { v: View }) {
  const coins = (v.twin?.coins ?? []).slice().sort((a, b) => (b.closeness ?? 0) - (a.closeness ?? 0))
  const anySig = coins.some((c) => c.status.startsWith('signal'))
  const wickScale = Math.max(4, ...coins.map((c) => Math.max(c.lower_wick ?? c.wick, c.upper_wick ?? 0))) * 1.05
  const volScale = Math.max(15, ...coins.map((c) => c.vr)) * 1.05
  return (
    <Card title="How close each coin is to a setup" sub={`latest 5m bar ${v.twin?.bar_at ?? '–'} ICT · ${coins.length} coins · ${anySig ? 'setup found' : 'checked, no setup yet'}`}>
      <div className="mb-2 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-zinc-500">
        <span><span className="mr-1 inline-block w-3 border-t border-dashed border-zinc-300/70 align-middle" />setup needs wick ≥ 2.5 ATR and volume ≥ 10x</span>
        <span>strict leg needs wick ≥ 3 ATR</span>
      </div>
      <div className="overflow-x-auto">
        <table className="num w-full min-w-[640px] text-[12px]">
          <thead className="text-[11px] text-zinc-500">
            <tr className="border-b border-white/[0.06]">
              <th className="py-1.5 text-left font-medium">Coin</th>
              <th className="py-1.5 text-left font-medium">Side it leans to</th>
              <th className="w-[26%] py-1.5 text-left font-medium">Wick (ATR) · 2.5 / 3</th>
              <th className="py-1.5 pl-2 text-right font-medium">Wick</th>
              <th className="w-[22%] py-1.5 pl-4 text-left font-medium">Volume (x avg) · 10x</th>
              <th className="py-1.5 pl-2 text-right font-medium">Vol</th>
              <th className="py-1.5 pl-4 text-left font-medium">RSI / close rules</th>
              <th className="py-1.5 pl-3 text-left font-medium">Result</th>
            </tr>
          </thead>
          <tbody>
            {coins.map((c) => {
              const short = (c.lean || '').startsWith('short')
              const wick = short ? (c.upper_wick ?? c.wick) : (c.lower_wick ?? c.wick)
              const sig = c.status.startsWith('signal')
              const wickPass = wick >= 2.5, volPass = c.vr >= 10
              return (
                <tr key={c.symbol} className="border-b border-white/[0.04]">
                  <td className="py-1.5 font-medium text-zinc-200">{coin(c.symbol)}</td>
                  <td className="py-1.5 text-zinc-400">{short ? 'short' : 'long'}</td>
                  <td className="py-1.5 pr-2"><Bar value={wick} scale={wickScale} lines={[{ at: 2.5 }, { at: 3 }]} color={wickPass ? '#34d399' : '#60a5fa'} /></td>
                  <td className="py-1.5 pl-2 text-right text-zinc-300">{wick.toFixed(2)}</td>
                  <td className="py-1.5 pl-4 pr-2"><Bar value={c.vr} scale={volScale} lines={[{ at: 10 }]} color={volPass ? '#34d399' : '#60a5fa'} /></td>
                  <td className="py-1.5 pl-2 text-right text-zinc-300">{c.vr.toFixed(1)}x</td>
                  <td className="py-1.5 pl-4 text-zinc-400">{c.rsi == null ? '–' : `RSI ${c.rsi.toFixed(0)} ${c.rsi_ok ? '✓' : '✗'}`} · {c.close_ok ? 'close ✓' : 'close ✗'}</td>
                  <td className={'py-1.5 pl-3 ' + (sig ? 'text-emerald-300' : 'text-zinc-500')}>{sig ? c.status : 'checked, no setup yet'}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </Card>
  )
}

function verdictClass(v: string) {
  return v === 'sharp skip' ? 'text-red-300' : v === 'sharp take' ? 'text-emerald-300' : 'text-amber-200/80'
}

function RBar({ r, max }: { r: number | null; max: number }) {
  const half = 50
  const w = r == null ? 0 : Math.min(half, (Math.abs(r) / max) * half)
  return (
    <div className="relative h-3 w-full rounded-sm bg-white/[0.04]">
      <span className="absolute inset-y-0 left-1/2 border-l border-zinc-500/60" />
      {r != null && <div className="absolute inset-y-0 rounded-sm" style={{ left: r >= 0 ? '50%' : `${half - w}%`, width: w + '%', background: r >= 0 ? '#34d399' : '#f87171' }} />}
    </div>
  )
}

function Buckets({ v }: { v: View }) {
  const [lv, setLv] = useState('side,wick')
  const rows = (v.buckets ?? []).filter((b) => b.level === lv).sort((a, b) => (a.side === b.side ? b.n - a.n : a.side.localeCompare(b.side)))
  const maxR = Math.max(0.5, ...rows.map((b) => Math.abs(b.avgR ?? 0)))
  const p = v.params
  return (
    <Card title="History per pattern" sub={`backtest ${v.history.backtest.toLocaleString()} setups (not live) + paper/real ${v.history.live} · last ${p.window_days ?? 'all'} days`}>
      <div className="mb-2 flex flex-wrap gap-1.5">
        {LEVELS.map((l) => (
          <button key={l.k} onClick={() => setLv(l.k)} className={'min-h-8 rounded-full px-3 text-[12px] ring-1 ' + (lv === l.k ? 'bg-white/10 text-zinc-50 ring-white/15' : 'text-zinc-400 ring-white/[0.06]')}>{l.label}</button>
        ))}
      </div>
      <div className="overflow-x-auto">
        <table className="num w-full min-w-[620px] text-[12px]">
          <thead className="text-[11px] text-zinc-500">
            <tr className="border-b border-white/[0.06]">
              <th className="py-1.5 text-left font-medium">Pattern</th>
              <th className="py-1.5 pl-2 text-right font-medium">Past setups</th>
              <th className="w-[14%] py-1.5 pl-4 text-left font-medium">Win rate</th>
              <th className="py-1.5 pl-2 text-right font-medium">Win</th>
              <th className="w-[20%] py-1.5 pl-4 text-center font-medium">Avg R (loss ← 0 → win)</th>
              <th className="py-1.5 pl-2 text-right font-medium">Avg R</th>
              <th className="py-1.5 pl-4 text-left font-medium">Filter says</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((b, i) => (
              <tr key={i} className="border-b border-white/[0.04]">
                <td className="py-1.5 text-zinc-200"><span className={b.side === 'short' ? 'text-rose-300' : 'text-sky-300'}>{b.side}</span> · {b.pattern}{!b.traded && <span className="ml-1 text-[10px] text-zinc-600">(not traded live)</span>}</td>
                <td className="py-1.5 pl-2 text-right text-zinc-300">{b.n}</td>
                <td className="py-1.5 pl-4 pr-2"><div className="h-3 w-full rounded-sm bg-white/[0.04]"><div className="h-3 rounded-sm bg-zinc-400/70" style={{ width: (b.win ?? 0) * 100 + '%' }} /></div></td>
                <td className="py-1.5 pl-2 text-right text-zinc-300">{pct(b.win)}</td>
                <td className="py-1.5 pl-4 pr-2"><RBar r={b.avgR} max={maxR} /></td>
                <td className={'py-1.5 pl-2 text-right ' + ((b.avgR ?? 0) >= 0 ? 'text-emerald-300' : 'text-red-300')}>{r2(b.avgR)}</td>
                <td className={'py-1.5 pl-4 ' + verdictClass(b.verdict)}>{b.verdict}{b.n < p.n_min ? ` (n<${p.n_min})` : ''}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="mt-2 text-[11px] text-zinc-500">
        The filter starts at the most detailed pattern and moves to a simpler one until it finds at least {p.n_min} past setups. Sharp skip = win under {pct(p.win_skip)} and avg at or below {r2(p.r_skip)}. Sharp take = avg {r2(0.15)} or better. Otherwise split → AI veto or default take. Each row is judged on its own numbers.
      </p>
    </Card>
  )
}

function Log({ v }: { v: View }) {
  const rows = (v.decisions ?? []).slice().reverse()
  const outcome = (d: Decision) => {
    const t = d.twin_status
    if (!t) return <span className="text-zinc-600">–</span>
    const cls = t.R == null ? 'text-zinc-300' : t.R >= 0 ? 'text-emerald-300' : 'text-red-300'
    return <span className={cls}>{t.result}{t.R != null ? ` ${r2(t.R)}` : ''}{t.source === 'real' ? ' (real)' : ''}</span>
  }
  const decision = (d: Decision) => (d.verdict === 'SKIP' ? <span className="text-red-300">skip</span> : d.mode === 'split' ? <span className="text-amber-200/80">take (split{d.ai?.final ? ', AI ' + d.ai.final.toLowerCase() : ''})</span> : <span className="text-emerald-300">take</span>)
  return (
    <Card title="Decision log" sub={`${rows.length} setup${rows.length === 1 ? '' : 's'} since the router started · newest first · times ICT`}>
      <div className="overflow-x-auto">
        <table className="num w-full min-w-[720px] text-[12px]">
          <thead className="text-[11px] text-zinc-500">
            <tr className="border-b border-white/[0.06]">
              {['Time', 'Coin', 'Side', 'Leg', 'Matched pattern', 'Hist win', 'n', 'Decision', 'Outcome (twin)'].map((h) => <th key={h} className="py-1.5 pr-3 text-left font-medium">{h}</th>)}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && <tr><td colSpan={9} className="py-3 text-zinc-500">No setup yet today: every coin was checked, no setup yet.</td></tr>}
            {rows.map((d, i) => (
              <tr key={i} className="border-b border-white/[0.04]">
                <td className="py-1.5 pr-3 text-zinc-400">{d.at}</td>
                <td className="py-1.5 pr-3 font-medium text-zinc-200">{coin(d.symbol)}</td>
                <td className="py-1.5 pr-3 text-zinc-300">{d.side}</td>
                <td className="py-1.5 pr-3 text-zinc-400">{d.leg}</td>
                <td className="py-1.5 pr-3 text-zinc-300">{d.match}</td>
                <td className="py-1.5 pr-3 text-zinc-300">{pct(d.win)}</td>
                <td className="py-1.5 pr-3 text-zinc-300">{d.n}</td>
                <td className="py-1.5 pr-3">{decision(d)}</td>
                <td className="py-1.5 pr-3">{outcome(d)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  )
}

function Counters({ v }: { v: View }) {
  const t = v.today
  const sk = t?.skipped_twin_closed ? `${t.skipped_twin_wins}/${t.skipped_twin_closed} won, ${r2(t.skipped_twin_sumR)}` : t?.skipped ? 'none closed on the twin yet' : 'no skips yet'
  const items: [string, React.ReactNode, string?][] = [
    ['Coins checked today', t ? t.coins_checked : '–', t ? `${t.scans_today} scans` : ''],
    ['Setups found today', t ? t.signals : '–'],
    ['Taken', t ? t.taken : '–', t ? `${t.sharp} sharp · ${t.split} split` : ''],
    ['Skipped', t ? t.skipped : '–'],
    ['Skipped trades on the twin', sk],
  ]
  return (
    <div className="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-5">
      {items.map(([k, val, sub]) => (
        <div key={k} className="rounded-xl border border-white/[0.06] bg-white/[0.02] px-3 py-2">
          <div className="text-[11px] text-zinc-500">{k}</div>
          <div className="num text-[18px] font-semibold text-zinc-100">{val}</div>
          {sub && <div className="text-[11px] text-zinc-500">{sub}</div>}
        </div>
      ))}
    </div>
  )
}

export function SignalRouter() {
  const { v, err } = useRouter()
  return (
    <div className="min-h-dvh bg-zinc-950 pb-24 text-zinc-100">
      <div className="mx-auto max-w-5xl px-4 pt-4 sm:px-6">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <a href="/grokdesk/all" onClick={onLink} className="text-[13px] text-zinc-400 underline-offset-4 hover:underline">← desks</a>
            <h1 className="text-[18px] font-semibold">Signal router</h1>
            <span className="whitespace-nowrap rounded-full bg-amber-400/10 px-2 py-0.5 text-[11px] text-amber-200">shadow · logs only, never blocks real trades</span>
          </div>
          <span className="text-[12px] text-zinc-500">{err ? 'offline: ' + err : v ? 'updated ' + ict(v.generated_ms) + ' ICT' : 'loading…'}</span>
        </div>
        {!v ? <div className="py-20 text-center text-sm text-zinc-500">{err ? 'Could not load router data.' : 'Loading…'}</div> : (<>
          <Counters v={v} />
          <Coins v={v} />
          <Buckets v={v} />
          <Log v={v} />
          <p className="mt-3 text-[11px] text-zinc-500">{v.trial.label} enforces the filter on paper. Sources: livec-twin 5m scans, live-c scans, backtest history (not live), paper/real trades as they close.</p>
        </>)}
      </div>
    </div>
  )
}
