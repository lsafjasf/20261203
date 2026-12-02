# 事故响应指挥台

一个只依赖 Go 1.24 标准库的事故响应清单服务。等级变更会由服务端重新计算任务；阶段推进、不可逆动作确认、已完成任务和人工备注锁定都在服务端校验。清单页使用原生 HTML/JavaScript，外部通知、建单、通知模板和排查建议均由本地 mock 提供。

## 运行

```bash
go run .
```

打开 <http://localhost:8090>。可通过环境变量调整监听端口和状态文件：

```bash
PORT=9000 STATE_FILE=/tmp/incident-state.json go run .
```

首次启动会创建 `data/state.json`。事故、任务负责人、完成证据、任务版本、工作流步骤和外部动作回执均原子写入该文件。

## 核心行为

- **等级重算**：`SEV1`、`SEV2`、`SEV3` 各有一套任务模板。升级或降级时重新计算当前任务，已完成的非当前等级任务会转入锁定历史，不会被删除。
- **阶段校验**：阶段只能按 `detected → triage → mitigation → recovery → resolved` 逐级推进，任务只能在所属阶段或之后完成。
- **不可逆动作**：除阶段与证据校验外，必须提交精确确认口令，例如 `CONFIRM-RESTART_PRIMARY`。
- **锁定**：任务完成后负责人、证据和备注不可修改；人工备注首次保存后锁定。
- **部分失败重试**：通知和建单各自持久化状态。重试接口只处理 `failed` 步骤，成功步骤永久跳过。
- **幂等**：每个外联步骤有稳定的幂等键，本地 mock 维护回执账本；重复执行不会新增通知或工单。
- **任务版本**：每次人员/证据/备注、完成动作或等级重算都会更新事故修订号，相关任务的 `version` 写入 JSON。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/incidents` | 事故列表 |
| `POST` | `/api/incidents` | 创建事故，body：`{"title":"...","severity":"SEV2"}` |
| `GET` | `/api/incidents/{id}` | 事故详情与任务 |
| `PATCH` | `/api/incidents/{id}/severity` | 调整等级并重算清单，body：`{"severity":"SEV1"}` |
| `PATCH` | `/api/incidents/{id}/phase` | 推进阶段，body：`{"phase":"triage"}` |
| `PATCH` | `/api/incidents/{id}/tasks/{taskId}` | 保存负责人、证据或首次人工备注 |
| `POST` | `/api/incidents/{id}/tasks/{taskId}/complete` | 完成任务，body：`{"owner":"...","evidence":"...","confirmToken":"...","manualNote":"..."}` |
| `POST` | `/api/incidents/{id}/workflow/execute` | 执行成功与待执行步骤 |
| `POST` | `/api/incidents/{id}/workflow/retry` | **只**重试失败步骤 |
| `GET` | `/api/incidents/{id}/suggestions` | 本地排查建议 |
| `GET` | `/api/incidents/{id}/notification-templates` | 本地通知模板 |
| `GET` | `/api/mock/actions` | 本地 mock 外部动作账本 |

工作流执行可模拟部分失败：

```json
{"simulateFailure":["create_ticket"]}
```

随后调用 `/workflow/retry`，只会重试 `create_ticket`。重复调用重试接口不会再产生外部动作。

## 验证

```bash
go test -race ./...
node --check web/app.js
```

测试覆盖等级升降后的任务保留、完成项与备注锁定、阶段和不可逆动作校验、部分失败后的单步重试及幂等持久化。
