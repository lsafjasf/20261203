# 配置回归系统（Go 1.24 标准库）

固定 Prompt、模型、检索版本和评测样本的配置回归服务。仅依赖 Go 标准库，
评分、波动解释和候选归因全部由本地 mock 给出，报告页是原生 HTML/JavaScript，
所有判定、失败样本、回滚点均落为 JSON 文件。

## 需求对应关系

- **固定四要素**：`internal/manifest` 用 SHA-256 内容哈希固定 Prompt、模型、
  检索组件与完整评测样本集；`Fingerprint` 作为配置指纹，指纹不变才允许复用结果。
- **受影响场景**：`internal/engine/affected.go` 逐组件对比，只有指纹变化的场景才执行回归。
- **Go 1.24 标准库服务**：`net/http`（方法路由）+ `embed`，无第三方依赖、无外部网络调用。
- **原生报告页**：`internal/server/web/` 下的 `index.html`、`app.js`、`styles.css`，
  无框架、无 CDN，通过 JSON API 渲染。
- **JSON 产物**：运行记录（含质量差异、失败样本、波动解释、归因）写入 `data/runs/`，
  回滚点与发布写入 `data/state.json`，演示汇总写入 `data/reports/demo-report.json`。
- **样本不足 / 统计波动不放行**：`internal/engine` 门控对这两类情况一律返回
  `INCONCLUSIVE`，永远不会产出 `PASS`；通过必须满足非劣效检验显著（差值置信上界不越界）。
- **阈值变化保留旧判定**：运行记录不可变，阈值带 `passVersion`，新版本只作用于新运行；
  旧运行的 verdict 与所用阈值原样保留（见 `TestThresholdChangeKeepsOldVerdictImmutable`）。
- **回滚后不可复用失效结果**：回滚推进 epoch 并把受影响运行标记为 `INVALIDATED`，
  `ReusableRun`/`Publish` 拒绝失效或跨 epoch 的结果，重新发布必须重跑取新证据。
- **本地 mock**：`internal/mock` 使用确定性 RNG（同清单永远同结果），并产出波动解释与归因。

## 目录结构

```
cmd/genfixture/      生成冻结清单与本地 mock profile（确定性 JSON）
cmd/regression/      HTTP 服务；-demo 先跑端到端流程再启动
internal/manifest/   冻结清单、内容哈希、配置指纹
internal/stats/      两比例 Z 检验、Wilson 区间、正态分位数
internal/mock/       本地确定性评分、波动解释、候选归因
internal/engine/     回归门控、失败样本收集、受影响场景对比
internal/store/      JSON 持久化、回滚点、失效与复用校验、发布
internal/server/     net/http 接口 + embed 原生报告页
internal/fixture/    演示与测试共享的确定性夹具
```

## 运行方式

```bash
# 1. 生成冻结清单与 mock profile 到 data/
go run ./cmd/genfixture -data data

# 2. 跑端到端演示并启动报告服务（默认 :8080）
go run ./cmd/regression -data data -demo -addr :8080
# 打开 http://localhost:8080/ 查看原生报告页

# 3. 仅启动服务（复用已有 data/ 数据）
go run ./cmd/regression -data data -addr :8080

# 测试与竞态检查
go test -race -cover ./...
```

## 演示场景与判定

| 场景 | 样本 | 预期判定 | 原因码 |
| --- | --- | --- | --- |
| search-quality | 240 | PASS | 显著非劣效 |
| answer-accuracy | 240 | FAIL | 显著回归 |
| ranking-fluctuation | 240 | INCONCLUSIVE | 统计波动，不可放行 |
| cold-start | 40 | INCONCLUSIVE | 样本不足，不可放行 |
| threshold-drift | 240 | INCONCLUSIVE | 波动 + 阈值版本演练 |

演示随后创建回滚点、执行回滚（5 个候选运行全部失效）、证明失效结果复用被拒绝，
并在新 epoch 重跑通过后才允许发布。

## 主要 HTTP 接口

- `GET  /api/state`、`GET /api/scenarios`
- `POST /api/manifests`、`GET /api/manifests/{scenario}`
- `POST /api/runs`（执行回归）、`GET /api/runs?scenario=`、`GET /api/runs/{id}`
- `POST /api/diff`（受影响场景对比）
- `POST /api/rollback-points`、`GET /api/rollback-points`、`POST /api/rollback`
- `POST /api/reuse`（复用校验）、`POST /api/publish`、`GET /api/releases`
