#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
umask 077
mkdir -p data
if [[ ! -e data/mysql.env ]]; then
  (set -C; printf 'WT_DB_PASSWORD=%s\nWT_ROOT_PASSWORD=%s\n' "$(openssl rand -hex 24)" "$(openssl rand -hex 24)" > data/mysql.env)
fi
docker compose --env-file data/mysql.env up -d --wait mysql
