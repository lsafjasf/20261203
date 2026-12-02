# Refactor Guard

一个基于安全检查点的增量重构编排器。计划同时分析调用方、测试覆盖和共享模块；执行入口由 Go 1.24 标准库 HTTP 服务校验，步骤页使用原生 HTML/CSS/JavaScript，不依赖前端框架。

## 运行

```bash
go run .
```

打开 <http://localhost:8080>。首次启动会在 `data/` 下生成一个演示计划，并将运行状态写入 JSON 文件。

可选环境变量：

```bash
ADDR=:9090 DATA_DIR=./data go run .
```

## 核心流程

1. 分析器并行收集调用方、测试覆盖和共享模块证据，再合并为影响位置。
2. 本地 mock 根据证据生成重构建议和固定验证顺序；所有结果不访问网络。
3. 执行前校验三类分析、依赖、增量范围、mock 顺序、外部幂等键和检查点能力。
4. 每个未确认步骤执行前，写入依赖快照和回滚点，并保存代码版本。
5. 任一步骤失败时恢复最近检查点；已确认步骤保持冻结，恢复执行时只复用、不重放。
6. 代码步骤只重算影响分析给出的位置；外部步骤使用稳定键，失败恢复后复用已完成结果。

页面上的“模拟半途失败”会在中间验证步骤注入失败，随后可用“从检查点恢复”观察确认步骤复用和幂等结果复用。

## JSON 产物

运行数据保存在 `DATA_DIR` 指定的目录：

| 文件 | 内容 |
| --- | --- |
| `plans.json` | 重构计划、三路分析、步骤状态和依赖 |
| `dependency-snapshots.json` | 每个检查点对应的依赖快照 |
| `verification-tasks.json` | 验证任务的运行状态和输出 |
| `rollback-points.json` | 检查点上下文、确认步骤和代码版本 |
| `idempotency.json` | 外部 mock 调用的幂等结果 |
| `execution-events.json` | 执行、检查和回滚事件 |

所有文件通过临时文件加原子重命名写入，避免中途写入产生半截 JSON。

## HTTP API

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/health` | 服务、存储和 mock 状态 |
| `GET /api/plans` | 计划列表 |
| `GET /api/plans/{id}` | 步骤页所需的完整状态 |
| `GET /api/plans/{id}/safety` | 独立安全检查报告 |
| `POST /api/plans/{id}/execute` | 从当前状态执行；支持 `failAtStepId` 注入失败 |
| `POST /api/plans/{id}/resume` | 从最近检查点恢复并跳过已确认步骤 |

注入失败示例：

```bash
curl -X POST http://localhost:8080/api/plans/plan-billing-invoice/execute \
  -H 'Content-Type: application/json' \
  -d '{"failAtStepId":"step-verify-callers"}'

curl -X POST http://localhost:8080/api/plans/plan-billing-invoice/resume \
  -H 'Content-Type: application/json' \
  -d '{}'
```

## 代码结构

- `main.go`：服务启动、静态资源嵌入和演示计划初始化。
- `internal/refactor/analyzer.go`：三路并行影响分析。
- `internal/refactor/mock.go`：本地建议、验证和外部接口 mock。
- `internal/refactor/planner.go`：计划组装和演示仓库图。
- `internal/refactor/safety.go`：执行入口安全检查。
- `internal/refactor/executor.go`：检查点执行、失败恢复和幂等复用。
- `internal/refactor/updater.go`：仅针对影响位置的增量更新。
- `internal/refactor/store.go`：JSON 原子持久化。
- `web/`：原生步骤页。

## 验证

```bash
go test ./...
go test -race ./...
go vet ./...
node --check web/app.js
```
