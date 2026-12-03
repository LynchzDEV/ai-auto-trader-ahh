#!/usr/bin/env bash
# Compact brief of the latest request. Pass-through args: --sym X | --rules | --json
exec python3 /home/box/ahh-ops/grok-desk/brief.py "$@"
