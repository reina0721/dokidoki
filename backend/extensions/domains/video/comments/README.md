# 多态评论与段落批注（`domains.comments`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

个人访问令牌仅适用于 OpenAPI 标有 `x-pat-scope` 的操作，所需范围为 `comments:write`，按操作精确匹配。

承载全站视频、专栏文章与动态等多态内容实体（经被动槽 `comments.targets@1` 注册）的二级嵌套评论树、不可变根楼层号（`floor`）、置顶与精选、先审后发工作流、富媒体附件（直传图片、贴纸、时间戳跳转、`@` 提及）及文章段落级批注聚合。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/videos/{videoRef}/comments` | `Optional`（识别当前观众以注入 `viewerVote`、本人待审评论及个人屏蔽过滤） | 只读 | 分页查询指定视频的根评论（默认按 `floor` 升序，置顶评论始终居首），并附带 `0–5` 条预览子回复 |
| `POST /api/v1/videos/{videoRef}/comments` | `RequireActiveSession`（非禁言；作品评论策略与双向拉黑守卫；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 在指定视频下发表根评论或二级嵌套回复 |
| `GET /api/v1/comments/{targetType}/{targetRef}` | `Optional`（受限作品可传查询参数 `unlockToken`） | 只读 | 分页查询任意已注册 `{targetType}` 内容实体的根评论（默认按 `hot` 降序），支持按稳定 `blockId` 或 `paragraphHash` 筛选页边段评，或传 `excludeAnnotations=true` 仅拉取主楼层讨论 |
| `POST /api/v1/comments/{targetType}/{targetRef}` | `RequireActiveSession`（非禁言；作品评论策略与双向拉黑守卫；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 在任意已注册多态目标上发表富媒体根评论、嵌套回复、带 `sage` 免顶帖回复或携带 `blockId` + `quoteExcerpt` 的文章页边段评 |
| `POST /api/v1/comments/image-upload-sessions` | `RequireActiveSession`（`BeginSigningWithRetry` 校验上传签名 `Origin`） | 非幂等 · 上传签名频控 · `Cache-Control: no-store` | 签发评论配图直传授权（单图上限 `10 MiB`，用途 `comment-image`） |
| `GET /api/v1/comments/{commentId}/replies` | `Optional`（支持 `unlockToken`） | 只读 · 游标分页 | 按时间升序游标翻页拉取指定**根评论**下的全部扁平化二级子回复 |
| `GET /api/v1/comments/{commentId}/thread` | `Optional`（支持 `unlockToken`） | 只读 | 围绕指定评论回溯祖先对话链并展开最多 `50` 条时间序后代回复 |
| `DELETE /api/v1/comments/{commentId}` | `RequireSession`（仅评论作者本人或目标作品作者；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 删除评论：含活跃子回复的根评论转为墓碑占位，叶子评论直接物理移除并解绑配图资产 |
| `GET /api/v1/admin/comments` | `RequirePermission("admin.comments.moderate")`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 管理端全站跨体裁评论巡查流（支持关键词、`targetType`、`targetId`、`authorUid` 与审核状态筛选） |
| `POST /api/v1/admin/comments/batch-delete` | `RequirePermission("admin.comments.moderate")`（Cookie / 会话 Bearer） | 非幂等（单批 `1–100` 条）· `Cache-Control: no-store` | 管理端批量删除或墓碑化违规评论，并写入 `comments.admin.batch_delete` 审计记录 |
| `DELETE /api/v1/admin/comments/{commentId}` | `RequirePermission("admin.comments.moderate")`（Cookie / 会话 Bearer） | 非幂等 · `Cache-Control: no-store` | 管理端删除或墓碑化任意评论，并写入 `comments.admin.delete` 审计记录 |
| `PUT /api/v1/comments/{commentId}/vote` | `RequireActiveSession`（非禁言；双向拉黑守卫；Cookie 写校验 `Origin`） | 幂等状态设定 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 对评论设定或切换 `up` / `down` 投票，实时重算热度分 `hotScore` 与 `authorLiked` |
| `DELETE /api/v1/comments/{commentId}/vote` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 撤回当前账号在指定评论上的点赞或点踩 |
| `PUT /api/v1/comments/{commentId}/pin` | `RequireActiveSession`（作品作者或具备 `admin.comments.moderate` 角色） | 幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 将已过审的根评论置顶（自动取消同一作品下原置顶评论），记录 `comments.moderate.pin` 审计 |
| `DELETE /api/v1/comments/{commentId}/pin` | `RequireSession`（作品作者或具备 `admin.comments.moderate` 角色） | 幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 取消根评论置顶，记录 `comments.moderate.unpin` 审计 |
| `PUT /api/v1/comments/{commentId}/feature` | `RequireActiveSession`（作品作者或具备 `admin.comments.moderate` 角色） | 幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 将已过审的根评论或子回复标记为作者精选（`featured: true`），记录 `comments.moderate.feature` 审计 |
| `DELETE /api/v1/comments/{commentId}/feature` | `RequireSession`（作品作者或具备 `admin.comments.moderate` 角色） | 幂等 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 取消评论精选标记，记录 `comments.moderate.unfeature` 审计 |
| `GET /api/v1/comments/{targetType}/{targetRef}/pending` | `RequireSession`（作品作者或具备 `admin.comments.moderate` 角色） | 只读 · `Cache-Control: no-store` | 分页查看开启先审后发作品下待审核（`pending`）的评论队列 |
| `POST /api/v1/comments/{commentId}/approve` | `RequireActiveSession`（作品作者或具备 `admin.comments.moderate` 角色） | 非幂等（非待审态返回 `409`）· `admission.Guarded` 限流 · `Cache-Control: no-store` | 审核通过待审评论并激活根楼层回复计数，记录 `comments.moderate.approve` 审计 |
| `POST /api/v1/comments/{commentId}/reject` | `RequireActiveSession`（作品作者或具备 `admin.comments.moderate` 角色） | 非幂等（非待审态返回 `409`）· `admission.Guarded` 限流 · `Cache-Control: no-store` | 驳回待审评论、归档快照并释放配图引用，记录 `comments.moderate.reject` 审计 |
| `GET /api/v1/comments/{targetType}/{targetRef}/paragraph-counts` | `Optional`（支持 `unlockToken`） | 只读 | 按 `paragraphHash` 聚合目标作品各段落的已过审非墓碑评论数 |
| `GET /api/v1/comments/{targetType}/{targetRef}/block-counts` | `Optional`（支持 `unlockToken`） | 只读 | 按稳定块锚点 `blockId`（兼容无 `blockId` 的历史 `paragraphHash`）聚合目标文章各块页边段评数 |

## 能力详解与调用示例

### 多态目标寻址、二级回复拍平、楼层与墓碑生命周期

- **双路径路由与默认排序差异**：视频专用路由 `/api/v1/videos/{videoRef}/comments` 等价于 `targetType = "video"`（`{videoRef}` 支持 `DK1...` 短码、正整数 `videoId` 或 `UUIDv7`），列表默认 `sortBy=floor&sortOrder=asc`（当显式传 `sortBy=hot` 且未传 `sortOrder` 时自动切为 `desc`）；通用多态路由 `/api/v1/comments/{targetType}/{targetRef}` 面向所有向 `comments.targets@1` 注册了目标解析器的内容类型（`targetType` 须匹配 `^[a-z][a-z0-9_-]{0,31}$`），列表默认 `sortBy=hot&sortOrder=desc`。对于受密码或权限门禁保护的作品，读取与发表时可携带 `unlockToken`。
- **二级拍平回复树与不可变 `floor`**：
  - 不传 `parentCommentId` 时创建**根评论**（`rootCommentId` 为空），按作品独立序列原子分配单调递增且永不复用的正整数 `floor`（1 楼、2 楼……）。
  - 传入 `parentCommentId`（无论指向根评论还是另一条子回复）时创建**子回复**：所有后代回复统一拍平挂载在顶层根评论之下（`rootCommentId` 固定等于顶层根评论 ID，`floor` 省略），同时保留精确的 `parentCommentId` 与水合后的 `replyTo`（被回复人 `uid`、`username`、`nickname`）。前端渲染评论流仅需两层列表，点击某条深层回复的“查看对话”时调用 `GET /api/v1/comments/{commentId}/thread` 还原完整上下文链。
- **作品准入策略与先审后发**：作品可通过目标解析器声明五种评论准入策略（作品作者本人始终豁免）：`open`（直接过审）、`closed`（`403 comments.comments_closed`）、`followers_only`（需已关注作者，否则 `403 comments.followers_only`）、`followers_min_days`（关注满 `N` 天，否则 `403 comments.follow_duration_required` 且 `error.params.days` 返回所需天数）及 `pre_moderation`（写入后 `moderationStatus: "pending"`，在作者或管理员调用 `approve` 前仅评论者本人可见，且暂不计入根评论 `replyCount`）。
- **置顶、精选与墓碑删除**：
  - `PUT /api/v1/comments/{commentId}/pin` 仅支持已过审非墓碑的**根评论**，同一作品最多保留 1 条置顶（新置顶在事务内自动解除旧置顶），置顶项在 `hot`、`floor`、`createdAt` 三种排序下始终排在首位；`feature` 则同时支持根评论与子回复，并支持多条并存。
  - 删除根评论时，若其下仍有活跃子回复（`replyCount > 0`），原记录原地转为墓碑（`tombstoned: true`，清空正文并解绑图片资产）以维持子回复楼层锚点；无子回复的根评论及所有子回复直接物理删除（若删除最后一条子回复使墓碑根评论的 `replyCount` 归零，服务端自动连带清理该空墓碑）。

### 富媒体评论编排（配图直传、贴纸、时间戳、`@` 提及与文章段落批注）

- **带图评论三步时序**：
  1. 调用 `POST /api/v1/comments/image-upload-sessions`（可选传 `{"contentType": "image/webp"}`）获取单图上限 `10 MiB` 的签名直传凭证 `assetKey`、`uploadUrl`、`method` 与 `headers`；
  2. 客户端按返回的 `method` 与 `headers` 直接向存储边缘 `uploadUrl` 上传图片字节；
  3. 发表评论时将最多 `4` 个去重后的 `assetKey` 填入 `images` 数组提交，服务端在事务内通过 `assets.references@1` 绑定 `comment/<commentId>` 引用。
- **空正文豁免、视频时间戳与 `@` 提及隐私**：`text` 上限为 `2000` 个 Unicode 字符；仅当附带了 `stickerId`（经 `stickers.validate@1` 校验账号可用权）或至少 `1` 张 `images` 时允许 `text` 为空字符串。当目标作品具备正数 `DurationSeconds`（如视频）时，服务端自动从正文中提取最多 `20` 处位于作品时长范围内的 `MM:SS` 或 `HH:MM:SS` 时间点填入响应 `timestamps`；正文中的 `@handle` 与显式 `mentionUids` 合并去重（上限 `10` 人），并自动剔除存在拉黑关系或对方 `InteractionPrivacy.AllowMention`（`none` / `followers` / `mutual`）不允许提及的账号。
- **文章稳定块段评（`blockId` / `paragraphHash`）与免顶帖回复（`sage`）**：专栏与圈子帖子阅读器渲染正文时调用 `GET /api/v1/comments/article/{targetRef}/block-counts` 获取各块气泡计数映射 `counts`；点击具体块旁批抽屉时携带 `?blockId=<blockId>` 拉取该块下挂载的段评，发表段评时在请求体传入目标块稳定 `blockId` 与可选划线摘录 `quoteExcerpt`（上限 `300` 字符，子回复自动继承父评论的 `blockId` 与 `paragraphHash`）。段评独立计入目标文章的 `annotationCount` 且不触发圈子讨论流顶帖；主楼层讨论默认推进文章 `lastRepliedAt` 与 `replyCount`，传入 `"sage": true` 可免顶帖回复。主楼层列表传入 `?excludeAnnotations=true` 可物理排除带块锚点的页边段评。

请求示例（在专栏段落锚点下发表带直传配图的评论）：

```http
POST /api/v1/comments/article/0194a1b0-7c42-7000-8a10-3d2e1f004b12 HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "text": "这一段的分镜节奏拆解非常清楚 @reina",
  "images": [
    "comment-image/2026/12/07/0194a1b2-1122-7000-9a00-4c5d6e7f8091.webp"
  ],
  "paragraphHash": "p-7f83b165"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "commentId": "0194a1b5-3e10-7000-8c11-9a8b7c6d5e4f",
    "targetType": "article",
    "targetId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "floor": 12,
    "hotScore": 845.12,
    "author": {
      "uid": 10086,
      "username": "koko",
      "nickname": "Koko",
      "avatar": "https://cdn.dokidoki.example/avatars/10086.webp"
    },
    "text": "这一段的分镜节奏拆解非常清楚 @reina",
    "images": [
      "comment-image/2026/12/07/0194a1b2-1122-7000-9a00-4c5d6e7f8091.webp"
    ],
    "mentionUids": [10001],
    "moderationStatus": "approved",
    "paragraphHash": "p-7f83b165",
    "ipRegion": {
      "countryCode": "JP",
      "regionName": "Tokyo"
    },
    "upvotes": 0,
    "downvotes": 0,
    "createdAt": "2026-12-07T12:05:00Z",
    "updatedAt": "2026-12-07T12:05:00Z"
  }
}
```

## 错误示范与排障

### 对二级子回复调用 `/replies` 或 `/pin` 触发非根评论拒绝

- **错误写法**：拿一条子回复（其响应带有非空 `rootCommentId`）的 `commentId` 调用 `GET /api/v1/comments/{replyId}/replies` 分页加载更多回复，或调用 `PUT /api/v1/comments/{replyId}/pin` 试图置顶子回复。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "comments.not_root_comment",
      "message": "This operation is only supported on top-level comments.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：所有二级回复在存储层均拍平归属到顶层 `rootCommentId` 下，`/replies` 游标列表与 `/pin` 置顶仅接受顶层根评论 ID。若要围绕某条子回复追踪上下游对话链，请改调 `GET /api/v1/comments/{replyId}/thread`；若作品作者希望高亮某条精彩子回复，请改调支持任意层级的 `PUT /api/v1/comments/{replyId}/feature`。

### 回复已墓碑化、待审或跨作品的 `parentCommentId`

- **错误写法**：
  1. 用户在界面停留期间父评论已被删除转为墓碑（`tombstoned: true`），或父评论仍处于自身可见的 `pending` 待审态，客户端直接将其 `commentId` 作为 `parentCommentId` 提交；
  2. 回复段落批注时显式传入了与父评论不一致的 `paragraphHash`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "comments.parent_tombstoned",
      "message": "Cannot reply to a deleted comment.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：前端应对 `tombstoned: true` 或 `moderationStatus !== "approved"` 的条目禁用“回复”按钮；回复段落批注时省略 `paragraphHash` 字段即可由服务端自动继承父评论段落锚点。

### 作品开启关注时长门槛时未读取 `params.days` 提示用户

- **错误写法**：作者设置“关注满 7 天可评论”后，新粉丝提交评论收到 `403` 时前端仅笼统报错“无权限”。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "comments.follow_duration_required",
      "message": "You must follow the author for at least 7 days to comment.",
      "params": {
        "days": 7
      },
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：直接展示本地化 `error.message` 或读取 `error.params.days` 渲染关注及剩余天数引导，区分 `comments.comments_closed`、`comments.followers_only` 与 `comments.blocked` 四类不同的 `403` 业务分支。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `comments.invalid_ref` | `422` | `{videoRef}`、`{targetRef}` 或 `{commentId}` 为空 | 校验路径标识非空后再发起请求 |
| `comments.invalid_target_type` | `422` | `{targetType}` 不符合 `^[a-z][a-z0-9_-]{0,31}$` 格式 | 使用规范的小写目标类型名（如 `video`、`article`） |
| `comments.unsupported_target_type` | `422` | `{targetType}` 未注册评论目标解析器 | 检查对应内容域扩展在当前发行选集中是否启用 |
| `comments.invalid_input` | `422` | 纯文本为空且无贴纸/配图、`text > 2000` 字符、`images` 含空键或超 256 字节、`stickerId`/`paragraphHash > 128` 字节，或配图上传 `contentType` 非 `image/*` | 按长度与非空组合约束校验表单输入 |
| `comments.too_many_images` | `422` | 单条评论 `images` 数量超过 `4` 张 | 限制配图选择器最多添加 `4` 张图片 |
| `comments.invalid_sticker` | `422` | `stickerId` 不存在或当前账号未解锁该贴纸 | 刷新可用贴纸包列表并引导用户重选 |
| `comments.invalid_paragraph_anchor` | `422` | `paragraphHash` 超过 128 字节、在目标文章中不存在，或与父评论段落锚点冲突 | 重新拉取最新文章正文锚点；回复时省略 `paragraphHash` |
| `comments.invalid_direction` | `422` | 评论投票 `direction` 不是 `"up"` 或 `"down"` | 设定投票仅传 `"up"` / `"down"`；撤回改调 `DELETE` |
| `comments.invalid_pagination` | `422` | `page`、`pageSize`、`limit`、`sortBy`、`sortOrder`、`authorOnly` 或 `previewReplies`（`0–5`）越界或格式非法 | 重置分页与排序查询参数为默认值 |
| `comments.invalid_cursor` | `422` | `/replies` 的 `cursor` 无法解码或结构损坏 | 丢弃失效游标，从首页（不带 `cursor`）重新加载回复 |
| `comments.video_not_found` | `404` | `/api/v1/videos/{videoRef}/comments` 目标视频不存在或尚未发布 | 提示视频不存在或已下架 |
| `comments.target_not_found` | `404` | 多态路径 `{targetType}/{targetRef}` 对应的目标作品不存在 | 提示目标内容不存在或已删除 |
| `comments.target_inaccessible` | `403` | 当前观众无权访问受限作品（如缺少或传错 `unlockToken`） | 引导完成作品解锁并将最新 `unlockToken` 传入请求 |
| `comments.not_found` | `404` | 指定 `{commentId}` 不存在、已被删除，或对当前观众不可见 | 从本地评论树移除该节点并提示评论已删除 |
| `comments.parent_not_found` | `404` | `parentCommentId` 指向的父评论不存在 | 提示原评论已不存在，刷新当前楼层 |
| `comments.invalid_parent` | `422` | `parentCommentId` 不属于当前请求的目标作品 | 确保回复请求提交到父评论所属的同一目标路径 |
| `comments.parent_tombstoned` | `422` | 尝试回复已删除转为墓碑（`tombstoned: true`）的根评论 | 在 UI 上隐藏墓碑评论的回复入口 |
| `comments.parent_not_approved` | `422` | 尝试回复尚处 `pending` 或已被 `rejected` 的未过审评论 | 待该评论审核通过后再开放回复 |
| `comments.not_root_comment` | `422` | 对非顶层子回复调用 `/replies` 或 `/pin` | 取该条目的 `rootCommentId` 查询回复，或改用 `/thread` / `/feature` |
| `comments.cannot_moderate` | `422` | 尝试对已墓碑化或未处于 `approved` 状态的评论执行置顶或精选 | 仅对正常展示的已过审评论显示置顶/精选操作 |
| `comments.not_pending` | `409` | 调用 `/approve` 或 `/reject` 时目标评论已非 `pending` 状态（如已被其他协作者处理） | 从待审队列移除该条目并刷新审核列表 |
| `comments.forbidden` | `403` | 非评论作者/作品作者尝试删评，或非作品作者/管理员尝试置顶、精选、拉取待审队列或审批 | 按当前登录者身份（`isTargetAuthor` 或管理权限）控制管理菜单可见性 |
| `comments.blocked` | `403` | 当前用户与作品作者或被回复评论作者之间存在拉黑关系 | 提示由于拉黑限制无法发表或投票互动 |
| `comments.comments_closed` | `403` | 作品作者已关闭该作品的评论区 | 将评论输入框置灰并展示“作者已关闭评论” |
| `comments.followers_only` | `403` | 作品仅允许作者粉丝评论，且当前用户尚未关注作者 | 展示一键关注作者入口，关注成功后再提交 |
| `comments.follow_duration_required` | `403` | 作品要求关注作者满 `params.days` 天方可评论 | 读取 `params.days` 提示需满足的关注天数门槛 |
| `comments.origin_denied` | `403` | 签发配图直传会话时请求 `Origin` 未通过上传签名白名单校验 | 确保从受信任站点同源发起直传会话申请 |
| `comments.image_upload_unavailable` | `503` | 对象存储直传签名器未装配或暂时不可用 | 降级为纯文本/贴纸评论，提示配图功能暂不可用 |
| `comments.rate_limited` | `429` | 发评、删评、投票、管理操作或配图签名触发账号级频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数冷却提交按钮，保留草稿内容 |
| `comments.service_unavailable` | `503` | 评论存储层或依赖服务暂时不可用 | 保留输入框草稿并提示稍后重试 |
