# ADR: 异步任务队列、独立媒体处理进程与多体裁社区内容/互动底座

Status: implemented

[← 架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

随着社区后端从单一视频站点演进为涵盖动态注册准入、冷静期匿名化注销、全量加密数据导出、实名与青少年合规、空间外链验证、多模态内容载体（视频/短片/快拍/互动视频/合集、图文与 Live Photo 动态、AST/Markdown 专栏文集）、自适应多码率转码/衍生图/ASR 字幕以及跨体裁多态评论与点赞投币三连的综合社区，原有同步在线服务架构出现四类结构性缺口：

1. **缺少持久异步作业与轻重算力隔离**：离线打包加密 ZIP、冷静期清理、定时上架、快拍到期归档、外链验证与 FFmpeg 4K 转码/雪碧图/ASR 转写若挤在 HTTP 进程内运行，既无重启续跑租约保障，也会使重型 CPU/磁盘转码拖垮在线 API 尾部延迟。
2. **缺少统一对象存储与流式边缘通道**：原有 `imageupload`/`videoupload` 仅支持第三方托管直传，无法满足 S3/R2/MinIO 分片直传、本机私有化磁盘存储及加密归档下载需求；同时 `platform/webpolicy` 统一施加的 1 MiB 请求体上限与固定请求超时会中断大文件直传与字节 Range 下载。
3. **缺少跨体裁解耦协作协议**：空间代表作与跨体裁搜索、动态/长文内嵌卡片水合、跨体裁评论池挂载、全站个人数据导出与冷静期匿名化，若由消费者硬编码导入各内容叶会违反单叶自治与物理可拔除性。
4. **合规与隐私门控分散**：实名年龄分级、青少年模式宵禁/时长配额/内容池隔离、逝者纪念账号保护态与搜索引擎/AI 抓取禁止头（`X-Robots-Tag`）需要在统一认证与传输边缘生效而不反向耦合业务实现。

## Decision

在严守三模块单向依赖、单叶自治、零 CGO 与纯宽松 SPDX 许可证门禁的前提下，确立六项基础架构决策：

1. **基于 MongoDB 原子租约的持久作业底座与双队列轻重分流（`system/jobs` + `cmd/media-worker`）**：
   - 新增系统叶 [`system/jobs`](../../../extensions/system/jobs/extension.json)，利用 MongoDB 服务端时钟 `$$NOW` 原子领取租约、后台心跳续期、指数退避重试、超限转入 `manual` 死信及防重周期调度（`jobs.schedules@1`），关停 `Quiesce` 先停新领单再排空在途作业。
   - 保持 `assemble.Resolve` 单接收者规则：[`serverfull`](../../../extensions/catalog/serverfull/profile.json) 装载 `system.jobs.general-worker` 消费轻量业务任务；新增独立发行选集 [`mediaworker`](../../../extensions/catalog/mediaworker/profile.json) 与零 HTTP 进程入口 [`cmd/media-worker`](../../../cmd/media-worker/main.go)，装载 `system.jobs.media-worker` 独占消费 `media` 队列的 FFmpeg 转码、衍生图与 ASR 转写作业。
2. **中立对象存储与流式边缘路由（`integrations/objectstorage` + `domains/library/mediaedge` + `Route.Streaming`）**：
   - 新增 [`contracts/infra/objectstore`](../../../contracts/infra/objectstore/store.go) 与 [`integrations/objectstorage`](../../../extensions/integrations/objectstorage/extension.json)（基于 `aws-sdk-go-v2/service/s3` 支持 S3/R2/MinIO 分片预签名，另内置本机私有磁盘 HMAC 签名驱动）。
   - 在 [`contracts/transport`](../../../contracts/transport/route.go) 增加 `Route.Streaming` 与 `Layer.SkipStreaming`，使 [`system/http`](../../../extensions/system/http/internal/router/build.go) 自动对流式直传与字节 Range 下载路由跳过 `request-timeout` 等非流式层。
3. **五类反转被动贡献槽打通跨体裁零耦合协作（`contracts/infra/content`）**：
   - 在纯标准库契约 [`contracts/infra/content`](../../../contracts/infra/content/content.go) 定义 `space.works@1`、`content.embed-resolvers@1`、`comments.targets@1`、`dataexport.sources@1` 与 `accounts.cleanup@1`。
   - 内容叶仅向上被动贡献回调，分别由 [`community/space`](../../../extensions/domains/community/space/extension.json)、[`video/comments`](../../../extensions/domains/video/comments/extension.json)、[`identity/dataexport`](../../../extensions/domains/identity/dataexport/extension.json) 与 [`identity/accounts`](../../../extensions/domains/identity/accounts/extension.json) 封存聚合，保证依赖图严格无环且任意业务叶物理删除后 100% 净退。
4. **成熟纯 Go 宽松许可开源库优先原则**：
   - 复用 `aws-sdk-go-v2/service/s3`（S3/R2/MinIO）、`oschwald/maxminddb-golang/v2`（离线 GeoIP）、`yuin/goldmark` + `microcosm-cc/bluemonday`（Markdown 与 XSS 净化）、`sergi/go-diff`（修订 Diff）、`asticode/go-astisub`（SRT/ASS/WebVTT 字幕解析）、`disintegration/imaging` + `golang.org/x/image` + `bbrks/go-blurhash`（图片处理与 BlurHash）、`yeka/zip`（AES-256 加密 ZIP）。所有 67 个链接第三方模块均为纯 Go 零 CGO 且全部位于 10 项宽松 SPDX 许可证白名单内。
5. **合规守卫与防 SSRF 通用化**：
   - [`platform/sessionguard`](../../../extensions/platform/sessionguard/extension.json) 增加可选槽 `sessionguard.compliance-evaluator@1`（由 [`identity/compliance`](../../../extensions/domains/identity/compliance/extension.json) 贡献）与账号生命周期冻结拦截（`deactivating` / `memorialized`），保证未装配合规叶时零副作用退化。
   - [`system/outboundhttp`](../../../extensions/system/outboundhttp/extension.json) 提供防 SSRF 安全获取能力 `outboundhttp.safe-client@1`（在 DNS 解析与 Socket 拨号双层阻断非公网 IP），供 [`identity/profiles`](../../../extensions/domains/identity/profiles/extension.json) 的 `rel="me"` 外链所有权核验复用而不向业务层泄漏 `net/http`。
6. **多态评论原叶演进与独立表态/投币叶分离**：
   - [`video/comments`](../../../extensions/domains/video/comments/extension.json) 原位演进为多态两层楼中楼评论底座（100% 兼容 `/api/v1/videos/{videoRef}/comments`）；跨体裁多元表情反应、原子投币钱包事务与幂等「一键三连」拆分为独立物理可删叶 [`community/reactions`](../../../extensions/domains/community/reactions/extension.json)，避免与既有 `video/votes` 或 `video/videos` 形成耦合环。

## Alternatives considered

- **在 `serverfull` 进程内直接执行 FFmpeg 转码与 ASR**：否决。长耗时高 CPU 子进程会抢占在线请求算力，且发布滚动升级时无法独立调节并发与排空周期。
- **引入外部消息队列（RabbitMQ / Kafka / NATS）承载后台任务**：否决。违背单机与中小规模零额外有状态中间件原则；基于既有 MongoDB 副本集原子租约与 `$$NOW` 时钟已能可靠支撑轻量通用与媒体转码双队列。
- **把投币与三连直接塞入 `video/votes`**：否决。`video/votes` 被 `video/videos` 消费汇总，若再反向依赖 `favorites` 与多体裁作品解析易破坏单叶内聚与物理可删性。

## Consequences

- **正向收益**：后端扩展矩阵平滑扩展至四象限 64 叶、8 份静态选集与 7 个零 CGO 可执行进程（293 条 OpenAPI 1:1 路由、115 个 BSON 模型、29 处确定性库初始化），全部 34 个在线业务叶均通过冷构建物理删除验证（0 字节残留），且契约表面检查确认对既有接口零破坏（`breakingCount: 0`）。
- **权衡与约束**：
  - 启用视频自适应转码、衍生图处理或 ASR 字幕转写时，运维需伴随部署 `cmd/media-worker` 进程并提供 `ffmpeg`/`ffprobe`（及可选 ASR 驱动）与共享 `OBJECT_STORAGE_*` 后端。
  - 离线 GeoIP、实名核验与 ASR 在未配置外部数据库/驱动时均默认优雅降级，上线前需在配置中按需开启。
