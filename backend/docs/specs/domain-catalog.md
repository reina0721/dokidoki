# 五大业务域 34 叶全景目录

[← 上一篇：去中心化全量 i18n 与表达规范](i18n-and-expression.md) · [文档中心](../README.md) · [下一篇：标准运行配置字典 →](configuration.md)

后端全部业务规则按五个领域大类划分为 **34 个独立自治扩展叶**（位于 `backend/extensions/domains/`）。本页汇总全站逻辑业务主键规范，以及每一枚业务叶的职责、公开跨叶能力端口、现代 `/api/v1` 资源路由族与叶内 OpenAPI 3.1 契约入口。

---

## 一、全站逻辑业务 ID 与内外主键解耦规范

1. **内部稳定关系主键（统一小写 UUIDv7）**：
   - 生成器位于 [`contracts/infra/entropy/uuidv7.go`](../../contracts/infra/entropy/uuidv7.go)（RFC 9562 时间单调递增，兼具 B-Tree 索引局部性与存储引擎中立性）。
   - 覆盖 `accountId`、`videoUuid`、`sessionId`、`commentId`、`danmakuId`、`feedGroupId`、`blockRuleId`、`roleId`、`permissionId`、`assetId`、`invitationId`、`momentId`、`articleId`、`anthologyId`、`collectionId`、`subtitleId`、`exportId`、`badgeRequestId`。
   - **铁律**：全站所有跨叶持久化外键与资产归属一律绑定不可变的 **`accountId`** 与 **`videoUuid`**，严禁将对外展示短号作为跨叶存储外键。
2. **公开社区短号（正整数 `int64`）**：
   - 覆盖面向用户分享 URL 与社区顺位文化的四个实体：`uid`（用户号）、`videoId`（已发布视频号）、`tagId`（标签号）、`favoriteId`（收藏夹号），以及视频内单调递增不可篡改的评论楼层号 `floor`。
   - 视频在草稿与待审阶段仅持有 `videoUuid`（MongoDB 采用部分唯一索引 `{videoId: {$gt: 0}}`），首次通过审核正式发布时再经策略化发号器分配 `videoId`，杜绝废稿抢号并为后续[高可玩性编号体系](../plans/playful-ids-and-community.md)预留无损升级空间。

---

## 二、业务域扩展叶职责、公开端口与路由契约总表

### 1. 身份与访问控制（`domains/identity/` · 10 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`identity/accounts`](../../extensions/domains/identity/accounts/extension.json) (`domains.accounts`) | 动态注册准入（`invite_only`/`open`/`quiz_pass`）与入站答题、邮箱/UID/用户名统一登录与魔法链接核销、Argon2id 密码校验、脱敏 IP + GeoIP + 可信设备 + 异地预警多设备会话、冷静期自助停用匿名化与逝者纪念账号保护态、账号阶梯禁言/封禁及 `UIDAllocator`。 | `accounts.directory@1`、`accounts.credentials@1`、`accounts.passwords@1`、`account.factor@1`、`accounts.roles@1`、`accounts.session-lock@1`、`accounts.issuer@1`、`accounts.registration@2`、`accounts.direct-session@1`、`accounts.restrictions@1`、`accounts.lifecycle@1` | `/api/v1/auth/{register,login,logout,session,password-reset,magic-link/verify,registration-policy,entrance-quiz}`、`/api/v1/accounts/availability`、`/api/v1/me/{email,password,sessions*,deactivation}`、`/api/v1/admin/{registration-policy,entrance-quiz*,users/{uid}/{restriction,memorialize}}` · [`openapi.yaml`](../../extensions/domains/identity/accounts/openapi.yaml) |
| [`identity/verification`](../../extensions/domains/identity/verification/extension.json) (`domains.verification`) | 邮箱验证码预留与持久投递账本、9 语种多段验证/魔法链接/登录预警邮件模板、魔法链接单次令牌、TOTP 绑定/确认与恢复码单次 CAS 核销。 | `verification.runtime@1`、`verification.proof@2`、`verification.templates@1`、`verification.mail@1`、`verification.committed-delivery@1`、`verification.delivery-statements@1`、`verification.factor-storage@1`、`verification.magic-link@1`、`verification.security-alert@1` | `/api/v1/auth/{2fa/status,magic-link}`、`/api/v1/me/2fa*`、`/api/v1/verification/email-codes` · [`openapi.yaml`](../../extensions/domains/identity/verification/openapi.yaml) |
| [`identity/profiles`](../../extensions/domains/identity/profiles/extension.json) (`domains.profiles`) | 个人公开资料、资料卡 L1 缓存、冷启动兴趣与推荐关注、头图直传与焦点裁切、置顶代表作、外链 DNS TXT / `rel="me"` 验证、IP 属地投影、在线状态与限时心情、最近访客与隐身访问、细粒度交互/收录隐私（含 `likes`/`coins` 与 `X-Robots-Tag`）及管理台审核。 | `profiles.cards@1`、`profiles.preferences@1`、`profiles.seed@1`、`profiles.names@1`、`profiles.username-lookup@1`、`profiles.relationship-privacy@1`、`profiles.interaction-privacy@1`、`profiles.ip-region@1`、`profiles.operations@1`、`profiles.comment-sender@1`、`profiles.uploader-check@1` | `/api/v1/me`、`/api/v1/me/{profile,settings,onboarding,banner-upload-sessions,pinned-works,external-links*,presence,visitors}`、`/api/v1/onboarding/recommendations`、`/api/v1/users/{uid,availability}`、`/api/v1/admin/users*` · [`openapi.yaml`](../../extensions/domains/identity/profiles/openapi.yaml) |
| [`identity/rbac`](../../extensions/domains/identity/rbac/extension.json) (`domains.rbac`) | 基于逻辑权限码的角色定义、权限绑定、权限 L1 缓存与直查主库端口、用户角色指派（降权自动踢会话）与引用冲突保护（`409`）。 | `rbac.path@1`、`rbac.direct-path@1`、`rbac.effective-paths@1`、`rbac.repository@1` | `/api/v1/admin/rbac/{permissions,roles}*`、`/api/v1/admin/users/{uid}/roles` · [`openapi.yaml`](../../extensions/domains/identity/rbac/openapi.yaml) |
| [`identity/invitations`](../../extensions/domains/identity/invitations/extension.json) (`domains.invitations`) | 邀请码冷却期签发（`429` + `Retry-After`）、可用性核验、注册事务原子认领、管理端反查与吊销。 | `invitations.claim@1`、`invitations.repository@1` | `/api/v1/me/invitations`、`/api/v1/invitations/{code}/availability`、`/api/v1/admin/invitations/{code}` · [`openapi.yaml`](../../extensions/domains/identity/invitations/openapi.yaml) |
| [`identity/avatars`](../../extensions/domains/identity/avatars/extension.json) (`domains.avatars`) | 个人头像直传会话预约与配额准入签发（统一 `UploadGrant`）。 | *（纯传输入口叶）* | `POST /api/v1/avatars/upload-sessions` · [`openapi.yaml`](../../extensions/domains/identity/avatars/openapi.yaml) |
| [`identity/compliance`](../../extensions/domains/identity/compliance/extension.json) (`domains.compliance`) | 实名认证核验、年龄分级与青少年模式（PIN、夜间宵禁、每日时长配额与青少年内容池隔离），向 `platform/sessionguard` 贡献合规评估器。 | `compliance.store@1`（并贡献 `sessionguard.compliance-evaluator@1`） | `/api/v1/me/real-name*`、`/api/v1/me/youth-mode*` · [`openapi.yaml`](../../extensions/domains/identity/compliance/openapi.yaml) |
| [`identity/dataexport`](../../extensions/domains/identity/dataexport/extension.json) (`domains.dataexport`) | 接收全站 `dataexport.sources@1` 贡献，经 `system/jobs` 异步打包 AES-256 加密个人全量数据 ZIP 并签发 15 分钟受限下载链接。 | `dataexport.store@1`（并接收 `dataexport.sources@1`） | `/api/v1/me/data-exports*` · [`openapi.yaml`](../../extensions/domains/identity/dataexport/openapi.yaml) |
| [`identity/badges`](../../extensions/domains/identity/badges/extension.json) (`domains.badges`) | 官方认证体系（黄 V / 蓝 V / 领域行家）申请工单、管理端审批授予/撤销与 L1 缓存认证标识输出。 | `badges.store@1`、`badges.summary@1` | `/api/v1/me/verification-badge*`、`/api/v1/users/{uid}/badge`、`/api/v1/admin/verification-badges*` · [`openapi.yaml`](../../extensions/domains/identity/badges/openapi.yaml) |
| [`identity/decorations`](../../extensions/domains/identity/decorations/extension.json) (`domains.decorations`) | 数字装扮目录、个人装扮背包、有效期核验、槽位佩戴投影（L1 缓存）与评论表情包校验。 | `decorations.store@1`、`decorations.equipped@1`、`stickers.validate@1` | `/api/v1/decorations/catalog`、`/api/v1/me/decorations*`、`/api/v1/users/{uid}/decorations`、`/api/v1/admin/decorations*` · [`openapi.yaml`](../../extensions/domains/identity/decorations/openapi.yaml) |

### 2. 社区关系与内容载体（`domains/community/` · 8 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`community/blocking`](../../extensions/domains/community/blocking/extension.json) (`domains.blocking`) | 用户屏蔽、隐藏、标签、多语种关键词与预编译 `regexp2`（5ms 超时）规则 CRUD、账号级策略 L1 缓存、全站双向可见性过滤及拉黑自动联动双向取关。 | `blocking.content-policy@1`、`blocking.relations@1`、`blocking.store@1` | `GET/POST /api/v1/me/blocks`、`DELETE /api/v1/me/blocks/{ruleId}` · [`openapi.yaml`](../../extensions/domains/community/blocking/openapi.yaml) |
| [`community/relationships`](../../extensions/domains/community/relationships/extension.json) (`domains.relationships`) | 幂等关注/取关（含批量关注）、互关与关注时长查询、预聚合非负计数（`relationship-counters` 与离线对账）、无环双向取关薄写口及从库分页列表。 | `relationships.following@1`、`relationships.mutual@1`、`relationships.batch-follow@1`、`relationships.feed-authors@1`、`relationships.unfollow@1`、`relationships.store@1` | `PUT/DELETE /api/v1/me/following/{uid}`、`/api/v1/users/{uid}/{relationship-stats,following,followers}` · [`openapi.yaml`](../../extensions/domains/community/relationships/openapi.yaml) |
| [`community/feedgroups`](../../extensions/domains/community/feedgroups/extension.json) (`domains.feedgroups`) | 动态关注分组 CRUD、成员上限与反查成员资格、分组封面直传授权、双向屏蔽核验及管理端待审队列审核。 | `feedgroups.authors@1`、`feedgroups.membership@1`、`feedgroups.repository@1` | `/api/v1/me/feed-groups*`、`POST /api/v1/feed-groups/cover-upload-sessions`、`/api/v1/admin/feed-groups/{pending,{groupId}*}` · [`openapi.yaml`](../../extensions/domains/community/feedgroups/openapi.yaml) |
| [`community/feed`](../../extensions/domains/community/feed/extension.json) (`domains.feed`) | 零数据库直连的纯编排叶：按关注关系或动态分组聚合视频与图文动态（`?kind=all\|videos\|moments` 游标 O(limit) 二路归并），结合 `blocking.content-policy@1` 与 `profiles.cards@1` 输出时间线。 | *（纯编排入口叶）* | `GET /api/v1/feed` · [`openapi.yaml`](../../extensions/domains/community/feed/openapi.yaml) |
| [`community/space`](../../extensions/domains/community/space/extension.json) (`domains.space`) | 接收 `space.works@1` 与 `content.embed-resolvers@1` 贡献，统一提供单用户跨体裁空间搜索分栏聚合与跨叶多态内嵌卡片批量水合。 | `space.work-lookup@1`、`content.embed-lookup@1` | `GET /api/v1/users/{uid}/works` · [`openapi.yaml`](../../extensions/domains/community/space/openapi.yaml) |
| [`community/moments`](../../extensions/domains/community/moments/extension.json) (`domains.moments`) | 短动态与长图文生活笔记 CRUD/审核、1–18 图与 Live Photo 原子绑定、图片坐标锚点、站内多态附件与 POI、带评/快转与墓碑降级、五级可见性守卫。 | `moments.store@1`、`moments.author-feed@1` | `/api/v1/moments*`、`/api/v1/me/moments`、`/api/v1/admin/moments*` · [`openapi.yaml`](../../extensions/domains/community/moments/openapi.yaml) |
| [`community/articles`](../../extensions/domains/community/articles/extension.json) (`domains.articles`) | AST/Markdown 双格式长文、`goldmark`+`bluemonday` XSS 净化与字数/TOC/段落哈希计算、内嵌资源校验、连载文集（Anthology）管理订阅、不可变修订历史 + Diff 对比与读者勘误审核流。 | `articles.store@1` | `/api/v1/articles*`、`/api/v1/me/{articles,anthologies*}`、`/api/v1/anthologies*`、`/api/v1/users/{uid}/anthologies`、`/api/v1/admin/articles*` · [`openapi.yaml`](../../extensions/domains/community/articles/openapi.yaml) |
| [`community/reactions`](../../extensions/domains/community/reactions/extension.json) (`domains.reactions`) | 跨体裁通用点赞与 16 键多元表情反应（预聚合计数 + L1 缓存）、原子投币钱包事务（余额锁/单稿上限 2 币/创作者经验与收益权重/不可变账本）、幂等「一键三连」及隐私受控的赞过/投币分页历史。 | `reactions.store@1` | `/api/v1/reactions/{targetType}/{targetRef}*`、`/api/v1/me/{likes,coins/*}`、`/api/v1/users/{uid}/{likes,coins}`、`/api/v1/admin/users/{uid}/coins/grant` · [`openapi.yaml`](../../extensions/domains/community/reactions/openapi.yaml) |

### 3. 个人资料库与媒体资产（`domains/library/` · 4 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`library/assets`](../../extensions/domains/library/assets/extension.json) (`domains.assets`) | 图片、分片上传与视频预留账本、业务提交所有权强核验（`Attach`）、异步多档衍生图元数据落库（`domains.assets.image-worker`），以及接收 `assets.uses@1` 多提供者离线盘点。 | `assets.avatar@1`、`assets.group-cover@1`、`assets.video-cover@1`、`assets.video-stream@2`、`assets.purpose-upload@1`、`assets.multipart@1`、`assets.metadata@1`、`assets.references@1`、`assets.journal@1` | *（内部领域底座、媒体工作器与维护贡献叶，无直接公开 HTTP 路由）* |
| [`library/mediaedge`](../../extensions/domains/library/mediaedge/extension.json) (`domains.mediaedge`) | 标准分片上传控制面、本地对象存储签名直传与字节 Range 流式下载（`Route.Streaming: true`）及衍生图元数据查询。 | *（纯传输边缘叶）* | `/api/v1/media/{multipart-uploads*,direct/{token},objects/{token},assets/{assetKey}}` · [`openapi.yaml`](../../extensions/domains/library/mediaedge/openapi.yaml) |
| [`library/favorites`](../../extensions/domains/library/favorites/extension.json) (`domains.favorites`) | 个人收藏夹 CRUD、收藏视频增删分页、默认收藏夹一键入夹端口（供三连编排）、公开收藏夹隐私与双向屏蔽保护及数据导出。 | `favorites.repository@1`、`favorites.default-video@1` | `/api/v1/me/favorites*`、`/api/v1/me/favorites/{favoriteId}/videos*`、`/api/v1/users/{uid}/favorites` · [`openapi.yaml`](../../extensions/domains/library/favorites/openapi.yaml) |
| [`library/history`](../../extensions/domains/library/history/extension.json) (`domains.history`) | 分片合并观看缓冲（`coalesce`/`sync`）、分 P 浮点秒级跨设备断点续播高频幂等同步（`playback-progress`）、单条删除/清空、关键词检索与数据导出。 | `history.watch@1`、`history.merge@1`、`history.search@1` | `GET/DELETE /api/v1/me/history`、`PUT/DELETE /api/v1/me/history/{targetType}/{targetId}`、`/api/v1/me/playback-progress*` · [`openapi.yaml`](../../extensions/domains/library/history/openapi.yaml) |

### 4. 视频与实时互动（`domains/video/` · 9 叶）

视频公开寻址同时支持正整数 `videoId` 与无状态可逆版本化短码 `DK1...`（编解码实现见 [`videos/internal/shortcode/shortcode.go`](../../extensions/domains/video/videos/internal/shortcode/shortcode.go)），草稿与管理端审核统一按 `videoUuid` 寻址。

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`video/videos`](../../extensions/domains/video/videos/extension.json) (`domains.videos`) | 视频私有草稿/提交/定时上架、五级可见性与口令解锁、竖屏短视频与限时快拍自动归档、多人联合投稿握手与多主页挂载、分 P 章节与 OP/ED、100 桶重播拖动高能热力曲线、策略化发号与可逆短码、30s 详情缓存、异步攒批播放量及持久搜索索引恢复。 | `videos.resolver@1`、`videos.cards@1`、`videos.access@1`、`videos.author-feed@1`、`videos.store@1`、`videos.views@1`、`videos.heatmap@1`、`videos.index-*@1` | `/api/v1/videos*`、`/api/v1/me/{videos,stories/archive,video-collaborations*}`、`/api/v1/{shorts,stories,users/{uid}/stories}`、`/api/v1/admin/videos*` · [`openapi.yaml`](../../extensions/domains/video/videos/openapi.yaml) |
| [`video/interactive`](../../extensions/domains/video/interactive/extension.json) (`domains.interactive`) | 互动视频分支剧情节点图谱校验存储、播放图谱下发与多结局达成上报/统计聚合。 | `interactive.store@1` | `/api/v1/videos/{videoRef}/{interactive-graph,endings,endings/stats}` · [`openapi.yaml`](../../extensions/domains/video/interactive/openapi.yaml) |
| [`video/collections`](../../extensions/domains/video/collections/extension.json) (`domains.collections`) | 创作者视频合集/连载剧集 CRUD、分季分集编排、封面资产挂载、独立订阅及内嵌摘要解析。 | `collections.store@1` | `/api/v1/video-collections*`、`/api/v1/me/video-collections*`、`/api/v1/users/{uid}/video-collections` · [`openapi.yaml`](../../extensions/domains/video/collections/openapi.yaml) |
| [`video/transcode`](../../extensions/domains/video/transcode/extension.json) (`domains.transcode`) | 异步 FFmpeg 多码率（360p–4K 60fps、H.264/HEVC/AV1）CMAF HLS/DASH 转码、HDR/EBU R128/多音轨/纯音频流、候选封面与雪碧图清单状态机及 `media-worker` 执行器。 | `transcode.store@1`、`transcode.manifests@1` | `/api/v1/videos/{videoRef}/{transcode*,playback}` · [`openapi.yaml`](../../extensions/domains/video/transcode/openapi.yaml) |
| [`video/subtitles`](../../extensions/domains/video/subtitles/extension.json) (`domains.subtitles`) | 多语种外挂软字幕（SRT/ASS/WebVTT）解析清洗与直传挂载、众包投稿审核及 `media-worker` 异步 ASR 字幕生成任务。 | `subtitles.store@1` | `/api/v1/videos/{videoRef}/subtitles*`、`/api/v1/subtitles/{subtitleId}*` · [`openapi.yaml`](../../extensions/domains/video/subtitles/openapi.yaml) |
| [`video/tags`](../../extensions/domains/video/tags/extension.json) (`domains.tags`) | 多语言 UGC 视频标签创建/编辑、管理端审核删除、批量词条水合（`BatchTermsByIDs`）及 `displayName` 协商投影。 | `tags.cards@1`、`tags.repository@1` | `GET/POST /api/v1/tags`、`PATCH /api/v1/tags/{tagId}`、`DELETE /api/v1/admin/tags/{tagId}` · [`openapi.yaml`](../../extensions/domains/video/tags/openapi.yaml) |
| [`video/votes`](../../extensions/domains/video/votes/extension.json) (`domains.votes`) | 视频赞踩幂等状态设定/撤销、预聚合非负计数（`video-vote-counters` 与离线对账）、5s 汇总 L1 缓存与双向屏蔽核验。 | `votes.summary@1`、`votes.store@1` | `PUT/DELETE /api/v1/videos/{videoRef}/vote` · [`openapi.yaml`](../../extensions/domains/video/votes/openapi.yaml) |
| [`video/comments`](../../extensions/domains/video/comments/extension.json) (`domains.comments`) | 跨体裁多态评论底座（接收 `comments.targets@1`）、两层楼中楼回复/对话串/墓碑占位、综合热度排序与只看作者、置顶/精选/作者赞过与已回复投影、富媒体图片/表情包/时间戳/`@username` 解析、五模式评论准入与先审后发、长文段落级批注及离线对账。 | `comments.store@1`（并接收 `comments.targets@1`） | `/api/v1/comments/{targetType}/{targetRef}*`、`/api/v1/comments/{commentId}*`、`/api/v1/videos/{videoRef}/comments`、`/api/v1/admin/comments/{commentId}` · [`openapi.yaml`](../../extensions/domains/video/comments/openapi.yaml) |
| [`video/danmaku`](../../extensions/domains/video/danmaku/extension.json) (`domains.danmaku`) | 视频弹幕发射、双向屏蔽与文本正则过滤、按播放时间窗口有界加载，以及发送者撤回/UP 主删除/管理员审核清理（归档至 `removed-danmakus`）。 | `danmaku.store@1` | `GET/POST /api/v1/videos/{videoRef}/danmaku`、`DELETE /api/v1/{danmaku,admin/danmaku}/{danmakuId}` · [`openapi.yaml`](../../extensions/domains/video/danmaku/openapi.yaml) |

### 5. 站点探针与受控运维（`domains/site/` · 3 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 路由族与契约片段 |
|---|---|---|---|
| [`site/probes`](../../extensions/domains/site/probes/extension.json) (`domains.probes`) | 进程存活检查（`/healthz`）与合并在途探测的数据库主节点/宿主就绪检查（`/readyz`）。 | *（接收 `probes.readiness@1`）* | `GET /healthz`、`GET /readyz` |
| [`site/secrets`](../../extensions/domains/site/secrets/extension.json) (`domains.secrets`) | 严格 **Bearer-Only（拒收 Cookie）** 的管理端逻辑资源密钥只读查询，强制 RBAC `admin.secrets.read`、显式白名单与安全审计。 | *（消费 `secrets.read@1`）* | `GET /api/v1/admin/secrets/{resource}` · [`openapi.yaml`](../../extensions/domains/site/secrets/openapi.yaml) |
| [`site/systemupdate`](../../extensions/domains/site/systemupdate/extension.json) (`domains.systemupdate`) | 管理端自定义更新源（`Update Feed v1`）持久化与连通性验签预检、新版本与 `minRollbackVersion` 数据库回退门禁判定、后台静默预下载暂存、宿主机多代际升级/回退触发及操作历史对账，写动作强制 `RequireBearerOnly` 与持久审计。 | `systemupdate.store@1` | `/api/v1/admin/system-update/{status,source,source/verify,check,stage,apply,operations}` · [`openapi.yaml`](../../extensions/domains/site/systemupdate/openapi.yaml) |

---

[← 上一篇：去中心化全量 i18n 与表达规范](i18n-and-expression.md) · [文档中心](../README.md) · [下一篇：标准运行配置字典 →](configuration.md)
