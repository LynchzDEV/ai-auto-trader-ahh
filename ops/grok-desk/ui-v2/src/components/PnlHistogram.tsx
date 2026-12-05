// PnL distribution of closed trades (Recharts). Lazy-loaded from the desk view.
import { Bar, BarChart, Cell, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { Trade } from '@/lib/data'

export default function PnlHistogram({ trades }: { trades: Trade[] }) {
  const v = trades.map((t) => t.net_pnl).filter((x) => Number.isFinite(x))
  if (v.length < 2) return <div className="px-4 py-6 text-sm text-zinc-500">Needs at least 2 closed trades.</div>
  const lo = Math.min(...v, 0), hi = Math.max(...v, 0), n = Math.min(14, Math.max(5, Math.ceil(Math.sqrt(v.length)) + 3))
  const w = (hi - lo) / n || 1
  const bins = Array.from({ length: n }, (_, i) => ({ a: lo + i * w, b: lo + (i + 1) * w, c: 0 }))
  for (const x of v) bins[Math.min(n - 1, Math.floor((x - lo) / w))].c++
  const data = bins.map((b) => ({ ...b, mid: (b.a + b.b) / 2, label: (b.a >= 0 ? '+' : '') + b.a.toFixed(1) + ' to ' + (b.b >= 0 ? '+' : '') + b.b.toFixed(1) }))
  return (
    <div className="h-44 w-full px-1 pt-3">
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} margin={{ top: 4, right: 8, left: -18, bottom: 0 }}>
          <XAxis dataKey="mid" tickFormatter={(x: number) => (x > 0 ? '+' : '') + x.toFixed(0)} tick={{ fill: '#71717a', fontSize: 11 }} axisLine={false} tickLine={false} interval="preserveStartEnd" />
          <YAxis allowDecimals={false} tick={{ fill: '#71717a', fontSize: 11 }} axisLine={false} tickLine={false} width={40} />
          <ReferenceLine x={data.reduce((p, b) => (Math.abs(b.mid) < Math.abs(p) ? b.mid : p), data[0].mid)} stroke="rgba(161,161,170,0.25)" />
          <Tooltip cursor={{ fill: 'rgba(255,255,255,0.04)' }} contentStyle={{ background: '#18181b', border: '1px solid rgba(255,255,255,0.08)', borderRadius: 10, fontSize: 12 }}
            labelFormatter={(_, p) => (p && p[0] ? String((p[0].payload as { label: string }).label) + ' USDT' : '')} formatter={(c) => [String(c) + ' trades', '']} />
          <Bar dataKey="c" radius={[4, 4, 0, 0]} isAnimationActive={false}>
            {data.map((b, i) => <Cell key={i} fill={b.mid >= 0 ? '#34d399' : '#f87171'} fillOpacity={0.8} />)}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  )
}
