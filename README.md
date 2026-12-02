# Trace Ledger

面向失败诊断的本地服务：把同一错误的环境快照、代码版本、尝试步骤、重试差异、复现证据和修复状态写入 JSON，并由本地 mock 给出候选原因和排查建议。

诊断页是原生 HTML/CSS/JavaScript，不需要 Node 构建或前端依赖。服务只使用 Go 1.24 标准库。

## 运行

```bash
go run .
# 打开 http://localhost:8080
```

常用环境变量：

| 变量 | 默认值 | 作用 |
| --- | --- | --- |
| `DATA_DIR` | `data` | JSON 案例目录，写入 `data/cases/<case-id>.json` |
| `SOURCE_ROOT` | `.` | 栈帧源码对齐的根目录 |
| `ADDR` | 空 | 完整监听地址，例如 `127.0.0.1:9000` |
| `PORT` | 未设置时 `8080` | 仅设置端口 |
| `CODE_REVISION` | 读取 git HEAD | 当前代码版本 |
| `CODE_BRANCH` | 读取 git 分支 | 当前分支 |
| `CODE_DIRTY` | 读取 git status | 工作区是否有改动 |

例如：

```bash
DATA_DIR=/tmp/trace-ledger \
SOURCE_ROOT=/path/to/project \
CODE_REVISION=abc1234 \
go run .
```

## 诊断语义

- **错误指纹**：错误消息、顶层函数和顶层文件名共同生成指纹。相同指纹跨环境归入同一个案例，不会丢失环境差异。
- **环境与版本**：每次出现、尝试和证据都保存独立的环境快照与代码版本；重试还会计算与基线尝试的结果、环境和代码差异。
- **源码对齐**：Go 栈帧由标准库解析，按 `file:line` 读取错误行前后三行并写入 JSON。对齐引擎标记为 `go1.24-stdlib`。
- **分类**：同一指纹出现通过和失败时判为 `flaky`；多次失败或跨环境稳定失败且无通过记录时判为 `deterministic`；样本不足时保持 `inconclusive`。
- **旧结论过期**：切换代码版本时，已有分析保留用于审计但标记为 `stale`，不会自动复活；必须显式重新分析才会生成新结论。
- **证据只追加**：部分重试失败只能追加新证据，无法覆盖已有证据；案例文件通过临时文件加原子重命名写入。
- **本地 mock**：`analyzer` 固定为 `local-mock`，根据超时、连接、空指针、EOF、权限、磁盘和并发等模式给出断言、置信度与建议，不调用外部模型。

## JSON

每个案例一个文件，主要结构：

```json
{
  "schemaVersion": 1,
  "id": "case-...",
  "signature": "...",
  "environments": [],
  "occurrences": [
    {
      "environment": {},
      "code": {},
      "frames": [{"snippet": {"focusLine": 41, "lines": []}}],
      "alignment": {"engine": "go1.24-stdlib"}
    }
  ],
  "attempts": [
    {"outcome": "partial", "environment": {}, "code": {}, "retryDiff": {}}
  ],
  "evidence": [],
  "repair": {"status": "open", "history": []},
  "analysis": {
    "classification": "deterministic",
    "analyzer": "local-mock",
    "assertions": [],
    "suggestions": [],
    "stale": false
  }
}
```

可在诊断页右侧的“下载 JSON”导出单个案例，也可以直接读取 `DATA_DIR/cases/*.json`。

## API

| 方法与路径 | 说明 |
| --- | --- |
| `GET /api/meta` | 当前代码版本、默认环境、对齐引擎和存储目录 |
| `PUT /api/code` | 切换当前代码版本，使旧分析过期 |
| `GET /api/cases` | 列出全部案例 |
| `POST /api/cases` | 记录一次失败并聚合到相同指纹的案例 |
| `GET /api/cases/{id}` | 读取案例详情 |
| `GET /api/cases/{id}/download` | 下载案例 JSON |
| `POST /api/cases/{id}/attempts` | 追加尝试；自动计算与基线差异 |
| `POST /api/cases/{id}/evidence` | 追加不可覆盖的复现证据 |
| `PATCH /api/cases/{id}/repair` | 更新修复状态并追加历史事件 |
| `POST /api/cases/{id}/reanalyze` | 基于当前或指定代码版本重新分析 |

记录失败的最小请求：

```bash
curl -X POST http://localhost:8080/api/cases \
  -H 'Content-Type: application/json' \
  -d '{
    "message": "context deadline exceeded",
    "stackTrace": "main.run()\n\t/app/main.go:41 +0x1",
    "environment": {
      "id": "prod-linux",
      "os": "linux",
      "goVersion": "go1.24.4",
      "host": "prod-01"
    },
    "code": {"revision": "abc1234", "branch": "main"}
  }'
```

## 验证

```bash
go test ./...
node --check web/app.js
```

测试覆盖源码片段对齐、跨环境确定性/偶发分类、部分重试的追加证据、重试差异、代码版本过期和 HTTP 路由。
