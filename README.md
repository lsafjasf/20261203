# branchd · 会话分支图服务

面向 AI 会话的分支管理服务。支持从任意消息创建分支、快照化上下文与模型配置、
无副作用重放的分支切换、基于共享工具副作用的合并冲突检测，以及原生 HTML/JS
分支比较页。服务端只使用 Go 1.24 标准库，所有状态同步写入本地 JSON 文件。

## 能力对照

- **任意消息分叉**：分叉时冻结当时的消息上下文、mock 检索结果与模型配置快照
  （`snapshots.json`），新分支通过 `parentId` 与分叉消息 id 关联。
- **切换不重复副作用**：切换分支只把历史 `SideEffect` 标记为 `replayed=true`，
  不创建新的工具调用；工具调用总数在切换前后保持不变。
- **有向图模型**：分叉边来自 `Branch.ParentID`，合并边来自 `MergeEdge`，
  整体为 DAG；`internal/graph` 提供祖先、拓扑排序、LCA 合并基点查询。
- **共享副作用冲突**：合并前按 `effectKey` 比较两侧最新副作用，与基点不同且
  两侧互异时写入 `conflicts.json`，解决后以新副作用落到目标分支。
- **历史配置不可改写**：模型配置是分支内不可变快照；会话级配置升级只影响之后
  选择 `useLatest` 的分叉，旧分支保持原版本。
- **比较与导出**：比较页输出消息、副作用、配置差异与冲突；分支可整体导出为
  自包含 JSON，旧分支随时可查看和下载。
- **本地 mock**：检索文档、回答候选、工具副作用均由 `internal/mock` 基于
  查询内容确定性生成，无网络依赖。

## 目录结构

```
cmd/branchd/          服务入口与演示种子
internal/domain/      领域模型与配置比较
internal/store/       互斥锁 + 原子写入的 JSON 集合存储
internal/graph/       DAG、LCA、共享副作用冲突分析
internal/mock/        确定性本地 mock 生成器
internal/service/     分叉、切换、合并、导出业务逻辑
internal/httpapi/     net/http 路由与处理器
web/                  原生 HTML/CSS/JavaScript（无框架、无构建）
```

## 运行

```bash
go run ./cmd/branchd -addr :8080 -data ./data -web ./web
```

首次启动且数据目录为空时自动写入演示会话：`main` 与两个实验分支写入同一
mock 资源，并预置一个带冲突的待处理合并。浏览器打开 `http://localhost:8080`。

## 测试

```bash
go test ./...
```

覆盖图的 LCA/拓扑/祖先、共享副作用冲突识别、最新值覆盖、分叉快照、配置隔离、
切换重放、合并全生命周期，以及 HTTP 端到端工作流。
