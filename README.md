# 规格对照台 · SPEC / DIFF

绑定**规格版本**与**比较基准**的产品说明差异工作台。后端仅使用 Go 1.24 标准库，页面为原生 HTML / CSS / JavaScript，无前端框架、无外部运行时依赖。

## 运行

```bash
go run ./cmd/server
```

打开 `http://localhost:8080`。首次启动会自动创建 `data/`，并写入以下 JSON：

- `data/baselines.json`：人工/生成基准及字段值
- `data/conflicts.json`：冲突描述
- `data/conclusions.json`：人工结论与过期状态
- `data/diffs.json`：不可变差异快照与历史
- `data/runtime.json`：当前规格与推进/回滚事件

可用参数：

```bash
go run ./cmd/server -addr :9090 -mock mock/catalog.json -data data
```

## 核心规则

- 每次对比都携带 `specVersionId + baselineId + productId`，响应同时返回 `comparisonKey` 和版本绑定。
- 产品字段与差异候选来自 `mock/catalog.json`；字段归一由 Go 标准库服务执行。
- 产品字段集或比较基准的规格版本与所选规格不一致时，结果固定为 `incomparable / mixed_versions`，并拒绝写入人工结论或冲突。
- 规格推进时只过期受影响字段的结论；未改字段且证据未变的结论保持有效。
- 人工基准为 `manual + locked`。重新生成请求返回 `preserved: true`，不会覆盖现有字段。
- 规格回滚会找回目标版本的历史差异快照；旧快照保留在 `diffs.json`，也可从“旧差异”侧栏载入。

## 数据与接口

主要接口：

```text
GET  /api/bootstrap
POST /api/compare
GET  /api/history
POST /api/conclusions
POST /api/conflicts
POST /api/conflicts/{id}/resolve
PUT  /api/baselines/{id}
POST /api/baselines/{id}/regenerate
POST /api/specs/update
POST /api/specs/rollback
```

写入均先落到同目录临时文件，再原子替换目标 JSON。

## 检查

```bash
make check
```

或分别执行：

```bash
go test ./...
go vet ./...
node --check web/app.js
```

重点测试覆盖：字段归一、版本绑定、混用版本不可比、仅受影响结论过期、人工基准保护、冲突与结论落盘、回滚恢复旧差异。
