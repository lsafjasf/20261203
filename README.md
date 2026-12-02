# codesum

面向 git 仓库的代码摘要工具。差异、符号与提交基线全部由 Go 1.24
标准库（`os/exec` 调用本地 git、`go/parser`/`go/ast` 解析符号、
`net/http` + `embed` 提供页面）关联，摘要页是原生 HTML/JavaScript，
无任何第三方依赖、无构建步骤。

## 稳定性保证

- 稳定标识：每个文件在首次出现时得到确定性 ID（`f` + FNV-32 哈希）。
- 重命名：基于 git `--find-renames`，保留原 ID，仅更新路径与
  `renamedFrom`，旧路径索引被移除。
- 拆分：一个来源文件派生出多个子文件时，子文件获得新 ID，并通过
  `originId` 指回来源标识；识别结合 git 重命名结果与行级 Jaccard
  相似度（阈值 `splitThreshold`）。
- 增量更新：新提交只分析受影响路径，未变更的摘要文件原样保留。
- 部分失败：单个文件解析/读取失败只记录到提交的 `failures`，已完成的
  摘要与映射不会被清空；所有写入均为临时文件 + 原子重命名。
- 幂等：重复提交同一 SHA 返回 `duplicate: true`，不增加
  `analyzeCount`/`summaryCount`，仅累加 `duplicateHits`。
- 本地 mock：改动目的与影响模块由 `internal/mockgen` 确定性生成，
  同输入同输出，`source` 固定为 `local-mock:v1`，不访问网络。

## JSON 文档

默认写入 `./.codesum-data`（位于仓库内时会被自动排除，不会自我分析）：

- `state.json`：提交记录（含父提交基线、差异、失败项）与文件映射。
- `summaries/<file-id>.json`：每个稳定标识一份摘要，含符号、基线符号
  变化、行数、修订次数与 mock 洞察。
- `reviews.json`：人工确认段落与评论，按稳定文件 ID 归档。

## 命令

```bash
go build -o codesum .

# 分析某个提交（默认 HEAD），结果 JSON 打印到标准输出
./codesum analyze [-repo .] [-data ./.codesum-data] [rev]

# 启动原生摘要页与 JSON API
./codesum serve [-addr 127.0.0.1:8080] [-data ./.codesum-data]

# 命令行查看已存储的提交、文件与摘要
./codesum list [-data ./.codesum-data]
```

## HTTP API

- `GET /api/state`、`GET /api/commits`、`GET /api/summaries`
- `GET /api/summaries/{id}`
- `GET /api/reviews`、`GET /api/reviews/{id}`
- `PUT /api/reviews/{id}`（更新确认状态与确认段落）
- `POST /api/reviews/{id}/comments`（追加评论，空文本返回 400）

## 测试

```bash
go test ./...
```

集成测试在临时目录创建真实 git 仓库，覆盖初始分析、修改、重命名标识
稳定、拆分来源标识、部分失败保留结果与重复提交幂等等场景。
