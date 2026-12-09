"""Numba batch kernels for the research backtests (paper only).

Bit-for-bit replacements for the per-trade Python loops in engine.py:
  * trades_batch: runs every signal of a family through the 5m exit simulator in one call,
    on a concatenated panel, instead of one Python->numba call (plus two searchsorted calls
    and a numpy slice sum) per signal.
  * portfolio_nb: the heap portfolio simulator compiled; symbols are ints in sorted-name
    order so heap tie-breaks match the Python version exactly.
  * portfolio_many: many (start, end, risk) windows in one call.
parity_test.py checks equality against the original Python on real data.
"""
import numpy as np, numba

@numba.njit(cache=True)
def _pw(a, lo, n):
    # numpy's pairwise_sum, so slice sums match np.sum bit for bit
    if n < 8:
        res = 0.0
        for i in range(lo, lo + n):
            res += a[i]
        return res
    elif n <= 128:
        r0 = a[lo]; r1 = a[lo+1]; r2 = a[lo+2]; r3 = a[lo+3]
        r4 = a[lo+4]; r5 = a[lo+5]; r6 = a[lo+6]; r7 = a[lo+7]
        i = 8; m = n - (n % 8)
        while i < m:
            r0 += a[lo+i]; r1 += a[lo+i+1]; r2 += a[lo+i+2]; r3 += a[lo+i+3]
            r4 += a[lo+i+4]; r5 += a[lo+i+5]; r6 += a[lo+i+6]; r7 += a[lo+i+7]
            i += 8
        res = ((r0 + r1) + (r2 + r3)) + ((r4 + r5) + (r6 + r7))
        while i < n:
            res += a[lo+i]; i += 1
        return res
    n2 = n // 2; n2 -= n2 % 8
    return _pw(a, lo, n2) + _pw(a, lo + n2, n - n2)

@numba.njit(cache=True)
def _ss(a, lo, hi, v, right):
    # searchsorted on a[lo:hi], returns absolute index
    while lo < hi:
        mid = (lo + hi) >> 1
        if (a[mid] <= v) if right else (a[mid] < v):
            lo = mid + 1
        else:
            hi = mid
    return lo

@numba.njit(cache=True)
def _sim(t, o, h, l, c, j, n, d, sl, tp, act, trl, maxb):
    # identical to engine.sim, but on a [.., n) segment of a concatenated array
    e = o[j]
    if d == 1:
        stop = e*(1-sl); tgt = e*(1+tp); peak = e
    else:
        stop = e*(1+sl); tgt = e*(1-tp); peak = e
    k = j
    while k < n:
        if k > j and t[k]-t[k-1] != 300000:
            return k-1, (c[k-1]/e-1)*d, 3
        if d == 1:
            if o[k] <= stop: return k, (o[k]/e-1), 1
            if l[k] <= stop: return k, (stop/e-1), 1
            if h[k] >= tgt: return k, (max(tgt, o[k])/e-1), 2
            if h[k] > peak: peak = h[k]
            if act > 0 and peak >= e*(1+act):
                ns = peak*(1-trl)
                if ns > stop: stop = ns
        else:
            if o[k] >= stop: return k, (e/o[k]-1)*0+(1-o[k]/e), 1
            if h[k] >= stop: return k, (1-stop/e), 1
            if l[k] <= tgt: return k, (1-min(tgt, o[k])/e), 2
            if l[k] < peak: peak = l[k]
            if act > 0 and peak <= e*(1-act):
                ns = peak*(1+trl)
                if ns < stop: stop = ns
        if k-j+1 >= maxb: return k, (c[k]/e-1)*d, 4
        k += 1
    return n-1, (c[n-1]/e-1)*d, 3

@numba.njit(cache=True)
def trades_batch(T, sym, d, atrp, t, o, h, l, c, off, ft, fr, foff,
                 ksl, rr, ta, td, hold, slmax):
    """Signals sorted by (T, sym name, d). Returns ok mask and per-trade arrays."""
    m = len(T)
    ok = np.zeros(m, np.bool_); Ts = np.zeros(m, np.int64); Te = np.zeros(m, np.int64)
    R = np.zeros(m); SL = np.zeros(m); FU = np.zeros(m); WHY = np.zeros(m, np.int64)
    for q in range(m):
        s = sym[q]; lo = off[s]; hi = off[s+1]; tt = T[q] + 300000
        j = _ss(t, lo, hi, tt, False)
        if j >= hi or t[j] != tt:
            continue
        sl = min(max(ksl*atrp[q], 0.005), slmax)
        tp = sl*rr if rr > 0 else 10.0
        act = sl*ta if ta > 0 else 0.0; trl = sl*td
        k, r, why = _sim(t, o, h, l, c, j, hi, d[q], sl, tp, act, trl, hold)
        te = t[k] + 300000
        flo = foff[s]; fhi = foff[s+1]
        a = _ss(ft, flo, fhi, tt, True); b = _ss(ft, flo, fhi, te, True)
        fund = _pw(fr, a, b-a)*d[q] if b > a else 0.0*d[q]
        ok[q] = True; Ts[q] = tt; Te[q] = te; R[q] = r; SL[q] = sl; FU[q] = fund; WHY[q] = why
    return ok, Ts, Te, R, SL, FU, WHY

@numba.njit(cache=True)
def portfolio_nb(Ts, Te, sym, adj, sl, risk, maxpos, lev, maxmargin, dl, dd, eq0,
                 start, end, target, hasstart, hasend):
    """engine.portfolio / overhaul port(): adj = per-trade net return before sizing.
    Returns eq, mdd, n, wins, killed_T(-1), hit_T(-1)."""
    cap = maxpos + 1
    hTe = np.empty(cap, np.int64); hS = np.empty(cap, np.int64)
    hP = np.empty(cap); hM = np.empty(cap); hn = 0
    eq = eq0; peak = eq0; mdd = 0.0; used = 0.0
    day = -1; dstart = eq; halted = False; killed = -1; hit = -1; n = 0; w = 0
    i0 = 0
    if hasstart:
        lo = 0; hi = len(Ts)
        while lo < hi:
            mid = (lo+hi) >> 1
            if Ts[mid] < start: lo = mid+1
            else: hi = mid
        i0 = lo
    for i in range(i0, len(Ts) + 1):
        last = i == len(Ts)
        if not last:
            if hasend and Ts[i] >= end: last = True
        TT = np.int64(1) << 62 if last else Ts[i]
        # close everything with Te <= TT, in (Te, sym) order like heapq
        while hn > 0:
            bi = 0
            for x in range(1, hn):
                if hTe[x] < hTe[bi] or (hTe[x] == hTe[bi] and hS[x] < hS[bi]):
                    bi = x
            if hTe[bi] > TT: break
            pnl = hP[bi]; te = hTe[bi]
            eq += pnl; used -= hM[bi]; n += 1
            if pnl > 0: w += 1
            hn -= 1
            hTe[bi] = hTe[hn]; hS[bi] = hS[hn]; hP[bi] = hP[hn]; hM[bi] = hM[hn]
            peak = max(peak, eq); mdd = max(mdd, 1-eq/peak)
            if hit < 0 and eq >= eq0*target: hit = te
            if eq <= dstart*(1-dl): halted = True
            if killed < 0 and eq <= peak*(1-dd): killed = te
        if last: break
        if killed >= 0:
            TT = np.int64(1) << 62
            # final close_until
            while hn > 0:
                bi = 0
                for x in range(1, hn):
                    if hTe[x] < hTe[bi] or (hTe[x] == hTe[bi] and hS[x] < hS[bi]):
                        bi = x
                pnl = hP[bi]; te = hTe[bi]
                eq += pnl; used -= hM[bi]; n += 1
                if pnl > 0: w += 1
                hn -= 1
                hTe[bi] = hTe[hn]; hS[bi] = hS[hn]; hP[bi] = hP[hn]; hM[bi] = hM[hn]
                peak = max(peak, eq); mdd = max(mdd, 1-eq/peak)
                if hit < 0 and eq >= eq0*target: hit = te
                if eq <= dstart*(1-dl): halted = True
            break
        d_ = Ts[i] // 86400000
        if d_ != day:
            day = d_; dstart = eq; halted = False
        if halted or hn >= maxpos: continue
        busy = False
        for x in range(hn):
            if hS[x] == sym[i]: busy = True
        if busy: continue
        notional = min(eq*risk/sl[i], eq*maxmargin*lev)
        marg = notional/lev
        if used+marg > eq: continue
        hTe[hn] = Te[i]; hS[hn] = sym[i]; hP[hn] = notional*adj[i]; hM[hn] = marg; hn += 1
        used += marg
    return eq, mdd, n, w, killed, hit

@numba.njit(cache=True)
def portfolio_many(Ts, Te, sym, adj, sl, risks, starts, ends, maxpos, lev, maxmargin, dl, dd, eq0, target):
    """One portfolio per row of (risks, starts, ends); start/end <= 0 means open-ended."""
    k = len(starts); out = np.zeros((k, 6))
    for q in range(k):
        e, m, n, w, kl, ht = portfolio_nb(Ts, Te, sym, adj, sl, risks[q], maxpos, lev, maxmargin, dl, dd, eq0,
                         starts[q], ends[q], target, starts[q] > 0, ends[q] > 0)
        out[q, 0] = e; out[q, 1] = m; out[q, 2] = n; out[q, 3] = w; out[q, 4] = kl; out[q, 5] = ht
    return out

def port_many(tr, risk, windows, maxpos=6, lev=20, mm=0.25, dl=0.2, kill=0.6, target=2.0, cost=0.0024, eq0=1000.0):
    """Drop-in for the overhaul harness port() (research/overhaul/at10/tr.py and friends) over many
    windows. tr: list of (Ts,Te,sym,d,r,sl,fund,...) sorted like port() expects. risk: scalar or one
    per window. Returns the same dicts as port(): ret, mdd, n, d2x, kill."""
    k = len(windows)
    if not tr:
        return [dict(ret=0.0, mdd=0, n=0, d2x=None, kill=None) for _ in range(k)]
    names = sorted({x[2] for x in tr}); ix = {s: i for i, s in enumerate(names)}
    Ts = np.array([x[0] for x in tr], np.int64); Te = np.array([x[1] for x in tr], np.int64)
    sy = np.array([ix[x[2]] for x in tr], np.int64)
    r = np.array([x[4] for x in tr], float); sl = np.array([x[5] for x in tr], float); fu = np.array([x[6] for x in tr], float)
    adj = r - cost - fu
    rk = np.broadcast_to(np.asarray(risk, float), (k,)).copy()
    st = np.array([a for a, _ in windows], np.int64); en = np.array([b for _, b in windows], np.int64)
    out = []
    for q in range(k):
        e, m, n, _, kl, ht = portfolio_nb(Ts, Te, sy, adj, sl, rk[q], maxpos, float(lev), float(mm), float(dl),
                                          float(kill), float(eq0), st[q], en[q], float(target), True, True)
        D = lambda t: (t - st[q]) / 86400000 if t >= 0 else None
        out.append(dict(ret=e/eq0-1, mdd=m, n=int(n), d2x=D(ht), kill=D(kl)))
    return out
