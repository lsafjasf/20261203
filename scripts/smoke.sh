#!/usr/bin/env bash
# 端到端冒烟：构建 Go 后端 -> 临时数据目录启动 -> 运行 scripts/smoke_check.py -> 清理。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${SMOKE_PORT:-18080}"
DATA="$(mktemp -d /tmp/exceptionflow-smoke-data-XXXXXX)"
BUILD_DIR="$(mktemp -d /tmp/exceptionflow-smoke-build-XXXXXX)"
BIN="$BUILD_DIR/exceptionflow"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$DATA" "$BUILD_DIR"
}
trap cleanup EXIT

cd "$ROOT"
echo "[smoke] go build ..."
go build -o "$BIN" .

echo "[smoke] start server on :$PORT (data=$DATA)"
"$BIN" -addr ":$PORT" -data "$DATA" >/tmp/exceptionflow-smoke.log 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 60); do
  if curl -sf "http://127.0.0.1:$PORT/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

python3 "$ROOT/scripts/smoke_check.py" "http://127.0.0.1:$PORT"
