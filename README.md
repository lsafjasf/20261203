# 20261203

Repository initialized for 20261203.

## 接口文档服务

Go 标准库实现的接口文档系统，预览页为原生 HTML/JavaScript，全部状态写入 `data/*.json`。

```bash
go build -o apidocs . && PORT=18234 ./apidocs
# 打开 http://localhost:18234/
```

- 路由绑定 Schema 源版本与登记调用方（`POST /api/routes`）
- 生成前逐字段校验示例与响应结构（`POST /api/routes/{id}/validate`）
- 字段删除或状态码变化后，仅标出失效示例与受影响调用方（`POST /api/routes/{id}/schema`、`GET /api/impact`）
- 人工修订不被全量重生成覆盖（`PUT /api/overrides`）
- 参数说明与建议由本地 mock 提供（`GET /api/mock/hint`）
- 文档回滚恢复当时版本（`POST /api/routes/{id}/rollback`）
