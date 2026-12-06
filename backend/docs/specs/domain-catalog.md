# 五大业务域 21 叶全景目录

[← 上一篇：去中心化全量 i18n 与表达规范](i18n-and-expression.md) · [文档中心](../README.md) · [下一篇：标准运行配置字典 →](configuration.md)

后端全部业务规则按五个领域大类划分为 **21 个独立自治扩展叶**（位于 `backend/extensions/domains/`）。本页汇总全站逻辑业务主键规范，以及每一枚业务叶的职责、公开跨叶能力端口、现代 `/api/v1` 资源路由族与叶内 OpenAPI 3.1 契约入口。

---

## 一、全站逻辑业务 ID 与内外主键解耦规范

1. **内部稳定关系主键（统一小写 UUIDv7）**：
   - 生成器位于 [`contracts/infra/entropy/uuidv7.go`](../../contracts/infra/entropy/uuidv7.go)（RFC 9562 时间单调递增，兼具 B-Tree 索引局部性与存储引擎中立性）。
   - 覆盖 `accountId`、`videoUuid`、`sessionId`、`commentId`、`danmakuId`、`feedGroupId`、`blockRuleId`、`roleId`、`permissionId`、`assetId`、`invitationId`。
   - **铁律**：全站所有跨叶持久化外键与资产归属一律绑定不可变的 **`accountId`** 与 **`videoUuid`**，严禁将对外展示短号作为跨叶存储外键。
2. **公开社区短号（正整数 `int64`）**：
   - 覆盖面向用户分享 URL 与社区顺位文化的四个实体：`uid`（用户号）、`videoId`（已发布视频号）、`tagId`（标签号）、`favoriteId`（收藏夹号），以及视频内单调递增不可篡改的评论楼层号 `floor`。
   - 视频在草稿与待审阶段仅持有 `videoUuid`（MongoDB 采用部分唯一索引 `{videoId: {$gt: 0}}`），首次通过审核正式发布时再经策略化发号器分配 `videoId`，杜绝废稿抢号并为后续[高可玩性编号体系](../plans/playful-ids-and-community.md)预留无损升级空间。

---

## 二、业务域扩展叶职责、公开端口与路由契约总表

### 1. 身份与访问控制（`domains/identity/` · 6 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`identity/accounts`](../../extensions/domains/identity/accounts/extension.json) (`domains.accounts`) | 注册事务、Argon2id 密码校验、多设备 `user_sessions` 会话签发/列表/单端吊销、邮箱与密码变更、账号阶梯禁言/封禁与会话缓存、O(1) 跳跃 `UIDAllocator`。 | `accounts.directory@1`、`accounts.credentials@1`、`accounts.passwords@1`、`account.factor@1`、`accounts.roles@1`、`accounts.session-lock@1`、`accounts.issuer@1`、`accounts.registration@2`、`accounts.direct-session@1`、`accounts.restrictions@1` | `/api/v1/auth/{register,login,logout,session,password-reset}`、`/api/v1/accounts/availability`、`/api/v1/me/{email,password,sessions*}`、`/api/v1/admin/users/{uid}/restriction` · [`openapi.yaml`](../../extensions/domains/identity/accounts/openapi.yaml) |
| [`identity/verification`](../../extensions/domains/identity/verification/extension.json) (`domains.verification`) | 邮箱验证码预留与持久投递账本、9 语种多段验证邮件模板、TOTP 绑定/确认與恢复码单次 CAS 核销。 | `verification.runtime@1`、`verification.proof@2`、`verification.templates@1`、`verification.mail@1`、`verification.committed-delivery@1`、`verification.delivery-statements@1`、`verification.factor-storage@1` | `/api/v1/auth/2fa/status`、`/api/v1/me/2fa`、`/api/v1/me/2fa/{totp,email}*`、`/api/v1/verification/email-codes` · [`openapi.yaml`](../../extensions/domains/identity/verification/openapi.yaml) |
| [`identity/profiles`](../../extensions/domains/identity/profiles/extension.json) (`domains.profiles`) | 个人公开资料、资料卡 L1 缓存、偏好设置（`locale`/`timezone`/`unitSystem`/`privacy`/`reducedMotion`）、用户名查重、双向屏蔽主页保护、管理台资料审核与封控用户视图。 | `profiles.cards@1`、`profiles.preferences@1`、`profiles.seed@1`、`profiles.names@1`、`profiles.relationship-privacy@1`、`profiles.operations@1`、`profiles.comment-sender@1`、`profiles.uploader-check@1` | `/api/v1/me`、`/api/v1/me/{profile,settings}`、`/api/v1/users/{uid}`、`/api/v1/users/availability`、`/api/v1/admin/users*` · [`openapi.yaml`](../../extensions/domains/identity/profiles/openapi.yaml) |
| [`identity/rbac`](../../extensions/domains/identity/rbac/extension.json) (`domains.rbac`) | 基于逻辑权限码的角色定义、权限绑定、权限 L1 缓存与直查主库端口、用户角色指派（降权自动踢会话）与引用冲突保护（`409`）。 | `rbac.path@1`、`rbac.direct-path@1`、`rbac.effective-paths@1`、`rbac.repository@1` | `/api/v1/admin/rbac/{permissions,roles}*`、`/api/v1/admin/users/{uid}/roles` · [`openapi.yaml`](../../extensions/domains/identity/rbac/openapi.yaml) |
| [`identity/invitations`](../../extensions/domains/identity/invitations/extension.json) (`domains.invitations`) | 邀请码冷却期签发（`429` + `Retry-After`）、可用性核验、注册事务原子认领、管理端反查与吊销。 | `invitations.claim@1`、`invitations.repository@1` | `/api/v1/me/invitations`、`/api/v1/invitations/{code}/availability`、`/api/v1/admin/invitations/{code}` · [`openapi.yaml`](../../extensions/domains/identity/invitations/openapi.yaml) |
| [`identity/avatars`](../../extensions/domains/identity/avatars/extension.json) (`domains.avatars`) | 个人头像直传会话预约与配额准入签发（统一 `UploadGrant`）。 | *（纯传输入口叶）* | `POST /api/v1/avatars/upload-sessions` · [`openapi.yaml`](../../extensions/domains/identity/avatars/openapi.yaml) |

### 2. 社区关系与动态（`domains/community/` · 4 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`community/blocking`](../../extensions/domains/community/blocking/extension.json) (`domains.blocking`) | 用户屏蔽、隐藏、标签、多语种关键词与预编译 `regexp2`（5ms 超时）规则 CRUD、账号级策略 L1 缓存（`domains.blocking.cache`）、全站双向可见性过滤及拉黑自动联动双向取关。 | `blocking.content-policy@1`、`blocking.relations@1`、`blocking.store@1` | `GET/POST /api/v1/me/blocks`、`DELETE /api/v1/me/blocks/{ruleId}` · [`openapi.yaml`](../../extensions/domains/community/blocking/openapi.yaml) |
| [`community/relationships`](../../extensions/domains/community/relationships/extension.json) (`domains.relationships`) | 幂等关注/取关（含关注上限保护）、预聚合非负计数（`relationship-counters` 与离线对账 `relationships.counters`）、无环双向取关薄写口（`domains.relationships.unfollow`）及从库分页列表。 | `relationships.following@1`、`relationships.feed-authors@1`、`relationships.unfollow@1`、`relationships.store@1` | `PUT/DELETE /api/v1/me/following/{uid}`、`/api/v1/users/{uid}/{relationship-stats,following,followers}` · [`openapi.yaml`](../../extensions/domains/community/relationships/openapi.yaml) |
| [`community/feedgroups`](../../extensions/domains/community/feedgroups/extension.json) (`domains.feedgroups`) | 动态关注分组创建/编辑/删除、成员上限维护（`FEEDGROUPS_MAX_MEMBERS`）、分组封面直传授权、双向屏蔽核验及管理端待审队列审核。 | `feedgroups.authors@1`、`feedgroups.repository@1` | `/api/v1/me/feed-groups*`、`POST /api/v1/feed-groups/cover-upload-sessions`、`/api/v1/admin/feed-groups/{pending,{groupId}*}` · [`openapi.yaml`](../../extensions/domains/community/feedgroups/openapi.yaml) |
| [`community/feed`](../../extensions/domains/community/feed/extension.json) (`domains.feed`) | 零数据库直连的纯编排叶：聚合关注关系或动态分组作者列表，结合 `blocking.content-policy@1`（含文本过滤与最多 1 页回补）、`videos.author-feed@1` 与 `profiles.cards@1` 输出兼容页码与游标分页时间线。 | *（纯编排入口叶）* | `GET /api/v1/feed`（支持 `?page=&pageSize=` 与 `?cursor=&limit=`） · [`openapi.yaml`](../../extensions/domains/community/feed/openapi.yaml) |

### 3. 个人资料库与媒体资产（`domains/library/` · 3 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`library/assets`](../../extensions/domains/library/assets/extension.json) (`domains.assets`) | 图片与视频上传预留账本、业务提交所有权强核验（`Attach`），以及接收 `assets.uses@1` 多提供者离线盘点。 | `assets.avatar@1`、`assets.group-cover@1`、`assets.video-cover@1`、`assets.video-stream@2`、`assets.references@1`、`assets.journal@1` | *（内部领域底座与维护贡献叶，无直接公开 HTTP 路由）* |
| [`library/favorites`](../../extensions/domains/library/favorites/extension.json) (`domains.favorites`) | 个人收藏夹有序创建/管理、收藏视频条目增删与分页查询、公开收藏夹跨用户访问（受隐私与双向屏蔽保护）及级联清理。 | `favorites.repository@1` | `/api/v1/me/favorites*`、`/api/v1/me/favorites/{favoriteId}/videos*`、`/api/v1/users/{uid}/favorites` · [`openapi.yaml`](../../extensions/domains/library/favorites/openapi.yaml) |
| [`library/history`](../../extensions/domains/library/history/extension.json) (`domains.history`) | 分片合并观看缓冲（`coalesce`/`sync`）、含标题播放进度幂等记录、单条删除/清空与安全关键词历史分页检索。 | `history.watch@1`、`history.merge@1`、`history.search@1` | `GET/DELETE /api/v1/me/history`、`PUT/DELETE /api/v1/me/history/{targetType}/{targetId}` · [`openapi.yaml`](../../extensions/domains/library/history/openapi.yaml) |

### 4. 视频与实时互动（`domains/video/` · 5 叶）

视频公开寻址同时支持正整数 `videoId` 与无状态可逆版本化短码 `DK1...`（编解码实现见 [`videos/internal/shortcode/shortcode.go`](../../extensions/domains/video/videos/internal/shortcode/shortcode.go)），草稿与管理端审核统一按 `videoUuid` 寻址。

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 现代 `/api/v1` 路由族与契约片段 |
|---|---|---|---|
| [`video/videos`](../../extensions/domains/video/videos/extension.json) (`domains.videos`) | 视频投稿草稿/编辑/审核/驳回/发布状态机、策略化 `VideoIDAllocator`、可逆 `DK1` 短码、30s 详情 L1 缓存、异步攒批去重播放量（`domains.videos.views`）、TUS 视频与封面签发、搜索相关性排序（ES 不可用 fail-closed 503）及持久索引恢复账本。 | `videos.resolver@1`、`videos.cards@1`、`videos.author-feed@1`、`videos.store@1`、`videos.index-*@1` | `GET/POST /api/v1/videos`、`GET /api/v1/me/videos`、`GET/PATCH /api/v1/videos/{videoRef,videoUuid}`、`HEAD/GET /api/v1/videos/{videoRef}/exists`、`POST /api/v1/videos/{videoRef}/views`、`POST /api/v1/videos/{upload-sessions,cover-upload-sessions}`、`/api/v1/admin/videos*` · [`openapi.yaml`](../../extensions/domains/video/videos/openapi.yaml) |
| [`video/tags`](../../extensions/domains/video/tags/extension.json) (`domains.tags`) | 多语言 UGC 视频标签创建/编辑、管理端审核删除、批量词条水合（`BatchTermsByIDs`）及 `displayName` 协商投影。 | `tags.cards@1`、`tags.repository@1` | `GET/POST /api/v1/tags`、`PATCH /api/v1/tags/{tagId}`、`DELETE /api/v1/admin/tags/{tagId}` · [`openapi.yaml`](../../extensions/domains/video/tags/openapi.yaml) |
| [`video/votes`](../../extensions/domains/video/votes/extension.json) (`domains.votes`) | 视频赞踩幂等状态设定/撤销、预聚合非负计数（`video-vote-counters` 与离线对账 `votes.counters`）、5s 汇总 L1 缓存与双向屏蔽核验。 | `votes.summary@1`、`votes.store@1` | `PUT/DELETE /api/v1/videos/{videoRef}/vote` · [`openapi.yaml`](../../extensions/domains/video/votes/openapi.yaml) |
| [`video/comments`](../../extensions/domains/video/comments/extension.json) (`domains.comments`) | 视频评论发布、事务外单文档原子楼层号 `floor` 分配、文本屏蔽过滤与回补、自删/UP 主删除/管理删除、原子差量评论赞踩及离线对账（`comments.uuidfloor`、`comments.votecounters`）。 | `comments.store@1` | `GET/POST /api/v1/videos/{videoRef}/comments`、`DELETE /api/v1/{comments,admin/comments}/{commentId}`、`PUT/DELETE /api/v1/comments/{commentId}/vote` · [`openapi.yaml`](../../extensions/domains/video/comments/openapi.yaml) |
| [`video/danmaku`](../../extensions/domains/video/danmaku/extension.json) (`domains.danmaku`) | 视频弹幕发射、双向屏蔽与文本正则过滤、按播放时间窗口有界加载，以及发送者撤回/UP 主删除/管理员审核清理（归档至 `removed-danmakus`）。 | `danmaku.store@1` | `GET/POST /api/v1/videos/{videoRef}/danmaku`、`DELETE /api/v1/{danmaku,admin/danmaku}/{danmakuId}` · [`openapi.yaml`](../../extensions/domains/video/danmaku/openapi.yaml) |

### 5. 站点探针与受控运维（`domains/site/` · 3 叶）

| 扩展叶（Manifest ID） | 核心领域职责 | 对外跨叶能力（`provides`） | 路由族与契约片段 |
|---|---|---|---|
| [`site/probes`](../../extensions/domains/site/probes/extension.json) (`domains.probes`) | 进程存活检查（`/healthz`）与合并在途探测的数据库主节点/宿主就绪检查（`/readyz`）。 | *（接收 `probes.readiness@1`）* | `GET /healthz`、`GET /readyz` |
| [`site/secrets`](../../extensions/domains/site/secrets/extension.json) (`domains.secrets`) | 严格 **Bearer-Only（拒收 Cookie）** 的管理端逻辑资源密钥只读查询，强制 RBAC `admin.secrets.read`、显式白名单与安全审计。 | *（消费 `secrets.read@1`）* | `GET /api/v1/admin/secrets/{resource}` · [`openapi.yaml`](../../extensions/domains/site/secrets/openapi.yaml) |
| [`site/systemupdate`](../../extensions/domains/site/systemupdate/extension.json) (`domains.systemupdate`) | 管理端自定义更新源（`Update Feed v1`）持久化与连通性验签预检、新版本与 `minRollbackVersion` 数据库回退门禁判定、后台静默预下载暂存、宿主机多代际升级/回退触发及操作历史对账，写动作强制 `RequireBearerOnly` 与持久审计。 | `systemupdate.store@1` | `/api/v1/admin/system-update/{status,source,source/verify,check,stage,apply,operations}` · [`openapi.yaml`](../../extensions/domains/site/systemupdate/openapi.yaml) |

---

[← 上一篇：去中心化全量 i18n 与表达规范](i18n-and-expression.md) · [文档中心](../README.md) · [下一篇：标准运行配置字典 →](configuration.md)
