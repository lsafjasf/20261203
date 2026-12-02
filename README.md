# 20261203

Repository initialized for 20261203.

## 缺陷反馈重复合并服务

仅依赖 Go 1.24 标准库的反馈缺陷合并审核服务，数据全部落盘为 JSON，审核页为原生 HTML/JavaScript。

### 运行

```bash
go run . -addr :8080 -data data
# 浏览器打开 http://localhost:8080
go test ./...
```

首次启动会向 `data/` 写入演示数据（5 份报告、1 个已存在的人工合并簇、1 个已撤回附件）。

### 需求对应

- **合并保留全部内容**：簇只保存报告 ID 引用，报告正文、附件、复现条件原样保留在 `data/db.json`，不做物理删除。
- **候选匹配**：`internal/match` 按症状（CJK bigram + 拉丁词 Jaccard，权重 0.5）、版本（相同 1.0 / 主次版本相同 0.6，权重 0.2）、路径（目录段重合 + 末端匹配，权重 0.3）打分，阈值 0.35。
- **人工合并不被扫描覆盖**：`POST /api/scan` 只重写候选表（`ReplaceCandidates`），从不读写簇；所有簇 `origin=manual`，跨簇合并直接报错。
- **独立拆分**：`POST /api/splits` 把报告移出簇，并将含完整报告的快照写入 `data/snapshots/*.json`；簇内剩余报告不受影响。
- **撤回只影响对应证据**：附件撤回仅标记该附件；来源撤回只标记该来源的报告与附件，复现条件、其他来源证据和簇保持不变。
- **合并理由、评论、快照为 JSON**：理由与评论在 `data/db.json`，拆分快照为独立 JSON 文件，所有操作另写审计条目。
- **本地 mock**：`internal/mockai` 纯本地、确定性地生成相似原因与证据缺口，无任何网络调用。
- **原生审核页**：`web/` 下只有静态 `index.html`、`app.js`、`styles.css`，无框架无构建。

### 目录结构

```
main.go                     启动入口（flag 配置端口与数据目录）
internal/store/             JSON 存储、领域操作、种子数据
internal/match/             症状/版本/路径匹配引擎与测试
internal/mockai/            本地相似原因与证据缺口 mock
internal/server/            net/http 路由（Go 1.22+ 方法路由）
web/                        原生 HTML/JavaScript 审核台
data/db.json                报告、簇、候选、评论、审计（运行时生成）
data/snapshots/             拆分快照 JSON（运行时生成）
```

### 主要 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST | `/api/reports` | 列表 / 并入新反馈（不触碰现有簇） |
| GET/POST | `/api/clusters` | 簇列表 / 人工合并（含理由） |
| POST | `/api/clusters/{id}/comments` | 追加评论 |
| POST | `/api/splits` | 拆分报告并写快照 |
| GET | `/api/snapshots` | 查看拆分快照 |
| POST | `/api/scan` | 增量扫描，仅更新候选 |
| GET | `/api/candidates` | 候选列表（含 mock 原因与缺口） |
| POST | `/api/candidates/status` | 候选接受/驳回标记 |
| POST | `/api/withdrawals/attachment` | 撤回单个附件 |
| POST | `/api/withdrawals/source` | 按来源撤回证据 |
| GET | `/api/audit` | 全量操作审计 |
