# 代码审查评论归类服务

Go 1.24 标准库实现的代码审查评论服务：并发扫描评论线程、按“文件 + 行”
合并分类并保留全部来源，提供原生 HTML/JavaScript 审查页；严重度锁定、
解决状态、评论版本与并发冲突全部持久化到单个 JSON 文件。

## 运行

```bash
go run ./cmd/server \
  -addr :8080 \
  -data data/store.json \
  -source testdata/src \
  -threads testdata/threads \
  -web web
```

打开 `http://localhost:8080/` 即为审查页，无框架、无构建步骤。

## 核心规则

- **并发扫描**：worker pool 并行哈希源码、解析线程 JSON；扫描事务由互斥锁串行化。
- **增量更新**：按源码 SHA-256 哈希与线程文件 mtime 判断，新扫描只处理受影响
  文件；未变化的文件和线程直接跳过。`POST /api/scans {"force":true}` 可全量重扫。
- **合并保留来源**：多条线程指向同一行合并为一个 finding，每条线程作为
  `sources` 元素永久保留，重复线程按 id 去重。
- **已解决不重开**：扫描永远不会自动改写 `resolved` 状态；新证据仍追加到来源，
  只有人工“重新打开”才会恢复。
- **严重度锁定**：锁定后修改严重度返回 `423`，锁定动作本身写入版本历史。
- **并发冲突**：多人调整同一类别/严重度/评论时，基于 `revision` 乐观锁检测，
  分歧返回 `409` 并在卡片上展示冲突明细表，人工确认后关闭。
- **评论版本**：合并评论的每次修改独立记录在 `commentVersions`，归类与状态
  变更记录在 `versions`。
- **本地 mock 建议**：`internal/suggest` 用关键词规则给出类别和严重度，
  无任何外部网络依赖；同位置多线程建议按最高严重度聚合。

## 目录

```
cmd/server      服务入口
internal/models 数据模型与 JSON 信封
internal/store  JSON 持久化、合并事务、人工编辑、冲突与版本
internal/scanner 并发扫描、增量哈希、线程加载
internal/suggest 本地 mock 类别/严重度规则
internal/api    标准库 HTTP 路由与处理器
web             原生 HTML/CSS/JavaScript 审查页
testdata        示例源码与评论线程（含同行 3 线程合并场景）
docs/API.md     接口文档
```

## 测试

```bash
go test -race -count=1 ./...
```

测试覆盖同行合并且来源不丢、已解决项不重开、严重度锁定、乐观锁冲突、
评论版本、持久化重载、增量扫描与删除过期标记、并发扫描数据不重复。
