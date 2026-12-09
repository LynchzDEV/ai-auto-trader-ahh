import { deskName, liveModeOf, type Desk } from '@/lib/data'
import { cn } from '@/lib/utils'

/** Desk name that keeps a trailing "(wide)" / "(tight)" / "(3%)" tag visible even when the name itself has to truncate. */
export function DeskName({ d, className, badgeShown }: { d: Desk; className?: string; badgeShown?: boolean }) {
  const full = deskName(d)
  const m = /^(.*\S)\s*(\([^()]*\))$/.exec(full)
  let base = m ? m[1] : full, tag = m ? m[2] : ''
  // live-c's label ends in "(LIVE)" and a LIVE badge sits next to it: drop the tag where that badge is shown.
  const mode = liveModeOf(d)
  if (badgeShown && tag && mode && tag.slice(1, -1).trim().toUpperCase() === mode.trim().toUpperCase()) tag = ''
  return (
    <span className={cn('inline-flex min-w-0 items-baseline gap-1', className)} title={full}>
      <span className="truncate">{base}</span>
      {tag && <span className="shrink-0">{tag}</span>}
    </span>
  )
}
