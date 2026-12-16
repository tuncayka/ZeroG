#!/usr/bin/env bash
set -euo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"

if [[ ! -x "$DIR/antigravity-mobile" ]]; then
  GO_BIN="/opt/homebrew/bin/go"
  if [[ ! -x "$GO_BIN" ]]; then
    GO_BIN="$(command -v go)"
  fi
  "$GO_BIN" build -o "$DIR/antigravity-mobile" .
fi

exec "$DIR/antigravity-mobile"
