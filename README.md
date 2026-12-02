# Codexplain

一个只使用 Go 1.24 标准库的代码解释服务。解释不是独立的文本，而是绑定到：

- 稳定符号 ID 与符号图邻域；
- 每个源文件的版本与 SHA-256；
- 该符号实际使用的依赖快照；
- 本地 mock 生成器版本和缓存键。

页面使用原生 HTML、CSS 和 JavaScript，无前端框架或构建步骤。所有旧解释、行号、绑定和缓存状态保存在一个 JSON 状态文件中。

## 运行

```bash
go run ./cmd/explaind
```

默认参数：

- 地址：`:8080`
- 工作区：`./demo`
- 状态文件：`./data/state.json`

打开 <http://localhost:8080>。

```bash
go run ./cmd/explaind \
  -addr :8080 \
  -workspace /path/to/go/project \
  -state /path/to/state.json
```

也可以使用环境变量 `CODEXPLAIN_ADDR`、`CODEXPLAIN_WORKSPACE`、`CODEXPLAIN_STATE`。

## 演示流程

1. 页面首次打开会为当前选中的符号生成解释。
2. 在右侧把 `example.com/money` 从 `v1.0.0` 升级到 `v1.1.0`。
3. 只有直接使用该依赖的符号，以及沿调用链受影响的解释，会变为 `stale`；无关函数保持 `fresh`。
4. 点击“重算受影响说明”，服务只生成 `stale` / `invalidated` 记录，不触碰其余缓存。
5. 给符号添加人工说明，再重算；人工说明保留在独立的 `manualNotes` 字段中。
6. 强制重算形成历史版本后点击“回滚”。回滚会把当前内容恢复为旧版本，同时把缓存标为 `invalidated`；下一次生成本次必定 cache miss。

直接修改真实 `go.mod` 中的版本后点击“重新索引”，也会生成新的依赖快照并执行同样的影响分析；页面中的升级表单则用于无网络演示。

## 稳定符号标识

重索引时按以下顺序继承旧 ID：

1. 显式锚点：`// codexplain:id <stable-id>`；
2. 代码内容完全一致；
3. 去除标识符名称后的代码结构指纹；
4. 包、类型、签名和名称等上下文评分。

因此仅重命名或移动文件时，符号 ID 不改变。解释会标为受影响，但不会自动覆盖；重新生成后，旧文本和旧行号进入 `history`。

在生产代码中建议显式锚定关键符号：

```go
// codexplain:id order.calculate-total
func CalculateTotal(items []LineItem, rate float64) (int64, error) {
    // ...
}
```

## 数据模型

状态文件顶层包含：

- `snapshot`：文件版本、依赖快照、符号图和快照摘要；
- `explanations[symbolId]`：当前绑定、行号、自动解释、人工说明、缓存与历史；
- `dependencyOverrides`：在服务内模拟的依赖版本；
- `events`：最近操作审计。

每条解释分别保存：

- `auto`：mock 生成的用途和注意事项；
- `manualNotes`：人工内容，生成逻辑永远不修改；
- `binding`：符号、文件版本、依赖摘要和图邻域摘要；
- `lines`：解释对应的源码范围；
- `cache`：缓存键、状态、生成或失效时间及原因；
- `history`：旧解释文本、旧绑定和旧行号。

缓存键只覆盖符号内容、文件版本、该符号的依赖子快照、局部调用图及生成器版本。因此依赖升级不会让无关解释失效。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/dashboard` | 符号、解释状态、依赖和影响摘要 |
| `GET` | `/api/state` | 完整持久化 JSON |
| `POST` | `/api/symbols/{id}/explain` | 生成/获取解释，body 支持 `force`、`reason` |
| `POST` | `/api/symbols/{id}/notes` | 添加人工说明 |
| `DELETE` | `/api/symbols/{id}/notes/{noteId}` | 删除人工说明 |
| `POST` | `/api/symbols/{id}/rollback` | 回滚解释并使缓存失效 |
| `POST` | `/api/reindex` | 重新扫描工作区 |
| `POST` | `/api/regenerate-affected` | 仅重算受影响解释 |
| `POST` | `/api/dependencies/upgrade` | 模拟依赖升级，body 为 `{name, version}` |

## 验证

```bash
go test ./...
go vet ./...
```

测试覆盖依赖升级影响范围、调用链传播、人工说明保护、重命名/移动后的稳定 ID、旧行号持久化，以及回滚后的缓存失效。
