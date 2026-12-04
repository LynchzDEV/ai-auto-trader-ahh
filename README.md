# Passive Income Ahh

[![GitHub stars](https://img.shields.io/github/stars/LynchzDEV/ai-auto-trader-ahh?style=social)](https://github.com/LynchzDEV/ai-auto-trader-ahh/stargazers)
[![GitHub forks](https://img.shields.io/github/forks/LynchzDEV/ai-auto-trader-ahh?style=social)](https://github.com/LynchzDEV/ai-auto-trader-ahh/network/members)
[![GitHub issues](https://img.shields.io/github/issues/LynchzDEV/ai-auto-trader-ahh)](https://github.com/LynchzDEV/ai-auto-trader-ahh/issues)
[![GitHub contributors](https://img.shields.io/github/contributors/LynchzDEV/ai-auto-trader-ahh)](https://github.com/LynchzDEV/ai-auto-trader-ahh/graphs/contributors)
[![GitHub license](https://img.shields.io/github/license/LynchzDEV/ai-auto-trader-ahh)](https://github.com/LynchzDEV/ai-auto-trader-ahh/blob/main/LICENSE)

An advanced AI-powered cryptocurrency futures trading platform that leverages multi-agent debate consensus, comprehensive backtesting, and real-time portfolio management to automate trading strategies on Binance Futures.

Install, paper desks, the grok desk file bridge, tests, and safety rules are in [AGENTS.md](AGENTS.md). Paper mode does not need exchange API keys. Live Binance orders stay off unless `LIVE_TRADING=true`.

## Key Features

### Core Trading
*   **Multi-AI Debate System**: Multiple AI personas (Bull, Bear, Analyst, Contrarian, Risk Manager) debate and reach consensus on trading decisions
*   **Advanced Decision Engine**: Integrates OpenRouter to access top-tier LLMs (DeepSeek, Claude, GPT-4) with Chain-of-Thought reasoning
*   **Comprehensive Backtesting**: Test strategies against historical Binance data with detailed metrics (Sharpe ratio, max drawdown, win rate, profit factor)
*   **Real-time Trading**: Automated, low-latency execution on Binance Futures with Testnet and Mainnet support
*   **Bracket Orders**: Atomic execution of Entry + Stop Loss + Take Profit orders
*   **WebSocket Real-time Updates**: Sub-second position monitoring via Binance User Data Stream (1.13ms average latency vs 30-60s REST polling)

### Risk Management (15+ Layers)

#### Entry Safety (7 Layers)
*   **EMA Spread Gate**: Requires ≥0.6% EMA spread for entries - blocks weak/choppy trends
*   **Momentum Exhaustion Detection**: Blocks extended price + opposite MACD histogram entries
*   **Wick Rejection Pattern**: Blocks when 3+ of 5 candles show rejection wicks
*   **Volume Decline Detection**: Blocks when volume < 60% of 5-candle average
*   **Resistance/Support Buffer**: Blocks entries within 0.5% of 40-candle high/low
*   **RSI Extreme Blocking**: Blocks LONG if RSI >75, SHORT if RSI <25
*   **Counter-Trend Prevention**: LONG requires Price > EMA9, SHORT requires Price < EMA9

#### Multi-Timeframe Confirmation (4 Checks)
*   **Trend Direction**: Higher TF EMA9 vs EMA21 must align
*   **Price Action**: Price must respect higher TF EMA21
*   **MACD Momentum**: Higher TF histogram sign must support trade
*   **Trend Strength**: Higher TF EMA spread must be ≥0.4%

#### Open Interest Analysis (v3.52.0+)
*   **OI + Price Interpretation**: Real money flow analysis revealing if trends are backed by new capital
*   **Top Trader Long/Short Ratio**: Crowding detection warns when >70% of traders are on one side
*   **Falling Knife Protection**: Blocks LONG entries during detected Long Liquidation cascades
*   **Rocket Short Protection**: Blocks SHORT entries during detected Short Squeezes

#### Position Management
*   **Hard Validation**: Enforced 3:1 minimum risk/reward ratio
*   **Noise Zone Protection**: Block closing positions between -1.5% and +1.5% PnL to prevent panic selling
*   **Trailing Stop Loss**: Automatically lock profits at +1% with 0.5% trailing distance
*   **Smart Loss Cut**: Force close losers after extended hold time (30+ minutes with >1% loss)
*   **Max Hold Duration**: Automatically close positions held longer than 4 hours
*   **Drawdown Protection**: Close positions if drawdown from peak exceeds 40%
*   **Emergency Shutdown**: Halt trading if balance drops below configured threshold ($60 default)
*   **Guaranteed Profit Lock**: Automatically protect gains once threshold is reached (v3.48.0+)
*   **Daily Loss Limits**: Stop trading after reaching daily loss threshold (15% default)

### Dynamic Features
*   **Smart Find**: AI-recommended volatile trading pairs with auto-refresh and OI-based discovery
*   **Turbo Mode**: High-frequency scalping with dynamic coin discovery
*   **Copy Trading Mode**: Monitor positions without executing trades
*   **Live Strategy Reload**: Apply configuration changes without restarting
*   **Signal Confirmation**: Wait for price stability and AI re-confirmation before executing medium-confidence trades
*   **Bilingual Support**: English and Chinese AI prompts

### Modern Dashboard
*   **Glassmorphism UI**: Sleek React + TailwindCSS interface
*   **Real-time Logs**: Live streaming of server logs via SSE
*   **Equity Curve**: Visual portfolio growth tracking
*   **Strategy Ranking**: Compare strategy performance with interactive charts

## How It Works

The system operates on an automated loop (default: 5 minutes) combining technical analysis with AI reasoning:

1.  **Market Analysis**: Calculate hard mathematical indicators (EMA9/21 trends, RSI levels, MACD, ATR volatility, Bollinger Bands)
2.  **Trend Validation**: Check trend strength gate - only proceed if EMA spread > 0.2%
3.  **AI Decision**: Send structured prompt with account state, market data, and positions to LLM. The AI outputs a JSON decision with confidence, stop-loss, and take-profit levels
4.  **Risk Validation**: Enforce minimum 3:1 reward-to-risk ratio, leverage limits, and position sizing caps
5.  **Noise Zone Check**: Block closures in the -1.5% to +1.5% PnL zone unless confidence > 95%
6.  **Execution**: Execute validated trades as bracket orders (Entry + SL + TP simultaneously)
7.  **Position Management**: Track peak PnL, apply trailing stops, enforce max hold duration

For a deep dive into the math and logic, check out [TRADING_ALGO.md](TRADING_ALGO.md).

## Project Structure

```
auto-trader-ahh/
├── client/                 # Frontend Application (React + Vite)
│   ├── src/
│   │   ├── components/     # Reusable UI components (Charts, Layouts, etc.)
│   │   ├── contexts/       # React contexts (Auth, etc.)
│   │   ├── lib/            # API clients and utilities
│   │   ├── pages/          # Application views
│   │   │   ├── Dashboard   # Real-time trader status & positions
│   │   │   ├── Strategies  # Strategy configuration & management
│   │   │   ├── Backtest    # Historical backtesting
│   │   │   ├── Debate      # Multi-AI consensus arena
│   │   │   ├── History     # Trade history & PnL
│   │   │   ├── Equity      # Portfolio growth visualization
│   │   │   ├── Ranking     # Strategy performance comparison
│   │   │   ├── Config      # Global settings
│   │   │   └── Logs        # Real-time server logs
│   │   ├── types/          # TypeScript interfaces
│   │   └── App.tsx         # Main entry point with routing
│   ├── Dockerfile          # Frontend container definition
│   └── package.json        # Frontend dependencies
│
├── server/                 # Backend Application (Go)
│   ├── api/                # HTTP API endpoints (net/http)
│   ├── backtest/           # Backtesting engine and simulation
│   ├── config/             # Configuration loading and validation
│   ├── data/               # SQLite database storage (trading.db)
│   ├── debate/             # Multi-agent debate and consensus
│   ├── decision/           # AI decision engine (NOFX-style XML parsing)
│   │   ├── prompt_builder  # System/user prompt construction
│   │   ├── parser          # XML to JSON parsing
│   │   └── validator       # Risk/reward validation
│   ├── events/             # Event hub for real-time communication
│   ├── exchange/           # Binance Futures API integration
│   ├── logger/             # Log broadcasting system (SSE)
│   ├── market/             # Technical indicators (EMA, RSI, MACD, ATR, etc.)
│   ├── mcp/                # Multi-provider AI client (OpenRouter)
│   ├── store/              # Database models (Strategies, Traders, Trades, etc.)
│   ├── trader/             # Core trading engine and execution loop
│   ├── main.go             # Application entry point
│   ├── Dockerfile          # Backend container definition
│   └── go.mod              # Go module definitions
│
├── docker-compose.yml      # Container orchestration
├── TRADING_ALGO.md         # Algorithm documentation
├── RECOMMENDED_SETTINGS.md # Configuration guide
├── CHANGELOG.md            # Version history
└── README.md               # Project documentation
```

## Tech Stack

**Backend**
*   **Language**: Go 1.24 (`server/go.mod`)
*   **Database**: SQLite
*   **AI Integration**: OpenRouter API (DeepSeek, Anthropic Claude, OpenAI GPT-4, Llama, etc.)
*   **Exchange**: Binance Futures API
*   **Libraries**: generic-go-binance, go-sqlite3

**Frontend**
*   **Framework**: React 18, Vite
*   **Language**: TypeScript
*   **Styling**: TailwindCSS, Framer Motion
*   **Components**: Shadcn/UI, Lucide Icons
*   **Visualization**: Recharts, D3

## Paper mode on a Linux box

Binance futures REST and the spot REST API return **HTTP 451** from many cloud regions, and Bybit's public API is often blocked there too. This tree can still paper-trade and backtest without any exchange API key.

Market data is tried in this order:

1. Binance USDT-M futures archives on `data.binance.vision` (works from a 451 host)
2. Binance spot archives on the same host
3. `data-api.binance.vision` public klines
4. OKX public swap candles and funding
5. Bybit public linear klines (kept as a fallback; currently HTTP 403 from CloudFront in blocked regions)

Paper fills charge taker fees and adverse slippage, apply funding while a perp is open, and write positions, closed trades, and equity to SQLite. Live Binance order placement stays off unless `LIVE_TRADING=true`. Do not set that flag on a box that cannot reach Binance, and do not put real keys in the repo.

### One-command setup

From the repository root:

```bash
./setup.sh
```

That builds `server/bin/ahh`, creates `server/data`, and copies `server/paper.example.json` to `server/paper.json` when it is missing.

```bash
cd server
./bin/ahh status          # JSON: positions, realized PnL, unrealized PnL
./bin/ahh paper --once    # one closed bar, no API keys, rules only
./bin/ahh backtest        # previous 24 complete months, BTCUSDT and ETHUSDT
./bin/ahh backtest --walk-forward
./bin/ahh kill            # flatten on the next bar and refuse new entries
./bin/ahh unkill
```

`status` prints JSON only. An assistant can read `equity`, `realized_pnl`, `unrealized_pnl`, `positions`, `killed`, and `halted` without scraping logs.

### How a decision is made

The same loop runs in paper mode and in backtests:

1. A rules engine (EMA 20/50, RSI reclaim, ADX regime, ATR stop and target) decides on the closed bar.
2. The order fills at the **next bar's open**, with fees and slippage.
3. If the bar touches both the stop and the target, the stop is used.
4. An LLM is called only when a rules entry fires or the regime changes, and only if today's estimated spend is under `llm_daily_budget_usd`. Quiet bars do not call a model. Responses are cached and can be replayed with `--mode replay`.
5. `decision_mode` defaults to `rules`, which spends nothing. `llm` and `debate` are opt-in and require `OPENROUTER_API_KEY`. Debate needs two or more `models`.

Risk limits in `paper.json`: `max_position_pct` (notional versus equity), `max_open_positions`, `daily_loss_pct` (stops new entries for the UTC day), `max_leverage`, and the `data/KILL` file.

### Backtest

```bash
cd server
./bin/ahh backtest --from 2024-12-01 --to 2026-11-30 --symbols BTCUSDT,ETHUSDT
./bin/ahh backtest --from 2024-12-01 --to 2026-11-30 --walk-forward
```

The command prints JSON: net PnL, max drawdown, win rate, trade count, Sharpe, and buy-and-hold. Walk-forward chooses ADX and ATR-stop settings on a train window and locks them for the next test window. Rules mode does not call an LLM. The numbers are whatever that run produces; a losing result is still a successful run.

`ahh serve` is the existing HTTP API. It does not place Binance orders unless `LIVE_TRADING=true`.

### Grok desk live view

`grokdesk serve` is a read-only browser view of the grok paper desk (`server/cmd/grokdesk`). It shows equity curve, PnL, fees and funding, open positions marked to live public prices, closed trades, the latest decision and results (including rejections), settings, and kill/halt state, refreshing every 3 seconds. One command builds and starts it against any desk directory:

```bash
./ops/grok-desk/ui.sh --config /path/to/grok-desk/desk.json   # or GROKDESK_DIR=/path/to/grok-desk ./ops/grok-desk/ui.sh
# open http://127.0.0.1:8088/grokdesk
```

See [ops/grok-desk/README.md](ops/grok-desk/README.md#live-ui-read-only) for flags, the API, and dev mode.

## Getting Started

Full command list, config fields, and the paper-desk workflow: [AGENTS.md](AGENTS.md).

### Prerequisites

*   **Go** 1.24 (`server/go.mod`). CI uses `1.24.x`.
*   **Node.js** 22 for the client image (`client/Dockerfile`). `client/package.json` does not pin `engines`.
*   **Docker** is optional. Paper mode does not need it, and it does not need a Binance or OpenRouter key.

### Paper mode

```bash
git clone https://github.com/LynchzDEV/ai-auto-trader-ahh.git
cd ai-auto-trader-ahh
./setup.sh
cd server
./bin/ahh status
./bin/ahh paper --once
```

### Docker Compose

`docker-compose.yml` runs the published images `lynchz/trader-ahh-server:latest` and `lynchz/trader-ahh-client:latest`. It has no `build:` key, so `docker compose up --build` does not compile this checkout. The client is published on host port **80**. The API is only exposed inside the compose network; nginx proxies `/api` to `server:8080`. Variable substitution reads a `.env` next to `docker-compose.yml` (start from the repo-root `.env.example`). Do not set `LIVE_TRADING`.

*   **Dashboard (compose)**: [http://localhost/](http://localhost/)
*   **Dashboard (Vite dev)**: [http://localhost:5173](http://localhost:5173) after `npm run dev`, which calls `http://localhost:8080/api`

### Manual API and frontend

```bash
cp .env.example server/.env
cd server
go build -o bin/ahh .
./bin/ahh serve
```

```bash
cd client
npm install
npm run dev
```

## Configuration

The system is highly configurable via the Dashboard "Settings" page, `server/.env` (HTTP server), or `server/paper.json` (paper desk). Paper fields are listed in [AGENTS.md](AGENTS.md).

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `OPENROUTER_API_KEY` | OpenRouter API key for the HTTP server and for paper modes `llm` / `debate` | Empty. Not used by rules paper mode or grokdesk. |
| `OPENROUTER_MODEL` | AI model to use | `deepseek/deepseek-v3.2` |
| `BINANCE_API_KEY` | Binance Futures API key for the HTTP server | Empty. Paper desks do not read it. |
| `BINANCE_SECRET_KEY` | Binance Futures secret | Empty |
| `BINANCE_TESTNET` | Use testnet (true/false) | `true` |
| `LIVE_TRADING` | Allow Binance order, cancel, and leverage calls | Off unless the value is exactly `true` |
| `API_PORT` | Port for the Go server | `8080` |
| `ACCESS_PASSKEY` | Optional app password (32+ characters when set) | Empty. Required when `BINANCE_TESTNET=false`. |

### Strategy Configuration

| Setting | Description | Default |
|---------|-------------|---------|
| **Max Positions** | Maximum concurrent positions | 2 |
| **BTC/ETH Leverage** | Max leverage for BTC/ETH | 10x |
| **Altcoin Leverage** | Max leverage for altcoins | 20x |
| **Min Confidence** | Minimum AI confidence to trade | 85% |
| **Min R/R Ratio** | Minimum reward-to-risk ratio | 3.0 |
| **Trading Interval** | Minutes between trading cycles | 5 |
| **Daily Loss Limit** | Stop trading after this loss % | 15% |
| **Noise Zone** | PnL range to block closures | -1.5% to +1.5% |

See [RECOMMENDED_SETTINGS.md](RECOMMENDED_SETTINGS.md) for detailed configuration guides.

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/health` | Health check |
| GET | `/api/traders` | List traders |
| POST | `/api/traders` | Create trader |
| POST | `/api/traders/{id}/start` | Start trader |
| POST | `/api/traders/{id}/stop` | Stop trader |
| GET | `/api/strategies` | List strategies |
| POST | `/api/strategies` | Create strategy |
| PUT | `/api/strategies/{id}` | Update strategy |
| GET | `/api/status` | Get trader status |
| GET | `/api/positions` | Get open positions |
| GET | `/api/decisions` | Get recent AI decisions |
| GET | `/api/trades` | Get trade history |
| GET | `/api/backtest` | List backtests |
| POST | `/api/backtest/start` | Start backtest |
| GET | `/api/debate/sessions` | List debate sessions |
| POST | `/api/debate/sessions` | Create debate session |
| GET | `/api/settings` | Get global settings |
| PUT | `/api/settings` | Update global settings |
| GET | `/api/logs/stream` | SSE log stream |
| GET | `/api/events` | SSE event stream |

## Disclaimer

This trading software is for **educational and experimental purposes only**. Cryptocurrency futures trading involves significant financial risk including the possibility of losing more than your initial investment. The authors and contributors are not responsible for any financial losses incurred while using this software. **Use at your own risk.**

## License

Distributed under the MIT License. See `LICENSE` for more information.
