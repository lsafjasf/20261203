# 课程编排台

面向课程编排的 Go 1.24 标准库服务与原生 HTML/JavaScript 页面。服务同时校验课程目标覆盖、学分总量、课时总量和先修关系；目标变化后只重算受影响章节，已完成章节与人工锁定项不会被新方案覆盖；循环依赖阻断发布，版本回滚恢复原依赖，练习建议与章节顺序由本地确定性 mock 生成。

项目无第三方 Go 依赖、无前端框架、无构建步骤；静态页面通过 `embed` 编入二进制。

## 运行

```sh
go run .
```

默认监听 `:8080`，JSON 数据写入 `./data`。首次启动会写入一套 6 章、4 个目标、6 个必讲模块的演示课程，并生成初始版本、课时快照和旧路径映射。

自定义端口和数据目录：

```sh
ADDR=127.0.0.1:18081 DATA_DIR=/tmp/course-orchestrator-data go run .
```

打开 `http://localhost:8080/` 即可使用编排页。

## 测试与校验

```sh
gofmt -w *.go
go vet ./...
go test ./... -count=1
go test -race ./...
```

测试覆盖种子约束、JSON 落盘与重载、目标变化增量范围、完成/锁定保护、循环阻断、回滚恢复依赖、代码改名旧路径、课时快照以及 HTTP/静态资源端到端流程。

## 需求对应

- **四项约束同时满足**：`graph.go` 的 `ValidateCourse` 检查目标覆盖、目标/章节引用、必讲模块安排、学分合计、课时合计、先修存在性、先修顺序和循环依赖；发布前返回完整 `ValidationReport`。
- **目标变化只重算受影响章节**：`AffectedClosure` 先找直接关联变化目标的章节，再沿 `先修章节 → 后续章节` 反向传播；`Service.recomputeAffectedLocked` 只调用这些章节的 mock 重算，并返回 `affectedChapterIds`、`recomputedChapterIds`、`skippedProtectedChapterIds`。
- **原生编排页**：`static/index.html`、`static/styles.css`、`static/api.js`、`static/render.js`、`static/render-chapters.js`、`static/actions.js` 全部为原生 HTML/CSS/JavaScript。
- **JSON 文件落盘**：`store.go` 将必讲模块、课时快照、旧路径、课程、目标、章节、版本、审计和重算报告分别原子写入 `DATA_DIR`。
- **保护已完成与人工锁定项**：增量重算遇到 `Completed=true` 或 `Locked=true` 时不修改章节内容和时间戳，只计入 `skippedProtectedChapterIds`；章节编辑/移动接口也返回 409，需先重新打开或解锁。
- **循环依赖阻断发布**：`DetectCycle` 使用 DFS 输出环路径；`Publish` 校验失败时返回 409 和 `cycle_detected`，不修改发布状态、不创建发布版本。
- **版本回滚恢复原依赖**：每次发布或手动建版本都会保存 `CourseSnapshot`；`RollbackVersion` 深拷贝快照并恢复章节 `prerequisiteIds`、顺序、目标和模块，同时保留当前完成/锁定状态并追加回滚版本与审计。
- **本地 mock**：`mock.go` 使用 FNV 确定性生成章节拓扑顺序和三条练习建议；同输入同输出，不访问网络，建议来源标记为 `local-mock:course-orchestrator-v1`。

## 目录结构

- `main.go`：服务入口、环境变量和启动种子。
- `model.go`：课程、目标、模块、章节、快照、版本和报告模型。
- `graph.go`：循环检测、受影响闭包和四项约束校验。
- `mock.go`：本地确定性章节顺序与练习建议。
- `store.go`：JSON 文件加载与临时文件 + rename 原子写入。
- `service.go`：状态查询、目标变化和增量重算。
- `operations.go`：目标/章节编辑、锁定、完成、移动和 mock 顺序。
- `release.go`：课程总量更新、发布、版本创建和回滚。
- `seed.go`：平衡演示课程与三类关键 JSON 种子数据。
- `handlers.go`、`handlers_actions.go`、`web.go`：HTTP API、错误映射和 embed 静态资源。
- `static/`：原生编排页。
- `*_test.go`：服务与 HTTP 测试。

## HTTP API

所有接口返回 JSON；写操作成功后通常返回最新 `state`，目标变化接口额外返回 `report`。

- `GET /api/state`：课程、目标、模块、章节、校验报告、版本、快照、旧路径、审计和最近重算报告。
- `PUT /api/course`：更新课程名称、目标学分、目标课时。
- `POST /api/objectives`：新增或更新目标；更新已有目标会触发该目标的增量重算。
- `POST /api/objectives/change`：提交课程目标集合；按新增/移除的目标计算影响闭包。
- `POST /api/objectives/recompute`：按指定目标 ID 执行增量重算。
- `POST /api/chapters`：新增章节。
- `PUT /api/chapters/{id}`：更新编码、标题、摘要、目标、模块、学分、课时和先修关系；编码变化自动写旧路径。
- `POST /api/chapters/{id}/lock`：`{"locked": true|false}` 人工锁定/解锁。
- `POST /api/chapters/{id}/complete`：`{"completed": true|false}` 标记完成/重新打开。
- `POST /api/chapters/{id}/move`：`{"direction":"up|down"}` 调整当前顺序。
- `POST /api/mock/order`：运行本地 mock 拓扑排序，更新未完成、未锁定章节的 `mockOrder` 建议；受保护章节保持不变。
- `POST /api/publish`：执行完整校验；循环或约束不满足时返回 409。
- `POST /api/versions`：保存当前编排为不可变版本。
- `POST /api/versions/{id}/rollback`：回滚到指定版本并恢复原先修依赖。
- `GET /api/legacy-paths/resolve?path=/legacy/...`：解析旧路径。
- `GET /api/files/{name}`：白名单读取落盘 JSON，例如 `chapters`、`required-modules`、`hour-snapshots`、`legacy-paths`、`versions`。

## JSON 数据文件

默认目录 `data/`（已在 `.gitignore` 忽略）：

- `course.json`：课程目标集合、目标学分/课时、发布状态和当前版本。
- `objectives.json`：课程目标目录。
- `required_modules.json`：必讲模块目录及 `required` 标记。
- `chapters.json`：章节、关联目标/模块、学分课时、先修关系、顺序、完成/锁定、mock 建议和重算元数据。
- `hour_snapshots.json`：种子、章节课时修改、目标重算和发布时的课时/学分快照。
- `legacy_paths.json`：旧路径到当前章节路径的映射；章节编码改名时追加。
- `versions.json`：完整课程快照版本链，回滚依赖这些快照。
- `audit_log.json`：关键操作审计。
- `recompute_report.json`：最近一次增量重算的影响范围和保护跳过清单。

## 手工验证示例

```sh
go run .
curl -s http://localhost:8080/api/state | jq .validation

# 制造 ch-03 <-> ch-04 循环
curl -X PUT http://localhost:8080/api/chapters/ch-03 \
  -H 'Content-Type: application/json' \
  -d '{"prerequisiteIds":["ch-02","ch-04"]}'

# 预期 409，错误码包含 cycle_detected
curl -i -X POST http://localhost:8080/api/publish

# 用初始版本 ID 回滚，恢复 ch-03 -> ch-02、ch-04 -> ch-03
curl -s http://localhost:8080/api/state | jq '.versions[0].id'
curl -X POST http://localhost:8080/api/versions/<version-id>/rollback
curl -X POST http://localhost:8080/api/publish
```

页面上可直接勾选目标并点击“应用目标变化”，查看受影响章节、保护跳过和练习建议变化；右侧面板可查看 JSON 文件、课时快照、旧路径和版本回滚。
