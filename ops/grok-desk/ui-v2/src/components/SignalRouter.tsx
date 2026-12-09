// Signal router live view (shadow mode). Data: /api/grokdesk/router (router/state/view.json pushed by cf-worker/pusher.py).
// Terminal look in the style of a routing tree: coins -> pattern match -> history check -> take / skip / AI veto -> desk.
import { useEffect, useMemo, useState } from 'react'
import { onLink } from '@/lib/router'

type Coin = { symbol: string; wick: number; vr: number; atrp?: number; rsi?: number; status: string; closest: string }
type HistRow = { pattern: string; n: number; win: number | null; avgR: number | null; live_n: number; live_avgR: number | null }
type Outcome = { R: number; net: number; result: string; close_ms: number }
type Decision = { ts_ms: number; at: string; symbol: string; side: string; leg: string; verdict: 'TAKE' | 'SKIP'; mode: 'sharp' | 'split'; match: string; n: number; win: number | null; avgR: number | null; why: string; line: string; wick?: number | null; ai?: { final?: string; reason?: string } | null; outcome?: { paper?: Outcome; real?: Outcome } | null }
export type RouterView = {
  generated_ms: number; mode: string; params: { n_min: number; win_skip: number; r_skip: number; window_days: number | null; levels: string }
  counts: { coins_checked: number; signals: number; taken: number; skipped: number; sharp: number; split: number }; started_ms: number
  history: { backtest: number; live: number }
  twin: { bar_close_ms: number | null; bar_at: string | null; coins: Coin[]; scanned_at?: string } | null
  real: { label: string; last_scan_at?: string; checked: { symbol: string; leg?: string; result: string }[]; positions: { symbol: string; side: string }[]; env?: string }
  hist: HistRow[]; decisions: Decision[]; trial: { id: string; label: string }
}

const C = { bg: '#0D1117', line: '#30363d', dim: '#6e7681', text: '#c9d1d9', hi: '#e6edf3', take: '#3fb950', skip: '#f85149', ai: '#bc8cff', amber: '#d29922', blue: '#58a6ff' }
const MONO = 'ui-monospace, SFMono-Regular, "JetBrains Mono", Menlo, Consolas, monospace'
const ict = (ms: number) => new Date(ms + 7 * 3600e3).toISOString().slice(11, 16)
const pct = (x: number | null | undefined) => (x == null ? '–' : Math.round(x * 100) + '%')
const r2 = (x: number | null | undefined) => (x == null ? '–' : (x >= 0 ? '+' : '') + x.toFixed(2) + 'R')

function useRouter() {
  const [v, setV] = useState<RouterView | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    let dead = false
    const load = () => {
      if (document.hidden) return
      fetch('/api/grokdesk/router', { cache: 'no-store' })
        .then((r) => (r.ok ? r.json() : Promise.reject(new Error('HTTP ' + r.status))))
        .then((x: RouterView) => { if (!dead) { setV(x); setErr('') } })
        .catch((e: Error) => { if (!dead) setErr(e.message) })
    }
    load()
    const t = setInterval(load, 15000)
    return () => { dead = true; clearInterval(t) }
  }, [])
  return { v, err }
}

/** Glowing dots flowing along an SVG path. */
function Flow({ d, color = C.blue, n = 3, dur = 3, on = true }: { d: string; color?: string; n?: number; dur?: number; on?: boolean }) {
  return (
    <g>
      <path d={d} fill="none" stroke={on ? '#3d444d' : C.line} strokeWidth={1} />
      {on && Array.from({ length: n }).map((_, i) => (
        <circle key={i} r={2.6} fill={color} filter="url(#glow)" opacity={0.95}>
          <animateMotion dur={dur + 's'} repeatCount="indefinite" begin={(-i * dur) / n + 's'} path={d} />
        </circle>
      ))}
    </g>
  )
}

function Node({ x, y, w, h, title, color, children }: { x: number; y: number; w: number; h: number; title: string; color: string; children?: React.ReactNode }) {
  return (
    <g>
      <rect x={x} y={y} width={w} height={h} rx={6} fill="#161b22" stroke={color} strokeOpacity={0.7} />
      <rect x={x} y={y} width={w} height={20} rx={6} fill={color} fillOpacity={0.12} />
      <text x={x + 10} y={y + 14} fill={color} fontSize={11} fontWeight={700} letterSpacing={1}>{title}</text>
      {children}
    </g>
  )
}

export function SignalRouter() {
  const { v, err } = useRouter()
  const coins = v?.twin?.coins ?? []
  const last = v?.decisions?.[v.decisions.length - 1]
  const lastBar = v?.twin?.bar_close_ms ?? 0
  const freshSignal = !!last && lastBar > 0 && last.ts_ms >= lastBar - 60e3
  const branch = freshSignal ? (last!.verdict === 'SKIP' ? 'skip' : last!.mode === 'split' ? 'ai' : 'take') : 'none'
  const W = 1000, cx = 500
  const shown = coins.slice(0, 20)
  const cols = 10, cw = 92, x0 = cx - (cols * cw) / 2 + cw / 2
  const pos = (i: number) => ({ x: x0 + (i % cols) * cw + (Math.floor(i / cols) % 2) * (cw / 2) - cw / 4, y: 92 + Math.floor(i / cols) * 46 })
  const hist = v?.hist ?? []
  const wb = (w?: number | null) => (w == null ? '' : w < 2.5 ? '' : w < 3 ? '2.5-3' : w < 4 ? '3-4' : w < 6 ? '4-6' : '6+')
  const matchRow = freshSignal ? hist.findIndex((h) => h.pattern === `${last!.side} wick ${wb(last!.wick)} ATR`) : -1
  const log = useMemo(() => (v?.decisions ?? []).slice().reverse(), [v])
  const checks = v?.real?.checked ?? []
  const realAt = v?.real?.last_scan_at ? ict(Date.parse(v.real.last_scan_at)) : '–'
  const closest = shown.slice().sort((a, b) => b.wick / 2.5 + Math.min(b.vr / 10, 1) - (a.wick / 2.5 + Math.min(a.vr / 10, 1)))[0]

  return (
    <div style={{ background: C.bg, color: C.text, fontFamily: MONO, minHeight: '100dvh', padding: '12px 12px 90px' }}>
      <div style={{ maxWidth: 1040, margin: '0 auto' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', flexWrap: 'wrap', gap: 8 }}>
          <div>
            <a href="/grokdesk/all" onClick={onLink} style={{ color: C.dim, fontSize: 12, textDecoration: 'none' }}>← desks</a>
            <span style={{ color: C.hi, fontSize: 16, fontWeight: 700, marginLeft: 12, letterSpacing: 1 }}>SIGNAL ROUTER</span>
            <span style={{ color: C.amber, fontSize: 11, marginLeft: 10 }}>SHADOW · logs only, does not block real trades</span>
          </div>
          <span style={{ color: C.dim, fontSize: 11 }}>{err ? 'offline: ' + err : v ? 'updated ' + ict(v.generated_ms) + ' ICT' : 'loading…'}</span>
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit,minmax(120px,1fr))', gap: 8, margin: '12px 0' }}>
          {[['coins checked', v?.counts.coins_checked, C.hi], ['setups found', v?.counts.signals, C.blue], ['taken', v?.counts.taken, C.take], ['skipped', v?.counts.skipped, C.skip],
            ['sharp', v?.counts.sharp, C.hi], ['split', v?.counts.split, C.ai]].map(([k, n, col]) => (
            <div key={k as string} style={{ border: `1px solid ${C.line}`, borderRadius: 6, padding: '6px 10px', background: '#0f141a' }}>
              <div style={{ color: C.dim, fontSize: 10, textTransform: 'uppercase', letterSpacing: 1 }}>{k as string}</div>
              <div style={{ color: col as string, fontSize: 20, fontWeight: 700 }}>{(n as number) ?? '–'}</div>
            </div>
          ))}
        </div>
        <div style={{ overflowX: 'auto' }}>
        <svg viewBox={`0 0 ${W} 760`} style={{ width: '100%', minWidth: 720, display: 'block' }} fontFamily={MONO}>
          <defs>
            <filter id="glow" x="-200%" y="-200%" width="500%" height="500%"><feGaussianBlur stdDeviation="2.2" result="b" /><feMerge><feMergeNode in="b" /><feMergeNode in="SourceGraphic" /></feMerge></filter>
          </defs>
          <text x={20} y={40} fill={C.dim} fontSize={11}>INCOMING COINS · scanner top {shown.length} · 5m bar {v?.twin?.bar_at ?? '–'} ICT · real desk checked {checks.length} at {realAt} ICT</text>
          {shown.map((c, i) => {
            const p = pos(i); const sig = c.status.startsWith('signal')
            const bus = 200
            return (
              <g key={c.symbol}>
                <Flow d={`M${p.x},${p.y + 14} V${bus} H${cx}`} color={sig ? C.amber : '#58a6ff'} n={sig ? 3 : 1} dur={sig ? 1.6 : 4 + (i % 5) * 0.4} />
                <rect x={p.x - 42} y={p.y - 16} width={84} height={30} rx={4} fill="#0f141a" stroke={sig ? C.amber : C.line} />
                <text x={p.x} y={p.y - 3} textAnchor="middle" fill={sig ? C.amber : C.hi} fontSize={10} fontWeight={600}>{c.symbol.replace(/USDT$/, '')}</text>
                <text x={p.x} y={p.y + 9} textAnchor="middle" fill={sig ? C.amber : C.dim} fontSize={8.5}>{sig ? c.status : `w${c.wick.toFixed(1)} v${c.vr.toFixed(1)}x`}</text>
              </g>
            )
          })}
          <Flow d={`M${cx},200 V250`} color={C.blue} n={2} dur={1.4} />
          <Node x={cx - 230} y={250} w={460} h={78} title="PATTERN MATCH" color={C.blue}>
            {freshSignal ? (<>
              <text x={cx - 220} y={290} fill={C.hi} fontSize={12}>{last!.symbol} {last!.side} · {last!.leg}</text>
              <text x={cx - 220} y={310} fill={C.text} fontSize={11}>match: {last!.match}</text>
            </>) : (<>
              <text x={cx - 220} y={290} fill={C.text} fontSize={12}>checked, no setup yet</text>
              <text x={cx - 220} y={310} fill={C.dim} fontSize={10.5}>{closest ? `closest: ${closest.symbol} ${closest.closest}` : 'waiting for the next 5m bar'}</text>
            </>)}
          </Node>
          <Flow d={`M${cx + 230},289 H${W - 150}`} color={C.dim} n={2} dur={2.2} on={!freshSignal} />
          <rect x={W - 150} y={270} width={130} height={38} rx={5} fill="#0f141a" stroke={!freshSignal ? '#484f58' : C.line} />
          <text x={W - 85} y={286} textAnchor="middle" fill={!freshSignal ? C.text : C.dim} fontSize={10}>no setup</text>
          <text x={W - 85} y={300} textAnchor="middle" fill={C.dim} fontSize={9}>back to watch</text>
          <Flow d={`M${cx},328 V360`} color={C.blue} n={2} dur={1.2} on={freshSignal} />
          <Node x={cx - 300} y={360} w={600} h={190} title={`HISTORY CHECK · backtest ${v?.history.backtest ?? '–'} + paper/real ${v?.history.live ?? 0} setups · last ${v?.params.window_days ?? 'all'}d`} color={C.hi}>
            {hist.map((h, i) => {
              const y = 392 + i * 19.5, wr = h.win ?? 0, on = i === matchRow
              return (
                <g key={h.pattern}>
                  <text x={cx - 290} y={y + 9} fill={on ? C.amber : C.text} fontSize={10.5}>{h.pattern}</text>
                  <rect x={cx - 110} y={y} width={200} height={11} fill="#21262d" rx={2} />
                  <rect x={cx - 110} y={y} width={200 * wr} height={11} fill={(h.avgR ?? 0) > 0.1 ? C.take : (h.avgR ?? 0) < -0.1 ? C.skip : C.amber} fillOpacity={0.75} rx={2} />
                  <text x={cx + 100} y={y + 9} fill={C.text} fontSize={10.5}>win {pct(h.win)}</text>
                  <text x={cx + 170} y={y + 9} fill={C.dim} fontSize={10.5}>n={h.n}</text>
                  <text x={cx + 225} y={y + 9} fill={(h.avgR ?? 0) >= 0 ? C.take : C.skip} fontSize={10.5}>{r2(h.avgR)}</text>
                </g>
              )
            })}
          </Node>
          {([['take', 170, C.take, 'TAKE · sharp', 'enough history, clear edge'], ['ai', 500, C.ai, 'SPLIT → AI VETO', 'few samples or borderline'], ['skip', 830, C.skip, 'SKIP · sharp', 'history clearly loses']] as const).map(([k, x, col, t, sub]) => (
            <g key={k}>
              <Flow d={`M${cx},550 V575 H${x} V600`} color={col} n={3} dur={1.8} on={branch === k} />
              <Node x={x - 120} y={600} w={240} h={54} title={t} color={branch === k ? col : C.line}>
                <text x={x - 110} y={638} fill={branch === k ? C.hi : C.dim} fontSize={10.5}>{branch === k ? `${last!.symbol} ${last!.side}` : sub}</text>
              </Node>
            </g>
          ))}
          <Flow d={`M170,654 V690 H${cx} V705`} color={C.take} n={2} dur={2} on={branch === 'take'} />
          <Flow d={`M500,654 V705`} color={C.ai} n={2} dur={1.5} on={branch === 'ai'} />
          <rect x={cx - 330} y={705} width={660} height={44} rx={6} fill="#161b22" stroke={C.amber} strokeOpacity={0.6} />
          <text x={cx - 318} y={724} fill={C.amber} fontSize={11} fontWeight={700}>DESK · {v?.real.label ?? 'REAL MONEY: live-c'} ({v?.real.env ?? '?'}) · shadow, not blocked</text>
          <text x={cx - 318} y={740} fill={C.dim} fontSize={10}>{v?.trial.label ?? 'Paper trial: real desk + signal filter'} enforces it on paper · open real positions: {(v?.real.positions ?? []).map((p) => p.symbol.replace(/USDT$/, '') + ' ' + p.side).join(', ') || 'none'}</text>
        </svg>
        </div>
        <div style={{ border: `1px solid ${C.line}`, borderRadius: 6, marginTop: 10, background: '#0b0f14' }}>
          <div style={{ padding: '6px 10px', borderBottom: `1px solid ${C.line}`, color: C.dim, fontSize: 11, letterSpacing: 1 }}>DECISION LOG · newest first · times ICT</div>
          <div style={{ maxHeight: 260, overflowY: 'auto', padding: '6px 10px', fontSize: 11.5, lineHeight: 1.7 }}>
            {log.length === 0 && (
              <div style={{ color: C.dim }}>{v?.twin?.bar_at ?? '–'} checked {shown.length} coins: checked, no setup yet{closest ? ` (closest ${closest.symbol}: ${closest.closest})` : ''}</div>
            )}
            {log.map((d, i) => {
              const out = d.outcome?.real ?? d.outcome?.paper
              return (
                <div key={i} style={{ whiteSpace: 'nowrap' }}>
                  <span style={{ color: C.dim }}>{d.at} </span>
                  <span style={{ color: d.verdict === 'SKIP' ? C.skip : d.mode === 'split' ? C.ai : C.take }}>{d.line}</span>
                  {d.ai?.final && <span style={{ color: C.ai }}> · AI {d.ai.final.toLowerCase()}</span>}
                  {out && <span style={{ color: out.R >= 0 ? C.take : C.skip }}> · {d.outcome?.real ? 'real' : 'paper'}: {out.result} {r2(out.R)}</span>}
                </div>
              )
            })}
          </div>
        </div>
        <p style={{ color: C.dim, fontSize: 10.5, marginTop: 8 }}>
          How it decides: each new setup is matched to past setups with the same side, wick size, volume, volatility and BTC trend. With at least {v?.params.n_min ?? 30} past samples it decides on its own (sharp): skip if win rate under {pct(v?.params.win_skip)} and average under {r2(v?.params.r_skip)}; otherwise it is a split and goes to the AI veto / default take. History = backtest (not live) + paper and real trades as they close.
        </p>
      </div>
    </div>
  )
}
