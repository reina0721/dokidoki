# ADR: 动态控制台配置、独立实时网关与多副本扩容、全栈社区互动治理与开放平台底座

Status: implemented

[← 架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

随着后端能力扩展至覆盖全渠道消息通知、多体裁推拉混合关注流与推荐榜单、跨体裁联邦检索与创作者工作台、等级与复式硬币总账、靓号金库与节庆互动玩法、全站内容治理/陪审团/风控反刷、运营配置与状态页、5 语种与按需翻译、以及开放平台（PAT / Webhook / Bot / RSS / 联邦桥接）与 BI 统计，原 64 叶单机在线服务体系面临五类基础架构瓶颈：

1. **短连接 HTTP 监听与长连接流式通道冲突**：`system.http.accept` 的固定 20s/25s 读写超时与「先 `Shutdown` 后取消 `BaseContext`」停机顺序会导致 WebSocket / SSE 连接被误杀或阻断宿主逆序排空；同时 `kernel/bus` 静态封存、`TaskScope.Go` 永久记名均不可承载运行期动态连接。
2. **多副本水平扩容缺少中立背板与离线重聚合隔离**：单机 L1 `hotcache`、进程内令牌桶与同进程内存广播无法在多副本间共享缓存失效、统一限流或跨实例转发实时帧；重型定时统计（榜单衰减、热搜、年度报告、反刷清洗、BI 留存、孤儿媒体回收）需要独立于在线 API 的重任务工作器。
3. **跨能力动态阈值易退化为硬编码**：新业务叶若把配额、限频、灰度、开关、安全头与风控阈值写死在源码或仅靠重启环境变量修改，管理控制台将无法热调优或一键熔断。
4. **跨叶守卫与双向无环协作缺口**：个人访问令牌（`dk_pat_`）、单项能力限制、自适应人机验证、社区等级门槛、安全响应头与动态发号跳跃策略，需要在平台/身份边界统一生效且严守四象限 DAG（`system -> integrations -> platform -> domains`）与零环路约束。
5. **多语种与开放生态契约覆盖不足**：旧 2 语种（`en`/`zh-Hans`）门禁无法覆盖繁体中文、日文与韩文用户；审计专库缺少只读检索契约，全站缺少统一开放平台与 BI 聚合采集槽。

## Decision

在严守三模块单向依赖、单叶自治、零 CGO 与纯宽松 SPDX 许可证门禁的前提下，落盘八项核心架构决策（并正式核销阶段二、阶段三与高可玩性编号体系共四份历史演进计划）：

1. **双进程实时网关与反向 `Quiesce` 流式监听（`system.http.stream` + `platform/realtimehub` + `domains/realtime/gateway` + `cmd/realtime-gateway`）**：
   - 在 [`system/http`](../../../extensions/system/http/extension.json) 新增独立流式监听单元 `system.http.stream`（0 读写超时、跳过短 RPC 超时层），关停执行反向 `Quiesce`：先停新升级并广播 `Close 1001` / 重连抖动，再等连接 `WaitGroup` 归零，彻底避免微内核 `retained` 泄漏；[`system/telemetry`](../../../extensions/system/telemetry/internal/logging/handler.go) 支持多监听所有者在 `Bind` 阶段各自单次注册并在 `Init` 统一永久封存操作白名单。
   - 在 [`platform/realtimehub`](../../../extensions/platform/realtimehub/extension.json) 实现 64 分片无全局锁房间中心、有界发送队列与慢消费者熔断踢出（动态连接协程由 Hub 私有 `WaitGroup` 托管，绝不使用 `TaskScope.Go`），默认单机纯内存直通，配置 `integrations/pubsub` 后零代码跨副本互通。
   - 新增独立进程 [`cmd/realtime-gateway`](../../../cmd/realtime-gateway/main.go)（选集 [`realtimegateway`](../../../extensions/catalog/realtimegateway/profile.json)），并与单机 `serverfull` 兼容共存。
2. **多副本分布式适配器与独立重任务进程（`integrations/{pubsub,cachestore,ratestore}` + `platform/cachecoord` + `cmd/async-worker`）**：
   - 在 `contracts/infra/` 定义厂商中立契约 `realtime.broker@1`、`cache.remote@1`、`admission.store@1`、`push.sender@1`、`translate.provider@1`、`captcha.provider@1`、`search.{index,embedder}@1` 与 `contentfilter.*@1`。
   - 全部多副本适配器默认缺省关闭、保持单机零额外中间件开箱即用；配置后 [`platform/cachecoord`](../../../extensions/platform/cachecoord/extension.json) 自动启用 L1+L2 二级缓存与跨节点失效，[`platform/webpolicy`](../../../extensions/platform/webpolicy/extension.json) 自动将 9 类准入（含新增 `admission.OpenAPI`）委托至 `integrations/ratestore` 滑动窗口。
   - [`system/jobs`](../../../extensions/system/jobs/extension.json) 扩展 `QueueHeavy` 与 `robfig/cron/v3` 调度器，新增独立无 HTTP 守护进程 [`cmd/async-worker`](../../../cmd/async-worker/main.go)（选集 [`asyncworker`](../../../extensions/catalog/asyncworker/profile.json)）承接两轮零误判孤儿媒体自动回收（`domains.assets.orphan-gc`）、榜单衰减、邮件摘要、热搜防刷、报表导出、年度报告、反刷清洗与 BI 留存聚合，严格保持与公网 `serverfull` 进程解耦隔离。
3. **全站统一动态控制台配置与特性开关控制面（`contracts/infra/runtimecfg` + `domains/site/runtimeconfig`）**：
   - 通过反转被动槽 `runtimecfg.schemas@1` 聚合 25+ 个业务与安全命名空间 Schema，支持管理端热更新校验、跨节点 `hotcache` 失效广播、一键熔断 Feature Flags（UID 哈希比例/角色/白名单灰度）以及响应安全头（`webpolicy.security-headers@1`）动态覆写。
4. **平台守卫四槽扩展与双单元无环拆分（`platform/sessionguard` + `platform/contentfilter` + `domains/community/vanity`）**：
   - [`platform/sessionguard`](../../../extensions/platform/sessionguard/extension.json) 新增四个 `0..1` 可选槽：`sessionguard.pat-resolver@1`（[`identity/pats`](../../../extensions/domains/identity/pats/extension.json) 贡献，自动强制 `admission.OpenAPI` 限流）、`sessionguard.capability-guard@1`（[`community/moderation`](../../../extensions/domains/community/moderation/extension.json) 贡献）、`sessionguard.captcha-guard@1`（[`community/riskcontrol`](../../../extensions/domains/community/riskcontrol/extension.json) 贡献）与 `sessionguard.level-guard@1`（[`community/growth`](../../../extensions/domains/community/growth/extension.json) 贡献）。
   - [`platform/contentfilter`](../../../extensions/platform/contentfilter/extension.json) 封装 `BobuSumisu/aho-corasick` + `siongui/gojianfan` + Unicode NFKC 归一化，支撑全站四级敏感词热更新。
   - [`community/vanity`](../../../extensions/domains/community/vanity/extension.json) 按双单元拆分（`domains.vanity.allocator-policy` 仅依赖数据库提供无锁 `atomic.Pointer` O(1) 跳跃策略 `vanity.id-policy@1`，`domains.vanity.http` 消费 `accounts.vanity-uid@1` 执行原子 `SwapUID` 换号），彻底规避静态环依赖。
5. **跨叶零耦合多态协作与复式硬币账本统一**：
   - 新增 `feed.sources@1`、`search.sources@1`、`notifications.inbox@1`、`moderation.targets@1`、`risk.rollback-hooks@1`、`syndication.sources@1` 与 `analytics.collectors@1` 反转槽，确保新增的 `circles`、`notifications`、`discovery`、`search`、`topics`、`studio`、`growth`、`vanity`、`playgrounds`、`moderation`、`riskcontrol`、`translation`、`operations`、`pats`、`openplatform`、`federation`、`auditquery`、`analytics`、`oembed`、`bookmarks` 全部单叶自治且物理可删。
   - [`community/growth`](../../../extensions/domains/community/growth/extension.json) 提供复式借贷硬币总账 `growth.coins@1`，与 [`community/reactions`](../../../extensions/domains/community/reactions/extension.json) 投币钱包及 [`site/operations`](../../../extensions/domains/site/operations/extension.json) 征稿奖励账本统一对账。
6. **强制 5 语种架构守卫升级与按需翻译代理**：
   - 全仓所有 HTTP 业务叶与 3 个平台叶统一完备覆盖 `en`、`zh-Hans`、`zh-Hant`、`ja`、`ko` 5 语种，[`tests/arch/i18n_guard_test.go`](../../../tests/arch/i18n_guard_test.go) 与 [`tests/arch/modern_api_guard_test.go`](../../../tests/arch/modern_api_guard_test.go) 升级为强制 5 语种 100% 键与占位符对齐门禁（经红灯负向对照验证）。
7. **审计只读检索契约与开放生态默认安全边界**：
   - [`system/auditstore`](../../../extensions/system/auditstore/extension.json) 暴露 `audit.reader@1` 供 [`site/auditquery`](../../../extensions/domains/site/auditquery/extension.json) 在严格 `RequireBearerOnly` 下提供分页检索、防公式注入 CSV/NDJSON 导出与自审计；[`community/federation`](../../../extensions/domains/community/federation/extension.json)（ActivityPub / AT Protocol）默认关闭并由 `runtimecfg` 热启停，出站 Webhook 与联邦请求全程走 `outboundhttp.safe-client@1` 防 SSRF。
8. **纯 Go 零 CGO 宽松许可开源库优先原则**：
   - 引入 16 个纯 Go 零 CGO 且全部位于 10 项宽松 SPDX 白名单的成熟开源库：`coder/websocket`、`redis/go-redis/v9`、`nats-io/nats.go`、`SherClockHolmes/webpush-go`、`sideshow/apns2`、`golang-jwt/jwt/v5`、`mmcloughlin/geohash`、`mozillazg/go-pinyin`、`agnivade/levenshtein`、`corona10/goimagehash`、`BobuSumisu/aho-corasick`、`siongui/gojianfan`、`go-pdf/fpdf`、`gorilla/feeds`、`robfig/cron/v3`、`go-fed/httpsig`（主动避开传递引入 GPL-2.0 的 `opencc/cedar-go` 依赖）。

## Alternatives considered

- **将 WebSocket/SSE 长连接直接复用到 `system.http.accept` 端口**：否决。会污染短 RPC 延迟与超时中间件并在停机时触发微内核 `retained` 泄漏。
- **在 `serverfull` 在线进程中直接执行孤儿媒体全库盘点与销毁**：否决。违反 `datamaintain` 公网/离线维护隔离红线，并会在高峰期引发不必要的全集合扫描；将其归口至 `cmd/async-worker` 并仅在 `serverfull` 保留 `assets.gc` 配置 Schema 是更清晰的边界。
- **为各新叶各自建立独立配置表或硬编码常量**：否决。导致控制台碎片化且无法热切换；统一收敛至 `site/runtimeconfig` Schema 注册表与 Feature Flags 引擎可实现一处治理全站生效。

## Consequences

- **正向收益**：后端扩展矩阵扩展至四象限 **97 个自治叶**、**10 份静态选集**与 **9 个零 CGO 可执行进程**，契约表面平滑增长至 **716 条 OpenAPI 3.1 1:1 路由**、**268 个 BSON 模型**、**59 个配置单元**与 **49 处确定性库初始化**，对既有公开接口与数据模型保持 **`breakingCount: 0`**；全部 5 语种门禁、双架构构建、许可证白名单与静态边界守卫全部全绿通过。
- **权衡与约束**：
  - 单机部署默认仅需 MongoDB 副本集即可启动全部核心与实时功能；进入多副本水平扩容后，需按需配置 `PUBSUB_*`、`CACHESTORE_*`、`RATESTORE_*`、`SEARCH_INDEX_*` 并独立拉起 `cmd/realtime-gateway` 与 `cmd/async-worker`。
  - 外部通道（WebPush/APNs/FCM、机器翻译、第三方人机验证、远端 Embedding、ActivityPub 联邦）未配置或未在控制台开启时均默认安全降级或关闭，运维按需在环境变量与控制台启用。
