# 02 · 无全局堆积物的统一现代 HTTP / API 协议规范

[← 返回总览索引](README.md) · [← 上一篇：01 历史包袱底账](01-legacy-debt-ledger.md) · [下一篇：03 全量 i18n 与表达架构 →](03-decentralized-i18n-expression.md)

本规范面向完全重做的新 `web`、新 `console` 及未来移动端/第三方客户端，遵循 **“外简内深 · 规则统一而资产分散 · 零全局堆积物”**：所有客户端只面对一套极度一致的现代 HTTP/JSON 协议，而所有路由、DTO、语义错误码、本地化词条与 OpenAPI 片段完全分散收口于各自业务叶内部。

---

## 一、核心原则与“反全局堆积”架构边界

| 维度 | 统一在公共协议层（`contracts/transport` + `platform/webpolicy`） | 分散在各业务扩展内部（`domains/<group>/<leaf>/`） |
|---|---|---|
| **信封结构** | 通用泛型成功信封 `Envelope[T]`、通用错误信封 `ErrorEnvelope`、通用分页元信息 `PageMeta` | 具体业务资源 DTO、请求结构、字段校验规则 |
| **错误语义码** | 命名空间语法规则（`<namespace>.<reason>`）与 4 个平台保留前缀（`http.*`/`auth.*`/`admission.*`/`validation.*`） | **全部业务错误码常量**（严格使用本叶前缀 `<leaf>.*`，绝不进入全局公共文件） |
| **HTTP 写出与解码** | `Responder` 端口（状态码、JSON 编解码、严格反序列化、`Content-Language`、`Vary`、`requestId` 注入） | 业务状态枚举 → `(HTTP Status, Code, Params)` 映射 |
| **接口契约文档** | `extcatalog openapi` 离线拼装与路由 1:1 校验工具 | 每个 HTTP 叶自持 `openapi.yaml` 片段（仅描述本叶路径、模型与错误码） |

> **零冲突证明**：新增或修改任意业务接口的路由、DTO 或错误码，仅修改该叶自身目录文件，**零改动 `contracts/`、`platform/` 或任何共享全局表**；删除该叶目录后，其路由、错误码和 OpenAPI 片段自动 100% 消失。

---

## 二、URL 版本化、资源化路由与 HTTP 动词铁律

1. **统一版本前缀**：所有业务与管理端 HTTP API 统一挂载于 `/api/v1/...`；管理控制台接口统一收口于 `/api/v1/admin/...`（便于网关独立限流、审计与访问控制）。基础设施探针保持云原生惯例 `/healthz` 与 `/readyz`（位于 `/api/v1` 外）。
2. **严格 HTTP 方法语义**：
   - `GET`：**100% 纯只读、幂等、零写副作用**。严禁在 `GET` 中登出、签发直传 URL、写入观看历史或修改数据库。
   - `POST`：创建非幂等资源，或触发具名状态动作（如 `POST /api/v1/auth/logout`、`POST /api/v1/videos/{videoId}/views`、`POST /api/v1/avatars/upload-sessions`）。
   - `PUT`：幂等全量替换或幂等关系/状态设定（如 `PUT /api/v1/relationships/following/{uid}`、`PUT /api/v1/videos/{videoId}/vote`、`PUT /api/v1/admin/rbac/roles/{roleId}/permissions`）。
   - `PATCH`：局部更新（如 `PATCH /api/v1/me/profile`、`PATCH /api/v1/me/settings`、`PATCH /api/v1/feed-groups/{groupId}`）。未传字段绝对保持原值，显式传 `null` 仅作用于明确声明为可空的字段。
   - `DELETE`：删除资源或取消关系。**严禁读取请求 Body**；目标资源一律通过路径参数指定（如 `DELETE /api/v1/videos/{videoId}/vote`、`DELETE /api/v1/comments/{commentId}`）。
3. **CORS 预检同步升级**：[platform/webpolicy/internal/cors/policy.go](../../../backend/extensions/platform/webpolicy/internal/cors/policy.go#L57) 放行方法补齐为 `GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS`；任何鉴权或业务错误均**严禁删除**已注入的 CORS 响应头，保证浏览器前端能正常读取结构化错误体。
4. **命名规范**：URL 路径使用小写连字符复数名词（`kebab-case`，如 `/api/v1/feed-groups`），JSON 字段统一使用 `camelCase`，彻底清除 `...Controller`、动词拼路径（`addNewUid2FeedGroup`、`existsCheck`、`registering`）及历史拼写错（`privary`）。

---

## 三、极简统一响应信封与错误双轨协议

### 3.1 HTTP 状态码使用准则（彻底终结 HTTP 200 吞错误）

| 状态码 | 唯一适用场景 | 响应体与必备响应头 |
|---|---|---|
| `200 OK` | 查询成功、同步更新/动作成功且返回资源体 | `Envelope[T]` + `Content-Language`（若含本地化字段） |
| `201 Created` | 资源创建成功、上传会话签发成功 | `Envelope[T]` + 适用时带 `Location` 头；敏感/签发带 `Cache-Control: no-store` |
| `204 No Content` | 删除成功、幂等取消关系成功、登出成功（**严禁用于报错**） | 空 Body |
| `400 Bad Request` | 非法 JSON 语法、未知字段、畸形路径/查询参数、非法 `Content-Type` | `ErrorEnvelope`（`http.bad_request`） |
| `401 Unauthorized` | 缺少凭据、会话过期/失效/已撤销 | `ErrorEnvelope`（`auth.unauthenticated`） |
| `403 Forbidden` | 已认证但无权限、非资源所有者、被对方屏蔽、跨站 CSRF/Origin 拒绝 | `ErrorEnvelope`（`auth.forbidden` / `auth.csrf_denied` / `<leaf>.*`），**保留 CORS 头** |
| `404 Not Found` | 路由不存在或逻辑资源不存在 | `ErrorEnvelope`（`http.not_found` / `<leaf>.not_found`） |
| `405 Method Not Allowed` | 路径存在但方法不支持 | `ErrorEnvelope`（`http.method_not_allowed`）+ `Allow` 头 |
| `409 Conflict` | 唯一约束冲突、状态机冲突（邮箱/用户名/标签已存在、RBAC 权限仍被角色引用） | `ErrorEnvelope`（`<leaf>.*`） |
| `413 Payload Too Large` | 请求体超出上限（默认 1 MiB） | `ErrorEnvelope`（`http.payload_too_large`） |
| `422 Unprocessable Entity` | JSON 合法但业务 DTO 字段校验不通过 | `ErrorEnvelope`（`validation.failed` + `details[]` 逐字段错误） |
| `429 Too Many Requests` | 限流、发码冷却、发邀请码冷却、日配额耗尽 | `ErrorEnvelope` + `Retry-After` 头（秒） |
| `500 Internal Server Error` | 未预期内部错误或 Panic 恢复 | `ErrorEnvelope`（`http.internal_error`），**零技术堆栈或 `err.Error()`** |
| `503 Service Unavailable` | 下游依赖不可用、熔断器打开、并发列表队列满载、服务正在排空 | `ErrorEnvelope`（`http.service_unavailable` / `<leaf>.unavailable`） |
| `504 Gateway Timeout` | 请求或依赖超时 | `ErrorEnvelope`（`http.timeout`） |

### 3.2 成功响应信封（决策点 D5）

```json
{
  "data": {
    "videoId": 1024,
    "title": "DokiDoki Architecture Tour",
    "publishedAt": "2026-12-04T16:30:00Z"
  },
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

- 分页列表的 `data` **永远是非空 JSON 数组**（无数据时为 `[]`，绝不为 `null`），分页元数据放入 `meta.pagination`：

```json
{
  "data": [],
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03",
    "pagination": {
      "mode": "offset",
      "page": 1,
      "pageSize": 20,
      "total": 0,
      "hasMore": false
    }
  }
}
```

- 默认不在成功响应中塞入无意义的 `"获取列表成功"` 废话；仅当某业务动作确实需要服务端向用户提示动态文案（如“已轮换 3 条会话”）时，允许通过可选字段 `meta.notice: { "code": "...", "params": {...}, "message": "..." }` 提供双轨表达。

### 3.3 统一错误双轨信封（`code` + `params` + `message`）

```json
{
  "error": {
    "code": "blocking.quota_exceeded",
    "message": "Your block list has reached its limit of 500 users.",
    "params": {
      "kind": "user",
      "limit": 500
    },
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

校验失败（`422`）时附带结构化 `details[]`：

```json
{
  "error": {
    "code": "validation.failed",
    "message": "One or more request fields are invalid.",
    "details": [
      {
        "field": "locale",
        "code": "profiles.invalid_locale",
        "message": "Locale must be a valid BCP-47 language tag."
      },
      {
        "field": "signature",
        "code": "profiles.signature_too_long",
        "params": { "maxRunes": 200 },
        "message": "Signature must not exceed 200 characters."
      }
    ],
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

- **双轨价值**：
  - `code` + `params` 面向程序与富交互前端（如根据 `retryAfterSeconds` 渲染倒计时按钮、根据 `code` 跳转 2FA 验证弹窗、做精准埋点）；
  - `message` 面向控制台、薄客户端、CLI 与快速提示 Toast，**永远由服务端按请求语言实时渲染**，同时响应头强制附带 `Content-Language` 与 `Vary: Accept-Language`。
- **强安全约束**：`params` 仅允许写入业务用例显式白名单化的安全标量（整数、安全枚举、合法业务码），`tests/arch` 静态封杀任何 `err.Error()`、堆栈、SQL/BSON 片段或原始凭据流入 `Message`/`Params`/`Details`。

---

## 四、命名空间防撞车约定（零全局错误码表）

1. **格式语法**：`<namespace>.<snake_case_reason>`，仅允许小写字母、数字、点号与下划线（正则 `^[a-z][a-z0-9_]*\.[a-z][a-z0-9_.]*$`）。
2. **所有权绑定（天然无碰撞）**：
   - 业务域叶 `domains/<group>/<leaf>`（其 `extension.json` ID 为 `domains.<leaf>`）的唯一合法前缀为 `<leaf>.`（例如 `accounts.email_taken`、`videos.not_found`、`feedgroups.member_limit_exceeded`）。
   - 平台横切叶保留 4 个独立前缀：`http.*`（`webpolicy` 协议层）、`admission.*`（`webpolicy` 限流/准入）、`auth.*`（`sessionguard` 认证/权限/CSRF）、`validation.*`（`validation` 通用字段校验）。
   - 因为 `tools/extcatalog` 已在静态装配阶段强制保证所有 `extension.json` 的 `id` 全局唯一，**各叶命名空间前缀在数学上绝无撞车可能，彻底不需要全局错误码注册表文件**。
3. **自动守卫**：`tests/arch` 静态扫描每个叶内 `internal/locales/*.json` 与 Go 代码中传给 `Responder.Error` 的错误码常量，发现越权使用他叶前缀立即失败。

---

## 五、统一分页、排序、过滤、空值与时间规范

1. **双模式分页（严禁无界全表查询）**：
   - **页码分页**（管理台表格、有界列表）：`?page=1&pageSize=20`（`page >= 1`，默认 `1`；`pageSize` 闭区间 `[1, 100]`，默认 `20`；非法值、负数或 `0` 直接返回 `422`，彻底消灭旧版 `page<=0` 返全量与 `pageSize=""` 变 `1` 的怪癖）。
   - **游标分页**（高吞吐时间线、评论、弹幕分段、运维账本）：`?cursor=<opaque-base64url>&limit=20`（`limit` 闭区间 `[1, 100]`），`meta.pagination` 返回 `{ "mode": "cursor", "limit": 20, "nextCursor": "...", "hasMore": true }`。
   - **数据库执行硬规**：所有分页查询必须先执行 `$match` → 确定性 `$sort`（强制带唯一字段决胜键，如 `{createdAt: -1, id: -1}`）→ `$skip/$limit`，**绝不允许先 `$lookup` 后分页，或先 `$limit` 后 `$sort`**。
2. **排序与过滤**：统一 `?sortBy=<field>&sortOrder=asc|desc`（白名单校验，非法字段返 `422`）；搜索词统一按纯文本安全匹配或经 `regexp.QuoteMeta` 转义（禁止直接把用户输入注入 Mongo `$regex` 制造 ReDoS，彻底修复 `rbac`、`history`、`tags` 漏洞）。
3. **字符长度与空值语义**：
   - 字符串长度校验统一按 **Unicode 码点（`utf8.RuneCountInString`）** 计数，清退旧 JS `utf16.Encode` 长度模拟；
   - JSON 解码默认开启 `DisallowUnknownFields()`（拒绝前端拼错字段名静默丢失，彻底终结 `privary` 类隐藏拼写事故）；
   - `PATCH` 请求使用显式 `Optional[T]` 三态包装（`Absent` / `Null` / `Value`），确保未传字段**永不**误抹除已有数据（修复 `history.anchor` 与 `feedgroups` 覆盖 bug）。
4. **时间戳规范**：全站 JSON 时间戳统一为 **RFC 3339 UTC 字符串**（如 `"2026-12-04T16:30:00Z"`），不再混用毫秒整型与浮点数；持续时间统一用明确单位字段名（如 `durationSeconds`、`retryAfterSeconds`）。

---

## 六、统一逻辑业务 ID 与强类型 DTO 规范

- **绝对禁令**：所有 HTTP 请求/响应 DTO 与外部检索索引文档中，**严禁出现** MongoDB `_id`、24 位 `ObjectID` 十六进制串、Mongoose `__v`、`json.RawMessage` 混合 BSON 兼容壳、`0xff` 编码崩溃哨兵、`float64` ID、JS `DecimalPrefix`（`"12abc"`→`12`）及 KIRAKIRA 缩写 `kvid`。
- **双类逻辑业务 ID 与内外主键解耦（决策点 D4，完整玩法设计见[07 高可玩性编号体系与社区玩法蓝图](07-playful-ids-and-community-mechanics.md)）**：
  1. **公开短号实体**（面向用户分享 URL 与社区文化）：正整数 `int64` 逻辑编号——`uid`（用户号）、`videoId`（视频号）、`tagId`（标签号）、`favoriteId`（收藏夹号）；严格整数解析（`> 0`），拒绝小数与尾随字符。清退硬编码的老站梗跳号表，`uid`/`videoId` 发号器抽象可选保留策略接口（支持号段/指定号/规律靓号跳过与定向颁号，默认连续发号），外层支持未来无损叠加双轨可逆短码（如 `DK` 码）与虚荣短链（`/@handle`、`/v/<slug>`）。
  2. **其余全部实体（含稳定内部主键）**：统一使用标准小写 **UUIDv7（RFC 9562）** 字符串——`accountId`、`videoUuid`、`sessionId`、`commentId`、`danmakuId`、`feedGroupId`、`blockRuleId`、`roleId`、`permissionId`、`assetId`、`invitationId`。UUIDv7 按时间单调递增，兼具良好 B-Tree 索引局部性与完全存储引擎中立性；**全站内部关系外键绑定 `accountId`/`videoUuid`，与对外 `uid`/`videoId` 彻底解耦**（视频草稿仅绑 `videoUuid`，过审/正式发布再落 `videoId` 以防垃圾稿抢号，且未来可安全支持靓号更换与官方号重发）。
  3. **混合语义顺位编号（预留给成就、门票与口令）**：未来社区玩法叶中的成就证书、活动门票、限量口令采用“语义前缀 + 全球纯数字顺位/短码”（如 `S1-EGG-#0019`），详见[07 编号与玩法蓝图](07-playful-ids-and-community-mechanics.md#一编号形态全景矩阵纯数字双轨叠加混合编码与-uuidv7-的黄金搭配)。
- **内部存储与外部 DTO 物理隔离**：每个叶的 `internal/store/` 私有模型可持有 Mongo `_id`（甚至可将逻辑 UUIDv7 直接作为物理 `_id` 节省一条二级索引），但跨出 `store/` 到 `usecase/` 与 `transport/` 时只存在纯强类型 Go 结构体。

---

## 七、现代会话认证与权限守卫顺序

### 7.1 单 Cookie 会话模型（决策点 D3）

彻底清退原 5 枚 Cookie（`token`、`email`、`uid`、`uuid`、`user-data-bootstrap-hint`），建立清爽的现代会话协议：
- **浏览器端**：仅下发 **1 枚不透明随机令牌 Cookie** `dokidoki_session`（`HttpOnly; Secure; SameSite=Lax; Path=/`，由服务端配置合理滑动/绝对有效期，如 30 天）；`GET /api/v1/me` 返回当前用户信息与 UI 偏好，不再需要明文 `uid`/`email`/`uuid`/`bootstrap-hint` Cookie。
- **服务端会话存储**：`accounts` 维护独立 `user_sessions` 集合（每设备一条会话记录，存令牌 SHA-256 哈希、创建时间、过期时间、最后活跃时间），支持登录轮换、单设备登出、改密/找回密码吊销全部历史会话，**永不在 JSON Body 中泄露会话 Cookie 令牌**。
- **多端与非 Cookie 敏感边界（决策 D1 & D3）**：`platform/sessionguard` 认证抽取层同时支持 `Authorization: Bearer <token>`（无 Cookie 时自动生效且豁免浏览器 Cookie CSRF 检查），并提供显式的 **`RequireBearerOnly()`** 守卫模式——用于高敏运维接口（如 `GET /api/v1/admin/secrets/{resource}`），主动拒收任何浏览器 Cookie 请求（返回 `401 auth.bearer_required`），彻底切断浏览器 Cookie 跨站或 XSS 泄密面。
- **密码安全升级（已拍板 D3）**：HTTPS 传输原始密码，后端在 `accounts.passwords` 中统一使用 `golang.org/x/crypto/argon2`（**Argon2id**，显式校验合理字节上限如 1024 字节），彻底清退客户端 SHA-256 预哈希、72 字节静默截断与 `passwordHashHash`。

### 7.2 固定五段请求鉴权与执行管线（修复原安全倒序）

```mermaid
flowchart LR
    R["HTTP Request"] --> L["1. Locale 协商<br/>(webpolicy)"]
    L --> A["2. 会话认证<br/>(sessionguard -> 401 JSON)"]
    A --> C["3. Cookie 写操作 CSRF/Origin<br/>(admission -> 403 JSON)"]
    C --> P["4. 逻辑权限码 RBAC<br/>(rbac -> 403 JSON, 保留 CORS)"]
    P --> V["5. 严格解码与校验<br/>(400/413/422 JSON)"]
    V --> U["6. 纯语义业务用例<br/>(100% 语言无关)"]
    U --> W["7. 本叶 Locale 投影写出<br/>(Envelope + Content-Language + Vary)"]
```

- **逻辑权限码替代原始 URL 匹配**：路由注册时可声明静态 `Permission` 码（例如 `"admin.rbac.roles.write"`、`"admin.videos.review"`、`""` 表示仅需登录不需额外管理角色），RBAC 按 `Permission` 码授权。如此一来，带路径参数的 RESTful 路由（如 `DELETE /api/v1/admin/feed-groups/{groupId}`）天然可被 RBAC 精确管控，且改 URL 版本号无需同步改数据库 RBAC 表！

---

## 八、统一媒体直传、TUS 1.0.0 与播放契约

彻底结束当前 4 套上传接口各自为政（`200` 顶层字段 / `204` 静默吞错 / `500` 明文 / `"true"` / `"NaN"`）的混乱局面：

1. **统一图片直传会话契约**（头像、视频封面、动态分组封面三处出口共用同一 `UploadGrant` 结构）：
   - 路由：`POST /api/v1/avatars/upload-sessions`、`POST /api/v1/videos/cover-upload-sessions`、`POST /api/v1/feed-groups/cover-upload-sessions`（均需登录 + CSRF + `admission.Signing` 限流）。
   - 请求体：`{ "contentType": "image/webp", "fileSizeBytes": 245760 }`（可选元信息供配额与类型白名单预检）。
   - 成功响应：`201 Created` + `Cache-Control: no-store`：
     ```json
     {
       "data": {
         "assetId": "0194a1b2-...",
         "objectKey": "avatar-0194a1b2-...",
         "uploadUrl": "https://upload.example.invalid/...",
         "method": "POST",
         "expiresAt": "2026-12-04T16:41:00Z"
       }
     }
     ```
   - 失败响应：统一 `401`/`403`/`422`/`429`/`503` JSON 错误信封（彻底禁止 `204` 与 `200` 吞错）。
2. **统一视频可续传会话契约（标准 TUS 1.0.0）**：
   - 路由：`POST /api/v1/videos/upload-sessions`（认证 + CSRF + `admission.Signing`）。
   - 请求体：`{ "fileSizeBytes": 104857600, "fileName": "ep01.mp4", "contentType": "video/mp4" }`（`fileSizeBytes > 0` 强校验，彻底消灭 `"Upload-Length": "NaN"`！）。
   - 成功响应：`201 Created` + `Cache-Control: no-store` + `Location: <tusUploadUrl>`，Body 返回：
     ```json
     {
       "data": {
         "uploadId": "0194a1b3-...",
         "protocol": "tus-1.0.0",
         "uploadUrl": "https://stream.example.invalid/tus/...",
         "expiresAt": "2026-12-04T18:30:00Z"
       }
     }
     ```
   - 前端拿到 `uploadUrl` 后直接使用标准 `tus-js-client` 直传媒体数据面（继续保持后端控制面零大文件流量负载优势）。
3. **资产引用强所有权闭环与清晰播放模型**：
   - 用户在更新头像、封面或投稿视频时引用 `assetId` / `objectKey`，`library/assets` 严格校验该预留记录归属当前 `accountId` 且 `purpose` 匹配，跨用户冒用直接返回 `403 Forbidden`（`assets.ownership_mismatch`），彻底告别历史宽松放行；
   - 视频详情响应返回强类型 `cover`、`parts[]`（含 `partIndex`、`title`、`streamId`、`durationSeconds`）、`originalAuthor`/`originalLink`（修复只写不读）、以及无论匿名或登录均可见的 `stats: { viewCount, upvoteCount, downvoteCount }`（登录时附加 `viewerState: { vote, isFollowingUploader }`）。

---

## 九、全仓业务接口现代资源化重塑总览（111 旧路由 → 干净资源模型）

> 下表为新 `web`/`console` 的资源设计基线；完整字段级定义由各叶自持 `openapi.yaml` 片段沉淀。

| 业务域叶 | 旧路由代表（清退） | 现代 `/api/v1` 资源族（精简一致） |
|---|---|---|
| `identity/accounts` | `POST /user/registering`、`GET /user/logout`、`GET /user/existsCheck`、`GET /user/check` | `POST /api/v1/auth/register`、`POST /api/v1/auth/login`、`POST /api/v1/auth/logout`、`GET /api/v1/auth/session`、`GET /api/v1/accounts/availability`、`PATCH /api/v1/me/email`、`PATCH /api/v1/me/password`、`POST /api/v1/auth/password-reset` |
| `identity/verification` | `GET /user/checkUserHave2FABy*`、`DELETE /user/deleteTotpAuthenticatorByTotpVerificationCodeController`、`POST /user/sendGeneral*` | `GET /api/v1/auth/2fa/status`、`GET /api/v1/me/2fa`、`POST /api/v1/me/2fa/totp`、`POST /api/v1/me/2fa/totp/confirm`、`DELETE /api/v1/me/2fa/totp`、`POST /api/v1/me/2fa/email`、`DELETE /api/v1/me/2fa/email`、`POST /api/v1/verification/email-codes`、`POST /api/v1/me/2fa/email-codes` |
| `identity/profiles` | `POST /user/self`、`POST /user/settings`、`POST /user/getUserBootstrapDataByHintController`、`POST /user/adminRotationAllUserDataBootstrapHintController` | `GET /api/v1/me`、`PATCH /api/v1/me/profile`、`GET /api/v1/me/settings`、`PATCH /api/v1/me/settings`、`GET /api/v1/users/{uid}`、`GET /api/v1/users/availability`、`GET /api/v1/admin/users`、`PATCH /api/v1/admin/users/{uid}/profile`、`POST /api/v1/admin/users/{uid}/profile/approve`、`POST /api/v1/admin/users/{uid}/profile/clear`、`GET /api/v1/admin/users/blocked` |
| `identity/avatars` | `GET /user/avatar/preUpload` | `POST /api/v1/avatars/upload-sessions` |
| `identity/invitations` | `POST /user/createInvitationCode`、`POST /user/checkInvitationCode`、`GET /user/getUserByInvitationCode` | `POST /api/v1/me/invitations`、`GET /api/v1/me/invitations`、`GET /api/v1/invitations/{code}/availability`、`GET /api/v1/admin/invitations/{code}` |
| `identity/rbac` | `POST/DELETE/GET /rbac/*Rbac*` | `GET/POST /api/v1/admin/rbac/permissions`、`DELETE /api/v1/admin/rbac/permissions/{permissionId}`、`GET/POST /api/v1/admin/rbac/roles`、`DELETE /api/v1/admin/rbac/roles/{roleId}`、`PUT /api/v1/admin/rbac/roles/{roleId}/permissions`、`GET/PUT /api/v1/admin/users/{uid}/roles` |
| `community/blocking` | 10 条 `POST/DELETE /block/*` + `GET /block/list` | `GET /api/v1/me/blocks`（`?kind=&page=&pageSize=`）、`POST /api/v1/me/blocks`、`DELETE /api/v1/me/blocks/{ruleId}`（11 条碎片路由收敛为 3 条高内聚 REST 路由！） |
| `community/relationships` | `POST /feed/following`、`POST /feed/unfollowing`、`GET /feed/stats` | `PUT /api/v1/me/following/{uid}`、`DELETE /api/v1/me/following/{uid}`、`GET /api/v1/users/{uid}/relationship-stats`、`GET /api/v1/users/{uid}/following`、`GET /api/v1/users/{uid}/followers` |
| `community/feedgroups` | `POST /feed/addNewUid2FeedGroup`、`DELETE /feed/administratorDeleteFeedGroup` 等 9 条 | `GET/POST /api/v1/me/feed-groups`、`PATCH/DELETE /api/v1/me/feed-groups/{groupId}`、`POST /api/v1/me/feed-groups/{groupId}/members`、`DELETE /api/v1/me/feed-groups/{groupId}/members/{uid}`、`POST /api/v1/feed-groups/cover-upload-sessions`、`POST /api/v1/admin/feed-groups/{groupId}/approve`、`DELETE /api/v1/admin/feed-groups/{groupId}` |
| `community/feed` | `GET /feed/getFeedContent` | `GET /api/v1/feed`（支持 `?groupId=&cursor=&limit=` 或 `?page=&pageSize=`） |
| `library/favorites` | `POST /favorites/create`、`GET /favorites` | `GET/POST /api/v1/me/favorites`（预留 `PATCH/DELETE /api/v1/me/favorites/{favoriteId}`） |
| `library/history` | `POST /history/merge`、`GET /history/filter` | `PUT /api/v1/me/history/{targetType}/{targetId}`、`GET /api/v1/me/history`（支持 `?targetType=&query=&page=&pageSize=`） |
| `video/videos` | `GET /video/home`、`GET /video`、`POST /video/tus`、`POST /video/search/tag` 等 12 条 | `GET /api/v1/videos`（首页/筛选/搜索/按作者/按标签统一只读列表）、`GET /api/v1/videos/{videoRef}`（支持已发布 `videoId` 与未来 `DK` 短码）、`HEAD/GET /api/v1/videos/{videoRef}/exists`、`POST /api/v1/videos/{videoRef}/views`（分离观看写副作用）、`POST /api/v1/videos`（投稿草稿/待审返回 `videoUuid`，暂不落 `videoId`）、`POST /api/v1/videos/upload-sessions`、`POST /api/v1/videos/cover-upload-sessions`、`GET /api/v1/admin/videos/pending`、`POST /api/v1/admin/videos/{videoUuid}/approve`（过审正式落 `videoId`）、`DELETE /api/v1/admin/videos/{videoUuid}` |
| `video/tags` | `POST /video/tag/create`、`GET /video/tag/search`、`POST /video/tag/get` | `POST /api/v1/tags`、`GET /api/v1/tags`（`?query=&ids=&locale=&page=&pageSize=`） |
| `video/votes` | 4 条 `POST/DELETE /video/{up,down}vote*` | `PUT /api/v1/videos/{videoRef}/vote`（`{ "direction": "up" \| "down" }`）、`DELETE /api/v1/videos/{videoRef}/vote`（4 条收敛为 2 条幂等路由，内部外键绑定 `videoUuid`！） |
| `video/comments` | 8 条 `POST/DELETE /video/comment/*` | `GET/POST /api/v1/videos/{videoRef}/comments`（内部外键绑定 `videoUuid`，每评论携带不可篡改单调 `floor`）、`DELETE /api/v1/comments/{commentId}`、`DELETE /api/v1/admin/comments/{commentId}`、`PUT /api/v1/comments/{commentId}/vote`、`DELETE /api/v1/comments/{commentId}/vote`（8 条收敛为 6 条！） |
| `video/danmaku` | `POST /video/danmaku/emit`、`GET /video/danmaku` | `GET/POST /api/v1/videos/{videoRef}/danmaku`（支持 `?fromSeconds=&toSeconds=&limit=` 分段有序加载，内部外键绑定 `videoUuid`） |
| `site/probes` | `GET /healthz`、`GET /readyz` | **保持现状** `GET /healthz`、`GET /readyz` |
| `site/secrets`（原 `stagingsecrets`） | `GET /secret/getStgEnvBackEndSecret`（Cookie） | **重塑（决策 D1）** `GET /api/v1/admin/secrets/{resource}`（严格 **Bearer-Only 非 Cookie** + RBAC `admin.secrets.read` + 强制审计 + 显式 `SECRET_RESOURCE_BINDINGS` 白名单） |
| `site/greeting` | `/02/koa/hello`、`GET/HEAD /` | **彻底清退** |

---

## 十、面向新 `web` / `console` 的去中心化权威契约交付路径

为避免维护一份所有人天天合并冲突的全局 `openapi.yaml`，采取 **“叶内片段 + 构建期拼装 + 路由一致性守卫”** 的轻量路径：

1. **单叶自治维护**：每个暴露 HTTP 路由的叶在自身目录内持有 `openapi.yaml` 片段（仅含本叶的 `paths`、`components.schemas`（以 `<Leaf>` 前缀命名）及本叶错误码说明）；通用信封与通用分页 Schema 位于 `backend/contracts/transport/openapi-base.yaml`（极窄且长期稳定）。
2. **离线按选集拼装**：为 `backend/tools/extcatalog` 增量补齐 `openapi -profile serverfull -out dist/openapi-serverfull.json` 子命令：
   - 只扫描 `profile.json` 实际选中的 HTTP 叶的 `openapi.yaml`；
   - 确定性合并并产出标准 **OpenAPI 3.1** JSON 文件，直接供新 `web` 与新 `console` 通过 `openapi-typescript` 生成零手写漂移的 TypeScript 客户端类型与校验 schema。
3. **1:1 自动化一致性校验**：在 `tests/arch` 中核对拼装结果与 `serverfull` 实际注册的 `transport.http.routes` 集合完全相等（路径模板 + HTTP 方法双向 1:1 匹配），确保文档永不滞后于源码，且物理删叶后生成的 OpenAPI 自动剔除被删叶的全部接口。

---

[← 返回总览索引](README.md) · [← 上一篇：01 历史包袱底账](01-legacy-debt-ledger.md) · [下一篇：03 全量 i18n 与表达架构 →](03-decentralized-i18n-expression.md)
