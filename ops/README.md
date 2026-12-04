# Paper desk helpers

These scripts supervise the paper processes in this repo. They do not export `LIVE_TRADING` or exchange keys. Paths default to this checkout. See [AGENTS.md](../AGENTS.md) for setup, config fields, and the grok desk file bridge.

Build the binaries first (`./setup.sh`, or `go build` from `server/` as AGENTS.md lists).

```bash
./ops/keep_alive.sh start          # ahh paper --config server/paper.json
./ops/keep_alive.sh stop
./ops/keep_alive_meme.sh start     # paper-meme.json, plus the scout every 4 hours
./ops/keep_alive_meme.sh stop      # meme process only
./ops/keep_alive_meme.sh scout     # one scout pass
./ops/status_both.sh               # JSON for both rules desks

./ops/grok-desk/keep_alive.sh start
./ops/grok-desk/brief.sh
./ops/grok-desk/status.sh
./ops/grok-desk/keep_alive.sh stop
```

`server/paper.json` is created by `./setup.sh` from `server/paper.example.json` and is gitignored. The meme desk uses the tracked `server/paper-meme.json`. The grok desk uses `ops/grok-desk/desk.json` (copy `desk.example.json` over it to reset).

Override `AHH_SERVER`, `AHH_OPS`, `AHH_BIN`, `AHH_PAPER_CONFIG`, `AHH_MEME_CONFIG`, `GROKDESK_CONFIG`, and `GROKDESK_BIN` when the tree is not laid out this way.
