#!/bin/sh
set -eu
TEAMSYNC_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
if [ -x "$TEAMSYNC_ROOT/.tools/go/bin/go" ]; then
  TEAMSYNC_GO="$TEAMSYNC_ROOT/.tools/go/bin/go"
elif command -v go >/dev/null 2>&1; then
  TEAMSYNC_GO=$(command -v go)
else
  echo '需要 Go 1.26+；可将独立 SDK 放入项目 .tools/go，或使用已安装的 go。' >&2
  exit 2
fi
export GOPATH="${GOPATH:-$TEAMSYNC_ROOT/.tools/go-path}"
export GOCACHE="${GOCACHE:-$TEAMSYNC_ROOT/.tools/go-cache}"
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
cd "$TEAMSYNC_ROOT/backend"
exec "$TEAMSYNC_GO" "$@"
