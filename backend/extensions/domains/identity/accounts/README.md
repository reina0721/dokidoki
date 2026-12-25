# 账号身份、会话与生命周期（`domains.accounts`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理用户账号注册准入（邀请码、开放注册、入站答题通行证）、Argon2id 密码与二步验证/魔法链接登录、多设备活跃会话与设备信任、邮箱与密码变更、冷静期注销自动匿名化，以及管理端禁言封禁、永久纪念态保护、账号特权防自锁动态策略与离线应急恢复单元，对外提供 `accounts.directory@1`、`accounts.lifecycle@1`、`accounts.restrictions@1`、`accounts.governance-guard@1`、`account.factor@1` 与会话解析端口。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/auth/setup/status` | 匿名公开 | 只读 · `Cache-Control: no-store` | 查询当前空库实例是否已完成首个管理员账号初始化 |
| `POST /api/v1/auth/setup` | 匿名公开（仅空库首次生效，校验同源 `Origin`） | 单叶事务原子互斥 · `admission.Register` 限流 · `Cache-Control: no-store` | 在空库首次原子创建 `uid=1` 超级管理员账号、初始化资料并签发 `dokidoki_session` Cookie；实例已有任意账号后永久返回 `409 accounts.already_initialized` |
| `GET /api/v1/auth/registration-policy` | 匿名公开 | 只读 | 读取当前平台注册准入模式（`invite_only`、`open`、`quiz_pass`） |
| `GET /api/v1/admin/auth/governance-policy` | `RequireSession` | 只读 · `Cache-Control: no-store` | 读取当前生效的账号与特权防自锁运行时策略快照（`preventSelfLockout`、`minActiveSuperAdmins`、`protectSystemRoles`、`enforcePrivilegeHierarchy`、`adminTargetActionPolicy`、`requireMemorialReason`） |
| `PUT /api/v1/admin/auth/registration-policy` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 切换平台注册准入模式并记录审计日志 |
| `GET /api/v1/auth/entrance-quiz` | 匿名公开 | 只读 | 随机乱序获取当前启用的入站答题题目（剥离标准答案） |
| `POST /api/v1/auth/entrance-quiz/submit` | 匿名公开 | 非幂等 · `Cache-Control: no-store` | 判卷入站答卷，得分率不少于 `80%` 时签发 `30` 分钟单次注册通行证 |
| `GET /api/v1/admin/auth/entrance-quiz` | `RequirePermission` + `admin.accounts.moderate` | 只读 · `Cache-Control: no-store` | 按原始顺序读取完整入站答题题库（含 `correctIndex` 与停用题 `active: false`；未自定义时返回内置默认题库） |
| `PUT /api/v1/admin/auth/entrance-quiz` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 整体替换入站答题题库（`1–100` 题） |
| `GET /api/v1/accounts/availability` | 匿名公开 | 只读 · `admission.Lookup` 限流 | 检查邮箱地址是否尚未被注册 |
| `POST /api/v1/auth/register` | 匿名公开（校验同源 `Origin`） | 非幂等 · `admission.Register` + Argon2id 并发槽保护 | 通过三步补偿 Saga 完成账号创建、准入凭证核销与资料初始化，默认下发 `30` 天 `dokidoki_session` Cookie（原生/桌面端可请求 Bearer 双令牌下发） |
| `POST /api/v1/auth/login` | 匿名公开（校验同源 `Origin`） | 非幂等 · `admission.Login` 限流 | 支持邮箱、公开 `uid` 或 `username` 加密码与可选二步验证登录，支持浏览器 Cookie 默认模式与原生/桌面端 Bearer 双令牌下发 |
| `POST /api/v1/auth/refresh` | 匿名公开（校验同源 `Origin`） | 非幂等（单次原子轮换）· `admission.Login` 限流 · `Cache-Control: no-store` | 原子消费有效 `90` 天 `refreshToken` 并轮换签发全新 `30` 分钟非提权 `accessToken` 与 `90` 天 `refreshToken`；检测到已消费令牌重放时立即吊销整个令牌家族并写入 `accounts.refresh_token.replay_revoked` 审计 |
| `POST /api/v1/auth/elevate` | `RequireSession`（交互式会话 + Cookie 写校验 `Origin`，拒收 PAT） | 非幂等 · `admission.Credentials` 限流 · `Cache-Control: no-store` | 二次复核当前密码及已启用的 2FA（无密码账号可凭 `totpCode` / `verificationCode` 提权），签发 15 分钟短寿命 `sessionKind="elevated"` 高敏 `Bearer` 令牌（不覆写主 `dokidoki_session` Cookie、不混入活跃设备列表）供 `RequireBearerOnly` 路由使用并写入 `accounts.session.elevate` 审计 |
| `POST /api/v1/auth/magic-link/verify` | 匿名公开（校验同源 `Origin`） | 非幂等（单次核销）· `admission.Login` 限流 | 核销邮箱免密魔法链接 `token` 或应用内 6 位 `login` 邮件验证码 `{email, code}`，按请求终端模式签发 Cookie 或 Bearer 登录会话 |
| `GET /api/v1/auth/session` | `Optional`（匿名与已登录均可调用） | 只读 · `Cache-Control: no-store` | 探测当前请求凭据对应的认证态、主体标识与认证方式 |
| `POST /api/v1/auth/logout` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 吊销当前会话及关联刷新令牌家族（可选附带 `{refreshToken}` 请求体），浏览器端同步清除 `dokidoki_session` Cookie |
| `POST /api/v1/auth/logout-all` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 吊销当前账号全部活跃设备会话（可选 `keepCurrent=true` 保留本机） |
| `GET /api/v1/me/sessions` | `RequireSession` | 只读 · `Cache-Control: no-store` | 列出当前账号全部未过期的活跃设备会话、脱敏 IP、离线属地与信任标记 |
| `DELETE /api/v1/me/sessions/{sessionId}` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（重复吊销返回 `404`） | 按 `sessionId` 吊销本人名下的指定设备会话 |
| `PUT /api/v1/me/sessions/{sessionId}/trust` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 将本人名下的指定活跃设备会话标记为受信任设备 |
| `DELETE /api/v1/me/sessions/{sessionId}/trust` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 移除本人名下指定活跃会话的受信任设备标记 |
| `PATCH /api/v1/me/email` | `RequireSession`（非纪念态/非注销冻结；校验 `Origin`） | 非幂等 · `admission.Credentials` 限流 | 校验当前密码及新旧双邮箱验证码后更换绑定邮箱 |
| `PATCH /api/v1/me/password` | `RequireSession`（非纪念态/非注销冻结；校验 `Origin`） | 非幂等 · `admission.Credentials` + Argon2id 槽保护 | 校验旧密码与邮箱验证码后轮换密码，自动吊销除本机外的其余会话 |
| `POST /api/v1/auth/password-reset` | 匿名公开（校验同源 `Origin`） | 非幂等 · `admission.Credentials` + Argon2id 槽保护 | 凭 `forgot-password` 邮箱验证码重置密码并吊销该账号全部活跃会话 |
| `POST /api/v1/me/deactivation` | `RequireSession`（校验当前密码；Cookie 写校验 `Origin`） | 非幂等 · `Cache-Control: no-store` | 冻结账号进入 `7–30` 天注销冷静期，立即吊销全部会话并排期自动匿名化 |
| `POST /api/v1/auth/deactivation/cancel` | 匿名公开（校验同源 `Origin`） | 非幂等 · `admission.Login` 限流 | 在冷静期内凭账号密码撤销注销申请、恢复为 `active` 并签发新会话 |
| `POST /api/v1/admin/users` | `RequireBearerOnly` + `admin.accounts.moderate`（High-Sec Bearer） | 非幂等 · Argon2id 槽保护 · `Cache-Control: no-store` | 管理端直接开通新用户账号并初始化资料（支持初始角色配置与特权层级校验） |
| `GET /api/v1/admin/users/{uid}/restriction` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 读取目标账号的权威封控态（`active`/`muted`/`banned`）与生命周期快照 |
| `PUT /api/v1/admin/users/{uid}/restriction` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 按公开 `uid` 对目标账号施加限时或永久禁言（`muted`）或封禁（`banned`） |
| `DELETE /api/v1/admin/users/{uid}/restriction` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 按公开 `uid` 解除目标账号的禁言或封禁限制 |
| `POST /api/v1/admin/users/{uid}/password-reset` | `RequireBearerOnly` + `admin.accounts.moderate`（High-Sec Bearer） | 非幂等 · Argon2id 槽保护 · `Cache-Control: no-store` | 管理端强制重置目标账号密码并立即级联吊销全部会话、刷新令牌与个人访问令牌 |
| `GET /api/v1/admin/users/{uid}/sessions` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 查看目标账号当前全部活跃交互设备会话 |
| `DELETE /api/v1/admin/users/{uid}/sessions/{sessionId}` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 非幂等 · `Cache-Control: no-store` | 强制踢下线目标账号的指定设备会话 |
| `DELETE /api/v1/admin/users/{uid}/sessions` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 一键强制踢下线目标账号全部设备会话与刷新令牌家族 |
| `DELETE /api/v1/admin/users/{uid}/deactivation` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 管理端协助撤销冷静期内的账号注销申请并恢复为 `active` |
| `POST /api/v1/admin/users/{uid}/memorialize` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 将指定 `uid` 账号转为永久纪念保护状态并立即吊销全部活跃会话 |
| `DELETE /api/v1/admin/users/{uid}/memorialize` | `RequirePermission` + `admin.accounts.moderate`（Cookie 写校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 解除指定 `uid` 账号的纪念保护状态并恢复为 `active` |

## 能力详解与调用示例

### 注册准入策略、入站答题与账号注册编排

- **前置条件与多步调用时序**：
  1. 客户端先调用 `GET /api/v1/auth/registration-policy` 读取当前准入模式 `mode`：
     - `invite_only`（默认）：注册请求体须携带有效未核销的 `invitationCode`；
     - `quiz_pass`：先调用 `GET /api/v1/auth/entrance-quiz` 拉取随机题目，用户作答后调用 `POST /api/v1/auth/entrance-quiz/submit` 提交 `{"answers": {"<questionId>": <optionIndex>}}`；正确率达到 `80%`（`passed: true`）时获得有效期 `30` 分钟的单次 `quizPassToken`；
     - `open`：无需邀请码或答题通行证。
  2. 可选调用 `GET /api/v1/accounts/availability?email=alice@example.com` 预检邮箱占用状态。
  3. 调用 `domains.verification` 的 `POST /api/v1/verification/email-codes`（`purpose: "registration"`）向注册邮箱发送 6 位验证码。
  4. 调用 `POST /api/v1/auth/register` 提交注册。服务端严格禁止跨叶共享底层数据库事务，采用三步补偿 Saga 编排：先在 `domains.accounts` 所属库内原子写入账号、递增公开 `uid`、初始会话并核销邮箱/答题准入凭证；随后独立调用 `invitations.claim@1` 单叶 CAS 核销邀请码；最后调用 `profiles.seed@1` 初始化公开资料。若后两步任一失败，按逆序触发 `ReleaseClaim` 与 `RollbackRegistration` 补偿回滚；全部成功后通过 `Set-Cookie` 写入有效期 `30` 天的 `dokidoki_session` 会话 Cookie。
- **字段与配额约束**：
  - `password` 原始 UTF-8 字节长度上限为 `1024` 字节（超出返回 `422 accounts.password_too_long`，绝不静默截断）。
  - 管理端先调用 `GET /api/v1/admin/auth/entrance-quiz` 读取未打乱顺序且包含真实 `correctIndex` 与停用题的完整题库，再调用 `PUT /api/v1/admin/auth/entrance-quiz` 更新题库时，题目总数为 `1–100` 题，单题 `questionId` 唯一且不超过 `64` 字节，`prompt` 不超过 `500` 个 Unicode 字符，`options` 为 `2–10` 个非空选项（每项不超过 `300` 字符），`correctIndex` 须落在 `[0, len(options)-1]` 范围内。

请求示例（答题准入模式下提交注册）：

```http
POST /api/v1/auth/register HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "email": "alice@example.com",
  "verificationCode": "482910",
  "password": "correct-horse-battery-staple",
  "username": "alice_0721",
  "nickname": "Alice",
  "quizPassToken": "v8QmK2xL9pR4nT7wY1zC5bF3hJ6mN0qS8uV2xA4dG7k",
  "deviceFingerprint": "web-fp-91c4e2"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "accountId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "uid": 10042,
    "sessionId": "s_9f82c1a0b4d24e7f",
    "expiresAt": "2027-01-06T12:00:00Z"
  },
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

### 多标识登录、二步验证与魔法链接编排

- **统一标识寻址**：`POST /api/v1/auth/login` 的 `identifier` 字段同时接受三种格式（含 `@` 按邮箱解析、纯正整数按公开 `uid` 解析、其余非空白 `1–64` 字节按 `username` 解析）；未传 `identifier` 时回退读取 `email` 字段。账号不存在与密码错误固定走等时虚拟哈希比对后统一返回 `401 accounts.invalid_credentials`，防止枚举探测。
- **二步验证两阶段握手**：
  - 当账号已开启 `totp` 二步验证且首次请求未携带 `totpCode` 时，返回 `401 accounts.totp_required`；客户端弹出输入框后携带同一账号密码与 `totpCode`（支持 6 位动态码、6 位单次备用码或 24 位紧急恢复码）重发请求。
  - 当账号开启 `email` 二步验证且首次请求未携带 `verificationCode` 时，返回 `401 accounts.email_code_required`；客户端引导用户调用 `POST /api/v1/verification/email-codes`（`purpose: "login"`）获取 6 位邮件验证码后填入 `verificationCode` 完成登录。
- **免密登录双形态（URL 魔法链接与应用内 6 位邮件验证码）**：`POST /api/v1/auth/magic-link/verify` 支持两种互斥载荷：
  1. 浏览器链接核销：提交 `{"token": "<magic-link-token>"}`，单次核销 `POST /api/v1/auth/magic-link` 发送的链接令牌（`data.factor = "magic_link"`）；
  2. 应用内 6 位 OTP 免密核销：客户端先调用 `POST /api/v1/verification/email-codes`（`purpose: "login"`）发码，再提交 `{"email": "alice@example.com", "code": "123456"}` 经 `verification.proof@2` 单次核销建连（`data.factor = "email"`；验证码错误与邮箱未注册统一返回 `401 accounts.email_code_invalid` 防枚举）。
- **多端双模凭据下发、刷新令牌轮换与重放家族熔断**：
  - **浏览器默认模式（零回归）**：未显式声明原生平台或 `tokenDelivery: "bearer"` 时，`register`、`login`、`magic-link/verify`、`deactivation/cancel` 与 `passkeys/login/finish` 固定通过 `Set-Cookie` 下发 `30` 天 `HttpOnly; Secure; SameSite=Lax` 的 `dokidoki_session`，响应 JSON 不含任何明文令牌。
  - **原生/桌面 Bearer 双令牌模式**：当请求头 `X-Client-Platform`（忽略大小写）为 `android`、`desktop`、`ios` 或 `native`，或请求体传入 `"tokenDelivery": "bearer"`（传 `"cookie"` 或空串走默认模式，其他未知值返回 `422 accounts.invalid_input`）时，服务端**不发送 `Set-Cookie`**，改为签发 `30` 分钟短效非提权 `accessToken`（`user_sessions` 中 `sessionKind` 为常规交互态，`ResolveSessionDirect` / `RequireBearerOnly` 高危管理接口照常拒收）与 `90` 天单次轮换 `refreshToken`（`user_refresh_tokens` 仅持久化 SHA-256 `tokenHash`，绑定 `familyId` 与 `sessionId`），一并返回 `expiresAt` 与 `refreshExpiresAt`。
  - **无感轮换与重放家族熔断（`POST /api/v1/auth/refresh`）**：提交 `{"refreshToken": "...", "deviceFingerprint": "..."}` 原子标记旧刷新令牌 `consumedAt` 并签发同 `familyId` 下的新 `30` 分钟 `accessToken`（立即淘汰旧 `accessToken` 的 L1 缓存）与新 `90` 天 `refreshToken`。一旦任意一方重放**已被消费（`consumedAt != nil`）**的旧 `refreshToken`，服务端判定令牌泄露，立即原子吊销该 `familyId` 名下**全部**刷新令牌与关联活跃 `user_sessions`，写入 `accounts.refresh_token.replay_revoked` 审计并返回 `401 accounts.invalid_refresh_token`。
  - **全链路级联吊销**：`POST /api/v1/auth/logout`（支持 `Authorization: Bearer <accessToken>` 及可选 `{"refreshToken": "..."}` 请求体）、`DELETE /api/v1/me/sessions/{sessionId}`、`POST /api/v1/auth/logout-all`（`keepCurrent=true` 时仅保留本机会话家族）、修改密码、重置密码、自助注销、管理封禁、纪念化与角色降权均同步级联吊销对应的 `user_refresh_tokens` 家族。
- **异地/新设备告警与属地刷新**：登录签发会话时自动比对最近 `50` 条会话指纹与离线 GeoIP 省市记录；若检测到全新 `deviceFingerprint` 或新省市登录，异步触发安全告警邮件（最佳努力投递，不阻塞登录成功）并刷新用户主页活跃 IP 属地。

请求示例（携带 TOTP 动态码登录）：

```http
POST /api/v1/auth/login HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "identifier": "alice_0721",
  "password": "correct-horse-battery-staple",
  "totpCode": "739204",
  "deviceFingerprint": "web-fp-91c4e2"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "accountId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "uid": 10042,
    "sessionId": "s_3b18d7e4a9c0412e",
    "factor": "totp",
    "expiresAt": "2027-01-06T12:05:00Z"
  },
  "meta": {
    "requestId": "3b18d7e4a9c0412e8015a72c9f114d08"
  }
}
```

- **高敏二次提权与令牌隔离（`POST /api/v1/auth/elevate`）**：访问全站 `RequireBearerOnly` 路由（受控密钥检视、审计检索导出、RBAC 角色/权限写操作、宿主升级写操作与商业化/活动奖金结算）前，交互式会话提交当前 `password`（及账号已开启的 `totpCode` 或 `verificationCode`）获取有效期 `15` 分钟（`900` 秒）的独立短期 `bearerToken`（存储标记 `sessionKind: "elevated"`）。未设置密码的无密码管理员既可通过 `domains.passkeys` 的 `POST /api/v1/auth/passkeys/elevate/begin` 与 `/finish` 完成通行密钥二次提权，也可在请求体中省略 `password` 并提交 `totpCode` 或 6 位 `login` 邮件 `verificationCode` 提权（未提供任何无密码核验凭据时返回 `409 accounts.passwordless_step_up_required`）。常规 `30` 天登录会话令牌即使伪造放入 `Authorization: Bearer` 头亦会被 `ResolveSessionDirect` / `RequireBearerOnly` 拒绝；提权令牌不会覆盖浏览器 `dokidoki_session` Cookie，不混入 `GET /api/v1/me/sessions` 设备会话列表，且在全端登出、改密、封禁、纪念化、注销或 RBAC 降权时自动连带吊销。

### 设备会话管理、邮箱换绑与密码轮换

- **多设备会话查看、信任与踢下线**：
  - `GET /api/v1/me/sessions` 返回当前账号全部活跃会话，其中 `current: true` 标识当前请求所属设备，`maskedIp` 为掩码脱敏后的客户端地址。
  - `PUT /api/v1/me/sessions/{sessionId}/trust` 与 `DELETE /api/v1/me/sessions/{sessionId}/trust` 切换本人指定会话的信任状态；`DELETE /api/v1/me/sessions/{sessionId}` 立即吊销目标会话（若吊销当前会话则同步清空浏览器 Cookie）。
  - `POST /api/v1/auth/logout-all?keepCurrent=true` 一键踢出除当前设备外的全部其他终端，并通过被动槽 `accounts.credential-revocation@1` 永久吊销该账号全部个人访问令牌。
- **邮箱换绑与密码变更时序**：
  - `PATCH /api/v1/me/email` 的 `oldVerificationCode` 按当前账号二步验证方式校验：未启用或启用邮件 2FA 时先调用 `POST /api/v1/me/2fa/email-codes`（`purpose: "update-email"`）向原绑定邮箱发码，已启用 TOTP 时直接填当前 6 位 TOTP 动态码；`newVerificationCode` 则固定通过公开接口 `POST /api/v1/verification/email-codes`（`purpose: "update-email"`）向新邮箱发码，连同当前 `password` 一并提交。
  - `PATCH /api/v1/me/password` 的 `verificationCode` 在未启用或启用邮件 2FA 时先调用 `POST /api/v1/me/2fa/email-codes`（`purpose: "update-password"`）获取 6 位验证码（已启用 TOTP 时填 6 位 TOTP 动态码）；修改成功后保留当前 `sessionId`，自动吊销其余全部历史会话并永久吊销全部个人访问令牌。
  - `POST /api/v1/auth/password-reset` 面向忘记密码场景，先调用 `POST /api/v1/verification/email-codes`（`purpose: "forgot-password"`），核验通过后轮换密码并吊销该账号名下所有活跃会话与个人访问令牌。

### 冷静期注销、纪念账号保护与管理端禁言封禁

- **冷静期注销与恢复（`deactivating`）**：
  - 调用 `POST /api/v1/me/deactivation` 提交当前 `password` 与可选 `coolingOffDays`（取值范围 `7–30` 天，省略或传 `0` 时默认 `14` 天）。成功后账号生命周期转为 `deactivating`，**所有活跃会话当场全部吊销并清除当前 Cookie**，同时入队延迟匿名化任务。
  - 冷静期届满前，用户既可调用专用的 `POST /api/v1/auth/deactivation/cancel` 凭账号密码恢复并直接建连新会话，也可在 `POST /api/v1/auth/login` 或 `POST /api/v1/auth/magic-link/verify` 请求体中显式传入 `"cancelDeactivation": true` 在登录同时原子撤销注销排期。
  - 冷静期届满后，后台工作协程执行跨叶清理钩子并对身份字段做不可逆匿名化擦除，原账号不可再恢复。
- **管理端封禁禁言与纪念保护**：
  - `PUT /api/v1/admin/users/{uid}/restriction`（路径 `{uid}` 为正整数公开 `uid`）支持 `state: "muted"`（禁止发表互动但保留会话登录）与 `state: "banned"`（禁止登录，若不传 `until` 与 `durationSeconds` 则为永久封禁；`reason` 上限 `300` 个 Unicode 字符）。
  - 个人访问令牌通过 `accounts.restrictions@1` 的 `LookupAccessState` 逐次读取当前 UID、禁言、封禁与生命周期，同时订阅 `accounts.credential-revocation@1`：永久封禁立即永久吊销全部 PAT；限时封禁依据热配置 `pats.tempBanPolicy` 执行暂停（默认 `suspend`，解封后恢复）或立即吊销（`revoke`）。
  - `POST /api/v1/admin/users/{uid}/memorialize` 将账号永久锁定为 `memorialized` 状态、立即吊销全部活跃会话并设置空间留言策略 `commentPolicy`（`closed` 默认、`followers_only`、`open`）。处于纪念态的账号拒绝一切登录、密码重置、资料篡改或注销请求。
- **底层通用机制与 `accounts` 运行时防自锁策略解耦**：
  - 存储层状态迁移与角色绑定保持通用同构，上层安全护栏由动态配置命名空间 `accounts`（全部支持 `HotReload: true` 并默认启用，对外提供窄守护端口 `accounts.governance-guard@1` 与控制台快照读取端点 `GET /api/v1/admin/auth/governance-policy`）驱动：
    - `preventSelfLockout`（默认 `true`）：禁止操作员对当前登录本人执行纪念化、封禁、禁言、拔除管理角色、能力限制、扣减信用分或清空资料；
    - `minActiveSuperAdmins`（`0..10`，默认 `1`）：拒绝任何使正常活跃（未封禁、未纪念化、未处于注销冻结）的 `super_admin` 数量低于水位的纪念化、封禁、角色剥夺或自助注销；
    - `protectSystemRoles`（默认 `true`）：保护内置系统角色（`super_admin`、`admin`、`user`）不被删除；
    - `enforcePrivilegeHierarchy`（默认 `true`）：非 `super_admin` 禁止对 `super_admin` 执行封控、纪念化或资料改清，亦禁止授予或剥夺 `super_admin` 角色；
    - `adminTargetActionPolicy`（默认 `"require_role_unassign"`，可选 `"allow_super_admin_direct"`）：默认要求先在 RBAC 卸除目标管理角色后方可对其执行纪念化、封禁、能力封控或资料清空；
    - `requireMemorialReason`（默认 `true`）：设为纪念账号时强制要求填写非空 `reason`。
  - 当因离线策略放宽或数据库误改导致全部超管被纪念化或封禁锁死时，宿主机运维命令 `dokidoki-ops account`（单元 `domains.accounts.ops`）支持离线调用底层通用存储机制执行 `inspect` 巡检与 `recover` 破冰恢复，并落盘 `accounts.ops.break_glass` 审计记录。

请求示例（申请 14 天冷静期注销）：

```http
POST /api/v1/me/deactivation HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "password": "correct-horse-battery-staple",
  "coolingOffDays": 14
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "accountId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "uid": 10042,
    "lifecycleState": "deactivating",
    "deactivationRequestedAt": "2026-12-07T12:00:00Z",
    "coolingOffDays": 14,
    "scheduledDeletionAt": "2026-12-21T12:00:00Z"
  },
  "meta": {
    "requestId": "7e110c4a2b884d309c17e5a04d21b609"
  }
}
```

## 错误示范与排障

### 冷静期冻结中的账号未携带恢复确认直接登录

- **错误写法**：账号已提交注销申请处于冷静期内，客户端调用 `POST /api/v1/auth/login` 时未传 `cancelDeactivation: true`：
  ```http
  POST /api/v1/auth/login HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "identifier": "alice@example.com",
    "password": "correct-horse-battery-staple"
  }
  ```
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "accounts.account_deactivating",
      "message": "This account is currently frozen pending deactivation.",
      "requestId": "5a90c2e14f88412cb9021d7e3c4410a2"
    }
  }
  ```
- **原因与正确写法**：为避免用户在不知情状态下误触登录导致注销排期被静默取消，服务端默认拦截冻结期登录。前端捕获 `accounts.account_deactivating` 后应弹窗提示用户“账号正处于注销冷静期，是否撤销注销并继续登录？”，用户确认后携带 `"cancelDeactivation": true` 重试登录，或调用 `POST /api/v1/auth/deactivation/cancel`（注意：对并未处于冷静期的正常账号调用 `POST /api/v1/auth/deactivation/cancel` 会返回 `409 accounts.not_deactivating`）。

### 平台处于 `quiz_pass` 或 `invite_only` 模式时跳过前置准入凭证直接注册

- **错误写法**：未先读取 `GET /api/v1/auth/registration-policy`，在 `quiz_pass` 模式下漏传 `quizPassToken`（或复用已被核销/过期的通行证）：
  ```http
  POST /api/v1/auth/register HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "email": "bob@example.com",
    "verificationCode": "193847",
    "password": "correct-horse-battery-staple",
    "username": "bob_2026"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "accounts.quiz_pass_unavailable",
      "message": "The entrance quiz pass is invalid, expired, or has already been used.",
      "requestId": "8c14d9f20a334e6bb1084a92f7e03c15"
    }
  }
  ```
- **原因与正确写法**：`quizPassToken` 为单次有效且仅保留 `30` 分钟；`invite_only` 模式下则强制核验 `invitationCode`（缺失或已耗尽返回 `422 accounts.invitation_unavailable`）。注册页初始化时须先查询准入策略并按当前 `mode` 动态渲染邀请码输入框或入站测验步骤。

### 管理端接口误传内部 `accountId`（UUID）替代路径 `{uid}`

- **错误写法**：调用 `PUT /api/v1/admin/users/0194a1b0-7c42-7000-8a10-3d2e1f004b12/restriction` 传入 UUID 字符串。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "accounts.invalid_input",
      "message": "The submitted account information is invalid.",
      "requestId": "1d40a8b72c914f3ea6120b88d3c90e44"
    }
  }
  ```
- **原因与正确写法**：`/api/v1/admin/users/{uid}/restriction` 与 `/api/v1/admin/users/{uid}/memorialize` 的路径参数 `{uid}` 均只接受正整数公开 `uid`（如 `10042`），且调用者会话必须具备 `admin.accounts.moderate` 权限码。

### 默认防自锁策略启用时对本人或未解职管理员直接执行纪念化/封禁

- **错误写法**：管理员（`uid=1`）在默认 `accounts.preventSelfLockout=true` 下调用 `POST /api/v1/admin/users/1/memorialize` 将本人设为纪念账号，或对另一名仍持有 `admin` 角色的账号直接执行封禁：
  ```http
  POST /api/v1/admin/users/1/memorialize HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "reason": "操作测试",
    "commentPolicy": "closed"
  }
  ```
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "accounts.self_action_forbidden",
      "message": "Active safety policy prevents executing this disabling action on your own account.",
      "requestId": "6e18b4a02d914f0aa823c9d17b30e411"
    }
  }
  ```
- **原因与正确写法**：默认运行时安全策略拦截自我失能、唯一活跃 `super_admin` 灭失（`accounts.last_super_admin_protected`）及对未卸除管理角色目标的直接处置（`accounts.admin_role_unassign_required`）。管理台初始化时应读取 `GET /api/v1/admin/auth/governance-policy` 联动前置禁用与引导提示；处置其他管理员前须先在 `domains.rbac` 移除其管理角色（或将 `accounts.adminTargetActionPolicy` 调整为 `allow_super_admin_direct`）。

### 重放已轮换消费的旧 `refreshToken` 触发整族会话熔断

- **错误写法**：原生或桌面客户端并发发起两次刷新请求且未加单飞互斥锁（Single-Flight Mutex），或旧 `refreshToken` 失窃后被二次提交至 `POST /api/v1/auth/refresh`：
  ```http
  POST /api/v1/auth/refresh HTTP/1.1
  Content-Type: application/json

  {
    "refreshToken": "<already-consumed-refresh-token>"
  }
  ```
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "accounts.invalid_refresh_token",
      "message": "The refresh token is invalid, expired, or has been revoked.",
      "requestId": "3c71e9a40b224f1994e18d72a1c50b88"
    }
  }
  ```
- **原因与正确写法**：刷新令牌严格单次有效。服务端检测到 `consumedAt` 非空的令牌被重放时，会当场吊销整个 `familyId` 下的最新 `accessToken` 与最新 `refreshToken` 并记录 `accounts.refresh_token.replay_revoked` 安全审计。客户端 SDK 必须在本地使用单飞锁串行化刷新操作，并在收到 `401 accounts.invalid_refresh_token` 时清空本地凭据引导用户重新登录。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `accounts.self_action_forbidden` | `409` | `accounts.preventSelfLockout` 开启时，操作员对当前登录本人执行纪念化、封禁或禁言 | 禁用对当前登录账号自身的封控/纪念化按钮并提示改由其他管理员操作 |
| `accounts.last_super_admin_protected` | `409` | 对超管执行纪念化、封禁或自助注销将导致正常活跃 `super_admin` 数量跌破 `accounts.minActiveSuperAdmins` | 提示先为另一名活跃账号授予 `super_admin` 后再操作 |
| `accounts.privilege_hierarchy_denied` | `403` | `accounts.enforcePrivilegeHierarchy` 开启时，非 `super_admin` 尝试封控或纪念化高阶管理员 | 提示当前账号层级不足，须由 `super_admin` 执行 |
| `accounts.admin_role_unassign_required` | `409` | `accounts.adminTargetActionPolicy` 为 `require_role_unassign` 时，直接纪念化或封禁仍持有管理角色的目标 | 引导操作员先前往 RBAC 角色页签移除目标的管理角色 |
| `accounts.memorial_reason_required` | `422` | `accounts.requireMemorialReason` 开启时，`POST /api/v1/admin/users/{uid}/memorialize` 未填写非空 `reason` | 高亮纪念化核验原因输入框并要求填写后提交 |
| `accounts.invalid_input` | `422` | 必填字段缺失、邮箱/用户名/标识格式非法、验证码长度不符、`coolingOffDays` 超出 `[7, 30]`、题库或处罚参数越界 | 按字段约束高亮校验表单输入后重提 |
| `accounts.password_too_long` | `422` | 提交的密码原始长度超过 `1024` 字节（`params.maxBytes` 回传上限） | 提示用户缩短密码至 1024 字节以内 |
| `accounts.origin_denied` | `403` | 认证、注册或凭据变更写请求未通过同源 `Origin` 准入策略校验 | 确保浏览器端携带受信任站点 `Origin` 请求头 |
| `accounts.rate_limited` | `429` | 注册、登录、邮箱查重或凭据变更触发频控，或 Argon2id 哈希并发槽满载（附 `Retry-After` 头） | 读取 `Retry-After` 秒数倒计时退避，避免立即重放 |
| `accounts.invitation_unavailable` | `422` | `invite_only` 注册模式下未传邀请码、邀请码不存在或已被耗尽 | 提示更换有效邀请码 |
| `accounts.quiz_pass_unavailable` | `422` | `quiz_pass` 注册模式下未传 `quizPassToken`、通行证已超过 30 分钟有效期或已被消费 | 引导用户重新完成入站答题获取新通行证 |
| `accounts.email_taken` | `409` | 注册或管理员创建账号提交的邮箱地址已被现有账号绑定 | 引导用户直接登录、找回密码或更换邮箱 |
| `accounts.username_taken` | `409` | 管理员创建账号提交的用户名已被现有账号占用 | 提示更换可用用户名并重试 |
| `accounts.already_initialized` | `409` | 站点已存在账号后重复调用 `POST /api/v1/auth/setup` 首次初始化接口 | 跳转到常规登录页，使用既有管理员账号登录 |
| `accounts.verification_failed` | `422` | 注册、改邮箱、改密码或重置密码提交的验证码错误、`purpose` 不匹配或已过期 | 提示重新获取对应 `purpose` 的 6 位验证码 |
| `accounts.invalid_credentials` | `401` | 登录或撤销注销提交的账号标识不存在、已匿名化或密码不匹配 | 提示账号或密码错误，提供忘记密码与魔法链接入口 |
| `accounts.totp_required` | `401` | 目标账号已开启 TOTP 二步验证，但本次登录未携带 `totpCode` | 切换到二步验证步骤，收集 6 位动态码、6 位备用码或 24 位恢复码后重提 |
| `accounts.totp_invalid` | `401` | 登录提交的 `totpCode` 动态码、备用码或恢复码校验失败 | 提示检查设备系统时间同步或改用备用码/紧急恢复码 |
| `accounts.email_code_required` | `401` | 目标账号已开启邮件二步验证，但本次登录或提权未携带 `verificationCode` | 引导发送 `purpose="login"` 邮件验证码并补充提交 |
| `accounts.email_code_invalid` | `401` | 登录或提权二步验证的 `verificationCode` 非 6 位或校验未通过 | 提示核对或重新发送登录邮件验证码 |
| `accounts.passwordless_step_up_required` | `409` | 未设置密码的无密码账号调用 `POST /api/v1/auth/elevate` 时未提供 `totpCode` 或 `verificationCode` | 引导使用通行密钥提权接口 `/api/v1/auth/passkeys/elevate/begin` 或先发送邮件/TOTP 验证码提权 |
| `accounts.magic_link_invalid` | `401` | 魔法登录链接 `token` 不存在、已超过 15 分钟有效期或已被单次消费 | 引导用户重新发起免密登录邮件申请 |
| `accounts.invalid_refresh_token` | `401` | `POST /api/v1/auth/refresh` 提交的 `refreshToken` 不存在、已过期、已被吊销，或因重放已消费令牌触发整族熔断 | 清空客户端本地 `accessToken`/`refreshToken` 并引导用户重新登录 |
| `accounts.account_banned` | `403` | 账号处于永久封禁状态，禁止建立登录会话 | 展示封禁提示与申诉联系渠道 |
| `accounts.account_banned_until` | `403` | 账号处于限时封禁状态（`params.until` 返回解封 RFC3339 时间戳） | 向用户展示具体解封时间 |
| `accounts.account_memorialized` | `403` | 账号处于永久纪念保护态，拒绝登录、改密、改邮箱或申请注销 | 提示该账号已转为纪念保护状态，不可登录或变更 |
| `accounts.account_deactivating` | `403` | 账号正处于注销冷静期冻结态，禁止改密/改邮箱，且登录未显式传 `cancelDeactivation: true` | 询问用户是否撤销注销，确认后携带 `cancelDeactivation: true` 重登 |
| `accounts.already_deactivating` | `409` | 当前账号已有进行中的冷静期注销申请，重复调用 `POST /api/v1/me/deactivation` | 刷新账号状态页展示既有计划清理时间 |
| `accounts.not_deactivating` | `409` | 对未处于注销冷静期（或冷静期已过）的账号调用 `POST /api/v1/auth/deactivation/cancel` | 直接跳转常规登录流程 |
| `accounts.email_unchanged` | `422` | `PATCH /api/v1/me/email` 的 `newEmail` 与 `oldEmail` 忽略大小写后相同 | 提示输入不同于当前绑定邮箱的新地址 |
| `accounts.old_email_mismatch` | `422` | `PATCH /api/v1/me/email` 提交的 `oldEmail` 与当前登录账号实际绑定邮箱不一致 | 提示核对当前账号原绑定邮箱 |
| `accounts.old_password_invalid` | `401` | 改邮箱、改密码或申请注销时提交的当前密码不正确 | 提示重新输入当前密码 |
| `accounts.account_not_found` | `404` | 管理端处罚或纪念态接口指定的目标 `{uid}` 不存在 | 核对目标公开 `uid` 并刷新管理列表 |
| `accounts.session_not_found` | `404` | 待吊销或调整信任状态的 `{sessionId}` 不存在、已过期或不属于当前账号 | 刷新 `GET /api/v1/me/sessions` 设备会话列表 |
| `accounts.service_unavailable` | `503` | 存储层、事务或下游验证服务暂时不可用 | 保留当前界面状态并提示稍后重试 |
