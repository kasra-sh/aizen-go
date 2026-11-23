#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
WORKDIR="${PWD}"
CONFIG="${AIZEN_CONFIG:-$ROOT/examples/agent.yaml}"
cd "$ROOT"
exec go run ./cmd/aizen -config "$CONFIG" -workdir "$WORKDIR" "$@"
