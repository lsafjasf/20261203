# 行程方案台（tripapp）

仅依赖 Go 1.24 标准库与原生 HTML/JavaScript 的行程方案服务，覆盖交通、住宿、
日程三类方案的预算/可用性/取消规则校验、mock 价格与时段变化、过期标记、
改期依赖冲突重算，以及订单与过期项的 JSON 文件维护。

## 能力对照

- **三类方案校验**：预算超支（按 mock 最新价重算）、时段可用性（售罄/下线）、
  取消规则（免费窗口与手续费提示），错误与警告分级。
- **本地 mock**：`internal/mocksvc` 提供报价查询、可用性查询、价格调整、
  时段平移、可控时钟；无任何外部服务调用。
- **过期标记**：价格变化、时段变化、售罄、报价有效期到期、报价下线都会标记
  过期；交通/住宿/日程有效期不一致时逐项独立判断并标出过期原因。
- **改期重算**：改期沿依赖图（传递依赖 + 拓扑排序）重排全部受影响项，重新
  计算依赖顺序与同类时段重叠冲突；已确认订单不被改动，原样保留。
- **JSON 维护**：`data/plans.json`、`data/orders.json`、`data/expired.json`
  分别维护方案、订单（含已取消/已过期但保留的订单）与过期项留痕，写入采用
  临时文件 + rename 的原子方式。
- **原生页面**：`web/` 下的 HTML/CSS/JS 通过 `go:embed` 托管，无框架、无 CDN。

## 运行

```bash
go run ./cmd/tripapp -addr :8080 -data data
```

打开 http://localhost:8080 即可看到行程方案页。首次启动自动生成
「杭州西湖周末行」示例方案（高铁 → 酒店 → 游船 → 演出的依赖链）。

## 页面操作与演示路径

1. 点击「执行预算 / 可用性 / 取消规则校验」查看分级校验结果与冲突。
2. 在右侧 Mock 控制台对任意报价「涨价/降价」「标记售罄/恢复可订」「时段 +2h」，
   再点「刷新过期状态」，对应方案项立即标记过期并写入 `expired.json`。
3. 先「确认订单」再制造价格变化：方案项过期但订单保留，订单卡片显示
   「过期但订单保留」。
4. 点「推进 6 小时」推进 mock 时钟，报价到期后自动出现有效期过期项。
5. 对草稿项「改期」选择新时段：系统沿依赖链重排下游项并返回冲突列表；
   已确认项的改期请求会被拒绝，需先「取消订单」（按取消规则计费，记录保留）。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 方案、订单、过期项与 mock 当前时间 |
| GET | `/api/offers` | mock 全部报价与时段可用性 |
| POST | `/api/plans/{id}/refresh` | 刷新过期标记 |
| POST | `/api/plans/{id}/validate` | 预算/可用性/取消规则校验 + 冲突 |
| POST | `/api/plans/{id}/items/{itemId}/confirm` | 确认生成订单 |
| POST | `/api/plans/{id}/items/{itemId}/reschedule` | 改期并沿依赖重算冲突 |
| POST | `/api/orders/{orderId}/cancel` | 按取消规则取消并保留订单 |
| POST | `/api/mock/price` | 报价价格变化 `{offerId, delta}` |
| POST | `/api/mock/availability` | 可用性变化 `{offerId, slotId, available}` |
| POST | `/api/mock/shift-slot` | 时段平移 `{offerId, slotId, hours}` |
| POST | `/api/mock/advance` | 推进 mock 时钟 `{hours}` |

## 代码结构

```
cmd/tripapp/          程序入口（flag、装配、启动 HTTP）
internal/domain/      领域模型：方案项、订单、过期项、冲突、校验报告
internal/mocksvc/     本地 mock：报价、可用性、价格/时段变化、可控时钟
internal/store/       JSON 文件持久化（原子写入）
internal/planner/     核心引擎：校验、过期检测、订单、改期拓扑重算
internal/seed/        首次启动的示例方案
internal/server/      net/http 路由与 JSON API（Go 1.22+ 方法路由）
web/                  go:embed 的原生 HTML/CSS/JS
data/                 运行后生成的三个 JSON 文件
```

## 测试

```bash
go test ./...
```

测试覆盖：初始方案自洽、价格变化过期与预算超支、可用性阻断确认、
改期依赖重排与订单保留、冲突检测、取消手续费规则、过期留痕、JSON 重启恢复。
