# 活动报名审核服务

面向活动报名的审核工作台：按身份与提交时间归并重复申请、筛出字段冲突记录、
支持逐项对照与多轮审核，补充材料只更新未确认字段，撤回材料仅使引用它的结论失效；
已审字段、补充证据和版本历史全部写入本地 JSON 文件。后端仅使用 Go 1.24 标准库，
前端为原生 HTML/JavaScript，无第三方依赖。

## 运行

```bash
go run ./cmd/auditserver -addr :8080 -data data -web web
```

首次启动会在 `data/audit-state.json` 写入演示数据（4 个身份、8 次提交）。
加 `-no-seed` 可使用空数据启动。浏览器打开 `http://localhost:8080`。

## 核心规则

- **身份归并**：`internal/merge` 对身份证、手机号等标识归一化后分组，
  组内按提交时间排序；同一字段出现多个取值即标记为冲突，候选值默认取最新提交。
- **冲突筛选**：`GET /api/applications?conflict=true` 只返回含冲突字段的申请。
- **逐项对照**：字段保留每次提交的取值及来源提交 ID，前端并排展示。
- **多轮审核**：确认字段会生成结论与版本历史；轮次决策为 `need_material` 时
  自动开启下一轮，`approved`/`rejected` 结束审核。
- **补充材料**：只允许更新未确认字段；请求中若包含已确认字段会整体拒绝（422）。
- **并发控制**：每个申请带 `version`，基于旧版本提交返回 `409` 冲突，
  前端提示后自动刷新为最新版本。
- **角色脱敏**：`X-Role` 取 `admin`/`reviewer`/`applicant`。
  admin 见全部明文；reviewer 不可见高敏字段（手机、身份证、紧急联系电话）；
  applicant 仅可见公开字段，其余按字段类型掩码。
- **撤回级联**：撤回材料只影响引用它的结论（标记 `stale`），
  失去唯一佐证的已确认字段回到待确认状态，无关申请版本号不变。
- **本地洞察**：`internal/insight` 以确定性规则提炼待确认项与风险提示，
  不调用任何外部服务。
- **持久化**：互斥锁串行化写操作，临时文件 + rename 原子落盘 JSON。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/applications?conflict=true` | 归并申请列表，可仅看冲突 |
| GET | `/api/applications/{id}` | 申请详情（按 `X-Role` 脱敏） |
| GET | `/api/applications/{id}/insights` | 待确认项与风险提示 |
| POST | `/api/applications/{id}/confirm` | 确认字段（带 `version`、`evidence`） |
| POST | `/api/applications/{id}/decision` | 提交本轮结论 |
| POST | `/api/applications/{id}/supplement` | 补充材料并更新未确认字段 |
| GET | `/api/materials` | 材料列表（含撤回标记） |
| POST | `/api/materials/withdraw` | 撤回材料并级联失效结论 |
| GET | `/api/meta/fields` | 字段标签与隐私级别 |

## 测试

```bash
go test ./...
```

覆盖身份归并与冲突识别、角色脱敏、补充材料规则、乐观并发冲突、
撤回级联失效、多轮审核以及 HTTP 层状态码。
