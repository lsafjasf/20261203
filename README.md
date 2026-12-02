# 20261203

## 资料推荐阅读清单服务

纯 Go 1.24 标准库实现（`net/http`、`encoding/json`、`embed`、`crypto/rand`），
无任何第三方依赖。推荐入口由服务端统一过滤失效资源，阅读清单页为原生
HTML/JavaScript；忽略理由、固定项与依据快照全部写入本地 JSON 文件，
文章、模板和联系人候选由本地 mock 返回，不发起外部网络调用。

### 运行

```bash
go run ./cmd/readinglist -addr :8080 -data data
```

首次启动自动写入本地 mock 资料池、两个演示项目与初始推荐，
浏览器打开 `http://localhost:8080/` 即可使用阅读清单页。

### 四类推荐约束

每条候选在 `internal/service/engine.go` 中依次接受以下约束评估，
判定明细冻结进依据快照（`EvidenceSnapshot`），之后不随资源变化改写：

- 任务目标：资料目标必须与项目目标有交集，否则记 `no_goal_match`。
- 权限：资料要求的每一项权限都必须在项目角色的授权并集中，撤销即失权，
  记 `permission_denied`。
- 资源版本：资料版本与最低兼容版本都要适配项目上下文版本，
  语义化版本按数值段比较（`1.10` 不小于 `1.2`），记 `version_too_new`。
- 项目状态：暂停/归档项目撤下全部自动推荐，记 `project_paused`/
  `project_archived`；`archived`/`deleted` 资料由服务端过滤，记
  `resource_invalid`。

### 关键行为

- 即时撤下：权限撤销或项目切换在同一个写事务内触发重算，
  命中新约束的推荐当场撤下，变更记录写入 JSON。
- 增量重算：新增资料走 `scope=resource` 分支，只为该资料生成/评估条目，
  其他条目进入 `kept` 列表且完全不重算。
- 固定项保护：固定（`pinned`）条目不能被自动移除，失权/失效时保留在架并
  标注约束原因，依据快照保持冻结；固定项也不能直接忽略。
- 忽略留痕：忽略必须填写理由，条目撤下并记录 `dismissReason`、
  `dismissedAt` 与 `user_dismissed` 原因。
- 持久化：所有状态写入 `data/db.json`，临时文件 + rename 原子落盘，
  重启后固定项、忽略理由、依据快照与重算记录完整恢复。

### HTTP 接口

- `GET /api/state` 资料池、项目、推荐与重算记录的完整只读视图
- `GET /api/projects` / `GET /api/resources` 项目与本地 mock 资料池
- `POST /api/resources` 新增资料，仅重算该资料对应的受影响条目
- `GET /api/recommendations?projectId=&activeOnly=` 项目推荐清单
- `POST /api/recommendations/{id}/dismiss` 忽略并写入理由
- `POST /api/recommendations/{id}/pin` 固定/取消固定
- `POST /api/projects/{id}/revoke` 撤销角色权限并立即重算
- `POST /api/projects/{id}/status` 修改项目状态并立即重算
- `POST /api/projects/switch` 项目切换，撤下原项目推荐并重算目标项目
- `GET /api/changes` 增量重算记录（新增/重算/撤下/保留的条目 ID）

### 目录结构

```
cmd/readinglist/        程序入口
internal/domain/        领域模型、语义化版本比较与集合匹配
internal/store/         JSON 文件存储、锁与原子写入
internal/mock/          文章/模板/联系人本地候选数据源
internal/service/       约束引擎、增量重算、固定/忽略/权限/项目操作
internal/httpapi/       net/http 路由与 embed 的原生页面
internal/httpapi/web/   index.html / style.css / app.js（无框架）
```

### 测试

```bash
go test ./...
go test -race ./...
```

测试覆盖四类约束过滤、依据快照冻结、权限撤销即时撤下、固定项保护、
新增资料增量重算、忽略理由校验、项目切换与 JSON 重启恢复。
