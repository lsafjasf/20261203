# 20261203

Repository initialized for 20261203.

## CSV 字段元数据服务

Go 标准库实现的 CSV 字段说明管理服务（无第三方依赖），编辑页为原生 HTML/JavaScript。

### 功能

- **自动推断**：上传 CSV 后结合样例值识别字段类型（string/int/float/bool/date）、单位（表头命名与值后缀）、主键（唯一性+命名提示）与敏感语义（邮箱/手机号/身份证/银行卡等）
- **人工优先**：编辑并保存字段说明即人工确认并锁定；自动推断永不覆盖已锁定字段，批量重跑（`POST /api/datasets/{id}/reinfer`）只更新未锁定字段
- **低置信标记**：置信度低于 0.6 的语义由本地 mock 标记（`source=mock`, `lowConfidence=true`）
- **版本映射**：字段重命名/类型迁移生成新版本映射，自动找出受影响资产并同步其引用；校验失败记录 `failed` 映射且不改动数据
- **回退**：`POST /api/datasets/{id}/mappings/{mid}/rollback` 恢复字段快照与资产引用
- **持久化**：人工说明、字段元数据、映射历史、版本快照、资产全部写入 `data/state.json`（原子替换）

### 运行

```sh
go build -o csvmeta .
DATA_DIR=data ADDR=:8080 ./csvmeta
# 打开 http://localhost:8080
```

### API 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/datasets?name=xxx` | 上传 CSV 原文并自动推断 |
| GET | `/api/datasets` / `/api/datasets/{id}` | 列表 / 详情 |
| PUT | `/api/datasets/{id}/fields/{name}` | 人工编辑并锁定字段 |
| POST | `/api/datasets/{id}/reinfer` | 批量重跑（仅未锁定字段） |
| POST | `/api/datasets/{id}/mappings` | 应用重命名/类型迁移 |
| GET | `/api/datasets/{id}/mappings` | 映射历史 |
| POST | `/api/datasets/{id}/mappings/{mid}/rollback` | 回退映射 |
| GET/POST | `/api/assets` | 下游资产查询 / 注册 |
