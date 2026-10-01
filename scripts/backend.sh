#!/bin/sh
set -eu
TEAMSYNC_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p "$TEAMSYNC_ROOT/.runtime/go"
"$TEAMSYNC_ROOT/scripts/go.sh" build -trimpath -o "$TEAMSYNC_ROOT/.runtime/go/teamsync" ./cmd/teamsync
cd "$TEAMSYNC_ROOT"
exec "$TEAMSYNC_ROOT/.runtime/go/teamsync" "$@"
