# 二步验证、邮件验证码与魔法链接（`domains.verification`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理用户账号的 TOTP 动态口令与邮件二步验证设备生命周期、面向外部邮箱与当前绑定账号的双通道 6 位邮件验证码投递，以及免密登录魔法链接与异地登录安全告警邮件，向身份域暴露 `verification.proof@2`、`verification.magic-link@1` 与 `verification.security-alert@1` 端口。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/auth/2fa/status` | 匿名公开 | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按邮箱查询目标账号是否启用二步验证及验证方式 |
| `GET /api/v1/me/2fa` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前登录账号的二步验证状态、方法与启用时间 |
| `POST /api/v1/me/2fa/totp` | `RequireSession`（校验同源 `Origin`） | 非幂等 · `admission.Credentials` 限流 | 预生成待确认的 TOTP 密钥并返回 `otpauth://` 绑定 URI |
| `POST /api/v1/me/2fa/totp/confirm` | `RequireSession`（校验同源 `Origin`） | 非幂等 · `admission.Credentials` 限流 | 核验首次 6 位动态码激活 TOTP，单次明文返回 5 枚备用码与 1 枚紧急恢复码 |
| `POST /api/v1/me/2fa/totp/disable` | `RequireSession`（校验同源 `Origin`） | 非幂等 · `admission.Credentials` 限流 | 校验当前密码与 6 位 TOTP 动态码（或备用码）后关闭 TOTP 二步验证 |
| `POST /api/v1/me/2fa/email` | `RequireSession`（校验同源 `Origin`） | 非幂等 · `admission.Credentials` 限流 | 为当前登录账号启用邮件二步验证 |
| `POST /api/v1/me/2fa/email/disable` | `RequireSession`（校验同源 `Origin`） | 非幂等 · `admission.Credentials` 限流 | 校验当前密码与绑定邮箱验证码后关闭邮件二步验证 |
| `POST /api/v1/verification/email-codes` | `Optional`（校验同源 `Origin`） | 非幂等 · `admission.Mail` + 冷却窗与日限额 | 向显式传入的 `email` 发送 6 位验证码（注册、登录、新邮箱绑定、找回密码） |
| `POST /api/v1/me/2fa/email-codes` | `RequireSession`（校验同源 `Origin`） | 非幂等 · `admission.Mail` + 冷却窗与日限额 | 向当前会话账号已绑定的原邮箱发送 6 位验证码（改密、原邮箱换绑、关停邮件 2FA） |
| `POST /api/v1/auth/magic-link` | 匿名公开（校验同源 `Origin`） | 非幂等 · `admission.Mail` 限流 | 生成有效期 `15` 分钟的单次免密登录链接并投递至指定邮箱 |
| `GET /api/v1/admin/users/{uid}/2fa` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理员按 UID 查询目标账号当前启用的二步验证方式与启用时间 |
| `DELETE /api/v1/admin/users/{uid}/2fa` | `RequireBearerOnly` + `admin.accounts.moderate`（`Bearer-Only` 提权会话） | 非幂等 · 写审计 `verification.admin.2fa.unbind` | 管理员高危应急强制解绑目标账号的 TOTP 或邮件二步验证因子 |
| `GET /api/v1/admin/mail-deliveries` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 分页查看可靠邮件投递日志（支持按状态/类型/收件人筛选，辅助排障与死信巡检） |
| `POST /api/v1/admin/mail-deliveries/{deliveryId}/ack` | `RequirePermission` + `admin.operations.manage` | 幂等 · 写审计 `verification.admin.mail_delivery.ack` | 人工确认归档死信或失败的邮件投递任务 |

## 能力详解与调用示例

### TOTP 验证器两步绑定、备用码与紧急恢复码

- **互斥前置条件**：同一账号在同一时刻仅允许启用一种二步验证方式（`totp` 或 `email`）。若当前账号已启用任一因子，再次调用 `POST /api/v1/me/2fa/totp` 或 `POST /api/v1/me/2fa/email` 直接返回 `409 verification.factor_already_enabled`。
- **多步调用时序**：
  1. 调用 `POST /api/v1/me/2fa/totp`（无请求体）：服务端生成 20 字节随机密钥并暂存为待确认态，返回 `201 Created` 与 `data.otpAuth`（形如 `otpauth://totp/DokiDoki:alice%40example.com?issuer=DokiDoki&secret=...`），客户端据此渲染二维码供验证器扫描。
  2. 用户输入验证器显示的 6 位 RFC 6238 动态码（HMAC-SHA1，`30` 秒步长，默认容忍前后 `±1` 个时间窗口），客户端调用 `POST /api/v1/me/2fa/totp/confirm` 原样回传 `otpAuth` 与 `totpCode`。
  3. 核验通过后，TOTP 正式激活，响应体**仅此一次**返回明文应急凭据（落库仅存加盐哈希）：
     - `backupCodes`：`5` 枚 `6` 位大写字母数字单次备用码，可在 `POST /api/v1/auth/login` 或 `POST /api/v1/me/2fa/totp/disable` 中替代动态码使用，每核销一枚即永久失效；
     - `recoveryCode`：`1` 枚 `24` 位大写字母数字紧急恢复码，专用于在验证器与备用码均遗失时通过 `POST /api/v1/auth/login`（填入 `totpCode` 字段）完成紧急登录恢复。
  4. 关闭 TOTP 时调用 `POST /api/v1/me/2fa/totp/disable`，须同时提交账号当前 `password` 与 6 位 `totpCode`（动态码或未消费的 6 位备用码；`24` 位恢复码不可直接用于该关闭接口）。

请求示例（确认并激活 TOTP）：

```http
POST /api/v1/me/2fa/totp/confirm HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "otpAuth": "otpauth://totp/DokiDoki:alice%40example.com?issuer=DokiDoki&secret=JBSWY3DPEHPK3PXP",
  "totpCode": "492817"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "backupCodes": [
      "9K2M4P",
      "X7B1Q8",
      "3N6R0W",
      "L5T8V2",
      "C4H9J1"
    ],
    "recoveryCode": "7Q9W2E4R6T8Y1U3I5O0P2A4S"
  },
  "meta": {
    "requestId": "6a21c8e90f124b7394d01e8a5c32f710"
  }
}
```

### 双通道邮件验证码与 `purpose` 白名单隔离

- **外部邮箱通道 vs 账号绑定通道**：
  服务端将邮件发码严格拆分为两个独立端点，并按通道白名单校验 `purpose`，拒绝客户端注入任意模板名或串用通道：

  | 端点 | 接收邮箱来源 | 允许的 `purpose` 值 | 默认冷却 / 有效期 / 日发码上限 | 典型下游消费端点 |
  |---|---|---|---|---|
  | `POST /api/v1/verification/email-codes` | 请求体显式传入 `email` | `registration`、`login`、`update-email`（别名 `change-email`）、`forgot-password`（别名 `reset-password`）、`general` | `55s` 冷却 · `30m` 有效 · 每日最多发 `3` 次 / 验 `5` 次 | `POST /api/v1/auth/register`、`POST /api/v1/auth/login`、`POST /api/v1/auth/magic-link/verify`（`{email, code}` 6 位免密登录）、`PATCH /api/v1/me/email`（`newVerificationCode`）、`POST /api/v1/auth/password-reset` |
  | `POST /api/v1/me/2fa/email-codes` | 自动取当前会话账号已绑定原邮箱（不接受 `email` 参数） | `update-email`（别名 `change-email`）、`update-password`（别名 `change-password`）、`delete-email-2fa`（别名 `disable-email-2fa`）、`general` | `55s` 冷却 · `30m` 有效 · 每日最多发 `5` 次 / 验 `5` 次 | `PATCH /api/v1/me/email`（`oldVerificationCode`）、`PATCH /api/v1/me/password`、`POST /api/v1/me/2fa/email/disable` |

- **邮件投递失败自动回滚配额**：发码采用预占配额加投递收据机制；若下游 SMTP 网关投递失败返回 `503 verification.delivery_failed`，服务端自动回滚本次预占计数与冷却时间窗，确保用户修复网络后可立即重发。

请求示例（发送账号绑定改密验证码）：

```http
POST /api/v1/me/2fa/email-codes HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Accept-Language: zh-Hans
Cookie: dokidoki_session=<opaque-session>

{
  "purpose": "update-password"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "sent": true,
    "expiresInSeconds": 1800
  },
  "meta": {
    "requestId": "2d74f1b08c394a1583e19c04b7a21d55"
  }
}
```

### 免密登录魔法链接与应用内 6 位验证码登录

- **魔法链接通道**：调用 `POST /api/v1/auth/magic-link` 提交 `{"email": "alice@example.com"}`，服务端生成 32 字节高熵 URL-safe 令牌（仅落库 SHA-256 摘要，默认有效期 `900` 秒即 `15` 分钟），拼接 `<SERVER_ROOT_URL>/auth/magic-link?token=<rawToken>` 并按 `Accept-Language` 渲染多语言邮件投递。
- **应用内 6 位邮件验证码免密通道**：原生移动端、桌面客户端或 Web 端无需跳转外部浏览器链接时，可直接调用 `POST /api/v1/verification/email-codes` 提交 `{"email": "alice@example.com", "purpose": "login"}` 发送 6 位数字登录码，随后将 `{"email": "alice@example.com", "code": "123456"}` 提交至 `domains.accounts` 的 `POST /api/v1/auth/magic-link/verify` 通过 `verification.proof@2` 单次核销并签发会话（浏览器默认 `HttpOnly` Cookie，原生/桌面端按 `X-Client-Platform` 或 `tokenDelivery: "bearer"` 签发 `accessToken` + `refreshToken`）。
- 两条发信接口均不暴露目标邮箱是否已注册，统一执行投递并返回 `sent: true` 以阻断通过发信响应枚举注册邮箱。

## 错误示范与排障

### 错用外部邮箱接口发送 `update-password` 或已开启 TOTP 时调用绑定邮箱发码

- **错误写法**：
  1. 向公开接口 `POST /api/v1/verification/email-codes` 传入 `{"email": "alice@example.com", "purpose": "update-password"}`；
  2. 当前账号已开启 `totp` 二步验证，却在修改密码前调用 `POST /api/v1/me/2fa/email-codes` 请求邮件验证码。
- **错误响应（场景 1 返回 `422`，场景 2 返回 `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "verification.other_factor_active",
      "message": "Another two-factor authentication method is active on this account.",
      "requestId": "4f80e2c19a744d11b0382e7c1d905a61"
    }
  }
  ```
- **原因与正确写法**：`update-password` 与 `delete-email-2fa` 仅允许在已登录的 `POST /api/v1/me/2fa/email-codes` 通道上调用（误传到公开接口返回 `422 verification.invalid_input`）。此外，已开启 TOTP 的账号在修改密码或换绑原邮箱时直接校验验证器 App 的 6 位动态码，无需也不能申请账号绑定邮件验证码；前端应先读取 `GET /api/v1/me/2fa` 的 `data.method`，当 `method === "totp"` 时直接渲染 TOTP 输入框。

### 忽略 `429 Retry-After` 冷却倒计时连续重放发码请求

- **错误写法**：用户在 `55` 秒冷却期内连续点击“重新发送”，前端未禁用按钮也未读取 `Retry-After` 头直接重发 `POST /api/v1/verification/email-codes`。
- **错误响应（`429 Too Many Requests`，附 `Retry-After: 42` 响应头）**：
  ```json
  {
    "error": {
      "code": "verification.cooldown_active",
      "message": "Please wait before requesting another verification code.",
      "requestId": "9c31a7d42e104f88a5190b34e2f71c08"
    }
  }
  ```
- **原因与正确写法**：捕获 `verification.cooldown_active` 或 `verification.rate_limited` 时，客户端必须解析 HTTP 响应头 `Retry-After`（整数秒）展示精确倒计时并锁死发码按钮；若返回 `verification.daily_send_limit` 或 `verification.daily_verify_limit`，说明当日配额已耗尽，应禁用当日发码入口并提示次日再试。

### 未先解除现有因子便直接切换另一种二步验证

- **错误写法**：账号当前已启用 `email` 二步验证，客户端直接调用 `POST /api/v1/me/2fa/totp` 试图无缝切换为 TOTP。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "verification.factor_already_enabled",
      "message": "Two-factor authentication is already enabled on this account.",
      "requestId": "1b92e4f07c834d2981a46f02c9e13b77"
    }
  }
  ```
- **原因与正确写法**：切换二步验证方式必须先显式关停当前因子：先发码并调用 `POST /api/v1/me/2fa/email/disable` 关闭邮件 2FA，待状态回到 `method: "none"` 后再依次调用 `POST /api/v1/me/2fa/totp` 与 `POST /api/v1/me/2fa/totp/confirm`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `verification.invalid_input` | `422` | 邮箱格式非法、`purpose` 不属于当前端点允许白名单、确认 TOTP 时漏传 `otpAuth` 或账号已有激活因子、关闭因子时密码或验证码为空 | 核对端点通道与 `purpose` 枚举映射，补全必填字段 |
| `verification.origin_denied` | `403` | 发码、魔法链接或二步验证变更请求未通过同源 `Origin` 准入校验 | 确保浏览器请求携带受信任的 `Origin` 请求头 |
| `verification.account_not_found` | `404` | `GET /api/v1/auth/2fa/status` 查询的邮箱未注册，或当前会话关联账号不存在 | 核对邮箱输入或引导重新登录 |
| `verification.factor_already_enabled` | `409` | 账号已启用 `totp` 或 `email` 二步验证时重复发起启用请求 | 先引导用户关闭当前激活的二步验证方式后再开启新方式 |
| `verification.factor_not_enabled` | `409` | 调用 `POST /api/v1/me/2fa/totp/disable` 或 `POST /api/v1/me/2fa/email/disable` 时对应方式并未启用 | 刷新 `GET /api/v1/me/2fa` 同步最新因子状态 |
| `verification.other_factor_active` | `409` | 账号当前激活的是 `totp` 二步验证，却调用 `POST /api/v1/me/2fa/email-codes` 请求绑定邮件码 | 切换界面为输入 6 位 TOTP 动态码 |
| `verification.email_missing` | `422` | 当前账号缺少有效绑定邮箱，无法开启邮件 2FA 或投递绑定验证码 | 引导用户先绑定有效邮箱地址 |
| `verification.invalid_password` | `401` | 关闭 TOTP 或邮件二步验证时提交的当前账号密码错误 | 提示用户重新输入当前登录密码 |
| `verification.invalid_code` | `422` | TOTP 绑定确认或关闭二步验证时提交的动态码、备用码或邮件验证码错误、过期或超出尝试次数上限 | 提示核对最新 6 位验证码（注意设备时钟校准）或重新发码 |
| `verification.cooldown_active` | `429` | 同一目标距上次发码尚未渡过冷却窗口（默认 `55` 秒，附 `Retry-After` 头） | 按 `Retry-After` 响应头秒数展示倒计时 |
| `verification.daily_send_limit` | `429` | 达到单日验证码邮件创建上限（外部邮箱默认 `3` 次/日，绑定通道默认 `5` 次/日） | 停止自动重试，提示用户今日发信次数已达上限 |
| `verification.daily_verify_limit` | `429` | 当日验证码核验失败次数已达上限（默认 `5` 次/日），拒绝继续发码或核验 | 提示今日验证尝试已锁定，需等待配额窗口重置 |
| `verification.rate_limited` | `429` | 触发 `admission.Lookup`、`admission.Credentials` 或 `admission.Mail` 网关频控（附 `Retry-After` 头） | 读取 `Retry-After` 秒数延迟退避重试 |
| `verification.delivery_failed` | `503` | 下游邮件网关投递失败（服务端已自动回滚本次发码计数与冷却锁） | 提示邮件发送失败，允许用户稍后重试 |
| `verification.service_unavailable` | `503` | 验证存储、密码校验器或模板依赖暂时不可用 | 展示服务暂不可用提示并保留当前输入 |
