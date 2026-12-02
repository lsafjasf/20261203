# 分步申请助手

一个只依赖 Go 1.24 标准库和无构建步骤 HTML/JavaScript 的本地示例应用。它把分页申请草稿、字段 Schema、外部资料来源、版本快照和审批状态放在同一个可运行服务里。

## 运行

```bash
go run .
```

打开 <http://localhost:8080>。首次启动会自动创建 `demo` 草稿和本地 mock 来源数据。

可用环境变量：

- `PORT`：监听端口，默认 `8080`。
- `ADDR`：完整监听地址，优先级高于 `PORT`，例如 `127.0.0.1:9000`。
- `DATA_DIR`：JSON 数据目录，默认 `data`。

运行测试：

```bash
go test ./...
```

## 演示路径

1. 打开两个浏览器窗口或两个标签页，使用同一 `?draft=demo` 地址。
2. 在顶部把两个窗口的“当前编辑者”改成不同名称。
3. 两页都载入同一表单页，分别修改同一个字段并保存；后保存的窗口会看到该字段的冲突提示，其他字段仍正常保存。
4. 点击“确认本页”，再点击“模拟资料更新”。已确认字段不会重算，未确认字段会按来源值更新。
5. 完成所有页面的确认后，在右侧勾选“演练一次提交故障”并提交。失败后再次提交会复用同一幂等键，只创建一条审批。

敏感字段只在当前编辑页、且页面 API 显式请求 `revealSensitive=1` 时返回原值。普通页面视图、来源历史、冲突摘要和版本快照均脱敏。

## 核心规则

- **跨页草稿**：每页保存后写入同一草稿文件；切页前自动保存当前修改，草稿不会因翻页丢失。
- **字段 Schema**：`schema.json` 声明页面、字段类型、必填、敏感属性、选项和来源引用；服务端启动时校验并嵌入二进制。
- **字段级并发**：每个字段有独立 revision。保存请求携带字段 base revision；只有同一字段被他人改动且值不同时才产生冲突，响应逐字段返回冲突摘要。
- **来源重算**：`POST /sources/refresh` 追加来源版本，只更新 `SourceRef` 存在且 `confirmed=false` 的字段；已确认字段保持原值。
- **隐私范围**：分页 API 只返回当前页字段；敏感字段默认返回 `••••••••`，当前编辑页请求 `revealSensitive=1` 时才可编辑。
- **审批幂等**：提交使用客户端幂等键。失败状态不创建审批文件；重试恢复 `submitting` 状态并复用同一审批。审批创建后草稿锁定。
- **本地预填**：候选由内置 mock 生成，响应标记 `source: "local-mock"`，不调用外部模型或网络服务。

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/schema` | 获取字段与页面 Schema |
| `POST` | `/api/drafts` | 创建草稿 `{id?, applicant, actor, seed?}` |
| `GET` | `/api/drafts` | 列出草稿摘要 |
| `GET` | `/api/drafts/{id}` | 草稿总览、完成度、审批状态 |
| `GET` | `/api/drafts/{id}/pages/{page}` | 当前页字段；支持 `revealSensitive=1` |
| `POST` | `/api/drafts/{id}/save` | 字段级保存 `{page, actor, fields, confirm}` |
| `POST` | `/api/drafts/{id}/pages/{page}/confirm` | 确认/取消确认整页 |
| `POST` | `/api/drafts/{id}/sources/refresh` | 追加本地来源版本并重算未确认字段 |
| `GET` | `/api/drafts/{id}/sources` | 脱敏后的来源版本 |
| `GET` | `/api/drafts/{id}/history` | 版本快照摘要 |
| `GET` | `/api/drafts/{id}/history/{version}` | 脱敏后的版本快照 |
| `GET` | `/api/drafts/{id}/prefill?page={page}` | 本地 mock 预填候选 |
| `POST` | `/api/drafts/{id}/submit` | 幂等提交 `{actor, idempotencyKey, simulateFailure}` |
| `GET` | `/api/drafts/{id}/approval` | 查询审批状态 |
| `POST` | `/api/drafts/{id}/approval/decision` | 本地模拟审批决定 |

保存示例：

```json
{
  "page": "identity",
  "actor": "alice",
  "fields": {
    "email": {
      "value": "alice@example.local",
      "baseRevision": 0
    }
  },
  "confirm": {}
}
```

## JSON 存储

数据目录使用 `0700` 目录和 `0600` 文件；写入采用同目录临时文件、`fsync` 和原子重命名。

```text
data/
  drafts/{draftId}.json
  sources/{draftId}.json
  snapshots/{draftId}/{version}.json
  approvals/{approvalId}.json
```

审批记录使用独占创建作为最后一道去重保障；服务内再以草稿锁和持久化状态串联 `submitting`、`failed`、`pending_approval` 与幂等键。

这是本地演示服务，没有身份认证。生产环境应在反向代理或应用层增加真实登录、授权、审计和加密存储。
