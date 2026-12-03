import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  Area,
  CartesianGrid,
  ComposedChart,
  Legend,
  Line,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import {
  Activity,
  AlertTriangle,
  Ban,
  Clock,
  Eye,
  FileText,
  Pause,
  Play,
  Radio,
  ShieldAlert,
  Wallet,
} from 'lucide-react';
import { GlassCard } from '@/components/ui/glass-card';
import { cn } from '@/lib/utils';
import { fetchDeskSnapshot, type DeskResult, type DeskSnapshot } from '@/lib/grokdesk';

const POLL_MS = 3000;

const usd = (n: number, signed = false) => {
  const s = Math.abs(n).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  if (!signed) return `${n < 0 ? '-' : ''}$${s}`;
  return `${n > 0 ? '+' : n < 0 ? '-' : ''}$${s}`;
};
const pct = (n: number, signed = true, dp = 2) => `${signed && n > 0 ? '+' : ''}${n.toFixed(dp)}%`;
const price = (n: number) => {
  if (!n) return '—';
  const a = Math.abs(n);
  const dp = a >= 1000 ? 2 : a >= 1 ? 4 : a >= 0.01 ? 5 : 8;
  return n.toFixed(dp);
};
const pnlClass = (n: number) => (n > 0 ? 'text-green-400' : n < 0 ? 'text-red-400' : 'text-muted-foreground');

function ago(sec: number) {
  if (!Number.isFinite(sec) || sec < 0) return '—';
  if (sec < 60) return `${Math.floor(sec)}s ago`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${Math.floor(sec % 60)}s ago`;
  if (sec < 86400) return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m ago`;
  return `${Math.floor(sec / 86400)}d ago`;
}
const secsSince = (iso: string | undefined, now: number) => (iso ? (now - Date.parse(iso)) / 1000 : NaN);
const fmtTime = (ms: number | string) =>
  new Date(ms).toLocaleString(undefined, { month: 'short', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' });
const fmtDur = (mins: number) => {
  if (mins < 60) return `${Math.round(mins)}m`;
  if (mins < 1440) return `${Math.floor(mins / 60)}h ${Math.round(mins % 60)}m`;
  return `${Math.floor(mins / 1440)}d ${Math.floor((mins % 1440) / 60)}h`;
};

function Pill({ tone, children, className }: { tone: 'green' | 'red' | 'amber' | 'blue' | 'gray' | 'violet'; children: ReactNode; className?: string }) {
  const tones = {
    green: 'bg-green-500/15 text-green-400 border-green-500/30',
    red: 'bg-red-500/15 text-red-400 border-red-500/30',
    amber: 'bg-amber-500/15 text-amber-400 border-amber-500/30',
    blue: 'bg-blue-500/15 text-blue-400 border-blue-500/30',
    violet: 'bg-violet-500/15 text-violet-300 border-violet-500/30',
    gray: 'bg-white/5 text-muted-foreground border-white/10',
  };
  return (
    <span className={cn('inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-semibold uppercase tracking-wide', tones[tone], className)}>
      {children}
    </span>
  );
}

const outcomeTone = (o: string) =>
  (({ executed: 'green', rejected: 'red', pending: 'amber', ignored: 'gray', noop: 'blue' }) as const)[o as 'executed'] ?? 'gray';
const actionTone = (a: string) =>
  (({ LONG: 'green', SHORT: 'red', CLOSE: 'amber', HOLD: 'blue', SETTINGS: 'violet' }) as const)[a as 'LONG'] ?? 'gray';

function Stat({ label, value, sub, tone }: { label: string; value: string; sub?: ReactNode; tone?: string }) {
  return (
    <div className="glass-card p-4 min-w-0">
      <div className="text-[11px] uppercase tracking-wider text-muted-foreground font-medium">{label}</div>
      <div className={cn('mt-1 text-xl font-bold tabular-nums truncate', tone)}>{value}</div>
      {sub && <div className="mt-0.5 text-xs text-muted-foreground tabular-nums truncate">{sub}</div>}
    </div>
  );
}

function Section({ title, icon, right, children, className }: { title: string; icon?: ReactNode; right?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <GlassCard className={cn('p-5 min-w-0', className)}>
      <div className="flex items-center justify-between gap-3 mb-4">
        <h2 className="flex items-center gap-2 text-sm font-semibold uppercase tracking-wider text-foreground/90">
          {icon}
          {title}
        </h2>
        {right}
      </div>
      {children}
    </GlassCard>
  );
}

const Empty = ({ children }: { children: ReactNode }) => (
  <div className="py-8 text-center text-sm text-muted-foreground">{children}</div>
);

function EquityChart({ snap }: { snap: DeskSnapshot }) {
  const data = useMemo(() => {
    const rows = new Map<number, { t: number; equity?: number; realized?: number }>();
    for (const p of snap.equity_curve) rows.set(p.t, { ...(rows.get(p.t) ?? { t: p.t }), equity: p.equity });
    for (const p of snap.realized_curve) rows.set(p.t, { ...(rows.get(p.t) ?? { t: p.t }), realized: p.equity });
    return [...rows.values()].sort((a, b) => a.t - b.t);
  }, [snap.equity_curve, snap.realized_curve]);
  const vals = data.flatMap((d) => [d.equity, d.realized]).filter((v): v is number => v !== undefined);
  vals.push(snap.account.initial_equity);
  const lo = Math.min(...vals);
  const hi = Math.max(...vals);
  const pad = Math.max((hi - lo) * 0.15, snap.account.initial_equity * 0.002);
  const up = snap.account.equity >= snap.account.initial_equity;
  if (data.length < 2) return <Empty>Equity curve appears after the desk has written a few cycles.</Empty>;
  return (
    <div className="h-72">
      <ResponsiveContainer width="100%" height="100%">
        <ComposedChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
          <defs>
            <linearGradient id="eqFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={up ? '#22c55e' : '#ef4444'} stopOpacity={0.35} />
              <stop offset="100%" stopColor={up ? '#22c55e' : '#ef4444'} stopOpacity={0} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" stroke="rgba(255,255,255,0.05)" />
          <XAxis
            dataKey="t"
            type="number"
            scale="time"
            domain={['dataMin', 'dataMax']}
            tickFormatter={(t) => new Date(t).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}
            stroke="#71717a"
            fontSize={11}
            minTickGap={40}
          />
          <YAxis
            domain={[lo - pad, hi + pad]}
            tickFormatter={(v) => `$${Number(v).toFixed(0)}`}
            stroke="#71717a"
            fontSize={11}
            width={60}
          />
          <Tooltip
            contentStyle={{ background: '#12121a', border: '1px solid rgba(255,255,255,0.1)', borderRadius: 8, fontSize: 12 }}
            labelFormatter={(t) => fmtTime(Number(t))}
            formatter={(v, name) => [usd(Number(v)), name === 'equity' ? 'Equity (mark-to-market)' : 'Realized equity']}
          />
          <Legend
            wrapperStyle={{ fontSize: 12 }}
            formatter={(v) => (v === 'equity' ? 'Equity (mark-to-market)' : 'Realized (closed trades)')}
          />
          <ReferenceLine y={snap.account.initial_equity} stroke="#71717a" strokeDasharray="4 4" />
          <Area type="monotone" dataKey="equity" stroke={up ? '#22c55e' : '#ef4444'} strokeWidth={2} fill="url(#eqFill)" connectNulls isAnimationActive={false} dot={false} />
          <Line type="stepAfter" dataKey="realized" stroke="#8b5cf6" strokeWidth={1.5} strokeDasharray="5 3" connectNulls isAnimationActive={false} dot={false} />
        </ComposedChart>
      </ResponsiveContainer>
    </div>
  );
}

const th = 'px-3 py-2 text-left text-[11px] font-semibold uppercase tracking-wider text-muted-foreground whitespace-nowrap';
const td = 'px-3 py-2 whitespace-nowrap tabular-nums';

function ResultsFeed({ results, counts }: { results: DeskResult[]; counts: Record<string, number> }) {
  const [filter, setFilter] = useState('all');
  const shown = filter === 'all' ? results : results.filter((r) => r.outcome === filter);
  const tabs = ['all', 'executed', 'rejected', 'pending', 'noop', 'ignored'].filter((t) => t === 'all' || counts[t]);
  return (
    <>
      <div className="flex flex-wrap gap-1.5 mb-3">
        {tabs.map((t) => (
          <button
            key={t}
            onClick={() => setFilter(t)}
            className={cn(
              'rounded-md px-2.5 py-1 text-xs font-medium border transition-colors',
              filter === t ? 'bg-primary/20 border-primary/40 text-primary' : 'border-white/10 text-muted-foreground hover:text-foreground'
            )}
          >
            {t} {t === 'all' ? results.length : counts[t]}
          </button>
        ))}
      </div>
      {shown.length === 0 ? (
        <Empty>No results yet.</Empty>
      ) : (
        <div className="max-h-[420px] overflow-y-auto pr-1 space-y-2">
          {shown.map((r, i) => (
            <div key={`${r.at}-${r.symbol}-${i}`} className={cn('rounded-lg border p-3', r.outcome === 'rejected' ? 'border-red-500/25 bg-red-500/5' : 'border-white/5 bg-white/[0.02]')}>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <Pill tone={outcomeTone(r.outcome)}>{r.outcome}</Pill>
                <Pill tone={actionTone(r.action)}>{r.action}</Pill>
                {r.symbol && <span className="font-semibold text-foreground">{r.symbol}</span>}
                <span className="ml-auto text-muted-foreground tabular-nums" title={r.at}>{fmtTime(r.at)}</span>
              </div>
              <div className="mt-1.5 text-sm text-foreground/85 break-words">{r.reason || '—'}</div>
              {(r.notional || r.entry) && (
                <div className="mt-1 text-xs text-muted-foreground tabular-nums">
                  {r.entry ? `entry ${price(r.entry)} ` : ''}
                  {r.stop ? `· SL ${price(r.stop)} ` : ''}
                  {r.take ? `· TP ${price(r.take)} ` : ''}
                  {r.notional ? `· notional ${usd(r.notional)} ` : ''}
                  {r.leverage ? `· ${r.leverage}x` : ''}
                </div>
              )}
              <div className="mt-1 text-[11px] text-muted-foreground/70 font-mono">req {r.request_id || '—'}</div>
            </div>
          ))}
        </div>
      )}
    </>
  );
}

export default function GrokDesk() {
  const [snap, setSnap] = useState<DeskSnapshot | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [lastOk, setLastOk] = useState<number>(0);
  const [paused, setPaused] = useState(false);
  const [now, setNow] = useState(() => Date.now());
  const timer = useRef<number | undefined>(undefined);

  const load = useCallback(async () => {
    try {
      const s = await fetchDeskSnapshot();
      setSnap(s);
      setError(null);
      setLastOk(Date.now());
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => {
    if (paused) return;
    let stop = false;
    const tick = async () => {
      if (!document.hidden) await load();
      if (!stop) timer.current = window.setTimeout(tick, POLL_MS);
    };
    tick();
    return () => {
      stop = true;
      window.clearTimeout(timer.current);
    };
  }, [paused, load]);

  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);

  useEffect(() => {
    document.title = snap ? `${usd(snap.account.equity)} · ${snap.desk} desk` : 'Grok desk';
  }, [snap]);

  if (!snap) {
    return (
      <div className="min-h-screen bg-background grid-bg flex items-center justify-center p-6">
        <GlassCard className="max-w-lg text-center">
          <Radio className="mx-auto h-10 w-10 text-primary animate-pulse" />
          <h1 className="mt-3 text-lg font-semibold">Connecting to the grok desk…</h1>
          {error && (
            <p className="mt-3 text-sm text-red-400 break-words">
              {error}
              <br />
              <span className="text-muted-foreground">Is <code>grokdesk serve</code> running? See ops/grok-desk/README.md.</span>
            </p>
          )}
        </GlassCard>
      </div>
    );
  }

  const { account: a, status: s } = snap;
  const pollAge = lastOk ? (now - lastOk) / 1000 : NaN;
  const cycleAge = secsSince(s.last_cycle, now);
  const state = s.killed ? 'killed' : s.halted ? 'halted' : s.desk_stale ? 'stale' : 'running';
  const stateTone = ({ killed: 'red', halted: 'amber', stale: 'amber', running: 'green' } as const)[state];
  const dec = snap.latest_decision;
  const settingsEntries = Object.entries(snap.settings);

  return (
    <div className="min-h-screen bg-background grid-bg">
      <div className="mx-auto max-w-[1600px] px-4 py-5 md:px-6 space-y-4">
        <header className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-3 mr-auto">
            <div className="rounded-xl bg-primary/15 p-2.5 text-primary">
              <Activity className="h-6 w-6" />
            </div>
            <div>
              <h1 className="text-xl font-bold leading-tight">
                {snap.desk} paper desk <span className="text-muted-foreground font-normal">· USDT-M futures</span>
              </h1>
              <div className="text-xs text-muted-foreground font-mono truncate max-w-[60vw]" title={snap.ops_dir}>{snap.ops_dir}</div>
            </div>
          </div>
          <Pill tone="violet">Paper only</Pill>
          <Pill tone="gray"><Eye className="h-3 w-3" /> Read-only</Pill>
          <Pill tone={stateTone}>
            <span className={cn('h-1.5 w-1.5 rounded-full', state === 'running' ? 'bg-green-400 animate-pulse' : 'bg-current')} />
            {state}
          </Pill>
          <div className="text-xs text-muted-foreground tabular-nums text-right leading-tight">
            <div className={cn(error && 'text-red-400')}>
              {error ? `API error · last ok ${ago(pollAge)}` : `refreshed ${ago(pollAge)}`}
            </div>
            <div>cycle #{s.cycles} · {ago(cycleAge)}</div>
          </div>
          <button
            onClick={() => setPaused((p) => !p)}
            className="inline-flex items-center gap-1.5 rounded-md border border-white/10 px-2.5 py-1.5 text-xs text-muted-foreground hover:text-foreground"
            title="Pause or resume auto-refresh in this browser tab"
          >
            {paused ? <Play className="h-3.5 w-3.5" /> : <Pause className="h-3.5 w-3.5" />}
            {paused ? 'Resume' : 'Pause'}
          </button>
        </header>

        {s.killed && (
          <div className="flex items-start gap-3 rounded-xl border border-red-500/40 bg-red-500/10 p-4 text-sm">
            <Ban className="h-5 w-5 text-red-400 shrink-0" />
            <div>
              <div className="font-semibold text-red-300">Kill switch active: the desk refuses new entries.</div>
              <div className="text-red-200/80">
                {s.kill_reason || 'no reason recorded'} · {s.kill_file ? 'kill file present' : ''}{s.kill_file && s.kill_ledger ? ' · ' : ''}{s.kill_ledger ? 'ledger latch set' : ''}
              </div>
            </div>
          </div>
        )}
        {s.halted && (
          <div className="flex items-start gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 text-sm">
            <ShieldAlert className="h-5 w-5 text-amber-400 shrink-0" />
            <div>
              <div className="font-semibold text-amber-300">Entries halted until {s.halted_until && fmtTime(s.halted_until)}</div>
              <div className="text-amber-200/80">{s.halt_reason}</div>
            </div>
          </div>
        )}
        {(s.desk_stale || s.last_cycle_error || s.ledger !== 'ok') && (
          <div className="flex items-start gap-3 rounded-xl border border-amber-500/30 bg-amber-500/5 p-3 text-sm text-amber-200/90">
            <AlertTriangle className="h-4 w-4 text-amber-400 shrink-0 mt-0.5" />
            <div className="space-y-0.5">
              {s.desk_stale && <div>No desk cycle for {ago(cycleAge).replace(' ago', '')} (expected every {s.cycle_minutes}m). Is <code>grokdesk run</code> up?</div>}
              {s.last_cycle_error && <div>Last cycle error: {s.last_cycle_error}</div>}
              {s.ledger !== 'ok' && <div>Ledger {s.ledger}{s.ledger_error ? `: ${s.ledger_error}` : ' (no trades recorded yet)'}</div>}
            </div>
          </div>
        )}

        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
          <Stat label="Equity" value={usd(a.equity)} tone={pnlClass(a.net_pnl)} sub={`start ${usd(a.initial_equity)} · peak ${usd(a.peak_equity)}`} />
          <Stat label="Net PnL" value={usd(a.net_pnl, true)} tone={pnlClass(a.net_pnl)} sub={pct(a.net_pnl_pct)} />
          <Stat label="Realized PnL" value={usd(a.realized_pnl, true)} tone={pnlClass(a.realized_pnl)} sub={`${a.closed_trades} closed · ${a.wins}W/${a.losses}L${a.closed_trades ? ` · ${a.win_rate_pct.toFixed(0)}%` : ''}`} />
          <Stat label="Unrealized PnL" value={usd(a.unrealized_pnl, true)} tone={pnlClass(a.unrealized_pnl)} sub={`${a.open_positions} open · margin ${usd(a.margin_used)}`} />
          <Stat label="Cash" value={usd(a.cash)} sub={`day ${usd(a.day_pnl, true)} (${pct(a.day_pnl_pct)})`} />
          <Stat label="Fees paid" value={usd(a.fees_paid)} tone={a.fees_paid ? 'text-red-300' : undefined} />
          <Stat label="Funding paid" value={usd(a.funding_paid)} tone={pnlClass(-a.funding_paid)} sub={a.funding_paid < 0 ? 'net received' : undefined} />
          <Stat label="Drawdown" value={pct(a.drawdown_pct, false)} tone={a.drawdown_pct > 0 ? 'text-amber-400' : undefined} sub={`kill at ${snap.hard_caps.max_drawdown_pct}%`} />
          <Stat label="Day PnL" value={pct(a.day_pnl_pct)} tone={pnlClass(a.day_pnl)} sub={`halt at -${snap.hard_caps.daily_loss_pct}%`} />
          <Stat label="Marks" value={snap.marks.enabled ? (snap.marks.at ? `live · ${snap.marks.source ?? ''}` : a.open_positions ? 'loading' : 'idle (flat)') : 'ledger'}
            tone={snap.marks.error ? 'text-amber-400' : undefined}
            sub={snap.marks.error ? snap.marks.error : snap.marks.at ? ago(secsSince(snap.marks.at, now)) : 'fetched only with open positions'} />
        </div>

        <Section title="Equity curve" icon={<Wallet className="h-4 w-4 text-primary" />}
          right={<span className="text-xs text-muted-foreground">per cycle (requests archive) + live samples</span>}>
          <EquityChart snap={snap} />
        </Section>

        <Section title={`Open positions (${snap.positions.length})`} icon={<Radio className="h-4 w-4 text-green-400" />}>
          {snap.positions.length === 0 ? (
            <Empty>Flat. No open positions.</Empty>
          ) : (
            <div className="overflow-x-auto -mx-2">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-white/5">
                    {['Symbol', 'Side', 'Lev', 'Qty', 'Entry', 'Mark', 'uPnL', 'ROE', 'SL', 'TP', 'Liq', 'To SL', 'Held', 'Conf', 'Reason'].map((h) => (
                      <th key={h} className={th}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {snap.positions.map((p) => (
                    <tr key={p.symbol} className="border-b border-white/5 last:border-0 hover:bg-white/[0.02]">
                      <td className={cn(td, 'font-semibold')}>{p.symbol}</td>
                      <td className={td}><Pill tone={p.side === 'long' ? 'green' : 'red'}>{p.side}</Pill></td>
                      <td className={td}>{p.leverage}x</td>
                      <td className={td}>{p.qty.toPrecision(6)}</td>
                      <td className={td}>{price(p.entry)}</td>
                      <td className={td}>
                        <span className="inline-flex items-center gap-1.5">
                          <span className={cn('h-1.5 w-1.5 rounded-full', p.mark_source === 'live' ? 'bg-green-400 animate-pulse' : 'bg-zinc-500')} title={p.mark_source === 'live' ? 'live public mark' : 'ledger mark from last cycle'} />
                          {price(p.mark)}
                        </span>
                      </td>
                      <td className={cn(td, 'font-semibold', pnlClass(p.unrealized_pnl))}>{usd(p.unrealized_pnl, true)}</td>
                      <td className={cn(td, pnlClass(p.roe_pct))}>{pct(p.roe_pct)}</td>
                      <td className={cn(td, 'text-red-300/90')}>{price(p.stop)}{p.trailing && <span className="ml-1 text-[10px] text-violet-300">trail</span>}</td>
                      <td className={cn(td, 'text-green-300/90')}>{price(p.take)}</td>
                      <td className={cn(td, 'text-muted-foreground')}>{price(p.liquidation)}</td>
                      <td className={td}>{p.stop_distance_pct !== undefined ? pct(p.stop_distance_pct, false) : '—'}</td>
                      <td className={td}>{fmtDur(p.held_mins)}</td>
                      <td className={td}>{p.confidence || '—'}</td>
                      <td className="px-3 py-2 text-xs text-muted-foreground max-w-[320px] truncate" title={p.reason}>{p.reason || '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {snap.pending_entries.length > 0 && (
            <div className="mt-4 border-t border-white/5 pt-3">
              <div className="text-xs font-semibold uppercase tracking-wider text-amber-400 mb-2">Pending entries (signal confirmation)</div>
              {snap.pending_entries.map((p) => (
                <div key={p.key} className="flex flex-wrap items-center gap-2 text-sm py-1">
                  <Pill tone={actionTone(p.decision.action)}>{p.decision.action}</Pill>
                  <span className="font-semibold">{p.decision.symbol}</span>
                  <span className="text-muted-foreground tabular-nums">ref {price(p.ref_price)} · conf {p.decision.confidence} · executes {fmtTime(p.execute_at_ms)}</span>
                </div>
              ))}
            </div>
          )}
        </Section>

        <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
          <Section title="Latest decision" icon={<FileText className="h-4 w-4 text-primary" />}
            right={dec.file && (
              <div className="flex gap-1.5">
                <Pill tone={dec.consumed ? 'green' : 'amber'}>{dec.consumed ? 'consumed' : 'not yet read'}</Pill>
                {dec.expired && <Pill tone="gray">expired</Pill>}
                <Pill tone={dec.for_latest_request ? 'blue' : 'gray'}>{dec.for_latest_request ? 'latest request' : 'older request'}</Pill>
              </div>
            )}>
            {dec.error && <div className="text-sm text-red-400 mb-2">{dec.error}</div>}
            {!dec.file ? (
              <Empty>No decisions/latest.json yet.</Empty>
            ) : (
              <div className="space-y-3">
                <div className="grid grid-cols-3 gap-2 text-xs text-muted-foreground">
                  <div>request <div className="font-mono text-foreground/90">{dec.file.request_id}</div></div>
                  <div>decided <div className="text-foreground/90">{fmtTime(dec.file.decided_at)}</div></div>
                  <div>expires <div className="text-foreground/90">{fmtTime(dec.file.expires_at)}</div></div>
                </div>
                {dec.file.decisions.map((d, i) => (
                  <div key={i} className="rounded-lg border border-white/5 bg-white/[0.02] p-3">
                    <div className="flex flex-wrap items-center gap-2 text-sm">
                      <Pill tone={actionTone(d.action)}>{d.action}</Pill>
                      <span className="font-semibold">{d.symbol}</span>
                      {d.confidence > 0 && <span className="text-xs text-muted-foreground">conf {d.confidence}</span>}
                      {d.leverage ? <span className="text-xs text-muted-foreground">{d.leverage}x</span> : null}
                      {d.size_pct ? <span className="text-xs text-muted-foreground">size {d.size_pct}%</span> : null}
                      {(d.sl_pct || d.sl) && <span className="text-xs text-red-300/80">SL {d.sl_pct ? `${d.sl_pct}%` : price(d.sl!)}</span>}
                      {(d.tp_pct || d.tp) && <span className="text-xs text-green-300/80">TP {d.tp_pct ? `${d.tp_pct}%` : price(d.tp!)}</span>}
                      {d.trailing && <span className="text-xs text-violet-300">trail {d.trailing.activate_pct}%/{d.trailing.distance_pct}%</span>}
                    </div>
                    {d.reason && <div className="mt-1.5 text-sm text-foreground/80 break-words">{d.reason}</div>}
                  </div>
                ))}
                {dec.file.note && <div className="text-sm text-muted-foreground">Note: {dec.file.note}</div>}
                {dec.file.settings && Object.keys(dec.file.settings).length > 0 && (
                  <div className="text-xs text-muted-foreground">settings change: <code className="text-violet-300">{JSON.stringify(dec.file.settings)}</code></div>
                )}
              </div>
            )}
          </Section>

          <Section title="Decision results" icon={<Activity className="h-4 w-4 text-primary" />}
            right={<span className="text-xs text-muted-foreground">results/log.jsonl · newest first</span>}>
            <ResultsFeed results={snap.results} counts={snap.result_counts} />
          </Section>
        </div>

        <Section title={`Closed trades (${a.closed_trades})`} icon={<Clock className="h-4 w-4 text-primary" />}>
          {snap.trades.length === 0 ? (
            <Empty>No closed trades yet.</Empty>
          ) : (
            <div className="overflow-x-auto -mx-2 max-h-[460px] overflow-y-auto">
              <table className="w-full text-sm">
                <thead className="sticky top-0 bg-[#12121a]">
                  <tr className="border-b border-white/5">
                    {['Closed', 'Symbol', 'Side', 'Qty', 'Entry', 'Exit', 'Net PnL', 'Fees', 'Funding', 'Held', 'Exit reason'].map((h) => (
                      <th key={h} className={th}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {snap.trades.map((t, i) => (
                    <tr key={`${t.symbol}-${t.close_time}-${i}`} className="border-b border-white/5 last:border-0 hover:bg-white/[0.02]">
                      <td className={cn(td, 'text-muted-foreground')}>{fmtTime(t.close_time)}</td>
                      <td className={cn(td, 'font-semibold')}>{t.symbol}</td>
                      <td className={td}><Pill tone={t.side === 'long' ? 'green' : 'red'}>{t.side}</Pill></td>
                      <td className={td}>{t.qty.toPrecision(6)}</td>
                      <td className={td}>{price(t.entry)}</td>
                      <td className={td}>{price(t.exit)}</td>
                      <td className={cn(td, 'font-semibold', pnlClass(t.net_pnl))}>{usd(t.net_pnl, true)}</td>
                      <td className={cn(td, 'text-muted-foreground')}>{usd(t.fees)}</td>
                      <td className={cn(td, 'text-muted-foreground')}>{usd(t.funding)}</td>
                      <td className={td}>{fmtDur((t.close_time - t.open_time) / 60000)}</td>
                      <td className={td}><Pill tone={t.net_pnl > 0 ? 'green' : t.reason === 'liquidation' || t.reason === 'kill_switch' ? 'red' : 'gray'}>{t.reason}</Pill></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Section>

        <div className="grid grid-cols-1 xl:grid-cols-3 gap-4">
          <Section title="Active strategy" icon={<FileText className="h-4 w-4 text-violet-400" />} className="xl:col-span-2">
            <div className="space-y-3 text-sm">
              {(snap.latest_request?.custom_prompt || snap.strategy.custom_prompt) && (
                <div className="max-h-48 overflow-y-auto rounded-lg border border-violet-500/20 bg-violet-500/5 p-3 text-xs leading-relaxed text-foreground/85 whitespace-pre-wrap break-words">
                  {snap.latest_request?.custom_prompt || snap.strategy.custom_prompt}
                </div>
              )}
              {snap.latest_request?.rule_engine != null && (
                <details className="rounded-lg border border-white/5 bg-white/[0.02] p-3">
                  <summary className="cursor-pointer text-xs font-semibold uppercase tracking-wider text-muted-foreground">Rule engine</summary>
                  <pre className="mt-2 overflow-x-auto text-xs text-foreground/80">{JSON.stringify(snap.latest_request.rule_engine, null, 2)}</pre>
                </details>
              )}
              <div className="grid grid-cols-2 md:grid-cols-4 gap-2 text-xs">
                <KV k="Strategy file" v={snap.strategy.file?.split('/').pop() || '—'} />
                <KV k="Timeframe" v={[snap.strategy.primary_timeframe, snap.strategy.confirmation_timeframe].filter(Boolean).join(' / ') || '5m / 15m'} />
                <KV k="Fees / slippage" v={`${snap.strategy.fee_bps} / ${snap.strategy.slippage_bps} bps`} />
                <KV k="Decision TTL" v={`${snap.strategy.decision_ttl_mins}m (accept ${snap.strategy.accept_prev_requests} prev)`} />
              </div>
              <div>
                <div className="text-xs text-muted-foreground mb-1">
                  Scanner {snap.strategy.scanner_enabled ? `· refreshed ${ago(snap.strategy.scanner_age_sec)}` : '(disabled)'}
                  {snap.strategy.scanner_error && <span className="text-amber-400"> · {snap.strategy.scanner_error}</span>}
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {snap.strategy.scanner_selected.map((x) => <Pill key={x} tone="blue" className="normal-case">{x}</Pill>)}
                  {snap.strategy.seeds.filter((x) => !snap.strategy.scanner_selected.includes(x)).map((x) => <Pill key={x} tone="gray" className="normal-case">{x} seed</Pill>)}
                </div>
              </div>
              {snap.latest_request && (
                <div className="text-xs text-muted-foreground">
                  Latest request <span className="font-mono text-foreground/80">{snap.latest_request.request_id}</span> · {snap.latest_request.symbols.length} symbols · expires {fmtTime(snap.latest_request.expires_at)}
                </div>
              )}
              <details>
                <summary className="cursor-pointer text-xs font-semibold uppercase tracking-wider text-muted-foreground">All settings ({settingsEntries.length}) and hard caps</summary>
                <div className="mt-2 grid grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-x-4 gap-y-1 text-xs">
                  {settingsEntries.map(([k, v]) => (
                    <div key={k} className="flex justify-between gap-2 border-b border-white/5 py-0.5">
                      <span className="text-muted-foreground truncate" title={k}>{k}</span>
                      <span className={cn('tabular-nums', v === true && 'text-green-400', v === false && 'text-zinc-500')}>{String(v)}</span>
                    </div>
                  ))}
                </div>
                <div className="mt-3 text-xs font-semibold uppercase tracking-wider text-muted-foreground">Hard caps</div>
                <div className="mt-1 grid grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-x-4 gap-y-1 text-xs">
                  {Object.entries(snap.hard_caps).map(([k, v]) => (
                    <div key={k} className="flex justify-between gap-2 border-b border-white/5 py-0.5">
                      <span className="text-muted-foreground truncate">{k}</span>
                      <span className="tabular-nums">{v}</span>
                    </div>
                  ))}
                </div>
              </details>
            </div>
          </Section>

          <Section title="Risk settings & data freshness" icon={<ShieldAlert className="h-4 w-4 text-amber-400" />}>
            <div className="grid grid-cols-2 gap-2 text-xs mb-4">
              <KV k="Max positions" v={String(snap.settings.max_positions)} />
              <KV k="Max leverage" v={`${snap.settings.max_leverage}x`} />
              <KV k="Max position" v={`${snap.settings.max_position_pct}%`} />
              <KV k="Risk / trade" v={`${snap.settings.max_risk_per_trade_pct}%`} />
              <KV k="Min confidence" v={String(snap.settings.min_confidence)} />
              <KV k="Min R:R" v={String(snap.settings.min_risk_reward)} />
              <KV k="SL range" v={`${snap.settings.min_sl_pct}–${snap.settings.max_sl_pct}%`} />
              <KV k="Emergency min" v={snap.settings.emergency_shutdown ? usd(Number(snap.settings.emergency_min_balance)) : 'off'} />
            </div>
            <table className="w-full text-xs">
              <tbody>
                {Object.entries(snap.files).sort(([x], [y]) => x.localeCompare(y)).map(([k, f]) => (
                  <tr key={k} className="border-b border-white/5 last:border-0">
                    <td className="py-1 pr-2 text-muted-foreground" title={f.path}>{k.replace('_', ' ')}</td>
                    <td className={cn('py-1 text-right tabular-nums', !f.exists && 'text-zinc-500', f.exists && k === 'kill' && 'text-red-400')}>
                      {f.exists ? ago(secsSince(f.mod_time, now)) : k === 'kill' ? 'absent (ok)' : 'missing'}
                    </td>
                  </tr>
                ))}
                <tr>
                  <td className="py-1 pr-2 text-muted-foreground">ledger saved</td>
                  <td className="py-1 text-right tabular-nums">{s.ledger_updated_at ? ago(secsSince(s.ledger_updated_at, now)) : '—'}</td>
                </tr>
              </tbody>
            </table>
            <div className="mt-3 text-[11px] text-muted-foreground/70">Server snapshot {fmtTime(snap.generated_at)} · polling every {POLL_MS / 1000}s</div>
          </Section>
        </div>
      </div>
    </div>
  );
}

function KV({ k, v }: { k: string; v: string }) {
  return (
    <div className="rounded-md border border-white/5 bg-white/[0.02] px-2.5 py-1.5 min-w-0">
      <div className="text-muted-foreground truncate">{k}</div>
      <div className="font-medium text-foreground/90 tabular-nums truncate" title={v}>{v}</div>
    </div>
  );
}
