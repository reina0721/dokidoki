# 后端文档

[← 返回后端首页](../README.md)

## 架构（`architecture/`）

| 文档 | 内容 |
|---|---|
| [模块与发行架构](architecture/overview.md) | 三个本地 Go 模块单向依赖关系、四象限 108 个扩展叶职责划分、10 份静态发行 `profile` 与 9 个进程映射。 |
| [微内核与生命周期](architecture/kernel-and-lifecycle.md) | `graph` 拓扑排序与环诊断、`bind` 强类型短寿命绑定槽、`host` 状态机与 `Defer` 逆序资源回收、三类上下文边界与停机排空。 |
| [单叶自治与绑定协议](architecture/extension-autonomy.md) | Manifest Format 2（`to`/`from` 具名绑定）、能力与集合贡献槽、单叶目录结构、单元拆分条件与隔离构建检查。 |
| [数据存储与外部集成](architecture/data-and-integrations.md) | `system/storage` 多库路由与异构存储池（`docstore` / `sqlstore`）、`system/controlconfig` 独立控制面、单叶私有集合边界、多引擎审计与队列、十九路外部集成熔断隔离。 |

## 规范（`specs/`）

| 文档 | 内容 |
|---|---|
| [HTTP 协议与认证权限](specs/http-and-auth.md) | `/api/v1` 资源路由与 HTTP 方法约定、状态码与响应信封、`dokidoki_session` Cookie / Bearer / `dk_pat_` 令牌 / Argon2id、权限与合规守卫及 OpenAPI 拼装。 |
| [多语言与表达](specs/i18n-and-expression.md) | 无状态 BCP-47 语言协商（保底 `en`）、5 语种（`en`/`zh-Hans`/`zh-Hant`/`ja`/`ko`）键对齐校验、叶内轻量 `Catalog` 与 `platform/expression` 模板分工、多语言标签与按需翻译。 |
| [业务域目录](specs/domain-catalog.md) | 内外业务主键设计（`UUIDv7` + `int64`），以及 `identity`、`community`、`library`、`video`、`site`、`realtime`、`commerce` 共 64 个业务扩展叶的职责、跨叶端口与路由索引。 |
| [运行配置字典](specs/configuration.md) | 环境变量分组说明（服务/流式网关/TLS、数据库、准入限流、安全审计、遥测、外部集成、异步队列与更新守护）及 `site/runtimeconfig` 动态配置命名空间。 |

## 指南（`guides/`）

| 文档 | 内容 |
|---|---|
| [开发与测试](guides/development-and-testing.md) | 工作区准备、业务扩展开发步骤、第三方依赖准入条件、分层测试与常见门禁报错排查。 |
| [运行维护与发布](guides/operations-and-release.md) | 九个可交付进程运行方式、持久审计与动态日志调级、上游凭据轮换、监控指标排障、隔离恢复演练与多架构构建审计。 |

## 计划与清单（`plans/`）

| 文档 | 内容 |
|---|---|
| [接口收官与联调看板](plans/active-modernization.md) | 后端 L3 终验核对项，以及 `web`、`console` 客户端接入与接口对齐清单。 |
| [后端已实现功能清单](plans/backend-features-implemented.md) | `backend/` 已落地的 235 项服务端业务、商业化、风控治理、开放平台与运维能力清单。 |
| [后端待建功能勾选池](plans/backend-features-unimplemented.md) | 后端待建能力清单（剩余 36 项）。 |
| [社区前端 `web` 待建功能勾选池](plans/web-features-unimplemented.md) | 面向用户与创作者的前端页面、播放器/阅读器与交互待建清单。 |
| [管理控制台 `console` 待建功能勾选池](plans/console-features-unimplemented.md) | 面向审核、运营与系统配置的后台工作台待建清单。 |

## 演进与决策（`changelog/`）

| 文档 | 内容 |
|---|---|
| [架构演进与决策记录](changelog/architecture-evolution.md) | 从初始 TypeScript 契约迁移、微内核拆解、底座加固、现代 API 到实时多副本扩容与开放平台的演进历程与核心 ADR。 |
| [ADR：阶段一社区业务闭环与单机高并发底座](changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) | `system/hotcache` 有界 L1 缓存、异步攒批播放量、双键限流、缓存化正则屏蔽、阶梯封控、无锁抢楼与预聚合计数决策记录。 |
| [ADR：自研组件收敛与成熟开源库选型](changelog/adr/2026-12-06-mature-foundations-and-wheel-convergence.md) | 组件选型标准、`system/hotcache` 迁移至 `otter/v2 + singleflight`、`extcatalog`/`doccheck` AST 化与宽松 SPDX 许可证门禁记录。 |
| [ADR：通用自我更新、多代际切换与健康门禁自动回退](changelog/adr/2026-12-06-generic-self-update-and-health-rollback.md) | `Update Feed v1` 静态更新源契约、离线 Ed25519 多签、`system-updater` 不可变代际目录 `/readyz` 自动回退与源凭据隔离记录。 |
| [ADR：异步任务队列、独立媒体进程与多体裁社区底座](changelog/adr/2026-12-06-media-worker-jobs-and-polymorphic-community-foundations.md) | `system/jobs` 原子租约队列与 `cmd/media-worker` 算力隔离、`objectstorage` + `mediaedge` 流式边缘、跨体裁反转槽与多态互动模型记录。 |
| [ADR：动态控制台配置、独立实时网关、多副本扩容与开放平台](changelog/adr/2026-12-07-realtime-scaling-growth-governance-and-openplatform.md) | `site/runtimeconfig` 动态配置与特性开关、`cmd/realtime-gateway` 流式监听、`cmd/async-worker` 与多副本适配、5 语种门禁、成长治理与开放平台记录。 |
| [ADR：多库存储拓扑与无状态集群动态配置控制面](changelog/adr/2026-12-07-multi-store-topology-and-dynamic-control-plane.md) | `system/storage` / `docstore` / `sqlstore` 存储主权拆分、作用域化静态 SPI、`system/controlconfig` 单文件 SQLite 与无状态集群追赶、多引擎队列/审计与跨叶事务解耦记录。 |
| [ADR：通行密钥、多元视觉与知识共创、跨体裁标签与商业化生态底座](changelog/adr/2026-12-08-passkeys-visualworks-knowledge-tags-and-commerce.md) | 跨叶会话签发、EXIF/色板与无损擦除管线、原子硬币托管、无环跨体裁标签联邦、`contracts/infra/{billing,entitlement}` 商业结算与权益聚合及孤儿回收资产守卫记录。 |
| [升级指南：多库存储拓扑与控制面配置](changelog/upgrades/v1-multi-store-and-control-plane.md) | `system/database` 拆分、`system/controlconfig` 独立部署迁移与回切兼容说明。 |
| [历史清退对照台账](changelog/legacy-retirement-ledger.md) | 旧环境变量、旧监控指标、旧 Cookie 与旧路由清退对照表。 |
