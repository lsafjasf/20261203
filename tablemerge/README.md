# 表连接合并预览（Go 1.24 标准库）

纯 Go 标准库（`net/http`、`encoding/json`、`embed` 等，无第三方依赖）实现的
表连接建议与合并预览工具，前端为原生 HTML/CSS/JavaScript。

## 运行

```bash
go run . -addr :8080 -data data
# 浏览器打开 http://localhost:8080
```

## 能力对照

- 连接建议展示：键唯一性（总行数、NULL 键、不同键数、重复组、最大扇出）、
  主键候选推断的关系（1:1 / 1:N / N:1 / N:M）及关系冲突、四种连接类型的
  记录丢失百分比与风险提示。
- 本地 mock：`internal/mock` 内置 `customers` 与 `orders`，含主键候选、
  非唯一连接键、NULL 键、未匹配行、同名列；主键候选与关系判断全部本地计算。
- 字段映射：同名列保留两侧字段并加表名前缀（`customers_created_at`、
  `orders_created_at`）；修改连接键后重算预览，已确认（confirmed）的映射与
  转换（none/upper/lower）不会被覆盖。
- 合并前锁定：快照两侧表结构版本与行标识（单列主键直接取主键值，否则取
  内容哈希），漂移后合并返回 409。
- 合并检查：检测连接后记录丢失、键扇出造成的重复组、同名字段覆盖风险。
- 整批回滚：合并前在 JSON 中保存回滚点（旧数据集快照），回滚为一次性整批操作，
  回滚点消费后再次回滚会被拒绝。
- 持久化：字段映射/配置/锁写入 `data/join_configs.json`，合并数据与回滚点
  写入 `data/merged_data.json`，均为原子写（临时文件 + rename）。

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/tables` | 两张 mock 表及元数据 |
| POST | `/api/suggestions` | 键唯一性、关系与丢失风险 |
| POST | `/api/configs` | 创建配置（确定性 ID，含默认双侧映射） |
| GET | `/api/configs` / `/api/configs/{id}` | 配置查询 |
| PUT | `/api/configs/{id}` | 改键/改类型/改映射并重算预览 |
| GET | `/api/configs/{id}/preview` | 当前预览 |
| POST | `/api/configs/{id}/lock` | 锁定表结构版本与行标识 |
| POST | `/api/configs/{id}/merge` | 校验锁后合并并生成回滚点 |
| GET | `/api/merged` | 当前合并数据集 |
| POST | `/api/rollback` | 整批回滚 |
| POST | `/api/dev/drift/{table}` | 演示用：制造表结构漂移 |

## 测试

```bash
go test ./...
```

覆盖键统计、关系冲突、四种连接丢失/扇出、双侧重名映射、确认转换保护、
锁校验、漂移拒绝合并与回滚链路。
