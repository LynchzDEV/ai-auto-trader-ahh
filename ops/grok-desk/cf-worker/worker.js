// grokdesk-ui Worker: read-only paper-desk UI. Static UI via assets; snapshot in a SQLite Durable Object.
// Human host (grokdesk.lynchz.dev) is behind Cloudflare Access and we re-verify the Access JWT here.
// Ingest host (*.workers.dev) only accepts POST /ingest with a bearer secret and never returns desk data.
const TEAM = 'https://lynchz.cloudflareaccess.com';
const HUMAN_HOST = 'grokdesk.lynchz.dev';
const ALLOWED_EMAIL = 'jinnawatvilai@gmail.com';
const b64u = (s) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(s.length / 4) * 4, '=')), (c) => c.charCodeAt(0));
const json = (o, status = 200, h = {}) => new Response(JSON.stringify(o), { status, headers: { 'content-type': 'application/json', 'cache-control': 'no-store', 'x-content-type-options': 'nosniff', ...h } });

async function verifyAccess(req, env) {
  const tok = req.headers.get('cf-access-jwt-assertion');
  if (!tok) return false;
  const p = tok.split('.');
  if (p.length !== 3) return false;
  try {
    const head = JSON.parse(new TextDecoder().decode(b64u(p[0])));
    const pay = JSON.parse(new TextDecoder().decode(b64u(p[1])));
    if (head.alg !== 'RS256') return false;
    const certs = await (await fetch(TEAM + '/cdn-cgi/access/certs', { cf: { cacheTtl: 3600, cacheEverything: true } })).json();
    const jwk = (certs.keys || []).find((k) => k.kid === head.kid);
    if (!jwk) return false;
    const key = await crypto.subtle.importKey('jwk', jwk, { name: 'RSASSA-PKCS1-v1_5', hash: 'SHA-256' }, false, ['verify']);
    const ok = await crypto.subtle.verify('RSASSA-PKCS1-v1_5', key, b64u(p[2]), new TextEncoder().encode(p[0] + '.' + p[1]));
    if (!ok) return false;
    const aud = Array.isArray(pay.aud) ? pay.aud : [pay.aud];
    if (!aud.includes(env.ACCESS_AUD)) return false;
    if (pay.iss !== TEAM) return false;
    if (!pay.exp || pay.exp * 1000 < Date.now()) return false;
    return String(pay.email || '').toLowerCase() === ALLOWED_EMAIL;
  } catch (e) { return false; }
}

function safeEq(a, b) {
  const x = new TextEncoder().encode(a), y = new TextEncoder().encode(b);
  let d = x.length ^ y.length;
  for (let i = 0; i < Math.max(x.length, y.length); i++) d |= (x[i] || 0) ^ (y[i] || 0);
  return d === 0;
}

function stub(env) {
  return env.SNAP.get(env.SNAP.idFromName('desk'));
}

async function loadSnap(env) {
  const r = await stub(env).fetch('https://snap/get');
  if (r.status === 404) return null;
  if (!r.ok) throw new Error('do_read_' + r.status);
  return r.json();
}

export class SnapshotDO {
  constructor(ctx) {
    this.ctx = ctx;
    this.ctx.blockConcurrencyWhile(async () => {
      this.ctx.storage.sql.exec(
        'CREATE TABLE IF NOT EXISTS snap (id INTEGER PRIMARY KEY CHECK (id = 1), pushed_at TEXT NOT NULL, body TEXT NOT NULL)'
      );
    });
  }
  async fetch(req) {
    if (req.method === 'PUT') {
      const body = await req.text();
      if (!body || body.length > 1_000_000) return new Response('too large', { status: 413 });
      const pushed_at = new Date().toISOString();
      this.ctx.storage.sql.exec(
        'INSERT INTO snap (id, pushed_at, body) VALUES (1, ?, ?) ON CONFLICT(id) DO UPDATE SET pushed_at = excluded.pushed_at, body = excluded.body',
        pushed_at,
        body
      );
      return json({ ok: true, pushed_at });
    }
    if (req.method === 'GET') {
      const row = this.ctx.storage.sql.exec('SELECT pushed_at, body FROM snap WHERE id = 1').next();
      if (!row || row.done) return new Response('none', { status: 404 });
      return json(row.value);
    }
    return new Response('method', { status: 405 });
  }
}

let memo = { at: 0, v: null };

async function cachedSnap(env) {
  if (memo.v && Date.now() - memo.at < 2000) return memo.v;
  const rec = await loadSnap(env);
  memo = { at: Date.now(), v: rec };
  return rec;
}

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.hostname.endsWith('.workers.dev')) {
      if (url.pathname !== '/ingest') return new Response('not found', { status: 404 });
      if (req.method !== 'POST') return new Response('method not allowed', { status: 405 });
      const auth = req.headers.get('authorization') || '';
      if (!env.INGEST_SECRET || !safeEq(auth, 'Bearer ' + env.INGEST_SECRET)) return new Response('unauthorized', { status: 401 });
      const text = await req.text();
      if (text.length > 1_000_000) return new Response('too large', { status: 413 });
      try { const o = JSON.parse(text); if (!o || typeof o !== 'object' || !o.account) throw 0; } catch (e) { return new Response('bad snapshot', { status: 400 }); }
      try {
        const r = await stub(env).fetch('https://snap/put', { method: 'PUT', body: text });
        if (!r.ok) return json({ ok: false, error: 'do_write_failed', status: r.status }, 503);
      } catch (e) { return json({ ok: false, error: 'do_write_failed', detail: String(e.message || e).slice(0, 120) }, 503); }
      memo = { at: 0, v: null };
      return json({ ok: true });
    }
    if (url.hostname !== HUMAN_HOST) return new Response('not found', { status: 404 });
    if (!(await verifyAccess(req, env))) return new Response('forbidden', { status: 403 });
    if (req.method !== 'GET' && req.method !== 'HEAD') return json({ error: 'read-only: only GET is allowed' }, 405, { allow: 'GET, HEAD' });
    if (url.pathname === '/api/grokdesk/health') return json({ ok: true, desk: 'grok', paper_only: true, read_only: true, via: 'worker' });
    if (url.pathname === '/api/grokdesk/snapshot') {
      let rec;
      try { rec = await cachedSnap(env); } catch (e) { return json({ error: 'snapshot store error' }, 503); }
      if (!rec) return json({ error: 'no snapshot yet (box pusher has not delivered one)' }, 503);
      let body = rec.body;
      try {
        const o = JSON.parse(rec.body);
        delete o.hf_snapshot;
        delete o.desks;
        o.pushed_at = rec.pushed_at;
        body = JSON.stringify(o);
      } catch (e) {}
      return new Response(body, { status: 200, headers: { 'content-type': 'application/json', 'cache-control': 'no-store', 'x-content-type-options': 'nosniff', 'x-snapshot-pushed-at': rec.pushed_at || '' } });
    }
    if (url.pathname === '/api/grokdesk/desks' || url.pathname === '/api/grokdesk/hf' || /^\/api\/grokdesk\/desk\/[A-Za-z0-9][A-Za-z0-9_-]*$/.test(url.pathname)) {
      let rec;
      try { rec = await cachedSnap(env); } catch (e) { return json({ error: 'snapshot store error' }, 503); }
      if (!rec) return json({ error: 'no snapshot yet (box pusher has not delivered one)' }, 503);
      let desks = null;
      try { desks = JSON.parse(rec.body).desks || null; } catch (e) {}
      if (!desks) return json({ error: 'no desks in the latest push' }, 503);
      if (url.pathname === '/api/grokdesk/desks') return json({ pushed_at: rec.pushed_at, desks });
      const id = url.pathname === '/api/grokdesk/hf' ? 'hf' : url.pathname.slice('/api/grokdesk/desk/'.length);
      const one = desks.find((d) => d.id === id);
      if (!one) return json({ error: 'no snapshot for desk ' + id + ' in the latest push' }, 404);
      one.pushed_at = rec.pushed_at;
      return json(one);
    }
    if (url.pathname.startsWith('/api/')) return json({ error: 'not found' }, 404);
    if (url.pathname === '/') return Response.redirect(url.origin + '/grokdesk/all', 302);
    const P = url.pathname.replace(/\/+$/, '') || '/';
    const RESERVED = { all: 1, versions: 1, api: 1 };
    const deskMatch = /^\/grokdesk\/([A-Za-z0-9][A-Za-z0-9_-]*)$/.exec(P);
    const deskId = (P === '/grokdesk') ? 'main' : (deskMatch && !RESERVED[deskMatch[1]] ? deskMatch[1] : '');
    const isPage = P === '/grokdesk/all' || P === '/grokdesk/versions' || !!deskId;
    const pageHeaders = { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store', 'x-content-type-options': 'nosniff', 'referrer-policy': 'no-referrer' };
    // The UI is a static SPA (ui-v2, built into ui-v2-static and uploaded as Worker assets). Its routes get index.html;
    // hashed JS/CSS, icons and the manifest pass straight through; any other HTML path gets the SPA shell with a 404 status.
    if (isPage) {
      const shell = await env.ASSETS.fetch(new Request(url.origin + '/', { method: 'GET' }));
      return new Response(req.method === 'HEAD' ? null : shell.body, { status: shell.ok ? 200 : shell.status, headers: pageHeaders });
    }
    const asset = await env.ASSETS.fetch(req);
    const ct = asset.headers.get('content-type') || '';
    if (!ct.includes('text/html')) return asset;
    return new Response(req.method === 'HEAD' ? null : asset.body, { status: 404, headers: pageHeaders });
  },
};
