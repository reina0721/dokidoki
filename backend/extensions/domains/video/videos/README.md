# 视频稿件与播放发现（`domains.videos`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

个人访问令牌仅适用于 OpenAPI 标有 `x-pat-scope` 的操作，所需范围为 `videos:read`、`videos:write`，按操作精确匹配。

承载 DokiDoki 视频稿件全生命周期（草稿、待审、退回、定时发布、正式公开）、TUS 断点直传与封面授权、多类型寻址（`videoUuid` / `videoId` / `DK1` 短码）、可见性与商业权益守卫、商业推广强制披露叠加、标签同义词归一化与聚合贡献（`tags.content-sources@1`）、联合投稿握手、分 P 章节与片头片尾跳段、100 桶高能重播热力图以及竖屏短片与限时快拍流，并向兄弟扩展叶暴露 `videos.resolver@1`、`videos.access@1`、`videos.cards@1`、`videos.studio@1` 与 `videos.author-feed@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/videos` | `Optional`（联动青少年合规池与登录者屏蔽规则） | 只读 | 按分区、分类、作者、标签或全文关键词分页检索已发布公开视频 |
| `POST /api/v1/videos` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 创建私有草稿（`saveAsDraft=true`）或直接提交待审视频稿件 |
| `GET /api/v1/me/videos` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 按状态筛选当前创作者名下的全部稿件 |
| `GET /api/v1/videos/{videoRef}` | `Optional`（密码稿件校验 `X-Video-Access-Token`；合规分级拦截） | 只读（零播放/历史写副作用） | 按 `videoId`、`DK1` 短码或 `videoUuid` 读取稿件详情并水合作者、投票与关系状态 |
| `POST /api/v1/videos/{videoRef}/views` | `Optional`（密码稿件校验 `X-Video-Access-Token`） | 去重幂等窗口 · `admission.Interaction` 限流 | 异步累加去重播放量，并为未关闭历史记录的登录观众写入观看历史 |
| `POST /api/v1/videos/{videoRef}/unlock` | `Optional` | 非幂等 · `admission.Guarded` 限流 | 校验密码保护稿件的访问密码，签发 24 小时有效的 `X-Video-Access-Token` |
| `PATCH /api/v1/videos/{videoUuid}` | `RequireActiveSession`（仅主创作者） | 幂等覆盖 · `admission.Guarded` 限流 | 按三态 `PATCH` 局部更新自有稿件元数据、可见性、评论策略或分 P 列表 |
| `DELETE /api/v1/videos/{videoUuid}` | `RequireSession`（仅主创作者；禁言账号允许删稿） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 删除当前账号名下的草稿或已发布视频 |
| `POST /api/v1/videos/{videoUuid}/submit` | `RequireActiveSession`（仅主创作者） | 非幂等 · `admission.Guarded` 限流 | 校验草稿或退回稿件的完整标题、时长、分 P 与密码配置并转入 `pending` 待审队列 |
| `POST /api/v1/videos/{videoUuid}/schedule` | `RequireActiveSession`（仅主创作者） | 幂等覆盖 · `admission.Guarded` 限流 | 为未发布稿件设定未来的 `scheduledPublishAt` 自动发布时间 |
| `DELETE /api/v1/videos/{videoUuid}/schedule` | `RequireActiveSession`（仅主创作者） | 幂等清除 · `admission.Guarded` 限流 | 取消未发布稿件的定时发布计划（已过审处于 `scheduled` 的稿件退回 `draft`） |
| `GET /api/v1/shorts` | `Optional`（联动青少年合规池与登录者屏蔽规则） | 只读 | 基于复合游标拉取已发布公开竖屏短片（`format=short_vertical`） |
| `GET /api/v1/stories` | `Optional`（联动青少年合规池与登录者屏蔽规则） | 只读 | 分页拉取全站未过期的公开限时快拍（`format=story`） |
| `GET /api/v1/users/{uid}/stories` | `Optional`（本人含私密；关注者含粉丝可见） | 只读 | 分页拉取指定创作者（含联合投稿署名）未过期的限时快拍 |
| `GET /api/v1/me/stories/archive` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页查看本人已到期自动转入私密归档的限时快拍 |
| `POST /api/v1/videos/{videoUuid}/collaborators` | `RequireActiveSession`（仅主创作者；双向拉黑拦截） | 幂等重邀 · `admission.Guarded` 限流 | 邀请指定 `uid` 作为联合创作者参与稿件（单稿上限 `10` 名待定/已接受成员） |
| `DELETE /api/v1/videos/{videoUuid}/collaborators/{uid}` | `RequireActiveSession`（主创作者或被邀本人） | 非幂等 · `admission.Guarded` 限流 | 撤销联合创作邀请或主动退出联合署名 |
| `GET /api/v1/me/video-collaborations` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 按握手状态分页查询当前账号收到的联合投稿邀请与参与记录 |
| `POST /api/v1/me/video-collaborations/{videoUuid}/accept` | `RequireActiveSession`（被邀请方本人） | 非幂等 · `admission.Guarded` 限流 | 接受处于 `pending` 状态的联合投稿邀请，激活空间与联合署名展示 |
| `POST /api/v1/me/video-collaborations/{videoUuid}/decline` | `RequireActiveSession`（被邀请方本人） | 非幂等 · `admission.Guarded` 限流 | 拒绝处于 `pending` 状态的联合投稿邀请 |
| `GET /api/v1/videos/{videoRef}/parts/{partId}/chapters` | `Optional`（遵守稿件可见性与解锁令牌） | 只读 | 读取指定分 P 的章节时间轴标记与片头/片尾（OP/ED）跳过区间 |
| `PUT /api/v1/videos/{videoRef}/parts/{partId}/chapters` | `RequireActiveSession`（主创、已接受共创者，或普通会话管理员角色；PAT 仅允许编辑本人/共创稿件） | 幂等全量替换 · `admission.Guarded` 限流 | 替换指定分 P 的章节标记（最多 `100` 段）与片头/片尾跳过时间点 |
| `POST /api/v1/videos/{videoRef}/parts/{partId}/heatmap-events` | `Optional`（遵守稿件可见性与解锁令牌） | 缓冲合并 · `admission.Interaction` 限流 | 批量上报观众重播（`replay`）与拖动定位（`seek`）采样事件（单次 `1–50` 条） |
| `GET /api/v1/videos/{videoRef}/parts/{partId}/heatmap` | `Optional`（遵守稿件可见性与解锁令牌） | 只读（15s 热缓存叠加内存增量） | 获取指定分 P 的 100 桶归一化高能曲线（`0.0–1.0`）与至多 5 个局部峰值桶索引 |
| `POST /api/v1/videos/upload-sessions` | `RequireActiveSession`（强校验上传签名 `Origin`） | 非幂等 · 上传签名限流 | 预留 TUS 1.0.0 断点续传视频流会话，返回 `Location` 响应头与 1 小时有效直传地址 |
| `POST /api/v1/videos/cover-upload-sessions` | `RequireActiveSession`（强校验上传签名 `Origin`） | 非幂等 · 上传签名限流 | 签发 11 分钟有效的视频封面直传地址与 `assetKey` |
| `GET /api/v1/admin/videos` | `RequirePermission("admin.videos.moderate")` | 只读 · `Cache-Control: no-store` | 管理端全状态视频目录检索（不受个人拉黑与青少年池过滤影响） |
| `GET /api/v1/admin/videos/pending` | `RequirePermission("admin.videos.moderate")` | 只读 · `Cache-Control: no-store` | 分页拉取待审核视频队列 |
| `POST /api/v1/admin/videos/batch-moderate` | `RequirePermission("admin.videos.moderate")` | 非幂等（单批 `1–50` 条）· 记录审计事件 | 管理端批量审批通过或驳回待审视频稿件 |
| `GET /api/v1/admin/videos/{videoRef}` | `RequirePermission("admin.videos.moderate")` | 只读 · `Cache-Control: no-store` | 按 `videoUuid`、`videoId` 或 `DK1` 短码读取任意状态/可见性的视频权威详情 |
| `PATCH /api/v1/admin/videos/{videoUuid}` | `RequirePermission("admin.videos.moderate")` | 幂等治理更新 · 记录审计事件 | 管理端软下架/恢复稿件、调整分区、修正年龄分级、可见性与评论策略并同步检索索引 |
| `POST /api/v1/admin/videos/{videoUuid}/approve` | `RequirePermission("admin.videos.moderate")` | 非幂等 · 记录审计事件 | 审核通过待审稿件，分配自增 `videoId` 与 `DK1` 短码并立即发布或转入 `scheduled` |
| `POST /api/v1/admin/videos/{videoUuid}/reject` | `RequirePermission("admin.videos.moderate")` | 非幂等 · 记录审计事件 | 驳回待审稿件并写入退回原因（`<= 500` 字符） |
| `DELETE /api/v1/admin/videos/{videoUuid}` | `RequirePermission("admin.videos.moderate")` | 非幂等 · 记录审计事件 | 管理员强制删除指定视频稿件 |

## 能力详解与调用示例

### 双轨寻址与直传投稿生命周期

- **双轨主键边界（`{videoUuid}` vs `{videoRef}`）**：
  - 稿件创建时立即分配不可变 `UUIDv7`（`videoUuid`）。所有作者写接口（`PATCH`、`DELETE`、`/submit`、`/schedule`、`/collaborators`）与管理端审核接口（`/api/v1/admin/videos/{videoUuid}/*`）固定要求传 `{videoUuid}`。
  - 稿件仅在管理员调用 `POST /api/v1/admin/videos/{videoUuid}/approve` 审核通过时，才分配正整数序列号 `videoId` 及双射可逆 12 位 Base58 短码 `shortCode`（形如 `DK1...`）。
  - 面向消费与跨叶联动的只读/互动路径使用 `{videoRef}`，同时兼容三种形态：正整数 `videoId`、`DK1` 短码或 `videoUuid`。未发布稿件（`draft` / `pending` / `rejected` / `scheduled`）仅主创作者与已接受联合创作者可通过 `{videoUuid}` 预览，其他访客访问一律返回 `404 videos.not_found`。
- **直传与投稿编排时序**：
  1. 调用 `POST /api/v1/videos/upload-sessions`（传入正整数 `fileSizeBytes` 及可选 TUS `metadata`）获取 `uploadUrl`（同步写入 `Location` 响应头），客户端按 TUS 1.0.0 协议向边缘上传分片；
  2. 调用 `POST /api/v1/videos/cover-upload-sessions` 获取封面 `uploadUrl` 与 `assetKey`，向存储直传封面字节；
  3. 调用 `POST /api/v1/videos` 携带封面 `assetKey` 与分 P 流引用创建稿件：`saveAsDraft: true` 时允许 `parts` 为空、`duration` 为 `0` 先落草稿，后续通过 `PATCH /api/v1/videos/{videoUuid}` 补全后调用 `POST /api/v1/videos/{videoUuid}/submit` 提审；`saveAsDraft: false` 时直接校验非空 `parts`（`1–100` 个分 P）与 `duration > 0` 并进入 `pending` 待审态；
  4. 若稿件在过审前设定了未来的 `scheduledPublishAt`（RFC3339），管理员审批通过后状态进入 `scheduled`（已分配 `videoId`，但对外不可见），由后台每分钟定时任务 `videos.publish-scheduled` 在到期时原子推入 `published` 并同步全文检索索引。
- **`PATCH /api/v1/videos/{videoUuid}` 三态字段约束**：
  未出现的属性保持原值；`description`、`cover`、`category`、`partition`、`subPartition`、`copyright`、`originalAuthor`、`originalLink`、`tagIds`、`commentPolicy` 支持显式传 `null` 清空；核心非空字段 `title`（`1–120` 字符）、`duration`（`> 0`）、`parts`（`1–100` 项）、`visibility`、`ageRating`、`format` 传 `null` 直接返回 `422 videos.invalid_input`。

请求示例（创建带定时发布与粉丝发言门槛的投稿）：

```http
POST /api/v1/videos HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "saveAsDraft": false,
  "scheduledPublishAt": "2026-12-10T12:00:00Z",
  "visibility": "public",
  "ageRating": "all",
  "youthPoolApproved": true,
  "commentPolicy": {
    "mode": "followers_min_days",
    "minFollowDays": 7
  },
  "format": "standard",
  "aspectWidth": 1920,
  "aspectHeight": 1080,
  "title": "微内核扩展装配实战",
  "description": "逐层拆解编译期静态目录生成与零反向依赖边界。",
  "cover": "covers/10086/0194a1b0-cover.webp",
  "category": "tech",
  "partition": "tech",
  "subPartition": "software",
  "copyright": "original",
  "originalAuthor": "",
  "originalLink": "",
  "duration": 612.5,
  "tagIds": [101, 205],
  "parts": [
    {
      "title": "P1 架构总览",
      "link": "streams/10086/0194a1b0-p1",
      "duration": 612.5
    }
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "status": "pending",
    "scheduledPublishAt": "2026-12-10T12:00:00Z",
    "visibility": "public",
    "ageRating": "all",
    "youthPoolApproved": true,
    "commentPolicy": {
      "mode": "followers_min_days",
      "minFollowDays": 7
    },
    "format": "standard",
    "aspectWidth": 1920,
    "aspectHeight": 1080,
    "title": "微内核扩展装配实战",
    "description": "逐层拆解编译期静态目录生成与零反向依赖边界。",
    "cover": "covers/10086/0194a1b0-cover.webp",
    "category": "tech",
    "partition": "tech",
    "subPartition": "software",
    "copyright": "original",
    "duration": 612.5,
    "tagIds": [101, 205],
    "parts": [
      {
        "partId": 1,
        "title": "P1 架构总览",
        "link": "streams/10086/0194a1b0-p1",
        "duration": 612.5
      }
    ],
    "author": {
      "uid": 10086
    },
    "watchedCount": 0,
    "updatedAt": "2026-12-07T12:00:00Z"
  }
}
```

### 可见性分级、商业权益守卫与披露叠加

- **可见性与访问校验**：
  - `public`：全站列表、搜索、标签聚合流与详情均公开可见；
  - `unlisted`：不进入公开列表与搜索索引，自动附加禁止搜索引擎抓取响应头，持有链接即可访问；
  - `followers_only`：仅主创、共创者或已关注主创的登录观众可访问，否则返回 `403 videos.followers_only`；
  - `password`：创建或提审时须配置 `4–128` 字节访问密码（服务端以 Argon2id 存储哈希）。非创作者访问前须调用 `POST /api/v1/videos/{videoRef}/unlock` 换取 24 小时有效的 HMAC-SHA256 签名 `accessToken`，并在后续调用详情、播放计数、章节、热力图以及兄弟扩展（转码清单、字幕、互动图）时通过请求头 `X-Video-Access-Token` 携带；
  - `sponsors_only` / `vip_only` / `paid`：面向创作者赞助者（可选绑定最低赞助档位 `requiredTierId`）、大会员或已购付费专栏/课程用户开放，响应自动附加禁止搜索引擎抓取头。主创与已接受共创者及标记 `isTrialPreview: true` 的试看视频直接放行；其余访问委派 `commerce.entitlements@1.CheckWorkAccess` 校验，若权益服务未装配或校验拒绝则闭环返回 `403 videos.entitlement_required`；
  - `private`：仅主创与已接受共创者可访问，其他访客返回 `403 videos.private_video`。
- **商业推广披露与标签协同**：
  - 创作者可在投稿与编辑时声明 `containsCommercialPromotion` 与 `disclosureLabel`；在视频列表与详情水合阶段，服务端批量调用 `promotions.disclosures@1.BatchWorkDisclosures` 查询键 `"video:<videoUuid>"`，将官方品牌商单产生的不可撤销锁定披露（`brandDealId`、`brandName`、`locked: true`）与作者声明合并输出至 `commercialDisclosure`。
  - 装配 `tags.resolve@1` 时，创建与更新稿件自动对 `tagIds` 执行同义词规范化（`CanonicalizeIDs`），`GET /api/v1/videos?tagIds=...` 自动展开同义词与子标签（`ExpandQueryIDs`）；同时 `domains.videos.space` 向被动槽位 `tags.content-sources@1` 贡献 `kind: "video"` 公开视频聚合源，支持 `YouthOnly`、`BlockedAuthors` 与 `BlockedTagIDs` 过滤。
- **读写副作用严格分离**：
  `GET /api/v1/videos/{videoRef}` 是纯只读端点，已发布稿件命中进程内有界 L1 缓存，不产生播放量或历史记录写入。播放器实际起播后应单独调用 `POST /api/v1/videos/{videoRef}/views`：服务端按登录账号（或匿名 `IP + User-Agent` 摘要）在 `VIDEOS_VIEW_DEDUP_WINDOW` 去重窗口内合并计数；若观众被作者拉黑则静默跳过播放量累加，若观众偏好开启了 `NoViewHistory` 则跳过历史记录落库。

### 联合投稿、竖屏短片、限时快拍与分 P 章节热力图

- **联合投稿双向握手**：
  主创调用 `POST /api/v1/videos/{videoUuid}/collaborators` 传入合作者 `uid` 与职责 `role`（`1–40` 字符，单稿上限 `10` 名待定或已接受成员，不可邀请自身或存在拉黑关系的用户）。受邀方在 `GET /api/v1/me/video-collaborations` 中查收邀请，并调用 `/accept` 或 `/decline` 响应；仅当状态变为 `accepted` 后，该稿件才会出现在合作者的个人空间作品集与快拍流中，并授予合作者未发布预览及分 P 章节编辑权限。
- **竖屏短片与限时快拍归档**：
  - `format: "short_vertical"` 稿件发布后进入 `GET /api/v1/shorts` 游标流（`limit` 默认 `20`、上限 `50`，通过 `meta.page.nextCursor` 翻页）。
  - `format: "story"` 限时快拍在创建时通过 `storyTtlHours`（`1–72` 小时，默认 `24` 小时）或 `expiresAt` 设定存活窗口；到期后非创作者访问立即返回 `403 videos.private_video`，后台每 5 分钟运行的 `videos.expire-stories` 任务将其持久归档为 `private` 并移出搜索索引，作者仍可通过 `GET /api/v1/me/stories/archive` 回看。
- **分 P 章节跳段与 100 桶热力图**：
  - `PUT /api/v1/videos/{videoRef}/parts/{partId}/chapters` 要求 `chapters` 按时间严格递增且互不重叠（`0 <= startSeconds < endSeconds <= duration`），`segments` 中的片头（`introStartSeconds` / `introEndSeconds`）与片尾（`outroStartSeconds` / `outroEndSeconds`）必须成对出现且 `introEndSeconds <= outroStartSeconds`。
  - `POST /api/v1/videos/{videoRef}/parts/{partId}/heatmap-events` 接收 `bucket`（`0–99`）与 `kind`（`replay` 或 `seek`）事件，在内存合并缓冲区中每 3 秒或满 32 键批量刷盘；`GET .../heatmap` 叠加未刷盘内存增量实时返回 100 点归一化 `curve` 与强度不低于 `0.75` 的至多 5 个局部峰值桶 `peakBuckets`。

请求示例（更新 P1 章节与片头片尾跳段）：

```http
PUT /api/v1/videos/DK1x9Km3pQ7v/parts/1/chapters HTTP/1.1
Content-Type: application/json
Authorization: Bearer <session-or-pat-token>

{
  "chapters": [
    { "title": "问题背景", "startSeconds": 0, "endSeconds": 95.5 },
    { "title": "编译期契约装配", "startSeconds": 95.5, "endSeconds": 420 }
  ],
  "segments": {
    "introStartSeconds": 0,
    "introEndSeconds": 18.5,
    "outroStartSeconds": 580,
    "outroEndSeconds": 612.5
  }
}
```

## 错误示范与排障

### 向作者写接口传入公开 `videoId` 或 `DK1` 短码

- **错误写法**：
  创作者编辑已发布视频（`videoId=10042`，`shortCode="DK1x9Km3pQ7v"`）时调用：
  ```http
  PATCH /api/v1/videos/DK1x9Km3pQ7v HTTP/1.1
  Content-Type: application/json

  {
    "title": "修订后的视频标题"
  }
  ```
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "videos.not_found",
      "message": "Video not found.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`PATCH /api/v1/videos/{videoUuid}`、`DELETE /api/v1/videos/{videoUuid}`、`/submit`、`/schedule` 与 `/collaborators` 仅按内部不可变 `videoUuid` 精确匹配文档。客户端应从详情或 `GET /api/v1/me/videos` 响应中读取 `videoUuid`，再调用 `PATCH /api/v1/videos/0194a1b0-7c42-7000-8a10-3d2e1f004b12`。

### 解锁密码保护视频后未在请求头携带 `X-Video-Access-Token`

- **错误写法**：
  调用 `POST /api/v1/videos/10042/unlock` 拿到 `accessToken` 后，将其放在 URL 查询参数 `?accessToken=...` 中请求 `GET /api/v1/videos/10042`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "videos.password_required",
      "message": "A valid access token is required to view this password-protected video.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：服务端仅从 `X-Video-Access-Token` 请求头提取并校验签名解锁令牌（避免敏感票据泄漏进访问日志或 Referer）。解锁后应在详情、播放计数、章节与热力图请求中统一附加 `X-Video-Access-Token: <accessToken>`，并在令牌过期（24 小时）收到 `403 videos.password_required` 时重新引导观众输入密码。

### 空分 P 草稿未补全媒体源即调用 `/submit` 提审

- **错误写法**：
  以 `saveAsDraft: true`、`parts: []`、`duration: 0` 保存空壳草稿后，未调用 `PATCH` 绑定分 P 流地址与正数时长便直接调用 `POST /api/v1/videos/{videoUuid}/submit`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "videos.invalid_input",
      "message": "Invalid video parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：提审状态机强制要求 `title` 非空、`duration > 0`、至少包含 1 个有效分 P（含非空 `title` 与 `link`），且 `visibility: "password"` 的稿件已完成密码设置。先完成 TUS 视频流上传并通过 `PATCH /api/v1/videos/{videoUuid}` 写入 `parts` 与 `duration`，再提交审核。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `videos.invalid_ref` | `422` | 路径参数 `videoRef` / `videoUuid` 为空，或分 P 路径 `partId` 非正整数 | 校验路由参数非空且 `partId >= 1` |
| `videos.invalid_input` | `422` | 标题/简介/标签/分 P/时长越界、`PATCH` 必填字段传 `null`、章节区间重叠或超出分 P 时长、定时时间不晚于当前时间、快拍 TTL 超出 `1–72` 小时或热力图事件超出 `1–50` 条 | 按字段长度、数值区间与枚举约束高亮提示用户修正 |
| `videos.invalid_pagination` | `422` | `page`、`pageSize`、`sortBy`、`sortOrder`、`limit` 非法，`cursor` 损坏，或偏移窗口 `page * pageSize > 10000` | 重置为默认第一页或丢弃失效游标重新拉取 |
| `videos.invalid_video_id` | `422` | 管理端审批 `assignVideoId` 小于等于 `0` 或超出 48 位短码编码上限 | 置空 `assignVideoId` 交由序列分配器自动取号，或修正为合法正整数 |
| `videos.invalid_state` | `409` | 提审非 `draft`/`rejected` 稿件、审批非 `pending` 稿件、对非 `password` 可见性稿件调用解锁，或重复响应已处理的联合投稿邀请 | 重新拉取最新稿件或邀请状态刷新界面操作按钮 |
| `videos.already_published` | `409` | 对已发布视频设定/取消定时发布，或重复执行管理端审批/驳回 | 提示稿件已正式发布，改走常规 `PATCH` 更新元数据 |
| `videos.video_id_taken` | `409` | 管理端审批显式指定的 `assignVideoId` 已被其他视频占用 | 更换未占用的 `assignVideoId` 或省略该字段自动分配 |
| `videos.collaborator_limit` | `409` | 单稿件处于 `pending` 与 `accepted` 状态的联合创作者总数已达 `10` 人上限 | 先撤销未响应或已退出的名额后再发起新邀请 |
| `videos.not_found` | `404` | 目标视频不存在，或非主创/非已接受共创者尝试访问未发布稿件 | 展示稿件不存在或已删除提示 |
| `videos.part_not_found` | `404` | 目标视频中不存在指定 `partId` 的分 P | 刷新稿件详情获取最新 `parts` 列表后重试 |
| `videos.collaborator_not_found` | `404` | 被邀请的 `uid` 账号不存在，或目标视频的联合创作者列表中无此成员 | 核对目标用户 `uid` 或刷新联合创作者列表 |
| `videos.forbidden` | `403` | 非主创作者尝试修改、删除、提审、定时或管理联合创作者（章节修改亦不允许非共创普通用户操作） | 隐藏编辑入口并提示无操作权限 |
| `videos.password_required` | `403` | 访问 `visibility=password` 稿件时未传 `X-Video-Access-Token` 或令牌已过期/签名不匹配 | 弹出密码输入框调用 `/unlock` 获取新令牌后重试 |
| `videos.invalid_password` | `403` | `POST /api/v1/videos/{videoRef}/unlock` 提交的密码错误 | 提示密码错误，允许用户重新输入（注意频控退避） |
| `videos.followers_only` | `403` | 匿名或未关注作者的观众访问 `visibility=followers_only` 稿件 | 引导观众登录并关注创作者后刷新 |
| `videos.entitlement_required` | `403` | 非创作者访问非试看的 `sponsors_only`、`vip_only` 或 `paid` 稿件，且未持有对应权益或权益服务未装配 | 按可见性类型引导开通创作者赞助、大会员或购买付费课程/单集 |
| `videos.private_video` | `403` | 非创作者访问 `visibility=private` 稿件或已过期的限时快拍（`format=story`） | 提示该视频仅创作者可见或快拍已过期 |
| `videos.blocked` | `403` | 邀请联合创作者时双方存在任意方向的拉黑关系 | 提示由于隐私或屏蔽设置无法发起邀请 |
| `videos.origin_denied` | `403` | 申请视频流或封面直传会话时 `Origin` 未通过上传签名白名单校验 | 确保从受信任站点同源发起直传签名请求 |
| `videos.rate_limited` | `429` | 触发 `Guarded`、`Interaction` 或上传签名频控（响应含 `Retry-After` 秒数头） | 读取 `Retry-After` 倒计时退避，切勿立即循环重试 |
| `videos.upload_unavailable` | `503` | TUS 视频流预留器或封面对象存储签名器未就绪或暂时不可用 | 保留本地所选文件并提示稍后重试上传 |
| `videos.search_unavailable` | `503` | 携带 `query` 关键词检索时全文检索引擎未启用或不可达 | 降级为按分区/标签浏览或提示搜索服务暂时不可用 |
| `videos.service_unavailable` | `503` | 数据库或下游依赖暂时不可用 | 展示稍后重试提示，保留用户当前编辑状态 |
