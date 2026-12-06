# 多人在线互动社区演进总览路线图

[← 文档中心](../README.md) · [上一篇：高可玩性编号体系与社区玩法蓝图](playful-ids-and-community.md)

本路线图面向可上线运营的**「高并发多人在线视频与图文互动社区」**目标，按三个阶段有序演进。当前 **阶段一（Batch A1–A5 与 Batch B1–B4）已全量落地并完成转正核销**，底座升级至四象限 42 自治叶；本页持续追踪阶段二与阶段三的实施边界、单机与集群量化分界及测试门禁纪律。

> **治理红线**：每份在途子提案均按“一事一文件”拆分（遵循 [`dokidoki-contract-and-adr`](../../../.agents/skills/dokidoki-contract-and-adr/SKILL.md)），合入主干后即时将终态规则回写常驻文档、沉淀 ADR 并核销计划文件。

---

## 一、阶段一核销归档与四象限架构约束

阶段一排查出的业务断头路、风控盲区与热点并发悬崖已全部闭环并转正至常驻文档与 [阶段一 ADR](../changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md)。后续推进阶段二与阶段三时仍须严守以下源码事实约束：

- **四象限 DAG 强约束**：[`quadrant_graph_test.go`](../../tests/arch/quadrant_graph_test.go#L118-L124) 规定 `system (0)` **绝不能** `requires` `integrations (1)`（含 `optional: true`）。纯单机无外部依赖底座落位 `system/`（如已落地的 `system/hotcache`），需要可选桥接多副本外部背板（如 `integrations/pubsub`）的房间中心或二级缓存协调器必须落位 **`platform/`（rank 2）**。
- **单叶自治与物理净退**：新增或扩展业务叶不得建立全局错误码表或全局词典，不得跨叶 `import`，物理删除目录并重生成选集后剩余系统仍须干净通过冷构建校验。

---

## 二、四份子提案总索引与三阶段实施路线

坚持**“单机零新中间件先跑满、单叶自治逐块拼装、达量化红线再引入集群背板、当下零空壳”**的原则，将全部演进划分为三个阶段、四份独立提案：

```mermaid
flowchart LR
    subgraph P1["阶段一：零新中间件 · 补闭环与单机高并发（立刻可干）"]
        A["提案 1：业务断头路与风控闭环<br/>Batch A1–A5"]
        B["提案 2：热点并发与数据库悬崖治理<br/>Batch B1–B4"]
    end

    subgraph P2["阶段二：单叶自治 · 补社区互动与众包治理"]
        C["提案 3：楼中楼 / 图文动态 / 通知 / 举报<br/>Batch C1–C4"]
    end

    subgraph P3["阶段三：独立长连接进程 · 同屏在线与多副本扩容（达阈值启动）"]
        D["提案 4：实时网关 / 分片房间中心 / 跨节点契约<br/>Batch D1–D4"]
    end

    A --> B
    B --> C
    C -. "达到实时在线 / 多副本量化阈值后触发" .-> D
```

| 阶段 | 提案 / 归档文档 | 实施批次与状态 | 是否新增外部中间件 | 转正归档去向 |
|---|---|---|---|---|
| **阶段一** | **已核销**：[阶段一 ADR（业务闭环与热点并发）](../changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) | `Batch A1–A5`、`Batch B1–B4`（**已实现并核销**） | **否**（纯 MongoDB + 进程内底座） | 已回写 [`architecture/overview.md`](../architecture/overview.md)、[`architecture/data-and-integrations.md`](../architecture/data-and-integrations.md)、[`specs/http-and-auth.md`](../specs/http-and-auth.md)、[`specs/domain-catalog.md`](../specs/domain-catalog.md)、[`specs/configuration.md`](../specs/configuration.md)、[`guides/operations-and-release.md`](../guides/operations-and-release.md) |
| **阶段二** | [提案 3：单叶自治社区互动与治理积木](2026-12-06-community-interaction-and-governance.md) | `Batch C1–C4`（待启动） | **否**（纯单叶自治扩展 + MongoDB） | 更新 [`architecture/overview.md`](../architecture/overview.md)、[`specs/domain-catalog.md`](../specs/domain-catalog.md)、[`specs/http-and-auth.md`](../specs/http-and-auth.md)；在 [`changelog/architecture-evolution.md`](../changelog/architecture-evolution.md) 记阶段里程碑 |
| **阶段三** | [提案 4：独立实时长连接网关与多副本扩容蓝图](2026-12-06-realtime-gateway-and-scaling.md) | `Batch D1–D4`（达阈值启动） | **单机版：否**（纯内存直通）<br/>**多副本版：是**（`integrations/pubsub` 接入 Redis / NATS 等，达阈值才建） | 更新 [`architecture/overview.md`](../architecture/overview.md)、[`architecture/kernel-and-lifecycle.md`](../architecture/kernel-and-lifecycle.md)、[`architecture/data-and-integrations.md`](../architecture/data-and-integrations.md)、[`guides/operations-and-release.md`](../guides/operations-and-release.md)；沉淀进程分流与房间中心 ADR 至 `changelog/adr/` |

> **收官核销纪律**：每份 `2026-12-06-*.md` 提案内所有批次合入主干后，必须在同一收官提交中把终态规则回写至上表目标常驻文档、按需生成 `changelog/adr/` 记录，并**删除对应的 `plans/2026-12-06-*.md` 文件**；待四份子提案全部核销后，同步删除本总览路线图并清理 [`docs/README.md`](../README.md) 索引行。

---

## 三、单机立刻落地 vs. 集群演进的量化分界线（当下零空壳）

严格遵守“未到消费者与流量触发条件，绝不在源码里提前建空包、空目录或空配置项”：

| 演进能力 | 归属边界 | 无需外部依赖的当前落地形态 | 引入外部新中间件 / 独立进程的量化触发门槛 |
|---|---|---|---|
| **热点只读缓存** | `system/hotcache`（单机 L1）+ 未来可选 `integrations/cachestore`（L2） | 有界内存 W-TinyLFU + Singleflight + 短 TTL + 本机主动失效（直接解决 80%+ 读穿透） | 线上稳定运行 `>= 2` 个 `server` 副本，且连续两个高峰窗口源库读负载超预算，并经采样证明接入 L2 可再削减 `>= 25%` 回源。 |
| **防刷限流** | `platform/webpolicy`（单机令牌桶）+ 未来可选 `integrations/ratestore` | 补齐 `Guarded`/`Credentials` 及高频交互入口的进程内双键（IP + 账号）令牌桶 | 线上 `>= 3` 个 API 副本且出现跨节点分散撞库/刷弹幕（单副本配额放大超过业务容忍上限）。 |
| **关注动态流** | `community/feed` + `videos.author-feed@1` + `moments.author-feed@1` | 限制最大关注数 + 补齐复合索引 + 切只读从库 + 游标分页（纯 Pull 读扩散） | 活跃关注用户中位关注数 `> 500` 且 `GET /api/v1/feed` P99 在补索引+从库后仍 `> 150ms`，再演进大 V 读扩散 + 普通作者写扩散的推拉混合模型。 |
| **实时弹幕 / 同屏人数 / 一起看** | `cmd/realtime-gateway` + `system/http`（流式监听单元）+ `platform/realtimehub` | 单机阶段：`realtime-gateway` 与单机 `server` 共享轻量进程内或单机部署先跑通（无 Redis/NATS） | ① 前端播放器立项实时弹幕/在场人数，或轮询 QPS 占比 `> 30%` 时拆出 `cmd/realtime-gateway`；② 单机长连接 `> 20,000` 或要求双活零单点滚动发布，或 `server` 与 `realtime-gateway` 独立扩缩容需要跨进程广播时，再新增 `integrations/pubsub` 适配 Redis / NATS。 |
| **后台异步重任务** | 未来可选 `cmd/async-worker` | 现有 `cmd/video-index-worker` 已覆盖搜索索引恢复；其余低频维护归 `cmd/data-maintenance` | 连续两周存在孤儿媒体自动回收需求（且已完成两轮零误判影子盘点），或通知邮件摘要/大 V 扇出需要独立 CPU 隔离时再拆分。 |

---

## 四、`taskcoord` 并行开发边界与热点文件协调策略

为保障多位工程师或并发 Agent 在多个 Worktree 中同时推进互不踩踏，所有实施任务启动前必须先执行 [`tools/taskcoord`](../../tools/taskcoord/README.md) 双重预检：

```powershell
# 在 backend/ 下运行（Linux 下将 .\tools\go.ps1 -Fast 替换为 go）
.\tools\go.ps1 -Fast run ./tools/taskcoord check -id <task-id> -mode <refactor|extension> -write <scopes> -frozen <frozen>
.\tools\go.ps1 -Fast run ./tools/taskcoord worktree create -id <task-id> -from main -mode <refactor|extension> -write <scopes>
```

### 1. 并行分流与堆叠规则

| 并发组合 | `taskcoord` 判定策略 | 并行执行纪律 |
|---|---|---|
| **共享底座改动**（`platform/webpolicy`、`platform/sessionguard`、`system/hotcache`、`contracts/transport`） | **单向堆叠（`seam-first-stacked`）** | 必须最先抽薄契约/底座分支合入 `main`（或标为 `checkpoint`），下游业务叶用 `-depends <seam-id>` 堆叠，避免触发 `SPI_SEAM_COLLISION` 或 `DUAL_HORIZONTAL_REFACTOR`。 |
| **不同业务叶内部改动**（如 `video/danmaku` 删弹幕 vs `video/votes` 预聚合 vs `library/favorites` 收藏条目） | **正交并行（`orthogonal-parallel`）** | 冻结 `backend/contracts` 与未触碰的跨叶 `api/`，各自独立 Worktree 并行开发，互不抢改公共文件。 |
| **阶段二三枚新叶**（`community/moments`、`community/notifications`、`community/moderation`） | **底座契约先行 + 三叶并行** | 先合并极薄的 `profiles.usernames@1` / `assets.moment-image@1` 窄端口分支，再三个 Worktree 并行开发三枚新叶。 |
| **公共热点文件（`HOTSPOT_CONTENTION`）** | **最后一步统一再生** | `backend/extensions/catalog/*/profile.json`、`catalog_gen.go`、`backend/docs/specs/surface-lock.json`、`backend/go.mod` 由集成合流前最后执行 `extcatalog generate` 和 `surfacecheck record`，严禁多个分支长期持有手改冲突。 |

---

## 五、L1 / L2 / L3 分层测试与表面锁执行纪律

严禁改一个小功能就空转 25 分钟全量 L3。所有批次统一按 [`guides/development-and-testing.md`](../guides/development-and-testing.md#三l1--l2--l3-分层测试执行纪律) 与 [`tools/testgate`](../../tools/testgate/main.go) 三级漏斗验收：

| 门禁层级 | 适用时机 | 必跑命令（在 `backend/` 下，Windows 用 `.\tools\go.ps1`，Linux 用 `make` / `go`） | 耗时与环境 |
|---|---|---|---|
| **L1 · 单功能定向快反** | 每次改完单叶逻辑、DTO、词条或局部工具 | `go test -count=1 -short ./extensions/domains/<group>/<leaf>/...`<br>`go run ./tools/testgate -tier=l1 -pkgs=./tests/arch` | **5–15 秒**，无需 MongoDB |
| **L2 · 单批次影响面验收** | 改了 `extension.json`、跨叶端口、Mongo 查询/索引，或准备提交单批次 PR 前 | `go run ./tools/testgate -tier=auto -git-base <base-ref>`（触碰 Mongo 查询时追加 `-with-mongo`；新增/删叶追加 `-with-removal`）<br>`go run ./tools/surfacecheck check`（改路由/配置/OpenAPI/BSON 必跑，确认漂移后执行 `record`）<br>`node tools/doccheck/check.mjs`（改文档必跑） | **1–3 分钟**，按需 MongoDB |
| **L3 · 阶段收官一次性终验** | 阶段一全部合流、阶段二全部合流、阶段三全部合流，或改动 `kernel`/`contracts`/`system`/`platform` 触发 `base-l3` 时 | 1. `make verify`（或 `.\tools\go.ps1 --task verify`，零 skip 全套架构+冷删叶+契约测试）<br>2. `make race`（全量 `-race` 并发竞态检测）<br>3. `make release-audit`（双架构构建与安全审计）<br>4. `make doccheck` + `extcatalog openapi -profile serverfull` 导出校验 | **10–25 分钟**，需专用可写 MongoDB 副本集 + `mongod` |

---

## 六、阶段二与阶段三待拍板的产品与技术取舍

阶段一（Batch A1–A5、B1–B4）的 5 项选型已落地定型并归档于[阶段一 ADR](../changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md)。进入阶段二与阶段三写代码前，仍需确认以下 2 项边界：

1. **评论楼中楼深度与删根评论策略（Batch C1）**：
   - **推荐**：**两层扁平楼中楼**（主楼 `rootCommentId` + 被回复目标 `replyToAccountId` / `parentCommentId`，类似 B 站/YouTube，前端不无限右缩进）；删除含子回复的根评论时保留“该评论已删除”墓碑占位（保留楼层与讨论上下文），无子回复时直接归档移除。
   - 备选：无限嵌套树或删除根评论连带隐藏全部子回复。
2. **实时同屏能力的落地节奏与目标规模（Batch D1–D4）**：
   - **推荐**：阶段二先通过 HTTP 短接口把楼中楼、图文动态、通知与举报全跑顺；阶段三按需启动 `cmd/realtime-gateway`，先以单机纯内存分片 Hub 跑通实时弹幕、同屏在线人数（3~5 秒聚合节流）与即时通知（单机目标支撑 1~2 万在线连接），待需要双活或多副本扩缩容时再通过 `integrations/pubsub` 接入 Redis / NATS，最后按产品需求迭代“一起看房间（Watch Party）”。
   - 备选：阶段三一步到位同时引入 Redis/NATS 与一起看房间（运维门槛高，首期交付周期长）。

---

[← 文档中心](../README.md) · [下一篇：提案 3 · 单叶自治社区互动与治理积木 →](2026-12-06-community-interaction-and-governance.md)
