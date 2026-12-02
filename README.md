# 20261203

Repository initialized for 20261203.

## 错误文案管理服务（errortexts）

仅依赖 Go 1.24 标准库的错误文案管理服务。编辑页为原生 HTML/JavaScript，
所有数据写入本地 JSON 文件，无外部服务或前端构建步骤。

### 核心规则与实现位置

| 需求 | 实现 |
| --- | --- |
| 文案同时关联错误码、支持流程、语言区域 | 条目唯一键 `(errorCode, processId, processVersion, locale)`，见 `internal/store/entries.go` |
| 支持流程更新后文案需重审 | `Store.UpdateProcess` 创建新版本并把旧版本文案置为 `needsReview`，见 `internal/store/batch.go` |
| 多语言回退只能同一流程版本，缺译不混用 | `Store.Resolve` 仅在指定版本内沿 `zh-CN → zh → en` 链查找，无同版本译文返回 `ErrNoSameVersion`（HTTP 409） |
| 恢复动作、支持编号、版本记录写入 JSON | 条目内嵌 `recovery`、`supportTicket`；`changelog.json` 记录流程升级与发布 |
| 已发布文案保留历史 | 每次人工修改/发布/归档都向 `entry.history` 追加不可变 `Revision`，归档而非删除 |
| 人工修改不被批量覆盖 | 人工保存即置 `manualOverride=true`；`Store.BatchUpdate` 跳过并在 `skippedManualOverride` 返回 |
| 用户说明候选本地 mock 生成 | `internal/mocknote` 按错误码/语言/流程/恢复动作确定性生成三条候选 |
| 编辑页保持原生 HTML/JavaScript | `internal/httpapi/web_assets/`（`index.html`、`styles.css`、`app.js`），通过 `embed` 打包 |

### 数据文件（`data/`，由 `cmd/seed` 生成）

- `processes.json`：支持流程及全部历史版本
- `error_codes.json`：错误码目录
- `entries.json`：文案条目，含恢复动作、支持编号与完整历史修订
- `changelog.json`：流程升级、发布等版本记录
- `meta.json`：ID 计数器

### 运行

```bash
go run ./cmd/seed -data data         # 生成演示数据（可重复执行，已存在则跳过）
go run ./cmd/errortexts -addr :8080 -data data
# 浏览器打开 http://localhost:8080/
```

### 主要 API

- `GET/POST /api/processes`，`POST /api/processes/{id}/versions`（升级并触发重审）
- `GET/POST /api/error-codes`
- `GET/POST /api/entries`，`PUT /api/entries/{id}`（人工修改），
  `POST /api/entries/{id}/publish|archive|port|clear-review`
- `GET /api/entries/{id}/candidates`（本地 mock 候选）
- `POST /api/batch`（自动跳过人工修改条目）
- `GET /api/review-queue`，`GET /api/resolve`，`GET /api/changelog`

### 测试

```bash
go test ./...
```
