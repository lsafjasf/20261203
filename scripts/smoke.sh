#!/usr/bin/env bash
# Build AppealGuard, start a temporary instance on PORT (default 18080) with a
# temp data dir, run the Python standard-library end-to-end checks, then stop.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [ -z "${PORT:-}" ]; then
  PORT="$((20000 + RANDOM % 12000))"
fi
ADDR="127.0.0.1:${PORT}"
DATA="$(mktemp -d /tmp/appealguard-smoke-data-XXXX)"
BIN="$(mktemp /tmp/appealguard-smoke-bin-XXXX)"
LOG="$DATA/server.log"

cleanup() {
  if [ -n "${PID:-}" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT INT TERM

echo "[smoke] building..."
(cd "$ROOT" && go build -o "$BIN" .)

echo "[smoke] starting server on $ADDR (data=$DATA)"
"$BIN" -addr "$ADDR" -data "$DATA" >"$LOG" 2>&1 &
PID=$!

for _ in $(seq 1 60); do
  if curl -sf "http://$ADDR/api/health" 2>/dev/null | grep -q '"service":"appealguard"'; then
    break
  fi
  if ! kill -0 "$PID" 2>/dev/null; then
    echo "[smoke] server exited early; log:" >&2
    cat "$LOG" >&2
    exit 1
  fi
  sleep 0.5
done

python3 "$ROOT/scripts/smoke_check.py" "http://$ADDR" "$DATA"
