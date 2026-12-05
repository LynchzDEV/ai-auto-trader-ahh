#!/usr/bin/env bash
# Idempotent: starts every paper desk supervisor, the UI/pusher and the guardian watch loop. PAPER ONLY.
exec python3 /home/box/ahh-ops/grok-desk/ops/guardian.py "${1:-ensure}"
