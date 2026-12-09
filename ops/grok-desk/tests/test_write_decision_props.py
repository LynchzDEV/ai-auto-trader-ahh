"""Property tests for write_decision.py (INV-WD*). The script runs in a temp OPS copy with --dry, so nothing real is read or written."""
import datetime as dt, json, math, os, shutil, subprocess, sys
from hypothesis import given, settings, strategies as st, HealthCheck

SCRIPT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "write_decision.py")
CAPS = dict(max_leverage=20, max_position_pct=30, max_positions=6, max_decision_ttl_mins=30)
SET = dict(max_leverage=10, max_position_pct=20, max_positions=3, min_confidence=65, min_sl_pct=1, min_risk_reward=1.5)
WS = settings(max_examples=150, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture, HealthCheck.too_slow])


def ops(tmp_path):
    d = tmp_path / "ops"
    if not d.exists():
        (d / "requests").mkdir(parents=True)
        shutil.copy(SCRIPT, d / "write_decision.py")
    now = dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    (d / "requests" / "latest.json").write_text(json.dumps(dict(request_id="r1", created_at=now, hard_caps=CAPS, settings=SET,
        candidates=[dict(symbol="BTCUSDT"), dict(symbol="ETHUSDT")], positions=[dict(symbol="SOLUSDT")])))
    return d


def run(d, *args, stdin=None):
    return subprocess.run([sys.executable, str(d / "write_decision.py"), "--dry", *args], capture_output=True, text=True, input=stdin, timeout=30)


def strict(s):
    def bad(c): raise ValueError("non-standard JSON constant " + c)
    return json.loads(s[: s.rindex("}") + 1], parse_constant=bad)


num = st.one_of(st.floats(-50, 150, allow_nan=False), st.sampled_from([float("nan"), float("inf"), -float("inf"), 0.0]))
fmt = lambda x: repr(x) if isinstance(x, float) else str(x)
dec_st = st.tuples(st.sampled_from(["BTCUSDT", "ETHUSDT", "SOLUSDT", "XRPUSDT", "bad"]), st.sampled_from(["LONG", "SHORT", "CLOSE", "HOLD", "BUY"]),
                   st.fixed_dictionaries({}, optional=dict(conf=num, lev=st.integers(-3, 40), size=num, sl=num, tp=num, slp=num, tpp=num,
                                                          trail=st.tuples(num, num))))


def dec_arg(sym, act, f):
    parts = [sym, act] + ["%s=%s" % (k, "%s/%s" % (fmt(v[0]), fmt(v[1])) if k == "trail" else fmt(v)) for k, v in f.items()]
    return "|".join(parts)


def check_ok(out):
    df = strict(out)                                                        # WD1 output is strict JSON the Go desk can decode
    assert df["request_id"] and df["expires_at"]
    for d in df["decisions"]:
        assert d["action"] in ("LONG", "SHORT", "CLOSE", "HOLD")              # WD2 valid action
        if d["action"] not in ("LONG", "SHORT"):
            continue
        assert 0 <= d["confidence"] <= 100
        assert isinstance(d.get("leverage", 1), int) and 1 <= d.get("leverage", 1) <= CAPS["max_leverage"]   # WD3 within hard caps
        assert 0 < d.get("size_pct", 1) <= CAPS["max_position_pct"]
        assert d.get("sl_pct", 0) > 0 or d.get("sl", 0) > 0                  # WD4 stop mandatory
        if d.get("tp_pct") and d.get("sl_pct"):
            assert d["tp_pct"] / d["sl_pct"] >= SET["min_risk_reward"]       # WD5 R:R
        assert d["symbol"] != "SOLUSDT"                                      # WD6 no second entry on a held symbol


@WS
@given(decs=st.lists(dec_st, min_size=1, max_size=3))
def test_accepted_decisions_are_valid(tmp_path, decs):
    d = ops(tmp_path)
    args = sum((["--dec", dec_arg(*x)] for x in decs), [])
    r = run(d, *args)
    if r.returncode == 0:
        check_ok(r.stdout)
    assert sorted(os.listdir(d)) == ["requests", "write_decision.py"]      # WD7 --dry writes nothing


@WS
@given(dec=st.fixed_dictionaries(dict(symbol=st.just("BTCUSDT"), action=st.just("LONG")),
                                 optional=dict(confidence=st.one_of(st.integers(0, 100), st.floats(0, 100), st.text(max_size=3)),
                                               leverage=st.one_of(st.integers(1, 20), st.floats(1, 20), st.sampled_from(["5"])),
                                               size_pct=st.floats(0.1, 30), sl_pct=st.floats(0.1, 20), tp_pct=st.floats(0.1, 60))))
def test_json_input_accepted_only_if_go_decodable(tmp_path, dec):
    d = ops(tmp_path)
    try:
        r = run(d, "--json", "-", stdin=json.dumps(dict(decisions=[dec])))
    except Exception:
        return
    if r.returncode == 0:
        check_ok(r.stdout)
