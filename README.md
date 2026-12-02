# 20261203

## 评测集管理服务

纯 Go 1.24 标准库实现（`net/http`、`crypto/sha256`、`encoding/json`、`regexp`、`embed`），
无任何第三方依赖。JSON 文件维护样本、导入批次、快照版本链与撤回记录；
隐私风险检测与新样本建议由本地 mock 提供，不发起外部网络调用；覆盖率页为原生 HTML/JavaScript。

### 运行

```bash
go run ./cmd/evalset -addr :8080 -data data
```

首次启动自动写入种子数据（标签全集、训练/线上污染语料、初始样本）并锁定根快照，
浏览器打开 `http://localhost:8080/` 即可使用管理台。

### 核心能力与对应实现

- 来源、版本、去重键：导入请求强制携带 `source`/`version`；去重键为规范化文本的 SHA-256，
  固化在样本上（`internal/domain/fingerprint.go`、`internal/service/import.go`）。
- 训练污染拦截：候选样本与训练/线上语料按同一去重键比对，命中即拒绝进入测试集
  （语料见种子数据 `internal/service/seed.go`）。
- 去重：同时比对库内全部样本（含已撤回）与本批次内容，重复样本拒绝。
- 隐私风险：本地正则 mock 识别身份证、银行卡、手机号、邮箱、IPv4，响应中对命中值打码。
- 覆盖率变化与快照锁定：每次有样本采纳即记录导入前后覆盖率，并派生 `locked=true`、
  带 `parent_id` 的不可变快照，形成版本链（`internal/service/service.go`）。
- 样本撤回：标记样本失效并派生新版本快照；历史锁定快照不被改写，撤回记录显式列出
  受影响（曾包含该样本）的快照，未包含该样本的快照完全不动。
- 持久化：所有状态写入 `data/db.json`，临时文件 + rename 原子落盘，重启后版本链可恢复。

### HTTP 接口

- `GET /api/coverage` 当前有效样本的标签覆盖率视图
- `POST /api/imports` 导入样本（依次执行空内容、隐私、污染、去重检测），返回拦截明细与锁定快照
- `GET /api/samples` / `POST /api/samples/{id}/withdraw` 样本列表与撤回
- `GET /api/snapshots` / `GET /api/snapshots/{id}` 快照版本链与详情
- `GET /api/withdrawals` 撤回记录及受影响快照
- `GET /api/imports` / `GET /api/corpus` 导入批次与训练/线上语料
- `GET /api/suggestions?limit=5` 本地 mock 新样本建议
- `POST /api/privacy-scan` 本地 mock 隐私试扫

### 目录结构

```
cmd/evalset/            程序入口
internal/domain/        领域模型与去重键（SHA-256）
internal/store/         JSON 文件存储与原子写入
internal/mock/          本地隐私规则与样本建议 mock
internal/service/       导入检测、覆盖率、快照链、撤回、种子数据
internal/httpapi/       net/http 路由与 embed 的原生页面
internal/httpapi/web/   index.html / style.css / app.js（无框架）
```

### 测试

```bash
go test ./...
```
