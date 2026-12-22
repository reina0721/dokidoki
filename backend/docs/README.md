# 后端文档

[← 返回后端首页](../README.md)

## 架构（`architecture/`）

| 文档 | 内容 |
|---|---|
| [模块与发行架构](architecture/overview.md) | 三个本地 Go 模块单向依赖关系、四象限自治扩展叶职责划分、7 份静态发行 `profile` 与 6 个进程映射。 |
| [微内核与生命周期](architecture/kernel-and-lifecycle.md) | `graph` 拓扑排序与环诊断、`bind` 强类型短寿命绑定槽、`host` 状态机与 `Defer` 逆序资源回收、三类上下文边界与停机排空。 |
| [单叶自治与绑定协议](architecture/extension-autonomy.md) | Manifest Format 2（`to`/`from` 具名绑定）、能力与集合贡献槽、单叶目录结构、单元拆分条件与隔离构建检查。 |
| [数据存储与外部集成](architecture/data-and-integrations.md) | `system/storage` 动态多库路由、`system/datastore` 引擎无关存储池与在线跨引擎迁移、三路可插拔存储驱动（SQLite / PostgreSQL / MongoDB）、`system/eventbus` 事务发件箱、`system/controlconfig` 控制面及外部集成熔断隔离。 |

## 规范（`specs/`）

| 文档 | 内容 |
|---|---|
| [HTTP 协议与认证权限](specs/http-and-auth.md) | `/api/v1` 资源路由与 HTTP 方法约定、状态码与响应信封、`dokidoki_session` Cookie / Bearer / `dk_pat_` 令牌 / Argon2id、权限与合规守卫及 OpenAPI 拼装。 |
| [多语言与表达](specs/i18n-and-expression.md) | 无状态 BCP-47 语言协商（保底 `en`）、5 语种（`en`/`zh-Hans`/`zh-Hant`/`ja`/`ko`）键对齐校验、叶内轻量 `Catalog` 与 `platform/expression` 模板分工、多语言标签与按需翻译。 |
| [存储拓扑与持久契约](specs/storage-and-datastore.md) | 命名存储实例与逻辑角色映射、单机零配置四库 SQLite 隔离与无状态集群门禁、`contracts/infra/datastore` 规范标签与索引/查询语义、56 个动态配置 Schema、无停机热切换、跨引擎在线迁移及事务发件箱契约。 |
| [业务域目录](specs/domain-catalog.md) | 内外业务主键设计（`UUIDv7` + `int64`），以及 `identity`、`community`、`library`、`video`、`site`、`realtime`、`commerce` 共 63 个业务扩展叶的职责、跨叶端口与路由索引。 |
| [运行配置字典](specs/configuration.md) | Tier-0 引导配置、环境变量分组说明（服务/流式网关/TLS、存储拓扑与控制面、准入限流、安全审计、遥测、外部集成、异步队列与更新守护）及 56 个动态配置命名空间。 |

## 指南（`guides/`）

| 文档 | 内容 |
|---|---|
| [开发与测试](guides/development-and-testing.md) | 工作区准备、引擎无关业务扩展开发步骤、第三方依赖准入条件、零 Docker 纯 SQLite 快测与分层验证门禁排查。 |
| [运行维护与发布](guides/operations-and-release.md) | 六个可交付进程运行方式、持久审计与动态日志调级、运行期存储热切换与凭据轮换、监控指标排障、隔离恢复演练与多架构构建审计。 |

## 计划与清单（`plans/`）

| 文档 | 内容 |
|---|---|
| [接口收官与联调看板](plans/active-modernization.md) | 后端终验核对项，以及 `frontend`、`console` 客户端接入与接口对齐清单。 |
| [控制台架构文档](../../console/docs/README.md) | 专职管理控制台（`console/`）架构、大体量底座、Reka UI + KIRAKIRA 涟漪设计系统与架构守卫文档索引。 |
| [社区客户端架构文档](../../frontend/docs/README.md) | 社区用户端（`frontend/`）跨端分层架构、光学亚克力与双物理弹簧设计系统及契约隔离规范索引。 |
| [后端已实现功能清单](plans/backend-features-implemented.md) | `backend/` 已落地的服务端业务、商业化、风控治理、开放平台、动态多存储控制面与运维能力清单。 |
| [后端待建功能勾选池](plans/backend-features-unimplemented.md) | 后端待建能力清单（剩余 36 项）。 |
| [社区用户前端 `frontend` 已实现功能清单](plans/web-features-implemented.md) | `frontend/` 已验收的第零章跨端工程底座、光学设计系统、契约管线与双引擎守卫门禁清单（5 项）。 |
| [社区用户前端 `frontend` 待建功能勾选池](plans/web-features-unimplemented.md) | 面向用户与创作者的 16 大社区业务域待建清单（剩余 109 项）。 |
| [管理控制台 `console` 已实现功能清单](plans/console-features-implemented.md) | `console/` 已落地的管理控制台架构底座与覆盖全部存量后端管理端点的 7 大业务域清单。 |
| [管理控制台 `console` 待建功能勾选池](plans/console-features-unimplemented.md) | 管理控制台待建能力清单（剩余 4 项后端依赖扩展）。 |

## 演进与决策（`changelog/`）

| 文档 | 内容 |
|---|---|
| [架构演进与决策记录](changelog/architecture-evolution.md) | 从初始契约迁移、微内核拆解、底座加固、现代 API、实时多副本扩容到零配置动态多存储架构的演进历程与核心 ADR。 |
| [ADR：阶段一社区业务闭环与单机高并发底座](changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) | `system/hotcache` 有界 L1 缓存、异步攒批播放量、双键限流、缓存化正则屏蔽、阶梯封控、无锁抢楼与预聚合计数决策记录。 |
| [ADR：自研组件收敛与成熟开源库选型](changelog/adr/2026-12-06-mature-foundations-and-wheel-convergence.md) | 组件选型标准、`system/hotcache` 迁移至 `otter/v2 + singleflight`、`extcatalog`/`doccheck` AST 化与宽松 SPDX 许可证门禁记录。 |
| [ADR：万能更新源 Schema v2、角色中立多目标驱动、白名单脚本钩子与统一生命周期回执](changelog/adr/2026-12-14-universal-schema-script-hooks-and-lifecycle-receipts.md) | 零路径硬编码 Schema v2 更新源、双步 URI 解析、6 类可插拔目标驱动、宿主机白名单脚本钩子、`system-updater` `/readyz` 自愈回退与 8 阶段 `PhaseReceipt` 实时回执记录。 |
| [ADR：异步任务队列、独立媒体进程与多体裁社区底座](changelog/adr/2026-12-06-media-worker-jobs-and-polymorphic-community-foundations.md) | `system/jobs` 原子租约队列与 `cmd/media-worker` 算力隔离、`objectstorage` + `mediaedge` 流式边缘、跨体裁反转槽与多态互动模型记录。 |
| [ADR：动态控制台配置、独立实时网关、多副本扩容与开放平台](changelog/adr/2026-12-07-realtime-scaling-growth-governance-and-openplatform.md) | `site/runtimeconfig` 动态配置与特性开关、`cmd/realtime-gateway` 流式监听、`cmd/async-worker` 与多副本适配、5 语种门禁、成长治理与开放平台记录。 |
| [ADR：多库存储拓扑与无状态集群动态配置控制面](changelog/adr/2026-12-07-multi-store-topology-and-dynamic-control-plane.md) | 前序多库拓扑拆分、作用域化静态 SPI 与独立控制面演进记录（后续由 `2026-12-08-stalwart-zero-config-dynamic-datastore.md` 统一收口）。 |
| [ADR：通行密钥、多元视觉与知识共创、跨体裁标签与商业化生态底座](changelog/adr/2026-12-08-passkeys-visualworks-knowledge-tags-and-commerce.md) | 跨叶会话签发、EXIF/色板与无损擦除管线、原子硬币托管、无环跨体裁标签联邦、`contracts/infra/{billing,entitlement}` 商业结算与权益聚合及孤儿回收资产守卫记录。 |
| [ADR：零配置启动、动态基础设施控制面与引擎无关多存储架构](changelog/adr/2026-12-08-stalwart-zero-config-dynamic-datastore.md) | `contracts/infra/datastore` 统一持久抽象、三路对等可插拔驱动、`serverlite` 零 Mongo 选集、单机四库隔离 SQLite 零配置启动、Console 无停机热切与在线跨引擎迁移及事务发件箱决策记录。 |
| [ADR：自治存储池、远端控制库引导信标、混合列投影、动态配额与数据生命周期治理](changelog/adr/2026-12-14-autonomous-storage-pool-and-data-governance.md) | 远端控制库热迁移与 `bootstrap.json` 共享引导信标、`keyring.json` 多密钥环、统一 `EpochPool[T]` 与四层自治存储池、SQLite/PostgreSQL `_p_*` 混合列投影、动态配额中心、全景备份、`stateless_ha` 租约迁移、三档脱敏克隆与高安数据诊断器记录。 |
| [升级指南：多库存储拓扑与控制面配置](changelog/upgrades/v1-multi-store-and-control-plane.md) | 控制面独立配置库迁移与回切兼容说明。 |
| [升级指南：引擎无关持久层与动态基础设施控制面](changelog/upgrades/v2-engine-agnostic-datastore.md) | 持久层切换至 `datastore` 与 `store:` 规范标签、审计/队列单元收口及跨引擎迁移兼容说明。 |
| [访问控制与存储升级](changelog/upgrades/v3-access-and-storage.md) | 个人令牌与圈子订阅兼容边界、序列升级、事件状态和回切顺序。 |
| [进程收敛、提权隔离与存储治理升级](changelog/upgrades/v4-architecture-consolidation.md) | 六进程收敛、`dokidoki-ops` 子命令切换、二次提权令牌隔离、无状态实时票据与存储策略兼容说明。 |
| [历史清退对照台账](changelog/legacy-retirement-ledger.md) | 旧环境变量、旧监控指标、旧 Cookie 与旧路由清退对照表。 |
