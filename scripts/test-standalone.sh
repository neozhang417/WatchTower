#!/usr/bin/env bash
# Run from WSL. No external business repo, persistent DB, or production port.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="/usr/local/go/bin:$PATH"
if ! command -v npm >/dev/null && [ -f "$HOME/.nvm/nvm.sh" ]; then
  source "$HOME/.nvm/nvm.sh"
fi
go test -race -count=1 ./server/... ./sdk/...
go vet ./server/... ./sdk/...
if [[ "${WT_ADAPTERS:-0}" == 1 ]]; then
  (cd sdk/adapters && export GOWORK=off && go test -race -count=1 ./... && go vet ./...)
fi
node --experimental-strip-types --test web/traceDiff.test.mjs
(cd web && npm ci --prefer-offline --no-audit --no-fund && npm run build)
umask 077
export MYSQL_PASSWORD="$(openssl rand -hex 24)"
test -n "$MYSQL_PASSWORD"
cid=$(docker run --rm -d --tmpfs /var/lib/mysql:rw,size=${WT_MYSQL_TMPFS:-768m} -p 127.0.0.1::3306 \
 -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_DATABASE=watchtower_test \
 -e MYSQL_USER=wt_test -e MYSQL_PASSWORD mysql:8.4)
trap 'docker stop --time 3 "$cid" >/dev/null || true' EXIT
ready=false
for i in {1..60}; do
  if docker exec "$cid" sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -h 127.0.0.1 -u wt_test watchtower_test -e "select 1"' >/dev/null 2>&1; then ready=true; break; fi
  sleep 1
done
if ! $ready; then echo "Isolated MySQL did not start" >&2; exit 1; fi
export WT_TEST_ADDR="$(docker port "$cid" 3306/tcp)"
export WT_TEST_PASS="$MYSQL_PASSWORD"
unset MYSQL_PASSWORD
go test -count=1 -timeout 300s -v "$@" ./server/...
