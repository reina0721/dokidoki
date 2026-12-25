# 通行密钥（`domains.passkeys`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理基于 FIDO2 / WebAuthn 标准的通行密钥（Passkey）注册、列表查询、备注重命名、吊销删除、无密码登录验签与高敏二次提权（Step-Up Elevation），通过一次性原子挑战与认证器签名计数器克隆检测保障凭据安全，经由 `accounts.session-issuer@1` 签发标准交互式登录会话及 `15` 分钟独立 `Bearer` 提权令牌，并向系统贡献数据导出、账号注销清理与只读索引巡检。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/me/passkeys/register/begin` | `RequireActiveSession`（非禁言；需交互式登录会话，不接受 PAT；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 检查单账号配额并生成排除已有凭据的 FIDO2 注册挑战与 `PublicKeyCredentialCreationOptions` |
| `POST /api/v1/me/passkeys/register/finish` | `RequireActiveSession`（非禁言；需交互式登录会话，不接受 PAT；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 原子核销一次性注册挑战、校验 WebAuthn Attestation 并持久化通行密钥 |
| `GET /api/v1/me/passkeys` | `RequireSession`（支持会话 Cookie、会话 Bearer） | 只读 · `Cache-Control: no-store` | 列出当前账号名下已绑定的全部通行密钥摘要元数据（不返回原始公钥字节） |
| `PATCH /api/v1/me/passkeys/{credentialId}` | `RequireActiveSession`（非禁言；需交互式登录会话，不接受 PAT；Cookie 写校验 `Origin`） | 幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 修改指定通行密钥的显示备注名称（去首尾空白后 `1–64` 个 Unicode 字符） |
| `DELETE /api/v1/me/passkeys/{credentialId}` | `RequireActiveSession`（非禁言；需交互式登录会话，不接受 PAT；Cookie 写校验 `Origin`） | 非幂等（重复删除或不存在返回 `404`）· `admission.Interaction` 限流 | 吊销并删除当前账号名下的指定通行密钥并记录审计日志 |
| `POST /api/v1/auth/passkeys/login/begin` | 公开匿名端点（校验 `admission.Login` `Origin`） | 非幂等 · `admission.Login` 限流 · `Cache-Control: no-store` | 签发一次性登录挑战，支持空 `identifier` 的免用户名可发现登录或按邮箱/UID/用户名限定的非可发现登录 |
| `POST /api/v1/auth/passkeys/login/finish` | 公开匿名端点（校验 `admission.Login` `Origin`） | 非幂等 · `admission.Login` 限流 · `Cache-Control: no-store` | 原子核销登录挑战、验证 FIDO2 断言签名与克隆计数器，默认写入 `dokidoki_session` Cookie（原生/桌面端按 `X-Client-Platform` 或 `tokenDelivery: "bearer"` 返回 `30` 分钟 `accessToken` 与 `90` 天轮换 `refreshToken` 且不发 `Set-Cookie`） |
| `POST /api/v1/auth/passkeys/elevate/begin` | `RequireSession`（需交互式登录会话，不接受 PAT；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 针对当前已登录账号名下的已绑定通行密钥签发专用一次性二次提权挑战（`kind = "elevate"`） |
| `POST /api/v1/auth/passkeys/elevate/finish` | `RequireSession`（需交互式登录会话，不接受 PAT；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 原子核销本人二次提权挑战、校验 FIDO2 断言与克隆计数器，签发 `15` 分钟高敏 `bearerToken`（不覆写浏览器 `dokidoki_session` Cookie）并记录 `passkeys.elevate` 审计 |
| `GET /api/v1/admin/users/{uid}/passkeys` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理员按 UID 查询目标账号名下已绑定的通行密钥摘要元数据 |
| `DELETE /api/v1/admin/users/{uid}/passkeys/{credentialId}` | `RequireBearerOnly` + `admin.accounts.moderate`（`Bearer-Only` 提权会话） | 非幂等 · 写审计 `passkeys.admin.delete` | 管理员高危应急解绑目标账号的指定通行密钥（校验治理权限层级与防自锁） |

## 能力详解与调用示例

### 通行密钥注册两步握手

- **前置条件与配置约束**：
  1. 注册与修改接口仅接受完整交互式登录会话（浏览器 `dokidoki_session` Cookie 或交互式会话 Bearer 令牌），不接受 `dk_pat_` 个人访问令牌。
  2. 动态运行时配置命名空间 `passkeys` 控制功能开关 `enabled`（默认 `true`）、依赖方展示名 `rpDisplayName`（默认 `"DokiDoki"`）、单账号凭据上限 `maxCredentialsPerAccount`（默认 `10`，范围 `1–50`）、一次性挑战寿命 `challengeTTLSeconds`（默认 `300`，范围 `60–900`）、用户验证策略 `userVerification`（`preferred|required|discouraged`）、证明偏好 `attestationPreference`（`none|indirect|direct`）以及免用户名登录开关 `allowDiscoverableLogin`（默认 `true`）。
  3. 静态配置键 `WEBAUTHN_RP_ID`、`WEBAUTHN_RP_ORIGINS`、`WEBAUTHN_RP_NAME`、`SERVER_ROOT_URL`、`CORS_ALLOWED_ORIGINS` 与 `SERVER_ENV` 用于推导 Relying Party ID 与允许源列表（`dev` 环境缺省回退至 `localhost`）。`WEBAUTHN_RP_ORIGINS` 除标准 `http(s)://` Web 源外，支持配置 Android 原生 Credential Manager 通行密钥源 `android:apk-key-hash:<base64url>`（校验无填充 Base64URL 解码严格为 `32` 字节 SHA-256 证书摘要，拒绝 `=` 填充、空白与通配符，并严格保留 Base64URL 原始大小写）。
- **两步调用时序**：
  1. 调用 `POST /api/v1/me/passkeys/register/begin`（请求体可为空或 `{}`），服务端校验当前账号已绑定凭据数未达到 `maxCredentialsPerAccount`，生成带有 `excludeCredentials` 的 `publicKey` 选项并将一次性挑战写入 `webauthn-challenges`（MongoDB TTL 索引自动清理过期记录），返回 `challengeId`、`publicKey` 与 RFC3339 格式的 `expiresAt`。
  2. 浏览器将 `publicKey` 交由 `navigator.credentials.create({ publicKey })` 唤起平台或硬件认证器，得到序列化后的 `PublicKeyCredential` JSON。
  3. 调用 `POST /api/v1/me/passkeys/register/finish`，携带 `challengeId`、`credential` 以及可选 `label`（去空白后不超过 `64` 个 Unicode 字符）。服务端以原子 CAS 一次性核销挑战，校验挑战值、RP ID、Origin 与证明签名后持久化凭据并记录 `passkeys.register` 审计事件，返回 `201 Created`。

注册启动请求示例：

```http
POST /api/v1/me/passkeys/register/begin HTTP/1.1
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>
```

注册启动响应示例（`200 OK`）：

```json
{
  "data": {
    "challengeId": "019b1e8c-6f40-7a10-9c31-20f4a718e501",
    "publicKey": {
      "rp": { "name": "DokiDoki", "id": "dokidoki.example" },
      "user": { "name": "alice@dokidoki.example", "displayName": "alice@dokidoki.example", "id": "YWNjdC0x" },
      "challenge": "K9sT2xQ8vL4nP1rZ6mW0cB3hJ5fD7eA2uY8iO4pM9qE",
      "pubKeyCredParams": [{ "type": "public-key", "alg": -7 }],
      "timeout": 300000,
      "authenticatorSelection": { "residentKey": "preferred", "userVerification": "preferred" },
      "attestation": "none"
    },
    "expiresAt": "2026-12-08T00:36:33Z"
  }
}
```

注册完成请求示例：

```http
POST /api/v1/me/passkeys/register/finish HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "challengeId": "019b1e8c-6f40-7a10-9c31-20f4a718e501",
  "label": "MacBook Touch ID",
  "credential": {
    "id": "Y3JlZC0wMQ",
    "rawId": "Y3JlZC0wMQ",
    "type": "public-key",
    "response": {
      "clientDataJSON": "<base64url>",
      "attestationObject": "<base64url>",
      "transports": ["internal", "hybrid"]
    }
  }
}
```

注册完成响应示例（`201 Created`）：

```json
{
  "data": {
    "credentialId": "Y3JlZC0wMQ",
    "label": "MacBook Touch ID",
    "aaguid": "00000000-0000-0000-0000-000000000000",
    "attestationType": "none",
    "transports": ["internal", "hybrid"],
    "backupEligible": true,
    "backupState": true,
    "userVerified": true,
    "cloneWarning": false,
    "createdAt": "2026-12-08T00:32:10Z"
  }
}
```

### 通行密钥管理、导出与账号清理

- `GET /api/v1/me/passkeys` 按创建时间倒序返回当前账号的所有通行密钥摘要，响应体不包含 `rawId` 或 `publicKey` 原始字节。
- `PATCH /api/v1/me/passkeys/{credentialId}` 更新备注名称，要求 `label` 去首尾空白后长度位于 `1–64` 个 Unicode 字符之间；`{credentialId}` 为无填充 Base64URL 凭据标识。
- `DELETE /api/v1/me/passkeys/{credentialId}` 删除指定通行密钥，记录 `passkeys.delete` 审计事件并返回 `204 No Content`。
- `dataexport.sources@1` 导出 `passkeys-export.json` 仅包含凭据安全元数据；`accounts.cleanup@1` 在账号完成注销匿名化时同步清空该账号名下的全部通行密钥及待核销挑战。

### 无密码登录（可发现模式与标识限定模式）

- **两种启动路径**：
  1. **免用户名可发现登录**：调用 `POST /api/v1/auth/passkeys/login/begin` 且省略 `identifier`（或传空串）。当 `allowDiscoverableLogin` 为 `true` 时，服务端返回不含 `allowCredentials` 的 `publicKey`，由浏览器自动匹配本域下已保存的通行密钥。
  2. **标识限定非可发现登录**：在请求体中传入 `identifier`（邮箱、正整数 UID 或用户名），服务端通过 `accounts.session-issuer@1` 解析目标账号，返回仅包含该账号已绑定凭据的 `allowCredentials`。若目标账号不存在或尚未绑定任何通行密钥，统一返回 `404 passkeys.no_credentials`，避免区分账号存在性。
- **断言验签、克隆防护与会话签发**：
  1. 调用 `POST /api/v1/auth/passkeys/login/finish` 提交 `challengeId`、`credential` 以及可选 `cancelDeactivation`（处于注销冷静期时设为 `true` 可随本次验证撤销注销）与 `deviceFingerprint`。
  2. 服务端以原子 CAS 核销登录挑战，调用 FIDO2 引擎校验签名与挑战绑定。若认证器返回的 `signCount` 未按预期递增并触发克隆告警（`CloneWarning == true`），服务端持久化克隆标记、记录 `passkeys.clone_warning` 拒绝审计事件，并返回 `403 passkeys.cloned_credential`。
  3. 验签通过后刷新 `signCount` 与 `lastUsedAt`，连同脱敏客户端 IP、GeoIP 属地与设备指纹委托 `accounts.session-issuer@1` 签发 `factor = "passkey"` 会话：浏览器默认通过 `sessionguard.cookies@1` 写入 `30` 天 `dokidoki_session` Cookie；当请求携带 `X-Client-Platform: android|desktop|ios|native`（不区分大小写）或请求体设置 `"tokenDelivery": "bearer"` 时，不写入 `Set-Cookie`，直接在响应体返回 `30` 分钟非提权 `accessToken` 与 `90` 天单次轮换 `refreshToken`（未知 `tokenDelivery` 值在消费挑战前直接返回 `422 passkeys.invalid_token_delivery`），记录 `passkeys.login` 审计事件并返回 `200 OK`。

登录完成请求示例：

```http
POST /api/v1/auth/passkeys/login/finish HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "challengeId": "019b1e8f-11a2-7b40-8e09-91c2b3d4e5f6",
  "credential": {
    "id": "Y3JlZC0wMQ",
    "rawId": "Y3JlZC0wMQ",
    "type": "public-key",
    "response": {
      "clientDataJSON": "<base64url>",
      "authenticatorData": "<base64url>",
      "signature": "<base64url>",
      "userHandle": "YWNjdC0x"
    }
  },
  "deviceFingerprint": "fp-desktop-01"
}
```

登录完成响应示例（`200 OK`）：

```json
{
  "data": {
    "accountId": "acct-1",
    "uid": 1001,
    "sessionId": "019b1e8f-22c4-7d11-a012-445566778899",
    "factor": "passkey",
    "expiresAt": "2027-01-07T00:32:10Z",
    "credentialId": "Y3JlZC0wMQ"
  }
}
```

### 通行密钥高敏二次提权（Step-Up Elevation）

- **适用场景与仪式隔离**：无密码（Passkey-only）或绑定了通行密钥的管理员访问全站 `RequireBearerOnly` 高危路由（如 RBAC 角色与权限变更、密钥库检视、审计检索、商单仲裁放款与征稿奖金结算）前，无须设置传统密码即可完成硬件/生物识别二次提权：
  1. 已登录会话调用 `POST /api/v1/auth/passkeys/elevate/begin`（若当前账号尚未绑定任何通行密钥则返回 `404 passkeys.no_credentials`），服务端生成限定当前账号 `allowCredentials` 的 `kind = "elevate"` 挑战（与公开 `login` 挑战严格隔离，禁止跨仪式或跨账号混用）。
  2. 浏览器完成 `navigator.credentials.get({ publicKey })` 后调用 `POST /api/v1/auth/passkeys/elevate/finish`。
  3. 服务端校验断言签名、账号归属与克隆计数器后，委托 `accounts.session-issuer@1.IssueElevatedSession` 签发有效期 `15` 分钟（`ttlSeconds: 900`）的独立 `sessionKind="elevated"` `bearerToken`，**不修改浏览器 `dokidoki_session` Cookie，也不混入 `GET /api/v1/me/sessions` 设备列表**，写入 `passkeys.elevate` 审计并返回 `201 Created`。

提权完成响应示例（`201 Created`）：

```json
{
  "data": {
    "accountId": "acct-1",
    "uid": 1001,
    "sessionId": "019b1e90-33d5-7e22-b123-556677889900",
    "bearerToken": "elev_opaque_step_up_token",
    "factor": "passkey",
    "expiresAt": "2026-12-08T00:47:10Z",
    "ttlSeconds": 900,
    "credentialId": "Y3JlZC0wMQ"
  }
}
```

## 错误示范与排障

### 重复提交或超时提交已核销的一次性 `challengeId`

- **错误写法**：客户端在首次 `register/finish` 或 `login/finish` 失败或网络重试时，复用先前 `begin` 接口返回的同一 `challengeId` 再次提交：
  ```http
  POST /api/v1/auth/passkeys/login/finish HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "challengeId": "019b1e8f-11a2-7b40-8e09-91c2b3d4e5f6",
    "credential": { "id": "Y3JlZC0wMQ", "rawId": "Y3JlZC0wMQ", "type": "public-key", "response": {} }
  }
  ```
- **错误响应（`400 Bad Request`）**：
  ```json
  {
    "error": {
      "code": "passkeys.challenge_invalid",
      "message": "The passkey challenge is invalid, expired, or has already been used.",
      "requestId": "4e19b3048a721c50d332a91f4c08d720"
    }
  }
  ```
- **原因与正确写法**：挑战通过 MongoDB 原子 CAS（`used: false` 且未过期）严格单次核销，任何一次 `finish` 尝试都会立即消费该挑战。客户端在重试前必须重新调用对应的 `begin` 接口获取全新 `challengeId` 与 `publicKey.challenge`。

### 检测到认证器签名计数器回退或停滞（克隆告警）

- **错误写法**：使用已被克隆的硬件密钥或签名计数器停滞/回退（例如已记录 `signCount = 5`，本次断言返回 `signCount = 5` 或 `3`）的认证器完成 `POST /api/v1/auth/passkeys/login/finish`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "passkeys.cloned_credential",
      "message": "This passkey failed authenticator clone protection and was rejected for security.",
      "requestId": "9a72c180f3e14b6088d2104a3f5c9b11"
    }
  }
  ```
- **原因与正确写法**：WebAuthn 规范要求支持计数器的认证器每次断言严格递增 `signCount`。服务端一旦检测到克隆风险即拒绝签发会话并将该凭据标记为 `cloneWarning = true`。客户端应提示用户改用密码或其他受信任方式登录，进入安全设置删除疑似异常的通行密钥后重新注册。

### 使用个人访问令牌（`dk_pat_`）调用通行密钥写接口

- **错误写法**：携带 `Authorization: Bearer dk_pat_...` 调用 `POST /api/v1/me/passkeys/register/begin`、`PATCH /api/v1/me/passkeys/{credentialId}` 或 `DELETE /api/v1/me/passkeys/{credentialId}`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "passkeys.session_required",
      "message": "A full interactive user session is required to manage passkeys.",
      "requestId": "6c41d2e89f014a328b715c6d8e9f0123"
    }
  }
  ```
- **原因与正确写法**：通行密钥属于高敏主认证凭据，不允许由自动化脚本令牌增删改。引导用户在浏览器或客户端完成交互式登录后再管理通行密钥。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `passkeys.invalid_input` | `400` | 请求体为空、超出体积上限、JSON 语法/字段类型错误、包含未知属性、路径 `{credentialId}` 为空或缺少 `challengeId`/`credential` | 校验请求体字段名与 JSON 结构后重新提交 |
| `passkeys.invalid_label` | `422` | 注册时的 `label` 超过 `64` 个 Unicode 字符，或重命名时的 `label` 去首尾空白后为空或超过 `64` 个字符 | 限制备注名称在 `1–64` 个字符范围内 |
| `passkeys.invalid_token_delivery` | `422` | `POST /api/v1/auth/passkeys/login/finish` 的 `tokenDelivery` 非空且不属于 `cookie` 或 `bearer` | 仅传 `cookie`、`bearer` 或省略该字段 |
| `passkeys.challenge_invalid` | `400` | `challengeId` 不存在、已过期、类型不匹配、不属于当前注册账号或已被核销 | 重新调用对应的 `begin` 接口发起新一轮握手 |
| `passkeys.verification_failed` | `400` / `401` | 注册 Attestation（`400`）或登录 Assertion（`401`）的签名、Origin、RP ID、挑战值或用户句柄校验失败，或对应账号已注销 | 检查当前页面域名与 RP 配置是否一致，并重新发起认证 |
| `passkeys.session_required` | `403` | 使用 `dk_pat_` 个人访问令牌调用通行密钥注册、重命名或删除接口 | 切换为完整交互式登录会话后操作 |
| `passkeys.disabled` | `403` | 实例运行时配置已停用通行密钥功能（`enabled = false`） | 隐藏或禁用通行密钥登录与绑定入口 |
| `passkeys.discoverable_disabled` | `403` | 未传 `identifier` 发起免用户名登录，但实例已关闭可发现登录（`allowDiscoverableLogin = false`） | 提示用户输入邮箱、UID 或用户名后再点击通行密钥登录 |
| `passkeys.origin_denied` | `403` | 登录接口请求来源未通过 `admission.Login` 的 `Origin` 校验 | 通过受信任前端站点发起登录请求 |
| `passkeys.cloned_credential` | `403` | 认证器签名计数器触发克隆检测告警（`cloneWarning = true`） | 提示安全风险，引导用户通过其他方式登录后删除该通行密钥 |
| `passkeys.account_banned` | `403` | 验证通过但目标账号处于永久封禁状态 | 展示账号封禁提示，停止登录流程 |
| `passkeys.account_banned_until` | `403` | 验证通过但目标账号处于限时封禁状态（文案包含解封时间） | 展示服务端本地化封禁截止时间提示 |
| `passkeys.account_memorialized` | `403` | 验证通过但目标账号已进入永久纪念保护状态 | 展示纪念账号只读保护提示 |
| `passkeys.account_deactivating` | `403` | 目标账号正处于注销冷静期且请求未携带 `cancelDeactivation: true` | 弹窗确认是否撤销注销，确认后携带 `cancelDeactivation: true` 重新验证登录 |
| `passkeys.no_credentials` | `404` | 非可发现登录传入的 `identifier` 对应账号不存在或尚未绑定任何通行密钥 | 引导用户使用密码或邮件登录，或登录后先绑定通行密钥 |
| `passkeys.not_found` | `404` | 重命名或删除的 `{credentialId}` 不存在或不属于当前账号 | 刷新 `GET /api/v1/me/passkeys` 列表同步最新状态 |
| `passkeys.limit_reached` | `409` | 当前账号已绑定的通行密钥数量达到 `maxCredentialsPerAccount` 上限 | 引导用户先删除旧设备的通行密钥后再绑定新设备 |
| `passkeys.duplicate_credential` | `409` | 提交注册的 WebAuthn `credentialId` 已存在于系统中 | 无需重复注册该设备上的同一凭据 |
| `passkeys.rate_limited` | `429` | 请求触发 `admission.Login` 或 `admission.Interaction` 频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数退避等待后重试 |
| `passkeys.unavailable` | `503` | 存储层、会话签发服务或 WebAuthn RP 配置暂时不可用 | 提示服务暂不可用，稍后重试 |
