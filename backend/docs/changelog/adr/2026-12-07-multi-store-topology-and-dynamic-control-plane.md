# ADR: 多库存储拓扑与无状态集群动态配置控制面

Status: implemented

> 后续演进见 [2026-12-08-stalwart-zero-config-dynamic-datastore.md](2026-12-08-stalwart-zero-config-dynamic-datastore.md)：`system/docstore` 与 `system/sqlstore` 已统一收口至引擎无关的 `system/datastore` + 三路对等可插拔驱动（`integrations/datastore_{sqlite,postgres,mongo}`）。

[← 架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

原后端采用单 MongoDB 共享库模型，系统配置、异步任务、安全审计与全部业务域共用同一 `system/database` 宿主与连接池，存在四类结构性瓶颈：

1. **存储命名主权倒置**：MongoDB 宿主直接占据 `extensions/system/database`、`database.connection@1`、`database.setup@1`、`transaction.within@1` 与 `storage.write-readiness@1` 等通用语义命名，阻碍关系型与异构多引擎平等接入。
2. **控制面与业务库强耦合**：动态控制台配置与特性开关存储在业务域 `domains/site/runtimeconfig` 的 MongoDB 集合中，业务库未配置或故障时控制面无法独立启动与演进；缺少单文件零外部依赖默认方案与跨副本无缺口同步机制。
3. **缺少按域/扩展路由的静态绑定机制**：`assemble` 与 `extcatalog` 原先仅支持单实例全局能力广播，无法将 `identity`、`community`、`video`、`library` 或单个扩展叶路由至物理隔离的数据库实例。
4. **跨业务叶隐式共享底层数据库事务**：`library/assets` 与 `identity/{accounts,invitations,profiles,rbac}` 存在断言调用方 `mongo.SessionContext` 的跨叶共享事务，一旦拆分至独立物理库即触发 `mongo.ErrWrongClient`。

## Decision

参考 Stalwart 的“静态最小引导层（Tier 0）+ 动态数据库控制面（Tier 1）+ 按角色/业务槽位路由存储引擎”模型，落盘五项核心架构变更：

1. **三层存储主权拆分（`contracts/infra/storage` + `system/storage` + `system/sqlstore` + `system/docstore`）**：
   - [`contracts/infra/storage`](../../../contracts/infra/storage/topology.go) 与 [`extensions/system/storage`](../../../extensions/system/storage/extension.json) 保持零数据库驱动 SDK 依赖，提供 `storage.topology@1`、`config.local-policy@1` 与聚合 `storage.probes@1` 的 `storage.write-readiness@1`。
   - 原 `system/database` 与 `internal/dbconn` 退位为文档型宿主 `extensions/system/docstore`（`internal/docconn`，后续由 `system/datastore` + `integrations/datastore_mongo` 取代）。
   - 新增关系型宿主 `extensions/system/sqlstore`（`internal/sqlconn`，后续由 `system/datastore` + `integrations/datastore_{sqlite,postgres}` 取代）。
2. **作用域化静态 SPI 派发与多池复用**：
   - 扩展 `spi.ConsumerScope`、`Capability.Scoped` 与 `Contribution.ScopedMethod`，由 `extcatalog` 在编译期静态生成每个消费单元的 `ConsumerScope{UnitID, ManifestID, Group}` 注入。
   - `docstore` 与 `sqlstore` 的池注册表按 `extensions[manifestID] -> groups[group] -> default` 层级路由至物理 `[store.<id>]`，并在相同集群 URI/TLS 下复用底层客户端连接，同时对每个扩展施加独立的事务所有者防火墙（`transaction.ErrCrossOwnerTransaction`）。
3. **象限 0 独立控制面与无状态集群同步（`system/controlconfig` + `contracts/infra/runtimecfg`）**：
   - 新增 [`extensions/system/controlconfig`](../../../extensions/system/controlconfig/extension.json)，默认零外部依赖打开本地 SQLite（`./data/control.db`），集群模式支持 PostgreSQL（事务内 `pg_notify` + 独立 `LISTEN`）或专用 MongoDB（`ChangeStream`），并在 `CLUSTER_MODE=stateless_ha` 下对 `embedded_local` 控制库/队列库 fail-closed。
   - 采用单调自增 `change_seq` 变更日志 + 实时推送唤醒（PG `LISTEN/NOTIFY`、Mongo `ChangeStream`、可选 `integrations.pubsub.controlconfig-wakeup`）+ 断线水位追赶（`change_seq > appliedSeq`）+ 周期反熵对账，配合 `runtimecfg.Snapshot[T]`（`atomic.Pointer`）实现热路径零锁 O(1) 读取。
   - 敏感配置字段采用 AES-256-GCM 信封加密（绑定 `namespace/field` AAD），`local-keys` 锁定键禁止经 Console 修改。
   - `domains/site/runtimeconfig` 重构为纯 Console HTTP 门面（零数据库依赖），新增 `GET /api/v1/admin/runtime-config/topology` 与 `POST /api/v1/admin/runtime-config/reload`，并支持乐观锁 `expectedVersion` 与 `409` 冲突码。
4. **核心系统叶多引擎化与跨叶事务彻底解耦**：
   - [`system/jobs`](../../../extensions/system/jobs/extension.json) 与 [`system/auditstore`](../../../extensions/system/auditstore/extension.json) 支持 SQLite / PostgreSQL / MongoDB 多引擎，核心控制面 + 队列 + 审计可在零 MongoDB 的纯 SQL 选集下完整装配运行。
   - 解除 `library/assets`（`Attach`/`Mark`/`Detach` 独立幂等写 + 孤儿回收）与 `identity/{accounts,invitations,profiles,rbac}`（账号注册 3 步补偿 Saga、邀请发码独立锁集合、RBAC 角色无跨叶事务赋权）的全部跨叶共享数据库事务。
5. **纯 Go 零 CGO 依赖与负向对照架构守卫**：
   - 引入 3 个纯 Go、零 CGO、宽松 SPDX 许可库：`github.com/pelletier/go-toml/v2`（MIT）、`modernc.org/sqlite`（BSD-3-Clause）、`github.com/jackc/pgx/v5`（MIT）。
   - 新增 [`tests/arch/storage_sovereignty_test.go`](../../../tests/arch/storage_sovereignty_test.go) 永久锁定：`system/storage` 零驱动依赖、引擎宿主不得侵占 `storage.*`/`database.*`、已解耦跨叶接口禁止回流 `SessionFromContext`、纯 SQL 核心控制面零 MongoDB 可独立装配。

## Alternatives considered

- **在 `system/database` 内继续扩展 SQLite/PostgreSQL 分支**：否决。会持续混淆引擎无关编排与具体驱动池职责，导致轻量或纯 SQL 选集被迫链接 MongoDB 驱动。
- **跨物理库引入两阶段提交（2PC）**：否决。跨异构存储与跨副本网络引入高延迟与协调者单点故障；单叶本地原子事务 + 补偿 Saga + 持久异步任务与幂等对账更符合微内核单叶自治原则。

## Consequences

- **正向收益**：单机开发与独立控制面实现 SQLite 零外部依赖开箱即用；业务域与系统角色可按需独立拆库与异构混部；多副本无状态集群具备实时唤醒 + 水位无缺口追赶 + 反熵兜底的动态配置热生效能力；核心架构不变量均由编译期静态生成与 AST 守卫永久锁死。
- **权衡与约束**：注册流程转为补偿 Saga 后，失败尝试分配的 `sequence-values` UID 不再回退（保持单调递增允许空洞）；启用 `CLUSTER_MODE=stateless_ha` 时运维须显式将 `storage.config` 与 `storage.jobs` 绑定至网络共享库（PostgreSQL 或独立 MongoDB）。
