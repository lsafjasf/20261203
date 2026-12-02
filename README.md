# Routecraft

模型路由决策台。每次请求同时评估**任务质量、成本、延迟、供应商健康度**，生成主模型与有界降级链；主模型失败时由本地 mock 依次尝试降级候选。所有决策连同评分快照、降级链和 mock 尝试写入 JSON，版本切换后仍可全文搜索与并排对比。

## 运行

要求 Go 1.24+。服务只使用 Go 标准库，前端为原生 HTML/CSS/JavaScript，无构建步骤。

```bash
go run .
# http://localhost:8080
```

可选环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | HTTP 端口 |
| `DATA_DIR` | `data` | 策略与历史 JSON 目录 |
| `WEB_DIR` | `web` | 静态资源目录 |

```bash
go test ./...
go vet ./...
```

## 路由算法

1. **硬约束淘汰**：任务不支持、上下文超过模型窗口、估算成本超过上限、供应商 `down` 的候选不参与排序。
2. **指标归一化**：质量按任务质量分归一化；成本与有效延迟按可用候选中的最优值取相对分；健康度使用供应商当前健康分。
3. **四因子加权**：每个策略版本为五类任务分别定义质量、成本、延迟、健康度权重，加权得到 `0–100` 综合分。
4. **有界降级链**：按综合分从高到低截取，长度由策略的 `fallback_depth` 控制。
5. **执行与解释**：调用本地 mock。主模型失败时顺序尝试降级模型，并记录每次失败、延迟、token 与响应；决策面板同时展示各因子原始值、归一化分和文字原因。

`data/policies.json` 保存策略版本和当前活动版本。`data/history.json` 保存决策与降级链，版本切换不会修改历史文件中的旧记录。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/bootstrap` | 启动数据、模型、任务、策略、最近历史与统计 |
| `POST` | `/api/route` | 执行路由并保存决策 |
| `GET` | `/api/decisions?q=&version=&task=&limit=` | 跨版本搜索历史 |
| `GET` | `/api/decisions/{id}` | 单条历史决策 |
| `GET` | `/api/compare?left=&right=` | 对比两次决策的主模型与降级链 |
| `GET` | `/api/policies` | 全部策略版本 |
| `POST` | `/api/policy` | 切换活动版本，body：`{"version":"v3"}` |

路由请求示例：

```json
{
  "task_type": "code",
  "context_tokens": 32000,
  "cost_cap": 0.20,
  "simulate_failure": false
}
```

将 `simulate_failure` 设为 `true` 会让主模型返回本地 mock 的 `529`，用于验证降级链接管。

## 目录

```text
main.go                 服务入口
internal/router/types.go  数据契约
internal/router/data.go   模型、任务、默认策略
internal/router/engine.go 筛选、评分、mock 执行、对比
internal/router/store.go  JSON 原子读写与历史搜索
internal/router/server.go HTTP API 与静态服务
web/index.html           原生决策面板
web/app.js               页面交互与决策渲染
web/styles.css           响应式视觉样式
data/                    运行后写入的策略与历史
```
