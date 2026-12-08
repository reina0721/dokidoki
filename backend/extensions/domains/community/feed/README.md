# 综合关注动态流（`domains.feed`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

个人访问令牌仅适用于 OpenAPI 标有 `x-pat-scope` 的操作，所需范围为 `feed:read`，按操作精确匹配。

聚合当前登录用户所关注创作者（或指定关注分组 `groupId`）的视频、图文动态、专栏文章、圈子帖、转发、直播、回答、插画、漫画、摄影、提问与词条时间线，采用推拉结合（中小创作者写扩散收件箱 `feed.fanout@1` + 头部创作者与 `feed.sources@1` 读拉取）的 N 路归并去重游标流，并在可选绑定下支持跨体裁标签屏蔽展开、原生推广卡片插入以及按类别隔离的已读水位线与未读增量统计。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/feed` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 按 `kind` 与可选 `groupId` 拉取关注动态流，自动注入关注备注并执行屏蔽过滤 |
| `PUT /api/v1/feed/watermark` | `RequireSession`（Cookie 写请求校验同源 `Origin`） | 幂等 | 更新当前账号在指定 `kind` 维度下的已读毫秒水位线与锚点条目 ID |
| `GET /api/v1/feed/unread-count` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 统计当前账号在指定 `kind`（及可选 `groupId`）下晚于已读水位线的新增去重动态数 |

## 能力详解与调用示例

### N 路归并游标流与返回形态切换

- **推拉结合与多源归并机制**：
  - 粉丝数低于阈值（`runtimecfg` `feed.celebrityFollowerThreshold`，默认 `5000`）的创作者发布内容时通过后台作业 `feed.fanout-write` 写入粉丝收件箱（默认保留 `30` 天）；高粉创作者与被动注册的 `feed.sources@1` 内容源在读取时实时拉取。
  - 服务端按 `(createdAt DESC, mergeID DESC)` 对收件箱与各体裁实时流执行确定性 N 路归并，并按 `(kind, id)` 与 `videoId` 双键去重；同时联动 `blocking.content-policy@1`（若绑定 `tags.resolve@1` 则自动展开同义合并与子标签 ID 及本地化标签名）跨全部体裁剔除被拉黑/隐藏的作者、屏蔽标签（同时检查视频标签、`item.Extra["tagIds"]` 与 `item.Tags`）及命中关键词/正则的标题与正文（触发过滤不足一页时自动向后回填最多 `1` 页），再通过 `relationships.aliases@1` 填充 `uploaderAlias` / `authorAlias`。
  - 当可选能力 `promotions.feed-injector@1` 处于绑定状态时，综合多态流在选定自然条目并**仅基于自然条目计算 `meta.page.nextCursor`** 后请求推广槽位（携带 `surface="following_feed"`、通过 `commerce.entitlements@1` 读取的 `viewerIsVIP`、合规青少年模式标记 `youthOnly`、当前页自然键及用户屏蔽作者/标签），将返回的推广卡片以 `sponsored`（`isSponsored`、`badge`、`disclosureText`、`campaignId`、`creativeId`、`impressionToken`、`landingUrl`）附加字段插槽混排，不偏移、不跳过且不重复自然分页；传统扁平视频流与动态流响应形态保持不变。
- **`kind` 取值与响应载荷分支**：
  - `kind` 别名自动归一化（`videos -> video`、`moments -> moment`、`articles -> article`、`posts`/`circle_post -> post`、`reposts -> repost`、`lives -> live`、`answers -> answer`、`illustrations -> illustration`、`photos -> photo`、`questions -> question`、`entries`/`wiki -> entry`）。
  - `GET /api/v1/feed` 省略 `kind` 时默认按 `video` 返回扁平 `FeedVideoItem[]`（同时兼容 `page`/`pageSize` 偏移分页与 `cursor`/`limit` 游标分页）；
  - `kind=moment` 返回扁平 `FeedMomentItem[]`（仅游标分页）；
  - `kind` 为 `all`、`article`、`post`、`repost`、`live`、`answer`、`illustration`、`manga`、`photo`、`question` 或 `entry` 时，统一返回多态信封数组 `FeedUnifiedItem[]`（`itemType` 标明体裁，`id` 为带前缀归并键如 `v:1042`、`m:0194...`、`article:0194...`，并按体裁填充 `video`、`moment` 或 `content` 子对象；推广插槽条目额外携带 `sponsored` 对象）。

请求示例（按关注分组拉取全量综合游标流）：

```http
GET /api/v1/feed?kind=all&groupId=0194a1b2-3e10-7000-9c01-4a5b6c7d8e9f&limit=20 HTTP/1.1
Cookie: dokidoki_session=<opaque-session>
```

响应示例（`200 OK`）：

```json
{
  "data": [
    {
      "itemType": "moment",
      "id": "m:0194a1c0-5500-7000-8b01-112233445566",
      "createdAt": "2026-12-07T12:30:00Z",
      "moment": {
        "momentId": "0194a1c0-5500-7000-8b01-112233445566",
        "authorUid": 10086,
        "authorUsername": "hoshi_art",
        "authorNickname": "星野",
        "authorAlias": "每周六晚歌回画师",
        "kind": "image",
        "body": "新曲封面草稿完成",
        "mediaCount": 2,
        "visibility": "public",
        "repostCount": 4,
        "commentCount": 12,
        "createdAt": "2026-12-07T12:30:00Z"
      }
    }
  ],
  "meta": {
    "page": {
      "pageSize": 20,
      "hasMore": true,
      "nextCursor": "eyJ0IjoxNzY1MTEwNjAwMDAwLCJpZCI6Im06MDE5NGExYzAtNTUwMC03MDAwLThiMDEtMTEyMjMzNDQ1NTY2In0"
    }
  }
}
```

### 已读水位线推进与未读增量轮询

- **两步未读提示编排**：
  1. 客户端在顶部导航或关注页后台定时调用 `GET /api/v1/feed/unread-count?kind=all`（不传 `kind` 默认为 `all`，与 `GET /api/v1/feed` 默认 `video` 不同）。当去重未读条数超过 `maxUnreadCount`（默认 `999`）时提前短路停止扫描，返回 `"unreadCount": 999, "capped": true`（界面可展示 `999+`）；
  2. 用户下拉刷新阅读最新一条动态后，调用 `PUT /api/v1/feed/watermark` 上报该维度 `kind` 的 `lastReadAt`（Unix 毫秒时间戳；传 `0` 或省略时服务端自动取当前服务器毫秒时钟）与可选 `lastItemId`（`<= 128` 字符）。各 `kind`（如 `all`、`video`、`moment`）的水位线彼此独立持久化。

请求示例（推进全量流已读水位线）：

```http
PUT /api/v1/feed/watermark HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "kind": "all",
  "lastReadAt": 1765110600000,
  "lastItemId": "m:0194a1c0-5500-7000-8b01-112233445566"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "kind": "all",
    "lastReadAt": 1765110600000,
    "lastItemId": "m:0194a1c0-5500-7000-8b01-112233445566",
    "updatedAt": "2026-12-07T12:30:05Z"
  }
}
```

## 错误示范与排障

### 跨 `kind` 混用不透明分页游标 `cursor`

- **错误写法**：先请求 `GET /api/v1/feed?kind=video&limit=20` 拿到视频专用游标 `nextCursor`，在用户切换到综合页签后直接把同一个 `cursor` 传给 `GET /api/v1/feed?kind=all&cursor=...`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "feed.invalid_cursor",
      "message": "Invalid feed pagination cursor.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`kind=video`、`kind=moment` 与综合归并流 `kind=all` 的内部游标载荷格式不同（综合流游标强制要求带体裁前缀的归并键如 `v:`、`m:`、`article:`）。切换 `kind` 或 `groupId` 时必须清空本地游标从首页重新拉取。

### 传入他人或已删除的关注分组 `groupId`

- **错误写法**：在 URL 查询串携带已被删除或不属于当前登录账号的 `groupId` 请求 `GET /api/v1/feed?kind=all&groupId=...`。
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "feed.group_not_found",
      "message": "Feed group not found.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：关注分组按所有者严格隔离。捕获 `404 feed.group_not_found` 时客户端应回退到不带 `groupId` 的默认全部关注流，并重新拉取 `GET /api/v1/me/feed-groups` 同步分组页签。

### 更新水位线时将 ISO-8601 字符串或负数传给 `lastReadAt`

- **错误写法**：把条目卡片上的 `createdAt` 字符串直接塞入水位线请求体，或传入负数时间戳与超长 `lastItemId`（`> 128` 字符）。
- **错误响应（`400 Bad Request` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "feed.invalid_input",
      "message": "Invalid feed request parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`lastReadAt` 必须为非负 `int64` Unix 毫秒整数；若客户端仅需标记“截至当前时刻全部已读”，可直接传 `"lastReadAt": 0` 交由服务端使用统一时钟落库。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `feed.invalid_kind` | `422` | `kind` 不属于 `all`、`video(s)`、`moment(s)`、`article(s)`、`post(s)`、`repost(s)`、`live(s)`、`answer(s)`、`illustration(s)`、`manga`、`photo(s)`、`question(s)`、`entry`/`entries`/`wiki` | 限制页签筛选枚举值 |
| `feed.invalid_cursor` | `422` | `cursor` Base64 解码失败、时间戳为负或跨 `kind` 混用了游标结构 | 丢弃旧游标，不带 `cursor` 重新请求首屏 |
| `feed.invalid_pagination` | `422` | `limit` / `pageSize` 超出 `[1, 100]`，或 `page < 1` | 将每页条数修正至 `20`（最大 `100`） |
| `feed.invalid_input` | `422` | 水位线 `lastReadAt < 0` 或 `lastItemId` 超过 `128` 个 Unicode 字符 | 传入非负毫秒时间戳或 `0`，截断过长锚点 ID |
| `feed.group_not_found` | `404` | 查询参数 `groupId` 对应的关注分组不存在或不属于当前用户 | 自动切回全部关注页签并刷新分组列表 |
| `feed.service_unavailable` | `503` | 关注图谱、分组仓库或底层内容流存储不可用 | 保留已缓存时间线卡片并提示稍后下拉刷新 |
