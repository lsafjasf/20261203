# 指标问答服务（metricqa）

Go 1.24 标准库实现的指标问答演示服务：问答返回**定义、公式、负责人、生效版本及其来源**；
分析员追问口径差异时按**租户 + 权限锁定同一数据快照**；页面为**原生 HTML/JavaScript**，
无前端框架与构建步骤；回滚或负责人变化后旧答案**标记过期**，历史结果以 **JSON 文件**落盘；
多版本**并列展示**，**禁止跨租户拼接**，解释文本由**本地 mock** 返回，重算只影响相关指标。

## 运行

```bash
go run ./cmd/server -addr :8080 -history data/history -web web
# 浏览器打开 http://localhost:8080
go test ./...
```

## 演示令牌（服务端决定租户，客户端无法越权指定）

| 令牌 | 租户 | 权限 |
| --- | --- | --- |
| `token-retail-analyst` | retail | 只读 |
| `token-retail-admin` | retail | 只读 + 回滚/负责人/重算 |
| `token-fin-admin` | consumer-finance | 只读 + 管理 |

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/metrics` | 租户目录，并获取/复用锁定快照 |
| POST | `/api/ask` | 指标问答，四要素均带 `source` 来源 |
| POST | `/api/caliber` | 口径追问，强制携带 `snapshotId` 复用同一快照，返回多版本并列与 mock 解释 |
| GET | `/api/history` | 读取当前租户落盘的历史 JSON |
| POST | `/api/admin/rollback` | 回滚到旧版本，相关历史答案标记过期 |
| POST | `/api/admin/owner` | 变更负责人，相关历史答案标记过期 |
| POST | `/api/admin/recalc` | 重算，仅影响目标指标及其下游依赖闭包 |

## 需求映射

- **四要素带来源**：`domain.FieldSource` 同时携带值与 `Source`（system/record/version/生效时间/内容哈希）。
- **租户 + 权限快照锁定**：`store.Snapshot` 以租户 ID 与权限集合哈希为键；目录版本变化后旧快照不再复用，
  追问经 `CheckSnapshot` 强制校验，跨租户或权限变化返回 403。
- **多版本并列、不跨租户**：口径追问只从同一快照的同一指标取版本，前端表格并列渲染；
  跨租户取指标直接报错，不做任何拼接。
- **过期标记 + JSON 历史**：每次问答在 `data/history/*.json` 原子写入独立文件；
  回滚/负责人变更/重算只重写相关指标的历史文件，置 `stale=true` 与 `staleReason`。
- **本地 mock 解释与重算**：`internal/mock` 确定性生成口径差异解释；重算按依赖边求下游闭包，
  只更新闭包内指标的生成代数与数值。
- **原生页面**：`web/index.html` + `web/app.js`，仅用 `fetch` 与 DOM API。

## 目录结构

```
cmd/server/        程序入口
internal/domain/   领域模型与权限/内容哈希
internal/store/    内存目录、快照锁定、JSON 历史、回滚/负责人/重算
internal/mock/     本地口径解释
internal/server/   net/http 路由、鉴权与处理器
web/               原生 HTML/JS 问答页
```
