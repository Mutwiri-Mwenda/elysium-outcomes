#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
mode="${1:-fixture}"
approval_file="${2:-}"
case "$mode" in fixture|upstream) ;; *) echo 'Usage: scripts/start-local.sh [fixture|upstream]' >&2; exit 2;; esac
check_ports() {
python3 - <<'PY'
import socket
for port in (8080, 3000):
    with socket.socket() as s:
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try: s.bind(('127.0.0.1', port))
        except OSError: raise SystemExit(f'Port {port} is occupied. No processes were stopped.')
PY
}
check_ports
mkdir -p .local
backend_pid=''; frontend_pid=''
cleanup() {
  [ -z "$frontend_pid" ] || kill "$frontend_pid" 2>/dev/null || true
  [ -z "$backend_pid" ] || kill "$backend_pid" 2>/dev/null || true
  [ -z "$frontend_pid" ] || wait "$frontend_pid" 2>/dev/null || true
  [ -z "$backend_pid" ] || wait "$backend_pid" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
go build -o .local/outcomes-api ./cmd/outcomes-api
(cd frontend && npm ci --ignore-scripts && OUTCOMES_API_URL=http://127.0.0.1:8080 npm run build)
check_ports
api_args=(-addr 127.0.0.1:8080 -mode "$mode")
if [ -n "$approval_file" ]; then api_args+=(-read-only=false -testnet-plan "$approval_file"); fi
.local/outcomes-api "${api_args[@]}" > .local/backend.log 2>&1 &
backend_pid=$!
(cd frontend && exec node node_modules/next/dist/bin/next start --hostname 127.0.0.1 --port 3000) > .local/frontend.log 2>&1 &
frontend_pid=$!
ready=false
for attempt in {1..60}; do
  if ! kill -0 "$backend_pid" 2>/dev/null || ! kill -0 "$frontend_pid" 2>/dev/null; then
    cat .local/backend.log .local/frontend.log >&2; exit 1
  fi
  if curl -fsS --max-time 2 http://127.0.0.1:8080/readyz >/dev/null && curl -fsS --max-time 2 http://127.0.0.1:3000 >/dev/null; then ready=true; break; fi
  sleep 1
done
if [ "$ready" != true ]; then echo 'Startup timed out; inspect .local/backend.log and .local/frontend.log.' >&2; exit 1; fi
printf '\nKataret: http://127.0.0.1:3000\nBackend: http://127.0.0.1:8080\nData mode: %s. Public financial execution disabled.\nLogs: .local/backend.log and .local/frontend.log\nPress Ctrl+C to stop these application processes.\n' "$mode"
while kill -0 "$backend_pid" 2>/dev/null && kill -0 "$frontend_pid" 2>/dev/null; do sleep 1; done
exit 1
