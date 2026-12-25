# 收藏夹与协作播单（`domains.favorites`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理用户收藏夹、多态作品条目（视频、动态、插画、专栏、帖子、回答、播客）、封面直传绑定、跨夹原子转移、公开播单订阅与多人协作审计日志，向外暴露 `favorites.repository@1` 与默认收藏夹快速写入端口 `favorites.default-video@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/favorites` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · 有界列表 · `Cache-Control: no-store` | 分页查询当前登录者名下全部收藏夹（含私密夹） |
| `POST /api/v1/me/favorites` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `Guarded` 限流 | 创建收藏夹并按需绑定已上传的封面 `assetKey` |
| `PATCH /api/v1/me/favorites/{favoriteId}` | `RequireActiveSession`（仅夹主 `owner`） | 幂等补丁 · `Guarded` 限流 | 三态局部更新收藏夹标题、简介、封面资产或公开/私密可见性 |
| `DELETE /api/v1/me/favorites/{favoriteId}` | `RequireSession`（仅夹主 `owner`；Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`）· `Guarded` 限流 | 事务级删除收藏夹及其条目、订阅关系、协作者与活动日志，解绑封面引用 |
| `PUT /api/v1/me/favorites/{favoriteId}/videos/{videoRef}` | `RequireActiveSession`（`owner` 或 `editor`） | 幂等 · `Interaction` 限流 | 将已发布视频幂等收入指定收藏夹（兼容 `videoId`、`DK1` 短码或 `videoUuid`） |
| `DELETE /api/v1/me/favorites/{favoriteId}/videos/{videoRef}` | `RequireSession`（`owner` 或 `editor`；校验 `Origin`） | 幂等 · `Interaction` 限流 | 从收藏夹幂等移除指定视频 |
| `GET /api/v1/me/favorites/{favoriteId}/videos` | `RequireSession`（校验可见性或协作者角色） | 只读 · 有界列表 · `Cache-Control: no-store` | 分页列出收藏夹内的视频类条目并实时水合卡片元数据 |
| `GET /api/v1/users/{uid}/favorites` | `Optional`（联动关系隐私与双向屏蔽校验） | 只读 · 有界列表 | 按用户公开 `uid` 分页查询其对外可见的收藏夹列表 |
| `POST /api/v1/favorites/cover-upload-sessions` | `RequireActiveSession`（非禁言；校验签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` 签名限流 | 签发 `favorite-cover` 用途（上限 `10 MiB`）的封面图片直传授权 |
| `PUT /api/v1/me/favorites/{favoriteId}/items/{targetType}/{targetRef}` | `RequireActiveSession`（`owner` 或 `editor`） | 幂等 · `Interaction` 限流 | 向收藏夹幂等添加或更新多态作品条目（支持备注 `note` 与自定义权重 `sortWeight`） |
| `DELETE /api/v1/me/favorites/{favoriteId}/items/{targetType}/{targetRef}` | `RequireSession`（`owner` 或 `editor`；校验 `Origin`） | 幂等 · `Interaction` 限流 | 从收藏夹幂等移除指定多态作品条目 |
| `GET /api/v1/me/favorites/{favoriteId}/items` | `RequireSession`（校验可见性或协作者角色） | 只读 · 有界列表 · `Cache-Control: no-store` | 按作品类型、标题/备注关键词 `q` 与排序方式分页查询收藏夹多态条目 |
| `PATCH /api/v1/me/favorites/{favoriteId}/items/reorder` | `RequireActiveSession`（`owner` 或 `editor`） | 幂等 · `Guarded` 限流 | 批量更新收藏夹内最多 `200` 个条目的自定义排序权重 `sortWeight` |
| `POST /api/v1/me/favorites/items/batch-transfer` | `RequireActiveSession`（源夹与目标夹均需 `owner` 或 `editor`） | 幂等重放安全 · `Guarded` 限流 | 在两个收藏夹之间原子移动（`move`）或复制（`copy`）最多 `100` 个条目 |
| `GET /api/v1/favorites/{favoriteId}` | `Optional`（私密夹或命中角色时禁缓存） | 只读 | 获取收藏夹详情、总条目数、当前访问者协作角色、订阅状态与前 `10` 条预览 |
| `PUT /api/v1/favorites/{favoriteId}/subscribe` | `RequireActiveSession`（禁止订阅自身收藏夹） | 幂等 · `Interaction` 限流 | 幂等订阅他人公开或有权限查看的收藏夹播单 |
| `DELETE /api/v1/favorites/{favoriteId}/subscribe` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Interaction` 限流 | 幂等取消订阅指定收藏夹播单 |
| `GET /api/v1/me/favorite-subscriptions` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · 有界列表 · `Cache-Control: no-store` | 分页列出当前账号已订阅且当前仍具查看权限的收藏夹播单 |
| `GET /api/v1/me/favorites/{favoriteId}/collaborators` | `RequireSession`（需具备 `owner`、`editor` 或 `viewer` 角色） | 只读 · `Cache-Control: no-store` | 列出指定收藏夹的全部协作者及其角色 |
| `PUT /api/v1/me/favorites/{favoriteId}/collaborators/{uid}` | `RequireActiveSession`（仅夹主 `owner`） | 幂等 · `Guarded` 限流 | 按目标用户 `uid` 添加协作者或修改其角色（`editor` / `viewer`） |
| `DELETE /api/v1/me/favorites/{favoriteId}/collaborators/{uid}` | `RequireSession`（夹主移除他人，或协作者本人退出） | 幂等 · `Guarded` 限流 | 移除指定协作者，或由协作者传入自身 `uid` 主动退出协作 |
| `GET /api/v1/favorites/{favoriteId}/activity-logs` | `Optional`（校验可见性、隐私与屏蔽关系） | 只读 · 有界列表 · `Cache-Control: no-store` | 分页读取收藏夹内条目增删、重排、跨夹转移与协作者变更的不可变审计日志 |
| `GET /api/v1/admin/favorites` | `RequirePermission("admin.moderation.cases.review")` | 只读 · `Cache-Control: no-store` | 按可见性、夹主 `ownerUid` 与关键词 `q` 全局分页检索收藏夹 |
| `PATCH /api/v1/admin/favorites/{favoriteId}` | `RequirePermission("admin.moderation.cases.review")` | 幂等 | 管理员强制将公开收藏夹转为私密或清空违规封面/修正标题 |

## 能力详解与调用示例

### 收藏夹生命周期与封面直传编排

- **三步封面上传与引用保护**：
  1. 调用 `POST /api/v1/favorites/cover-upload-sessions`（请求体可省略，默认 `contentType: "image/*"`，或显式传 `image/jpeg`、`image/png`、`image/webp`、`image/avif`、`image/gif`），获取有效期 `660s`、单文件上限 `10 MiB` 的 `uploadUrl` 与 `assetKey`。
  2. 客户端按返回的 `method` 与 `headers` 直接向存储边缘上传图片原始字节。
  3. 在 `POST /api/v1/me/favorites` 或 `PATCH /api/v1/me/favorites/{favoriteId}` 的 `cover` 字段中提交该 `assetKey`。服务端在同一数据库事务内通过 `assets.references@1` 将资产挂载至 `favorite/<favoriteId>` 的 `cover` 槽位，防止孤儿资产回收任务误删；若传入非本账号名下的 `assetKey`，拒绝为 `403 favorites.asset_ownership_mismatch`。
- **`PATCH` 三态更新与字段边界**：
  收藏夹对外统一采用自增正整数 `favoriteId` 寻址。`title` 去空白后为 `1–80` 个 Unicode 字符，`description` 不超过 `500` 字符，`cover` 不超过 `256` 字符，`visibility` 取值 `public`（默认）或 `private`。`PATCH` 请求中未出现的字段保持原值；`description` 与 `cover` 显式传 `null` 或 `""` 表示清空（清空 `cover` 会同步解绑旧封面资产引用），而 `title` 与 `visibility` 传 `null` 会分别返回 `422 favorites.invalid_input` 与 `422 favorites.invalid_visibility`。
- **主页收藏夹可见性与跨叶隐私联动**：
  `GET /api/v1/users/{uid}/favorites` 同时联动 `blocking.relations@1`（存在任一方向拉黑时返回 `403 favorites.privacy_restricted`）与 `profiles.relationship-privacy@1` 中的 `favorites` 隐私项（设为 `private` 时仅本人可见，设为 `followers` 时仅已关注粉丝可见，否则返回 `403 favorites.privacy_restricted`）；非本人访问时仅返回 `visibility: "public"` 的收藏夹。

请求示例（签发封面直传授权后创建私密收藏夹）：

```http
POST /api/v1/me/favorites HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "title": "作画参考与分镜解析",
  "description": "收集高质量原画、律表与镜头调度专栏",
  "cover": "favorite-cover-0194a000-0000-7000-8000-000000000001/2026/12/07/8a1f02c9d4e71122.webp",
  "visibility": "private"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "favoriteId": 1024,
    "ownerUid": 10001,
    "title": "作画参考与分镜解析",
    "description": "收集高质量原画、律表与镜头调度专栏",
    "cover": "favorite-cover-0194a000-0000-7000-8000-000000000001/2026/12/07/8a1f02c9d4e71122.webp",
    "visibility": "private",
    "createdAt": "2026-12-07T12:00:00Z",
    "updatedAt": "2026-12-07T12:00:00Z"
  }
}
```

### 多态条目收藏、自定义拖拽排序与跨夹批量转移

- **多态类型、主键归一化与容量上限**：
  `targetType` 支持 `video`、`moment`、`illustration`、`article`、`post`、`answer`、`podcast` 七类；`targetRef` 长度不超过 `128` 字符且不得包含 `/ \ ? #` 或控制字符。当 `targetType` 为 `video`（或调用视频快捷端点 `/videos/{videoRef}`）时，传入公开数字 `videoId`、`DK1` 短码或内部 `videoUuid` 均会自动解析并归一化为标准 `videoUuid` 存储，未发布或不存在的视频返回 `404 favorites.video_not_found`。单收藏夹容量由运行时配置 `library.FavoriteMaxItems` 控制（默认 `1000` 条）：对已在夹内的条目重复 `PUT` 更新备注 `note`（`<= 500` 字符）、标题覆盖 `title`（`<= 200` 字符）或 `sortWeight` 始终幂等放行，仅净新增超出上限时返回 `409 favorites.folder_full`。
- **夹内检索、水合与拖拽重排**：
  `GET /api/v1/me/favorites/{favoriteId}/items` 支持按 `targetType` 过滤、按 `q`（`<= 100` 字符，自动正则转义防注入）对 `title` 与 `note` 执行大小写不敏感匹配，以及通过 `sortBy` 切换 `added_desc`（默认）、`added_asc` 或 `custom`（按 `sortWeight ASC, addedAt DESC`）。读取时自动向视频卡片与空间作品目录水合最新封面、摘要、作者并标记 `available`。调用 `PATCH /api/v1/me/favorites/{favoriteId}/items/reorder` 时单批传入 `1–200` 项，未显式指定 `sortWeight` 的项默认按数组下标赋值为 `1, 2, ...`；注意 `reorder` 与 `batch-transfer` 直接匹配已落库的归一化 `targetRef`（视频类须传列表返回的 `targetRef` 即 `videoUuid`）。
- **跨夹原子批量转移（`POST /api/v1/me/favorites/items/batch-transfer`）**：
  单次支持 `1–100` 个条目在 `sourceFavoriteId` 与 `targetFavoriteId`（两者不可相同）之间执行 `move` 或 `copy`。调用者必须在**源夹与目标夹同时具备** `owner` 或 `editor` 权限；事务内会自动剔除目标夹已存在的重复槽位并仅按净新增条数校验目标夹剩余容量，源夹中不存在的引用计入 `skippedCount` 而不会中断整批事务，完成后在源夹与目标夹分别写入 `transfer_out` 与 `transfer_in` 审计日志。

请求示例（带个人学习备注收藏专栏并在两夹间原子移动）：

```http
PUT /api/v1/me/favorites/1024/items/article/0194a1b0-7c42-7000-8a10-3d2e1f004b12 HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "note": "第三节关于律表时间轴的拆解可直接复用",
  "sortWeight": 10
}
```

```http
POST /api/v1/me/favorites/items/batch-transfer HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "mode": "move",
  "sourceFavoriteId": 1024,
  "targetFavoriteId": 1025,
  "items": [
    {
      "targetType": "article",
      "targetRef": "0194a1b0-7c42-7000-8a10-3d2e1f004b12"
    }
  ]
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "mode": "move",
    "sourceFavoriteId": 1024,
    "targetFavoriteId": 1025,
    "transferredCount": 1,
    "skippedCount": 0
  }
}
```

### 公开播单订阅、多人协作角色与不可变审计日志

- **协作角色权限矩阵**：
  | 角色 | 查看私密夹详情 / 条目 / 协作者 / 审计日志 | 增删条目 / 重排权重 / 作为跨夹转移源或目标 | 修改收藏夹元数据 / 增删协作者 / 删除收藏夹 |
  |---|---|---|---|
  | `owner`（创建者） | 允许 | 允许 | 允许 |
  | `editor`（编辑协作者） | 允许 | 允许 | 禁止（仅允许通过 `DELETE .../collaborators/{自身uid}` 主动退出） |
  | `viewer`（只读协作者） | 允许 | 禁止（返回 `403 favorites.forbidden`） | 禁止（仅允许通过 `DELETE .../collaborators/{自身uid}` 主动退出） |

- **播单详情、订阅与审计追溯**：
  - `GET /api/v1/favorites/{favoriteId}` 一次返回收藏夹头信息、`itemCount`、当前访问者命中的 `viewerRole`、`subscribed` 布尔状态以及按 `custom` 权重排序的前 `10` 条 `itemsPreview`；当收藏夹为 `private` 或访问者命中角色时自动附加 `Cache-Control: no-store`。
  - `PUT /api/v1/favorites/{favoriteId}/subscribe` 仅允许对他人可见收藏夹执行（订阅自身收藏夹返回 `422 favorites.self_operation`），首次订阅原子递增 `subscriberCount`；若目标夹后续被改为私密或拉黑，`GET /api/v1/me/favorite-subscriptions` 会在水合阶段自动隐去当前已无权查看的条目。
  - `PUT /api/v1/me/favorites/{favoriteId}/collaborators/{uid}` 请求体省略时默认授予 `editor` 角色；夹主不可将自身添加为协作者（`422 favorites.self_operation`），且双方存在拉黑关系时拒绝为 `403 favorites.privacy_restricted`。所有协作者变更与条目写操作均写入 `GET /api/v1/favorites/{favoriteId}/activity-logs`，单条日志由不可变 `UUIDv7` `logId` 标识。

## 错误示范与排障

### 跳过封面直传授权绑定外部键或在 `PATCH` 中将必填属性置为 `null`

- **错误写法**：
  1. 未调用 `POST /api/v1/favorites/cover-upload-sessions`，直接把其他账号的 `assetKey` 填入 `cover`；
  2. 调用 `PATCH /api/v1/me/favorites/1024` 时发送 `{"title": null}` 或 `{"visibility": null}`。
- **错误响应（`403 Forbidden` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "favorites.asset_ownership_mismatch",
      "message": "Cover image does not belong to your account.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`assets.references@1` 在事务内强制校验 `assetKey` 预留记录归属当前夹主且用途为 `favorite-cover`。此外 `PATCH` 中仅 `description` 与 `cover` 支持传 `null` 置空，`title` 与 `visibility` 若无需改动应直接从 JSON 对象中省略对应键名。

### 跨夹批量转移源目相同、权限不足或对自身账号执行订阅与协作邀请

- **错误写法**：
  1. `POST /api/v1/me/favorites/items/batch-transfer` 传入相同的 `sourceFavoriteId` 与 `targetFavoriteId`，或目标夹仅具备 `viewer` 角色；
  2. 对自己创建的收藏夹调用 `PUT /api/v1/favorites/{favoriteId}/subscribe` 或在 `PUT .../collaborators/{uid}` 中传入夹主自己的 `uid`。
- **错误响应（`422 Unprocessable Entity` / `403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "favorites.self_operation",
      "message": "You cannot perform this action on your own folder or account.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：跨夹转移要求 `sourceFavoriteId != targetFavoriteId`、条数在 `[1, 100]` 之间（否则返回 `422 favorites.invalid_transfer`），且操作者在源夹与目标夹均须为 `owner` 或 `editor`（否则返回 `403 favorites.forbidden`）。前端在渲染收藏夹详情时可根据响应中的 `viewerRole == "owner"` 隐藏订阅按钮并禁止在协作者选择器中勾选本人。

### 重排或转移视频条目时误传非归一化短码或含路径分隔符的 `targetRef`

- **错误写法**：
  1. 向 `PUT /api/v1/me/favorites/1024/items/article/a%2Fb` 传入解码后包含 `/`、`?` 或 `#` 的引用（触发 `422 favorites.invalid_target`）；
  2. 视频入夹时使用 `DK1xxx` 短码，随后在 `PATCH .../items/reorder` 或 `batch-transfer` 中继续传 `DK1xxx` 而非列表返回的 `targetRef`（`videoUuid`），导致 `updatedCount: 0` 或全部落入 `skippedCount`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "favorites.invalid_target",
      "message": "Unsupported favorite item type or invalid reference.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：视频入夹时已被归一化为不可变 `videoUuid` 落库。客户端在执行拖拽重排与跨夹批量转移时，一律直接取 `GET .../items` 响应条目中的 `(targetType, targetRef)` 二元组回传。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `favorites.invalid_id` | `422` | 路径参数 `{favoriteId}` 非正整数 | 校验路由参数为正整数 `favoriteId` |
| `favorites.invalid_uid` | `422` | 路径参数 `{uid}` 非正整数 | 校验用户公开 `uid` 为正整数 |
| `favorites.invalid_input` | `422` | 标题为空或超 `80` 字符、简介超 `500` 字符、封面键超 `256` 字符、条目标题超 `200` 字符、备注超 `500` 字符、搜索词 `q` 超 `100` 字符、重排列表为空或超 `200` 项、封面 `contentType` 非允许图片类型或不允许置空的字段传了 `null` | 按字段长度、图片 MIME 白名单与三态规则校验表单输入 |
| `favorites.invalid_visibility` | `422` | `visibility` 不属于 `public` / `private`，或在 `PATCH` 中传了 `null` | 限制可见性选择器为 `public` 或 `private` |
| `favorites.invalid_pagination` | `422` | `page`、`pageSize`、`sortBy`、`sortOrder` 非法或超出偏移窗口（附 `details` 字段级明细） | 重置分页查询参数为默认值 `page=1&pageSize=20` |
| `favorites.invalid_target` | `422` | `targetType` 不属于七种受支持作品类型，或 `targetRef` 为空、超 `128` 字符、包含 `/ \ ? #` 及控制字符 | 使用受支持枚举并传入列表返回的规范 `targetRef` |
| `favorites.invalid_transfer` | `422` | `mode` 非 `move`/`copy`、源/目标 `favoriteId <= 0`、源目收藏夹相同或 `items` 数量不在 `[1, 100]` 内 | 禁用向当前所在收藏夹转移，超 `100` 条时按批拆分请求 |
| `favorites.invalid_role` | `422` | 协作者 `role` 不属于 `editor` 或 `viewer` | 限制协作者角色下拉项为 `editor` 与 `viewer` |
| `favorites.self_operation` | `422` | 夹主尝试订阅自己的收藏夹，或将自己添加为协作者 | 对 `viewerRole == "owner"` 的视图隐藏订阅与自我邀请操作 |
| `favorites.origin_denied` | `403` | 签发封面直传会话时浏览器请求源未通过签名 `Origin` 校验 | 确保从受信任站点同源上下文发起封面上传请求 |
| `favorites.asset_ownership_mismatch` | `403` | 创建或更新收藏夹时提交的 `cover` 资产键不属于当前账号 | 先通过本账号调用 `cover-upload-sessions` 直传获取新 `assetKey` |
| `favorites.forbidden` | `403` | 访问无权限的私密收藏夹，或非 `owner`/`editor` 尝试修改收藏夹、条目及协作者 | 按 `viewerRole` 控制编辑控件显隐并提示权限不足 |
| `favorites.privacy_restricted` | `403` | 目标用户的关系隐私设置限制查看收藏夹，或双方存在拉黑关系 | 展示隐私受限占位态，不自动重试 |
| `favorites.not_found` | `404` | 指定 `favoriteId` 的收藏夹不存在（含跨夹转移中的源夹或目标夹不存在） | 提示收藏夹不存在或已被删除，刷新列表 |
| `favorites.target_not_found` | `404` | 查询主页收藏夹或添加协作者时目标 `uid` 用户不存在 | 提示目标用户不存在 |
| `favorites.video_not_found` | `404` | 待收藏的视频不存在或尚未公开发布 | 提示稿件不存在或已下架 |
| `favorites.item_not_found` | `404` | 待操作的多态作品目标不存在或不可用 | 刷新当前收藏夹条目列表 |
| `favorites.folder_full` | `409` | 净新增收藏或跨夹转入超出单收藏夹条目容量上限（默认 `1000` 条） | 引导用户新建分卷收藏夹或清理旧条目后再添加 |
| `favorites.rate_limited` | `429` | 写操作或封面签名触发账号级速率限制（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数延迟重试 |
| `favorites.upload_unavailable` | `503` | 封面直传签名服务未就绪或对象存储不可用 | 允许用户暂不设置自定义封面先行创建收藏夹，或稍后重试 |
| `favorites.service_unavailable` | `503` | 数据库事务或下游依赖暂时不可用 | 保留用户当前选择状态并提示稍后重试 |
