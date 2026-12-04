"""Shared fixtures for the pdesk / write_decision property tests (PAPER ONLY, no network).

Every test runs with:
  * engine.BAN_FILE pointed at a temp file (the live pdesk/binance_ban.json is never read or written),
  * urllib.request.urlopen replaced by a fake that fails the test on any unexpected network call.
"""
import json, os, sys
import pytest

HERE = os.path.dirname(os.path.abspath(__file__))
PDESK = os.path.join(os.path.dirname(HERE), "pdesk")
sys.path.insert(0, PDESK)

import engine as E  # noqa: E402
import engine_roll as ER  # noqa: E402


class NoNetwork(Exception):
    pass


@pytest.fixture(autouse=True)
def isolate(tmp_path, monkeypatch):
    monkeypatch.setattr(E, "BAN_FILE", str(tmp_path / "binance_ban.json"))

    def no_net(*a, **k):
        raise NoNetwork("unexpected network call in a test")

    monkeypatch.setattr(E.urllib.request, "urlopen", no_net)
    yield


def desk_cfg(**over):
    c = dict(name="t", strategy=dict(kind="wick", params=dict(w=2.5, v=4, r=10, ksl=3, rr=2, hold_mins=480)),
             initial_equity=1000, risk_pct=2.5, max_leverage=20, max_positions=6, max_notional_x=5,
             daily_loss_halt_pct=20, kill_drawdown_pct=60, universe=dict(top_n=20))
    c.update(over)
    return c


_n = [0]


def make_desk(tmp_path, **over):
    _n[0] += 1
    d = tmp_path / ("desk%d" % _n[0])
    d.mkdir()
    (d / "desk.json").write_text(json.dumps(desk_cfg(**over)))
    D = E.Desk(str(d))
    D.log = lambda m: None
    D.jlog = lambda n, o: None
    D.prem = {}
    D.source = "binance"
    return D
