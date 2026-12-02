#!/usr/bin/env bash
# 端到端冒烟：启动服务后运行 `bash scripts/smoke.sh`（默认 http://localhost:18080，
# 可用 `PORT=28080 bash scripts/smoke.sh` 或 `BASE=http://host:port bash scripts/smoke.sh` 覆盖）。
# 依赖 curl 与 jq。
set -u

BASE="${BASE:-http://localhost:${PORT:-18080}}"
PASS=0
FAIL=0

check() { # description expected actual
  if [ "$2" == "$3" ]; then
    echo "  ✅ $1"; PASS=$((PASS+1))
  else
    echo "  ❌ $1 (期望=$2 实际=$3)"; FAIL=$((FAIL+1))
  fi
}

jqget() { jq -r "$1" 2>/dev/null; }

echo "== 1. 健康检查与静态看板 =="
HEALTH=$(curl -s "$BASE/api/health")
check "health.status" "ok" "$(echo "$HEALTH" | jqget '.status')"
check "index.html 可访问" "200" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/")"
check "app.js 可访问" "200" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/app.js")"
check "styles.css 可访问" "200" "$(curl -s -o /dev/null -w '%{http_code}' "$BASE/styles.css")"

echo "== 2. 本地 mock 元数据 =="
check "渠道数" "6" "$(curl -s "$BASE/api/mock/channels" | jqget '.channels | length')"
check "目标数" "4" "$(curl -s "$BASE/api/mock/goals" | jqget '.goals | length')"
SUGG=$(curl -s "$BASE/api/mock/suggestions?goal=acquisition&channel=sms")
check "素材建议非空" "true" "$(echo "$SUGG" | jqget '.creative.copy != null')"
check "审批建议非空" "true" "$(echo "$SUGG" | jqget '.approval.approver != null')"
check "发送建议非空" "true" "$(echo "$SUGG" | jqget '.send.bestTime != null')"

echo "== 3. 正常流程：创建活动生成任务 DAG =="
CREATE=$(curl -s -X POST "$BASE/api/campaigns" -H 'Content-Type: application/json' -d '{
  "name":"冒烟测试活动","goal":"brand","channels":["email","push"],
  "startDate":"2026-12-20","endDate":"2027-01-05","owner":"冒烟运营"}')
CID=$(echo "$CREATE" | jqget '.campaign.id')
check "创建返回 201 由调用方关注；活动 ID 非空" "true" "$([ -n "$CID" ] && echo true || echo false)"
check "任务数 = 1+2*4 = 9" "9" "$(echo "$CREATE" | jqget '.campaign.tasks | length')"
check "send-email 依赖 approval-email" "approval-email" "$(echo "$CREATE" | jqget '.campaign.tasks[] | select(.id=="send-email") | .deps[0]')"
check "audience 归属数据团队（跨团队边起点）" "数据团队" "$(echo "$CREATE" | jqget '[.campaign.tasks[] | select(.id=="audience")][0].team')"
check "creative-email 归属设计团队" "设计团队" "$(echo "$CREATE" | jqget '[.campaign.tasks[] | select(.id=="creative-email")][0].team')"

echo "== 4. 延期传播（跨团队） =="
DELAY=$(curl -s -X POST "$BASE/api/campaigns/$CID/delay" -H 'Content-Type: application/json' \
  -d '{"taskId":"audience","days":3,"reason":"冒烟：数据源延迟","by":"方舟"}')
check "audience 偏移 +3" "3" "$(echo "$DELAY" | jqget '.campaign.tasks[] | select(.id=="audience") | .shiftDays')"
check "send-push 传播偏移 +3" "3" "$(echo "$DELAY" | jqget '.campaign.tasks[] | select(.id=="send-push") | .shiftDays')"
check "延期事件标记跨团队" "true" "$(echo "$DELAY" | jqget '.campaign.delayEvents[-1].crossTeam')"

echo "== 5. 依赖门禁 + 顺序调整 + 审批自动锁定 =="
CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/campaigns/$CID/tasks/send-email/complete" -H 'Content-Type: application/json' -d '{}')
check "未满足依赖完成发送 -> 409" "409" "$CODE"
curl -s -X POST "$BASE/api/campaigns/$CID/tasks/audience/complete" -H 'Content-Type: application/json' -d '{}' > /dev/null
curl -s -X POST "$BASE/api/campaigns/$CID/tasks/creative-email/complete" -H 'Content-Type: application/json' -d '{}' > /dev/null
APPR=$(curl -s -X POST "$BASE/api/campaigns/$CID/tasks/approval-email/complete" -H 'Content-Type: application/json' -d '{"by":"王敏"}')
check "审批后素材自动锁定" "true" "$(echo "$APPR" | jqget '.campaign.tasks[] | select(.id=="creative-email") | .locked')"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/campaigns/$CID/tasks/creative-email/move" -H 'Content-Type: application/json' -d '{"direction":"up"}')
check "锁定任务调整顺序 -> 409" "409" "$CODE"
MOVE=$(curl -s -X POST "$BASE/api/campaigns/$CID/tasks/creative-push/move" -H 'Content-Type: application/json' -d '{"direction":"up"}')
check "独立任务相邻交换成功（无错误）" "null" "$(echo "$MOVE" | jqget '.error // null')"

echo "== 6. 渠道失败：保留步骤 + 补偿点 =="
curl -s -X POST "$BASE/api/mock/fault" -H 'Content-Type: application/json' -d '{"channel":"email","on":true}' > /dev/null
EXEC=$(curl -s -X POST "$BASE/api/campaigns/$CID/tasks/send-email/execute" -H 'Content-Type: application/json' -d '{"by":"李楠"}')
check "失败后发送任务状态 failed" "failed" "$(echo "$EXEC" | jqget '.campaign.tasks[] | select(.id=="send-email") | .status')"
check "已完成审批仍为 done" "done" "$(echo "$EXEC" | jqget '.campaign.tasks[] | select(.id=="approval-email") | .status')"
CP=$(curl -s "$BASE/api/compensations" | jq -r "[.points[] | select(.campaignId==\"$CID\" and .status==\"pending\")][0]")
CPID=$(echo "$CP" | jqget '.id')
check "生成补偿点" "true" "$([ -n "$CPID" ] && echo true || echo false)"
check "补偿动作 3 个" "3" "$(echo "$CP" | jqget '.actions | length')"

echo "== 7. 执行补偿（补偿券）并核验 JSON 留存 =="
COMP=$(curl -s -X POST "$BASE/api/compensations/$CPID/actions/compensate" -H 'Content-Type: application/json' -d '{"by":"运营"}')
check "补偿点闭环" "resolved" "$(echo "$COMP" | jqget '.compensation.status')"
check "补偿动作已执行" "executed" "$(echo "$COMP" | jqget '.compensation.actions[2].status')"
check "原始失败发送任务保留 failed" "failed" "$(echo "$COMP" | jqget '.campaign.tasks[] | select(.id=="send-email") | .status')"

echo "== 8. 台账接口 =="
check "锁定台账非空" "true" "$([ "$(curl -s "$BASE/api/locks" | jqget '.records | length')" -gt 0 ] && echo true || echo false)"
check "补偿台账含已闭环点" "resolved" "$(curl -s "$BASE/api/compensations" | jqget "[.points[] | select(.id==\"$CPID\")][0].status")"

echo
echo "冒烟结果：PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
