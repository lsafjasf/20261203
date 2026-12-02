# HTTP API 参考

所有请求/响应均为 JSON。路由使用 Go 1.24 `http.ServeMux` 的方法与路径变量。

## 会话

- `GET /api/sessions`：列出会话（新到旧）。
- `POST /api/sessions`：创建会话，body `{"title":"...","config":{...}}`。
- `GET /api/sessions/{id}`：会话详情。
- `POST /api/sessions/{id}/config`：升级会话默认配置版本，历史分支不变。
- `GET /api/sessions/{id}/graph`：分支 DAG 节点与边（`fork` / `merge`）。
- `GET /api/sessions/{id}/export/{branchId}`：下载分支自包含 JSON。

## 分支

- `GET /api/sessions/{id}/branches`：会话下全部分支。
- `POST /api/sessions/{id}/branches`：从当前活动分支任意消息分叉。
  body 示例：
  ```json
  {"name":"exp","messageId":"msg_...","useLatest":false,"config":null}
  ```
  不传 `messageId` 时从最新消息分叉；`useLatest=true` 时新分支采用会话最新配置。
- `POST /api/sessions/{id}/switch/{branchId}`：切换分支，返回
  `replayedEffects`，仅恢复状态、不重新执行工具。
- `GET /api/sessions/{id}/branches/{branchId}/messages`：分支可见消息
  （含祖先与已解决合并带来的消息）。

## 消息与 mock 数据

- `POST /api/sessions/{id}/messages`：发送消息，自动生成 mock 检索、
  回答候选与工具副作用。body：`{"content":"...","effectTarget":""}`，
  `effectTarget` 可选，用于强制多个分支写同一资源以演示冲突。
- `GET /api/messages/{messageId}`：消息详情，含检索、候选与工具调用。
- `GET /api/sessions/{id}/retrievals`：会话内全部 mock 检索结果。

## 合并与冲突

- `POST /api/sessions/{id}/merges`：发起合并，body
  `{"sourceBranchId":"...","targetBranchId":"..."}`。返回合并基点与冲突分析；
  存在冲突时 HTTP 状态码为 `409`，冲突同步写入 `conflicts.json`。
- `GET /api/sessions/{id}/merges`：合并边列表。
- `GET /api/merges/{mergeId}/conflicts`：某次合并的冲突。
- `POST /api/conflicts/{conflictId}/resolve`：解决冲突，body
  `{"resolution":"source|target|custom","customValue":""}`。
- `POST /api/merges/{mergeId}/complete`：全部冲突解决后完成合并，DAG 加入
  合并边。
- `GET /api/compare?source={branchId}&target={branchId}`：分支比较数据，
  供原生比较页渲染消息、副作用、配置差异与冲突。

## JSON 数据文件

数据目录下每个集合一个文件，写入采用临时文件 + 原子 rename：

`sessions.json`、`branches.json`、`snapshots.json`、`messages.json`、
`retrievals.json`、`candidates.json`、`tool_calls.json`、`merges.json`、
`conflicts.json`。
