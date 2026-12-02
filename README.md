# 20261203

Repository initialized for 20261203.

## 发布说明工具

基于 Go 1.24 标准库（仅 `net/http`，无第三方依赖）的发布说明服务，编辑页为原生 HTML/JavaScript。

### 运行

```sh
go run .            # 默认监听 :8080，数据写入 ./data
ADDR=:9000 DATA_DIR=/var/lib/notes go run .
```

打开 http://localhost:8080 进入编辑页。

### 功能

- 草稿关联未发布、已撤回、已回滚的来源条目，按 新增/调整/修复 分组
- 说明文本由本地 mock 生成器产出（`generate.go` 中 `mockGenerate`）
- 人工排序、隐藏项、草稿与历史快照全部写入 `data/` 下的 JSON 文件
- 来源撤回/重开/回滚只更新对应草稿段落，其余条目不受影响
- 已发布版本快照不可改写（重复写入同名版本会被拒绝）
- 重复生成保留人工修改；来源撤回、回滚或删除的条目标记为"已过期"
- 隐藏与过期条目不会进入发布快照，自动保留到下一版草稿

### API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/state` | 条目、草稿、历史版本总览 |
| POST | `/api/generate` | 重新生成草稿（保留人工修改） |
| POST | `/api/publish` | 发布草稿为不可变快照 |
| POST | `/api/entries/{id}/withdraw` | 撤回来源条目 |
| POST | `/api/entries/{id}/rollback` | 回滚已发布条目 |
| POST | `/api/entries/{id}/reopen` | 重开已撤回/已回滚条目 |
| PUT | `/api/notes/{id}` | 修改说明文本或隐藏标记 |
| PUT | `/api/notes-order` | 保存某分组的人工排序 |
| GET | `/api/versions/{id}` | 查看历史快照 |

### 测试

```sh
go test ./...
```
