# 图文动态与生活笔记（`domains.moments`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载短动态（`short`）与长图文笔记（`note`）的媒体直传签发、最多 `18` 张静态图片或实况照片（`Live Photo`）编排、图片锚点标注、跨体裁内嵌卡片与地理位置（POI）挂载、多档可见性与权益门控、标准化标签（`tagIds`）与商业推广强制披露、快转/引用转发链及管理端审核归档，并向关注流、个人空间、跨体裁标签聚合与评论系统输出标准扩展端口（`moments.author-feed@1`、`feed.sources@1`、`space.works@1`、`content.embed-resolvers@1`、`tags.content-sources@1`、`comments.targets@1`）。所有动态以 `UUIDv7`（`momentId`）寻址。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/moments/media-upload-sessions` | `RequireActiveSession` + 签名源校验（`BeginSigningWithRetry`） | 非幂等 · 签名通道限流 | 为单张图片或 `live_photo`（静态图 + 动态短片对）签发对象存储直传授权 |
| `POST /api/v1/moments` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 发布短动态、长图文笔记或带引用的转发动态 |
| `GET /api/v1/moments` | `Optional` + 合规守卫 `EvaluateCompliance` | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按话题或体裁游标分页浏览全站公开动态，自动过滤拉黑作者、拉黑标签（`blocking.content-policy@1`）与屏蔽词 |
| `GET /api/v1/moments/{momentId}` | `Optional` + 可见性与权益守卫 + `CheckCompliance` | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 获取单条动态详情，自动水合媒体多分辨率变体、锚点用户、内嵌卡、转发链与锁定商单披露（`commercialDisclosure`） |
| `PATCH /api/v1/moments/{momentId}` | `RequireActiveSession`（仅作者本人） | 幂等 · `admission.Interaction` 限流 | 局部更新动态文本、话题、`1–18` 项媒体、挂载卡片、可见性或评论策略 |
| `DELETE /api/v1/moments/{momentId}` | `RequireSession`（仅作者本人） | 非幂等（重复删除返回 `404`）· `admission.Interaction` 限流 | 作者软删除并归档自身动态 |
| `PUT /api/v1/moments/{momentId}/like` | `RequireActiveSession`（须对当前访问者可见） | 幂等 · `admission.Interaction` 限流 | 点赞指定动态并返回最新 `likeCount` |
| `DELETE /api/v1/moments/{momentId}/like` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Interaction` 限流 | 取消对指定动态的点赞并返回最新 `likeCount` |
| `POST /api/v1/moments/{momentId}/repost` | `RequireActiveSession`（源动态须允许转发） | 非幂等 · `admission.Interaction` 限流 | 对可访问的目标动态执行一键快转（`fast`）或引用转发（`quote`） |
| `GET /api/v1/admin/moments` | `RequirePermission`（`admin.moments.moderate`） | 只读 · `Cache-Control: no-store` | 管理端按状态（含已归档）、体裁、作者 `authorUid` 与关键词 `q` 检索全部动态 |
| `GET /api/v1/admin/moments/pending` | `RequirePermission`（`admin.moments.moderate`） | 只读 · `Cache-Control: no-store` | 管理端分页列出待审核（`status=pending`）的图文动态 |
| `POST /api/v1/admin/moments/{momentId}/approve` | `RequirePermission`（`admin.moments.moderate`） | 非幂等（已发布返回 `409`）· 审计 `moments.admin.approve` | 审核通过待审动态，可同步覆写 `ageRating` 与 `youthPoolApproved` |
| `POST /api/v1/admin/moments/{momentId}/reject` | `RequirePermission`（`admin.moments.moderate`） | 非幂等（已发布返回 `409`）· 审计 `moments.admin.reject` | 驳回待审动态并记录不超过 `500` 字符的驳回原因 |
| `DELETE /api/v1/admin/moments/{momentId}` | `RequirePermission`（`admin.moments.moderate`） | 非幂等 · 审计 `moments.admin.delete` | 管理端强制归档下架指定动态 |

## 能力详解与调用示例

### 1–18 张媒体与实况照片（Live Photo）多步上传编排

- **单媒体直传时序（每张图片或每组 Live Photo 独立申请一次会话）**：
  1. 调用 `POST /api/v1/moments/media-upload-sessions`：
     - 普通静态图（`kind: "image"`，默认）：校验 `imageContentType`（支持 `image/jpeg`、`image/png`、`image/webp`、`image/gif`、`image/avif`、`image/heic`、`image/heif`）与 `imageMaxBytes`（默认 `20 MiB`，硬上限 `50 MiB`），返回 `data.image` 直传凭证；
     - 实况照片（`kind: "live_photo"`）：同时校验 `motionContentType`（支持 `video/mp4`、`video/quicktime`、`video/webm`）与 `motionMaxBytes`（默认 `25 MiB`，硬上限 `50 MiB`），一次性返回 `data.image` 与 `data.motionVideo` 两份直传凭证；
  2. 客户端按凭证返回的 `method`、`uploadUrl` 与 `headers` 将字节流直传至对象存储；
  3. 组装 `1–18` 个媒体项提交 `POST /api/v1/moments`：`kind="image"` 时**仅填** `imageKey`（传 `motionVideoKey` 会被拒绝）；`kind="live_photo"` 时**必须同时传入** `imageKey` 与 `motionVideoKey`。
- **图片锚点（`anchors`）与提及隐私联动**：
  - 每张图片最多挂载 `20` 个锚点，归一化坐标 `x`、`y` 须在 `[0, 1]` 区间内；
  - `kind="user"` 锚点必须指定正整数 `targetUid`，服务端实时检查目标用户的 `allowMention` 隐私配置及双方拉黑状态，若对方禁止当前作者 `@` 提及则以 `403 moments.anchor_mention_forbidden` 阻断发布；`kind` 为 `item`、`location`、`text` 时须至少提供 `label`（`<= 120` 字符）或 `refId`（`<= 128` 字符）。
- **体裁与富附件边界**：
  - `short`（短动态）：`title` 可选（`<= 120` 字符），`body <= 2000` 字符；非快转动态须至少包含 `body`、`media` 或 `attachments` 之一。
  - `note`（长图文笔记）：`title` **必填**（`1–120` 字符），`body <= 20000` 字符。
  - `topics` 最多 `10` 个（单个去 `#` 后 `1–40` 字符，自动去重）；`tagIds` 最多 `20` 个正整数标签 ID，写入时经可选 `tags.resolve@1` 自动归一化同义词标签，并向 `tags.content-sources@1`（`kind="moment"`）提供跨体裁标签聚合；`attachments` 最多 `5` 项（支持 `video`、`article`、`moment`、`collection` 内嵌卡引用或带经纬度的 `poi` 地点）。
  - 商业推广声明支持作者自填 `containsCommercialPromotion` 与 `disclosureLabel`（`<= 120` 字符）；若已绑定官方商单（可选 `promotions.disclosures@1`，键 `"moment:" + momentId`），响应始终将锁定披露叠加至 `commercialDisclosure`（含 `locked: true`、`brandDealId` 与 `brandName`）。

请求示例（签发 Live Photo 双资产直传后发布带人物锚点的笔记）：

```http
POST /api/v1/moments HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "kind": "note",
  "title": "冬日漫展返图合集",
  "body": "现场光影超棒，附上实况照片记录！",
  "topics": ["漫展返图", "摄影日常"],
  "media": [
    {
      "kind": "live_photo",
      "imageKey": "moment-images/0194a1d0-1000-7000-8000-000000000001.heic",
      "motionVideoKey": "moment-videos/0194a1d0-1000-7000-8000-000000000002.mp4",
      "width": 1440,
      "height": 1920,
      "anchors": [
        {
          "x": 0.42,
          "y": 0.35,
          "kind": "user",
          "targetUid": 10086
        }
      ]
    }
  ],
  "visibility": "public",
  "commentPolicy": {
    "mode": "followers_min_days",
    "minFollowDays": 7
  }
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "momentId": "0194a1d2-8800-7000-9123-abcdef012345",
    "authorUid": 10001,
    "kind": "note",
    "title": "冬日漫展返图合集",
    "body": "现场光影超棒，附上实况照片记录！",
    "topics": ["漫展返图", "摄影日常"],
    "media": [
      {
        "mediaId": "0194a1d2-8801-7000-9123-abcdef012345",
        "kind": "live_photo",
        "imageKey": "moment-images/0194a1d0-1000-7000-8000-000000000001.heic",
        "motionVideoKey": "moment-videos/0194a1d0-1000-7000-8000-000000000002.mp4",
        "width": 1440,
        "height": 1920,
        "anchors": [
          {
            "anchorId": "0194a1d2-8802-7000-9123-abcdef012345",
            "x": 0.42,
            "y": 0.35,
            "kind": "user",
            "targetUid": 10086,
            "targetUser": {
              "uid": 10086,
              "username": "hoshi_art",
              "nickname": "星野"
            }
          }
        ]
      }
    ],
    "attachments": [],
    "visibility": "public",
    "status": "published",
    "ageRating": "all",
    "youthPoolApproved": false,
    "commentPolicy": {
      "mode": "followers_min_days",
      "minFollowDays": 7
    },
    "repostCount": 0,
    "likeCount": 0,
    "commentCount": 0,
    "viewerLiked": false,
    "createdAt": "2026-12-07T13:00:00Z",
    "updatedAt": "2026-12-07T13:00:00Z"
  }
}
```

### 可见性、权益门控、转发链与墓碑降级

- **可见性与权益门控契约**：
  - `public`：全站公开（受拉黑、拉黑标签与年龄分级合规约束）；
  - `followers_only`：仅作者自己及关注作者的粉丝可见（自动设置禁止搜索引擎收录头）；
  - `mutual_only`：仅作者自己及双向公开互关好友（非悄悄关注）可见；
  - `groups_only`：仅作者自己及位于 `allowedGroupIds`（必填 `1–20` 个由作者拥有的关注分组 `UUID`）内的成员可见；`allowedGroupIds` 明细仅对作者本人回显，不向外部访客暴露分组列表；
  - `private`：仅作者本人可见；
  - `sponsors_only` / `vip_only` / `paid`：作者本人始终放行；标明 `isTrialPreview=true` 的试看条目直接放行；其余访问经可选 `commerce.entitlements@1` 校验赞助档位（`requiredTierId`）、大会员或付费权益，未装配权益服务或校验不通过时闭环拒绝（`403 moments.entitlement_required`）。
- **快转与引用转发（`POST /api/v1/moments/{momentId}/repost`）**：
  - `mode="fast"` 允许空请求体一键快转；`mode="quote"` 须至少附带 `body`、`media` 或 `attachments` 之一（未显式传 `mode` 时，携带正文/媒体/附件自动归为 `quote`，否则归为 `fast`）。
  - 非 `public` 可见性或未处于 `published` 状态的动态禁止被转发（返回 `403 moments.repost_forbidden` 或 `404 moments.repost_target_unavailable`）。
  - 读取转发动态时，若上游 `parent` 或 `root` 原动态后续被作者删除、转为私密或拉黑了当前阅读者，当前转发动态本身不会报错崩溃，而是将 `repost.tombstone` 水合为 `{"unavailable": true, "reason": "deleted" | "blocked" | ...}` 供前端优雅渲染占位框。

## 错误示范与排障

### `kind="image"` 与 `kind="live_photo"` 的媒体键混填或 `note` 漏传标题

- **错误写法**：
  1. 媒体项 `kind` 保持默认 `"image"` 却同时传入了 `motionVideoKey`（或 `kind: "live_photo"` 漏传 `motionVideoKey`）；
  2. 发布 `kind: "note"` 长笔记时未传非空 `title`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "moments.invalid_media",
      "message": "Invalid moment media attachment.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：静态图禁止附带动态视频键，实况照片必须成对提供 `imageKey` 与 `motionVideoKey`；若不希望填写标题，应将动态 `kind` 设为 `"short"`。

### 选用 `groups_only` 可见性却漏传 `allowedGroupIds`，或 `followers_min_days` 评论策略未传天数

- **错误写法**：提交 `{"visibility": "groups_only", "body": "..."}` 而未传 `allowedGroupIds`（或 `PATCH` 将 `allowedGroupIds` 置空但未同步切走 `groups_only`）；或设置 `commentPolicy: {"mode": "followers_min_days"}` 漏传 `minFollowDays`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "moments.invalid_visibility",
      "message": "Invalid moment visibility setting.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`groups_only` 强制要求 `1–20` 个有效分组 ID；`followers_min_days` 评论门槛强制要求 `minFollowDays` 在 `[1, 3650]` 天范围内（否则返回 `422 moments.invalid_comment_policy`）。

### 尝试转发非公开动态或在图片锚点中圈出禁止被提及的用户

- **错误写法**：对仅粉丝可见（`followers_only`）或仅好友可见（`mutual_only`）的动态调用 `POST /api/v1/moments/{momentId}/repost`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "moments.repost_forbidden",
      "message": "This moment cannot be reposted.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：仅 `visibility="public"` 的已发布动态允许转发，客户端应在非公开动态卡片上置灰或隐藏转发按钮；若发布图片锚点遭遇 `403 moments.anchor_mention_forbidden`，提示作者移除受对方隐私限制的人物标签或改为纯文本标签（`kind: "text"`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `moments.invalid_input` | `422` | 标题/正文/话题/驳回原因超长、`note` 缺少标题、空动态（无正文/媒体/附件/快转）、非法 `status` 或 `ageRating` | 按体裁校验必填项与字符长度上限 |
| `moments.invalid_id` | `422` | 路径参数 `{momentId}` 为空 | 校验动态 `UUID` 路由参数 |
| `moments.invalid_kind` | `422` | 动态 `kind` 不属于 `short` 或 `note` | 修正动态体裁枚举值 |
| `moments.invalid_media` | `422` | 媒体超过 `18` 项、MIME 类型不支持、单文件大小超 `50 MiB`、`imageKey` 缺失或 `live_photo` 键值配对不合法 | 按 `image` / `live_photo` 规则校验媒体数组与上传参数 |
| `moments.invalid_anchor` | `422` | 单图锚点超过 `20` 个、坐标超出 `[0, 1]`、`user` 锚点缺少正整数 `targetUid` 或其他锚点同时缺少 `label` 与 `refId` | 校验锚点归一化坐标与必填目标属性 |
| `moments.invalid_attachment` | `422` | 附件超过 `5` 项、类别不支持、内容引用缺失 `refId` 或 `poi` 经纬度/名称越界 | 检查挂载卡片或地理位置字段合法性 |
| `moments.invalid_visibility` | `422` | `visibility` 枚举非法，或 `groups_only` 未提供 `1–20` 个非空 `allowedGroupIds` | 选择分组可见时强制要求勾选至少一个关注分组 |
| `moments.invalid_comment_policy` | `422` | 评论策略 `mode` 非法，`commentPolicy` 被显式置为 `null`，或 `followers_min_days` 的 `minFollowDays` 超出 `[1, 3650]` | 修正评论权限模式与关注天数范围 |
| `moments.invalid_repost` | `422` | `repost.mode` 非 `fast`/`quote`、缺少 `parentMomentId`，或 `quote` 模式未附带任何正文/媒体/附件 | 纯快转使用 `fast`，引用转发要求填写评论或配图 |
| `moments.invalid_pagination` | `422` | `limit` / `pageSize` 超出 `[1, 100]` 或 `page < 1` | 重置为默认分页大小 `20` |
| `moments.invalid_cursor` | `422` | 列表游标解码失败、时间戳为负或锚点 ID 为空 | 清空 `cursor` 从首屏重新加载 |
| `moments.origin_denied` | `403` | 媒体直传会话请求的 `Origin` 未在签名白名单内 | 从授信同源站点发起直传签名请求 |
| `moments.forbidden` | `403` | 非动态作者本人尝试 `PATCH` 编辑或 `DELETE` 删除该动态 | 仅对本人创作的动态展示编辑与删除菜单 |
| `moments.visibility_restricted` | `403` | 动态处于 `private`、`followers_only`、`mutual_only` 或 `groups_only` 且当前访问者不满足查看或点赞条件 | 展示“因作者隐私设置暂不可见”提示态 |
| `moments.entitlement_required` | `403` | 动态处于 `sponsors_only`、`vip_only` 或 `paid` 门控且当前访问者缺少对应赞助/大会员/付费权益（或权益评估器未装配） | 引导用户开通对应赞助档位、大会员或购买付费内容 |
| `moments.user_blocked` | `403` | 当前访问者与动态作者之间存在任一方向的拉黑关系 | 展示拉黑隔离提示态，不自动重试 |
| `moments.youth_restricted` | `403` | 当前会话受青少年模式或内容年龄分级限制无法浏览 | 展示年龄分级/青少年模式拦截提示 |
| `moments.anchor_mention_forbidden` | `403` | 图片 `user` 锚点圈出的某位用户开启了禁止被 `@` 提及或与作者存在拉黑关系 | 引导作者移除受限用户锚点后重新提交 |
| `moments.repost_forbidden` | `403` | 目标源动态为非公开可见性或禁止转发 | 提示该动态不支持转发 |
| `moments.not_found` | `404` | `momentId` 不存在、已归档删除或尚未通过审核对外不可见 | 提示动态不存在或已被删除 |
| `moments.repost_target_unavailable` | `404` | 待转发的源动态不存在、已归档或对当前用户不可见 | 提示原动态已失效，终止转发提交流程 |
| `moments.already_published` | `409` | 管理端尝试对已处于 `published` 状态的动态再次执行审核通过或驳回 | 刷新待审队列，移除已处理条目 |
| `moments.rate_limited` | `429` | 触发直传签名、互动写入或详情查询频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数退避重试 |
| `moments.upload_unavailable` | `503` | 对象存储直传签名器未配置或暂时不可用 | 提示图片上传服务暂不可用，保留草稿文本 |
| `moments.service_unavailable` | `503` | 动态存储、可见性依赖或资料水合服务暂时不可用 | 提示服务繁忙并支持稍后重试 |
