#!/bin/sh
set -eu
base=http://127.0.0.1:8095
curl -fsS "$base/readyz"
for route in /metrics /api/testnet/session /api/rpc /api/agent /api/fund /api/fees; do
  test "$(curl -s -o /dev/null -w '%{http_code}' "$base$route")" = 404
done
for route in authorize submit cancel prepare; do
  test "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$base/api/testnet/$route")" = 405
done
curl -fsS "$base/api/capabilities" | grep -q '"execution":"disabled"'
echo 'Public isolation passed'
