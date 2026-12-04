#!/usr/bin/env bash
# Compact brief of the latest request. Pass-through args: --sym X | --rules | --json
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
exec python3 "$SCRIPT_DIR/brief.py" "$@"
