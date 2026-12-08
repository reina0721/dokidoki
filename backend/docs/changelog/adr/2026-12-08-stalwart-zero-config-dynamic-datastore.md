# ADR: 零配置启动、动态基础设施控制面与引擎无关多存储架构

Status: implemented

[← 架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

在阶段九的多库拓扑方案落地后，后端虽已剥离 `system/database` 命名并建立 `system/controlconfig`，但仍存在四类根本局限：

1. **业务持久层未真正引擎无关**：全部 64 个业务扩展叶的 `internal/store/` 与 `internal/maintenance/` 仍直接导入 `go.mongodb.org/mongo-driver/v2` 与 `bson`，无法在移除 MongoDB 后直接运行于 SQLite 或 PostgreSQL。
2. **启动期强依赖外部数据库且动态控制面锁定基础设施**：`DefaultLocalKeyPatterns()` 默认锁定 `store.*` 与 `storage.*`，基础设施连接无法从 Console 管理后台动态增删、连通性探测、按域重绑与运行期热切换。
3. **缺少存量数据跨物理库/跨引擎在线迁移闭环**：将业务域从单机 SQLite 迁往独立 PostgreSQL/MongoDB 或在异构引擎间混部时缺少内置校验与切流机制。
4. **单机零配置与无状态集群约束边界未贯穿全站集成**：外部集成（缓存、对象存储、搜索、消息背板、邮件、人机验证等）尚未全部保证空环境变量零配置可启动及通过 `runtimecfg` 热更新，跨域最终一致协同缺乏统一的事务发件箱原语。

## Decision

全面转向“零外部依赖启动 + Console 后台动态编排基础设施 + 引擎无关结构化存储抽象 + 单域本地事务与事务发件箱 + 无状态多副本集群”架构：

1. **引擎无关结构化持久契约（`contracts/infra/datastore`）与动态协调宿主（`system/datastore`）**：
   - 新增纯标准库契约 [`contracts/infra/datastore`](../../../contracts/infra/datastore/datastore.go)，提供 `Store`、`Collection`、`SchemaSpec`、`Filter`、`Mutation`、`BulkOp`、`GroupQuery` 与规范 `store:"..."` 结构体编解码。
   - 删除 `extensions/system/docstore`、`extensions/system/sqlstore`、`extensions/internal/docconn` 与 `extensions/internal/sqlconn`，由零驱动的 [`extensions/system/datastore`](../../../extensions/system/datastore/extension.json) 统一承担作用域路由、带引用计数排空的 `EpochPool` 运行期热切换、在线跨引擎 `DataMigrator`（全量拷贝 → 短写冻结 → 增量补齐与 SHA-256 校验 → 原子切流）及引擎无关 `maintenance.repair-runner@1`。
2. **三路对等可插拔存储驱动与零 Mongo 全功能选集（`serverlite`）**：
   - 新增 [`integrations/datastore_sqlite`](../../../extensions/integrations/datastore_sqlite/extension.json)（纯 Go `modernc.org/sqlite`，WAL）、[`integrations/datastore_postgres`](../../../extensions/integrations/datastore_postgres/extension.json)（纯 Go `pgx/v5`，JSONB + 表达式/GIN 索引）与 [`integrations/datastore_mongo`](../../../extensions/integrations/datastore_mongo/extension.json)（原生驱动 + `controlconfig.backends@1` 集群后端插件）。
   - 将全部 64 个业务扩展叶、`system/jobs` 与 `system/auditstore` 100% 迁移至 `datastore.store@1` / `datastore.schemas@1`。
   - 新增 [`extensions/catalog/serverlite`](../../../extensions/catalog/serverlite/profile.json)，包含全部 64 个业务域与 Console，不选入 `datastore_mongo`，并由 [`tests/arch/storage_sovereignty_test.go`](../../../tests/arch/storage_sovereignty_test.go) 永久锁死 `serverlite` 依赖闭包零 `mongo-driver` 及业务域/平台层零数据库与中间件 SDK。
3. **零配置隔离默认与 Console 动态基础设施控制面**：
   - 空环境变量启动自动在 `DATA_DIR`（默认 `./data`）生成四份物理隔离的 SQLite 文件（`control.db`、`data.db`、`jobs.db`、`audit.db`）、`0600` 权限静态主密钥（`master.key`）及本地对象目录（`blobs/`），配合内存缓存/消息背板与内置检索引擎即可运行全站 100% 业务与 Console。
   - `DefaultLocalKeyPatterns()` 收窄至仅锁定 Tier-0 引导键（`bootstrap.config_store.*`、`bootstrap.master_key`、`bootstrap.cluster_mode`），全面解锁 `store.*`、`storage.*` 与 19 路外部集成动态配置。
   - `system/storage` 扩展动态路由器 `DynamicRouter`、拓扑持久化同步（`system.storage.sync`）与 `storage.manager@1`；`domains/site/runtimeconfig` 提供 `/stores/probe`、`/stores/{storeId}`、`/bindings` 与 `/migrations*` 管理接口，凭据采用 AES-256-GCM 静态加密并在响应中脱敏。
4. **单域本地事务红线、事务发件箱与无状态多副本集群防护**：
   - 新增 [`contracts/infra/eventbus`](../../../contracts/infra/eventbus/eventbus.go) 与 [`extensions/system/eventbus`](../../../extensions/system/eventbus/extension.json)，基于生产者本地事务发件箱 `_outbox_events` 与消费者幂等去重表 `_inbox_processed` 提供跨域最终一致事件投递。
   - `CLUSTER_MODE=stateless_ha` 在启动期与 Console 动态修改期全量覆盖所有角色、域组与扩展槽位，fail-closed 拒绝任意 `embedded_local` 存储绑定，并禁止省略显式 `CONFIG_MASTER_KEY`。

## Alternatives considered

- **保留 `docstore` 与 `sqlstore` 并行并让业务域手写双套仓储**：否决。64 个业务域维护 128 套仓储实现成本与行为漂移风险过高，且无法实现统一跨引擎在线迁移。
- **使用第三方 ORM（如 GORM/Ent）统一抽象关系与文档数据库**：否决。ORM 无法以一致语义覆盖 MongoDB 文档模型与动态索引协议，且引入非必要外部依赖与运行时反射开销；基于语义化 `datastore` 契约的薄驱动适配保持零多余依赖与完全可控的事务/查询语义。

## Consequences

- **正向收益**：单二进制零配置即可在纯 SQLite 上跑通全部 64 业务域与 Console；业务代码 100% 与底层数据库/中间件解耦，可按角色与业务域自由混搭 SQLite、PostgreSQL、MongoDB、Redis、NATS、S3 与外部搜索并在运行期无停机热切与在线迁移；无状态集群配置同步与脑裂防护由编译期守卫与端到端测试永久锁定。
- **权衡与约束**：单文件 SQLite 写路径受单写者锁串行化约束，跨域回调必须位于本地 `WithinTx` 之外并通过发件箱或补偿回滚衔接；高并发多副本生产环境须切换 `CLUSTER_MODE=stateless_ha` 并经 Console 或引导配置绑定网络共享数据库（PostgreSQL / MongoDB）与共享缓存/背板。
