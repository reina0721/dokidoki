# 后端工程文档中心

[← 返回后端总入口](../README.md)

本目录是 DokiDoki 后端唯一的常驻工程文档中心。为彻底杜绝“架构原理、接口说明、待办计划与历史变更在同一篇文档里上下混写”，全部文档严格按 **五个正交维度** 组织，每一篇文档仅承担单一职责。

---

## 一、五维文档全景索引

### 1. 架构设计（`architecture/` · What & Why）
只阐述**当前真实有效的系统结构、分层边界、生命周期机制与不变量**，不含操作流水账与待办批次。

| 文档 | 核心内容 |
|---|---|
| [模块、四象限与发行全景](architecture/overview.md) | 三个本地 Go 模块单向依赖关系、四象限 64 个扩展叶职责划分、8 份静态发行 `profile` 与 7 个进程映射。 |
| [微内核原语与生命周期](architecture/kernel-and-lifecycle.md) | `graph` 确定性拓扑与环证据、`bind` 强类型短寿命槽与封存、`host` 状态机与 `Defer` 逆序资源回收、三类上下文边界与优雅排空。 |
| [单叶自治与具名扩展协议](architecture/extension-autonomy.md) | Manifest Format 2（`to`/`from` 具名绑定）、能力与集合贡献槽、单叶标准内部解剖、单元拆分克制红线与“删叶 100% 净退”四环守卫。 |
| [数据存储、安全审计与外部集成](architecture/data-and-integrations.md) | `system/database` 不透明连接与准备序、跨叶零直读他叶集合原则、持久审计与补投、十一路外部集成预算/熔断隔离、持久任务队列与 `media-worker`、资产双账本与有界 L1 热读。 |

### 2. 契约说明（`specs/` · Contract Reference）
前后端联调、跨叶协作与部署配置的**唯一事实源**。

| 文档 | 核心内容 |
|---|---|
| [现代 HTTP 协议与认证权限规范](specs/http-and-auth.md) | `/api/v1` 资源路由与 HTTP 动词铁律、状态码矩阵、泛型信封与双轨错误协议、`dokidoki_session` 单 Cookie / Bearer / Argon2id、五段权限码守卫、媒体直传与 TUS 1.0.0、OpenAPI 拼装。 |
| [去中心化全量 i18n 与表达规范](specs/i18n-and-expression.md) | 无状态 BCP-47 协商（保底 `en`）、与 `profiles` 持久偏好解耦、`Content-Language`/`Vary` 纪律、叶内轻量 `Catalog` 与 `platform/expression` 富模板双轨分治、多语言 UGC 标签边界。 |
| [五大业务域 34 叶全景目录](specs/domain-catalog.md) | 内外业务主键规范（`UUIDv7` + `int64`），以及 `identity`、`community`、`library`、`video`、`site` 共 34 个业务扩展叶的职责、跨叶窄端口、现代路由族与 `openapi.yaml` 索引。 |
| [标准运行配置字典](specs/configuration.md) | 全量中立环境变量分组参考（服务/TLS、数据库、准入与密码、审计与调级、遥测指标、十一路集成、任务队列与运维开关）及 `extcatalog config` 核查方式。 |

### 3. 实操指南（`guides/` · How-To & Runbooks）
面向日常开发与线上值班的**可执行步骤手册**。

| 文档 | 核心内容 |
|---|---|
| [本地开发、扩展接入与分层测试指南](guides/development-and-testing.md) | 本地工作区准备、新增/修改单叶五步标准 SOP、L1/L2/L3 分层测试执行纪律与常见架构守卫排障。 |
| [五进程运行维护与发布审计手册](guides/operations-and-release.md) | 五个可交付进程运维规程、持久审计与 mTLS 动态日志调级、上游三阶段凭据轮换、中立指标值班排障、模式灰度、隔离恢复演练与双架构供应链审计。 |

### 4. 演进计划（`plans/` · To-Be & Roadmap）
只存放**尚未合入闭环的在途实施批次与远期架构蓝图**。

| 文档 | 核心内容 |
|---|---|
| [现代 API 与全量 i18n 收官及全栈联调计划](plans/active-modernization.md) | 汇总 Batch 0–7 代码落盘基线，明确一次性 L3 终验签收清单、新 `web`/`console` 契约对接清单及全景预留准入红线。 |
| [高可玩性编号体系与社区玩法蓝图](plans/playful-ids-and-community.md) | Phase 2 热插拔社区玩法设计：编号矩阵、Trigger × Rule × Effect 引擎、造物主控制台与用户探索玩法、`vanity` / `playgrounds` / `atmosphere` 三叶边界及 6 项防环/性能硬约束。 |
| [多人在线互动社区演进总览路线图](plans/community-evolution-roadmap.md) | 三阶段演进总图（阶段一已收官核销）：单机 vs 集群量化分界、`taskcoord` 并行边界、L1/L2/L3 门禁纪律与后续阶段归档路径。 |
| [提案 3：单叶自治社区互动与众包治理积木](plans/2026-12-06-community-interaction-and-governance.md) | 阶段二（Batch C1–C4）：评论两层楼中楼升级，以及完全独立可物理净退的 `moments`（图文动态）、`notifications`（通知与 `@` 提醒）、`moderation`（举报与审核处置）三枚新叶。 |
| [提案 4：独立实时长连接网关与多副本扩容蓝图](plans/2026-12-06-realtime-gateway-and-scaling.md) | 阶段三（Batch D1–D4）：`cmd/realtime-gateway` 与 `system.http.stream` 长短连接分流、`platform/realtimehub` 动态分片房间中心，以及单机零依赖向多副本背板平滑扩容契约。 |
| [后端服务已实现功能清单](plans/backend-features-implemented.md) | 综合社区全景版图下 `backend/` 已真实落盘的 119 项服务端业务、风控与运维底座底账。 |
| [后端服务待建功能勾选池](plans/backend-features-unimplemented.md) | 纯后端职责的综合社区待建原子能力池（勾选 `[x]` 仅驱动 `backend/` 研发与契约导出）。 |
| [社区前端 `web` 待建功能勾选池](plans/web-features-unimplemented.md) | 面向普通用户与创作者的页面、播放器/阅读器与交互待建池（顶部内置第 0 章前端架构底座熔断锁）。 |
| [管理控制台 `console` 待建功能勾选池](plans/console-features-unimplemented.md) | 面向审核、运营与系统管理的后台工作台待建池（顶部内置第 0 章控制台架构底座熔断锁）。 |

### 5. 架构变更（`changelog/` · History & ADRs）
按时间线沉淀**历次架构跃迁背景、已拍板核心决策（ADR）与历史清退对照表**。

| 文档 | 核心内容 |
|---|---|
| [六阶段架构演进史与核心 ADR](changelog/architecture-evolution.md) | 从原 TS 契约蒸馏、微内核拆解、底座加固、社区演进、中立端口到现代 API/i18n 的完整演进脉络、D1–D5 决策依据及 Git 历史提交永久链接。 |
| [ADR：阶段一社区业务闭环与单机高并发底座](changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) | `system/hotcache` 有界 L1 缓存与单飞、异步攒批播放量、双键限流、缓存化 `regexp2` 屏蔽、阶梯封控与高敏直查主库、无锁抢楼与预聚合计数决策记录。 |
| [ADR：「外简内熟」自研轮子收敛与成熟开源内核换血](changelog/adr/2026-12-06-mature-foundations-and-wheel-convergence.md) | 全仓自研去留选型标尺、`system/hotcache` 换装 `otter/v2 + singleflight` 免手算字节、`viewcount`/`ingress` 去链表收敛、`extcatalog`/`doccheck` AST 化与纯宽松 SPDX 许可证门禁。 |
| [ADR：契约驱动的通用自我更新、多代际切换与就绪门禁自动回退](changelog/adr/2026-12-06-generic-self-update-and-health-rollback.md) | `Update Feed v1` 双层静态相对路径契约、离线 Ed25519 多签与连接层防 SSRF、`system-updater` 不可变代际目录 `/readyz` 自动回退守护及管理端源凭据隔离决策记录。 |
| [ADR：异步任务队列、独立媒体处理进程与多体裁社区内容/互动底座](changelog/adr/2026-12-06-media-worker-jobs-and-polymorphic-community-foundations.md) | `system/jobs` 原子租约双队列与 `cmd/media-worker` 算力隔离、`objectstorage` + `mediaedge` 流式边缘、五类跨体裁反转槽、`sessionguard` 合规评估器与多态评论/表情投币分离决策记录。 |
| [历史包袱清退对照台账](changelog/legacy-retirement-ledger.md) | 原 TS / KIRAKIRA 旧环境变量、旧监控指标、5 枚旧 Cookie、111 条旧路由及历史怪癖的清退处置对照表。 |

---

## 二、后端文档治理与维护契约（防再次腐化铁律）

多人协作与后续迭代维护文档时，必须严格遵守以下四条治理规则（其中落位与链接规则由 CI `make doccheck` 强制校验）：

1. **受控落位唯一性（CI 强拦截）**：
   - 全仓文档严格限制在仓库根 `README.md`、`backend/README.md`、源码目录就近入口（`cmd/README.md`、`extensions/README.md`、`tools/**/README.md`、`tests/**/README.md`）以及本目录的五个标准子目录 `architecture/`、`specs/`、`guides/`、`plans/`、`changelog/` 内；
   - **严禁**在仓库根重建 `docs/`，**严禁**在 `backend/docs/` 下新建按临时战役命名的野生子目录（否则 `doccheck` 直接报 `ungoverned-doc-location` 阻断合并）。
2. **单篇内容正交铁律（禁打补丁式追加）**：
   - 修改系统架构或模块边界 → 直接原位更新 `architecture/` 对应章节，**禁止**把“本次新增了什么、旧版原本是什么”堆在架构正文里；
   - 修改接口、错误码、多语言规则或环境变量 → 原位更新叶内 `openapi.yaml` 与 `specs/`；
   - 新增运维动作或开发步骤 → 原位更新 `guides/`，保持 `backend/README.md`、`cmd/README.md`、`extensions/README.md` 极简不膨胀。
3. **计划转正与核销闭环**：
   - 新特性动工前的设计方案放入 `plans/`；
   - 当某批次或特性全部实施完毕后，必须在收官提交中将终态设计合入 `architecture/` 或 `specs/`、将里程碑摘要记入 `changelog/`，并**从 `plans/` 中核销或删除已完结计划**，确保 `plans/` 永远只反映真实待办。
4. **零断链门禁**：
   - 任何涉及 `.md` 文件或被引用源码路径/行号的改动，提交前必须运行 `.\tools\go.ps1 --task doccheck`（或 `make doccheck`）确认 `issues: 0`。
