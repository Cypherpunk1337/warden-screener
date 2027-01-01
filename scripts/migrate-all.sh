#!/bin/sh
set -eu

run() {
  echo "migrate $1"
  DATABASE_URL="$DATABASE_BASE_URL/$2?sslmode=disable" "$1-migrate"
}

run symbols symbols
run candles candles
run densities densities
run levels levels
run impulse impulse
run metrics metrics
run algo-detector algo_detector
run hyperliquid-twap twap
run settings settings
run alerts alerts
