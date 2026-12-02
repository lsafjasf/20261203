# Rulecraft · 自动化规则工作台

员工用自然语言描述“何时、满足什么条件、执行什么动作”，Rulecraft 将其转换为可编辑的结构化规则，检查与现有规则的冲突和范围歧义，并用本地示例事件预览命中结果。

后端仅使用 Go 1.24 标准库；编辑页为原生 HTML / JavaScript / CSS，无前端构建步骤与外部运行时依赖。

## 运行

```bash
go run .
# 打开 http://localhost:8080
```

可指定监听地址和数据目录：

```bash
go run . -addr :8080 -data ./data
```

首次启动会在数据目录创建并写入示例规则。运行测试：

```bash
go test ./...
go test -race ./...
```

## 能做什么

- **自然语言解析**：识别订单、退款、支付失败、工单超时、库存不足等场景，提取金额、等级、失败次数、等待时长等条件，以及通知、分配、升级等动作。
- **确定性编辑**：解析结果可逐项调整；条件以字段、比较符、阈值、单位表示。
- **范围体检**：计算数值区间和文本条件是否重叠，识别不同动作冲突、重复动作、同优先级裁决歧义，以及“高额”“部分”“尽快”等模糊范围。
- **示例预览**：通过本地 mock 提供 8 个示例事件，逐事件展示候选规则命中原因、最终动作、命中规则集合和优先级解释。
- **草稿 / 暂存 / 启用**：可按需保存草稿、暂存待启用或启用；阻断项存在时拒绝启用。
- **版本与命中归档**：每次启用生成版本快照；每次预览中的真实命中写入并发安全归档。

## 规则结构

```json
{
  "trigger": {
    "event": "order.created",
    "conditions": [
      { "field": "amount", "label": "订单金额", "operator": "gt", "value": "1000", "unit": "元" },
      { "field": "customer_tier", "label": "客户等级", "operator": "eq", "value": "VIP" }
    ]
  },
  "action": { "type": "notify", "target": "客服主管", "detail": "通知客服主管优先跟进" },
  "priority": 80
}
```

支持的比较符：`gt`、`gte`、`lt`、`lte`、`eq`、`neq`、`contains`。数值字段按区间计算重叠；文本字段按等值、包含关系判断。

## 本地 API

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| `GET` | `/api/rules` | 规则库与归档计数 |
| `POST` | `/api/rules/parse` | 自然语言转结构化规则 |
| `POST` | `/api/rules/analyze` | 冲突与范围歧义体检 |
| `POST` | `/api/rules/preview` | 示例事件命中与优先级裁决 |
| `POST` | `/api/rules/save` | 草稿、暂存或启用 |
| `GET` | `/api/rules/{id}/versions` | 指定规则的启用版本 |
| `GET` | `/api/archive` | 版本快照与最近命中 |
| `GET` | `/api/mock/events` | 本地示例事件 |
| `POST` | `/api/mock/priority` | 单事件优先级解释 |

## JSON 归档

运行时在 `data/` 下维护：

- `rules.json`：当前规则工作副本。
- `versions.json`：每次启用时追加的完整规则快照。
- `hits.json`：预览中命中的规则、命中集合、最终规则和优先级。

写入由进程内互斥锁保护，并通过临时文件 `Sync` 后原子替换，避免并发请求产生半写入 JSON。

## 目录

```text
main.go                  HTTP 启动与静态资源嵌入
internal/rules/          解析、模型、冲突分析、执行引擎、mock
internal/store/          JSON 存储、版本与命中归档
internal/webapp/         HTTP API
web/                     原生规则编辑页
```
