#!/usr/bin/env bash
# Local SDK snapshots keep existing service Docker build contexts self-contained.
set -eu
cd "$(dirname "$0")"
for dir in ../interview_agent; do
  dest="$dir/third_party/watchtower"
  mkdir -p "$dest/log"
  cp sdk/go.mod "$dest/"
  for file in sdk/log/*.go; do
    [[ "$file" == *_test.go ]] || cp "$file" "$dest/log/"
  done
done
