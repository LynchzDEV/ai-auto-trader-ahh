#!/usr/bin/env bash
# JSON status of the AI desk (equity, realized/unrealized, positions, settings, last results). Read-only.
# Overrides: AHH_SERVER, GROKDESK_BIN, GROKDESK_OPS, GROKDESK_CONFIG
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
SRV="${AHH_SERVER:-$REPO_ROOT/server}"
BIN="${GROKDESK_BIN:-$SRV/bin/grokdesk}"
CFG="${GROKDESK_CONFIG:-${GROKDESK_OPS:-$SCRIPT_DIR}/desk.json}"
exec "$BIN" status --json --config "$CFG"
