# 采购申请审批服务（预算版本 × 物品目录价格）

一个零第三方依赖的 Go 1.24 标准库服务：采购申请提交时同时**占用预算版本额度**并**锁定物品目录价格快照**；
服务端完成预算校验、并发预留与审批路径校验；审批页是原生 HTML/JavaScript（无框架、无构建）；
审批意见、目录快照、预留额度、路径轮次与审计事件全部写入 JSON 文件。

## 需求落点

| 需求 | 实现位置 |
| --- | --- |
| 同时占用预算版本与目录价格 | `internal/service/submit.go`：提交时按目录当前价生成 `CatalogSnapshot`，并在同一写锁事务内创建 `Reservation`（绑定 `budget_version_id`） |
| Go 1.24 标准库校验预算、并发预留、审批路径 | `internal/store/store.go`（互斥锁 + 原子落盘）、`internal/service/submit.go`、`internal/mock/mock.go`；仅用 `net/http`/`encoding/json`/`embed` 等标准库，`go.mod` 声明 `go 1.24` |
| 审批页保持原生 HTML/JS | `internal/web/static/index.html` + `app.js` + `styles.css`，`//go:embed` 内嵌，无 npm/框架 |
| 意见、目录快照、预留额度写入 JSON | `data/opinions.json`、`data/requisitions.json`（含快照与路径轮次）、`data/reservations.json`，另有 `budgets/catalog/approvers/events/meta.json` |
| 预算或审批人变化 → 未完成路径失效重算 | `internal/service/admin.go`：调整总额/发布新版本/变更审批人后，旧 `PathRevision` 置 `invalidated`，按最新 mock 规则与名册生成新一轮 |
| 已办意见不能改写 | 意见只追加（`Opinion` 无更新/删除接口），按 `(申请, 轮次, 环节)` 唯一；旧轮次意见随历史只读展示 |
| 撤回必须释放额度 | `service.Withdraw` 将该单全部 `held` 预留置 `released`；重复撤回返回 409 |
| 重复审批不能生效 | 状态机 + 当前环节 + 审批人 + 意见唯一性四重守卫；终态/重复提交返回 `409 duplicate_approval` |
| 价格风险与路径候选由本地 mock 提供 | `internal/mock/mock.go`：确定性的市场参考价偏离风险规则与金额/品类阈值路径候选，服务端提交时按同一规则复核候选 |

## 快速开始

```bash
# 环境：Go 1.24+（仓库内实测 Go 1.27 可直接构建）
go run ./cmd/seeddata -dir data     # data/ 已随仓库提供种子，仅在需要重置时执行
go run ./cmd/server                 # 默认监听 :18080，数据目录 ./data
# 或：make run
```

打开 <http://localhost:18080> ：

- **新建申请**：选申请人、预算版本，添加目录物品行，实时查看 mock 价格风险与路径候选，选择候选后提交。
- **审批工作台**：选择申请单，在右上角「当前操作人」切换为环节审批人（如 `u_zhang` 张敏、`u_li` 李伟、`u_zhao` 赵磊、`u_wang` 王芳、`u_sun` 孙杰），填写意见后同意/驳回；切换为申请人 `u_wu/u_chen/u_liu` 可撤回。
- **预算与审批人**：调整预算总额、发布预算新版本、变更角色审批人，并查看审计事件流；变更后回到工作台可看到路径第 2 轮重算与历史意见。

端口与数据目录可用参数或环境变量覆盖：

```bash
ADDR=:8080 DATA_DIR=/tmp/pra-data go run ./cmd/server   # 也可用 -addr / -data
```

## 测试与端到端演示

```bash
go test -race -count=1 ./...     # 13 个用例：并发不超卖、重复审批、撤回释放、重算保意见等
bash scripts/demo.sh 18080       # 30+ 条 curl/jq 断言的全流程演示（使用临时数据目录）
make vet && make fmt             # 静态检查与格式化
```

`scripts/demo.sh` 会现场构建服务、压测并发预留（25 笔各 2.5 万元、预算 50 万元，断言恰好 20 成功 5 拒绝），
并串联越权审批、预算调整重算、重复审批、审批人变更、撤回释放等场景。

## 目录结构

```
cmd/
  server/main.go        # 入口：flag/env 配置、优雅关闭
  seeddata/main.go      # 生成 data/ 种子 JSON
internal/
  domain/types.go       # 预算版本、目录、快照、风险、路径轮次、意见、预留、事件
  mock/mock.go          # 本地确定性 mock：价格风险 + 路径候选规则
  store/store.go        # JSON 存储：RWMutex、Update/View、原子 rename 落盘、ID 生成
  store/seed.go         # 种子数据（3 预算家族 / 8 目录物品 / 9 人员 / 4 角色）
  service/              # 用例层：Submit / Approve / Withdraw / 预算与审批人变更 / 重算
  web/                  # net/http 路由、JSON API、日志中间件、embed 静态页
  web/static/           # index.html / app.js / styles.css（原生三件套）
scripts/demo.sh        # 端到端断言脚本
data/                   # 运行期 JSON 数据（已含种子；服务写入同一组文件）
```

## HTTP API

所有请求/响应均为 JSON；业务错误返回 `{"error":"<code>","message":"..."}` 与对应状态码
（400 参数、403 越权、404 不存在、409 状态冲突/预算不足/路径无效/重复审批）。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/bootstrap` | 预算版本（含占用/可用）、目录、角色与审批人映射 |
| `POST` | `/api/mock/price-risk` | 入参 `{items:[{sku,quantity}]}`，返回逐行风险标记 |
| `POST` | `/api/mock/path-candidates` | 返回 mock 路径候选（环节角色、适用条件、推荐标记） |
| `POST` | `/api/requisitions` | 提交：`{title,applicant_id,budget_version_id,candidate_id,items[]}`，201 返回申请单 |
| `GET` | `/api/requisitions` | 申请列表（按创建时间倒序） |
| `GET` | `/api/requisitions/{id}` | 详情：申请单 + `opinions[]` + `reservations[]` |
| `POST` | `/api/requisitions/{id}/approve` | `{approver_id,decision:approve\|reject,comment}`；驳回必填意见 |
| `POST` | `/api/requisitions/{id}/withdraw` | `{applicant_id}`，仅申请人、仅未终态可撤回 |
| `POST` | `/api/admin/budget-versions` | 发布预算新版本 `{budget_id,total_cents,note}`，旧版本停用并重算 |
| `PATCH` | `/api/admin/budget-versions/{id}` | 调整版本总额 `{total_cents,note}` 并触发重算 |
| `PUT` | `/api/admin/roles/{role}/approver` | 变更角色审批人 `{approver_id}` 并触发重算 |
| `GET` | `/api/events?limit=80` | 审计事件流 |
| `GET` | `/`、`/app.js`、`/styles.css` | 原生审批页面与静态资源 |

金额一律使用整数**分**（`*_cents`），前端与演示脚本按元展示。

## JSON 文件

- `data/budgets.json`：预算版本（`id` 如 `BG-IT-2026-v1`、所属预算家族、版本号、`total_cents`、`active`）。
- `data/catalog.json`：物品目录当前价 `price_cents` 与 mock 市场参考价 `market_ref_cents`。
- `data/approvers.json`：角色定义、人员（申请人/审批人）、`role -> approver_id` 映射。
- `data/requisitions.json`：申请单，内含 `catalog_snapshot`（提交时价格快照）、`risk_flags`、`paths[]`（多轮路径修订与环节状态）。
- `data/opinions.json`：只追加的审批意见（含 `revision`/`seq`，定位到具体轮次环节）。
- `data/reservations.json`：预留额度记录，状态机 `held -> committed`（审批通过）或 `held -> released`（驳回/撤回/重算换额）。
- `data/events.json`：提交、环节通过、通过、驳回、撤回、预算/审批人变更、路径失效重算等审计事件。
- `data/meta.json`：各 ID 前缀的递增计数器。

每次写用例在 `Store.Update` 的写锁内完成内存改動后，以「临时文件 + fsync + rename」原子重写全部 JSON，
进程内并发请求被串行化，因此预算校验与预留是原子的 check-and-reserve。

## 关键业务语义

- **占用口径**：预算已占用 = 同一预算版本下 `held`（审批中）+ `committed`（已通过）预留之和；`released` 不计。
  可用额度 = 版本总额 − 已占用。提交与重算预留都在锁内按此口径校验。
- **申请状态机**：`pending`（审批中）→ `approved`（末环节同意，预留转 `committed`）；
  任一环节 `reject` → `rejected` 并释放预留；申请人撤回 → `withdrawn` 并释放预留；
  预算变更后若新额度不足 → `blocked` 并在事件流/页面给出原因。
- **路径轮次**：每次预算或审批人变化影响未完成单时，当前 `PathRevision` 标记 `invalidated`（记录时间与原因），
  并生成 `revision+1` 的新轮次：按申请快照金额/品类重新调用 mock 规划、按当前名册解析审批人、
  预算变更时释放旧预留并按当前预算版本重新预留。新轮次从第一环节重新审批；旧轮次的意见原样保留。
- **审批防重**：仅当前活跃轮次的第一个 `pending` 环节可处理，且操作人必须等于该环节解析出的审批人；
  同一 `(requisition, revision, seq)` 只允许一条意见。并发双击/重复请求在写锁串行后第二次必然命中状态冲突。
- **Mock 规则（确定性，无网络）**：
  - 价格风险：快照单价相对 `market_ref_cents` 偏离 ≥ +15% 为高风险，±5%~15% 为中风险，其余低风险。
  - 路径阈值：金额 ≥ 50,000 元必须含 `cfo`；含 IT 类且金额 ≥ 20,000 元必须含 `it_director`；
    存在中/高风险或触发上述阈值时 `path-fast`（部门经理+财务）标记为不可选；
    另有始终可选的 `path-standard`（规则最小链路，推荐）与 `path-strict`（全链路加严）。
  - 服务端提交时重新执行同一规划并按候选 ID 复核，客户端无法通过伪造步骤或候选绕过规则。

## 已验证场景

- `go test -race ./...`：13 个测试覆盖快照/预留落盘、10 并发抢 10 万额度（3 成 7 拒、无超卖、重开存储一致）、
  越权/重复审批、驳回释放、撤回释放与重复撤回、预算调整重算且旧意见不改写、发布新版本切换预算并迁移预留、
  审批人变更重算并由新审批人走完、伪造/不可选路径拒绝、超预算不落单，以及 HTTP 端到端与静态资源。
- `scripts/demo.sh`：真实 HTTP 全流程断言通过（含 25 并发预留压测）。

## 说明与边界

- 本项目为本地演示/评测用途：无鉴权体系，页面右上角的「当前操作人」用于模拟不同申请人/审批人；
  数据保存在本地 JSON，单进程写锁保证并发正确；未引入数据库或第三方依赖。
- 默认端口 `:18080` 是为避开本机已占用的 `:8080`；需要标准端口时用 `ADDR=:8080 make run-8080` 或 `-addr :8080`。
