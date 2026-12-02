# HTTP API

所有接口仅依赖 Go 标准库，请求/响应均为 JSON。

## 审查项

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/findings` | 列表，支持 `status`、`file`、`conflicts=true` 过滤 |
| GET | `/api/findings/{id}` | 单项详情（含来源、版本、冲突） |
| PUT | `/api/findings/{id}/category` | 人工调整问题类别 |
| PUT | `/api/findings/{id}/severity` | 人工调整严重度（锁定时返回 423） |
| PUT | `/api/findings/{id}/severity-lock` | 锁定/解锁严重度 |
| PUT | `/api/findings/{id}/resolve` | 人工标记解决/重新打开 |
| PUT | `/api/findings/{id}/comment` | 编辑合并评论，写入评论版本 |
| PUT | `/api/findings/{id}/conflict/resolve` | 确认并关闭并发冲突 |

编辑请求体：

```json
{ "author": "alice", "value": "security", "baseRevision": 3, "reason": "可选" }
```

- `baseRevision` 为界面最后看到的 `revision`，与当前值不一致且目标值不同时返回
  `409`，并在 finding 的 `conflict.attempts` 中保留分歧记录。
- 严重度锁定期间修改返回 `423`，需先解锁。

## 扫描与元数据

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/scans` | 增量扫描；`{"force":true}` 强制全量 |
| GET | `/api/state` | 文件哈希、线程文件 mtime、扫描次数 |
| GET | `/api/meta` | 本地 mock 的类别、严重度枚举 |

扫描响应示例：

```json
{
  "changedFiles": ["auth.go"],
  "deletedFiles": [],
  "threadsLoaded": 5,
  "findingsAdded": 1,
  "findingsMerged": 2,
  "findingsStale": 0,
  "skippedResolved": 1,
  "durationMs": 3
}
```

## 并发模型

- HTTP 处理天然并发；存储层用 `sync.RWMutex` 串行化写事务。
- 扫描运行由进程级互斥锁串行化，避免两次扫描交错更新哈希索引。
- JSON 写入采用临时文件 + `rename` 原子替换，不会出现半写文件。
- 人工编辑使用 `revision` 乐观锁，分歧以冲突形式展示而非静默覆盖。
