# 20261203

Repository initialized for 20261203.

## docguard

外部文档隔离工具（Go 1.24，仅标准库）：

- 外部文档中的指令性文本一律按普通内容处理，封装进隔离信封（`iso/v1.0`）。
- 本地 mock 检测器（`local-mock/v1`）逐片段判定越权工具意图，仅隔离命中片段。
- 审核人、来源、隔离版本、处理人写入 `<文档ID>.record.json`；安全审计追加到 `audit.log`（JSONL），保留原文档标识、处理人与被隔离片段原文。
- 安全提示页为原生 HTML/JavaScript，无前端框架。

用法：

```sh
go run ./cmd/docguard process --file examples/ext-doc.txt --id DOC-001 \
  --source "email:vendor@example.com" --reviewer alice --handler bob --out out
go run ./cmd/docguard serve --dir out --addr :8080   # 打开 http://localhost:8080/
```
