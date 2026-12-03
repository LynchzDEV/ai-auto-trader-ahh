#!/usr/bin/env bash
# JSON status of the AI desk (equity, realized/unrealized, positions, settings, last results). Read-only.
exec /home/box/ahh/server/bin/grokdesk status --json --config /home/box/ahh-ops/grok-desk/desk.json
