# 个人访问令牌（`domains.pats`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理面向脚本、CLI 与自动化工具的 `dk_pat_` 细粒度个人访问令牌（PAT）签发、列表查看、即时吊销与作用域目录查询，通过 `sessionguard.pat-resolver@1` 逐次验证令牌和账号状态。仅 `lastUsedAt` 活跃时间戳采用节流异步写入。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/pats/scopes` | `Optional`（匿名或普通会话） | 只读 | 查询当前实例允许申请的 PAT 作用域列表及按 `Accept-Language` 本地化的说明文案 |
| `GET /api/v1/me/tokens` | `RequireSession`（会话 Cookie 或会话 Bearer） | 只读 · `Cache-Control: no-store` | 列出当前账号名下全部令牌元数据与前 12 位展示前缀（不含哈希与明文密钥） |
| `POST /api/v1/me/tokens` | `RequireActiveSession`（非禁言；**仅普通会话**；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 创建指定作用域与有效期的 PAT，**仅在本次响应单次返回** `dk_pat_` 明文令牌 |
| `DELETE /api/v1/me/tokens/{tokenId}` | `RequireSession`（仅普通会话，Cookie 写校验 `Origin`） | 重复吊销返回 `204` · `admission.Interaction` 限流 | 吊销本人名下的指定令牌，各实例后续解析立即生效 |
| `GET /api/v1/admin/users/{uid}/tokens` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理员按 UID 列出目标账号名下的个人访问令牌摘要元数据（不含明文密钥） |
| `DELETE /api/v1/admin/users/{uid}/tokens/{tokenId}` | `RequirePermission` + `admin.accounts.moderate` | 幂等吊销 · 写审计 `pats.admin.revoke` | 管理员强制吊销目标账号的指定个人访问令牌（校验治理权限层级） |

## 能力详解与调用示例

### 作用域发现、令牌签发与单次明文展示

- **前置条件与自举隔离**：
  1. 签发令牌（`POST /api/v1/me/tokens`）必须使用完整的交互式登录会话（浏览器 `dokidoki_session` Cookie 或登录会话 Bearer 令牌），且账号未处于禁言状态。使用有效 PAT 访问令牌管理接口时返回 `403 auth.scope_forbidden`。
  2. 实例运行时配置 `pats.enabled` 为 `true`（默认开启；动态热关闭时签发接口返回 `403 pats.disabled`，且全局 PAT 解析器同步拒绝一切 PAT 请求）。
- **多步调用时序与字段约束**：
  1. 先调用 `GET /api/v1/pats/scopes` 拉取当前实例动态白名单允许的 `scopes`（默认内置 `profile:read`、`videos:read`、`videos:write`、`comments:write`、`feed:read`、`webhooks:manage`、`notifications:read`）。
  2. 调用 `POST /api/v1/me/tokens` 提交：
     - `name`：去首尾空白后 `1–80` 个 Unicode 字符的用途备注名；
     - `scopes`：至少包含一项白名单内的独立作用域。服务端去重并拒绝通配符、未知名称及在单个元素内拼接多个范围的写法。
     - 过期策略（二选一，**不可同时传入** `expiresInDays` 与 `expiresAt`）：
       - `expiresInDays`：`1` 至 `pats.maxExpiryDays`（默认上限 `365` 天）之间的正整数天数；
       - `expiresAt`：未来的 Unix 毫秒时间戳（距当前时间差值不得超过 `maxExpiryDays`）；
       - 两者均省略时，默认签发 `min(90, maxExpiryDays)` 天有效期。
  3. 服务端生成 `dk_pat_` 加 32 字节 Base64URL 高熵密钥，数据库仅持久化 SHA-256 十六进制摘要与前 `12` 字符安全前缀 `tokenPrefix`。响应 `201 Created` 中的 `data.token` **仅此一次返回完整明文**，后续调用 `GET /api/v1/me/tokens` 永远无法再次找回明文，客户端必须当场提示用户复制保存。
- **配额与时间戳格式约定**：
  - 单账号处于 `active` 状态的未过期、未吊销令牌数上限由运行时配置 `pats.maxTokensPerUser` 控制（默认 `20` 枚）。
  - 本模块传输 DTO 中的 `createdAt`、`expiresAt`、`lastUsedAt`、`revokedAt` 统一采用 **Unix 纪元毫秒整数（`int64`）**，而非 RFC3339 字符串。

请求示例（签发 30 天只读加发评脚本令牌）：

```http
POST /api/v1/me/tokens HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "name": "CI Release Notifier",
  "scopes": ["videos:read", "comments:write"],
  "expiresInDays": 30
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "item": {
      "id": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
      "name": "CI Release Notifier",
      "tokenPrefix": "dk_pat_8QmK2",
      "scopes": ["videos:read", "comments:write"],
      "expiresAt": 1799236800000,
      "createdAt": 1796644800000,
      "status": "active"
    },
    "token": "dk_pat_8QmK2xL9pR4nT7wY1zC5bF3hJ6mN0qS8uV2xA4dG7k1"
  }
}
```

### 使用 PAT 访问业务接口与即时吊销

- **令牌使用方式与边界**：
  - 客户端在业务请求头携带 `Authorization: Bearer dk_pat_<secret>`；会话守卫识别 `dk_pat_` 前缀后交由 `domains.pats` 解析并注入令牌绑定的 `scopes`。
  - 仅显式声明 PAT 范围的业务操作接受此令牌，所需范围须与签发范围逐项精确匹配。后台管理、令牌管理和未声明范围的操作在访问令牌数据库前即直接返回 `403 auth.scope_forbidden`。
  - `pats.allowedScopes` 只能从内置范围中选择。空白配置不开放任何范围。任一已签发范围被移出当前白名单时，含该范围的整枚令牌暂停使用。
  - 解析器先过 `admission.OpenAPI` 限流，再读取令牌记录并通过 `accounts.restrictions@1` 直查账号 UID、封禁、禁言及生命周期。封禁、禁言、注销冷静期与纪念态均阻止存量令牌访问。账号不存在时认证失败，查询出错时返回 `503 auth.unavailable`。
- **凭据联动吊销与活跃时间**：
  - 本叶向 `accounts.credential-revocation@1` 注册被动钩子：执行全设备登出（`logout-all`）、修改密码、重置密码或永久封禁时，账号名下全部活跃 PAT 均被永久吊销；限时封禁行为由热配置 `pats.tempBanPolicy` 控制，默认 `suspend` 在封禁期间阻止令牌访问并在解封后恢复可用，设为 `revoke` 时限时封禁亦立即永久吊销全部 PAT。
  - `lastUsedAt` 仅在路由范围与限流均放行后记录，按每令牌默认 `60` 秒（`pats.lastUsedFlushSeconds`）内存节流合并，由受宿主监管的后台任务每 `5` 秒批量写回（停机排空期自动冲刷在途缓冲）。
  - 普通会话调用 `DELETE /api/v1/me/tokens/{tokenId}` 成功后返回 `204 No Content`。吊销提交后，各实例对该令牌的下一次认证均返回 `401 auth.unauthenticated`。

## 错误示范与排障

### PAT 管理权限

- **错误写法**：自动化脚本拿已有的 `dk_pat_...` 作为 `Authorization: Bearer` 凭据调用 `POST /api/v1/me/tokens` 轮换新令牌：
  ```http
  POST /api/v1/me/tokens HTTP/1.1
  Authorization: Bearer dk_pat_8QmK2xL9pR4nT7wY1zC5bF3hJ6mN0qS8uV2xA4dG7k1
  Content-Type: application/json

  {
    "name": "Rotated Script Token",
    "scopes": ["profile:read"]
  }
  ```
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "auth.scope_forbidden",
      "message": "The personal access token does not authorize this operation.",
      "requestId": "2a91f4c08d724e19b3048a72e1c50d33"
    }
  }
  ```
- **原因与正确写法**：PAT 不能签发、列出或吊销令牌，包括吊销自身。令牌管理需要交互式登录会话。

### 同时传入 `expiresInDays` 与 `expiresAt` 或误传秒级/字符串时间戳

- **错误写法**：
  1. 请求体同时携带 `{"name": "Bot", "scopes": ["feed:read"], "expiresInDays": 30, "expiresAt": 1799236800000}`；
  2. 将 `expiresAt` 误传为 Unix **秒级**时间戳（如 `1799236800`）或 ISO 字符串（如 `"2027-01-06T00:00:00Z"`）。
- **错误响应（`422 Unprocessable Entity` / `400 Bad Request`）**：
  ```json
  {
    "error": {
      "code": "pats.invalid_expiry",
      "message": "Token expiration must be within the allowed lifetime window.",
      "requestId": "8f10d3e27a494c6190e21b84d7a02f19"
    }
  }
  ```
- **原因与正确写法**：`expiresInDays` 与 `expiresAt` 互斥；若使用 `expiresAt`，必须传大于当前时刻且不超过最大允许天数的 **Unix 毫秒整数**（秒级数值因小于当前毫秒时间戳会被直接判定为已过期而返回 `422 pats.invalid_expiry`，传字符串则因类型不匹配返回 `400 pats.invalid_input`）。

### 申请不在实例白名单内的作用域或活跃令牌数触顶

- **错误写法**：硬编码传入未在 `GET /api/v1/pats/scopes` 返回列表中的作用域（如 `"admin:all"`），或在已有 `20` 枚活跃令牌时继续创建。
- **错误响应**：非法或空作用域返回 `422 pats.invalid_scope`；超出单账号活跃配额返回 `409 pats.limit_reached`。前端创建表单应动态拉取 `/api/v1/pats/scopes` 渲染复选框，并在触达配额上限时引导用户先吊销闲置旧令牌。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `pats.invalid_input` | `400` / `422` | 请求体为空、JSON 语法/字段类型错误、包含未知属性、路径 `{tokenId}` 为空（`400`），或 `name` 去空白后为空/超过 `80` 个 Unicode 字符（`422`） | 校验 JSON 字段名与类型，限制令牌名称在 `1–80` 字符内 |
| `pats.invalid_scope` | `422` | `scopes` 为空数组，或包含未在 `GET /api/v1/pats/scopes` 实例白名单中开放的作用域 | 重新读取 `/api/v1/pats/scopes` 并仅提交白名单内的作用域标识 |
| `pats.invalid_expiry` | `422` | 同时传入 `expiresInDays` 与 `expiresAt`、`expiresInDays` 超出 `[1, maxExpiryDays]`，或 `expiresAt`（毫秒）不大于当前时间/超出最大允许寿命 | 仅传其一，并确保时间戳采用 Unix 毫秒且落在允许天数窗口内 |
| `auth.scope_forbidden` | `403` | 使用 PAT 调用令牌管理或作用域目录接口 | 令牌管理使用普通会话。查询作用域目录时可省略凭据 |
| `pats.disabled` | `403` | 实例运行时配置已关闭个人访问令牌功能（`enabled = false`） | 隐藏或禁用客户端个人访问令牌签发入口 |
| `pats.limit_reached` | `409` | 当前账号未过期且未吊销的活跃令牌数量已达 `maxTokensPerUser` 上限（默认 `20`） | 引导用户在令牌列表中吊销不再使用的旧令牌后再创建 |
| `pats.not_found` | `404` | 待吊销的 `{tokenId}` 不存在或不属于当前登录账号 | 刷新 `GET /api/v1/me/tokens` 列表同步最新状态 |
| `pats.rate_limited` | `429` | 令牌创建或吊销请求触发账号级 `admission.Interaction` 频控（附 `Retry-After` 头） | 读取 `Retry-After` 秒数退避等待后重试 |
| `pats.unavailable` | `503` | 配置读取、令牌存储或随机数熵源暂时不可用 | 提示服务暂不可用，稍后重试 |
