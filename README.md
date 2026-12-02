# 缺陷整理与复核台

把零散邮件中的缺陷描述整理为可复核报告：服务端识别重复上报、本地 mock 补全缺项与影响范围、人工逐项确认并锁定关键字段。报告版本、附件证据和来源撤回记录全部写入 JSON 文件。

## 运行

要求 Go 1.24 或更高版本，不依赖任何第三方库。

```bash
go run .
```

打开 <http://localhost:8080>。首次启动会写入一组演示邮件；使用 `-no-seed` 可从空队列启动。

```bash
go run . -addr :9090 -data ./data
go run . -no-seed
```

环境变量：`ADDR`、`PORT`、`DATA_DIR`。数据目录默认 `./data`。

## 核心流程

1. **接收邮件**：页面“模拟收件”或 `POST /api/intake` 投递邮件。服务端计算匹配键并查找重复报告。
2. **整理报告**：新问题创建报告；重复邮件追加来源，只把结构化字段中的空缺补进报告。
3. **mock 补全**：本地确定性 mock 根据标题、描述和来源关键词给出模块、严重程度、环境、复现步骤和影响范围建议。建议不会自动写入，必须由人工逐项接受或拒绝。
4. **逐项确认**：页面可对每个字段接受建议、拒绝建议、直接确认、编辑、清空、锁定或解锁。
5. **冲突处理**：已有值与补充值不同时保留已有值并创建冲突记录；锁定字段被邮件尝试覆盖时也会显示冲突。人工可选择保留现有、采用补充或手工填写。
6. **证据与撤回**：附件以 base64 上传，文件保存在 `data/attachments/`，元数据写入 `evidence.json`。撤回来源后，该来源提供的未锁定字段被清空，锁定字段保留，撤回原因写入 `withdrawals.json`。
7. **版本审计**：每次接收、补充、确认、解决冲突、添加证据和撤回都会生成完整快照，写入 `versions.json`。

## 关键规则

### 匹配键与重复识别

匹配键由 Go 标准库计算：

- 标题做小写、去邮件前缀（`Re:`、`Fwd:`、`[Bug]` 等）、去标点和空白后取 SHA-256。
- 标题为空时退化为描述前 60 个规范化字符。
- 匹配键完全一致直接判为重复。
- 匹配键不同时使用字符二元组 Jaccard 相似度；标题与描述加权得分达到 `0.72` 才合并。`POST /api/preview` 可查看匹配键和候选报告。

### 多人同时补充

服务端对写入操作串行加锁。每个补充请求按字段执行：

- 当前字段为空：写入补充值。
- 当前字段已有相同值：不重复写入。
- 当前字段已有不同值：不覆盖，创建 `competing_value` 冲突。
- 当前字段已锁定且值不同：不覆盖，创建 `locked_field` 冲突。

因此两个并发补充同一空字段时，只有一个能填充，另一个会形成可见冲突。

### 人工锁定

锁定字段只能由人工明确解锁或人工解决冲突后修改。后续邮件、重复合并和普通补充都不能覆盖锁定值。`Review` 中的 `lock`、`edit + lock: true` 和接受建议时 `lock: true` 都会设置锁定。

### 状态

- `needs_review`：存在缺失必填项、待确认建议或未确认字段。
- `conflict`：存在开放冲突。
- `confirmed`：所有已填字段均已确认，且无缺失必填项、无待确认建议、无开放冲突。
- `withdrawn`：所有来源均已撤回。

必填项：标题、描述、业务模块、严重程度、影响范围。

## JSON 存储

所有文件使用 `{"schema":1,"data":[...]}` 包络，采用临时文件 + `rename` 原子替换。

| 文件 | 内容 |
| --- | --- |
| `data/reports.json` | 当前报告、字段状态、mock 建议、来源、冲突、证据 ID |
| `data/emails.json` | 已接收邮件与重复判定结果 |
| `data/versions.json` | 每次变更的完整报告快照 |
| `data/evidence.json` | 附件元数据、SHA-256、存储相对路径 |
| `data/withdrawals.json` | 来源撤回原因、清除字段、锁定保留字段 |
| `data/attachments/` | 上传的附件内容 |

`GET /api/reports/{id}/export` 会返回包含报告、全部版本、证据、撤回和邮件的独立复核 JSON。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 健康检查 |
| `GET` | `/api/reports?q=&status=` | 报告列表与统计 |
| `GET` | `/api/reports/{id}` | 报告详情、证据、撤回、版本摘要 |
| `POST` | `/api/intake` | 接收一封邮件或 `{"emails":[...]}` 批量邮件 |
| `POST` | `/api/reports/{id}/review` | 逐项确认、编辑、锁定、解锁、清空 |
| `POST` | `/api/reports/{id}/supplements` | 并发补充；只合并缺项 |
| `POST` | `/api/reports/{id}/conflicts/{conflictID}/resolve` | 保留现有 / 采用补充 / 手工填写 |
| `POST` | `/api/reports/{id}/evidence` | 添加附件证据 |
| `POST` | `/api/reports/{id}/sources/{sourceID}/withdraw` | 撤回来源 |
| `POST` | `/api/reports/{id}/enrich` | 重新生成 mock 建议 |
| `GET` | `/api/evidence/{id}/download` | 下载已存储附件 |
| `GET` | `/api/versions/{id}` | 完整版本快照 |
| `POST` | `/api/preview` | 预览匹配键、候选报告与 mock 建议 |
| `GET` | `/api/reports/{id}/export` | 下载独立复核 JSON |

### 示例

投递一封邮件：

```bash
curl -s -X POST http://localhost:8080/api/intake \
  -H 'content-type: application/json' \
  -d '{
    "from": "qa@example.com",
    "subject": "导出报表一直转圈",
    "body": "选择日期后点击导出，进度条停在 99% 后超时。",
    "fields": {"component": "报表中心"}
  }'
```

接受影响范围建议并锁定：

```bash
curl -s -X POST http://localhost:8080/api/reports/REPORT_ID/review \
  -H 'content-type: application/json' \
  -d '{
    "actor": "alice",
    "decisions": [
      {"field": "impactScope", "action": "accept", "lock": true}
    ]
  }'
```

并发补充（两个终端同时执行）：

```bash
curl -s -X POST http://localhost:8080/api/reports/REPORT_ID/supplements \
  -H 'content-type: application/json' \
  -d '{"actor":"alice","from":"alice@example.com","fields":{"severity":"高"}}'

curl -s -X POST http://localhost:8080/api/reports/REPORT_ID/supplements \
  -H 'content-type: application/json' \
  -d '{"actor":"bob","from":"bob@example.com","fields":{"severity":"低"}}'
```

第一次补充填入空字段；第二次补充返回 `skippedFields:["severity"]` 并创建冲突。

## 测试

```bash
go test ./...
go test -race ./...
```

测试覆盖：匹配键规范化、重复候选、mock 建议、重复合并、锁定字段保护、并发补充、冲突解决、来源撤回、附件与版本持久化、HTTP 错误映射和批量接收。

## 实现说明

- 后端仅使用 Go 1.24 标准库：`net/http`、`encoding/json`、`crypto/sha256`、`sync` 等。
- 前端为原生 HTML/CSS/JavaScript，无构建步骤和第三方依赖。
- 页面通过同源 `fetch` 调用 API，静态资源嵌入 Go 二进制。
- 并发写入由服务级 `sync.RWMutex` 串行化；文件写入采用临时文件 + 原子重命名。
- 当前为单进程文件存储，适合中小规模复核队列；多副本部署时应把存储层替换为共享数据库，但领域规则和 API 可保持不变。
