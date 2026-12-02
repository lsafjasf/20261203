# 多租户并发预算与队列系统（capacityq）

多个租户共享模型容量时，系统按套餐与队列优先级公平分配并发：
高优先级任务也不能突破全局总预算；被限流的请求进入队列并返回预计等待
时间（ETA）与等待位置，可随时取消；队列支持搜索；等待位置与饥饿检测
状态由 JSON 文件持久化。**全部基于 Go 1.24 标准库实现，无第三方依赖。**

## 运行

```bash
go run ./cmd/server -addr :8080 -data ./data -capacity 8 -starvation-after 30
```

打开 <http://localhost:8080/> 查看原生 HTML/JavaScript 容量状态页。

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `:8080` | HTTP 监听地址 |
| `-data` | `./data` | JSON 状态文件目录 |
| `-capacity` | `8` | 全局硬并发预算 |
| `-starvation-after` | `30` | 排队多少秒后判定饥饿（秒） |

## 核心设计

- **预算（`internal/budget`）**：带缓冲 channel 实现的计数信号量
  （`Semaphore`）。每个任务必须同时持有「全局信号量」和「租户套餐信号量」
  两个令牌才能运行，任一耗尽即入队，因此任何优先级都无法突破总预算。
  部分占用会回滚，保证不泄漏令牌。
- **公平调度与防饥饿（`internal/scheduler/priority.go`）**：
  有效优先级 = 套餐任务基础优先级 + 老化分（每秒增长）。等待越久分数
  越高，低优先级任务在有限时间内必然超过新到的高优先级任务，因此队列
  重排不会让任何租户的任务无限饥饿。同分时按提交时间 FIFO，再按任务 ID
  稳定排序。
- **限流与 ETA（`internal/scheduler/view.go`）**：无法立即获得令牌的
  请求返回 `202` 且 `status=queued`，带 1-based 等待位置 `position` 和
  预计等待 `estimatedWaitMs`（按前方剩余工作量 ÷ 全局并行容量估算，并设
  上限）。
- **取消**：排队任务立即标记取消并出队；运行中任务通过 `CancelCh`
  （`chan struct{}`，标准库）中断计时并释放两级预算。
- **JSON 持久化（`internal/store`）**：`queue-state.json` 原子写入
  （临时文件 + rename），保存任务、等待位置、累计套餐消耗与饥饿事件。
  重启后排队任务恢复，中断的运行任务重新入队（信号量开机为空，不保留
  僵尸令牌）。
- **饥饿检测（`internal/scheduler/admission.go`）**：每个调度 tick 扫描
  等待超过阈值的任务，生成可解除的饥饿事件并落盘；任务被接纳或取消时
  事件标记 resolved。
- **状态页（`internal/web/static`）**：原生 HTML/CSS/JavaScript，通过
  `go:embed` 打包进二进制，无框架、无 CDN、无构建步骤。展示全局与租户
  预算、可搜索的队列表格（含位置/ETA/进度/取消按钮）、饥饿事件，并支持
  模拟消耗的启停与突发。
- **本地 mock 消耗（`internal/mock`）**：进程内随机生成器按间隔向各租户
  提交不同优先级/时长的任务，模拟套餐消耗，支持 `start`/`stop`/`burst`。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/capacity` | 全局 + 各租户预算与消耗快照 |
| `GET` | `/api/tenants` | 租户套餐用量列表 |
| `POST` | `/api/jobs` | 提交任务（满则排队，返回位置与 ETA） |
| `GET` | `/api/jobs?q=&status=&limit=` | 搜索/过滤任务（按任务 ID、租户 ID） |
| `GET` | `/api/jobs/{id}` | 查询单个任务 |
| `POST` | `/api/jobs/{id}/cancel` | 取消排队或运行中的任务 |
| `GET` | `/api/starvations?open=true` | 饥饿检测事件 |
| `POST` | `/api/mock/start` `/stop` `/burst` | 本地模拟消耗控制 |
| `GET` | `/api/health` | 健康检查 |

提交示例：

```bash
curl -X POST localhost:8080/api/jobs \
  -H 'Content-Type: application/json' \
  -d '{"tenantId":"tenant-basic","priority":"high","durationMs":2000}'
```

## 测试

```bash
go test ./...
```

覆盖：信号量硬上限、全局/租户两级预算、老化防饥饿、排队 ETA、排队/运行
取消、饥饿检测与解除、JSON 重启恢复、HTTP 搜索/取消/静态页冒烟。
