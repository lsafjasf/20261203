# 管理层简报工作台

选择指标卡与分析结论后，系统自动生成包含**目标、结果、风险、负责人、待决策事项**
五类段落的管理层简报，段落保留来源链接、可编辑、可排序、可锁定；来源过期时只
刷新受影响且未锁定的段落。

## 技术约束

- 后端仅使用 Go 1.24 标准库（`net/http`、`encoding/json`），无第三方依赖。
- 前端为原生 HTML / CSS / JavaScript，无框架、无构建步骤，见 `web/`。
- 简报、锁定状态与来源链接整体持久化到单个 JSON 文件（默认 `data/briefing.json`）。
- 风险与决策候选由本地 mock 模拟，见 `internal/models/mock.go`。

## 目录结构

```
cmd/server/            程序入口，HTTP 服务与静态文件托管
internal/models/       数据模型与本地 mock（指标、结论、风险、决策候选）
internal/store/        JSON 文件存储（互斥锁 + 临时文件原子落盘）
internal/briefing/     段落生成、依赖解析、来源过期检测与定向刷新
internal/api/          标准库 HTTP 路由与请求处理
web/                   原生前端页面（index.html / styles.css / app.js / reorder.js）
data/                  运行期 JSON 快照目录（内容已 git-ignore）
```

## 运行

```bash
go run ./cmd/server
# 可选参数：-addr :8080 -data data/briefing.json -web web
```

打开 http://localhost:8080 ，勾选左侧指标卡与分析结论，点击“生成管理层简报”。

## HTTP 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/catalog` | 本地 mock 的指标、结论、风险、决策候选 |
| POST | `/api/briefing/generate` | 按勾选的指标/结论生成五段式简报 |
| GET | `/api/briefing` | 读取当前简报，并实时计算来源过期标记 |
| PUT | `/api/briefing/sections/{id}` | 编辑标题/正文，或切换锁定状态 |
| PUT | `/api/briefing/order` | 按 id 数组重排段落顺序并落盘 |
| POST | `/api/briefing/refresh` | 模拟某来源发布新版本，定向刷新受影响段落 |

## 依赖与刷新模型

- 每个段落携带 `sources` 来源链接数组，链接记录来源类型（指标/结论/决策）、
  id、标题、URL 以及生成时刻的 `version` 快照。
- 结论依赖指标，风险/决策候选同时依赖指标与结论；生成时沿依赖图自动补全
  传递性指标，并匹配相关的风险与决策候选。
- 刷新接口先让来源版本号 +1，再找出 `sources` 中引用该来源的段落：
  - 未锁定段落按最新 mock 数据重新生成，链接版本同步更新；
  - 锁定段落原样保留（人工编辑不被覆盖），其过期链接继续标红提示；
  - 不受影响的段落完全不重写，接口返回受影响/已刷新/锁定跳过三类清单。
