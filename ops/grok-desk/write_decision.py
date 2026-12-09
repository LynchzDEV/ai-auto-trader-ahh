#!/usr/bin/env python3
"""Validate and write decisions/latest.json for the latest request.

  write_decision.py --hold [--reason TEXT]
  write_decision.py --dec 'SYM|LONG|conf=80|lev=10|size=20|sl=3|tp=12|trail=2/1|reason=text' [--dec ...]
      fields: conf (0-100), lev (x), size (% equity as margin), sl / tp (price % from entry), slp / tpp (absolute prices),
              trail=ACTIVATE/DISTANCE (price %), reason=...   actions: LONG SHORT CLOSE HOLD
  write_decision.py --json FILE|-          full decision file (request_id/expires_at auto-filled if missing)
  options: --settings '{"max_positions":3,"min_confidence":65}'   retune within hard caps
           --watch SYM,SYM   add symbols to the next requests (6h)
           --ttl MIN         expiry minutes from now (default 10, max 30)
           --request ID      override request id (default: latest)
           --wait SEC        wait for the desk's result and print it
           --dry             validate only
"""
import argparse, json, math, sys, os, time, datetime as dt, re
OPS = os.path.dirname(os.path.abspath(__file__))
ap = argparse.ArgumentParser(add_help=True, description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
ap.add_argument("--hold", action="store_true"); ap.add_argument("--reason", default="hold")
ap.add_argument("--dec", action="append", default=[]); ap.add_argument("--json")
ap.add_argument("--settings"); ap.add_argument("--watch"); ap.add_argument("--ttl", type=float, default=10)
ap.add_argument("--request"); ap.add_argument("--wait", type=int, default=0); ap.add_argument("--dry", action="store_true")
ap.add_argument("--note", default="")
a = ap.parse_args()

req = json.load(open(f"{OPS}/requests/latest.json"))
now = dt.datetime.now(dt.timezone.utc)
rid = a.request or req["request_id"]
errs, warns = [], []

def parse_dec(s):
    parts = s.split("|")
    if len(parts) < 2: raise ValueError(f"bad --dec {s!r}")
    d = {"symbol": parts[0].strip().upper(), "action": parts[1].strip().upper()}
    for p in parts[2:]:
        if "=" not in p: raise ValueError(f"bad field {p!r}")
        k, v = p.split("=", 1); k = k.strip().lower(); v = v.strip()
        if k in ("conf", "confidence"): d["confidence"] = float(v)
        elif k in ("lev", "leverage"): d["leverage"] = int(v)
        elif k in ("size", "size_pct"): d["size_pct"] = float(v)
        elif k in ("sl", "sl_pct"): d["sl_pct"] = float(v)
        elif k in ("tp", "tp_pct"): d["tp_pct"] = float(v)
        elif k == "slp": d["sl"] = float(v)
        elif k == "tpp": d["tp"] = float(v)
        elif k == "trail":
            x, y = v.split("/"); d["trailing"] = {"activate_pct": float(x), "distance_pct": float(y)}
        elif k == "reason": d["reason"] = v
        else: raise ValueError(f"unknown field {k!r}")
    return d

if a.json:
    df = json.load(sys.stdin if a.json == "-" else open(a.json))
else:
    df = {"decisions": []}
if a.hold:
    df["decisions"] = [{"symbol": "ALLUSDT", "action": "HOLD", "confidence": 0, "reason": a.reason}] + df.get("decisions", [])
for s in a.dec:
    try: df.setdefault("decisions", []).append(parse_dec(s))
    except Exception as e: errs.append(str(e))
if a.settings: df["settings"] = json.loads(a.settings)
if a.watch: df["watch"] = [x.strip().upper() for x in a.watch.split(",") if x.strip()]
if a.note: df["note"] = a.note
df["request_id"] = df.get("request_id") or rid
df["decided_at"] = df.get("decided_at") or now.strftime("%Y-%m-%dT%H:%M:%SZ")
ttl = min(max(a.ttl, 1), 30)
df["expires_at"] = df.get("expires_at") or (now + dt.timedelta(minutes=ttl)).strftime("%Y-%m-%dT%H:%M:%SZ")
if not df.get("decisions") and not df.get("settings") and not df.get("watch"): errs.append("no decisions (use --hold for an explicit no-op)")

caps, st = req["hard_caps"], req["settings"]
cand = {c["symbol"] for c in req["candidates"]}
held = {p["symbol"]: p for p in (req.get("positions") or [])}
exp = dt.datetime.fromisoformat(df["expires_at"].replace("Z", "+00:00"))
if exp <= now: errs.append("expires_at already passed")
if exp - now > dt.timedelta(minutes=caps["max_decision_ttl_mins"]): warns.append("expiry beyond max TTL; desk clamps it")
if df["request_id"] != req["request_id"]: warns.append(f"request_id {df['request_id']} != latest {req['request_id']} (desk accepts only the latest + {1} previous)")
age = (now - dt.datetime.fromisoformat(req["created_at"].replace("Z", "+00:00"))).total_seconds() / 60
if age > 12: warns.append(f"latest request is {age:.0f} min old; is the desk running?")
def bad_types(d):
    """The Go desk decodes the whole file into typed structs: one NaN/Infinity, a fractional leverage or a string number
    makes json.Unmarshal fail and the desk rejects every decision in the file (INV-WD1)."""
    out = []
    isnum = lambda v: isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v)
    for k in ("confidence", "size_pct", "sl_pct", "tp_pct", "sl", "tp"):
        if k in d and not isnum(d[k]): out.append(f"{k} {d[k]!r} is not a finite number")
    if "leverage" in d:
        if isnum(d["leverage"]) and float(d["leverage"]).is_integer(): d["leverage"] = int(d["leverage"])
        else: out.append(f"leverage {d['leverage']!r} is not a whole number")
    tr = d.get("trailing")
    if tr is not None and not (isinstance(tr, dict) and all(isnum(tr.get(k, 0)) for k in ("activate_pct", "distance_pct"))):
        out.append(f"trailing {tr!r} needs finite activate_pct/distance_pct")
    for k in ("symbol", "action", "reason"):
        if k in d and not isinstance(d[k], str): out.append(f"{k} must be a string")
    return out
entries = 0
for d in df.get("decisions", []):
    bt = bad_types(d) if isinstance(d, dict) else ["decision must be an object"]
    if bt: errs.extend(f"{d.get('symbol', '?') if isinstance(d, dict) else '?'}: {x}" for x in bt); continue
    s, act = d.get("symbol", ""), d.get("action", "")
    if act not in ("LONG", "SHORT", "CLOSE", "HOLD"): errs.append(f"{s}: action {act!r} invalid"); continue
    if act == "HOLD": continue
    if not re.fullmatch(r"[A-Z0-9]{2,24}USDT", s): errs.append(f"{s}: bad symbol"); continue
    if act == "CLOSE":
        if s not in held: errs.append(f"{s}: CLOSE but no open position")
        d.setdefault("confidence", 100); continue
    entries += 1
    c = d.get("confidence")
    if c is None or not 0 <= c <= 100: errs.append(f"{s}: confidence 0-100 required")
    elif c < st["min_confidence"]: warns.append(f"{s}: confidence {c} < min_confidence {st['min_confidence']} (desk will reject; safety penalties reduce it further)")
    lev = d.get("leverage", st["max_leverage"])
    if lev < 1 or lev > caps["max_leverage"]: errs.append(f"{s}: leverage {lev} outside 1-{caps['max_leverage']}")
    elif lev > st["max_leverage"]: warns.append(f"{s}: leverage {lev} > current setting {st['max_leverage']}: clamped (raise via --settings)")
    sz = d.get("size_pct", st["max_position_pct"])
    if sz <= 0 or sz > caps["max_position_pct"]: errs.append(f"{s}: size_pct {sz} outside 0-{caps['max_position_pct']}")
    elif sz > st["max_position_pct"]: warns.append(f"{s}: size {sz}% > current setting {st['max_position_pct']}%: clamped")
    if not (d.get("sl_pct", 0) > 0 or d.get("sl", 0) > 0): errs.append(f"{s}: stop loss mandatory (sl=<pct> or slp=<price>)")
    sl = d.get("sl_pct", 0)
    if sl and not (0 < sl <= 20): errs.append(f"{s}: sl_pct {sl} out of range")
    elif sl and sl < st["min_sl_pct"]: warns.append(f"{s}: sl {sl}% < min_sl_pct {st['min_sl_pct']}: desk widens it")
    tr = d.get("trailing")
    has_tp = d.get("tp_pct", 0) > 0 or d.get("tp", 0) > 0
    if not has_tp and not (tr and tr.get("distance_pct", 0) > 0): errs.append(f"{s}: need tp or trailing=ACT/DIST")
    if d.get("tp_pct") and sl and st["min_risk_reward"] and d["tp_pct"] / sl < st["min_risk_reward"]: errs.append(f"{s}: R:R {d['tp_pct']/sl:.2f} < min_risk_reward {st['min_risk_reward']}")
    if s not in cand and s not in held: warns.append(f"{s}: not in this request's candidates; desk fetches it on demand (needs liquid USDT perp)")
    if s in held: errs.append(f"{s}: already open, use CLOSE first")
if len(held) + entries > st["max_positions"]: warns.append(f"{len(held)} open + {entries} new > max_positions {st['max_positions']}: extras rejected (raise via --settings, cap {caps['max_positions']})")
for k_, v in (df.get("settings") or {}).items():
    pass

try: out = json.dumps(df, indent=1, allow_nan=False)
except ValueError as e: errs.append(f"decision file is not strict JSON ({e}); the desk would reject the whole file")
for w in warns: print("WARN:", w, file=sys.stderr)
if errs:
    for e in errs: print("ERROR:", e, file=sys.stderr)
    sys.exit(1)
print(out)
if a.dry: print("(dry run, nothing written)"); sys.exit(0)
os.makedirs(f"{OPS}/decisions/archive", exist_ok=True)
tmp = f"{OPS}/decisions/.latest.tmp"
json.dump(df, open(tmp, "w"), indent=1)
os.replace(tmp, f"{OPS}/decisions/latest.json")
json.dump(df, open(f"{OPS}/decisions/archive/{df['request_id']}-{now.strftime('%H%M%S')}.json", "w"), indent=1)
print(f"written {OPS}/decisions/latest.json (request {df['request_id']}, expires {df['expires_at']})")
if a.wait:
    end = time.time() + a.wait
    while time.time() < end:
        time.sleep(3)
        try: res = json.load(open(f"{OPS}/results/latest.json"))["results"]
        except Exception: continue
        mine = [x for x in res if x["request_id"] == df["request_id"] and x["at"] >= df["decided_at"]]
        want = len([d for d in df.get("decisions", []) if d.get("action") in ("LONG","SHORT","CLOSE","HOLD")]) + (1 if df.get("settings") else 0)
        final = [x for x in mine if x["outcome"] != "pending"]
        if len(final) >= want:
            mine = final
            for x in mine: print(f"RESULT {x['symbol'] or '-'} {x['action']} {x['outcome']}: {x['reason']}")
            break
    else:
        print("no final result yet; check results/latest.json")
