# ADR: 自治存储池、远端控制库引导信标、混合列投影、动态配额与数据生命周期治理

Status: implemented

[← 零配置启动、动态基础设施控制面与引擎无关多存储架构](2026-12-08-stalwart-zero-config-dynamic-datastore.md) · [架构演进与决策记录](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

在上一阶段引擎无关多存储拓扑基础上，实际跨环境部署、大文件直传与多副本集群治理仍存在六项结构性限制：

1. **控制面配置库锁定本地**：首次初始化向导与管理控制台无法将 `config` 控制库直接切往远端 PostgreSQL 或 MongoDB，且切换后其余 10 个独立后端交付进程缺乏共享引导锚点自动汇聚到新控制库；静态加密依赖单密钥 `master.key`，不支持在线无停机密钥轮换。
2. **单节点存储绑定与重复代际锁**：七路动态基础设施宿主各自维护私有代际切换锁，逻辑角色仅能绑定单一物理节点，缺少主从读写分离（含写后主库因果粘滞）、慢副本自动摘除与对象存储冷热分层/迁移兜底双读池。
3. **纯 JSON 文档列与内存易失检索**：SQLite 与 PostgreSQL 驱动完全依赖单 `_doc` JSON/JSONB 列与表达式索引，高频标量索引未物化为原生类型列；内置检索引擎（`searchindex`/`videosearch`）采用无界内存字典，重启后索引丢失且无容量淘汰。
4. **缓存、上传与后台轮询阈值硬编码**：缓存容量、35 类上传用途文件上限、JSON 请求体限制与 `250ms` 固定发件箱轮询散落在代码常量中，无法按用户身份分档热调优，空闲时对远端数据库产生无效轮询。
5. **串行多跳网络放大**：二级缓存同步写放大、分片上传逐片预签名往返、衍生图串行上传及动态/视频详情跨叶串行水合在跨机房网络下累加尾延迟。
6. **缺乏一致性备份、集群迁移护栏、脱敏克隆与在线数据诊断**：`stateless_ha` 模式一刀切禁止在线迁移，缺少跨控制库/业务库/对象存储的一致性快照、沙盒脱敏克隆与强制遮蔽敏感字段的只读数据检视能力。

## Decision

在保持 `kernel/` 纯标准库零侵入与全部业务域零数据库 SDK 依赖的前提下，落地以下架构演进：

1. **远端控制库热迁移、共享引导信标与多密钥环（[`system/controlconfig`](../../../extensions/system/controlconfig/extension.go) + [`system/storage`](../../../extensions/system/storage/extension.go)）**：
   - 解锁首次初始化向导（`POST /api/v1/setup/topology`）与高安控制台（`POST /api/v1/admin/runtime-config/control-store/migrate`）对 `config` 控制库的远端切换；切换时先将全量命名空间修订、加密凭据与功能开关完整复制到目标 PostgreSQL / MongoDB 并校验一致，再原子写入 `0600` `<DATA_DIR>/bootstrap.json` 引导信标，供全部 11 个后端二进制进程启动与重连时自动收敛。
   - 本地对象存储签名密钥持久化至 `0600` `<root>/.signing.key`；控制面静态加密升级为 `keyring.json` 多密钥信封环，支持高安接口（`POST /api/v1/admin/runtime-config/keyring/rotate`）在线零停机轮换主密钥并重加密已保存的敏感命名空间。
2. **统一 `EpochPool[T]` 与四层自治存储池（[`contracts/infra/pool`](../../../contracts/infra/pool/epoch.go) + [`contracts/infra/storage`](../../../contracts/infra/storage/governance.go)）**：
   - 将 `system/datastore`、`objectstorage`、`cachestore`、`ratestore`、`pubsub`、`searchindex`、`videosearch` 七路动态宿主统一收敛至泛型引用计数代际池 `contracts/infra/pool`；新增独立逻辑角色 `ratelimit`（未显式绑定时回退 `cache`），并将 Redis 限流脚本升级为基于服务端 `TIME` 的单键滑动窗口加权计数，`cachestore` 进程内驱动替换为 `otter/v2` W-TinyLFU。
   - 在 `Stores` 与 `Bindings` 之间引入自治存储池 `StoragePool`：结构化数据池支持 `Primary + ReadReplicas + Standbys`、写后 2 秒主库因果粘滞、EWMA 延迟/错误率评分与连续故障自动摘除（Cordon）回退主库；对象存储池支持 `ColdStoreID` 冷归档回退读与 `FallbackReadStoreID` 迁移期双读懒回填。
3. **混合列投影存储与崩溃安全内置检索（[`datastore_sqlite`](../../../extensions/integrations/datastore_sqlite/extension.go) + [`datastore_postgres`](../../../extensions/integrations/datastore_postgres/extension.go) + [`searchindex`](../../../extensions/integrations/searchindex/extension.go) + [`videosearch`](../../../extensions/integrations/videosearch/extension.go)）**：
   - SQLite 与 PostgreSQL 驱动根据声明式 `IndexSpec` 自动将单段标量索引字段投影为 `_p_<col>` 原生物理列并建立原生 B-Tree 索引，启动与建表期自动执行 `ALTER TABLE ADD COLUMN` 与存量回填，查询条件优先下推至物理投影列；SQLite 驱动启用 `busy_timeout=10000` 并通过 `VACUUM INTO` 实现 `OnlineSnapshotter`。
   - 内置检索引擎升级为 `<DATA_DIR>/search` 下的快照（`*.snap.json`）+ 追加日志（`*.journal.jsonl`）持久化倒排索引，具备容量上限淘汰与在线切换引擎后台回填能力。
4. **运行时动态配额中心与反串行加速（[`contracts/infra/quota`](../../../contracts/infra/quota/policy.go) + [`platform/cachecoord`](../../../extensions/platform/cachecoord/extension.go) + [`library/mediaedge`](../../../extensions/domains/library/mediaedge/extension.go)）**：
   - 新增 `system.cache.policy`、`platform.upload.policy`（含 `member`/`creator`/`vip`/`admin` 四档身份 × 35 类用途配额与 MIME 矩阵，对外暴露 `GET /api/v1/media/upload-policy` 及滑动空闲流超时）与 `system.async.policy`（事务发件箱空闲指数退避轮询、任务保留期与审计日志 `.jsonl.zst` 冷归档）。
   - `platform/cachecoord` 采用有界异步队列回填远端 L2、连续失败自动旁路熔断与单往返并发 `DEL+PUBLISH`；`mediaedge` 新增单次最多 500 片的批量分片预签名（`POST /api/v1/media/multipart-uploads/{uploadId}/parts/batch`），前端 `@dokidoki/api-sdk` 提供配额预检并发分片上传器；衍生图上传与 `feed`/`videos` 跨域只读水合改为 `errgroup` 有界并发扇出。
5. **全景备份、`stateless_ha` 分布式租约迁移、三档脱敏克隆与高安只读数据诊断（[`domains/site/runtimeconfig`](../../../extensions/domains/site/runtimeconfig/extension.go) + [`frontend/layers/domains/site`](../../../../frontend/layers/domains/site/app/pages/site/storage-topology.vue)）**：
   - 全景备份一次性归档控制面配置、各持久化库快照/`.jsonl.zst` 流与内容寻址增量对象文件，生成 SHA-256 清单并支持沙盒恢复校验与 `systemupdate` 升级前自动备份钩子。
   - `stateless_ha` 在线迁移通过 `system.migrations` CAS 分布式互斥租约协调单节点执行，支持 `golang.org/x/time/rate` 带宽限速、暂停/续传/取消、切流前影子抽检与切流后 10 分钟一键回退。
   - 提供 `skeleton`/`sliced`/`full` 三档环境克隆（禁止覆盖线上活跃节点、流式匿名化 PII 字段并自动隔离 SMTP/Webhook/Push/支付副作用）及强制 `RequireBearerOnly` 与服务端递归 `[REDACTED]` 脱敏的只读数据诊断器，前后端管理工作台与 5 语种词条全量同步。

## Alternatives considered

- **要求运维手工修改 11 个进程的环境变量才能切换远端控制库**：否决。多进程部署与首次初始化向导需要零重启、零手工同步环境变量的一致收敛能力；加密 `bootstrap.json` 信标同时兼容显式 `CONTROL_STORE_*` 覆盖。
- **把复杂查询拆回按业务手写 SQL 表而放弃统一 `datastore` 契约**：否决。手写方言 SQL 会破坏 64 个业务域对 SQLite / PostgreSQL / MongoDB 的零代码切换能力；基于 `IndexSpec` 自动生成 `_p_*` 物理投影列在不泄露任何厂商细节的前提下获得原生类型 B-Tree 性能。
- **在控制台开放可执行原始 SQL / Shell 查询的数据库终端**：否决。任意查询终端存在高危写破坏与凭据泄露风险；有界、严格只读且在服务端强制递归遮蔽敏感字段的数据诊断器既满足线上排障，又守住最小权限边界。

## Consequences

- **正向收益**：首次向导与运行期控制台均可直连或热迁远端控制库，支持主从读写分离、冷热分层、无硬编码动态配额治理、全景快照恢复、高可用在线迁移与安全沙盒克隆。
- **持续约束与守卫**：
  - [`storage_sovereignty_test.go`](../../../tests/arch/storage_sovereignty_test.go) 持续核验七路动态宿主统一依赖 `contracts/infra/pool`、`system/{storage,datastore,eventbus,jobs,auditstore}` 零数据库驱动依赖，以及 `DefaultLocalKeyPatterns` 不锁死动态配额与备份命名空间；
  - [`site.test.ts`](../../../../frontend/layers/domains/site/tests/site.test.ts) 与 [`runtime-config-catalog.test.ts`](../../../../frontend/layers/domains/site/tests/runtime-config-catalog.test.ts) 持续校验前端 75 条管理路由接线、16 条高安路由守卫及全量运行时配置命名空间的五语种完备性。

---

[← 零配置启动、动态基础设施控制面与引擎无关多存储架构](2026-12-08-stalwart-zero-config-dynamic-datastore.md) · [架构演进与决策记录](../architecture-evolution.md) · [文档中心](../../README.md)
