# 20261203

Repository initialized for 20261203.

## 幂等重试编排台

Go 1.24 标准库实现的工具重试编排服务：每次调用必须携带幂等键，结果区分
`not_executed` / `success` / `failed_retryable` / `unknown` 四态；结果未知时先对账
（本地 mock），禁止直接重发；未知结果与补偿记录持久化于 `data/calls.json`。

### 运行

```sh
go run .          # 默认 :8080，可用 ADDR 环境变量覆盖
```

打开 http://localhost:8080 查看调用链页面（原生 HTML/JavaScript），支持按状态筛选、
查看每次尝试明细、对挂起任务重新对账或手工结束（写入补偿记录）。

### API

- `POST /api/calls` 提交调用：`{tool, payload, idempotency_key, mock_outcome}`
- `GET /api/chains?status=` 按状态筛选调用链
- `GET /api/chains/{id}` 查看单条调用链
- `POST /api/chains/{id}/reconcile` 对未知结果重新对账
- `POST /api/chains/{id}/end` 手工结束挂起任务并写补偿记录
- `GET /api/records` 查看未知结果与补偿记录

`mock_outcome` 取值：`success` / `retryable_fail` / `unknown` /
`reconcile_success` / `reconcile_not_executed` / `random`，
重试判断与外部对账响应均由本地 mock 模拟（见 `mock.go`）。
