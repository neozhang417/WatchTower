#!/usr/bin/env bash
# Local SDK snapshots keep existing service Docker build contexts self-contained.
set -eu
cd "$(dirname "$0")"
for dir in ../interview_agent ../ZTimer/{gateway-go/gateway-main,user-go/user,xtimer-go/xtimer-go-main-3}; do
  dest="$dir/third_party/watchtower"
  mkdir -p "$dest/log"
  cp sdk/go.mod "$dest/"
  for file in sdk/log/*.go; do
    [[ "$file" == *_test.go ]] || cp "$file" "$dest/log/"
  done
done
