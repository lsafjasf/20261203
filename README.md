# 20261203

## 问题单转故事卡服务

把问题单（Issue）转换为故事卡（Story Card）的小型全栈示例：

- Go 1.24 标准库 `net/http` 服务，无第三方依赖、无构建前端框架
- 数据持久化为 `data/` 下的 JSON 文件（原子写 + 互斥锁）
- 编辑页为原生 HTML/JavaScript（`web/` 目录）

### 运行

```bash
go run ./cmd/server -data data -static web -addr :8080
# 打开 http://localhost:8080/
go test ./...
```

首次启动会自动写入 3 条演示问题单和本地角色目录。

### 业务规则落点

| 需求 | 实现位置 |
| --- | --- |
| 转卡保留来源、验收条件、负责人 | `internal/service/cards.go`（`Sources` 原样保留、AC 去重合并） |
| 问题单版本按稳定标识合并 | `internal/service/service.go`（`IngestIssue`，相同内容不产生新版本） |
| 编辑页原生 HTML/JS | `web/index.html`、`web/card.html`、`web/card.js` 等 |
| 角色/目标/待确认项/冲突写入 JSON | `data/roles.json`、`story_cards.json`、`open_questions.json`、`conflicts.json` |
| 合并后可拆分 | `internal/service/update.go`（`Split`，子卡记录 `parentCardId`） |
| AC 变化只重算受影响场景 | `internal/scenario/generate.go`（`RebuildChanged`，未变 AC 场景版本不动） |
| 已确认负责人不被草稿覆盖 | `internal/service/update.go`（`ApplyDraft` 返回 `ErrOwnerLocked`，HTTP 409） |
| 角色/目标候选本地 mock | `internal/mockcandidates/mock.go`（确定性输出，无外部调用） |

### 主要 API

- `POST /api/issues`：按 `stableId` 上报/合并问题单版本
- `POST /api/candidates`：基于选中问题单生成角色与目标候选
- `POST /api/cards/convert`：把一个或多个相似问题单转为故事卡
- `PATCH /api/cards/{id}`：保存草稿（含 AC 增量更新）
- `POST /api/cards/{id}/confirm-owner`：确认并锁定负责人
- `POST /api/cards/{id}/split`：按验收条件拆分故事卡
- `GET/POST /api/cards/{id}/questions`、`POST /api/questions/{id}/resolve`
- `GET /api/cards/{id}/conflicts`、`POST /api/conflicts/{id}/resolve`
