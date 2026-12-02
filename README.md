# 20261203

Repository initialized for 20261203.

## 实验结论文本生成器

Go 1.24 标准库后端 + 原生 HTML/JavaScript 前端，JSON 文件持久化。

### 运行

```bash
go run .   # 监听 http://localhost:8080
```

### 功能

- 读取实验组、对照组与指标结果（`data/experiments.json`）
- 校验服务：随机化、样本不足、指标口径变化（`validate.go`）
- 结论文本生成：样本不足只能标低置信（`conclusions.go`）
- 旧结论、受影响段落、回填记录写入 `data/conclusions.json` / `data/backfill_records.json`
- 数据回填只重算依赖结论；人工修改与证据保持锁定
- 风险说明与后续建议由本地 mock 返回（`mock.go`）

### API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/experiments` | 实验列表 |
| GET | `/api/experiments/{id}` | 实验详情（分组 + 指标） |
| GET | `/api/experiments/{id}/validation` | 校验报告 |
| POST | `/api/experiments/{id}/conclusions/generate` | 生成结论文本 |
| PUT | `/api/conclusions/{id}` | 人工修改并锁定 |
| POST | `/api/experiments/{id}/backfill` | 数据回填，重算依赖结论 |
| GET | `/api/conclusions?experiment_id=` | 结论列表 |
| GET | `/api/backfill-records` | 回填记录 |
| GET | `/api/mock/insight?experiment_id=&metric_id=` | 本地 mock 风险与建议 |
