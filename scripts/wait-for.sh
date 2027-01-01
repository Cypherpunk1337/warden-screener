#!/bin/sh
set -eu

url=$1
shift

until wget -q -T 3 -O /dev/null "$url"; do
  sleep 2
done

exec "$@"
