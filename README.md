# 测试用例生成服务

基于 Go 1.24 标准库（无第三方依赖）的测试用例生成服务，用例页为原生 HTML/JavaScript。

## 运行

```sh
go run ./cmd/server -addr :8080 -data data
```

打开 http://localhost:8080 进入用例页。

## 测试

```sh
go test ./...
```

## 设计要点

- **契约绑定**：每个接口契约绑定方法、路径、字段边界定义与仓库测试框架版本（`frameworkVersion`，默认 `go1.24`）。
- **生成前检查**：生成前对候选断言集做哈希去重，并对照已有覆盖，重复断言不重复生成。
- **本地 mock 候选**：正常 / 异常 / 边界候选由本地 mock（`internal/gen/mock.go`）按契约边界定义产出，未覆盖字段不计为通过。
- **JSON 持久化**：契约与用例（含来源、契约快照、过期状态）写入 `data/contracts.json` 与 `data/cases.json`。
- **接口变更**：契约内容快照变化时，仅该契约的活跃用例标记为 `stale`；重跑时断言一致的过期用例自动复活并绑定新快照。
- **部分失败可重试**：`mockFlaky` 契约模拟边界候选首次失败（`failed`），再次生成仅重试失败项。
- **人工保护**：人工修改的用例标记 `manualEdited`，重跑与复活逻辑均不覆盖。

## API

- `GET/POST /api/contracts`、`DELETE /api/contracts/{id}`
- `GET /api/cases?contractId=`
- `POST /api/generate/{contractId}`（生成 / 重试 / 复活）
- `POST /api/cases/{id}/manual`（人工修改）
- `GET /api/coverage`（字段覆盖，未覆盖不计通过）
