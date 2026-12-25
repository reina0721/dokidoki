# 视频合集与多季连载剧集（`domains.collections`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理 DokiDoki 视频合集（`collection`）与多季连载剧集（`series`）的创建、封面资产引用绑定、分季分集编排、单集卡片批量水合以及观众追剧订阅，通过 `videos.access@1`、`videos.cards@1` 与 `assets.references@1` 协同宿主视频与媒体存储生命周期。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/video-collections/cover-upload-sessions` | `RequireActiveSession`（强校验上传签名 `Origin`） | 非幂等 · 上传签名限流 | 签发 `collection-cover` 用途的封面直传授权（单图上限 `10 MiB`） |
| `POST /api/v1/video-collections` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 创建新的视频合集或多季连载，原子绑定封面资产与初始分季目录 |
| `GET /api/v1/video-collections/{collectionId}` | `Optional`（`private` 合集仅拥有者可读） | 只读 | 获取合集详情、分季分集列表、水合后的视频卡片及当前访客订阅状态 |
| `PATCH /api/v1/video-collections/{collectionId}` | `RequireActiveSession`（仅合集拥有者） | 幂等覆盖 · `admission.Guarded` 限流 | 按三态 `PATCH` 更新合集类型、标题、简介、封面或公开/私密可见性 |
| `DELETE /api/v1/video-collections/{collectionId}` | `RequireActiveSession`（仅合集拥有者） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 在同一事务内删除合集、清空关联订阅记录并将封面资产标记为归档 |
| `PUT /api/v1/video-collections/{collectionId}/seasons` | `RequireActiveSession`（仅合集拥有者） | 幂等全量替换 · `admission.Guarded` 限流 | 全量替换合集的分季（最多 `50` 季）与有序剧集列表（总计最多 `500` 集） |
| `PUT /api/v1/video-collections/{collectionId}/subscription` | `RequireActiveSession`（`private` 合集禁止他人订阅） | 幂等订阅 · `admission.Interaction` 限流 | 订阅指定合集并返回最新 `subscriberCount`（重复订阅不重复累加计数） |
| `DELETE /api/v1/video-collections/{collectionId}/subscription` | `RequireActiveSession` | 幂等退订 · `admission.Interaction` 限流 | 取消订阅指定合集并返回最新 `subscriberCount` |
| `GET /api/v1/me/video-collection-subscriptions` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页查询当前登录账号订阅的合集列表及订阅时间 |
| `GET /api/v1/users/{uid}/video-collections` | `Optional`（本人查看含 `private` 合集；他人仅见 `public`） | 只读 | 分页查询指定用户创建的视频合集与剧集 |
| `GET /api/v1/admin/video-collections` | `RequirePermission("admin.videos.moderate")` | 只读 · `Cache-Control: no-store` | 按可见性、类型、作者 `ownerUid` 与关键词 `q` 全局分页检索合集与连载 |
| `DELETE /api/v1/admin/video-collections/{collectionId}` | `RequirePermission("admin.videos.moderate")` | 非幂等（不存在返回 `404`） | 管理员强制删除违规视频合集并清空关联订阅 |

## 能力详解与调用示例

### 封面直传与多季分集编排

- **封面资产预留与事务绑定时序**：
  1. 需要设置合集独立封面时，先调用 `POST /api/v1/video-collections/cover-upload-sessions` 获取 `uploadUrl`、`method`、`headers` 与 `assetKey`（上限 `10 MiB`，有效期约 11 分钟），按返回的 HTTP 方法与请求头完成字节上传；
  2. 在 `POST /api/v1/video-collections` 或 `PATCH /api/v1/video-collections/{collectionId}` 的 `cover` 字段中提交该 `assetKey`。存储层在同一数据库事务内调用 `assets.references@1` 将资产挂载至 `collection/{collectionId}` 的 `cover` 槽位；`PATCH` 显式传 `"cover": null` 时自动解除资产挂载。
- **分季分集校验与单集寻址归一化**：
  - `kind` 支持 `"collection"`（常规主题合集，默认）与 `"series"`（按季连载番剧/系列）；`visibility` 支持 `"public"`（默认）与 `"private"`。
  - 单合集最多包含 `50` 个季（`seasonNumber` 在合集内唯一，省略或 `<= 0` 时按数组下标 `1..N` 自动编号，`title` 长度 `<= 120` 字符），跨全季累计最多 `500` 集。
  - 写入 `episodes[].videoUuid` 时可传入规范 `videoUuid`、公开 `videoId` 或 `DK1` 短码，服务端统一解析并持久化为小写规范 `videoUuid`；同一季内禁止重复编入同一视频。编入自身或参与共创的视频允许尚处于未发布草稿态，编入他人视频则必须已处于 `published` 且非 `private` 可见性。读取详情与列表时，服务端通过 `videos.cards@1` 自动批量水合每集的 `videoId`、`videoTitle`、`videoCover` 与 `duration`。
- **`PATCH /api/v1/video-collections/{collectionId}` 三态语义**：
  `description`（`<= 2000` 字符）与 `cover`（`<= 256` 字符）支持传 `null` 清空；`kind`、`title`（`1–120` 字符）与 `visibility` 传 `null` 返回 `422 collections.invalid_input`。修改分季与剧集顺序统一走 `PUT /api/v1/video-collections/{collectionId}/seasons`。

请求示例（创建双集连载剧集）：

```http
POST /api/v1/video-collections HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "kind": "series",
  "title": "分布式存储系统精讲",
  "description": "从共识日志到多副本事务一致性的完整系列课程。",
  "cover": "collection-cover/0194a1b0-series.webp",
  "visibility": "public",
  "seasons": [
    {
      "seasonNumber": 1,
      "title": "第一季：复制与选主",
      "episodes": [
        {
          "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
          "episodeNumber": 1,
          "sortOrder": 1,
          "customTitle": "第 1 话 状态机复制基础"
        },
        {
          "videoUuid": "DK1x9Km3pQ7v",
          "episodeNumber": 2,
          "sortOrder": 2,
          "customTitle": "第 2 话 租约与脑裂防护"
        }
      ]
    }
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "collectionId": "0194a200-3b10-7000-9c12-4a8e2f109d01",
    "owner": {
      "uid": 10086,
      "username": "reina",
      "nickname": "Reina"
    },
    "kind": "series",
    "title": "分布式存储系统精讲",
    "description": "从共识日志到多副本事务一致性的完整系列课程。",
    "cover": "collection-cover/0194a1b0-series.webp",
    "visibility": "public",
    "seasons": [
      {
        "seasonNumber": 1,
        "title": "第一季：复制与选主",
        "episodes": [
          {
            "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
            "videoId": 10041,
            "episodeNumber": 1,
            "sortOrder": 1,
            "customTitle": "第 1 话 状态机复制基础",
            "videoTitle": "微内核扩展装配实战",
            "duration": 612.5
          },
          {
            "videoUuid": "0194a1c5-8d11-7000-8b22-5f1a9c007e34",
            "videoId": 10042,
            "episodeNumber": 2,
            "sortOrder": 2,
            "customTitle": "第 2 话 租约与脑裂防护",
            "videoTitle": "副本集租约设计",
            "duration": 745.0
          }
        ]
      }
    ],
    "subscriberCount": 0,
    "createdAt": "2026-12-07T12:15:00Z",
    "updatedAt": "2026-12-07T12:15:00Z"
  }
}
```

### 幂等追剧订阅与退订

- `PUT /api/v1/video-collections/{collectionId}/subscription` 与 `DELETE /api/v1/video-collections/{collectionId}/subscription` 均在事务内通过唯一索引（`collectionId + accountId`）维护 `subscriberCount`：重复 `PUT` 订阅同一公开合集或对未订阅合集调用 `DELETE` 均幂等返回 `200 OK` 与准确的 `subscribed` 布尔值及 `subscriberCount`，无需前端自行做差值竞态修正。

## 错误示范与排障

### 同一季内重复添加同一视频（例如混传 `videoUuid` 与其对应的 `DK1` 短码）

- **错误写法**：
  在第一季 `episodes` 数组中同时放入 `"videoUuid": "0194a1c5-8d11-7000-8b22-5f1a9c007e34"` 与指向同一稿件的 `"videoUuid": "DK1x9Km3pQ7v"`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "collections.invalid_input",
      "message": "Invalid video collection parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：服务端在去重前会先将每个单集引用解析为底层规范 `videoUuid`。同一季内每个 `videoUuid` 仅允许出现一次；若需在不同专题中复用，可拆分到不同季或不同合集。

### 尝试将他人的未发布草稿或私密视频编入合集

- **错误写法**：调用 `PUT /api/v1/video-collections/{collectionId}/seasons` 时传入非本人创作且处于 `private` 或 `pending` 状态的 `videoUuid`。
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "collections.video_not_found",
      "message": "One or more referenced videos could not be found or are not accessible.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：为防止通过合集探测他人未公开稿件的存在性，服务端对不存在或无权引用的他人非公开视频统一返回 `404 collections.video_not_found`。仅编入本人/共创稿件或全站已正式发布的非私密视频。

### 非拥有者访问或订阅私密合集，或向 `PATCH` 传入 `seasons` 字段

- **错误写法**：
  1. 其他账号对 `visibility: "private"` 的合集调用 `GET /api/v1/video-collections/{collectionId}` 或 `PUT .../subscription`（触发 `403 collections.forbidden`）；
  2. 调用 `PATCH /api/v1/video-collections/{collectionId}` 时在请求体中附带 `"seasons": [...]`（严格解码器拒绝未知字段返回 `400 http.bad_request`）。
- **正确写法**：私密合集仅创作者本人可读写，开放订阅前先 `PATCH` 切换 `"visibility": "public"`；调整分季与剧集列表必须单独调用 `PUT /api/v1/video-collections/{collectionId}/seasons`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `collections.invalid_id` | `422` | 路径参数 `collectionId` 为空 | 校验合集 `UUIDv7` 路径参数非空 |
| `collections.invalid_input` | `422` | `kind` 或 `visibility` 枚举非法、标题/简介/封面超长、分季超过 `50` 季、总集数超过 `500` 集、季号或单季内视频重复、`PATCH` 必填字段传 `null`，或路径 `uid <= 0` | 按字段边界校验表单输入并移除同季重复剧集 |
| `collections.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或偏移窗口超过 `10000` | 重置为默认分页 `page=1&pageSize=20` |
| `collections.not_found` | `404` | 目标 `collectionId` 对应的合集不存在 | 提示合集不存在或已被创作者删除 |
| `collections.video_not_found` | `404` | 分季列表中引用的一个或多个视频不存在，或属于他人未发布/私密稿件 | 移除失效或无权引用的剧集条目后重新保存 |
| `collections.forbidden` | `403` | 非合集拥有者修改/删除合集，或非拥有者读取/订阅 `private` 合集 | 隐藏编辑/订阅入口并提示该合集为私密状态 |
| `collections.origin_denied` | `403` | 申请合集封面直传授权时 `Origin` 未通过上传签名白名单校验 | 确保从受信任前端同源发起封面签名请求 |
| `collections.rate_limited` | `429` | 触发 `Guarded`、`Interaction` 或上传签名频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `collections.upload_unavailable` | `503` | 对象存储直传签名服务未配置或暂时不可用 | 提示封面上传服务暂不可用，可先不带封面创建合集 |
| `collections.service_unavailable` | `503` | 数据库事务、封面资产引用校验（如传入未上传校验的 `cover` 键）或视频访问服务失败 | 先确认封面直传已完成，或稍后重试保存 |
