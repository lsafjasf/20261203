# 20261203

Repository initialized for 20261203.

## 工具确认服务（toolconfirm）

纯 Go 1.24 标准库实现的工具动作确认服务：工具确认绑定**计划哈希、权限范围和失效时间**，
模拟影响范围由本地 mock 返回，待确认页为原生 HTML/JavaScript，计划哈希与执行结果归档到 JSON 文件。

### 核心规则

- 计划哈希：对工具名、参数、权限范围、过期时间做规范化 JSON 编码后计算 SHA-256；
  工具参数或影响范围变化会得到新哈希，旧确认无法复用，必须重新审批。
- 确认绑定版本：前端确认/拒绝时必须回传所见的具体计划哈希，服务端常量时间比对并重新校验哈希与过期时间。
- 并发去重：同一计划哈希在提交时加锁，首个请求创建待确认记录，并发请求复用同一待确认结果；
  已执行记录永久复用，保证副作用只执行一次。
- 本地 mock：`internal/mock` 按工具与参数确定性推导影响范围（资源、权限动作），不访问任何外部服务。
- 归档：`data/archive.json`（可通过 `-archive` 指定）以 JSON 数组记录 plan/approved/rejected/expired/result
  事件，写入互斥并通过临时文件 + rename 原子替换。
- 待确认页：`GET /confirm/{id}`，原生 HTML + `app.js`，无框架、无 CDN，展示版本哈希、过期倒计时、
  参数、mock 影响范围与权限范围。

### 运行

```bash
go run ./cmd/toolconfirm -addr :8080 -archive data/archive.json -ttl 5m
```

### API

- `POST /api/actions` — 提交动作 `{"tool":"delete_file","params":{"path":"/tmp/a.txt"}}`，返回待确认记录。
- `GET  /api/confirmations/{id}` — 查询确认状态。
- `POST /api/confirmations/{id}/approve` — 确认，请求体 `{"planHash":"<所见哈希>"}`。
- `POST /api/confirmations/{id}/reject` — 拒绝，同样绑定计划哈希。
- `POST /api/confirmations/{id}/execute` — 执行已确认计划；重复调用返回缓存结果，不重复副作用。

### 测试

```bash
go test -race -count=1 ./...
```

### 目录

- `internal/plan` — 计划结构、SHA-256 版本哈希、过期判定。
- `internal/mock` — 本地模拟影响范围、权限范围与执行结果。
- `internal/confirm` — 确认状态机、按哈希加锁、并发复用、只执行一次。
- `internal/archive` — 互斥、原子写入的 JSON 归档。
- `internal/server` — HTTP API 与 `embed` 托管的原生确认页。
- `cmd/toolconfirm` — 服务入口，含过期清理协程与优雅关停。
