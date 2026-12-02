# 例外申请与复审工作台（exceptionflow）

制度例外（Exception）全栈演示：例外草稿继承**制度版本**与**审批有效期**；政策版本或审批权限变化时草稿自动失效、按新引用**重算替代方案**并**保留原引用**；审批通过后条件变化触发**复审**，而不是继续有效。

- 后端：Go 1.24（`go.mod` 声明 `go 1.24`），仅用标准库（`net/http` 方法路由、`encoding/json`、`embed`、`sync`），零第三方依赖。
- 申请页：`static/` 下原生 HTML + CSS + JavaScript，无框架、无 CDN。
- 配置即 JSON：政策引用与复审条件写入 `data/policies.json`、`data/review_conditions.json`；替代方案与影响说明由本地 mock `data/mock_alternatives.json` 模拟。
- 运行时状态持久化到 `data/state.json`（首次启动自动生成，已在 `.gitignore` 忽略）。

## 运行

```bash
go run .                 # http://localhost:8080
# 或
go build -o exceptionflow . && ./exceptionflow
# 可选：-addr :8080  -data data；环境变量 EXCEPTION_ADDR / EXCEPTION_DATA_DIR
```

打开 http://localhost:8080 即为申请页（五个标签页：制度引用与情景模拟 / 例外草稿 / 申请审批 / 批准与复审 / 审计日志）。

## 测试与冒烟

```bash
go test -count=1 ./...     # 10 个用例：继承、失效重算、原引用保留、409、审批、复审、重置、静态页、JSON 配置
bash scripts/smoke.sh      # 构建并启动临时实例，运行 scripts/smoke_check.py 的 40+ 项端到端断言
python3 scripts/smoke_check.py http://127.0.0.1:8080   # 对已运行实例检查
```

## JSON 数据文件

- `data/policies.json`：制度版本引用（`id/code/title/version`、生效期 `effectiveFrom~effectiveTo`、审批有效期 `exceptionValidityDays`、条款引用）、审批权限主体与层级 `approvalAuthorities`、当前指针 `current`。内置现行 `v1.0.0`（2026 全年，例外有效期 90 天，数据安全负责人两级审批）与待生效 `v2.0.0`（2027 全年，180 天，合规委员会三级审批），以及两个审批权限。
- `data/review_conditions.json`：复审条件 `policy_version_changed`、`approval_authority_changed`、`risk_threshold`（阈值 3）、`scope_expanded`、`scheduled_review`（30 天），含 `appliesTo`（草稿 / 已批准例外）。
- `data/mock_alternatives.json`：按「制度版本 × 业务主题」组织的替代方案，每项含可行性、推荐标记与影响说明（合规 / 风险等级 / 成本 / 周期）。换版后同一主题返回完全不同的方案集（`ALT-V1-*` → `ALT-V2-*`）。

## 核心业务规则

1. **草稿继承**：`POST /api/drafts` 由后端按 `current` 指针解析当前制度版本、生效期、审批权限与审批有效期，生成不可变 `RefSnapshot`，同时写入 `originalRef`（原引用）与 `ref`（当前引用）；替代方案由本地 mock 生成。
2. **变化事件**：`POST /api/control/events` 支持 `policy_version_changed`（默认发布 `scheduled` 下一版，也可用 `version` 指定）、`approval_authority_changed`（默认切换到另一权限，可用 `authorityId` 指定）、`risk_threshold` / `scope_expanded` / `scheduled_review`。
3. **失效 + 重算 + 保留原引用**：政策版本或审批权限不匹配的未提交草稿置 `stale`，记录原因、挂载 `suggestedRef`、按新引用重算替代方案；`originalRef` 永不被自动覆盖。失效草稿提交返回 `409`；`POST /api/drafts/{id}/rebase` 重定基后才可提交，且原引用继续保留。
4. **申请必引用版本与生效期**：提交时校验 `policyVersion`、`effectiveFrom/effectiveTo`（YYYY-MM-DD）与正数有效期，冻结为 `Application.policyReference`。
5. **审批与审批有效期**：`POST /api/applications/{id}/decide` 通过后生成 `Exception`，`validFrom=今天`、`validUntil=今天+继承天数`，状态 `active`；驳回则申请终止。
6. **条件变化触发复审**：命中 `review_conditions.json` 中启用条件的已批准例外（同一例外 + 同一触发存在未决复审时去重）生成 `ReviewCase`，例外置 `re_review`（复审通过前中止有效）。`POST /api/reviews/{id}/resolve`：通过则按当前制度/权限刷新引用并重设有效期、恢复 `active`；驳回则例外 `revoked`。
7. **待审批申请**在政策/权限变化时标记 `referenceStale` 并追加原因，引用快照不改写（已批准申请的后续变化由例外复审链路跟踪）。
8. `POST /api/control/reset` 恢复 JSON 初始注册表并清空运行时数据；`POST /api/control/expire-check` 将超过有效期的例外标记 `expired`。

## HTTP API

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/health` | 健康检查与 Go 版本 |
| `GET /api/bootstrap` | 前端启动所需的全部 JSON 配置与当前注册表 |
| `GET /api/policies` | 制度版本视图（含运行时生效状态与配套权限） |
| `GET /api/review-conditions` / `GET /api/topics` | 复审条件 / 业务主题 |
| `GET /api/mock/alternatives?policyId=&version=&topic=` | 本地 mock 替代方案与影响说明 |
| `GET/POST /api/drafts` | 草稿列表 / 创建（继承引用） |
| `GET /api/drafts/{id}` | 草稿详情（原引用、当前引用、建议引用、方案、历史） |
| `POST /api/drafts/{id}/rebase` | 重新引用最新版本（保留 `originalRef`） |
| `POST /api/drafts/{id}/submit` | 提交为例外申请（校验版本 + 生效期） |
| `GET /api/applications` / `POST /api/applications/{id}/decide` | 申请列表 / 审批通过或驳回 |
| `GET /api/exceptions` / `GET /api/reviews` | 生效例外 / 复审任务 |
| `POST /api/reviews/{id}/resolve` | 复审通过（重设有效期）或驳回（撤销） |
| `GET /api/events` | 审计流水（最新在前） |
| `POST /api/control/events` | 模拟政策/权限/风险/范围/定期变化事件 |
| `POST /api/control/reset` / `POST /api/control/expire-check` | 重置演示数据 / 有效期届满检查 |
| `GET /` | 原生 HTML/JS 申请页（`static/`） |

## 目录结构

```
main.go              入口、标志位、优雅关闭
model.go             领域类型（JSON 配置与运行时实体）
config.go            data/*.json 加载（磁盘优先，go:embed 兜底）
store.go             互斥存储、state.json 原子持久化、编号/时间工具
catalog.go           制度版本/审批权限解析、引用快照构造与校验
mock.go              本地 mock 替代方案查询
drafts.go            草稿创建、失效重算、重定基、提交
approval.go          申请审批、复审裁决
control.go           变化事件扇出：草稿失效、申请标记、复审开立
handlers.go / handlers_actions.go  HTTP 路由与处理器、访问日志、静态服务
lifecycle_test.go    单元/HTTP 契约测试
data/*.json          政策引用、复审条件、mock 方案（任务要求的 JSON 文件）
static/              index.html + styles.css + app.js + 两个视图脚本（原生）
scripts/smoke.sh     端到端冒烟入口
scripts/smoke_check.py  端到端断言（标准库 urllib）
```

## 推荐手动演示

1. 在「例外草稿」新建草稿，查看继承的 `v1.0.0`、生效期 `2026-01-01 ~ 2026-12-31`、90 天审批有效期与 v1 替代方案。
2. 到「制度引用与情景模拟」点击「模拟制度换版」：草稿变“已失效”，原引用仍是 v1，方案重算为 v2（推荐项变为隐私计算/沙箱）。
3. 草稿详情点「重新引用最新版本」→「提交为例外申请」→「申请审批」填写审批人并通过。
4. 在「批准与复审」对例外点「风险指标越限 / 范围扩大 / 定期复审」，或回到模拟页切换审批权限：例外进入“复审中·中止有效”。
5. 在「复审任务」裁决：通过则按当前制度重设有效期恢复有效；驳回则例外撤销。全过程见「审计日志」。
