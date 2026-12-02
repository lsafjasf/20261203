# 事故复盘台

一个使用 Go 1.24 标准库和原生 HTML/JavaScript 实现的事故复盘应用。页面并列展示时间线、原因假设和证据，冲突证据不会被合并或隐藏。

## 运行

```bash
go run ./cmd/retro
```

打开 <http://localhost:8080>。默认数据文件为 `data/retrospective.json`，首次启动时会从内置种子数据创建。

可选参数：

```bash
go run ./cmd/retro -addr :9090 -data /path/to/retrospective.json
```

## 核心规则

- **列布局**：时间线、原因假设、冲突证据三列始终并列；假设卡片同时显示支持证据和反证。
- **来源版本重算**：每个来源只采用最高 `sourceVersion`。服务以最新来源声明的直接节点为起点，沿“调用方依赖被调用方”的反向关系传播受影响节点，并记录每个节点的来源版本。
- **旧版本证据**：低于当前来源版本的证据仍会存档，但标记为 `stale`，不参与影响节点重算。相同来源版本但节点集合不同会返回逐字段来源冲突，要求先提升版本。
- **选择性重开**：新证据只重开其 `supports`、`contradicts`、`timelineRefs` 指向且已经批准的假设或时间线段落。内容、负责人、行动项不会因证据到达而被改写。
- **批准快照**：批准结论、负责人和行动项时，服务将内容哈希、字段快照、批准人和时间写入 JSON。后续重开不会删除历史批准记录。
- **显式修改**：已批准条目必须先调用重开接口，才能编辑。直接修改返回字段级冲突，不会静默覆盖。
- **并发冲突**：每个可编辑条目有独立 `version`。批量提交使用 `expectedVersion`，服务逐条目、逐字段返回 `submitted` 与 `current` 值；任一冲突时整批不写入。
- **本地 mock**：过程摘要和建议行动项由 `local-mock-v1` 规则在本地生成，不调用外部模型或网络服务。建议可人工转为持久化行动项。

## API

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| `GET` | `/api/state` | 获取完整复盘状态 |
| `POST` | `/api/evidence` | 新增证据、按来源版本重算影响并选择性重开 |
| `POST` | `/api/approvals` | 批准时间线、假设、负责人或行动项 |
| `POST` | `/api/reopen` | 显式重开已批准条目 |
| `POST` | `/api/edits` | 按条目版本批量编辑并返回逐项冲突 |
| `POST` | `/api/owners` | 指派或调整负责人 |
| `POST` | `/api/actions` | 新增行动项 |
| `POST` | `/api/mock-summary` | 生成并保存本地 mock 摘要 |
| `GET` | `/api/health` | 健康检查 |

新增证据示例：

```json
{
  "title": "受控回放复现连接池等待",
  "detail": "并发从 8 调整到 32 后，连接等待队列快速抬升。",
  "source": "replay",
  "sourceVersion": 3,
  "observedAt": "2026-12-03T10:00:00+08:00",
  "supports": ["H1"],
  "contradicts": ["H3"],
  "timelineRefs": ["T1"],
  "affectedNodes": ["payment-api", "payment-db"]
}
```

冲突响应示例：

```json
{
  "error": "检测到并发或来源版本冲突",
  "conflicts": [
    {
      "kind": "hypothesis",
      "id": "H1",
      "label": "支付连接池饱和",
      "fields": [
        {
          "field": "statement",
          "submitted": "旧页面提交",
          "current": "当前最新内容",
          "reason": "条目版本已变化，逐项显示最新值"
        }
      ]
    }
  ]
}
```

## 数据文件

所有可变业务数据都保存在 JSON 文件中，包括：

- `timeline`、`hypotheses`、`evidence`
- `owners`、`actions`
- `sourceClaims`、`affectedNodes`
- `approvals`、`reopenLog`
- `mock`

写入使用进程内互斥锁、临时文件、`fsync` 和原子重命名。写入失败时内存状态回滚，避免只保存一半修改。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖选择性重开、批准文本不被证据改写、旧来源版本不重算、同版本节点冲突、影响图传播、逐项并发冲突、批准锁、本地 mock 与 JSON 持久化。

## 目录

```text
cmd/retro/                 服务入口
internal/retro/            领域模型、JSON 存储和业务规则
internal/httpapi/          HTTP 路由、错误映射和静态资源
internal/httpapi/static/   原生 HTML/CSS/JavaScript
data/retrospective.json    默认种子数据与持久化文件
```
