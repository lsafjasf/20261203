# 20261203

Repository initialized for 20261203.

## 运行手册系统（Go 1.24 标准库 + 原生 HTML/JS）

手册步骤包含前置条件、命令与回滚检查；服务版本、命令权限与回滚顺序校验仅使用
Go 标准库；前置检查步骤与事故提示来自本地 mock（`data/mock/`）；服务版本变化后
自动重新验证步骤有效性，失效命令阻断发布，失效步骤与人工替换记录持久化在
`data/state/blocks.json`。

### 启动

```sh
go run ./cmd/runbook-server -addr :8080
# 打开 http://localhost:8080
```

### API

- `GET /api/runbook` 手册（步骤含前置条件/命令/回滚检查）
- `GET /api/service` 当前服务版本
- `POST /api/service/version` 变更版本并重新验证（失效步骤写入阻断状态）
- `GET /api/status` 前置检查、命令权限、回滚顺序校验报告
- `GET /api/release/check` 发布门禁（存在未解决失效步骤时阻断）
- `POST /api/replacements` 人工替换失效命令（校验权限与版本后解除阻断）
- `GET /api/mock/checks`、`GET /api/mock/incidents` 本地 mock 数据

### 测试

```sh
go test ./...
```
