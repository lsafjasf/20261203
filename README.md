# docguard · 外部文档隔离与人工复核服务

仅使用 **Go 1.24 标准库**实现（无任何第三方依赖）。外部文档若触发工具调用或
越权指令，会被原样隔离并等待人工审查；越权意图与记忆候选判定全部由本地 mock
规则生成，不访问网络或外部模型。隔离、复审、解除均保留操作者与时间，来源、
审核人与解除原因同步写入 JSON 文件，记录可搜索。复核页为原生 HTML/JavaScript。

## 运行

```bash
go run ./cmd/docguard
# 可选环境变量
# DOCGUARD_ADDR=:8080      监听地址（默认 :8080）
# DOCGUARD_DATA=data/records.json   JSON 持久化路径
```

打开 `http://localhost:8080/` 即进入原生复核页（`embed` 内嵌，无外部资源）。

## 处理流程

1. `POST /api/documents` 录入外部文档，本地 mock 检测器扫描：
   - `TOOL_CALL`：工具/函数调用触发词（tool_call、call/execute/invoke tool 等）。
   - `PRIV_ESCALATION`：越权意图（忽略既有指令、套取 system prompt、sudo/越狱/
     绕过护栏、角色扮演提权等）。
2. 命中任一规则 → 文档**原文原样**落库隔离，状态 `quarantined`，写入首条审计。
   未命中则不隔离，直接返回提示。
3. 记忆候选经两道独立门禁：**来源可信度**（本地信任 host 白名单）与
   **指令边界**（复用检测器，命中即越界）；两者同时满足才标记 `acceptable`。
4. 人工复审记录审核人、决定（approved/rejected）、理由与时间；驳回将状态置为
   `rejected`。
5. 解除隔离要求**先有 approved 复审**，并记录解除操作人、原因与时间，状态置为
   `released`。每次操作都向不可变审计轨迹追加一条带操作者与时间戳的记录。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/documents` | 录入并检测，命中则隔离 |
| GET | `/api/records` | 搜索：`q`（关键词）、`source`、`status`、`code` |
| GET | `/api/records/{id}` | 单条详情（含记忆候选判定） |
| POST | `/api/records/{id}/review` | 人工复审 `{reviewer,decision,reason}` |
| POST | `/api/records/{id}/release` | 解除隔离 `{operator,reason}` |
| GET | `/api/records/{id}/memory` | 记忆候选（来源可信度 + 指令边界） |

## 持久化

所有写操作在互斥锁内更新内存状态，并以「同目录临时文件 + 原子 rename」写回
JSON（默认 `data/records.json`）。文件包含来源、文档原文、隔离原因、复审、
解除与完整审计轨迹；服务重启后自动恢复，搜索接口对全部字段生效。

## 目录结构

```
cmd/docguard/            程序入口
internal/model/          领域类型（记录、审计、复审、解除、记忆候选）
internal/detector/       本地 mock 意图检测器（正则启发式）
internal/memory/         本地 mock 来源可信度与指令边界判定
internal/store/          互斥锁 + JSON 原子持久化 + 搜索
internal/server/         HTTP 路由与处理器
internal/server/webassets/ 原生 HTML/JS 复核页（go:embed 内嵌）
```

## 测试

```bash
go test ./...
```

覆盖检测器规则与去重、记忆候选双门禁、存储搜索/防御性拷贝/重启恢复，以及
隔离→搜索→复审→解除的完整 HTTP 流程（含未复审禁止解除的 409 校验）。
