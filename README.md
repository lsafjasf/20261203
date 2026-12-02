# 模型网关：错误分类、重试决策与处置留痕

一个只依赖 **Go 1.24 标准库** 的模型网关示例。网关依据参数、限流、超时、安全、
上游、结构错误六类信号（外加“未知”兜底）决定**重试或停止**；分类结果与重试
安全性、请求版本绑定；错误页使用原生 HTML/JavaScript；原始错误、降级链和处置
记录全部写入本地 JSON 文件；上游状态码与异常样例由本地 mock 返回，无外部网络依赖。

## 核心约束如何落地

- **同一请求只有一个最终类别**：`Engine.finalize` 是唯一能写 `FinalCategory` 的
  位置，重试过程中每次尝试各自分类，但落库只保留一个最终类别。
- **重试安全性由服务绑定**：`internal/model/categories.go` 的 `RetrySafety` 映射是
  唯一来源，分类器在输出时直接绑定，调用方无法绕过。
- **未知或重试不安全必须人工处理**：`unknown` 以及参数/安全/结构类立即停止并写入
  `manual_queue.json`，网关不会自动重试。
- **恢复后不混用旧响应**：只有结构合法且 `request_id`、`version` 与当前请求完全
  绑定的响应才能成为最终响应；版本/标识不符的响应在降级链中标记
  `discarded_as_stale=true`，绝不写入 `final_response`。
- **原生 HTML/JavaScript 错误页**：`internal/gateway/web/` 下为无框架、无构建步骤
  的静态页面，通过 `go:embed` 打包进二进制。
- **记录写入 JSON 文件**：每个请求一份 `data/records/<request-id>.json`，人工队列
  为 `data/manual_queue.json`，写入采用临时文件 + 原子重命名。

## 分类与处置矩阵

| 类别 | 典型信号 | 重试安全性 | 网关动作 |
| --- | --- | --- | --- |
| `ok` | HTTP 200 且信封、版本绑定通过 | 可重试 | 接受为最终响应 |
| `parameter` | HTTP 400/422、请求构造失败 | 重试不安全 | 立即停止，转人工 |
| `rate_limit` | HTTP 429、带限流标记的 503 | 可重试 | 按 `Retry-After`/指数退避重试 |
| `timeout` | HTTP 504、本地/整体截止时间 | 可重试 | 重试，耗尽后转人工 |
| `security` | HTTP 401/403、TLS 握手失败 | 重试不安全 | 立即停止，转人工 |
| `upstream` | HTTP 500/502/503、连接失败 | 可重试 | 重试，耗尽后转人工 |
| `structure` | 200 但信封非法、版本或 request_id 不匹配 | 重试不安全 | 立即停止，旧响应丢弃并转人工 |
| `unknown` | 无法匹配的状态码或传输错误 | 重试不安全 | 立即停止，转人工 |

## 目录结构

```
cmd/
  mockupstream/        本地 mock 上游二进制
  gateway/             网关二进制（含嵌入的 HTML/JS 控制台）
internal/
  model/               类别、安全性绑定、请求/记录类型
  classifier/          证据 -> 单一类别 + 重试安全性
  scenarios/           异常样例目录（mock 与网关共享）
  mockupstream/        状态码、畸形报文、状态化恢复样例
  gateway/             重试引擎、JSON 存储、人工队列、HTTP 服务与静态页面
```

## 本地运行

```bash
# 终端 1：启动本地 mock 上游
go run ./cmd/mockupstream -addr 127.0.0.1:18081

# 终端 2：启动网关（记录默认写入 ./data）
go run ./cmd/gateway \
  -addr 127.0.0.1:18080 \
  -upstream http://127.0.0.1:18081 \
  -data ./data
```

浏览器打开 <http://127.0.0.1:18080/> 使用原生控制台；也可直接调用 API：

```bash
curl -s -X POST http://127.0.0.1:18080/v1/gateway/invoke \
  -H 'Content-Type: application/json' \
  -d '{"id":"demo-1","version":"v1","scenario":"recover"}'
```

`recover` 样例前两次返回 503、第三次恢复 200，可在返回的 `record` 中查看原始错误、
完整降级链以及仅来自最后一次成功调用的 `final_response`。

## 主要 HTTP 接口

- `POST /v1/gateway/invoke`：发起一次网关调用，返回最终类别、处置和完整记录
- `GET  /v1/gateway/records`：列出全部 JSON 处置记录
- `GET  /v1/gateway/records/{id}`：查看单条记录（原始错误、降级链、最终响应）
- `GET  /v1/gateway/manual`：查看人工处理队列
- `POST /v1/gateway/manual/{id}`：标记人工处理完成（body 可带 `note`）
- `GET  /v1/scenarios`：列出 mock 支持的全部异常样例及预期类别

## 测试

```bash
go test -race -count=1 ./...
```

测试覆盖分类矩阵、传输错误识别、mock 状态化恢复、重试/停止策略、版本绑定与旧
响应丢弃、JSON 落盘、人工队列以及完整 HTTP 端到端流程。
