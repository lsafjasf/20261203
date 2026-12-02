# 20261203

Repository initialized for 20261203.

## 多智能体交接服务

Go 1.24 标准库实现的交接校验服务 + 原生 HTML/JavaScript 面板。

### 运行

```sh
go run ./cmd/server -addr :8080 -data data -web web
```

打开 `http://localhost:8080/` 使用交接面板。

### 规则

- 交接携带目标、约束、证据、待确认项（`handoff/v1` Schema）。
- 规划代理提交计划哈希、负责人与租约，由服务校验后才写检查点。
- 检查点写入 `data/checkpoints/<id>.json`，权限快照写入 `data/permissions/<id>.json`。
- 租约互斥：两个代理不得同时写同一交接状态。
- 执行代理读到不兼容 Schema 或缺字段时退回（fallback），不猜字段。
- 审阅补充追加到 `data/reviews/<id>.json`，所有版本保留。
- 规划与审阅响应由本地 mock 提供：`POST /mock/planner`、`POST /mock/reviewer`。

### 测试

```sh
go test ./...
```
