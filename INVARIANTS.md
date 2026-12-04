# Invariants, property tests and counterexamples (AT-17)

PAPER ONLY. Every test here runs offline. Exchanges are faked (Go `http.RoundTripper`, Python monkeypatched `urlopen`/`get`).
The shared Binance ban file is redirected to a temp file: Go `TestMain` in `server/grokdesk/zz_fake_test.go`, Python autouse
fixture in `ops/grok-desk/tests/conftest.py`. A test can never write the live `pdesk/binance_ban.json`.

## How to run

```bash
cd server && go test ./paper ./grokdesk ./trader ./debate ./market -run 'Prop|Counterexample|Binance|Rules|Unsupported' -count=1
python -m pytest ops/grok-desk/tests -q          # needs pytest, hypothesis, numpy
cd server/formal/banfile && ./run.sh              # TLC (tla2tools.jar, Java 17+); results in results.txt
```

Status words:
- **proven**: model-checked exhaustively with TLC.
- **exhaustive**: every case of a finite domain enumerated.
- **checked**: property-based, random inputs (testing/quick or seeded loops in Go, hypothesis in Python). Run counts are in the tests.
- **refuted**: a counterexample was found. Each one is listed under Counterexamples with its status.

## Invariants

### Paper broker (`server/paper`, used by main/hf/fast and the sims)

| ID | Invariant | Status | Test |
|---|---|---|---|
| L1 | equity = cash + Σ(margin + unrealized) | checked (400 seeds × 120 random ops) | TestPropLedgerIdentityRandomOps |
| L2 | equity = initial + realized + unrealized − open entry fees − open funding | checked | same |
| L3 | realized = Σ trade net PnL; fee and funding totals reconcile | checked | same |
| L4 | liquidation counter = liquidations in the trade log | checked | same |
| L5 | one position per symbol, keyed by its symbol, qty and margin > 0 | checked | same |
| L6 | Equity fast paths (0/1/2 positions) and the sorted symbol list equal the general path | checked | TestPropSymbolsSortedAndUnique |
| P1 | with zero costs a long makes qty·(exit−entry) and a short qty·(entry−exit) | checked | TestPropPnLSignLongShort |
| F2 | funding is idempotent per timestamp and never charged before the open | checked | TestPropFundingIdempotent |
| X1 | an intrabar exit price was actually traded in that bar (the open, or inside [low, high]) | checked | TestPropIntrabarExitReachable |
| X2 | a stop between the open and the liquidation price fills before liquidation | **refuted → fixed** (C1) | TestPropIntrabarStopBeforeLiquidation |
| X3 | a bar opening beyond the target fills the target at the open | **refuted → fixed** (C2) | TestPropIntrabarGapThroughTarget |
| R1 | CheckOpen rejects duplicate symbols, entries past MaxOpenPositions (counting queued ones), leverage above the cap, notional below the minimum, and R:R below the minimum | checked | TestPropCheckOpenGuards |
| R2 | an accepted stop/target is on the correct side of the entry, even with MinRiskReward = 0 | **refuted → fixed** (C3) | TestPropCheckOpenStopSideWithZeroRR |
| D1 | Save → Load replays the same equity, trades, positions and flags | checked | TestPropStoreRoundTripDeterministic |
| T1 | RollDay's integer fast path keys days like `time.Format("2006-01-02")` in UTC | checked | TestPropRollDayKey |

### Grok desk (`server/grokdesk`: main/hf/fast)

| ID | Invariant | Status | Test |
|---|---|---|---|
| B1 | no request reaches Binance while the shared ban file says banned, including a ban written by another process a moment ago | **refuted → fixed** (C6); proven in TLA+ | TestPropNoBinanceRequestWhileBanned, BanFile.tla `NoCallDuringBan` |
| B2 | the ban file only ever extends | **refuted → fixed** (C7, C10); proven in TLA+ for Go+Go+Python | TestPropBanRecordOnlyExtends, BanFile.tla `NoShrink` |
| B3 | a "banned until" time in seconds or milliseconds is honoured | **refuted → fixed** (C8) | TestPropBanUntilSecondsOrMillis |
| B4 | a Binance 418/429 is final: exactly one request, and the ban is recorded for every desk | checked (failed under the pre-AT-10 mutation) | TestProp418IsFinal |
| S1 | rule klines and scanner tickers retry Binance 4 times before falling back to Gate | exhaustive (0–5 failures × 2 call sites) | TestBinanceRetriedFourTimesBeforeGate |
| S2 | trailingRun returns a gap-free suffix ending at the last bar, for any input including empty | **refuted → fixed** (C4) | TestPropTrailingRun, TestRulesScanEmptyKlinesNoPanic |
| S3 | ruleIntervals lists each configured leg interval exactly once | checked; unsupported intervals are dropped silently (C18) | TestPropRuleIntervals, TestUnsupportedLegIntervalIsDropped |
| K1 | while the kill file exists no entry is accepted, from a decision or a rule | **refuted → fixed** (C5) | TestPropKillFileBlocksEntries |
| E1 | at most Settings.MaxPositions open (≤ Caps.MaxPositions) | checked | TestPropEntrySizingSlotsStops |
| E2 | per-interval rule slot cap | checked | same |
| E3 | one position per symbol | checked | same |
| E4 | leverage ≤ Settings.MaxLeverage | checked | same |
| E5 | stop on the losing side, target on the winning side | checked | same |
| E6 | loss at the stop (fees and slippage included) ≤ MaxRiskPerTradePct; rule price-move loss ≤ risk_pct | **refuted → fixed** for rules (C11) | same |
| M1 | the stop only ever moves in the trade's favour | checked | TestPropManagePositionBars |
| M2 | a stop exit is labelled trailing_stop iff the trail moved the stop | checked (failed under the 1343880 mutation) | same |
| M3 | bars at or before the entry bar never close the position | checked | same |
| M4 | ledger identity after every bar | checked | same |
| F1 | every funding settlement while a position is open is charged once | **refuted, not fixed** (C16) | TestCounterexampleFundingMissedSettlements |
| G1 | 0 ≤ applied safety penalty ≤ raw penalty; the full penalty applies past the stability threshold | checked | TestPropSafetyPenaltyBounds |
| C1 | any settings patch in a decision file merges to settings inside the hard caps | checked | TestPropSettingsMergeWithinCaps |

### pdesk Python engine (`ops/grok-desk/pdesk`: desk4–9) and `write_decision.py`

| ID | Invariant | Status | Test |
|---|---|---|---|
| PE1 | open_pos: 1 ≤ leverage ≤ max_leverage | checked (300 examples) | test_open_pos_sizing_and_stops |
| PE2 | stop on the losing side, target on the winning side | checked | same |
| PE3 | notional ≤ max_notional_x · equity | checked | same |
| PE4 | price-move loss at the stop ≤ risk_pct · risk_mult of equity | checked | same |
| PE5 | margin ≤ equity | checked | same |
| PE6 | the stop sits before the liquidation price | checked | same |
| PL1 | equity = initial + Σ trade net + open (gross − entry fee − funding) | checked | test_ledger_identity_random_ops |
| PL2 | fee and funding totals reconcile | checked | same |
| PL3 | one position per symbol | checked | same |
| PF1 | a long pays a positive funding rate, a short receives it, each settlement is charged once | checked | test_funding_sign_through_manage |
| PF2 | a settlement whose record is published late is still charged | **refuted, not fixed** (C19) | test_funding_not_skipped_when_record_late (xfail strict) |
| PM1 | the stop never loosens | checked | test_manage_stop_first_and_reachable |
| PM2 | the exit price was traded (slippage removed) | checked | same |
| PM3 | a 1m bar touching both the stop and the target exits at the stop | checked | same |
| PM4 | prices traded before the fill never close the position | **refuted, not fixed** (C14) | test_entry_minute_prefill_range_does_not_close (xfail strict) |
| PM5 | the trailing label matches whether the trail moved the stop | **refuted, not fixed** (C15) | test_trailed_stop_below_entry_labelled_trailing (xfail strict) |
| PK1 | one position per symbol after a cycle | checked | test_cycle_honours_kill_halt_slots_dupes |
| PK2 | kill flag, kill file, daily halt or a stale bar means no new entry | checked | same |
| PK3 | max_positions | checked | same |
| PK4 | the drawdown kill flattens everything | checked | test_drawdown_kill_flattens_everything |
| PB1 | no Binance request while banned | checked | test_no_binance_request_while_banned |
| PB2 | 418/429 is final (one request) | checked | test_ban_answer_is_final_and_only_extends |
| PB3 | the ban file only extends, including under concurrent writers | **refuted → fixed** (C8, C9, C10) | same, test_concurrent_ban_writers_keep_the_max |
| PB4 | a stated "banned until" (seconds or ms) is honoured | **refuted → fixed** (C8) | test_ban_answer_is_final_and_only_extends |
| PR1 | bars_from_1m equals a naive resample of the trailing gap-free run, ending at the last closed minute | checked | test_bars_from_1m_matches_naive |
| PR2 | the volume ratio uses the 20 bars before the signal bar; only the numerator moves | checked | test_feats_volume_ratio_excludes_signal_bar |
| PR3 | stretch = −side · 24h return | checked | test_stretch_sign |
| WD1 | exit 0 ⇒ the output is strict JSON the Go desk can decode (no NaN/Infinity, integer leverage) | **refuted → fixed** (C13) | test_accepted_decisions_are_valid, test_json_input_accepted_only_if_go_decodable |
| WD2–6 | exit 0 ⇒ valid action; confidence 0–100; leverage and size inside the hard caps; stop present; R:R ≥ min; no second entry on a held symbol | checked | same |
| WD7 | `--dry` writes nothing | checked | same |

### Legacy live engine and shared code (`server/trader`, `server/debate`, `server/market`)

| ID | Invariant | Status | Test |
|---|---|---|---|
| LT1 | every bullish, bearish or close spelling maps to one direction class; anything else is hold | checked (20k strings) | TestPropNormalizeActionDirection |
| LT2 | peak P&L = max P&L of the current position instance (same entry) since open or clear | checked (500 seeds × 200 ops) | TestPropPeakPnLTiedToEntry |
| LT3 | no new position once len(positions) ≥ MaxPositions (default 3) | checked | TestPropEnforceMaxPositions |
| LT4 | traded SL/TP are positive and within the floors and ceiling; an accepted open keeps TP/SL ≥ MinRiskRewardRatio | checked | TestPropSLTPAdjustAndValidate |
| LT4b | "an SL above 10% will be validated" | **refuted, not fixed** (C17) | TestCounterexampleLegacyWideStopSkipsValidation |
| LT5 | weak-volume compares the last completed candle with the median of the 5 before it | checked | TestPropWeakVolumeUsesCompletedCandlesAndMedian |
| MK1 | move maturity scales with the timeframe and the score matches the label | checked | TestPropMoveMaturityScalesWithTimeframe |
| DP1 | parseDecisions returns exactly the decisions of any validly wrapped JSON array | **refuted → fixed** (C12) | TestPropParseDecisionsWrappingInvariant |
| DP2 | text without a JSON array never yields an entry | checked | TestPropParseDecisionsNoJSONIsWait |

### TLA+ model: shared Binance ban file (`server/formal/banfile/BanFile.tla`)

The model has two Go desks and one Python desk sharing the ban file. Each process can call Binance, get a 418 with a random "until",
and record it. Time advances. Go runs in mode `cache` (old: 3 s in-memory cache, compare with memory) or `locked` (new: re-read
under flock). Python runs in mode `reread` (old: re-read, compare, unlocked write) or `locked` (new).

| Config | NoCallDuringBan | NoShrink | States |
|---|---|---|---|
| old (Go cache, Py reread) | **violated** | **violated** | 114 / 405 |
| gofixed (Go locked, Py unlocked) | holds (12,937 states) | **violated**: Python's unlocked read-compare-write races a Go write | 1,517 |
| allfixed (both locked), MaxT=3 | holds | holds | 4,080 (exhaustive) |
| allfixed, MaxT=5 | holds | holds | 30,352 (exhaustive) |

Lean was not used. Every other invariant is about floating-point arithmetic over real data paths, where randomized checks
against the real code say more than a proof about an idealized model.

## Counterexamples

Each counterexample is a bug. Severity is for the paper desks: Medium can move a ledger materially; Low or Latent cannot today.
Fixed means fixed in this PR's code. The running desks keep the binaries and processes they loaded: nothing was rebuilt or restarted.

| # | Where | Bug (minimal repro) | Severity | Status |
|---|---|---|---|---|
| C1 | paper/broker.go stopExit | A long at 33x: entry 547.773, stop 544.558, liquidation 532.834. Bar o/h/l 547.773/548.321/531.959 is booked as a **liquidation** (−100% margin) although the stop is reached first. This overstates losses on crash bars at 10–33x. | Medium | fixed |
| C2 | paper/broker.go stopExit | A long, take = entry·1.06, stop = entry·0.97. The bar opens above the take, then dips below the stop, and is booked as a stop_loss. | Low | fixed |
| C3 | paper/risk.go rewardOK | With MinRiskReward = 0, CheckOpen accepted a long with its stop above the entry. | Latent | fixed |
| C4 | grokdesk/rules.go runRulesTF | A symbol whose klines come back empty indexed `closed[-1:]`: a panic that kills the desk process. | Medium | fixed (trailingRun) |
| C5 | grokdesk/decide.go preCheckEntry | Decision entries ignored the KILL file until the next cycle had set Killed. | Medium-low | fixed |
| C6 | grokdesk/banfile.go | The 3 s ban cache let Binance calls through right after another desk recorded a 418. Each such call can extend the IP ban. | Medium | fixed (read every call) |
| C7 | grokdesk/banfile.go | sharedBanRecord compared with its in-memory copy, so it could overwrite another desk's longer ban with a shorter one. Pre-fix repro: 1796410190759 → 1796407371759. | Medium | fixed |
| C8 | banfile.go, pdesk engine.py | A 10-digit "banned until" (seconds) was read as milliseconds (1970), so the ban was ignored. Python repro: stated now+1 s gives until = 1796466429 ms. | Latent | fixed (Go and Python) |
| C9 | banfile.go, engine.py | Every writer used the same `binance_ban.json.tmp`. Two writers interleave, and a half-written file reads as "no ban". | Low | fixed (unique temp file and rename) |
| C10 | Go + Python together | An unlocked read-compare-write in Python races Go's write and shrinks the ban (TLA+ trace, config gofixed). | Low-medium | fixed (both take flock on `binance_ban.json.lock`) |
| C11 | grokdesk/rules.go ruleEntry | Sized on the signal's raw sl_pct, while execEntry clamps the stop to the settings. Repro: price-move loss 48.84 > 3.92% of 996.80. | Latent | fixed (clamp before sizing) |
| C12 | debate/engine.go parseDecisions | A reasoning string containing `}]`, or smart quotes `“…”`, turns a valid 3-decision answer into one "JSON parsing failed" wait. | Low | fixed (strict json.Decoder pass first) |
| C13 | ops/grok-desk/write_decision.py | `--dec 'BTCUSDT\|LONG\|conf=80\|lev=5\|size=nan\|sl=2\|tp=6'` or `--json` with `"leverage": 2.5` exits 0 and writes NaN or 2.5. Go's json.Unmarshal then rejects the **whole** decision file, CLOSEs included. Even `HOLD conf=nan` does it. | Low-medium | fixed (finite and integer checks, `allow_nan=False`) |
| C14 | pdesk engine.py manage() | open_pos sets last_1m to the start of the entry minute, so the whole entry-minute 1m bar is judged, including prices that traded **before** the fill. desk6/7/8 fill 3–25 s into the minute right after a wick. Repro: fill 100 at +20 s, minute low 97 at +5 s, stop 98: closed at the stop. | Medium-low | not fixed (would change behaviour and backtest parity; needs a decision) |
| C15 | pdesk engine.py | The exit label comes from stop vs entry, so a trailed stop still below the entry is booked as stop_loss. Go uses a Trailed flag. | Low | not fixed |
| C16 | grokdesk/desk.go applyFunding | Charges at most one settlement per wake, so settlements missed while the box VM is paused are never charged. It uses premiumIndex.lastFundingRate and the current mark, not the settled values. Repro: 1h perp, settlements t0..t0+3h, wake at t0+3h59m: one charge. | Low | not fixed |
| C17 | trader/engine.go | Legacy live engine: getSLTPPercentages logs "SL > 10% will be validated", but validateRiskRewardRatioPct skips any SL > 20%. An AI SL of 35% is accepted. Not used by the paper desks. | Low | not fixed (live path) |
| C18 | grokdesk/rules.go ruleIntervals | A leg with `"interval": "30m"` (or any unsupported value) is silently never scanned. | Low | documented |
| C19 | pdesk engine.py manage() | If fundingRate hasn't published the settlement when asked, paid = 0 and next_funding still advances, so that settlement is never charged. | Low | not fixed |

## Bugs fixed in the past, turned into property tests

**16 historical bug fixes now have property tests:**

| Fix | Bug | Property test | Run on pre-fix code |
|---|---|---|---|
| 31f57c6 | rule klines went straight to Gate (no Binance retry) | S1 TestBinanceRetriedFourTimesBeforeGate | mutation Tries 4→1: **fails** |
| d46ac0b | scanner tickers went straight to Gate | S1 (Tickers half) | same mutation: **fails** |
| 759bc60 | rules-scan did not list every interval | S3 TestPropRuleIntervals | not run |
| 1343880 | trailing-stop exits labelled stop_loss | M2 TestPropManagePositionBars | mutation (no relabel): **fails** |
| AT-10, synced in c11f582 | Go desks retried Binance during a 418 | B4 TestProp418IsFinal, B1 | mutation (418 not final, = cdd3661): **fails** (5 requests, want 1) |
| AT-10 (box CHANGELOG) | engine.py could shorten the shared ban | PB3 test_ban_answer_is_final_and_only_extends | that test also **fails** on c11f582 engine.py (seconds format, C8) |
| 7565b2a | AI action spellings compared literally | LT1 | function did not exist before; not run |
| 6eaaa21 | stale peak P&L from an earlier position | LT2 | not run (inline before) |
| c133c2b | peak cache not cleared on a new open | LT2 | not run |
| bdfa5ca | max positions not enforced in the cycle | LT3 | not run |
| c9ea0e7 | SL/TP not adjusted to the min R:R | LT4 | not run |
| 395a8ad | R:R validation blocked trades with bad AI SL/TP | LT4 | not run |
| a667711 | min SL 3% and TP for 3:1 | LT4 | not run |
| 008cacd | volume check used the forming candle | LT5 | not run |
| a592086 | volume mean distorted by spikes | LT5 | not run |
| 9cf5cdb | move maturity not scaled by timeframe | MK1 | not run |

The bugs this PR found and fixed (C1–C13) also each fail their test on the pre-fix code:
- broker.go@c11f582: X2 and X3 fail.
- risk.go@c11f582: R2 fails.
- decide.go@c11f582: K1 fails.
- banfile.go@c11f582: B1, B2 and B3 fail.
- rules.go without the empty guard: S2 panics.
- rules.go without the clamp: E6 fails.
- debate/engine.go@c11f582: DP1 fails.
- write_decision.py@c11f582: WD1 fails.
- engine.py@c11f582: PB3 and PB4 fail.

Already covered by example tests (left as they are): 81bf009 (mark = 0 false trailing stop; websocket_price_test.go),
23dfed2 (SL retry on closed positions; sl_retry_test.go), 28b0f58/fdc8c05/289a134 (PnL consistency; pnl_test.go,
pnl_consistency_test.go), 093cdef (raw % for trailing and drawdown; raw_pct_consistency_test.go).

Not turned into tests:
- Most of the 195 commits whose message says fix/bug/race/crash are UI/CSS, CI, docs, logging, AI prompt wording, timeouts,
  or tuning a threshold. None of those has a behavioural property to state.
- Live-exchange-only paths: Binance algo orders, WebSocket lifecycle, order cancellation, -4005 quantity, testnet mocks. Testing
  them would mean driving a live or testnet exchange, which is out of bounds.
- Fixes inside large AI-calling methods with no seam:
  - eb849af and 854fe8d (smart-find fence stripping). The same class of bug is now property-tested in the debate parser, DP1/C12.
  - d95f9eb (daily loss reset on resume).
- 31f57c6's stale window (4 → 5.5 min) is a tuning value.
- The scan_at_close ranking fix needs the wall clock.
