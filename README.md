# 20261203

Repository initialized for 20261203.

## 合同分派服务

Go 1.24 标准库实现的合同分派后端 + 原生 HTML/JavaScript 控制台，无第三方依赖。
分派同时考虑**条款版本、审阅人容量、截止风险**，所有状态写入本地 JSON 文件。

### 运行

```bash
go run ./cmd/server
# 默认监听 :8080，可用环境变量覆盖：
ADDR=:9090 DATA_DIR=./data WEB_DIR=./web go run ./cmd/server
```

打开 http://localhost:8080 使用控制台。首次启动自动写入 4 名演示审阅人。

### 核心规则

- **版本匹配**：审阅人只能承接其 `clauseVersions` 覆盖的条款版本，无匹配则进入 `blocked`。
- **容量约束**：在途分派（自动 + 已确认 + 人工）不得超过审阅人 `capacity`，高风险条款优先分派。
- **截止风险**：本地可解释规则打分 0–100，依据剩余天数、分类复杂度、修订次数生成 `risk_basis.json`。
- **容量变化只重算未确认路径**：`manual`（人工改派）与 `confirmed`（已确认）分派保持不动。
- **解析不覆盖人工结果**：重新解析只替换条款内容并重算 `auto/blocked`；人工改派与已审意见永久保留，条款重复出现时修订号递增。
- **并发安全**：同一合同分派按合同加锁，引擎层全局串行化共享 JSON 文件的读改写，写入采用临时文件 + 原子替换。
- **本地 mock**：条款分类与截止建议由 `internal/mock` 的确定性关键词规则生成，不调用外部服务。

### JSON 数据文件（`DATA_DIR`）

| 文件 | 内容 |
| --- | --- |
| `contracts.json` | 合同与条款（版本、分类、截止建议、修订号） |
| `reviewers.json` | 审阅人、支持版本、专长、容量 |
| `assignments.json` | 每条条款的分派路径与状态 |
| `reassignments.json` | 人工改派审计记录 |
| `opinions.json` | 已审意见（含提交时条款修订号） |
| `load_snapshots.json` | 各次触发的审阅人负载快照 |
| `risk_basis.json` | 截止风险分与可解释依据 |

### HTTP 接口

- `POST /api/contracts/parse` 解析合同并分派（mock 分类/截止）
- `POST /api/contracts/{id}/dispatch` 重新分派
- `GET  /api/contracts/{id}/risks` 风险依据
- `POST /api/contracts/{id}/reassign` 人工改派（锁定 manual）
- `POST /api/contracts/{id}/confirm` 确认分派（容量变化不重算）
- `POST /api/contracts/{id}/opinions` 提交审阅意见
- `GET  /api/reviewers` / `POST /api/reviewers/{id}/capacity` 审阅人与容量调整
- `GET  /api/snapshots` / `GET /api/reassignments` / `GET /api/opinions` 审计查询

### 目录结构

```
cmd/server        服务入口（net/http 静态文件 + API）
internal/domain   领域模型
internal/store    JSON 文件存储、原子写入、合同锁
internal/mock     本地确定性条款分类与截止建议
internal/assign   分派引擎、风险计算、负载快照、人工操作
internal/httpapi  JSON HTTP 处理器
internal/seed     首启演示数据
web               原生 HTML/CSS/JavaScript 控制台
```

### 测试

```bash
go test -race ./...
```

覆盖分派规则、版本/容量边界、人工改派与意见的解析保护、容量重算范围、
同合同与跨合同并发分派、HTTP 端到端流程。
