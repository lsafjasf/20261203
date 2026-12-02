# 20261203

Repository initialized for 20261203.

## 长上下文批处理异步队列

仅使用 Go 标准库（go 1.24）实现的异步分片批处理服务，前端为原生 HTML/JavaScript。

### 运行

```sh
go run .          # 监听 http://localhost:8080
```

### 功能

- 任务状态：排队中 / 处理中 / 部分完成 / 失败 / 已完成 / 已取消
- 分片租约（4s）+ 心跳续约（1.5s），Worker 崩溃后租约回收、从最后检查点恢复
- 分片幂等：计费以 `taskID#shardIndex` 为键，崩溃重放不会重复计费
- 取消仅停止未执行分片，执行中分片跑完并正常计费
- 进度与计费结果原子落盘到 `data/state.json`（写临时文件再 rename）
- 失败原因与恢复建议由本地 mock 注入（创建任务时可设失败率）

### API

- `POST /api/tasks` `{name, shards, fail_rate}` 创建任务
- `GET /api/tasks` / `GET /api/tasks/{id}` 查询进度
- `POST /api/tasks/{id}/cancel` 取消（仅停未执行分片）
- `POST /api/tasks/{id}/retry` 重试失败分片
- `GET /api/billing` 计费留档
