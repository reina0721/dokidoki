# 现代 HTTP 协议与认证权限规范

[← 文档首页](../README.md) · [下一篇：多语言与表达 →](i18n-and-expression.md)

所有客户端共享统一的 `/api/v1` JSON 响应信封与状态码，各业务扩展叶在自身目录内独立维护路由、DTO、错误码与 `openapi.yaml` 片段。

---

## 一、公共协议层与单叶自治职责切分

| 协议维度 | 公共层基础设施（[`contracts/transport`](../../contracts/transport/envelope.go) + [`platform/webpolicy`](../../extensions/platform/webpolicy/extension.go)） | 各业务扩展叶自持资产（`domains/<group>/<leaf>/`） |
|---|---|---|
| **信封模型** | 泛型成功信封 `Envelope[T]`、错误信封 `ErrorEnvelope`、分页元数据 `PageMeta` | 具体业务请求与响应 DTO 结构体、字段校验约束 |
| **语义错误码** | `<namespace>.<reason>` 语法及 4 个平台保留前缀（`http.*`、`admission.*`、`auth.*`、`validation.*`） | **全部业务错误码常量**（限定本叶唯一前缀 `<leaf>.*`，无全局错误码表） |
| **编解码与写出** | `Responder` 统一写出器（严格反序列化、状态码注入、`Content-Language`、`Vary`、`requestId`） | 领域结果枚举到 `(HTTP Status, Code, Params)` 的无状态投影 |
| **机器契约** | [`openapi-base.yaml`](../../contracts/transport/openapi-base.yaml) 基座 Schema 与 `extcatalog` 按选集拼装校验 | 每个 HTTP 业务叶自持 `openapi.yaml` 片段 |

---

## 二、路由命名、版本化与 HTTP 方法

1. **统一版本与控制台分区**：
   - 所有业务 API 挂载于 `/api/v1/...`；管理端接口收口于 `/api/v1/admin/...`（便于边缘网关独立施加网络访问策略与高敏审计）。
   - 基础设施健康与就绪探针使用标准路径 `GET /healthz` 与 `GET /readyz`。
2. **HTTP 方法幂等与副作用约定**：
   - `GET` / `HEAD`：纯只读，无写副作用（不在 `GET` 中登出、签发直传会话或修改观看历史）。
   - `POST`：创建非幂等资源或触发具名状态转移（如 `POST /api/v1/auth/logout`、`POST /api/v1/videos/{videoRef}/views`、`POST /api/v1/avatars/upload-sessions`）。
   - `PUT`：幂等全量替换或幂等状态设定（如 `PUT /api/v1/me/following/{uid}`、`PUT /api/v1/videos/{videoRef}/vote`）。
   - `PATCH`：局部补丁更新（使用三态可选包装区分“未传保持原值”与“显式置空”，未传字段不覆盖旧值）。
   - `DELETE`：删除资源或解除关系；不读取请求消息体，目标标识通过路径参数传递。
3. **命名与跨域约定**：
   - 路径使用小写连字符复数名词（`kebab-case`，如 `/api/v1/me/feed-groups`），JSON 属性统一使用 `camelCase`，开启 `DisallowUnknownFields()` 拒绝未知拼写错误字段。
   - CORS 预检完整支持 `GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS`；**任何 401/403/500 错误分支均完整保留已注入的 CORS 响应头**，确保前端能正常解析结构化错误体。

---

## 三、HTTP 状态码与统一信封规范

### 1. 标准状态码矩阵（严禁 HTTP 200 吞错误或 HTTP 204 报错）

| 状态码 | 适用场景 | 响应载荷与必备头 |
|---|---|---|
| `200 OK` | 查询成功、同步更新或动作完成并返回资源体 | `Envelope[T]` |
| `201 Created` | 创建资源成功、直传/TUS 上传会话签发成功 | `Envelope[T]`（签发类附 `Cache-Control: no-store`，TUS 附 `Location`） |
| `204 No Content` | 删除成功、幂等取消关系成功、登出成功 | 空响应体 |
| `400 Bad Request` | JSON 语法损坏、未知字段、畸形路径/查询参数、非法 `Content-Type` | `ErrorEnvelope`（`http.bad_request`） |
| `401 Unauthorized` | 未携带凭据、会话失效/过期/已吊销、高敏接口误传 Cookie | `ErrorEnvelope`（`auth.unauthenticated` / `auth.bearer_required`） |
| `403 Forbidden` | 权限不足、非资源所有者、被目标用户屏蔽、CSRF/Origin 拒绝 | `ErrorEnvelope`（`auth.forbidden` / `auth.csrf_denied` / `<leaf>.*`） |
| `404 Not Found` | 路由不存在或目标业务资源不存在 | `ErrorEnvelope`（`http.not_found` / `<leaf>.not_found`） |
| `405 Method Not Allowed` | 路径存在但 HTTP 方法不支持 | `ErrorEnvelope`（`http.method_not_allowed`）+ `Allow` 头 |
| `409 Conflict` | 唯一键冲突或业务状态机冲突（如邮箱已被占用、角色仍有关联） | `ErrorEnvelope`（`<leaf>.*`） |
| `413 Payload Too Large` | 请求体超出字节上限（默认 1 MiB） | `ErrorEnvelope`（`http.payload_too_large`） |
| `422 Unprocessable Entity` | JSON 语法合法但业务字段校验不通过 | `ErrorEnvelope`（`validation.failed` + `details[]` 逐字段明细） |
| `429 Too Many Requests` | 频控触发（IP 或账号维度配额耗尽）、验证码冷却、邀请码冷却或日配额耗尽 | `ErrorEnvelope` + 真实计算值 `Retry-After`（秒） |
| `500 Internal Server Error` | 未预期内部异常或 Panic 恢复 | `ErrorEnvelope`（`http.internal_error`，**零内部堆栈或 `err.Error()`**） |
| `503 Service Unavailable` | 下游依赖不可用/熔断打开、有界列表队列满载、宿主正在排空 | `ErrorEnvelope`（`http.service_unavailable` / `<leaf>.unavailable`） |
| `504 Gateway Timeout` | 请求处理或上游调用超时 | `ErrorEnvelope`（`http.timeout`） |

### 2. 成功信封（`Envelope[T]`）

成功响应默认省略无意义的静态成功提示文案；分页列表 `data` **永远是非 `null` 的 JSON 数组**（空结果为 `[]`）：

```json
{
  "data": [
    {
      "groupId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
      "name": "Animation Creators",
      "createdAt": "2026-12-04T16:30:00Z"
    }
  ],
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03",
    "pagination": {
      "mode": "offset",
      "page": 1,
      "pageSize": 20,
      "total": 1,
      "hasMore": false
    }
  }
}
```

仅当某动作确需向用户传达动态操作提示时，通过可选 `meta.notice: { "code", "params", "message" }` 返回本地化提示。

### 3. 双轨错误信封（`ErrorEnvelope`）

所有错误响应强制同时提供面向程序分支处理的 `code` + `params` 与面向界面直接展示的本地化 `message`：

```json
{
  "error": {
    "code": "blocking.quota_exceeded",
    "message": "Your block list has reached its limit of 500 entries.",
    "params": {
      "kind": "user",
      "limit": 500
    },
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

`422` 字段级校验失败附带 `details: [{ "field", "code", "params"?, "message" }]`。所有错误响应均自动携带 `Content-Language` 与 `Vary: Accept-Language`。

---

## 四、分页、时间与数据格式规范

1. **有界分页铁律（禁止无上限全表返回与深翻页拖垮主库）**：
   - **页码模式**：`?page=1&pageSize=20`（`page >= 1` 默认 `1`，`pageSize` 闭区间 `[1, 100]` 默认 `20`，偏移窗口 `page * pageSize` 受全局上限 `DefaultMaxOffsetWindow = 10000` 约束，越界或非正整数直接返回 `422`）。
   - **游标模式**：`?cursor=<opaque-base64url>&limit=20`（`limit` 闭区间 `[1, 100]`），响应 `meta.pagination` 返回 `nextCursor` 与 `hasMore`（适用于动态流等时间线列表，免除深翻页 `skip` 扫描）。
   - **查询执行顺序**：数据库层强制遵循 `过滤 -> 带唯一决胜键的确定性排序（如 createdAt DESC, id DESC） -> 分页裁剪`，严禁先跨表联查再分页或先截断再排序。
2. **字符计数与安全检索**：字符串长度统一按 UTF-8 Unicode 码点（`utf8.RuneCountInString`）计量；用户输入关键词一律经转义或受控安全分类器（`platform/patterncheck`）校验，严禁将未转义输入直接注入数据库正则引发 ReDoS。
3. **时间戳与物理字段隔离**：JSON 时间统一采用 **RFC 3339 UTC**（`"2026-12-04T16:30:00Z"`），时长字段显式标注单位后缀（如 `durationSeconds`、`retryAfterSeconds`）；任何响应严禁出现数据库物理 `_id`、`__v` 或浮点型业务 ID。

---

## 五、现代会话认证、密码安全与五段鉴权管线

### 1. 单 Cookie 会话、Bearer 双通道与阶梯账号状态拦截
- **浏览器单 Cookie（`dokidoki_session`）**：登录或注册成功后仅下发 **1 枚不透明高熵令牌 Cookie**（`HttpOnly; Secure; SameSite=Lax; Path=/`），服务端在 `accounts` 的 `user_sessions` 集合中仅持久化令牌 SHA-256 摘要，支持多设备并存、设备列表查询与单设备吊销、登录轮换、单设备登出及改密/找回密码吊销全设备会话，**绝不在响应 JSON Body 中回传会话令牌**。
- **会话 Bearer 与个人访问令牌**。[`platform/sessionguard`](../../extensions/platform/sessionguard/extension.go) 通过 `Authorization: Bearer <token>` 识别 `dk_pat_` 令牌。未声明 `Route.PATScope` 的路由及管理权限端点在访问令牌数据库前直接拒绝 PAT（返回 `403 auth.scope_forbidden`），RBAC 权限判定对 PAT 始终默认拒绝。合法路由入口先过 `admission.OpenAPI` 限流（超限返回 `429 auth.openapi_rate_limited`），再核验令牌摘要、作用域精确匹配、账号限制与生命周期，且仅在授权放行后异步节流记录 `lastUsedAt`。执行全设备登出、改密、重置密码或永久封禁时永久吊销全部 PAT；限时封禁策略由热配置 `pats.tempBanPolicy` 控制（默认 `suspend`，可选 `revoke`）。
- **操作范围**。`Route.PATScope` 与 OpenAPI 的 `x-pat-scope` 声明同一范围，按签发列表逐项精确匹配，不支持通配符。携带有效 PAT 访问未声明的会话操作、范围不匹配的操作或 `RequirePermission` 管理操作均返回 `403 auth.scope_forbidden`，包括可选会话操作，不回退到 Cookie 或游客身份。令牌管理需要交互式会话。
- **主库核验**。`RequireBearerOnly` 仅接受会话 Bearer，管理密钥与审计导出等操作拒绝 Cookie 和 PAT 并直查会话与权限。
- **可选扩展守卫与全站安全响应头**：`sessionguard` 另提供 `sessionguard.capability-guard@1`（单项能力限制）、`sessionguard.captcha-guard@1`（自适应人机验证 `X-Captcha-Token`）与 `sessionguard.level-guard@1`（社区等级门槛）三个 `0..1` 可选槽；`platform/webpolicy` 全局注入安全响应头层（`Strict-Transport-Security`、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`）并支持经 `site/runtimeconfig` 控制台热覆盖。
- **阶梯禁言与封禁策略（`RequireActiveSession`）**：
  - **禁言（`muted`）**：允许正常登录、浏览、登出、查看会话与修改密码；全部 UGC 与互动写边界通过 `RequireActiveSession()` 统一拦截并返回 `403`。
  - **封禁（`banned`）**：管理端执行封禁时立即吊销该账号全部设备会话并清理缓存，拒绝新登录；可选会话接口携带已失效或封禁的普通会话凭据时安全降级为游客只读浏览。
  - **角色变更失效（`SetRoles`）**：修改角色必定清理对应账号权限缓存，仅在降权或撤销管理角色时强踢全端会话。
- **密码哈希标准**：HTTPS 传输原始密码（校验字节上限），服务端统一采用 **Argon2id**（参数由 `ACCOUNTS_PASSWORD_*` 配置并受并发槽位保护）。

### 2. 固定五段请求守卫执行顺序

```mermaid
flowchart LR
    Req["HTTP 请求进入"] --> S1["1. Locale 协商 (webpolicy)"]
    S1 --> S2["2. 会话认证 (失败 -> 401 JSON)"]
    S2 --> S3["3. Cookie 写操作 CSRF/Origin (失败 -> 403 JSON)"]
    S3 --> S4["4. 逻辑权限码 RBAC (失败 -> 403 JSON)"]
    S4 --> S5["5. 严格解码与校验 (失败 -> 400/413/422 JSON)"]
    S5 --> Usecase["6. 纯语义用例与本地化写出"]
```

每条受管理角色保护的 [`transport.Route`](../../contracts/transport/route.go) 在注册时声明静态逻辑权限码 `Permission`（如 `"admin.rbac.roles.write"`、`"admin.secrets.read"`），彻底与 URL 路径参数解耦。

---

## 六、统一媒体直传与 TUS 1.0.0 上传契约

1. **图片直传会话（`UploadGrant`）**：
   - 适用于头像（`POST /api/v1/avatars/upload-sessions`）、动态分组封面（`POST /api/v1/feed-groups/cover-upload-sessions`）与视频封面（`POST /api/v1/videos/cover-upload-sessions`）。
   - 成功统一返回 `201 Created` + `Cache-Control: no-store`，载荷为 `{ "assetId", "objectKey", "uploadUrl", "method", "expiresAt" }`。
2. **视频可续传会话（标准 TUS 1.0.0）**：
   - 路由 `POST /api/v1/videos/upload-sessions`，强制校验请求体 `fileSizeBytes > 0`。
   - 成功返回 `201 Created` + `Cache-Control: no-store` + `Location: <uploadUrl>`，载荷为 `{ "uploadId", "protocol": "tus-1.0.0", "uploadUrl", "expiresAt" }`，客户端直接向数据面分片续传。

---

[← 文档中心](../README.md) · [下一篇：去中心化全量 i18n 与表达规范 →](i18n-and-expression.md)
