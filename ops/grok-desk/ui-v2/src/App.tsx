import { useEffect, useState } from 'react'
import { LayoutGroup, MotionConfig, motion } from 'motion/react'
import { History, LayoutGrid, LineChart, Workflow } from 'lucide-react'
import { DeskDetail, DeskSwitcher } from '@/components/DeskDetail'
import { Overview, useRanked } from '@/components/Overview'
import { Versions } from '@/components/Versions'
import { SignalRouter } from '@/components/SignalRouter'
import { Spotlight } from '@/components/ui/spotlight'
import { Dot, Segmented } from '@/components/ui/primitives'
import { ago, longName, useSnapshot, type Snapshot } from '@/lib/data'
import { go, onLink, useMedia, useRoute, type Route } from '@/lib/router'
import { cn } from '@/lib/utils'

// Two panes on foldables (viewport segments), landscape phones, tablets and desktop.
const DUAL = '(horizontal-viewport-segments: 2), (min-width: 700px), (orientation: landscape) and (min-width: 560px)'

function Freshness({ snap, now, err }: { snap: Snapshot | null; now: number; err: string }) {
  const t = Date.parse(snap?.pushed_at || '')
  const live = !!t && now - t < 15 * 60e3 && !err
  return (
    <span className="flex items-center gap-1.5 text-[12px] text-zinc-500" title={err || 'snapshot age'}>
      <Dot live={live} />{err ? 'offline' : t ? ago(now - t) : '…'}
    </span>
  )
}

function TabBar({ route, deskId }: { route: Route; deskId: string }) {
  const tabs = [
    { k: 'all', href: '/grokdesk/all', label: 'Overview', Icon: LayoutGrid },
    { k: 'desk', href: '/grokdesk/' + encodeURIComponent(deskId), label: 'Desks', Icon: LineChart },
    { k: 'versions', href: '/grokdesk/versions', label: 'Versions', Icon: History },
    { k: 'router', href: '/grokdesk/router', label: 'Router', Icon: Workflow },
  ]
  return (
    <nav className="pb-safe fixed inset-x-0 bottom-0 z-40 border-t border-white/[0.06] bg-zinc-950/80 backdrop-blur-xl">
      <div className="mx-auto flex max-w-lg">
        {tabs.map(({ k, href, label, Icon }) => {
          const on = route.page === k
          return (
            <a key={k} href={href} onClick={onLink} aria-current={on ? 'page' : undefined} className="relative flex min-h-[60px] flex-1 flex-col items-center justify-center gap-1">
              {on && <motion.span layoutId="tab-pill" className="absolute top-1.5 h-8 w-14 rounded-full bg-white/[0.08]" transition={{ type: 'spring', bounce: 0.2, duration: 0.4 }} />}
              <Icon className={cn('relative size-[22px]', on ? 'text-zinc-50' : 'text-zinc-500')} strokeWidth={on ? 2.2 : 1.8} />
              <span className={cn('relative text-[11px] font-medium', on ? 'text-zinc-100' : 'text-zinc-500')}>{label}</span>
            </a>
          )
        })}
      </div>
    </nav>
  )
}

function Loading({ err }: { err: string }) {
  return <div className="py-24 text-center text-sm text-zinc-500">{err ? 'Could not load the snapshot (' + err + ').' : 'Loading desks…'}</div>
}

export default function App() {
  const route = useRoute()
  const { snap, err, now } = useSnapshot()
  const dual = useMedia(DUAL)
  const ranked = useRanked(snap || { desks: [] })
  const [lastDesk, setLastDesk] = useState('')
  useEffect(() => { if (route.page === 'desk') setLastDesk(route.id) }, [route])
  const deskId = route.page === 'desk' ? route.id : lastDesk || ranked[0]?.id || 'main'
  useEffect(() => {
    const d = snap?.desks.find((x) => x.id === deskId)
    document.title = route.page === 'router' ? 'Signal router · Paper desks' : route.page === 'versions' ? 'Versions · Paper desks' : route.page === 'desk' && d ? longName(d) + ' · Paper desks' : 'Paper desks'
  }, [route, snap, deskId])
  useEffect(() => {
    if (route.page === 'versions' && location.hash && snap) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView()
  }, [route, snap])

  const tree = dual ? 'dual' : 'phone'
  if (route.page === 'router') return (<><SignalRouter />{!dual && <TabBar route={route} deskId={deskId} />}</>)
  if (dual && route.page === 'all') {
    // Overview: full width so the main table is readable at a glance (desk pages keep the two-pane layout).
    return (
      <MotionConfig reducedMotion="user">
      <div className="min-h-dvh">
        <header className="header-aura sticky top-0 z-20 border-b border-white/[0.04] bg-zinc-950/80 px-6 py-3 backdrop-blur-xl">
          <div className="relative z-10 mx-auto flex max-w-[1500px] items-center justify-between gap-3">
            <span className="text-[15px] font-semibold tracking-tight">Paper desks · Overview</span>
            <Freshness snap={snap} now={now} err={err} />
          </div>
        </header>
        <main className="mx-auto max-w-[1500px] px-6 pb-10 pt-3">{snap ? <Overview snap={snap} now={now} /> : <Loading err={err} />}</main>
      </div>
      </MotionConfig>
    )
  }
  if (dual) {
    const right = route.page === 'versions' ? 'versions' : 'desk'
    return (
      <MotionConfig reducedMotion="user">
      <LayoutGroup id={tree}>
      <div className="panes">
        <aside className="pane relative border-r border-white/[0.06] px-safe pt-safe">
          <Spotlight className="-top-40 left-0 md:-top-20 md:left-40" fill="#8b9dff" />
          <header className="header-aura sticky top-0 z-20 -mx-4 flex items-center justify-between gap-3 bg-zinc-950/80 px-4 py-3 backdrop-blur-xl [&>*]:relative [&>*]:z-10">
            <span className="relative text-[15px] font-semibold tracking-tight">Paper desks</span>
            <Freshness snap={snap} now={now} err={err} />
          </header>
          <div className="relative z-10 pb-8">
            {snap ? <Overview snap={snap} now={now} dual activeId={right === 'desk' ? deskId : ''} /> : <Loading err={err} />}
          </div>
        </aside>
        <div className="pane-gap" />
        <main className="pane px-safe pt-safe">
          <header className="header-aura sticky top-0 z-20 -mx-4 flex items-center justify-between gap-3 bg-zinc-950/80 px-4 py-3 backdrop-blur-xl [&>*]:relative [&>*]:z-10">
            <Segmented id="dual-tabs" value={right} options={[{ v: 'desk', label: 'Desk' }, { v: 'versions', label: 'Versions' }, { v: 'router', label: 'Signal router' }]} onChange={(v) => go(v === 'versions' ? '/grokdesk/versions' : v === 'router' ? '/grokdesk/router' : '/grokdesk/' + encodeURIComponent(deskId))} />
            <span className="text-[12px] text-zinc-600">paper only · read-only</span>
          </header>
          <div className="mx-auto max-w-4xl pb-10">
            {!snap ? <Loading err={err} /> : right === 'versions' ? <Versions snap={snap} now={now} /> : <DeskDetail snap={snap} id={deskId} now={now} />}
          </div>
        </main>
      </div>
      </LayoutGroup>
      </MotionConfig>
    )
  }

  const title = route.page === 'versions' ? 'Versions' : route.page === 'desk' ? 'Desks' : route.page === 'missing' ? 'Not found' : 'Overview'
  return (
    <MotionConfig reducedMotion="user">
    <LayoutGroup id={tree}>
    <div className="min-h-dvh">
      <header className="header-aura pt-safe sticky top-0 z-30 border-b border-white/[0.04] bg-zinc-950/80 backdrop-blur-xl">
        <div className="px-safe relative z-10 flex h-12 items-center justify-between">
          <span className="text-[17px] font-semibold tracking-tight">{title}</span>
          <Freshness snap={snap} now={now} err={err} />
        </div>
        {route.page === 'desk' && snap && <div className="px-safe"><DeskSwitcher snap={snap} id={deskId} /></div>}
      </header>
      <main className="px-safe pb-tabbar pt-3">
        {!snap ? <Loading err={err} />
          : route.page === 'all' ? <Overview snap={snap} now={now} />
          : route.page === 'versions' ? <Versions snap={snap} now={now} />
          : route.page === 'desk' ? <DeskDetail snap={snap} id={deskId} now={now} />
          : <div className="py-24 text-center text-zinc-500">Nothing here. <a href="/grokdesk/all" onClick={onLink} className="underline">Overview</a></div>}
        {err && snap && <p className="pt-4 text-center text-[12px] text-zinc-500">Showing the last data; refresh failed ({err}).</p>}
      </main>
      <TabBar route={route} deskId={deskId} />
    </div>
    </LayoutGroup>
    </MotionConfig>
  )
}
