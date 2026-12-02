# apidiff 破坏性变更影响登记台

面向接口破坏性变更的调用方登记与版本生命周期管理。差异由 **Go 1.24 标准库**
服务计算，影响页保持**原生 HTML/JavaScript**（无框架、无第三方依赖），
调用方版本、误报标记、剩余风险全部写入**本地 JSON 文件**。

## 运行

```bash
go run ./cmd/apidiff -addr :8080 -data data/registry.json
# 打开 http://localhost:8080
go test ./...
```

## 目录结构

```
mock/                     本地 mock 接口定义（v1/v2/v3），含迁移步骤
  v1.json v2.json v3.json
  types.go                go:embed 加载 mock
internal/diff/            差异引擎：方法/字段级破坏性变更 + 稳定指纹
internal/registry/        JSON 登记：flock + CAS + 原子写入 + 业务操作
internal/scan/            相邻版本扫描并合并进登记
internal/server/          HTTP API + 聚合视图
internal/server/web/      原生 index.html / app.js（go:embed 内嵌）
cmd/apidiff/              入口
```

## 需求约束如何落地

- **破坏性变更关联调用方登记与版本生命周期**：扫描产生的每条变更以稳定指纹
  存入 `changeIndex`，调用方登记时按其当前版本与 `introducedIn` 比较生成影响；
  变更生命周期 `open → announced → deprecated → sunset` 独立维护。
- **Go 1.24 标准库计算受影响字段**：`internal/diff` 仅用标准库，识别
  字段移除、类型变更、可选变必填、路径变更、方法移除/新增，输出 `affectedFields`。
- **影响页原生 HTML/JavaScript**：`internal/server/web` 纯 `fetch + DOM`，
  通过 `go:embed` 由同一二进制提供，不引入任何前端框架。
- **调用方版本/误报/剩余风险写 JSON**：`data/registry.json` 含
  `callers`、`impacts`、`judgments`、`changeLifecycle`、`changeIndex`、`revision`。
- **升级只撤销对应影响**：`UpgradeCaller` 仅把 `fixedIn <= 新版本` 的 `open`
  影响置为 `resolved`；误报（人工判断）不自动撤销，剩余风险继续可见。
- **人工判断不被重扫覆盖**：`judgments` 独立成区，扫描器只读不写；
  重扫时同指纹影响保留人工/升级状态，已消失指纹的 open 影响标记为 `stale`。
- **并发登记保留旧值**：写入走 `flock` 互斥 + 临时文件 rename 原子替换，
  并支持 `expectedRevision` 乐观锁（CAS），冲突返回 409，重复登记拒绝并保留旧值。
- **迁移步骤与字段变化来自本地 mock**：`migrationSteps` 写在 mock 新版本定义里，
  差异引擎原样挂到每条变更，服务端不发明迁移文案。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/scan` | 重新扫描 mock 相邻版本并合并登记（不重置人工判断） |
| GET | `/api/registry` | 聚合视图：调用方、影响、变更、生命周期、统计 |
| POST | `/api/callers` | 登记调用方；可带 `expectedRevision` 做 CAS |
| POST | `/api/callers/upgrade` | 登记升级，撤销 `fixedIn` 已覆盖的对应 open 影响 |
| POST | `/api/judgments` | 人工判断：误报标记、剩余风险、复核备注 |
| POST | `/api/lifecycle` | 推进变更生命周期 |
| GET | `/api/mock` | 查看本地 mock 版本与已知版本号 |

影响状态：`open`（待处理）、`false_positive`（人工误报）、
`resolved`（升级撤销）、`stale`（变更在最新扫描中已消失）。

## 关键设计

- **稳定指纹**：`sha256(method|kind|direction|field)`，与扫描批次无关，
  是跨重扫关联人工判断和影响记录的主键。
- **乐观锁**：`expectedRevision > 0` 时校验登记修订号；不传或为 0/-1 表示
  普通请求。冲突返回 `409 registry revision conflict`，前端提示后刷新重试。
- **版本比较**：仅支持 `vMAJOR.MINOR.PATCH`，非法/降级请求返回 422。
