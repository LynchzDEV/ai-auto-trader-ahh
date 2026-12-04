// shadcn/ui-style primitives (cn + variants), trimmed to what the desk UI uses.
import { cva, type VariantProps } from 'class-variance-authority'
import { motion } from 'motion/react'
import { cn } from '@/lib/utils'

export function Card({ className, ...p }: React.ComponentProps<'div'>) {
  return <div className={cn('rounded-2xl border border-white/[0.06] bg-zinc-900/50', className)} {...p} />
}

const badge = cva('inline-flex items-center rounded-md px-1.5 py-0.5 text-[11px] font-medium', {
  variants: { tone: { neutral: 'bg-white/5 text-zinc-400', warn: 'bg-amber-400/10 text-amber-300', bad: 'bg-red-400/10 text-red-300' } },
  defaultVariants: { tone: 'neutral' },
})
export function Badge({ className, tone, ...p }: React.ComponentProps<'span'> & VariantProps<typeof badge>) {
  return <span className={cn(badge({ tone }), className)} {...p} />
}

/** Segmented control (shadcn Tabs look) with a sliding motion indicator. */
export function Segmented<T extends string>({ value, options, onChange, id, className }: { value: T; options: { v: T; label: string }[]; onChange: (v: T) => void; id: string; className?: string }) {
  return (
    <div className={cn('inline-flex rounded-xl bg-white/[0.04] p-1', className)} role="tablist">
      {options.map((o) => (
        <button key={o.v} role="tab" aria-selected={value === o.v} onClick={() => onChange(o.v)}
          className={cn('relative min-h-9 min-w-11 rounded-lg px-3 text-[13px] font-medium transition-colors', value === o.v ? 'text-zinc-50' : 'text-zinc-500 active:text-zinc-300')}>
          {value === o.v && <motion.span layoutId={'seg-' + id} className="absolute inset-0 rounded-lg bg-white/10" transition={{ type: 'spring', bounce: 0.15, duration: 0.35 }} />}
          <span className="relative">{o.label}</span>
        </button>
      ))}
    </div>
  )
}

export function Dot({ live, color, className }: { live: boolean; color?: string; className?: string }) {
  return (
    <span className={cn('relative inline-flex size-2 shrink-0', className)}>
      {live && <span className="absolute inset-0 animate-ping rounded-full opacity-40" style={{ background: color || '#34d399' }} />}
      <span className={cn('relative inline-flex size-2 rounded-full', !live && 'ring-1 ring-zinc-500')} style={{ background: live ? color || '#34d399' : 'transparent' }} />
    </span>
  )
}

export function Progress({ pct, color }: { pct: number | null; color?: string }) {
  const w = Math.max(0, Math.min(100, pct || 0))
  return (
    <div className="h-1.5 w-full overflow-hidden rounded-full bg-white/[0.06]">
      <motion.div className="h-full rounded-full" style={{ background: color || '#8b9dff' }} initial={{ width: 0 }} animate={{ width: w + '%' }} transition={{ duration: 0.6, ease: 'easeOut' }} />
    </div>
  )
}

export function SectionTitle({ children, right }: { children: React.ReactNode; right?: React.ReactNode }) {
  return (
    <div className="mb-2 mt-7 flex items-end justify-between gap-3 px-1">
      <h2 className="text-[13px] font-semibold uppercase tracking-wider text-zinc-500">{children}</h2>
      {right}
    </div>
  )
}
