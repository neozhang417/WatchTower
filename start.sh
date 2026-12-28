#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
export PATH="/usr/local/go/bin:$PATH"
if ! command -v npm >/dev/null && test -f "$HOME/.nvm/nvm.sh"; then
 source "$HOME/.nvm/nvm.sh"
fi
if [[ "${WT_EXTERNAL_DB:-0}" != 1 ]]; then
  ./db.sh
fi
(cd web && npm ci --prefer-offline --no-audit --no-fund && npm run build)
go build -o bin/watchtower ./server/cmd/watchtower
exec ./bin/watchtower
