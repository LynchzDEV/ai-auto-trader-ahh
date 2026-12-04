# Desk UI v2: research (2026-12-04)

Goal from Palm: chart-first, no summed money (each desk is its own 1,000 USDT pool racing to 2,000), a real mobile app feel, foldable/dual-pane support, modern libraries (Aceternity, Magic UI, shadcn...). Read-only, paper only.

## What the references do (patterns worth copying)

| Reference | Pattern | Copy? |
|---|---|---|
| Robinhood | One big line chart, finger scrub shows value + time in the header number; range chips (1D 1W 1M ALL) under the chart; green/orange tint by sign; tabular numerals | Yes: scrub-to-read header, range chips, tint by sign |
| Hyperliquid (web + Humbleteam mobile redesign) | Dark, restrained palette, one vivid accent; green/red only for PnL; portfolio = chart on top, positions table under; mobile stacks chart, then positions; shareable position card | Yes: dark-first, chart over positions, PnL-only colors |
| Binance Futures app | Bottom tab bar, sticky compact header, horizontally scrollable pill switchers for symbols, swipeable stat chips, big tap targets | Yes: bottom tabs, pill desk switcher, stat chips |
| TradingView | Canvas charts with crosshair, markers on the series for events (trades), panes under the main chart (volume/indicators) | Yes: trade markers, drawdown + per-trade panes under the equity curve |
| Koyfin | Overlaid comparison of many series in % from a common start, legend chips that toggle series | Yes: the overview chart is a % comparison with toggle chips |
| 3Commas / Freqtrade UI | Bot cards with mini chart, profit %, trades, drawdown; per-trade profit bars and profit distribution histogram | Yes: desk cards with sparkline; per-trade bars; PnL histogram |
| Old grokdesk UI (ui-static, Recharts) | Equity area with green/red gradient, dashed line at start equity, realized-PnL step line | Yes (Palm liked it): baseline area green above start / red below, dashed start line |
| ChartNothing (Hyperliquid account suite) | Do not invent history; a lone value is a stat, not a chart; keep units separate | Yes: charts only from real timestamped points; % chart and USDT chart never mixed |

Mobile and foldable:
- Phone: bottom tab bar (thumb zone), sticky compact header with safe-area insets, full-width charts that scrub on touch without long-press (lightweight-charts example "tracking without long-press"), 2-column max stat grids or swipeable chips, 44px+ tap targets, scroll-snap carousels for cards.
- Foldables / dual screen: CSS Viewport Segments API shipped in Chrome 138 (`@media (horizontal-viewport-segments: 2)` and `env(viewport-segment-width 0 0)`, `env(viewport-segment-left 1 0)`). Use it for list/detail split exactly on the hinge; fall back to a width breakpoint (>= 700px, or landscape >= 560px) with the same two panes. Safari/iOS has no segments API, so the fallback is what iPhone landscape uses.
- PWA: web manifest + apple-mobile-web-app meta so it installs to the home screen; `display: standalone`, `viewport-fit=cover`. No service worker (the site sits behind Cloudflare Access; a SW cache would risk stale or broken auth redirects).

## Libraries compared

| Need | Options looked at | Choice |
|---|---|---|
| Framework | React 19 + Vite, Next.js | React 19 + Vite (static SPA, served from Worker assets, no server) |
| Styling | Tailwind v4, CSS modules | Tailwind v4 (`@tailwindcss/vite`), what shadcn/Aceternity/Magic UI expect |
| Primitives | shadcn/ui, Radix, Tremor | shadcn/ui patterns (cn + cva, Card, Badge, segmented Tabs); Tremor skipped (its charts are Recharts wrappers and its v4 styling clashes) |
| Effects | Aceternity UI, Magic UI | Magic UI NumberTicker (animated equity) + BorderBeam (leader card); Aceternity Spotlight (header glow on desktop). Kept to 3 so it stays fast and calm |
| Equity charts | TradingView lightweight-charts v5, Recharts, visx, ECharts | lightweight-charts v5: canvas, ~45 KB gz, built for time series, crosshair, markers, panes (drawdown and per-trade bars under the curve), baseline series = old green/red area |
| Small stat charts | Recharts, visx, ECharts | Recharts for the PnL distribution histogram and win/loss split (what the old UI used; declarative). ECharts too heavy (~300 KB); visx too low-level for the time we have |
| Motion | motion (framer-motion), CSS | motion/react: tab-bar indicator (layoutId), page fades, card press scale. Short (150-220 ms) |
| Icons | lucide-react | lucide-react (tree-shaken) |
| Routing / data | react-router, TanStack Query | Tiny history router (3 routes) + one 20 s poll of `/api/grokdesk/desks` (already has curves, trades, positions, versions) |

## Data (no pusher change needed)
`/api/grokdesk/desks` returns per desk: account, status, positions, last 100 trades, `equity_curve` (<= 301 points since the version start), current `version` and past `versions` (with trades). From this we derive: % return curves (equity / version start - 1), drawdown curve (running peak), trade markers (close_time, net_pnl), per-trade bars, PnL histogram, win rate. desks.json drives the list, so desk7 appears automatically.

## Layout sketch

Phone portrait (< 700 px):
```
+--------------------------------+  sticky header (safe-area top): title . live dot . age
| Overview                 * 12s |
+--------------------------------+
| [ % return, all desks       ]  |  full-width chart, scrub to read
| [ goal +100% dashed         ]  |
| 24H 3D 1W ALL                  |  range chips
| (Main)(HF)(Fast)(D4)(D5)(D6)   |  legend chips = toggles
| <[desk card][desk card][de>    |  swipe cards: name, % , mini chart, progress to 2x
| desk rows (tap -> desk)        |
+--------------------------------+
| Overview    Desks    Versions  |  bottom tab bar (safe-area bottom)
+--------------------------------+
Desk tab: pill switcher (sticky) -> big equity number (scrub updates it) -> equity chart
(baseline green/red, trade markers) + drawdown pane + per-trade bars -> 2-col stat chips ->
positions -> trades -> PnL histogram -> config.
```

Dual pane (foldable unfolded, landscape, >= 700 px; segments API sizes the panes to the hinge):
```
+-----------------------+ | +-------------------------------+
| Overview chart        | | | Selected desk detail          |
| desk list (select)    | | | chart, stats, positions, ...  |
+-----------------------+ | +-------------------------------+
   pane 1 (own scroll)  hinge      pane 2 (own scroll)
```
Desktop (>= 1100 px): same two panes, left 440 px, right fluid, top bar nav instead of bottom tabs, spotlight glow in the header.

## Components
AppShell (header, bottom tabs / top nav, panes), DeskSwitcher (pills), RangeChips, LegendChips, CompareChart (lwc, % lines + goal line), DeskCard (BorderBeam on leader, mini lwc area, progress), DeskRow, EquityChart (lwc baseline + markers + drawdown pane + per-trade histogram pane, touch scrub), StatChips, PositionList, TradeList, PnlHistogram (Recharts), VersionsView, NumberTicker, Spotlight, FreshDot.

## Top 5 decisions
1. Chart-first, no totals: each desk is shown as its own race from its start to +100%; the overview is a % comparison chart with a goal line.
2. lightweight-charts v5 for every time chart (touch scrub without long-press, trade markers, drawdown/per-trade panes); Recharts only for the PnL histogram.
3. Real mobile shell: sticky compact header, bottom tab bar, pill desk switcher, swipe cards, 2-col stat chips, safe-area insets, installable PWA manifest.
4. One two-pane layout for foldables, landscape and desktop: Viewport Segments API when present, width/aspect fallback otherwise.
5. React 19 + Vite + Tailwind v4 with shadcn patterns and a few Magic UI / Aceternity effects (NumberTicker, BorderBeam, Spotlight) via motion; static SPA from Worker assets, no pusher change.
