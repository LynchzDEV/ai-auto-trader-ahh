# Market-data notes

These behaviors are in the tree. [AGENTS.md](../AGENTS.md) is the setup guide.

- `fapi.binance.com` can return HTTP 451. Paper history uses `data.binance.vision` first (`server/feed/history.go`).
- Recent paper bars try `data-api.binance.vision`, then `https://www.binance.com/fapi/v1/klines`, then OKX, then Bybit (`DefaultRecentSources`). Futures-only names such as `1000PEPEUSDT` need the `www.binance.com/fapi` source because the spot kline API rejects them.
- Grokdesk reads `base_url` (default `https://www.binance.com`) plus `/fapi/v1/...`, and falls back to Gate.io `https://api.gateio.ws/api/v4` after HTTP 418 retries (`server/grokdesk/gate.go`).
- `ahh status --json` is accepted and status is always JSON. Relative `db_path`, `cache_dir`, and `kill_file` resolve against the config file's directory.
- `rsi_long_reclaim` and `rsi_short_reclaim` are optional paper-config fields (`server/cli/config.go`).
