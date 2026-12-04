"""Property tests for the pdesk paper engine (INVARIANTS.md, section "pdesk").

Run:  python -m pytest ops/grok-desk/tests -q      (needs hypothesis, numpy, pytest)
"""
import io, json, math, os, urllib.error
import numpy as np
import pytest
from hypothesis import given, settings, strategies as st, HealthCheck

from conftest import E, ER, make_desk

HS = settings(max_examples=300, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture, HealthCheck.too_slow])
FEW = settings(max_examples=60, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture, HealthCheck.too_slow])

SYMS = ["AUSDT", "BUSDT", "CUSDT", "DUSDT"]


def identity_ok(D):
    """INV-PL1..PL3: equity = initial + sum(trade net) + open (gross - entry fee - funding); fee/funding totals reconcile."""
    L = D.L
    net = sum(t["net_pnl"] for t in L["trades"])
    openp = sum(p["dir"] * p["qty"] * (L["marks"].get(p["symbol"], p["entry"]) - p["entry"]) - p["fee_in"] - p["funding"] for p in L["positions"])
    fees = sum(t["fees"] for t in L["trades"]) + sum(p["fee_in"] for p in L["positions"])
    fund = sum(t["funding"] for t in L["trades"]) + sum(p["funding"] for p in L["positions"])
    tol = 1e-7 * (1 + abs(L["initial_equity"]) + abs(net))
    return (abs(D.equity() - (L["initial_equity"] + net + openp)) < tol and abs(L["realized"] - net) < tol
            and abs(L["fees"] - fees) < tol and abs(L["funding"] - fund) < tol
            and len({p["symbol"] for p in L["positions"]}) == len(L["positions"]))


sig_st = st.fixed_dictionaries(dict(
    side=st.sampled_from([1, -1]),
    sl_pct=st.floats(0.005, 0.15),
    tp_mult=st.one_of(st.none(), st.floats(0.5, 4)),
    risk_mult=st.sampled_from([0.5, 1.0, 1.5]),
))


# ---------- sizing / stops (INV-PE1..PE6) ----------
@HS
@given(sig=sig_st, price=st.floats(1e-4, 1e5), risk=st.floats(0.1, 5), maxlev=st.integers(1, 50), eq_frac=st.floats(0.3, 3))
def test_open_pos_sizing_and_stops(tmp_path, sig, price, risk, maxlev, eq_frac):
    D = make_desk(tmp_path, risk_pct=risk, max_leverage=maxlev)
    D.L["realized"] = D.L["initial_equity"] * (eq_frac - 1)   # any equity level
    eq = D.equity()
    s = dict(side=sig["side"], sl_pct=sig["sl_pct"], tp_pct=(sig["sl_pct"] * sig["tp_mult"]) if sig["tp_mult"] else None,
             hold_mins=60, risk_mult=sig["risk_mult"])
    p = D.open_pos("AUSDT", s, price, "t")
    if p is None:
        return
    d = p["dir"]
    assert 1 <= p["leverage"] <= maxlev                                         # PE1
    assert d * (p["entry"] - p["stop"]) > 0                                      # PE2 stop on the losing side
    if p["take"]:
        assert d * (p["take"] - p["entry"]) > 0                                  # PE2 target on the winning side
    assert p["notional"] <= eq * 5 * (1 + 1e-9)                                  # PE3 notional cap
    assert p["notional"] * p["sl_pct"] <= eq * risk / 100 * sig["risk_mult"] * (1 + 1e-9)   # PE4 price-move loss at stop <= risk
    assert sum(q["margin"] for q in D.L["positions"]) <= eq * (1 + 1e-9)          # PE5 margin within equity
    assert abs(p["liquidation"] - p["entry"]) > abs(p["stop"] - p["entry"])      # PE6 stop before the liquidation price


# ---------- ledger identity over random sequences (INV-PL1..PL3) ----------
op_st = st.lists(st.tuples(st.sampled_from(["open", "close", "mark", "fund"]), st.sampled_from(SYMS), st.floats(-0.08, 0.08), sig_st), min_size=1, max_size=40)


@HS
@given(ops=op_st)
def test_ledger_identity_random_ops(tmp_path, ops):
    D = make_desk(tmp_path)
    px = {s: 10.0 for s in SYMS}
    for kind, s, mv, sig in ops:
        px[s] *= math.exp(mv)
        D.L["marks"][s] = px[s]
        held = [p for p in D.L["positions"] if p["symbol"] == s]
        if kind == "open" and not held and len(D.L["positions"]) < D.cfg["max_positions"]:
            D.open_pos(s, dict(side=sig["side"], sl_pct=sig["sl_pct"], tp_pct=None, hold_mins=60), px[s], "t")
        elif kind == "close" and held:
            D.close_pos(held[0], px[s], "signal")
        elif kind == "fund" and held:
            p = held[0]; paid = p["dir"] * p["qty"] * px[s] * mv / 100   # same formula as manage()
            p["funding"] += paid; D.L["funding"] += paid
        assert identity_ok(D)


# ---------- funding sign (INV-PF1) via manage() with a fake Binance ----------
@FEW
@given(rate=st.floats(-0.003, 0.003).filter(lambda r: abs(r) > 1e-7), side=st.sampled_from([1, -1]))
def test_funding_sign_through_manage(tmp_path, monkeypatch, rate, side):
    D = make_desk(tmp_path)
    t0 = 1_800_000_000_000
    monkeypatch.setattr(E, "now_ms", lambda: t0)
    p = D.open_pos("AUSDT", dict(side=side, sl_pct=0.5, tp_pct=None, hold_mins=10_000), 100.0, "t")   # wide stop: never hit
    p["next_funding"] = t0 + 30_000

    def fake_get(path, **q):
        if path == "klines":
            return []
        if path == "fundingRate":
            return [dict(fundingTime=t0 + 30_000, fundingRate=str(rate), markPrice="100")]
        if path == "premiumIndex":
            return dict(nextFundingTime=t0 + 8 * 3600_000 + 30_000, markPrice="100")
        raise AssertionError(path)
    monkeypatch.setattr(E, "get", fake_get)
    monkeypatch.setattr(E, "now_ms", lambda: t0 + 60_000)
    D.manage()
    expect = side * p["qty"] * 100 * rate
    assert math.isclose(p["funding"], expect, rel_tol=1e-9)   # long pays a positive rate, short receives
    D.manage()                                                # not charged twice for the same settlement
    assert math.isclose(p["funding"], expect, rel_tol=1e-9)
    assert identity_ok(D)


# ---------- 1m management: stop first, exits reachable, stop monotone (INV-PM1..PM3) ----------
bar_st = st.lists(st.tuples(st.floats(-0.03, 0.03), st.floats(0, 0.03), st.floats(0, 0.03)), min_size=1, max_size=60)


@HS
@given(sig=sig_st, bars=bar_st, trail=st.booleans())
def test_manage_stop_first_and_reachable(tmp_path, monkeypatch, sig, bars, trail):
    D = make_desk(tmp_path)
    t_open = 1_800_000_000_000 + 7_000
    monkeypatch.setattr(E, "now_ms", lambda: t_open)
    sl = min(sig["sl_pct"], 0.08)
    s = dict(side=sig["side"], sl_pct=sl, tp_pct=sl * 2, hold_mins=10_000)
    if trail:
        s.update(trail_act_pct=sl, trail_dist_pct=sl * 0.7)
    p = D.open_pos("AUSDT", s, 100.0, "t")
    if p is None:
        return
    m0 = (t_open // 60_000) * 60_000 + 60_000
    p["last_1m"] = m0                      # start after the entry minute (see the pre-fill counterexample below)
    p["next_funding"] = 10 ** 15
    d, stop0, take = p["dir"], p["stop"], p["take"]
    rows, px = [], p["entry"]
    for i, (mv, up, dn) in enumerate(bars):
        o = px; c = o * math.exp(mv); h = max(o, c) * (1 + up); l = min(o, c) * (1 - dn); px = c
        rows.append([m0 + 60_000 * i, o, h, l, c])
    monkeypatch.setattr(E, "get", lambda path, **q: rows)
    monkeypatch.setattr(E, "now_ms", lambda: m0 + 60_000 * len(rows) + 1)
    D.manage()
    assert identity_ok(D)
    if D.L["positions"]:
        assert d * (D.L["positions"][0]["stop"] - stop0) >= -1e-12            # PM1 the stop never loosens
        return
    tr = D.L["trades"][-1]
    raw = tr["exit"] if tr["reason"] == "take_profit" else tr["exit"] / (1 - d * E.SLIP)
    lo = min(r[3] for r in rows); hi = max(r[2] for r in rows)
    assert lo * (1 - 1e-9) <= raw <= hi * (1 + 1e-9)                          # PM2 exit at a traded price
    if not trail:                                                             # PM3 stop wins a bar that touches both
        for (t, o, h, l, c) in rows:
            hit_stop = (l <= stop0) if d == 1 else (h >= stop0)
            hit_take = (h >= take) if d == 1 else (l <= take)
            if hit_stop or hit_take:
                assert tr["reason"] != "take_profit" or not hit_stop
                break


@pytest.mark.xfail(strict=True, reason="COUNTEREXAMPLE (documented, not fixed): open_pos sets last_1m to the start of the "
                   "entry minute, so manage() judges the whole entry-minute 1m bar, including prices that traded BEFORE the "
                   "fill (desk6/7/8 enter 3-25 s into the minute, right after a big wick). A pre-fill low closes the trade.")
def test_entry_minute_prefill_range_does_not_close(tmp_path, monkeypatch):
    D = make_desk(tmp_path)
    m = 1_800_000_000_000
    monkeypatch.setattr(E, "now_ms", lambda: m + 20_000)                     # filled 20 s into the minute
    p = D.open_pos("AUSDT", dict(side=1, sl_pct=0.02, tp_pct=0.04, hold_mins=600), 100.0, "t")
    rows = [[m, 98.0, 100.2, 97.0, 100.0], [m + 60_000, 100.0, 100.5, 99.5, 100.1]]   # 97 traded at m+5s, before the fill
    monkeypatch.setattr(E, "get", lambda path, **q: rows)
    monkeypatch.setattr(E, "now_ms", lambda: m + 120_001)
    p["next_funding"] = 10 ** 15
    D.manage()
    assert D.L["positions"], "closed by a price that traded before the fill: %s" % D.L["trades"][-1]["reason"]


@pytest.mark.xfail(strict=True, reason="COUNTEREXAMPLE (documented): pdesk labels a stop exit by stop-vs-entry, not by whether the "
                   "trail moved it, so a trailed stop still below the entry is booked as stop_loss (the Go desk says trailing_stop).")
def test_trailed_stop_below_entry_labelled_trailing(tmp_path, monkeypatch):
    D = make_desk(tmp_path)
    t_open = 1_800_000_000_000
    monkeypatch.setattr(E, "now_ms", lambda: t_open)
    p = D.open_pos("AUSDT", dict(side=1, sl_pct=0.05, tp_pct=None, hold_mins=600, trail_act_pct=0.01, trail_dist_pct=0.03), 100.0, "t")
    p["last_1m"] = t_open + 60_000
    p["next_funding"] = 10 ** 15
    rows = [[t_open + 60_000, 100.1, 101.6, 100.0, 101.5], [t_open + 120_000, 101.5, 101.5, 97.0, 97.5]]
    monkeypatch.setattr(E, "get", lambda path, **q: rows)
    monkeypatch.setattr(E, "now_ms", lambda: t_open + 180_001)
    D.manage()
    assert D.L["trades"][-1]["reason"] == "trail_stop"


# ---------- cycle: kill switch, halt, staleness, slots, duplicates (INV-PK1..PK4) ----------
class StubStrategy:
    EXTRA = []
    def __init__(self, sigs): self.sigs = sigs
    def signals(self, ctx): return [dict(s) for s in self.sigs]
    def exit_now(self, p, bars, ctx): return False


@HS
@given(sigs=st.lists(st.tuples(st.sampled_from(SYMS + ["EUSDT", "FUSDT", "GUSDT"]), st.sampled_from([1, -1]), st.floats(0.005, 0.08)), max_size=12),
       maxpos=st.integers(1, 6), killed=st.booleans(), killfile=st.booleans(), halted=st.booleans(), late=st.integers(0, 600), preopen=st.integers(0, 3))
def test_cycle_honours_kill_halt_slots_dupes(tmp_path, monkeypatch, sigs, maxpos, killed, killfile, halted, late, preopen):
    D = make_desk(tmp_path, max_positions=maxpos, stale_secs=330)
    bc = 1_800_000_000_000 - (1_800_000_000_000 % E.M15)
    monkeypatch.setattr(E, "now_ms", lambda: bc + late * 1000)
    for s in SYMS[:preopen]:
        D.open_pos(s, dict(side=1, sl_pct=0.02, tp_pct=None, hold_mins=60), 10.0, "pre")
    n0 = len(D.L["positions"])
    D.L["killed"], D.L["halted"] = killed, halted
    if killfile:
        open(D.kill_path, "w").write("x")
    D.strategy = StubStrategy([dict(symbol=s, side=sd, sl_pct=sl, tp_pct=2 * sl, hold_mins=60, reason="stub", rank_key=sl) for s, sd, sl in sigs])
    allsyms = sorted({s for s, _, _ in sigs} | set(SYMS))
    monkeypatch.setattr(D, "universe", lambda: (allsyms, allsyms))
    arr = np.array([[bc - E.M15 * (i + 1), 10, 10.1, 9.9, 10, 1e6] for i in range(250)][::-1])
    monkeypatch.setattr(D, "klines", lambda s, *a, **k: arr)
    monkeypatch.setattr(E, "get", lambda path, **q: {"price": "10"})
    D.cycle(bc)
    syms = [p["symbol"] for p in D.L["positions"]]
    assert len(syms) == len(set(syms))                                     # PK1 one position per symbol
    if killed or killfile or halted or late > 330:
        assert len(D.L["positions"]) == n0                                  # PK2 kill / kill file / halt / stale honoured
    assert len(D.L["positions"]) <= max(maxpos, n0)                         # PK3 slots
    assert identity_ok(D)


@HS
@given(drop=st.floats(0.0, 0.95), npos=st.integers(0, 4))
def test_drawdown_kill_flattens_everything(tmp_path, drop, npos):
    D = make_desk(tmp_path, kill_drawdown_pct=60)
    for s in SYMS[:npos]:
        D.open_pos(s, dict(side=1, sl_pct=0.02, tp_pct=None, hold_mins=60), 10.0, "t")
    loss = D.L["initial_equity"] * drop                                    # book a realised loss as a closed trade
    D.L["trades"].append(dict(symbol="ZUSDT", net_pnl=-loss, fees=0.0, funding=0.0, reason="synthetic"))
    D.L["realized"] -= loss
    D.risk_checks()
    if D.L["killed"]:
        assert not D.L["positions"]                                         # PK4 kill flattens all
    else:
        assert D.equity() > D.L["peak"] * 0.4
    assert identity_ok(D)


# ---------- shared Binance ban file (INV-PB1..PB4) ----------
class FakeHTTP:
    def __init__(self, code=200, body=b"[]"):
        self.code, self.body, self.calls = code, body, 0
    def __call__(self, req, timeout=None):
        self.calls += 1
        if self.code != 200:
            raise urllib.error.HTTPError(req.full_url, self.code, "x", {}, io.BytesIO(self.body))
        return io.BytesIO(self.body)


@HS
@given(events=st.lists(st.tuples(st.sampled_from(["ban", "unban", "garbage", "call"]), st.integers(-600, 3600)), max_size=30))
def test_no_binance_request_while_banned(monkeypatch, events):
    fake = FakeHTTP()
    monkeypatch.setattr(E.urllib.request, "urlopen", fake)
    if os.path.exists(E.BAN_FILE):
        os.remove(E.BAN_FILE)
    for kind, secs in events:
        if kind == "ban":
            json.dump({"until": E.now_ms() + secs * 1000}, open(E.BAN_FILE, "w"))
        elif kind == "unban" and os.path.exists(E.BAN_FILE):
            os.remove(E.BAN_FILE)
        elif kind == "garbage":
            open(E.BAN_FILE, "w").write("{x")
        else:
            banned = E.ban_until() > E.now_ms()
            before = fake.calls
            try:
                E.get("ticker/price", symbol="AUSDT"); ok = True
            except E.BanError:
                ok = False
            assert (fake.calls - before) == (0 if banned else 1)            # PB1 no request while banned
            assert ok != banned


@HS
@given(code=st.sampled_from([418, 429]), prev=st.integers(-600, 7200), stated=st.one_of(st.none(), st.integers(1, 3600)), secs_fmt=st.booleans())
def test_ban_answer_is_final_and_only_extends(monkeypatch, code, prev, stated, secs_fmt):
    if os.path.exists(E.BAN_FILE):
        os.remove(E.BAN_FILE)
    now = E.now_ms()
    if prev > 0:
        json.dump({"until": now + prev * 1000}, open(E.BAN_FILE, "w"))
    before = E.ban_until()
    body = b"rate limit"
    if stated is not None:
        v = now + stated * 1000
        body = ("IP banned until %d" % (v // 1000 if secs_fmt else v)).encode()
    fake = FakeHTTP(code, body)
    monkeypatch.setattr(E.urllib.request, "urlopen", fake)
    with pytest.raises(E.BanError):
        E.get("klines")
    if before > now:
        assert fake.calls == 0
        return
    assert fake.calls == 1                                                  # PB2 no retry on 418/429
    after = E.ban_until()
    assert after >= before and after > now                                  # PB3 recorded, only extends
    if stated is not None:
        assert after >= now + stated * 1000 - 1000                          # PB4 stated time honoured (s or ms)


# ---------- rolling bars and features (INV-PR1..PR3) ----------
@HS
@given(n=st.sampled_from([1, 3, 5, 15, 60]), m=st.integers(0, 400), gap_at=st.one_of(st.none(), st.integers(1, 399)), seed=st.integers(0, 10 ** 6))
def test_bars_from_1m_matches_naive(n, m, gap_at, seed):
    rng = np.random.default_rng(seed)
    t = np.arange(m, dtype=float) * 60_000
    if gap_at is not None and gap_at < m:
        t[gap_at:] += 120_000
    o = rng.uniform(1, 2, m); c = rng.uniform(1, 2, m)
    h = np.maximum(o, c) + rng.uniform(0, 0.1, m); l = np.minimum(o, c) - rng.uniform(0, 0.1, m); q = rng.uniform(0, 10, m)
    a = np.column_stack([t, o, h, l, c, q]) if m else np.zeros((0, 6))
    b = ER.bars_from_1m(a, n)
    k = 0
    for i in range(1, m):
        if t[i] - t[i - 1] != 60_000:
            k = i
    suf = a[k:]
    g = len(suf) // n
    if m < n or g == 0:
        assert len(b) == 0
        return
    suf = suf[len(suf) - g * n:]
    assert len(b) == g
    for j in range(g):
        w = suf[j * n:(j + 1) * n]
        assert b[j, 0] == w[0, 0] and b[j, 1] == w[0, 1] and b[j, 4] == w[-1, 4]
        assert b[j, 2] == w[:, 2].max() and b[j, 3] == w[:, 3].min() and math.isclose(b[j, 5], w[:, 5].sum())
    assert b[-1, 0] + (n - 1) * 60_000 == a[-1, 0]                          # the last bar ends at the last closed minute


@HS
@given(seed=st.integers(0, 10 ** 6), n=st.integers(60, 300), bump=st.floats(0.1, 100))
def test_feats_volume_ratio_excludes_signal_bar(seed, n, bump):
    rng = np.random.default_rng(seed)
    c = np.cumprod(1 + rng.normal(0, 0.01, n)) * 10
    o = np.r_[c[0], c[:-1]]
    b = np.column_stack([np.arange(n) * 900_000.0, o, np.maximum(o, c) * 1.01, np.minimum(o, c) * 0.99, c, rng.uniform(1, 5, n)])
    f = E.strats.feats(b)
    assert math.isclose(f["vr"], b[-1, 5] / b[-21:-1, 5].mean(), rel_tol=1e-9)    # mean of the 20 bars BEFORE the signal bar
    b2 = b.copy(); b2[-1, 5] *= bump
    assert math.isclose(E.strats.feats(b2)["vr"], f["vr"] * bump, rel_tol=1e-9)    # only the numerator moves
    assert 0.005 <= E.strats.clamp_sl(f["atrp"] * 3) <= 0.08


@HS
@given(seed=st.integers(0, 10 ** 6), side=st.sampled_from([1, -1]))
def test_stretch_sign(seed, side):
    rng = np.random.default_rng(seed)
    t = np.arange(1500) * 60_000.0
    c = np.cumprod(1 + rng.normal(0, 0.002, 1500)) * 10
    h = np.column_stack([t, c, c, c, c, c])
    s = ER.stretch_of(h, side)
    assert s is not None and math.isclose(s, -side * (c[-1] / c[-1441] - 1), rel_tol=1e-9)


@FEW
@given(untils=st.lists(st.integers(1, 10 ** 6), min_size=2, max_size=12))
def test_concurrent_ban_writers_keep_the_max(untils):
    """INV-PB3 under concurrency: racing record_ban() calls (separate lock fds, like separate processes) leave the max."""
    import threading
    if os.path.exists(E.BAN_FILE):
        os.remove(E.BAN_FILE)
    base = E.now_ms() + 10 ** 7
    ts = [threading.Thread(target=E.record_ban, args=(base + u, 418, "x")) for u in untils]
    for t in ts: t.start()
    for t in ts: t.join()
    assert E.ban_until() == base + max(untils)
    assert not [f for f in os.listdir(os.path.dirname(E.BAN_FILE)) if f.endswith(".tmp")]


@pytest.mark.xfail(strict=True, reason="COUNTEREXAMPLE (documented, not fixed): if fundingRate has not published the settlement yet "
                   "when manage() asks (seconds after it), paid=0 and next_funding still advances, so that settlement is never charged.")
def test_funding_not_skipped_when_record_late(tmp_path, monkeypatch):
    D = make_desk(tmp_path)
    t0 = 1_800_000_000_000
    monkeypatch.setattr(E, "now_ms", lambda: t0)
    p = D.open_pos("AUSDT", dict(side=1, sl_pct=0.5, tp_pct=None, hold_mins=10_000), 100.0, "t")
    p["next_funding"] = t0 + 30_000
    published = [False]

    def fake_get(path, **q):
        if path == "klines":
            return []
        if path == "fundingRate":
            return [dict(fundingTime=t0 + 30_000, fundingRate="0.001", markPrice="100")] if published[0] else []
        if path == "premiumIndex":
            return dict(nextFundingTime=t0 + 8 * 3600_000 + 30_000, markPrice="100")
        raise AssertionError(path)
    monkeypatch.setattr(E, "get", fake_get)
    monkeypatch.setattr(E, "now_ms", lambda: t0 + 31_000)
    D.manage()                       # 1 s after settlement: record not published yet
    published[0] = True
    monkeypatch.setattr(E, "now_ms", lambda: t0 + 120_000)
    D.manage()                       # record now available
    assert p["funding"] > 0
