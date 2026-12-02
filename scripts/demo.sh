#!/usr/bin/env bash
# 端到端演示：启动 Go 服务（临时 JSON 数据目录），用 curl+jq 走一遍
# 提交 -> 并发预留 -> 审批守卫 -> 预算变更重算 -> 审批人变更 -> 撤回 全流程。
# 用法：bash scripts/demo.sh [端口]
set -euo pipefail

PORT="${1:-18080}"
BASE="http://127.0.0.1:${PORT}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATA_DIR="$(mktemp -d /tmp/pra-demo-data.XXXXXX)"
BIN="$(mktemp /tmp/prapproval-server.XXXXXX)"

cleanup() {
  if [ -n "${SRV_PID:-}" ]; then kill "$SRV_PID" 2>/dev/null || true; wait "$SRV_PID" 2>/dev/null || true; fi
  rm -f "$BIN"
  echo "[demo] 临时数据目录保留在 $DATA_DIR（可查看 JSON 落盘结果）"
}
trap cleanup EXIT

say() { printf '\n\033[1;36m==== %s ====\033[0m\n' "$*"; }
fail() { echo "❌ $*" >&2; exit 1; }

request() {
  local method="$1" path="$2" body="${3-}"
  local tmp; tmp="$(mktemp)"
  local args=(-sS -X "$method" -o "$tmp" -w '%{http_code}')
  if [ -n "$body" ]; then args+=(-H 'Content-Type: application/json' -d "$body"); fi
  local code; code="$(curl "${args[@]}" "$BASE$path" || true)"
  printf '%s|%s' "$code" "$(cat "$tmp")"
  rm -f "$tmp"
}

field() { jq -r "$1" <<<"$2"; }
check() {
  local desc="$1" expected="$2" actual="$3"
  if [ "$expected" = "$actual" ]; then echo "✅ $desc（$actual）"; else fail "$desc：期望 $expected，实际 $actual"; fi
}

say "构建并启动服务，端口 $PORT，数据目录 $DATA_DIR"
(cd "$ROOT" && go build -o "$BIN" ./cmd/server)
"$BIN" -addr "127.0.0.1:${PORT}" -data "$DATA_DIR" >"$DATA_DIR/server.log" 2>&1 &
SRV_PID=$!
for _ in $(seq 1 40); do curl -sf "$BASE/api/health" >/dev/null 2>&1 && break; sleep 0.25; done
curl -sf "$BASE/api/health" >/dev/null || { cat "$DATA_DIR/server.log"; fail "服务未启动"; }
echo "服务健康检查通过：$(request GET /api/health | cut -d'|' -f2)"

say "1. mock 路径候选：2 台服务器（99,998 元），简易路径必须不可选"
resp="$(request POST /api/mock/path-candidates '{"items":[{"sku":"SKU-SRV-R7","quantity":2}]}')"
body="${resp#*|}"; code="${resp%%|*}"
check "候选接口 HTTP 200" 200 "$code"
fast_eligible="$(field '.candidates[] | select(.id=="path-fast") | .eligible' "$body")"
check "path-fast 对大额申请不可选" false "$fast_eligible"
standard_steps="$(field '.candidates[] | select(.id=="path-standard") | .steps | length' "$body")"
check "标准路径含 4 环节（部门/IT/财务/CFO）" 4 "$standard_steps"

say "2. 并发预留压测：25 笔各 25,000 元，研发预算 500,000 元，应恰好 20 成功 5 超预算"
rm -f "$DATA_DIR"/burst-*.code
burst_pids=()
for i in $(seq 1 25); do
  ( code=$(curl -sS -o /dev/null -w '%{http_code}' -X POST "$BASE/api/requisitions" \
      -H 'Content-Type: application/json' \
      -d "{\"title\":\"并发压测$i\",\"applicant_id\":\"u_wu\",\"budget_version_id\":\"BG-RD-2026-v1\",\"candidate_id\":\"path-fast\",\"items\":[{\"sku\":\"SKU-PAPER-A4\",\"quantity\":1000}]}")
    echo "$code" > "$DATA_DIR/burst-$i.code" ) &
  burst_pids+=("$!")
done
for pid in "${burst_pids[@]}"; do wait "$pid"; done
succ="$(grep -l '^201$' "$DATA_DIR"/burst-*.code | wc -l | tr -d ' ')"
rej="$(grep -l '^409$' "$DATA_DIR"/burst-*.code | wc -l | tr -d ' ')"
check "并发提交成功数" 20 "$succ"
check "并发预算拒绝数" 5 "$rej"

say "3. 提交行政采购单 REQ-A（A4 纸 10 包，走简易路径）"
resp="$(request POST /api/requisitions '{"title":"行政部 Q4 打印纸采购","applicant_id":"u_wu","budget_version_id":"BG-OFF-2026-v1","candidate_id":"path-fast","items":[{"sku":"SKU-PAPER-A4","quantity":10}]}')"
check "提交返回 201" 201 "${resp%%|*}"
REQ_A="$(field '.id' "${resp#*|}")"; echo "REQ-A = $REQ_A"

say "4. 审批守卫：王芳（CFO）越权处理部门经理环节 → 403"
resp="$(request POST "/api/requisitions/$REQ_A/approve" '{"approver_id":"u_wang","decision":"approve","comment":"越权"}')"
check "越权审批状态码" 403 "${resp%%|*}"
check "错误码 not_current_approver" not_current_approver "$(field '.error' "${resp#*|}")"

say "5. 张敏完成第 1 轮第 1 环节（意见写入 JSON，不可改写）"
resp="$(request POST "/api/requisitions/$REQ_A/approve" '{"approver_id":"u_zhang","decision":"approve","comment":"部门确认用纸需求"}')"
check "张敏审批 200" 200 "${resp%%|*}"
check "审批后仍 pending" pending "$(field '.status' "${resp#*|}")"

say "6. 预算变更：行政预算总额调整为 100,000 元 → 未完成路径失效重算"
resp="$(request PATCH "/api/admin/budget-versions/BG-OFF-2026-v1" '{"total_cents":10000000,"note":"演示：预算下调"}')"
check "预算调整 200" 200 "${resp%%|*}"
check "影响申请数" 1 "$(field '.affected | length' "${resp#*|}")"
check "重算申请数" 1 "$(field '.recomputed | length' "${resp#*|}")"

resp="$(request GET "/api/requisitions/$REQ_A")"
BODY="${resp#*|}"
check "当前轮次变为第 2 轮" 2 "$(field '.active_revision' "$BODY")"
check "第 1 轮状态 invalidated" invalidated "$(field '.paths[0].status' "$BODY")"
check "第 2 轮状态 active" active "$(field '.paths[1].status' "$BODY")"
check "历史意见仍为 1 条且属第 1 轮" 1 "$(field '.opinions | length' "$BODY")"
check "历史意见内容未改写" "部门确认用纸需求" "$(field '.opinions[0].comment' "$BODY")"
check "旧预留已释放笔数" 1 "$(field '[.reservations[] | select(.status=="released")] | length' "$BODY")"
check "新预留持有笔数" 1 "$(field '[.reservations[] | select(.status=="held")] | length' "$BODY")"

say "7. 第 2 轮重新审批到底；李伟重复审批 → 409"
request POST "/api/requisitions/$REQ_A/approve" '{"approver_id":"u_zhang","decision":"approve","comment":"重算后部门复核通过"}' >/dev/null
resp="$(request POST "/api/requisitions/$REQ_A/approve" '{"approver_id":"u_li","decision":"approve","comment":"财务复核通过"}')"
check "第二轮终审通过" approved "$(field '.status' "${resp#*|}")"
check "意见总数为 3（旧 1 + 新 2）" 3 "$(field '.opinions | length' "${resp#*|}")"
resp="$(request POST "/api/requisitions/$REQ_A/approve" '{"approver_id":"u_li","decision":"approve","comment":"重复点击"}')"
check "终态重复审批 409" 409 "${resp%%|*}"
check "重复审批错误码" duplicate_approval "$(field '.error' "${resp#*|}")"

say "8. 审批人变更：IT 负责人赵磊 → 孙杰，服务器单路径按新名册重算"
resp="$(request POST /api/requisitions '{"title":"研发服务器采购","applicant_id":"u_chen","budget_version_id":"BG-IT-2026-v1","candidate_id":"path-standard","items":[{"sku":"SKU-SRV-R7","quantity":1}]}')"
REQ_B="$(field '.id' "${resp#*|}")"; echo "REQ-B = $REQ_B"
resp="$(request PUT /api/admin/roles/it_director/approver '{"approver_id":"u_sun"}')"
check "审批人变更 200" 200 "${resp%%|*}"
check "重算路径数" 1 "$(field '.recomputed | length' "${resp#*|}")"
resp="$(request GET "/api/requisitions/$REQ_B")"
BODY="${resp#*|}"
check "重算后 IT 环节审批人为孙杰" u_sun "$(field '[.paths[-1].steps[] | select(.role=="it_director")][0].approver_id' "$BODY")"
request POST "/api/requisitions/$REQ_B/approve" '{"approver_id":"u_zhang","decision":"approve","comment":"部门同意"}' >/dev/null
request POST "/api/requisitions/$REQ_B/approve" '{"approver_id":"u_sun","decision":"approve","comment":"技术方案可行"}' >/dev/null
resp="$(request POST "/api/requisitions/$REQ_B/approve" '{"approver_id":"u_li","decision":"approve","comment":"财务通过"}')"
check "新名册全链路审批通过" approved "$(field '.status' "${resp#*|}")"

say "9. 撤回 REQ-C：额度必须释放"
resp="$(request POST /api/requisitions '{"title":"临时耗材申请","applicant_id":"u_wu","budget_version_id":"BG-OFF-2026-v1","candidate_id":"path-fast","items":[{"sku":"SKU-PAPER-A4","quantity":5}]}')"
REQ_C="$(field '.id' "${resp#*|}")"
resp="$(request POST "/api/requisitions/$REQ_C/withdraw" '{"applicant_id":"u_wu"}')"
check "撤回 200" 200 "${resp%%|*}"
check "状态 withdrawn" withdrawn "$(field '.status' "${resp#*|}")"
check "预留已释放" released "$(field '.reservations[0].status' "${resp#*|}")"
resp="$(request POST "/api/requisitions/$REQ_C/withdraw" '{"applicant_id":"u_wu"}')"
check "重复撤回 409" 409 "${resp%%|*}"

say "10. JSON 落盘文件"
for f in budgets catalog approvers requisitions opinions reservations events meta; do
  echo "  data/$f.json  $(wc -c < "$DATA_DIR/$f.json") bytes"
done
echo "--- opinions.json 意见条数：$(jq '.opinions | length' "$DATA_DIR/opinions.json")"
echo "--- reservations.json 状态分布：$(jq -r '.reservations | group_by(.status)[] | "\(.[0].status)=\(length)"' "$DATA_DIR/reservations.json" | tr '\n' ' ')"
echo "--- events.json 事件条数：$(jq '.events | length' "$DATA_DIR/events.json")"

say "🎉 演示全部断言通过"
