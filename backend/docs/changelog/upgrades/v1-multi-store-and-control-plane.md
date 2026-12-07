# 多库存储拓扑与控制面配置升级指南

## 变更

1. **存储主权拆分**：原 `extensions/system/database` 与 `extensions/internal/dbconn` 拆分为引擎中立顶层协调器 `extensions/system/storage`（提供 `storage.topology@1`、`storage.write-readiness@1`、`config.local-policy@1`，接收 `storage.probes@1`）、文档型宿主 `extensions/system/docstore`（`extensions/internal/docconn`，提供按扩展域路由的 `docstore.connection@1`、`docstore.transactions@1` 与 `docstore.setup@1`）及关系型宿主 `extensions/system/sqlstore`（`extensions/internal/sqlconn`，支持纯 Go SQLite 与 PostgreSQL，提供 `sqlstore.connection@1`、`sqlstore.transactions@1` 与 `sqlstore.setup@1`）。
2. **控制面配置独立**：原 `domains.runtimeconfig.setup` 与 `domains.runtimeconfig.store` 迁出业务库，升格为象限 0 扩展 `extensions/system/controlconfig`（`system.controlconfig.store`），默认使用单文件 SQLite（`./data/control.db`），集群模式支持 PostgreSQL 或独立 MongoDB；`domains/site/runtimeconfig` 退化为纯 Console HTTP 门面，新增 `GET /api/v1/admin/runtime-config/topology` 与 `POST /api/v1/admin/runtime-config/reload`，并支持乐观锁 `expectedVersion` 与 `local-keys` 冲突返回 `409`。
3. **跨叶共享事务禁令**：`system/jobs` 与 `system/auditstore` 支持 SQLite / PostgreSQL / MongoDB 多引擎；跨业务域调用（`assets`、`invitations`、`profiles`、`accounts`、`rbac`）全面取消跨叶共享数据库事务，改为单叶本地原子写与补偿 Saga。

## 迁移

1. **零改动平滑启动**：继续仅配置既有 `DATABASE_URI` 与 `DATABASE_NAME` 时，`system.storage.router` 自动合成默认 `control_sqlite`（`./data/control.db`）承载控制面配置，并将全部业务文档库路由至 `main_mongo`，无需修改现有 MongoDB 业务集合。
2. **多库拆分与无状态集群**：提供 `CONFIG_FILE`（TOML/YAML/JSON）或 `STORAGE_TOPOLOGY_JSON` 声明 `[store.<id>]` 与 `[storage]` 角色/域组/扩展级绑定；多副本集群设置 `CLUSTER_MODE=stateless_ha` 并将 `storage.config`（及 `storage.jobs`）指向 PostgreSQL 或独立 MongoDB，可选配置 `CONFIG_MASTER_KEY` 加密敏感字段及 `PUBSUB_DRIVER` 加速跨节点唤醒。
3. **存量运行时配置迁移**：若旧集群已在原业务 MongoDB 写入 `runtime-config-settings` / `feature-flags`，可通过 `CONTROL_STORE_DRIVER=mongodb` 指向专用控制库，或在升级后经 Console API 重新下发配置。

## 回切与双向兼容

1. 业务文档集合（`user-auths`、`user-infos`、`videos`、`video-comments` 等）的 BSON 结构与索引定义保持 100% 兼容，单库部署可直接回切至上一版本二进制。
2. 仅控制面动态配置表（`control_settings`、`control_feature_flags`、`control_change_events`）位于独立 `storage.config` 库，不污染业务库；若需回切旧版本，停机保留原业务库中的旧 `runtime-config-*` 集合即可无缝恢复。
