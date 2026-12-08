# 引擎中立数据存储与动态存储控制台升级指南

## 变更

1. **引擎中立持久层（`system.datastore`）**：原 `extensions/system/docstore` 与 `extensions/system/sqlstore` 合并为引擎中立协调器 `extensions/system/datastore`（提供 `datastore.store@1`、`datastore.migrator@1`、`datastore.registry@1`，接收 `datastore.schemas@1` 与 `datastore.drivers@1`），由 `integrations/datastore_sqlite`、`integrations/datastore_postgres`、`integrations/datastore_mongo` 提供可插拔驱动；持久化结构体字段标签由 `bson:"..."` 统一为 `store:"..."`。
2. **系统存储与配置键收口**：`system.jobs.setup` 与 `system.jobs.sql-setup` 合并为 `system.jobs.schema`；`system.auditstore` 改为经 `datastore.store@1` 与 `system.auditstore.schema` 读写审计记录（结构化模型 `eventDocument`），移除 `system.auditstore.sink` 上的 `AUDIT_DATABASE`、`AUDIT_READER_ROLE`、`AUDIT_READER_USER` 键（`AUDIT_DATABASE` 由 `system.storage.router` 统一路由）；`system.storage.router` 与 `system.controlconfig.store` 新增 `DATA_DIR` 指定嵌入式数据目录；原 `system/docstore/internal/migrations` 检查点迁至 `system/datastore/internal/repair`，`controlconfig` MongoDB 后端迁至 `integrations/datastore_mongo/internal/ctrlbackend`。
3. **动态存储控制台接口**：`domains/site/runtimeconfig` 新增 7 个管理接口（`/api/v1/admin/runtime-config/stores/probe`、`stores/{storeId}`、`bindings`、`migrations`、`migrations/{migrationId}`），并在 `surface-lock.json` 中纳入 `runtimeSchemas` 快照保护。

## 迁移

1. **零配置嵌入式启动**：不配置 `DATABASE_URI` 时，通过 `DATA_DIR`（默认 `./data`）自动落盘 SQLite 控制面与业务库，无需额外数据库运维。
2. **存量 MongoDB 部署**：继续保留 `DATABASE_URI`、`DATABASE_NAME`（及可选 `AUDIT_DATABASE`），`system.storage.router` 自动将业务与审计角色绑定至现有 MongoDB 实例；删除不再使用的 `AUDIT_READER_ROLE` 与 `AUDIT_READER_USER` 环境变量即可。
3. **异构引擎迁移**：通过控制台 `POST /api/v1/admin/runtime-config/stores/probe` 探测目标库后，经 `PUT /stores/{storeId}` 与 `POST /migrations` 在线迁移并切换 `PUT /bindings`。

## 回切与双向兼容

1. 全部业务域文档的集合名、字段名与索引语义保持兼容，原有 MongoDB 业务库可直接回切至上一版本二进制。
2. `system.auditstore` 新写入事件包含兼容的 `_id`/`action`/`occurredAt`/`outcome` 字段；若回切至依赖旧 `AUDIT_READER_*` 角色的旧版本，在 MongoDB 中保留既有只读角色授予即可。
