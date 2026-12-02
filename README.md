# 查询评审服务

Go 1.24 标准库实现的查询评审服务（无第三方依赖），风险页为原生 HTML/JavaScript。

## 运行

```sh
go build -o qrsvc .
ADDR=:8080 DATA_DIR=data ./qrsvc
# 打开 http://localhost:8080
```

## 核心行为

- 创建评审时拍摄查询快照，绑定表结构版本、索引版本与影响行规模（mock 估算）。
- 表结构/索引变更时只重开绑定了该表的评审，其余评审不受影响。
- 重开后旧风险归档保留；仍存在的风险，其人工确认自动迁移并保持有效，
  已确认项不会被静默清除；已消失风险的确认标记 `stale` 随归档保留。
- 并发确认全部追加保留（含操作者），不同操作者决策不一致时双方标记冲突。
- 风险说明、执行计划、计划差异、行数估算均由本地 mock 提供，不连接真实数据库。

## 数据文件（DATA_DIR）

- `snapshots.json` 查询快照
- `reviews.json` 评审与当前风险
- `risks_archive.json` 旧风险归档
- `confirmations.json` 人工确认项（含操作者与冲突标记）
- `schema.json` 表结构/索引版本登记

## API

- `POST /api/reviews` `{sql}` 创建评审
- `GET /api/reviews` 评审列表（含风险与确认）
- `POST /api/reviews/{id}/reevaluate` 重新评估执行计划与遗漏条件
- `POST /api/risks/{id}/confirmations` `{operator, decision, note, baseVersion}` 人工确认
- `POST /api/schema-changes` `{table, kind: schema|index}` 模拟变更，返回重开的评审与计划差异
- `GET /api/risks/archived` 旧风险归档
- `GET /api/snapshots` / `GET /api/schema`

## 测试

```sh
go test ./...
```
