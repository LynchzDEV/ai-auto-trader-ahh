"""Last ~20 scanned coins, written to state/last_scans.json and snapshot status."""
import json, os

KEEP = 20

def normalize(item, now_iso=None):
    if not isinstance(item, dict):
        return None
    sym = str(item.get("symbol") or "").strip()
    if not sym:
        return None
    at = str(item.get("at") or now_iso or "").strip()
    return {
        "at": at,
        "symbol": sym,
        "leg": str(item.get("leg") or "rules").strip() or "rules",
        "result": str(item.get("result") or "no signal").strip() or "no signal",
    }

def trim(items):
    out = [x for x in (items or []) if isinstance(x, dict) and x.get("symbol")]
    return out[-KEEP:]

def path_for(desk_dir):
    return os.path.join(desk_dir, "state", "last_scans.json")

def load(desk_dir):
    p = path_for(desk_dir)
    try:
        with open(p) as f:
            raw = json.load(f)
    except Exception:
        return []
    if isinstance(raw, dict):
        raw = raw.get("scans") or []
    return trim(raw)

def save(desk_dir, items):
    p = path_for(desk_dir)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    tmp = p + ".tmp"
    with open(tmp, "w") as f:
        json.dump(trim(items), f)
    os.replace(tmp, p)
    return trim(items)

def append(desk_dir, items, now_iso=None):
    cur = load(desk_dir)
    for it in items or []:
        n = normalize(it, now_iso)
        if n:
            cur.append(n)
    return save(desk_dir, cur)

def result_of(signal=None, opened=False, skipped=None, error=None, missing=False, miss_reason="no closed bar"):
    if skipped:
        s = str(skipped)
        return s if s.lower().startswith("skipped") else "skipped: " + s
    if error and not signal:
        return "skipped: " + str(error)
    if missing:
        return "skipped: " + miss_reason
    if signal:
        return "signal"
    return "no signal"
