"""Unit test for push_mirror.book(): fast ledger + desk10 ledger merge (run: python3 test_push_mirror.py)."""
import json, os, sqlite3, sys, tempfile, importlib
d = tempfile.mkdtemp()
db = os.path.join(d, "fast.db"); led = os.path.join(d, "ledger.json")
c = sqlite3.connect(db); c.execute("create table account (id int, cash real)"); c.execute("create table positions (symbol text, payload text)")
c.execute("insert into account values (1, 1000)")
c.execute("insert into positions values ('HUSDT', ?)", (json.dumps(dict(symbol="HUSDT", side="long", entry=1.0, qty=100, margin=50, stop=0.9, take=1.2, open_time=1)),))
c.commit(); c.close()
json.dump(dict(initial_equity=1000.0, realized=50.0, positions=[dict(symbol="XUSDT", side="short", entry=2.0, notional=350.0, stop=2.1, take=1.8, open_time=2)]), open(led, "w"))
os.environ.update(MIRROR_DB=db, MIRROR_EXTRA_LEDGER=led, EXTRA_RISK_SCALE=str(3 / 3.5))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
pm = importlib.import_module("push_mirror")
b = pm.book()
assert b["source"] == "fast+desk10" and abs(b["equity"] - 1050) < 1e-9, b
x = [p for p in b["positions"] if p["symbol"] == "XUSDT"][0]
# desk10 share 350/1050 * 3/3.5 = 0.2857 of equity, expressed on fast equity 1050
assert abs(x["notional"] / b["equity"] - 350 / 1050 * 3 / 3.5) < 1e-9, x
assert x["side"] == "short" and x["stop"] == 2.1 and x["open_time"] == 2 and x["src"] == "desk10"
h = [p for p in b["positions"] if p["symbol"] == "HUSDT"][0]
assert h["src"] == "fast", h
open(led, "w").write("{broken")
try:
    pm.book(); raise SystemExit("expected failure on unreadable extra ledger")
except json.JSONDecodeError:
    pass
print("ok")
