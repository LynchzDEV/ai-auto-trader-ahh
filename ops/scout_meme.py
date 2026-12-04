#!/usr/bin/env python3
"""Scout USDT-M meme / high-vol perps for the meme paper desk.

Paper only. No API keys. Does not touch the main desk config or ledger.
Writes picks + reasons to a log and optionally updates paper-meme.json.
Never changes db_path. Keeps any symbol that still has an open position
or a pending entry until it is flat.
"""
from __future__ import annotations

import argparse
import json
import math
import os
import sqlite3
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone, timedelta
from pathlib import Path
from typing import Any

_HERE = Path(__file__).resolve().parent
OPS = Path(os.environ.get("AHH_OPS", _HERE))
SRV = Path(os.environ.get("AHH_SERVER", _HERE.parent / "server"))
CFG_PATH = SRV / "paper-meme.json"
LOG_DIR = OPS / "logs"
SCOUT_LOG = LOG_DIR / "scout.jsonl"
SCOUT_LATEST = LOG_DIR / "scout-latest.json"
RELOAD_FLAG = OPS / "meme.reload"
UA = "passive-income-ahh/paper-scout"
FAPI = os.environ.get("AHH_FAPI_BASE", "https://www.binance.com").rstrip("/")

MAIN_DESK_EXCLUDE = {"BTCUSDT", "ETHUSDT", "SOLUSDT", "BNBUSDT", "XRPUSDT"}
# Stable / fiat-like, should never be "meme" picks
EXCLUDE_BASE = {
    "USDT", "USDC", "FDUSD", "BFUSD", "TUSD", "DAI", "USDP", "USD1", "USDE", "BUSD",
}
MAX_SYMBOLS = 8
MIN_QUOTE_VOLUME = 20_000_000  # 24h notional USD
MIN_TRADES = 8_000
MIN_LISTED_DAYS = 30
GECKO = "https://api.coingecko.com/api/v3/coins/markets?vs_currency=usd&category=meme-token&order=volume_desc&per_page=250&page=1"
ICT = timezone(timedelta(hours=7))


def now_ict() -> datetime:
    return datetime.now(ICT)


def http_json(url: str, timeout: float = 20) -> Any:
    req = urllib.request.Request(
        url,
        headers={"User-Agent": UA, "Accept": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode())


def load_held(db_path: Path) -> tuple[set[str], set[str]]:
    """Open positions and pending entries that must stay on the list."""
    open_syms: set[str] = set()
    pending: set[str] = set()
    if not db_path.is_file():
        return open_syms, pending
    con = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
    try:
        for (symbol,) in con.execute("SELECT symbol FROM positions"):
            if symbol:
                open_syms.add(symbol.upper())
        row = con.execute("SELECT payload FROM session_state WHERE id=1").fetchone()
        if row:
            state = json.loads(row[0])
            for sym, pend in (state.get("pending") or {}).items():
                if pend:
                    pending.add(sym.upper())
    finally:
        con.close()
    return open_syms, pending


def gecko_meme_bases() -> tuple[set[str], str]:
    try:
        rows = http_json(GECKO, timeout=15)
    except Exception as exc:
        return set(), f"coingecko unavailable: {exc}"
    bases = set()
    for row in rows or []:
        sym = str(row.get("symbol") or "").upper().replace("-", "")
        if sym:
            bases.add(sym)
    return bases, f"coingecko meme-token ({len(bases)} coins)"


def match_gecko(base_asset: str, gecko_bases: set[str]) -> bool:
    b = base_asset.upper()
    if b in gecko_bases:
        return True
    for prefix in ("1000", "10000", "1000000", "1M", "1MBABY"):
        if b.startswith(prefix) and b[len(prefix):] in gecko_bases:
            return True
    return False


def is_meme_subtype(sub) -> bool:
    if isinstance(sub, list):
        return any(str(x).lower() == "meme" for x in sub)
    return str(sub or "").lower() == "meme"


def fetch_universe() -> tuple[list[dict], list[str]]:
    notes = []
    info = http_json(f"{FAPI}/fapi/v1/exchangeInfo", timeout=25)
    tickers = http_json(f"{FAPI}/fapi/v1/ticker/24hr", timeout=25)
    tmap = {t["symbol"]: t for t in tickers}
    gecko_bases, gecko_note = gecko_meme_bases()
    notes.append(gecko_note)
    notes.append(f"binance exchangeInfo {len(info.get('symbols') or [])} symbols, ticker24hr {len(tickers)}")
    now_ms = int(time.time() * 1000)
    min_onboard = now_ms - MIN_LISTED_DAYS * 24 * 3600 * 1000
    out = []
    for s in info.get("symbols") or []:
        sym = s.get("symbol") or ""
        if s.get("contractType") != "PERPETUAL":
            continue
        if s.get("status") != "TRADING":
            continue
        if s.get("quoteAsset") != "USDT":
            continue
        if s.get("underlyingType") != "COIN":
            continue
        if sym in MAIN_DESK_EXCLUDE:
            continue
        if s.get("baseAsset") in EXCLUDE_BASE:
            continue
        t = tmap.get(sym)
        if not t:
            continue
        qv = float(t.get("quoteVolume") or 0)
        ntrades = int(t.get("count") or 0)
        last = float(t.get("lastPrice") or 0)
        high = float(t.get("highPrice") or 0)
        low = float(t.get("lowPrice") or 0)
        chg = float(t.get("priceChangePercent") or 0)
        rng = ((high - low) / last * 100) if last > 0 else 0.0
        onboard = int(s.get("onboardDate") or 0)
        listed_days = (now_ms - onboard) / 86400000 if onboard else 0
        meme_binance = is_meme_subtype(s.get("underlyingSubType"))
        meme_gecko = match_gecko(s.get("baseAsset") or "", gecko_bases)
        out.append({
            "symbol": sym,
            "base": s.get("baseAsset"),
            "quote_volume": qv,
            "trades": ntrades,
            "change_pct": chg,
            "range_pct": rng,
            "last": last,
            "listed_days": listed_days,
            "onboard": onboard,
            "meme_binance": meme_binance,
            "meme_gecko": meme_gecko,
            "meme": bool(meme_binance or meme_gecko),
            "reject": None,
        })
    # mark rejects
    for c in out:
        reasons = []
        if c["quote_volume"] < MIN_QUOTE_VOLUME:
            reasons.append(f"volume {c['quote_volume']:.0f} < {MIN_QUOTE_VOLUME}")
        if c["trades"] < MIN_TRADES:
            reasons.append(f"trades {c['trades']} < {MIN_TRADES}")
        if c["onboard"] and c["onboard"] > min_onboard:
            reasons.append(f"listed only {c['listed_days']:.1f}d, need {MIN_LISTED_DAYS}d history")
        if reasons:
            c["reject"] = "; ".join(reasons)
    notes.append(f"USDT-M coin perps considered {len(out)}")
    return out, notes


def score(c: dict) -> float:
    vol = math.log10(max(c["quote_volume"], 1.0))
    # typical liquid meme: log10(2e7)=7.3, log10(1e9)=9
    vol_n = max(0.0, min(1.0, (vol - 7.0) / 2.5))
    rng_n = max(0.0, min(1.0, c["range_pct"] / 40.0))
    mom_n = max(0.0, min(1.0, abs(c["change_pct"]) / 30.0))
    raw = 0.45 * vol_n + 0.35 * rng_n + 0.20 * mom_n
    if c["meme"]:
        raw *= 1.25
    return raw


def reason(c: dict) -> str:
    tags = []
    if c["meme_binance"]:
        tags.append("binance Meme")
    if c["meme_gecko"]:
        tags.append("coingecko meme-token")
    if not tags:
        tags.append("high-vol coin perp")
    return (
        f"{', '.join(tags)}; 24h vol ${c['quote_volume']/1e6:.1f}M, "
        f"range {c['range_pct']:.1f}%, change {c['change_pct']:+.1f}%, "
        f"{c['trades']} trades, listed {c['listed_days']:.0f}d, score {c['score']:.3f}"
    )


def pick(cands: list[dict], held: set[str], cap: int) -> list[dict]:
    by_sym = {c["symbol"]: c for c in cands}
    eligible = [c for c in cands if not c["reject"]]
    for c in eligible:
        c["score"] = score(c)
    # Prefer meme-tagged; fill with high-vol if fewer than 6 memes
    memes = sorted([c for c in eligible if c["meme"]], key=lambda x: -x["score"])
    others = sorted(
        [c for c in eligible if not c["meme"] and (c["range_pct"] >= 12 or abs(c["change_pct"]) >= 8)],
        key=lambda x: -x["score"],
    )
    chosen: list[dict] = []
    seen = set()

    def add(c: dict, why_extra: str = ""):
        if c["symbol"] in seen:
            return
        if len(chosen) >= cap and c["symbol"] not in held:
            return
        row = dict(c)
        row["reason"] = reason(c) + (("; " + why_extra) if why_extra else "")
        row["held"] = c["symbol"] in held
        chosen.append(row)
        seen.add(c["symbol"])

    # Always keep open/pending first, even if they failed filters
    for sym in sorted(held):
        if sym in by_sym:
            c = dict(by_sym[sym])
            c["score"] = score(c) if c.get("quote_volume") else 0
            extra = "kept: open position or pending entry"
            if c.get("reject"):
                extra += f" (would have been excluded: {c['reject']})"
            add(c, extra)
        else:
            chosen.append({
                "symbol": sym,
                "score": 0,
                "quote_volume": 0,
                "range_pct": 0,
                "change_pct": 0,
                "trades": 0,
                "listed_days": 0,
                "meme": False,
                "meme_binance": False,
                "meme_gecko": False,
                "held": True,
                "reason": "kept: open position or pending entry (not in current universe)",
                "reject": None,
            })
            seen.add(sym)

    for c in memes:
        add(c)
    if len(chosen) < 6:
        for c in others:
            add(c, "fill: high-vol non-meme to reach 6")
            if len(chosen) >= 6:
                break
    # If still short, take next eligible by score regardless of meme tag
    if len(chosen) < 6:
        rest = sorted(eligible, key=lambda x: -x["score"])
        for c in rest:
            add(c, "fill: next liquid coin perp")
            if len(chosen) >= 6:
                break
    # Rank remaining slots by score among already not chosen memes (already added in score order)
    return chosen[: max(cap, len(held))]


def atomic_write_config(path: Path, cfg: dict) -> None:
    tmp = path.with_name(path.name + ".tmp")
    data = json.dumps(cfg, indent=2) + "\n"
    tmp.write_text(data)
    os.replace(tmp, path)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--apply", action="store_true", help="write paper-meme.json and maybe request reload")
    ap.add_argument("--dry-run", action="store_true", help="log picks but do not touch the config")
    args = ap.parse_args()
    apply = not args.dry_run

    LOG_DIR.mkdir(parents=True, exist_ok=True)
    cfg = json.loads(CFG_PATH.read_text())
    db_path = Path(cfg.get("db_path") or "data/paper-meme.db")
    if not db_path.is_absolute():
        db_path = SRV / db_path
    open_syms, pending = load_held(db_path)
    held = open_syms | pending

    cands, notes = fetch_universe()
    picks = pick(cands, held, MAX_SYMBOLS)
    new_symbols = [p["symbol"] for p in picks]
    old_symbols = [s.upper() for s in (cfg.get("symbols") or [])]
    added = [s for s in new_symbols if s not in old_symbols]
    dropped = [s for s in old_symbols if s not in new_symbols]
    changed = set(new_symbols) != set(old_symbols)

    report = {
        "ts": now_ict().isoformat(timespec="seconds"),
        "sources": [
            f"{FAPI}/fapi/v1/exchangeInfo",
            f"{FAPI}/fapi/v1/ticker/24hr",
            "https://api.coingecko.com/api/v3/coins/markets?category=meme-token",
        ],
        "notes": notes,
        "filters": {
            "max_symbols": MAX_SYMBOLS,
            "min_quote_volume": MIN_QUOTE_VOLUME,
            "min_trades": MIN_TRADES,
            "min_listed_days": MIN_LISTED_DAYS,
            "exclude_main_desk": sorted(MAIN_DESK_EXCLUDE),
        },
        "held_open": sorted(open_syms),
        "held_pending": sorted(pending),
        "old_symbols": old_symbols,
        "new_symbols": new_symbols,
        "added": added,
        "dropped": dropped,
        "changed": changed,
        "picks": [
            {
                "rank": i + 1,
                "symbol": p["symbol"],
                "score": round(float(p.get("score") or 0), 4),
                "quote_volume_usd": p.get("quote_volume"),
                "range_pct": round(float(p.get("range_pct") or 0), 2),
                "change_pct": round(float(p.get("change_pct") or 0), 2),
                "trades": p.get("trades"),
                "listed_days": round(float(p.get("listed_days") or 0), 1),
                "meme": p.get("meme"),
                "held": p.get("held"),
                "reason": p.get("reason"),
            }
            for i, p in enumerate(picks)
        ],
        "applied": False,
        "reload": False,
    }

    if apply:
        if changed:
            cfg["symbols"] = new_symbols
            atomic_write_config(CFG_PATH, cfg)
            RELOAD_FLAG.write_text(now_ict().isoformat() + "\n")
            report["applied"] = True
            report["reload"] = True
        else:
            report["applied"] = True
            report["reload"] = False
            report["notes"].append("symbol set unchanged; no reload")
    else:
        report["notes"].append("dry-run; config not written")

    with SCOUT_LOG.open("a") as f:
        f.write(json.dumps(report, ensure_ascii=False) + "\n")
    SCOUT_LATEST.write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n")
    print(json.dumps(report, indent=2, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:
        err = {"ts": now_ict().isoformat(timespec="seconds"), "error": str(exc)}
        LOG_DIR.mkdir(parents=True, exist_ok=True)
        with SCOUT_LOG.open("a") as f:
            f.write(json.dumps(err) + "\n")
        print(json.dumps(err, indent=2), file=sys.stderr)
        raise
