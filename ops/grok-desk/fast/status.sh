#!/usr/bin/env bash
# JSON status of the FAST paper desk (fast/). Read-only.
exec /home/box/ahh/server/bin/grokdesk-fast status --json --config /home/box/ahh-ops/grok-desk/fast/desk.json
