# 20261203

Repository initialized for 20261203.

## 配置依赖影响分析服务

一个仅依赖 Go 1.24 标准库的配置依赖治理服务：配置项之间的依赖图由 Go
服务接管，变更沿依赖图分析启动、权限与兼容性三类风险；默认值变化的影响
示例由进程内本地 mock 生成，不访问任何外部系统。

### 需求映射

- 依赖变化标注风险：`internal/impact` 对每个受影响项输出
  `startup` / `permission` / `compatibility` 三级风险（none/low/medium/high）及原因。
- Go 1.24 标准库接管依赖图：`internal/graph` 提供拓扑排序、环检测、
  下游传播与依赖路径；HTTP 仅用 `net/http`（Go 1.22+ 的方法路由，1.24 可用）。
- 默认值影响用本地 mock：`internal/mock` 基于配置项元数据确定性地生成
  默认值变化的模拟场景，无网络调用。
- 变化时重算影响：依赖或默认值变化在同一加锁事务内重算报告
  （`Service.Update` / `Service.Recompute`），报告持久化为 JSON。
- 人工接受项保留且可撤回：接受记录在重算后保留，撤回是软删除并带时间戳，
  可定位到旧版本（`internal/service/acceptance.go`）。
- 回滚逐项校验：回滚前对 `currentValue` / `defaultValue` / `dependsOn`
  逐字段比对当前版本；应用时再次校验 from-version 与回滚值，状态漂移即拒绝
  （`internal/service/rollback.go`）。
- 差异页原生 HTML/JavaScript：`web/static` 内为无框架、无构建的原生页面。
- 回滚值与人工接受项同步到 JSON：全部状态写入 `data/` 下的 JSON 文件，
  采用临时文件 + 原子 rename。

### 目录结构

- `cmd/configservice`：服务入口与命令行参数。
- `internal/domain`：配置项、版本、接受项、回滚记录等领域类型。
- `internal/graph`：依赖图构建、拓扑排序、环检测、影响传播与路径。
- `internal/impact`：沿依赖图评估启动、权限、兼容性风险。
- `internal/mock`：本地 mock 默认值影响模拟。
- `internal/service`：更新、重算、接受/撤回、回滚、种子数据编排。
- `internal/store`：带互斥锁和原子写的 JSON 存储。
- `internal/httpapi`：标准库 HTTP 路由与处理函数。
- `web/static`：原生 HTML / CSS / JavaScript 差异页。
- `data`：运行期生成的 JSON 状态文件（items、versions、acceptances、
  rollbacks、impact-latest、impact-reports）。

### 运行

```bash
go run ./cmd/configservice -addr :8080 -data data -static web/static
```

首次启动自动写入演示依赖链，浏览器打开 `http://localhost:8080/`
会重定向到原生差异页 `/static/index.html`。

### 主要 API

- `GET  /api/items`、`GET /api/items/{key}`、`GET /api/items/{key}/versions`
- `PUT  /api/items/{key}`：修改当前值/默认值/依赖并自动重算影响
- `POST /api/impact/recompute`：对指定根配置项重算影响
- `GET  /api/impact/latest`：最近一次影响报告
- `GET/POST /api/acceptances`、`POST /api/acceptances/{id}/revert`
- `POST /api/rollbacks/prepare`：逐项校验并生成回滚计划
- `POST /api/rollbacks/apply`：再次校验后应用回滚
- `GET  /api/rollbacks`：已同步的回滚记录

### 测试

```bash
go test ./...
```

覆盖依赖图拓扑/环检测、变更沿图重算、人工接受项重算保留与撤回、
回滚逐项校验与状态漂移拒绝，以及 HTTP 端到端冒烟流程。
