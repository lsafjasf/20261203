# Mock Contract

基于 Go 1.24 标准库（无第三方依赖）的契约驱动 Mock 服务。模拟响应与
**接口 Schema、状态码、关联资源**绑定；契约变更时旧夹具按指纹失效，
正常/异常样例与版本快照全部以 JSON 文件落盘，并提供原生 HTML/JavaScript
预览页。

## 快速开始

```bash
# 1. 依据契约生成/对账夹具，写入 mockdata/
go run ./cmd/mockcontract sync -contract examples/contract.json -data mockdata

# 2. 启动本地 mock 服务
go run ./cmd/mockcontract serve -contract examples/contract.json -data mockdata -addr :8080

# 预览页（原生 HTML/JS，无框架、无 CDN）
open http://localhost:8080/preview

# 标记某夹具为人工修改（修改后失效时会被保留而不是覆盖）
go run ./cmd/mockcontract mark-manual -data mockdata 'GET /api/users/{id} -> 200'
```

调用 mock 接口，通过 `status` 查询参数切换绑定的状态码：

```bash
curl http://localhost:8080/api/users/123            # 默认 200 成功样例
curl 'http://localhost:8080/api/users/123?status=404' # 404 异常样例
curl http://localhost:8080/mock/errors              # 本地错误码说明
curl http://localhost:8080/mock/fixtures            # 夹具索引
curl 'http://localhost:8080/mock/fixture?id=GET%20/api/users/%7Bid%7D%20-%3E%20200'
curl 'http://localhost:8080/mock/snapshots?id=GET%20/api/users/%7Bid%7D%20-%3E%20200'
```

## 目录结构

```
examples/contract.json        # 契约来源：资源、响应、Schema、关联资源、错误码
internal/contract/            # 契约加载、校验、来源哈希（provenance）
internal/fingerprint/         # 方法+路径+状态码+Schema 结构+关联资源的稳定指纹
internal/generator/           # 确定性样例生成（指纹派生随机种子）
internal/store/               # 夹具/快照/冲突的 JSON 持久化与对账
internal/mock/                # net/http 标准库 mock 服务
web/                          # 原生 HTML/CSS/JavaScript 预览页
cmd/mockcontract/             # sync / serve / mark-manual 命令
mockdata/                     # 运行期产物（gitignore）
  fixtures/<hash>.json        # 每个绑定响应一个夹具
  snapshots/<hash>/v001.json  # 每次变更追加的版本快照
  conflicts/<hash>/           # 失效的人工修改备份
  state/index.json            # 对账索引、指纹、冲突记录
  contracts/contract.json     # 契约来源留存副本
```

## 需求与实现对照

- **响应绑定 Schema、状态码、关联资源**：契约中每个 `APIResponse` 携带
  `status`、`schema`、`related`；指纹 `internal/fingerprint` 对三者整体哈希。
- **状态码变化使旧夹具失效**：状态码进入指纹，且对账时移除的状态码走
  orphan 分支标记 `invalidated:status-or-endpoint-removed`。
- **Go 1.24 标准库服务**：仅使用 `net/http`（含 Go 1.22+ 的方法/通配路由）、
  `encoding/json`、`crypto/*`、`math/rand`，`go.mod` 无任何 require。
- **预览页保持原生 HTML/JavaScript**：`web/` 下只有手写 HTML/CSS/JS，
  通过本地 `/mock/*` 接口取数，无构建步骤、无外部资源。
- **正常/异常样例与版本快照写入 JSON**：夹具在 `mockdata/fixtures/`，
  每次创建或失效再生成都会在 `mockdata/snapshots/` 追加一个不可变版本。
- **同一输入重复生成保持稳定**：生成器以指纹 FNV 哈希为种子、按字段路径
  派生独立随机流，相同契约永远产出相同样例；无变化的同步只复用、不写快照。
- **字段删除或类型变化后不复用旧夹具**：字段名、类型、嵌套结构、数组项、
  枚举都进入 Schema 形状哈希；指纹不一致即失效并重新生成。
- **人工修改与契约来源保留**：`mark-manual` 持久化 `manual` 标记；人工夹具
  失效时原件备份到 `mockdata/conflicts/` 并写保留快照，新生成件不继承标记。
  每个夹具记录 `provenance`（契约路径、SHA-256、版本），契约副本留存于
  `mockdata/contracts/`。
- **样例与错误码说明由本地 mock 提供**：业务路由返回夹具样例，
  `/mock/errors` 返回错误码说明，全部读取本地 JSON，无任何外部网络调用。

## 测试

```bash
go test ./...
```

覆盖：指纹稳定性及各类变更触发、生成确定性与类型约束、契约校验、
同步复用/字段失效/状态码失效/人工保留、HTTP 状态码与预览页服务。
