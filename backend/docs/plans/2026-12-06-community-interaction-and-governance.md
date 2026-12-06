# Plan: 单叶自治社区互动与众包治理积木（阶段二 · Batch C1–C4）

Status: proposed

> 进展说明：Batch C1（`video/comments` 两层楼中楼与多态目标底座）与 Batch C2（`community/moments` 图文动态）已完成落地并转入常驻架构与已实现清单；Batch C3（`notifications`）与 Batch C4（`moderation`）仍待后续排期实施。

[← 社区演进总览](community-evolution-roadmap.md) · [阶段一 ADR](../changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) · [下一篇：独立实时长连接网关与多副本扩容蓝图 →](2026-12-06-realtime-gateway-and-scaling.md)

## Problem

在阶段一补齐闭环与性能底座之后，对照一个能形成自发互动、留存反馈与社区自治的在线视频与图文社区，当前 20 个业务域叶还缺少四块核心产品积木：

1. **评论讨论扁平单一**：[`video/comments`](../../extensions/domains/video/comments/internal/store/comments.go#L72-L84) 目前只有单层扁平列表，无法在某条热门评论下展开楼中楼对话串；同时创作者只有发视频一种表达方式，缺少轻量的图文日常动态与话题讨论载体，低频更新的 UP 主难以维持粉丝活跃度。
2. **互动缺少回响闭环**：用户被回复、被点赞、收到新粉丝、被 `@` 提及、或稿件过审/被驳回/被处置时，后端没有任何站内通知中心或提醒记录，社区互动形不成“发出去 → 有回应 → 再回来”的正循环。
3. **社区治理全靠人工大海捞针**：没有用户举报工单与重复举报归并机制，违规视频、评论、弹幕、动态与恶意账号只能等管理员手动巡检发现，处置完成后也无法自动向举报人与被处置人回传结果。
4. **多团队并行扩展时的架构守卫约束**：若新增能力不严格遵守单叶自治，很容易撞上仓库现有的自动化红线——包括 [`ownership_test.go`](../../tests/arch/ownership_test.go#L26-L234) 的集合独占禁令、[`imports_test.go`](../../tests/arch/imports_test.go#L129-L138) 的零跨叶导入禁令、[`i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go#L86-L140) 的两段键名规则（`^<leaf>\.[a-z0-9_]+$`）、[`domain_copy_removal_test.go`](../../tests/arch/domain_copy_removal_test.go#L42-L54) 的 `en.json` 平面字符串要求，以及 [`audit_declarations_test.go`](../../tests/arch/audit_declarations_test.go#L13-L43) 的审计目标类型编译期字面量规则。

## Proposal

本提案归属**阶段二（零外部新中间件，全部基于现有微内核、MongoDB 与单叶自治模型落地）**，拆分为 **1 次原叶升级 + 3 枚完全独立自治的新业务叶（Batch C1–C4）**。新增三叶各自持有独立目录、私有集合、`openapi.yaml` 与 `internal/locales/{en,zh-Hans}.json`，物理删除任意一枚目录即可 100% 净退，不影响主站其余业务。

### Batch C1：评论区升级两层楼中楼对话串（原叶 `domains/video/comments`）
1. **清晰克制的二层数据模型（兼容存量扁平评论）**：
   - 在 `video-comments` 文档追加可选字段（向后 100% 兼容存量数据，旧评论全部视作根评论）：
     - `rootCommentId` (`string`, 根评论为空字符串，子回复指向所属根评论 `commentId`)
     - `parentCommentId` (`string`, 直接回复的目标评论 ID)
     - `replyToAccountId` / `replyToUid`（被回复人标识，前端渲染“回复 @某人”）
     - `replyCount` (`int64`, 根评论下有效子回复计数，原子 `$inc` 维护，零实时 `CountDocuments`)
     - `tombstoned` (`bool`, 含子回复的根评论被删除时置 `true` 并清空正文，保留楼层号与对话上下文；无子回复时直接归档至 `removed-video-comments`)。
   - **楼层号语义**：只有根评论分配单调不可篡改 `floor`，子回复不争抢视频主楼层号（既符合用户直觉，又把热点评论区回复流量从视频楼层计数器上进一步分流）。
   - **索引补齐**：`video-comments` 新增 `(videoUuid: 1, rootCommentId: 1, floor: 1)` 与 `(rootCommentId: 1, createdAt: 1, commentId: 1)`。
2. **接口与分页策略**：
   - `GET /api/v1/videos/{videoRef}/comments`：默认只查根评论（`rootCommentId: ""`），支持 `sortBy=floor|createdAt|upvotes`；每条根评论可选内联最多 2~3 条预览回复（一次批量查询按 `rootCommentId: {$in: pageRootIDs}` 水合，禁止 N+1 查询）；
   - `GET /api/v1/comments/{commentId}/replies`：使用**游标分页**（`cursor` + `limit`）按时间顺序拉取该楼中楼对话串；
   - `POST /api/v1/videos/{videoRef}/comments`：请求体新增可选 `parentCommentId` 与 `mentionUids`；若传入 `parentCommentId` 指向某条子回复，服务端自动解析其 `rootCommentId` 挂到同一主楼下，保证深度恒为两层。

### Batch C2：图文日常动态与话题广场（独立新叶 `domains/community/moments`）
1. **目录与单叶自治边界**：
   - 落位：`backend/extensions/domains/community/moments/`（Manifest ID：`domains.moments`）；
   - 私有集合（严格独占）：`community-moments`（正文、最多 9 张图片对象名、关联视频可选引用 `linkedVideoUuid`、话题标签列表 `topics`、赞/评聚合计数、审核与可见状态）、`removed-moments`、`moment-votes`、`moment-comments`（或独立轻量回复表，不与 `video-comments` 混表）。
   - 路由族（全部自带 `openapi.yaml` 与 `internal/locales/{en,zh-Hans}.json`，词条键严格遵守 `moments.<snake>`）：
     - `POST /api/v1/moments/image-upload-sessions`（签发图文配图直传 `UploadGrant`）
     - `POST /api/v1/moments`、`GET /api/v1/moments`（按话题 `?topic=` 或全站最新游标浏览）、`GET /api/v1/moments/{momentId}`、`DELETE /api/v1/moments/{momentId}`
     - `PUT/DELETE /api/v1/moments/{momentId}/vote`
     - `GET/POST /api/v1/moments/{momentId}/comments`、`DELETE /api/v1/moments/comments/{commentId}`
     - `DELETE /api/v1/admin/moments/{momentId}`（权限码 `admin.moments.moderate`，写审计 `audit.Define("moments.admin.delete")`）。
2. **与 `library/assets` 和 `community/feed` 的零耦合对接**：
   - **图片直传双账本**：在 `domains/library/assets` 新增极薄可选单元 `domains.assets.moments`，对外提供目的隔离端口 `assets.moment-image@1`（`purpose: "moment-image"`）；`moments` 事务提交时用 `assets.references@1` 将多张图片挂接至 `entity = "moment/" + momentId, slot = "image/0..8"`，并向 `assets.uses@1` 贡献离线盘点扫描器——删掉 `moments` 目录后 `datamaintain` 自动剔除该扫描器，0 残留。
   - **与关注动态流自然融合而不耦合 `videos`**：`moments` 暴露窄游标读端口 `moments.author-feed@1`（与 `videos.author-feed@1` 签名对称）；[`community/feed`](../../extensions/domains/community/feed/extension.json) 以 `"optional": true, "fallback": "empty"` 消费 `moments.author-feed@1`。
     - `GET /api/v1/feed?kind=videos|moments|all&cursor=...&limit=20`：当 `kind=all` 时，`feed` 编排层用游标分别向 `videos` 和 `moments` 各取 `limit+1` 条，在内存按 `(createdAt DESC, id DESC)` 做 O(limit) 二路归并并返回复合游标——`videos` 与 `moments` 互不知晓，物理删掉 `moments` 后 `feed` 自动退化为纯视频动态流。

### Batch C3：通知中心与 `@` 提醒（独立新叶 `domains/community/notifications`）
1. **目录、私有存储与路由契约**：
   - 落位：`backend/extensions/domains/community/notifications/`（Manifest ID：`domains.notifications`）；
   - 私有集合：`user-notifications`（含 `notificationId` UUIDv7、`recipientAccountId`、`category` [`reply`|`vote`|`follow`|`mention`|`system`]、`eventKey`、`actorAccountId`、`targetKind`、`targetId`、`params` 语义参数、`readAt`、`createdAt`，索引 `(recipientAccountId, createdAt DESC, notificationId DESC)` 与 `(recipientAccountId, readAt, category)`）以及 `user-notification-counters`（原子维护未读数，消除红点轮询全表 `CountDocuments`）；
   - 路由族（词条键严格遵守两段格式 `notifications.<snake>`，平面字符串满足 `domain_copy_removal_test.go`）：
     - `GET /api/v1/me/notifications`（游标分页，支持 `?category=` 与 `?unreadOnly=true`）
     - `GET /api/v1/me/notifications/unread-count`（返回总数与分类未读数）
     - `POST /api/v1/me/notifications/{notificationId}/read`、`POST /api/v1/me/notifications/read-all`
     - `DELETE /api/v1/me/notifications/{notificationId}`。
2. **极窄异步投递端口（绝不阻塞主业务事务、删叶即净退）**：
   - `notifications` 提供纯语义写入端口 `notifications.inbox@1`（方法：`Enqueue(ctx, NoticeEvent) error`），内部使用类似 `library/history` 的**有界非阻塞内存队列 + 受监督后台批量写入协程 + `host.Unit.Quiesce` 关停排空**（支持同类点赞合并去重，如“张三等 12 人赞了你的评论”）。
   - `comments`、`votes`、`relationships`、`moments`、`videos`（过审/驳回）、`accounts`（禁言/封禁）、`moderation`（举报结果）均以 **`"optional": true, "fallback": "empty"`** 消费 `notifications.inbox@1`，且**只在自身主事务提交成功后**调用；物理删除 `notifications` 叶后，所有业务叶编译与运行零感知。
3. **`@` 提及解析与多语言/时区联动**：
   - 在 `domains/identity/profiles` 补一条极窄批量端口 `profiles.usernames@1`（支持按规范化 `username` 批量查 `ProfileCard`）；由于 [`username.go`](../../extensions/domains/identity/profiles/internal/profile/username.go#L11-L34) 允许用户名包含单个空格，评论/动态提交接口同时支持前端传入结构化 `mentionUids`（单条上限 10 人，过滤自提及与双向拉黑用户），避免纯文本正则误解析。
   - **i18n 与时区**：站内通知接口读取 `transport.AcceptedLocales(r.Context())` 用 `notifications/internal/locales/{en,zh-Hans}.json` 渲染短文案；对面向异步离线通道（如未来开启的邮件摘要）则消费 [`profiles.preferences@1`](../../extensions/domains/identity/profiles/api/views.go#L32-L42) 获取接收者持久 `Locale` 与 `Timezone`（需批量渲染时将 `profiles.preferences` 兼容升级至 `1.1.0` 增加 `BatchByAccountIDs`），并按需接入 `platform/expression` 富模板。

### Batch C4：社区众包举报工单与审核处置闭环（独立新叶 `domains/community/moderation`）
1. **目录、私有存储与重复举报归并**：
   - 落位：`backend/extensions/domains/community/moderation/`（Manifest ID：`domains.moderation`）；
   - 私有集合：
     - `moderation-cases`（**按 `(targetKind, targetId)` 聚合的待审工单**，包含 `caseId`、`targetKind` [`video`|`comment`|`danmaku`|`moment`|`user`]、`targetId`、`targetAuthorAccountId`、`status` [`open`|`in_review`|`resolved`|`dismissed`]、`reportCount`、`reasonCounts`、`latestReportedAt`、`priorityScore`）
     - `moderation-reports`（单次举报明细，设唯一索引 `(caseId, reporterAccountId)` 防止同一用户对同一目标刷举报）
     - `moderation-actions`（管理员处置流水与依据，不可篡改）。
   - 路由族（遵循 `admin.moderation.read` / `admin.moderation.write` 权限码规范）：
     - 用户端：`POST /api/v1/reports`（受 `admission.Guarded` 限流；支持对视频、评论、弹幕、动态、用户发起举报）、`GET /api/v1/me/reports`（查看本人提交的举报与处理进展）；
     - 管理端：`GET /api/v1/admin/moderation/cases`（按状态/类型/举报数排序分页）、`GET /api/v1/admin/moderation/cases/{caseId}`（聚合目标内容快照与举报明细）、`POST /api/v1/admin/moderation/cases/{caseId}/resolve`（一次性完成“驳回举报”或“下架目标内容 + 可选对作者施加阶梯禁言/封禁”）。
2. **跨叶零耦合联动与审计守卫合规**：
   - `moderation` 以 **`optional: true`** 消费各目标叶提供的极窄只读快照与管理处置端口（`videos.moderation@1`、`comments.moderation@1`、`danmaku.moderation@1`、`moments.moderation@1`、`accounts.restrictions@1`、`notifications.inbox@1`），处置完成后自动通过 `notifications.inbox@1` 向举报人与被处置人发送结果通知（不泄露举报人隐私）。
   - 记录 `audit.recorder@1` 时严格遵守 [`audit_declarations_test.go`](../../tests/arch/audit_declarations_test.go#L13-L43)：对 `targetKind` 使用显式 `switch` 分支传入编译期字符串字面量（`audit.Ref("video", id)` / `audit.Ref("comment", id)` 等），绝不传变量。

## Write & Seam Scopes

本提案按“薄端口先导 → 四叶正交并行”切分，多人可零冲突同步开发：

- **Seam-C0（极薄跨叶窄端口先导分支）**：
  - Write Scopes: `backend/extensions/domains/identity/profiles`（补 `profiles.usernames@1` 与批量偏好读取）, `backend/extensions/domains/library/assets`（补可选单元 `domains.assets.moments` 提供 `assets.moment-image@1`）, `backend/extensions/domains/video/videos`（补 `videos.moderation@1` 窄处置口）
  - Frozen Scopes: `backend/kernel`, `backend/contracts`, `backend/extensions/system`, `backend/extensions/platform`
  - Touched Seams: `profiles.usernames@1`, `profiles.preferences@1.1`, `assets.moment-image@1`, `videos.moderation@1`
- **四条正交并行分支（挂 `-depends seam-c0`）**：
  - **Branch C1 (`comments`)**: `backend/extensions/domains/video/comments`（楼中楼模型、游标回复路由、暴露 `comments.moderation@1`）
  - **Branch C2 (`moments` + `feed`)**: `backend/extensions/domains/community/moments`（全新叶）+ 最后合流阶段小改 `backend/extensions/domains/community/feed`（可选接 `moments.author-feed@1`）
  - **Branch C3 (`notifications`)**: `backend/extensions/domains/community/notifications`（全新叶，产出 `notifications.inbox@1`；其余叶接入 `optional` 投递可在各自小提交完成）
  - **Branch C4 (`moderation`)**: `backend/extensions/domains/community/moderation`（全新叶，可选消费各域处置口与通知口）
- **公共热点再生文件**：`backend/extensions/catalog/{serverfull,datamaintain}/profile.json`、`catalog_gen.go`、`backend/docs/specs/surface-lock.json`

## Alternatives considered

- **备选方案 A：把图文动态塞进现有 `video/videos` 叶（通过 `mediaType: "image"` 复用视频表）**
  - 落选原因：视频有 TUS 分片上传、审核发 `videoId` 短码、播放量统计、时间轴弹幕、ES 视频索引恢复等重型状态机；强行塞入图文动态会把两个生命周期截然不同的域耦死在一起，且无法独立裁剪或删叶。独立 `community/moments` 叶 + `feed` 可选二路归并最干净。
- **备选方案 B：建一个全局统一的 `comments` 评论中心同时管理视频评论与图文动态评论**
  - 落选原因：视频评论绑定了 `videoUuid`、单调楼层 `floor` 与视频 UP 主删除权限，图文动态需要删叶即净退；若共用 `video-comments` 集合，删除 `moments` 后会在视频评论表留下孤儿数据。各自私表 + 各自自治完全符合“删叶 100% 净退”。
- **备选方案 C：把站内通知做成强一致同步写库（与评论/点赞放在同一个 MongoDB 事务里）**
  - 落选原因：跨叶共享写事务会强制耦合集合生命周期且拖慢热点点赞/评论主链路；且点赞通知需要短窗合并去重。采用主事务提交后投递有界异步队列 + `Quiesce` 排空，既保主链路高吞吐又保正常停机零丢消息。

## Verification

1. **L1 定向快反（每个新叶开发期）**：
   - `go test -count=1 -short ./extensions/domains/video/comments/...`
   - `go test -count=1 -short ./extensions/domains/community/{moments,notifications,moderation,feed}/...`
   - `go run ./tools/testgate -tier=l1 -pkgs=./tests/arch`（重点检验 `i18n_guard_test.go`、`ownership_test.go`、`modern_api_guard_test.go`、`audit_declarations_test.go`、`quadrant_graph_test.go` 全绿）
2. **L2 批次影响面与物理删叶验证**：
   - `go run ./tools/testgate -tier=auto -git-base main -with-mongo -with-removal`
   - **必测物理删叶净退（四环闭环）**：分别删除 `domains/community/moments`、`domains/community/notifications`、`domains/community/moderation` 后通过 `TestDomainExpressionPhysicalRemoval` 冷构建校验（0 路由、0 词条、0 依赖残留）；
   - **功能闭环校验**：楼中楼 2 层归并 + 墓碑删除；多图动态直传 + `datamaintain` 资产盘点一致 + `feed?kind=all` 游标无重复无遗漏；同一用户重复举报归并为同一工单且防刷计数；处置后自动下架内容、写入审计日志并投递多语种通知。
   - `go run ./tools/surfacecheck check` + `record`；`extcatalog openapi -profile serverfull` 导出校验；`node tools/doccheck/check.mjs`。
3. **L3 阶段二收官终验**：`make verify`、`make race`、`make release-audit`、`make doccheck`。

## Risks

- **通知异步队列在进程硬崩溃（SIGKILL/OOM）时丢失未落盘内存事件**：优雅停机（SIGTERM）会通过 `Quiesce` 100% 排空内存队列；仅机器突然断电时可能丢失最近几百毫秒的点赞/回复提醒（对社区通知属可接受的尽力投递；关键审核/封禁处置结果同步落盘不丢）。
- **`en.json` 复数格式与 `domain_copy_removal_test.go` 兼容性**：如审计所见，[`domain_copy_removal_test.go`](../../tests/arch/domain_copy_removal_test.go#L42-L54) 当前按 `map[string]string` 解析 `en.json`。阶段二所有新叶词条先严格采用平面字符串（如 `"notifications.vote_batch": "{actor} and {others} others liked your comment"`）避开不必要改动；若未来确需 CLDR 复数对象，须先单独升级该守卫测试。
- **二路归并 Feed 的深翻页成本**：`kind=all` 游标归并要求游标同时携带 `(lastTime, lastVideoId, lastMomentId)` 或基于统一时间戳 + 源优先级决胜键，需在单元测试覆盖“同毫秒视频与动态并发发布”的边界，确保分页零重复、零漏条。
- **跨叶端口膨胀风险**：`moderation` 需对接多个目标叶，必须严格把各域暴露的 `*.moderation@1` 限制在“取精简审核快照 + 按 ID 管理员下架”两个方法内，绝不把内部存储结构暴露到 `api/`。
