# TraceWatch

TraceWatch 是一个本地可运行的模型调用链可观测台。它在链路入库前自动遮盖提示词、模型输出和工具参数中的密钥、个人数据与工具凭证，并通过 HMAC-SHA256 保留跨 Span 的关联能力。排查页面使用原生 HTML/JavaScript，服务端只依赖 Go 1.24 标准库。

## 功能

- 模型调用链、Span 时间线、Token 用量与工具参数的脱敏展示。
- 自动识别 OpenAI/AWS/GitHub 密钥、Bearer/Basic/JWT、凭据赋值、邮箱、手机号、身份证、姓名与地址。
- 结构化敏感字段按键名强制遮盖，例如 `password`、`api_key`、`authorization`、`tool_credentials`、`email`。
- 脱敏值展示为 `[REDACTED:<kind>:<hash-prefix>]`；完整 HMAC-SHA256 写入 `data/hash-correlations.json`，相同原始值得到相同关联哈希。
- 服务端角色会话：`admin` 可查看全部字段，`investigator` 只能收到管理员白名单中的字段。
- 失败 Span 写入 `data/failed-spans.json`；字段白名单写入 `data/access-config.json`。
- 脱敏策略不可用时，所有链路摄取返回 `masking_configuration_error` 并停止写入；管理员页面会显示配置错误横幅。
- 异常摘要与脱敏校验由本地 mock 完成，不调用外部模型或分析服务。

## 启动

需要 Go 1.24 或更高版本。

```bash
go run .
```

默认监听 `:8080`，也可以通过环境变量指定：

```bash
HTTP_ADDR=:8080 DATA_DIR=./data go run .
```

打开 `http://localhost:8080`，使用演示账号：

- 排查员：`investigator` / `investigator123`
- 管理员：`admin` / `admin123`

首次启动会载入 6 条脱敏后的演示链路，并生成 JSON 持久化文件。

## 链路摄取

模型网关可使用服务端摄取令牌调用 `POST /api/traces`。默认令牌为 `local-ingest-token`，生产环境必须通过 `INGEST_TOKEN` 覆盖。

```bash
curl -X POST http://localhost:8080/api/traces \
  -H 'Content-Type: application/json' \
  -H 'X-Ingest-Token: local-ingest-token' \
  -d '{
    "id": "trc_demo_001",
    "name": "客户查询",
    "status": "failed",
    "model": "gpt-4.1",
    "spans": [
      {
        "id": "spn_demo_001",
        "name": "tool.crm.lookup",
        "kind": "tool",
        "status": "failed",
        "prompt": "客户：林雨，邮箱 lin.yu@example.com，api_key=sk-demo1234567890abcdef",
        "error": "tool credential expired",
        "tool": {
          "name": "crm.lookup",
          "arguments": {
            "authorization": "Bearer crm_live_secret"
          }
        }
      }
    ]
  }'
```

响应只在脱敏成功后返回 `201 Created`。任何脱敏错误都会返回 `422 Unprocessable Entity`，并且不会写入 Trace、失败 Span 或哈希关联。

## 脱敏策略

内置规则位于 `masking.go`。可选的额外规则通过 `MASK_POLICY_FILE` 加载，格式见 `config/mask-policy.example.json`：

```bash
MASK_POLICY_FILE=./config/mask-policy.json MASK_HASH_KEY='replace-with-a-long-random-key' go run .
```

如果规则正则非法、策略 JSON 损坏或规则匹配空字符串，服务会进入“仅排查、不写入”状态：

1. 链路摄取返回 `masking_configuration_error`。
2. 不创建或追加失败 Span / 哈希关联日志。
3. 管理员登录后看到红色配置错误横幅。
4. 修复策略文件后，在“访问策略”页点击“重新加载策略”。

## API

| 方法 | 路径 | 角色 | 说明 |
| --- | --- | --- | --- |
| `POST` | `/api/traces` | 管理员或摄取令牌 | 脱敏并写入调用链 |
| `GET` | `/api/traces` | 已登录 | 字段过滤后的调用链列表 |
| `GET` | `/api/traces/{id}` | 已登录 | 调用链详情与可见哈希关联 |
| `GET` | `/api/failed-spans` | 已登录 | 字段过滤后的失败 Span |
| `POST` | `/api/mock/anomaly` | 已登录 | 本地 mock 异常摘要 |
| `POST` | `/api/mock/validate` | 已登录 | 本地 mock 脱敏校验 |
| `GET` / `PUT` | `/api/admin/access` | 管理员 | 读取 / 更新字段白名单 |
| `POST` | `/api/admin/masker/reload` | 管理员 | 重新加载脱敏策略 |

所有字段授权都在服务端执行：未授权字段不会出现在 JSON 响应中，前端隐藏只是展示层配合。

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | HTTP 监听地址 |
| `DATA_DIR` | `./data` | JSON 持久化目录 |
| `ADMIN_PASSWORD` | `admin123` | 演示管理员密码 |
| `INVESTIGATOR_PASSWORD` | `investigator123` | 演示排查员密码 |
| `INGEST_TOKEN` | `local-ingest-token` | 服务端到服务端摄取令牌 |
| `MASK_HASH_KEY` | 本地演示值 | HMAC-SHA256 关联密钥，生产环境必须覆盖 |
| `MASK_POLICY_FILE` | 空 | 可选脱敏策略文件 |
| `SEED_DEMO` | `true` | 是否载入演示链路 |

## 持久化

- `data/failed-spans.json`：仅保存失败 Span 的脱敏摘要。
- `data/hash-correlations.json`：保存 HMAC 摘要、脱敏 Token、类别、字段和关联 Span，不保存原始值。
- `data/access-config.json`：管理员配置的排查员字段白名单。

所有写入均采用临时文件加原子重命名，并以 `0600` 权限保存。

## 测试

```bash
go test ./...
go vet ./...
node --check web/assets/app.js
```

测试覆盖密钥 / 个人数据 / 工具凭证遮盖、跨 Span 哈希一致性、字段级授权、JSON 持久化，以及脱敏失败时零写入。
