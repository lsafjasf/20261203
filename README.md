# 20261203

Repository initialized for 20261203.

## 模型调用账单与对账（Go 1.24 标准库）

纯标准库实现的模型调用账单服务：记录请求、token、工具费用、重试与冲正，
使用幂等键防止重复计费；日结前提供可对账明细与异常差额定位；迟到用量与
差额快照以 JSON 文件保存；对账页为原生 HTML/JavaScript。

### 运行

```sh
go run ./cmd/billingd -addr :8080
# 打开 http://localhost:8080 查看对账页
```

参数：`-data`（JSON 持久化目录，默认 `data`）、`-mock`（本地 mock 目录，
默认 `mock`）、`-web`（静态页面目录）、`-seed`（启动时写入演示数据）。

### API

- `POST /api/billing/charge` 计费入账；重试、缓存命中分别入账；`idempotency_key` 去重
- `POST /api/billing/reverse` 冲正（负向冲抵，重复冲正返回 409）
- `POST /api/billing/late-usage` 迟到用量入账并追加到 `data/late_usage.json`
- `GET /api/billing/entries?date=YYYY-MM-DD` 明细查询
- `GET /api/reconcile?date=YYYY-MM-DD` 日结对账：明细、分类型合计、异常差额（定位到请求）
- `POST /api/reconcile/snapshot` 保存差额快照到 `data/snapshots/diff-<date>-<ts>.json`

### 本地 mock

- `mock/retry_fees.json` 各模型单次重试费用（微美元）
- `mock/provider_daily.json` 服务商侧日结记录（对账基准）
- `mock/anomalies.json` 异常定位说明

金额统一使用微美元（micro-USD, int64）避免浮点误差。
