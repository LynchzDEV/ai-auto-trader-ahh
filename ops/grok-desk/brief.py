#!/usr/bin/env python3
"""Compact brief of the latest desk request. Usage:
  brief.py              overview + candidate table
  brief.py --sym X      full detail for one symbol (5m/15m indicators, recent bars, safety)
  brief.py --rules      also print rules, response schema and Palm's custom prompt
  brief.py --json       raw latest.json
"""
import json, sys, time, datetime as dt, os
OPS = os.path.dirname(os.path.abspath(__file__))
args = sys.argv[1:]
r = json.load(open(f"{OPS}/requests/latest.json"))
if "--json" in args:
    print(json.dumps(r)); sys.exit(0)

def utc(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00"))
def bkk(s): return (utc(s) + dt.timedelta(hours=7)).strftime("%H:%M")
now = dt.datetime.now(dt.timezone.utc)
age = (now - utc(r["created_at"])).total_seconds() / 60
left = (utc(r["expires_at"]) - now).total_seconds() / 60
def g(x, n=4):
    if x is None: return "-"
    if isinstance(x, (int, float)):
        if x == 0: return "0"
        return f"{x:.{n}g}"
    return str(x)
def sgn(x): return ("+" if x >= 0 else "") + f"{x:.1f}"

d, s, k = r["desk"], r["settings"], r["hard_caps"]
if "--sym" in args:
    sym = args[args.index("--sym") + 1].upper()
    c = next((c for c in r["candidates"] if c["symbol"] == sym), None)
    if not c: sys.exit(f"{sym} not in this request; candidates: " + " ".join(x["symbol"] for x in r["candidates"]))
    for tf in ("tf_5m", "tf_15m"):
        t = c.get(tf)
        if t:
            rec = t.pop("recent", [])
            print(tf, json.dumps(t))
            print("  recent [t_utc,o,h,l,c,v]:")
            for b in rec[-8:]:
                print("   ", dt.datetime.fromtimestamp(b[0], dt.timezone.utc).strftime("%H:%M"), *[g(v, 5) for v in b[1:]])
    c.pop("tf_5m", None); c.pop("tf_15m", None)
    print(json.dumps(c))
    sys.exit(0)

print(f"REQUEST {r['request_id']}  made {bkk(r['created_at'])} BKK ({age:.1f} min ago)  decide-by {bkk(r['expires_at'])} BKK ({left:+.1f} min)  PAPER")
if left < 0: print("!! request expired: desk should have written a newer one; re-run in a minute")
print(f"EQUITY {d['equity_usd']}  cash {d['cash_usd']}  unreal {d['unrealized_pnl_usd']}  realized {d['realized_pnl_usd']}  day {d['day_pnl_pct']}%  dd {d['drawdown_pct']}% (peak {d['peak_equity_usd']})  trades {d['closed_trades']}  slots_free {d['slots_free']}/{s['max_positions']}")
if d.get("killed"): print("!! KILLED:", d.get("halt_reason"))
elif d.get("entries_halted_until"): print("!! ENTRIES HALTED until", d["entries_halted_until"], d.get("halt_reason"))
print(f"LIMITS now: lev<={s['max_leverage']} size<={s['max_position_pct']}% margin, risk/trade<={s['max_risk_per_trade_pct']}% eq, minconf {s['min_confidence']}, safety×{s.get('safety_penalty_scale',1)}, minRR {s['min_risk_reward']}, SL {s['min_sl_pct']}-{s['max_sl_pct']}%, minTP {s['min_tp_pct']}% | GP({s['guaranteed_profit_unit']}) {'on' if s['guaranteed_profit'] else 'off'} {s['guaranteed_profit_activate_pct']}->{s['guaranteed_profit_min_pct']} | confirm {'on' if s['signal_confirmation'] else 'off'} {s['signal_confirmation_delay_sec']}s | safety {'on' if s['entry_safety_checks'] else 'off'} | noise-zone {'on' if s['noise_zone_protection'] else 'off'}")
print(f"HARD CAPS: lev {k['max_leverage']}x, size {k['max_position_pct']}%, positions {k['max_positions']}, daily-loss stop {k['daily_loss_pct']}%, drawdown kill {k['max_drawdown_pct']}%")
print()
if r["positions"]:
    print("POSITIONS")
    for p in r["positions"]:
        tr = f" trail {p['trailing']['activate_pct']}/{p['trailing']['distance_pct']}" if p.get("trailing") else ""
        print(f"  {p['symbol']} {p['side'].upper()} {p['leverage']}x entry {g(p['entry'])} mark {g(p['mark'])} pnl {g(p['unrealized_pnl_usd'],3)}$ ({sgn(p['pnl_price_pct'])}% px, ROE {sgn(p['roe_pct'])}%) peak {sgn(p['peak_price_pct'])}% | SL {g(p['stop'])} TP {g(p['take']) if p['take'] else 'none'} liq {g(p['liquidation'])}{tr} | held {p['held_mins']:.0f}m margin {g(p['margin_usd'],4)}$ | {p['entry_reason'][:70]}")
else:
    print("POSITIONS none")
if r["recent_trades"]:
    print("RECENT TRADES " + "; ".join(f"{t['symbol']} {t['side']} {t['net_pnl']:+.2f} ({t['reason']})" for t in r["recent_trades"]))
if r["last_decision_results"]:
    print("LAST RESULTS")
    for x in r["last_decision_results"][-6:]:
        print(f"  {x['at'][11:16]}Z {x['symbol'] or '-'} {x['action']} {x['outcome']}: {x['reason'][:140]}")
sc = r["scanner"]
age_s = (now.timestamp() - sc["updated_ms"] / 1000) / 60 if sc.get("updated_ms") else -1
print(f"\nSCANNER universe {sc.get('universe')}, refreshed {age_s:.0f} min ago (hourly). Top by score: " + " ".join(f"{e['symbol'].replace('USDT','')}({e['score']:.0f})" for e in sc.get("ranking", [])[:12]))
print("\nCANDIDATES  (px | 24h chg/range/vol$M | fund% | OI 1h/4h % signal | 5m: trend ema9v21% macdH rsi atr% vol% L/S score | 15m: trend rsi L/S | agree | safety pen L/S)")
for c in r["candidates"]:
    t5, t15, oi = c.get("tf_5m"), c.get("tf_15m"), c.get("oi")
    head = f"{c['symbol'].replace('USDT','')}[{','.join(c['sources'])}{'#'+str(c['scanner_rank']) if c.get('scanner_rank') else ''}] {g(c['price'])}"
    if c.get("data_error") and not t5:
        print(f"- {head}  DATA ERROR: {c['data_error']}"); continue
    day = f"{sgn(c.get('change_24h_pct',0))}%/{c.get('range_24h_pct',0):.0f}%/{c.get('quote_volume_usd_24h',0)/1e6:.0f}M" if c.get("quote_volume_usd_24h") else "-"
    o = f"{sgn(oi['oi_change_1h_pct'])}/{sgn(oi['oi_change_4h_pct'])} {oi['signal']}" if oi else "OI n/a"
    h = t5["macd_hist"]; hp = t5["macd_hist_prev"]
    mh = ("+" if h > 0 else "-") + ("^" if h > hp else "v")
    l5 = f"{t5['trend']} {sgn(t5['ema_spread_pct'])} {mh} {t5['rsi']:.0f} {t5['atr_pct']:.1f} {t5['vol_ratio_pct']:.0f} {t5['long_score']}/{t5['short_score']}"
    l15 = f"{t15['trend']} {t15['rsi']:.0f} {t15['long_score']}/{t15['short_score']}" if t15 and t15["bars"] else "n/a"
    sl, ss = c.get("entry_safety_long"), c.get("entry_safety_short")
    sf = lambda v: (f"{v['penalty']:.0f}" + ("(" + ",".join(w['filter'] for w in v['warnings'])[:40] + ")" if v['warnings'] else "")) if v else "-"
    print(f"- {head} | {day} | f{c['funding_rate']*100:.3f} | {o} | 5m {l5} | 15m {l15} | {c.get('htf_15m_agrees','-')} | L{sf(sl)} S{sf(ss)}")
if "--rules" in args:
    print("\nRULES"); [print(" -", x) for x in r["rules"]]
    print("\nRESPONSE SCHEMA", json.dumps(r["response_schema"]))
    print("\nCUSTOM PROMPT (Palm)\n" + r["custom_prompt"])
re_ = r.get("rule_engine")
if re_:
    print(f"\nRULE ENGINE {re_.get('strategy')} ACTIVE: desk opens entries itself at 15m and 1h closes. Decider: write --hold only (see STRATEGY.md).")
    print(f"  last scan {re_.get('last_scan_at') or '-'}  signals on last closed 15m bar:")
    for x in re_.get("signals") or []:
        if x.get("error"): print(f"   {x['symbol']:<14} ERROR {x['error'][:70]}"); continue
        print(f"   {x['symbol']:<14} {x['signal']:<5} lw {g(x.get('lower_wick_atr'),3)} uw {g(x.get('upper_wick_atr'),3)} ATR  vol {g(x.get('vol_ratio'),3)}x  rsi {g(x.get('rsi'),3)}  {x.get('outcome','')}")
    for iv, st in (re_.get("by_interval") or {}).items():
        print(f"  [{iv}] last scan {st.get('scanned_at') or '-'}  signals on last closed {iv} bar:")
        for x in st.get("signals") or []:
            if x.get("error"): print(f"   {x['symbol']:<14} ERROR {x['error'][:70]}"); continue
            print(f"   {x['symbol']:<14} {x['signal']:<5} lw {g(x.get('lower_wick_atr'),3)} uw {g(x.get('upper_wick_atr'),3)} ATR  vol {g(x.get('vol_ratio'),3)}x  rsi {g(x.get('rsi'),3)}  {x.get('outcome','')}")
    print(f"\nTO DECIDE (rule mode): {OPS}/write_decision.py --hold --reason 'rule mode: <one-line status>'")
else:
    print(f"\nTO DECIDE: {OPS}/write_decision.py --dec 'SYMBOLUSDT|LONG|conf=80|lev=10|size=20|sl=3|tp=12|reason=...'  (or --hold). Details: brief.py --sym X | --rules")
