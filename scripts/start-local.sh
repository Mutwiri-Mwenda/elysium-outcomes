#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
api_port="${API_PORT:-8080}"
web_port="${WEB_PORT:-3000}"
export API_PORT="$api_port" WEB_PORT="$web_port"
mode="${1:-fixture}"
approval_file="${2:-}"
case "$mode" in fixture|upstream) ;; *) echo 'Usage: scripts/start-local.sh [fixture|upstream]' >&2; exit 2;; esac
check_ports() {
python3 - <<'PY'
import socket, os
ports=[]
for name in ("API_PORT", "WEB_PORT"):
    text=os.environ[name]
    if not text.isdecimal() or not 1024 <= int(text) <= 65535: raise SystemExit("Ports must be integers from 1024 to 65535")
    ports.append(int(text))
if ports[0]==ports[1]: raise SystemExit("API and web ports must differ")
for port in ports:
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
(cd frontend && npm ci --ignore-scripts && OUTCOMES_API_URL="http://127.0.0.1:$api_port" npm run build)
check_ports
api_args=(-addr "127.0.0.1:$api_port" -mode "$mode")
if [ -n "$approval_file" ]; then api_args+=(-testnet-plan "$approval_file"); fi
.local/outcomes-api "${api_args[@]}" > .local/backend.log 2>&1 &
backend_pid=$!
(cd frontend && exec node node_modules/next/dist/bin/next start --hostname 127.0.0.1 --port "$web_port") > .local/frontend.log 2>&1 &
frontend_pid=$!
ready=false
for attempt in {1..60}; do
  if ! kill -0 "$backend_pid" 2>/dev/null || ! kill -0 "$frontend_pid" 2>/dev/null; then
    cat .local/backend.log .local/frontend.log >&2; exit 1
  fi
  if curl -fsS --max-time 2 "http://127.0.0.1:$api_port/readyz" >/dev/null && curl -fsS --max-time 2 "http://127.0.0.1:$web_port" >/dev/null; then ready=true; break; fi
  sleep 1
done
if [ "$ready" != true ]; then echo 'Startup timed out; inspect .local/backend.log and .local/frontend.log.' >&2; exit 1; fi
printf '\nKataret: http://127.0.0.1:%s\nBackend: http://127.0.0.1:%s\nData mode: %s. Public financial execution disabled.\nLogs: .local/backend.log and .local/frontend.log\nPress Ctrl+C to stop these application processes.\n' "$web_port" "$api_port" "$mode"
while kill -0 "$backend_pid" 2>/dev/null && kill -0 "$frontend_pid" 2>/dev/null; do sleep 1; done
exit 1
