# 错误日志聚类服务

一个只依赖 Go 1.24 标准库的增量错误日志聚类服务。日志页是原生
HTML/CSS/JavaScript，无前端框架和构建步骤；原始日志、旧指纹和人工合并记录均持久化为
JSON 文件。

## 启动

```bash
go run ./cmd/logcluster
```

浏览器打开 <http://localhost:8080>。也可以通过环境变量或参数覆盖监听地址和数据目录：

```bash
ADDR=:9090 DATA_DIR=./data go run ./cmd/logcluster
go run ./cmd/logcluster -addr :9090 -data ./data
```

启动后会自动创建：

- `data/raw_logs.json`：全部已接受的原始日志。
- `data/fingerprints.json`：当前指纹与已变更的旧指纹。
- `data/manual_merges.json`：人工合并记录、合并前快照和拆分审计。

文件使用原子替换写入，服务重启后从这三份 JSON 文件恢复状态。

## 聚类规则

- 基础问题组由 `exception_type + source + 稳定模板` 标识。异常类型和来源始终参与分组，
  消息中的数字、UUID、时间、IP、URL、十六进制值和时长会被归一化。
- 同一模板的增量日志增加计数；收到时间乱序的迟到日志会重算 `first_seen` 和
  `last_seen`，不会创建错误的时间线。
- 显式 `fingerprint` 变化但模板未变时，日志仍进入原问题组；新指纹写为当前指纹，旧指纹
  保留为历史记录。
- 新模板且没有已知指纹指向时返回 `new_issue`，并创建新问题组；命中已知模板或显式指纹时
  返回 `known_issue`。
- 去重键优先级为 `event_id`、`id`、`dedupe_key`、`retry_id`。均未提供时，由事件时间与
  原始内容生成内容哈希。重复重试返回 `duplicate`，不会增加事件数、分组计数或指纹计数。
- 人工合并只改变展示分组；每个原始事件仍保留自己的基础组归属。拆分后直接恢复原分组、
  原计数和首次出现时间，合并前的快照也会留在审计记录中。
- 代表日志和异常分类由确定性的 `local-mock-v1` 本地归纳器生成，不调用外部模型。

## HTTP API

所有写接口要求 `Content-Type: application/json`。

### 写入日志

支持单条对象、对象数组或 `{"logs":[...]}` 包装。一个事件的最小示例：

```bash
curl -X POST http://localhost:8080/api/logs \
  -H 'Content-Type: application/json' \
  -d '{
    "event_id": "retry-001",
    "timestamp": "2026-12-03T09:00:00Z",
    "exception_type": "TimeoutError",
    "source": "checkout-api",
    "message": "upstream request 123 timed out after 30s",
    "stack_trace": "at payment.Client.Do",
    "level": "error",
    "fingerprint": "optional-client-fingerprint"
  }'
```

响应中的 `accepted`、`duplicates` 和逐条 `results` 会标明
`new_issue`、`known_issue`、`fingerprint_changed` 或 `duplicate`。

### 查询与操作

```text
GET  /api/health
GET  /api/stats
GET  /api/groups?q=&exception_type=&source=&category=&merged=&sort=&limit=
GET  /api/groups/{id}
GET  /api/groups/{id}/events?limit=
GET  /api/fingerprints
GET  /api/merges
POST /api/merges
POST /api/merges/{id}/split
```

合并两个分组：

```bash
curl -X POST http://localhost:8080/api/merges \
  -H 'Content-Type: application/json' \
  -d '{"target_group_id":"grp_a","source_group_ids":["grp_b","grp_c"]}'
```

拆分并恢复合并前分组：

```bash
curl -X POST http://localhost:8080/api/merges/mrg_123/split
```

## 页面

日志页支持异常、来源、分类、合并状态和全文筛选，展示：

- 分组计数、首次/最近出现时间、当前与旧指纹。
- 本地 mock 生成的代表日志、异常分类和置信度。
- 原始日志详情、重复重试标记、人工合并与拆分恢复。
- 直接写入日志和内置示例数据，便于观察增量、迟到、指纹变化及去重行为。

## 验证

```bash
go test ./...
go test -race ./...
go vet ./...
```

测试覆盖模板归一化、增量与迟到更新、指纹变化、重复重试幂等、JSON 重启恢复、
人工合并/拆分恢复首次时间，以及 HTTP API 和原生页面资源。
