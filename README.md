# 营销活动任务看板（Campaign Board）

运营录入**活动目标、渠道、日期**后，系统自动生成「人群圈选 → 素材制作 → 审批 → 渠道发送 → 投放检查」任务 DAG，标注依赖关系与负责人；负责人可调整顺序、标记完成；跨团队依赖会传播延期；外部渠道失败时保留已完成步骤，并通过补偿点支持重试 / 改道备用渠道 / 执行补偿。

- 后端：**Go 1.24 标准库**（`net/http` + `encoding/json` + `os` 等，零第三方依赖），依赖编排与延期传播全部在服务端实现。
- 前端：**原生 HTML / CSS / JavaScript**（无框架、无构建），由 Go `embed` 打包进二进制。
- 持久化：`data/campaigns.json`（活动与任务）、`data/locks.json`（锁定台账）、`data/compensations.json`（补偿点），原子写入。
- Mock：渠道目录、目标策略、素材 / 审批 / 发送建议、外部渠道网关与故障注入均为本地 mock，不发真实网络请求。

## 快速运行

```sh
go run .                      # 默认监听 :18080，数据目录 ./data
# 打开 http://localhost:18080

PORT=28080 CAMPAIGN_DATA_DIR=./data go run .   # 端口 / 数据目录可覆盖
```

首次启动若 `data/` 为空，会自动写入一个演示活动「双12 会员拉新冲刺」：含跨团队延期传播记录、审批通过后自动锁定的素材/审批任务，以及一个短信渠道失败后的待处理补偿点，可直接体验补偿流程。删除 `data/` 后重启即恢复该演示。

## 验证

```sh
go vet ./...
gofmt -l .
go test -race ./...           # 生成 / 延期传播 / 锁定 / 补偿 / HTTP 端到端

go build -o /tmp/campaignboard .
PORT=28080 /tmp/campaignboard &
PORT=28080 bash scripts/smoke.sh   # 30 项 curl+jq 断言的端到端冒烟
```

## 目录结构

```
main.go                  # 组装服务、路由、优雅关闭
internal/domain/model.go # 领域模型（活动/任务/锁定/补偿点/延期事件）
internal/mock/            # 渠道与目标目录、三类建议、mock 渠道网关与故障注入
internal/store/files.go   # 三个 JSON 文件的原子读写
internal/engine/         # 任务生成、基线排期、延期传播、顺序校验、补偿 Saga、种子
internal/api/             # 标准库 HTTP 路由与 JSON 处理器
web/                      # index.html / styles.css / app.js + go:embed
scripts/smoke.sh          # 端到端冒烟脚本
data/                     # 运行期 JSON 留存（首次运行自动生成）
```

## 核心机制

- **任务生成**：每个渠道生成 `creative-<渠道>`（设计团队，依赖数据团队的 `audience` 人群包）、`approval-<渠道>`（合规团队，依赖素材）、`send-<渠道>`（渠道运营，依赖审批）、`check-<渠道>`（质检团队，依赖发送）；任务带 `seq` 全局顺序、负责人、团队、基线与计划日期。
- **顺序调整**：卡片 ↑/↓ 与相邻任务交换；被移动或相邻任务已锁定则拒绝；交换后校验所有依赖边 `seq(依赖) < seq(任务)`，违反则回滚并返回 409。
- **完成门禁**：任务的前置依赖未全部完成时拒绝标记完成（409 并列出阻塞任务）；审批任务完成即视为审批通过，自动锁定对应素材与审批任务并写 `locks.json`。
- **延期传播**：`shift(t) = ownDelay(t) + max(shift(dep))`，按拓扑序重算计划日期；每次登记生成 `DelayEvent`，列出所有新增偏移的下游任务，并标记路径是否跨越团队边界（UI「依赖与延期」页高亮跨团队边）。渠道延期作用于该渠道发送任务并向下传播到检查。
- **渠道失败与补偿**：发送调用 mock 网关；可在顶栏对指定渠道开启一次性故障注入。失败后发送任务置 `failed`、记录 `RouteHistory`，素材/审批等已完成步骤保持 `done`，并生成含三个动作的补偿点：
  - `retry` 重试原渠道（故障为一次性，消费后重试即成功并闭环）；
  - `reroute` 切换备用渠道（如短信 → 站内推送）重新发送，痕迹记录改道；
  - `compensate` 执行补偿交易（发放补偿券/致歉通知），补偿点闭环，原始失败任务与步骤保留。

## HTTP API（摘要）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 健康检查、数据目录、故障注入状态 |
| GET | `/api/mock/channels` `/api/mock/goals` | mock 渠道 / 目标目录 |
| GET | `/api/mock/suggestions?goal=&channel=` | 素材 / 审批 / 发送三类 mock 建议 |
| GET/POST | `/api/mock/fault` | 查询 / 设置一次性渠道故障注入 |
| GET/POST | `/api/campaigns` | 活动列表 / 录入目标渠道日期生成看板 |
| GET | `/api/campaigns/{id}` | 活动完整 DAG、事件与任务 |
| POST | `/api/campaigns/{id}/delay` | 任务延期并传播（body: `taskId,days,reason`） |
| POST | `/api/campaigns/{id}/channel-delay` | 渠道延期（body: `channelId,days,reason`） |
| POST | `/api/campaigns/{id}/tasks/{tid}/start|complete|execute|move|lock|unlock` | 任务操作 |
| GET | `/api/compensations` `/api/locks` | 补偿点 / 锁定台账 |
| POST | `/api/compensations/{id}/actions/{retry\|reroute\|compensate}` | 执行补偿动作 |

错误响应统一为 `{"error":{"code":"...","message":"..."}}`，状态码：400 输入非法、404 不存在、409 依赖未满足/已锁定/顺序冲突/补偿已闭环、500 内部错误。

## 推荐体验路径

1. 直接查看种子活动：看板四列（待开始/进行中/已完成/异常）中短信发送卡片位于「异常 / 待补偿」，含错误与补偿入口；「依赖与延期」页可见 +2 天跨团队传播；「锁定台账」有两条自动锁定记录。
2. 在左侧新建活动（任选目标与渠道、日期），观察生成的 9/13 个任务、依赖 chips 与 mock 建议。
3. 按依赖顺序「开始/标记完成」素材与审批（审批通过后卡片出现 🔒），或在卡片上用 ↑/↓ 调整顺序验证约束。
4. 顶栏选择渠道并「注入下一次失败」，对发送任务点「📨 执行发送」，随后在「补偿中心」依次尝试重试 / 改道 / 补偿；刷新页面后状态仍从 `data/*.json` 恢复。
