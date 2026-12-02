# 依赖清单与许可证治理台（deplicense）

一个使用 **Go 1.24 标准库** 后端 + **原生 HTML/JavaScript** 清单页构建的依赖许可证治理服务。
覆盖直接依赖、传递依赖与许可证版本，导入后由 Go 服务建立应用映射；用途说明、许可证快照、
历史风险均以 JSON 文件持久化；依赖升级只重算受影响应用；缺失许可证一律显示「未知」而非通过；
人工说明不受批量操作覆盖；许可证异常与兼容建议由内置本地 mock 提供（无网络依赖、无第三方 Go 依赖）。

## 需求对照

| 需求 | 实现位置 | 验证 |
| --- | --- | --- |
| 同时覆盖直接/传递依赖与许可证版本 | `internal/ledger/types.go`（`Mapping.Relation`、`License.Version`）、`data/seed/manifest.json` | `TestSeedImportBuildsApplicationMapping`（直接 9 / 传递 9） |
| 导入后 Go 1.24 标准库建立应用映射 | `internal/ledger/import.go`（BFS 展开 requires 图、记录路径与深度）、`main.go`（`net/http` 方法路由） | `TestHTTPImportEndpoints`、E2E 脚本 |
| 清单页保持原生 HTML/JavaScript | `static/index.html`、`static/app.js`、`static/styles.css`（无框架、无构建） | `node --check static/app.js`、`TestHTTPServesNativeFrontend` |
| 用途说明/许可证快照/历史风险写入 JSON | `data/usage_notes.json`、`data/license_snapshots.json`、`data/historical_risks.json`（运行时由 `Store` 原子写入） | `TestJSONFilesWrittenAndReopen`、E2E 文件断言 |
| 升级只重算受影响应用 | `internal/ledger/upgrade.go`（反向映射求影响集，仅重建这些应用报告并刷新 `ComputedAt`） | `TestUpgradeRecomputesOnlyAffectedApps`（cli 报告指针/时间不变） |
| 缺失许可证显示未知而不是通过 | `internal/ledger/analyze.go` `evaluateRow`（SPDX 为空 → `unknown` 并提前返回） | `TestMissingLicenseIsUnknownNeverPass` |
| 人工说明不能被批量覆盖 | `internal/ledger/notes.go` `upsertNoteLocked`、`service.go` `BatchUpsertNotes`（manual 键跳过并回传保护清单） | `TestManualNotesProtectedFromBatchAndReimport` |
| 许可证异常与兼容建议由本地 mock 提供 | `internal/ledger/mock.go`（确定性异常规则、升级目录、兼容建议） | `TestMockAnomaliesAndSuggestions`、`GET /api/mock/*` |

## 快速开始

```bash
# 运行（默认监听 :8080，数据目录 data/；首次启动自动导入内置示例清单）
go run .

# 或编译后运行
go build -o deplicense .
./deplicense -addr :8080 -data data

# 运行全部测试（含竞态检测）
go test ./...
go test -race ./...

# 前端 JS 语法检查
node --check static/app.js
```

打开 <http://localhost:8080/> 即可看到清单页。也可用 `PORT=9000 go run .` 或 `-addr :9000`
更换端口；`-data` 指定 JSON 数据目录（默认 `data`）。若默认 `:8080` 被占用且未显式指定端口，
服务会自动回退到随机空闲端口并在启动日志中打印实际地址。

> 说明：仓库 `data/seed/manifest.json` 是内置示例清单（通过 `//go:embed` 编入二进制）；
> 首次启动时若数据目录为空会自动导入它，并在 `data/` 下生成八个 JSON 文件。
> 仓库中已附带一份按种子生成的 pristine 数据，可直接查看或删除后重新生成。

## 目录结构

```
main.go                     # 入口：flag、embed 静态资源与种子、HTTP Server 装配
go.mod                      # module deplicense，go 1.24，零第三方依赖
static/                     # 原生清单页（index.html / app.js / styles.css）
data/seed/manifest.json     # 内置示例清单（4 应用 / 11 依赖 / 18 映射 / 3 历史风险）
data/*.json                 # 运行时持久化：apps/dependencies/mappings/
                            #   license_snapshots/usage_notes/historical_risks/
                            #   events/app_reports
internal/ledger/
  types.go                  # 领域模型与清单格式
  store.go                  # JSON 文件存储（互斥锁 + 临时文件原子 rename）
  import.go                 # 清单导入与应用映射（直接 + 传递 BFS）
  analyze.go                # 合规判定与应用报告重算（状态优先级 risk>unknown>pass）
  upgrade.go                # 依赖升级与受影响应用增量重算
  notes.go / service.go     # 用途说明、人工保护、批量写入、领域错误
  mock.go                   # 本地 mock：许可证异常、升级目标、兼容建议
  semver.go                 # 轻量语义化版本比较（用于风险修复版本判定）
  queries.go                # 清单/统计等只读视图装配与过滤
  http.go                   # 路由、JSON 编解码、静态资源兜底、请求日志
  *_test.go                 # 单元 + HTTP 测试（go test ./...）
```

## HTTP API

所有接口返回 JSON（`/` 与静态资源除外）。

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/health` | 健康检查 |
| `GET /api/overview` | 全局统计（应用/依赖/映射/状态分布/风险/人工说明） |
| `GET /api/apps` | 应用列表及其最近重算报告 |
| `GET /api/manifest?appId=&relation=&status=&q=` | 清单行（映射 + 许可证 + 说明 + 风险 + mock 异常/建议 + 可升级版本） |
| `GET /api/dependencies` | 依赖目录（名称、当前版本、许可证） |
| `GET /api/licenses/snapshots` | 许可证快照列表 |
| `GET /api/risks` | 历史风险记录 |
| `GET /api/notes` | 全部用途说明 |
| `PUT /api/notes` | 显式编辑单条用途说明（始终写为 `manual`） |
| `POST /api/notes/batch` | 批量写入说明；已有 `manual` 的键跳过并在 `protectedKeys` 返回 |
| `POST /api/import` | 导入清单 JSON（原始 manifest，或 `{"manifest": {...}}` 包装） |
| `POST /api/import/seed` | 重新导入内置示例清单 |
| `POST /api/upgrade` | 升级 `{depName, targetVersion}`，仅重算受影响应用 |
| `GET /api/upgrade-options?depName=` | 本地 mock 提供的升级目标版本 |
| `GET /api/upgrades` | 导入/升级事件（含重算范围与保护键） |
| `GET /api/mock/anomalies` | mock 许可证异常规则目录 |
| `GET /api/mock/suggestions?appId=&depName=&targetVersion=` | mock 兼容/处置建议 |

### 调用示例

```bash
curl -s localhost:8080/api/manifest?status=unknown | python3 -m json.tool

curl -s -X PUT localhost:8080/api/notes \
  -H 'Content-Type: application/json' \
  -d '{"appId":"app-billing","depName":"github.com/acme/authx","text":"人工确认说明","updatedBy":"我"}'

curl -s -X POST localhost:8080/api/upgrade \
  -H 'Content-Type: application/json' \
  -d '{"depName":"github.com/acme/jsoncodec","targetVersion":"v1.2.0"}'
```

## 清单 JSON 格式

```json
{
  "manifestVersion": "1",
  "source": "my-manifest",
  "apps": [{
    "id": "app-billing", "name": "计费服务", "owner": "张三",
    "language": "go", "distribution": "commercial",
    "direct": [{
      "name": "example.com/lib", "version": "v1.0.0",
      "license": { "spdx": "Apache-2.0", "name": "Apache License 2.0", "version": "2.0" },
      "usage": "用途说明（导入来源，可被后续批量更新）"
    }]
  }],
  "libraries": [{
    "name": "example.com/lib", "version": "v1.0.0",
    "license": { "spdx": "Apache-2.0", "name": "Apache License 2.0", "version": "2.0" },
    "requires": [{ "name": "example.com/trans", "version": "v0.2.0" }]
  }],
  "manualNotes": [{ "appId": "app-billing", "depName": "example.com/lib", "text": "人工说明…", "updatedBy": "张三" }],
  "risks": [{ "id": "risk-1", "depName": "example.com/trans", "severity": "high",
    "type": "cve", "title": "…", "status": "open", "fixedIn": "v0.3.0", "source": "local-mock",
    "discoveredAt": "2026-01-01T00:00:00Z" }]
}
```

- `license` 为 `null` 或 `spdx` 为空即视为**许可证缺失**，清单行与应用聚合状态均为 `unknown`。
- `distribution` 取值 `commercial` / `internal` / `opensource`，供 mock 判定 Copyleft 异常的上下文。
- 映射由服务根据 `apps[].direct` 与 `libraries[].requires` 自动展开；同一依赖在 A 应用可为 direct、
  在 B 应用可为 transitive，关系按「应用 × 依赖」行存储并保留完整路径与深度。

## 合规判定与增量重算

- 单行状态：许可证缺失 → `unknown`（最高优先的特殊规则，绝不判 pass）；
  命中 mock 许可证异常或存在仍适用于当前版本的 open 历史风险 → `risk`；否则 `pass`。
- 应用聚合：`risk > unknown > pass`（含未知行的应用不会显示「通过」）。
- 升级时通过映射反向索引求受影响应用集合，只重建这些应用的 `AppReport` 并刷新其 `ComputedAt`；
  未受影响应用的报告对象与时间戳保持不变，升级事件记录 `affected/recomputed/untouched` 三类 ID。
- 历史风险按语义化版本判断是否仍命中（`fixedIn` / `affectedUpTo`），升级跨过修复版本后该行自动恢复。

## 本地 Mock 边界

`internal/ledger/mock.go` 是确定性的本地数据提供者：内置 5 条许可证异常规则（GPL-3.0 商业冲突、
GPL-3.0 内部评估、AGPL-3.0 网络 Copyleft、SSPL-1.0、许可证文本不一致）与 4 个依赖的升级目标目录
（含新版本许可证与兼容建议）。服务运行不访问网络；替换为真实许可证服务/漏洞库时只需实现
`MockProvider` 的同名方法并在 `main.go` 注入。
