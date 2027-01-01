#!/bin/sh
set -eu

url=$1
shift

if wget -q -T 3 -O /dev/null "$url"; then
  exec "$@"
fi

"$@" &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null; wait "$pid"; exit 0' TERM INT

until wget -q -T 3 -O /dev/null "$url"; do
  kill -0 "$pid" 2>/dev/null || { wait "$pid"; exit 1; }
  sleep 2 &
  wait $!
done

kill -TERM "$pid"
wait "$pid" || true
trap - TERM INT
exec "$@"
