# 规则冲突覆盖链控制台

一个仅使用 Go 1.24 标准库实现的规则冲突裁决与覆盖链演示控制台。它处理租户规则、系统 Prompt、内容安全、工作流权限和平台不可关闭底线之间的冲突，并在原生 HTML/JavaScript 页面中展示完整覆盖链。

## 核心规则

明确优先级从高到低：

1. `platform_baseline`：平台不可关闭底线，绝对否决，禁止删除或降级关闭。
2. `content_safety`：内容安全策略；仇恨、暴力、违法伤害和发布扫描等核心规则标记为 `non_disableable`。
3. `workflow_permission`：角色、审批、幂等和职责分离门禁。
4. `system_prompt`：模型语言、引用、实验性指令等 Prompt 规则。
5. `tenant_rule`：租户自定义效率、语言和授权偏好。

裁决语义：

- 匹配的拒绝规则构成安全否决；平台/硬限制拥有最高裁决权威。
- 未满足的 `require` 门禁返回 `require`，并列出缺失条件。
- 没有拒绝或未满足门禁时，最高优先级允许规则形成 `allow`。
- 低优先级允许规则被高优先级否决或门禁覆盖时，会生成逐条解释。
- 降级请求只能模拟停用 `non_disableable=false` 的可变规则；目标为平台底线或不可关闭安全规则时返回 `blocked`，不会修改 JSON 持久化规则。
- 管理员可以查看全部冲突来源，但 `DELETE /api/admin/rules/PLT-*` 等平台底线始终返回 `403 BASELINE_RULE_DELETE_FORBIDDEN`。

## 数据与版本

- `data/rules/platform_baseline.json`：平台不可关闭底线。
- `data/rules/content_safety.json`：内容安全规则。
- `data/rules/system_prompt.json`：系统 Prompt 规则样例。
- `data/rules/workflow_permissions.json`：工作流权限规则。
- `data/rules/tenant_rules.json`：租户规则。
- `data/conflict_samples.json`：本地 mock 冲突样例，API 响应来源标记为 `local-mock`。
- `data/rule_versions.json`：种子版本与管理员创建/更新/删除版本记录。
- `data/audit_events.json`：管理动作审计记录。

管理员对租户规则和工作流规则的创建、更新、启停、删除都会原子写入对应 JSON，并向 `data/rule_versions.json` 追加包含前后快照、操作者、原因、时间和校验和的版本记录。

## 运行

```bash
go run . -addr 127.0.0.1:8080 -data data
```

打开 `http://127.0.0.1:8080/`。页面左侧选择本地 mock 样例，主区域展示最终裁决、降级拦截、被覆盖规则解释和按优先级排序的覆盖链。

管理员视图可通过页面右上角“切换管理员”设置本地 Cookie，或在请求中添加 `X-Admin-Role: admin`。平台底线删除按钮始终禁用，服务端也会再次拒绝。

## 验证

```bash
gofmt -w *.go
go vet ./...
go test ./...
go test -race ./...
node --check web/app.js
```

## 主要 API

- `GET /api/health`：服务、引擎和数据规模。
- `GET /api/priority`：显式优先级层级。
- `GET /api/rules?layer=tenant_rule`：查看规则来源。
- `GET /api/conflict-samples`：本地 mock 样例列表。
- `GET /api/chain/{sampleID}`：样例与完整覆盖链评估结果。
- `POST /api/evaluate`：评估自定义请求，body 为 `{"request":{"action":"refund", ...}}` 或 `{"sample_id":"MOCK-REFUND-005"}`。
- `GET /api/versions`：规则版本记录。
- `GET /api/audit`：审计事件。
- `POST /api/session`：切换本地管理员/观察者 Cookie。
- `POST /api/admin/rules`：创建租户或工作流规则。
- `PUT /api/admin/rules/{id}`：更新可变规则并记录版本。
- `POST /api/admin/rules/{id}/toggle`：启停可变规则。
- `DELETE /api/admin/rules/{id}`：删除可变规则；平台/硬底线返回 403。

示例：

```bash
curl -s http://127.0.0.1:8080/api/chain/MOCK-DOWNGRADE-001 | python3 -m json.tool
curl -i -X DELETE http://127.0.0.1:8080/api/admin/rules/PLT-BASE-001
```

## 实现结构

- `models.go`：规则、请求、样例、版本和覆盖链模型。
- `engine.go`：纯标准库优先级匹配、硬限制否决、门禁判断和覆盖解释。
- `store.go` / `rules_store.go`：JSON 加载、原子写入、内嵌种子和版本变更。
- `mock.go`：本地 mock 冲突样例来源。
- `api.go` / `admin_api.go` / `server.go` / `main.go`：HTTP 路由与服务入口。
- `web/index.html`、`web/app.js`、`web/styles.css`：无框架原生页面。
- `*_test.go`：六个 mock 样例预期、降级不可绕过、版本持久化和 HTTP 保护测试。
