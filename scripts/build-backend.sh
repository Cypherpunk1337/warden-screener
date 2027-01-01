#!/bin/sh
set -eu

out=$1
mkdir -p "$out"
for dir in services/*/cmd/*/; do
  service=$(echo "$dir" | cut -d/ -f2)
  cmd=$(basename "$dir")
  case "$cmd" in
    api | migrate) name="$service-$cmd" ;;
    *) name="$service" ;;
  esac
  CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$out/$name" "./$dir"
done
