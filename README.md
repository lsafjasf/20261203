# 20261203

Repository initialized for 20261203.

## 促销规则员工说明系统

Go 1.24 纯标准库服务 + 原生 HTML/JavaScript 员工说明页，状态全部落盘为 JSON 文件。

### 运行

```sh
go run .                # 默认 :8080，数据写入 ./data
ADDR=:9000 DATA_DIR=/tmp/promo go run .
```

打开 http://localhost:8080 即为员工说明页；首次启动会写入演示数据。

### 测试

```sh
go test ./...
```

### 结构

- `main.go` 入口与演示种子数据；`handlers.go` HTTP API
- `service.go` 业务操作：重算、停用标记、改期标记、撤销恢复、人工修改、例外
- `explain.go` 说明计算（叠加优先级 × 地域 × 生效期）与重叠冲突分组
- `mock.go` 本地 mock：优惠示例与例外解释；`store.go` JSON 文件持久化
- `static/` 员工说明页（原生 HTML/JS）；`data/` 运行期生成的 JSON 文件

### 行为约定

- 规则停用或生效期变化：只把该规则的说明标记为「受影响」，不删除不重写
- 重算只更新启用规则的说明；员工人工修改（manualEdit）永不被覆盖
- 撤销规则变更：恢复规则旧状态，并把说明恢复到变化前的历史版本
- 地域与生效期均重叠的启用规则按地区分组，在页面顶部并列展示
