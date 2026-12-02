# 20261203

Repository initialized for 20261203.

## redactd · 工具结果字段级脱敏服务

工具返回日志、配置或用户数据时，先按字段策略脱敏再送入模型上下文；脱敏失败即终止该工具结果（fail-closed）。仅使用 Go 标准库（go 1.24）。

### 运行

```sh
go run ./cmd/redactd -addr 127.0.0.1:8420
# 打开 http://127.0.0.1:8420 查看调用链页面（原生 HTML/JS）
```

### 结构

- `internal/redact` — 策略匹配与脱敏引擎（mask / partial / hash / tokenize / drop）
- `internal/store` — JSON 持久化：`data/policies.json`（策略）、`data/audit.json`（命中策略与审计标识）、`data/recovery.json`（恢复映射与访问日志）、`data/calls.json`（调用链）
- `internal/mock` — 本地 mock 工具日志（敏感样例均为虚构）
- `internal/server` — HTTP API；`web/` — 调用链页面

### 策略作用域

策略按 caller / model / purpose 通配匹配，最具体者胜出。例如 `gpt-*` 模型的邮箱走 `tokenize`，其他模型走 `partial`；`support-agent` + `billing` 用途的身份证号走 `tokenize`，其余直接 `drop`。

### 恢复映射（仅审计员）

```sh
curl -X POST localhost:8420/api/recover \
  -H 'X-Role: auditor' -H 'X-Auditor: auditor-01' \
  -d '{"token":"rtk_...","reason":"工单 #1234 用户核验"}'
```

每次恢复尝试（含失败）都会连同原因写入 `data/recovery.json` 的 `access_log`。
