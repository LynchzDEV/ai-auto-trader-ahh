import { useEffect, useState } from 'react'

export type Route = { page: 'all' } | { page: 'versions' } | { page: 'router' } | { page: 'desk'; id: string } | { page: 'missing' }

export function parse(path: string): Route {
  const p = path.replace(/\/+$/, '') || '/'
  if (p === '/' || p === '/grokdesk/all') return { page: 'all' }
  if (p === '/grokdesk/versions') return { page: 'versions' }
  if (p === '/grokdesk/router') return { page: 'router' }
  if (p === '/grokdesk') return { page: 'desk', id: 'main' }
  const m = /^\/grokdesk\/([A-Za-z0-9][A-Za-z0-9_-]*)$/.exec(p)
  return m ? { page: 'desk', id: m[1] } : { page: 'missing' }
}

export function go(href: string) {
  if (href === location.pathname) return
  history.pushState(null, '', href)
  window.dispatchEvent(new PopStateEvent('popstate'))
  window.scrollTo({ top: 0 })
}

export function useRoute() {
  const [r, setR] = useState(() => parse(location.pathname))
  useEffect(() => {
    const f = () => setR(parse(location.pathname))
    window.addEventListener('popstate', f)
    return () => window.removeEventListener('popstate', f)
  }, [])
  return r
}

/** Same-origin link that routes client-side. */
export function onLink(e: React.MouseEvent<HTMLAnchorElement>) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
  const href = e.currentTarget.getAttribute('href')
  if (!href || !href.startsWith('/')) return
  e.preventDefault()
  go(href)
}

export function useMedia(q: string) {
  const [m, setM] = useState(() => window.matchMedia(q).matches)
  useEffect(() => {
    const mq = window.matchMedia(q), f = () => setM(mq.matches)
    mq.addEventListener('change', f)
    f()
    return () => mq.removeEventListener('change', f)
  }, [q])
  return m
}
