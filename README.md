# 20261203

## AppealGuard · 内容安全申诉工作台（Go 1.24 标准库）

内容安全拦截后的申诉全流程服务：申诉必须绑定**原输出、规则版本、命中片段**；用户只能对被拦截文本中的**受影响片段**提交修改；审核人并发裁决时**只有一份最终决定**（CAS）；规则回滚只移动版本指针、**不改写历史**；申诉通过**只撤销本次对应的规则**。分类目录与可改片段由本地确定性 mock 提供，申诉页为原生 HTML/JavaScript，原输出、操作人与决定历史全部落盘为 JSON。

仅依赖 Go 1.24 标准库（`net/http` 方法路由、`encoding/json`、`crypto/sha256`、`embed`、`sync`），零第三方依赖、无前端框架、无构建步骤。

### 需求对应

| 任务要求 | 实现位置与行为 |
| --- | --- |
| 申诉绑定原输出、规则版本、命中片段 | `internal/domain/model.go` 的 `OriginalOutput` / `Appeal.Bindings`；`CreateAppeal` 把原输出文本、`ruleVersion`、全部 `HitFragment`（rune 偏移、规则 ID、分类、原文、mock 建议）冻结进申诉；原输出写 `data/state.json` 且带 `outputHash` 完整性哈希，不可变 |
| 修改被拦截文本后只允许提交受影响部分 | 提交体只接受 `edits:[{fragmentId, original, revised}]`，不接受整文；服务端校验片段必须属于该原输出、回显原文必须与绑定一致、修改后必须与原片段不同、不可重复；`ReconstructText` 按偏移重建全文仅用于核对 |
| 申诉页保持原生 HTML/JavaScript | `web/index.html` + `web/app.js` + `web/styles.css`，无框架/CDN/构建，经 `//go:embed all:web` 打进二进制 |
| 原输出、操作人、决定历史写入 JSON 文件 | `data/rules.json`（规则版本快照）、`data/state.json`（原输出/申诉/决定历史/撤销/回滚）、`data/audit.jsonl`（每行一条操作审计，含操作人）；状态写采用临时文件 + 原子 rename |
| 多名审核人并发只能形成一份最终决定 | `Store.Update` 互斥串行化 + 双层 CAS：`expectedVersion` 乐观锁与 `status==pending` 状态机；首个裁决生效（`pending→approved/rejected`、`History` 仅追加一条 `Won=true` 终裁），并发败者得到 `409` 并写 `appeal.decide_conflict` 审计；`go test -race` 与 16/24 线程冒烟验证 |
| 规则回滚不能改写历史 | `POST /api/rules/rollback` 只改 `state.activeRuleVersion` 并追加 `RollbackRecord`；申诉的 `ruleVersion`、绑定、`History` 与原输出哈希均不被触碰（冒烟用完整 JSON 快照比对） |
| 申诉通过只撤销对应规则 | 通过时 `ruleIds` 必须是本申诉绑定的规则（缺省为全部命中规则）；`Revocations` 按规则 ID 记录，只过滤这些规则在生效扫描中的命中；其他规则继续生效；撤销在回滚/换版后仍独立保留 |
| 分类与可改片段由本地 mock 提供 | `internal/moderation`：7 个分类目录 + 确定性关键词扫描（最长短语优先、非重叠、rune 偏移、安全替换建议）；`GET /api/mock/catalog` 与 `POST /api/moderation/scan` 对外提供 |

### 运行

```sh
go run . -addr :8080 -data data
# 浏览器打开 http://localhost:8080/
# 环境变量亦可：APPEAL_ADDR、APPEAL_DATA_DIR
```

首次启动若 `data/state.json` 不存在会自动播种演示数据（4 条被拦截原输出、1 条待决定申诉、1 条已通过并撤销 `R-MISINFO-001` 的申诉）。`data/rules.json` 是规则版本目录（随仓库提供，缺失时用 `go:embed` 内置种子写出）；`data/state.json`、`data/audit.jsonl` 为运行时文件（已在 `.gitignore`）。

测试与端到端冒烟：

```sh
go test -count=1 ./...          # 单元 + HTTP 契约 + 并发/回滚/持久化测试（可加 -race）
bash scripts/smoke.sh           # 构建临时实例（随机端口+临时数据目录）并跑 63 项 Python 标准库断言
python3 scripts/smoke_check.py http://127.0.0.1:8080 data   # 对已运行实例检查
```

### 推荐演示路径

1. **提交申诉**：打开「① 提交申诉」，选择 `OUT-0001 市场调研服务说明`（合规分析语境误触 `R-FRAUD-002` 的“刷单/虚假交易/刷量”）；原文中命中片段彩色高亮，每个片段卡片可直接改写或点「采用 mock 建议」；把三个片段改成中性表述后提交，得到 `APL-0002`（待决定），页面显示服务端重建全文与复扫结果。
2. **并发裁决**：进入「② 审核决定」，右上填写审核人（如 `rev-wang`，会保存在浏览器 localStorage）；打开 `APL-0002`，勾选要撤销的规则（默认仅 `R-FRAUD-002`），填备注后「通过并撤销所选规则」。可同时用 `scripts/smoke_check.py` 的并发段或多个浏览器标签页以不同审核人提交：只有一人成功，其余收到 409 并看到“已被其他审核人决定”，历史中只有一条终裁。
3. **只撤销对应规则**：对 `OUT-0003`（赌博+广告两类命中）新建申诉并通过、范围只选 `R-GAMBLE-001`；在「③ 规则版本与回滚」可见 `R-GAMBLE-001` 变为“已被申诉撤销”（标注申诉与操作人），而 `R-ADS-001` 仍生效；对原文重新扫描，赌博规则不再命中、广告规则仍命中。
4. **回滚不改写历史**：在规则页选择 `rv-2026.09.01` 执行回滚；规则页切到 v1 快照（v1 不含 `R-FRAUD-002`），但回到审核台可见所有申诉仍绑定 `rv-2026.11.15`、决定历史与操作人原样保留，审计页出现 `rules.rollback` 记录。
5. **审计与落盘**：「④ 操作与决定历史」查看 `audit.jsonl` 全部操作（提交、裁决、撤销、回滚、并发冲突）；直接检查 `data/state.json` 与 `data/audit.jsonl` 可核对同样内容。`POST /api/control/reset` 可随时恢复种子。

### HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查、服务标识、Go 版本 |
| GET | `/api/mock/catalog` | 本地 mock 的分类目录与检测器标识 |
| POST | `/api/moderation/scan` | `{text, ruleVersion?}`  dry-run 扫描，返回命中片段（不入库） |
| GET | `/api/rules` | 规则版本目录、当前激活版本、生效规则（剔除已撤销）、撤销记录、回滚历史 |
| POST | `/api/rules/rollback` | `{actor, toVersion?, reason}` 切换激活版本指针（缺省回上一版） |
| GET | `/api/outputs` | 原输出列表（新→旧） |
| POST | `/api/outputs` | `{contentId, author, title, text, ruleVersion?}` 经 mock 扫描并冻结原输出（201） |
| GET | `/api/outputs/{id}` | 原输出详情（原文、规则版本、命中片段、哈希） |
| GET | `/api/appeals` | 申诉列表 |
| POST | `/api/appeals` | 提交部分修改申诉 `{originalOutputId, appellant, reason, edits:[{fragmentId, original, revised}]}`（201） |
| GET | `/api/appeals/{id}` | 申诉详情（绑定、修订、重建全文、复扫、决定历史） |
| POST | `/api/appeals/{id}/decide` | 裁决 `{reviewer, verdict: approved\|rejected, note, ruleIds?, expectedVersion?}`；并发冲突返回 409 |
| GET | `/api/audit?limit=200` | `audit.jsonl` 操作日志（新→旧） |
| POST | `/api/control/reset` | 清空运行时状态并重新播种演示数据 |
| GET | `/`、`/app.js`、`/styles.css` | 原生申诉工作台静态资源（embed） |

错误响应统一为 `{"error":"...","code":"bad_request|not_found|conflict|version_conflict|invalid_json|internal"}`，状态码 400/404/409/500。操作人可通过请求体 `reviewer`/`actor`/`appellant` 或 `X-Actor` 头传递。

### 目录结构

```
main.go                      入口：flag、go:embed 规则种子与 web 资源、HTTP 服务
internal/domain/model.go     领域类型：规则版本/命中片段/原输出/申诉/决定历史/撤销/回滚/审计/状态
internal/moderation/scan.go  本地 mock：分类目录、确定性扫描、偏移与建议、输出哈希
internal/store/store.go      JSON 存储：rules.json 读取、state.json 原子持久化、互斥锁、audit.jsonl
internal/service/service.go  服务装配、规则视图、扫描、原输出、重建全文、列表与审计
internal/service/appeal.go   部分提交校验、CAS 裁决、撤销范围解析
internal/service/rules.go   规则版本回滚（只动指针+追加记录）、重置
internal/service/seed.go     确定性演示数据（经同一套服务流程播种）
internal/web/server.go       路由、JSON 编解码、错误映射、访问日志、静态资源
internal/web/helpers.go      时间/参数小工具
web/index.html               申诉工作台四个标签页结构
web/app.js                   原生 JS：列表、高亮、片段编辑、提交、并发裁决、规则/回滚、审计
web/styles.css               样式
data/rules.json              两个不可变规则版本快照（rv-2026.09.01 / rv-2026.11.15）
scripts/smoke.sh             构建+临时实例+冒烟入口
scripts/smoke_check.py       63 项端到端断言（含 16 线程并发与 JSON 落盘校验）
*_test.go                    moderation / service（含 -race 并发）/ web HTTP 契约测试
```

### 并发与一致性说明

- 单进程内 `Store` 一把互斥锁串行化所有状态变更；`Decide` 在锁内完成“版本检查 → 状态检查 → 范围校验 → 追加历史 → 置终裁 → 持久化”，因此多个 HTTP 请求（或测试 goroutine）的裁决线性化，恰好一个成功。
- 每次状态写都是 `state.json.tmp` + `rename` 原子替换；审计以 JSONL 追加。重启后从 `state.json`/`audit.jsonl` 恢复（有测试覆盖）。
- 规则版本是不可变快照；回滚与申诉撤销是两个正交维度：回滚改 `activeRuleVersion`，申诉通过写 `Revocations`（按规则 ID 过滤），二者都不回写申诉与历史。
