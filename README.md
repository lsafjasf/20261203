# 制度变更影响传播服务

Go 1.24 标准库实现的制度变更影响分析服务，影响清单页为原生 HTML/JavaScript。

## 运行

```sh
go run .        # 监听 :8080，数据写入 data/*.json
```

打开 http://localhost:8080 查看影响清单页。

## 功能

- 变更沿 角色 → 流程 → 系统配置 传播，生成受影响资产清单
- 多角色共享同一配置时只保留一份受影响资产（记录全部来源）
- 映射版本管理：新版本发布、回滚后恢复旧影响
- 映射缺失（角色未映射 / 配置为空）产生缺口并阻断发布（HTTP 409）
- 已确认例外的缺口不会被重算覆盖
- 人工检查项、不适用标记、缺口分别持久化到 JSON 文件
- 配置建议与变更来源由本地 mock 接口返回

## 主要接口

- `GET /api/state` 页面聚合数据
- `POST /api/changes` 登记变更并计算影响
- `POST /api/mappings` / `POST /api/mappings/rollback` 映射版本与回滚
- `POST /api/recalculate` 重算（保留已确认例外）
- `POST /api/manual-checks` / `POST /api/na-marks` 人工检查项 / 不适用标记
- `POST /api/gaps/confirm` 确认例外；`POST /api/release` 发布（缺口阻断）
- `GET /api/mock/change-sources` / `GET /api/mock/config-suggestions` 本地 mock
