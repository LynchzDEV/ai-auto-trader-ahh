import { deskName, type Desk } from '@/lib/data'
import { cn } from '@/lib/utils'

/** Desk name that keeps a trailing "(wide)" / "(tight)" / "(3%)" tag visible even when the name itself has to truncate. */
export function DeskName({ d, className }: { d: Desk; className?: string }) {
  const full = deskName(d)
  const m = /^(.*\S)\s*(\([^()]*\))$/.exec(full)
  const base = m ? m[1] : full, tag = m ? m[2] : ''
  return (
    <span className={cn('inline-flex min-w-0 items-baseline gap-1', className)} title={full}>
      <span className="truncate">{base}</span>
      {tag && <span className="shrink-0">{tag}</span>}
    </span>
  )
}
