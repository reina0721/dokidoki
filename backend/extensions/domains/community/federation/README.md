# 联邦宇宙与去中心化身份桥接（`domains.federation`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供默认关闭、按实例与用户双重显式开启（Opt-In）的 ActivityPub 联邦协议桥接（WebFinger 发现、Person Actor、带 RSA-SHA256 HTTP Signature 验签与出站签名的 Inbox/Outbox、实例级域名封禁策略）以及 AT Protocol `did:web` 去中心化身份解析，出站通信全部经由防 SSRF 客户端 `outboundhttp.safe-client@1` 与异步队列 `jobs.enqueuer@1` 执行。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /.well-known/webfinger` | `Optional`（联邦开启时公开可查） | 只读 · `application/jrd+json` | 按 RFC 7033 解析 `resource=acct:<handle>@<instanceDomain>` 为 WebFinger JRD 文档 |
| `GET /.well-known/atproto-did` | `Optional`（需同时开启联邦与 ATProto） | 只读 · `text/plain` | 返回实例级或 `?handle=` 指定用户的 `did:web` 纯文本标识符 |
| `GET /xrpc/com.atproto.identity.resolveHandle` | `Optional`（需同时开启联邦与 ATProto） | 只读 · 原生 XRPC JSON | 按 `?handle=` 将已开通本地联邦句柄解析为 `{"did": "did:web:..."}` |
| `GET /api/v1/federation/actors/{handle}` | `Optional`（仅暴露 `enabled: true` 的用户） | 只读 · `application/activity+json` | 返回本地联邦用户的 ActivityPub `Person` JSON-LD 文档与 RSA 公钥 |
| `GET /api/v1/federation/actors/{handle}/outbox` | `Optional`（联邦公开集合） | 只读 · `application/activity+json` | 返回本地用户最近发布的 ActivityPub `OrderedCollection` 发件箱活动 |
| `GET /api/v1/federation/actors/{handle}/followers` | `Optional`（联邦公开集合） | 只读 · `application/activity+json` | 返回关注该本地用户的远端联邦 Actor `OrderedCollection` 集合 |
| `GET /api/v1/federation/actors/{handle}/following` | `Optional`（联邦公开集合） | 只读 · `application/activity+json` | 返回本地用户的 ActivityPub `OrderedCollection` 关注集合 |
| `POST /api/v1/federation/actors/{handle}/inbox` | 远端实例 RSA-SHA256 `Signature` + `Digest` 验签 + 域名策略守卫 | 按本地句柄、远端 Actor 与活动 `id` 去重 · `Interaction` 来源限流 · 请求体上限 `maxInboxBodyBytes` | 接收远端实例投递的 ActivityPub 活动（成功返回 `202 Accepted`） |
| `GET /api/v1/me/federation` | `RequireActiveSession` | 只读 · `Cache-Control: no-store` | 查询当前登录用户的联邦开通状态、句柄、Actor URI、DID 与公钥（不暴露私钥） |
| `PUT /api/v1/me/federation` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等设定 · `admission.Interaction` 限流 | 开通、更新或停用当前账号的联邦身份（首次开通自动生成 RSA-2048 密钥对） |
| `POST /api/v1/me/federation/activities` | `RequireActiveSession`（需当前账号已开启联邦） | 非幂等 · `admission.Interaction` 限流 | 发布一条联邦 `Create`/`Note` 动态至本地发件箱并向远端关注者异步签名投递 |
| `GET /api/v1/admin/federation/domains` | `RequirePermission("admin.federation.manage")` | 只读 · `Cache-Control: no-store` | 列出实例级远端联邦域名访问控制策略 |
| `PUT /api/v1/admin/federation/domains/{domain}` | `RequirePermission("admin.federation.manage")` | 幂等覆盖 · 记录持久审计事件 | 对指定远端域名设置 `allow`、`silence` 或 `block`（断联封禁）策略 |
| `DELETE /api/v1/admin/federation/domains/{domain}` | `RequirePermission("admin.federation.manage")` | 非幂等（不存在返回 `404`）· 记录持久审计事件 | 移除针对指定远端域名的自定义联邦策略覆盖 |
| `GET /api/v1/admin/federation/actors` | `RequirePermission("admin.federation.manage")` | 只读 · `Cache-Control: no-store` | 分页检视站内已开通联邦身份的本地 Actor 清单、关注数与发件数（永不暴露私钥） |
| `POST /api/v1/admin/federation/actors/{handle}/disable` | `RequirePermission("admin.federation.manage")` | 幂等 · 记录持久审计事件 | 强制停用违规本地联邦账号的对外 ActivityPub/ATProto 暴露 |

## 能力详解与调用示例

### 双重显式开启（Opt-In）、Actor 发现与 ATProto DID 解析

- **实例级与账号级双开关**：
  动态配置命名空间 `federation` 默认 `enabled: false`（零外部暴露）。仅当站点管理员在 `runtimecfg` 开启 `enabled: true` 并配置 `instanceDomain`（如 `dokidoki.example`）后，用户才能通过 `PUT /api/v1/me/federation` 认领本地唯一 `handle`（匹配 `^[a-zA-Z0-9][a-zA-Z0-9_.-]{1,39}$`，统一转小写）。首次开通自动生成 RSA-2048 密钥对（私钥仅用于服务端出站签名，永不在任何 API 或个人数据导出中返回）及 `did:web:<instanceDomain>:users:<handle>` 标识符。
- **跨协议发现格式差异**：
  为了与 Mastodon、Misskey、Bluesky 等外部协议栈原生互通，协议发现与 ActivityPub 端点**直接返回对应 RFC / W3C 规范的顶层载荷**，不包裹 DokiDoki 站内 `{"data": ...}` 信封；而 `/api/v1/me/federation*` 与 `/api/v1/admin/federation/*` 站内管理接口仍遵循标准 `{"data": ...}` 信封：
  - `GET /.well-known/webfinger?resource=acct:reina@dokidoki.example` 返回 `application/jrd+json`，其中 `links` 包含指向 `https://dokidoki.example/api/v1/federation/actors/reina` 的 `self`（`application/activity+json`）链接；
  - 当 `atprotoEnabled: true` 时，`GET /.well-known/atproto-did?handle=reina.dokidoki.example` 返回纯文本 `did:web:dokidoki.example:users:reina`，`GET /xrpc/com.atproto.identity.resolveHandle?handle=reina.dokidoki.example` 返回 `{"did": "did:web:dokidoki.example:users:reina"}`。

请求与响应示例（用户开通联邦身份并发布联邦动态）：

```http
PUT /api/v1/me/federation HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "enabled": true,
  "handle": "reina",
  "displayName": "Reina",
  "summary": "Animation & soundtrack creator"
}
```

```http
POST /api/v1/me/federation/activities HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "content": "新曲 PV 已在 DokiDoki 发布！",
  "summary": "新曲更新"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "activityId": "https://dokidoki.example/api/v1/federation/actors/reina/activities/0194a1f0-2233-7000-8a11-ccddeeff0011",
    "objectId": "https://dokidoki.example/api/v1/federation/actors/reina/notes/0194a1f0-2233-7000-8a11-ccddeeff0011",
    "type": "Create",
    "queuedDeliveries": 18,
    "createdAt": 1796645000000
  }
}
```

### ActivityPub HTTP Signature 入站验签与出站投递

入站请求先按来源执行 `admission.Interaction` 准入检查，随后查询本地句柄。不存在或已停用的 Actor 返回 `404 federation.not_found`，不会触发远端请求。请求体超过 `maxInboxBodyBytes`（默认 256 KiB，上限 4 MiB）返回 `413 federation.payload_too_large`。

`requireHTTPSignature` 默认开启。`Follow` 与 `Undo` 始终需要验签，其他活动仅在关闭该开关且未提供签名时可免签。签名使用 `Signature` 或 `Authorization: Signature …`，两种凭据互斥。RSA-SHA256 签名覆盖 `(request-target)`、`host`、`date` 和 `digest`，`Host` 与实例域名一致，`Date` 与服务端时差不超过 5 分钟，`Digest` 为原始请求体的 `SHA-256=<base64>`。

远端 `actor` 是不含用户信息与片段的 HTTPS URI。`keyId` 由该 URI 和非空片段组成，最长 2048 字节。每次验签先检查域名策略。出站客户端读取的 Actor 文档最多 256 KiB，终址、文档 `id`、`publicKey.owner` 均与活动 `actor` 一致，`publicKey.id` 与 `keyId` 一致。公钥为 2048 至 8192 位 RSA，`inbox` 为同源 HTTPS 地址。启用 `hotcache` 时，公钥与收件地址按 `keyId` 合并加载并缓存 1 分钟，上限 512 条、2 MiB。更换密钥时使用新片段可立即避开旧缓存。

`id` 和 `actor` 各不超过 1024 字节。每个活动须有稳定的非空 `id`。本地句柄、远端 Actor 和活动 ID 共同标识一份收件记录，同一活动可发往多个本地用户。收件记录与关注关系在一个事务中提交。

- `Follow.object` 指向本地 Actor。服务端向远端 Actor 文档中的 `inbox` 投递签名 `Accept`。入队失败返回 `503 federation.unavailable`，以原活动 ID 和新签名重投会继续入队，同一关注使用固定的 `Accept` ID。
- `Undo.object` 是原 `Follow` 对象，含原活动 `id`、`type: "Follow"`、相同的 `actor` 与本地目标 `object`。迟到的撤销不会移除更新的关注。
- `Create`、`Delete`、`Like` 和 `Announce` 仅保存收件记录，不变更站内内容。成功或重复投递返回 `202 Accepted`。

- **出站异步投递与实例域名治理**：
  用户调用 `POST /api/v1/me/federation/activities`（`content` `1–5000` 字符，可选剧透折叠标题 `summary <= 500` 字符及回复目标 `inReplyTo`）后，系统为每位处于允许域名的关注者派发 `federation.deliver-activity` 任务，附加 `Date`、`Host`、`Digest` 与 `Signature` 头异步投递。管理员可通过 `PUT /api/v1/admin/federation/domains/{domain}` 动态设定远端域名为 `block`（双向阻断入站验签与出站投递）、`silence`（允许协议互通但标记静默降权）或 `allow`；拒绝规则始终优先于放行规则。

## 错误示范与排障

### 账号尚未开启联邦即调用发布动态接口

- **错误写法**：实例虽已启用联邦，但当前用户未先通过 `PUT /api/v1/me/federation` 设定 `enabled: true` 与 `handle`，直接请求 `POST /api/v1/me/federation/activities`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "federation.actor_not_opted_in",
      "message": "Enable federation on your account before publishing federated activities.",
      "requestId": "3a81e2c40f924b119d047e12c5a91b22"
    }
  }
  ```
- **原因与正确写法**：联邦桥接遵循逐账号显式授权原则。前端应先读取 `GET /api/v1/me/federation` 检查 `data.enabled`，未开启时引导用户先设置联邦句柄并启用。

### 入站 Inbox 请求漏传 `Digest` 头或签名密钥域名与 `actor` 域名不一致

- **错误写法**：远端联调脚本向 `POST /api/v1/federation/actors/reina/inbox` 投递 `Follow` 活动时未计算 `Digest: SHA-256=...` 请求头，或使用 `alpha.example` 的密钥签名声称 `"actor": "https://beta.example/users/alice"` 的消息体。
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "federation.invalid_signature",
      "message": "Inbound ActivityPub HTTP Signature verification failed.",
      "requestId": "9c20b7d14e384a628f113d90a4e72c55"
    }
  }
  ```
- **原因与正确写法**：验签器同时校验 `Digest` 与 `Signature`（算法 `rsa-sha256`），签名密钥归属按完整 Actor URI 校验。同一主机上的其他账号也无法代签。

### WebFinger 查询参数缺少 `acct:` 前缀

- **错误写法**：请求 `GET /.well-known/webfinger?resource=reina@dokidoki.example`（漏写 `acct:` URI 方案前缀）。
- **错误响应（`400 Bad Request`）**：
  ```json
  {
    "error": {
      "code": "federation.invalid_input",
      "message": "Invalid federation request payload or parameters.",
      "requestId": "1e54c9a02b714d38a6019f33e2b14d08"
    }
  }
  ```
- **原因与正确写法**：按 RFC 7033 规范，`resource` 参数必须以 `acct:` 开头且域名与当前实例 `instanceDomain` 匹配，例如 `GET /.well-known/webfinger?resource=acct%3Areina%40dokidoki.example`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `federation.invalid_input` | `400` / `422` | 请求体为空/JSON 损坏/含未知字段、WebFinger 缺少 `acct:` 前缀、ATProto 缺少 `handle` 参数（`400`）；`handle` 或 `{domain}` 格式不合法、动态正文超 5000 字符、摘要或原因超 500 字符、入站 `id` 为空或过长、`actor` 非合法 HTTPS URI、关注目标错误、撤销对象不完整、域名策略 `action` 非法（`422`） | 按契约正则与长度边界校验输入参数 |
| `federation.unsupported_activity` | `422` | 入站 Inbox 活动的 `type` 不属于 `Follow`、`Undo`、`Create`、`Delete`、`Like`、`Announce` 之一 | 仅投递受支持的 ActivityStreams 活动类型 |
| `federation.invalid_signature` | `401` | 入站 Inbox 请求缺少 `Signature` 或 `Digest` 头、摘要不匹配、拉取远端公钥失败、签名覆盖不全、时差超过 5 分钟、RSA-SHA256 验签失败或密钥归属不匹配 | 核对 HTTP Signature 签名头列表、系统时钟与远端 Actor 公钥文档 |
| `federation.domain_blocked` | `403` | 远端实例域名命中 `blockedDomains`、管理策略设为 `block` 或未列入非空的 `allowedDomains` 白名单 | 属于实例级断联防护策略拦截，无需客户端重试 |
| `federation.actor_not_opted_in` | `403` | 当前用户尚未开通或已停用个人联邦身份时尝试发布联邦动态 | 先调用 `PUT /api/v1/me/federation` 启用联邦身份 |
| `federation.not_found` | `404` | 目标联邦 `handle` 不存在、未启用联邦、WebFinger 域名不匹配本实例，或待删除的域名策略记录不存在 | 确认用户句柄与实例域名是否正确，或该用户是否已开启联邦 |
| `federation.atproto_disabled` | `404` | 实例虽开启了联邦，但 `atprotoEnabled` 配置仍为 `false` 时访问 ATProto DID 或 XRPC 接口 | 需实例管理员开启 `atprotoEnabled` 后方可使用 ATProto 身份解析 |
| `federation.handle_taken` | `409` | `PUT /api/v1/me/federation` 请求的 `handle` 已被站内其他账号占用 | 提示用户更换其他未被占用的联邦句柄 |
| `federation.payload_too_large` | `413` | 入站 ActivityPub Inbox 请求体字节数超过 `maxInboxBodyBytes`（默认 256 KiB） | 缩减入站活动载荷体积或由管理员按需调高上限 |
| `federation.rate_limited` | `429` | 入站请求触发来源频控，或联邦设置更新、动态发布触发账号级 `Interaction` 频控（附 `Retry-After` 头） | 读取 `Retry-After` 秒数延迟重试 |
| `federation.disabled` | `503` | 实例动态配置中联邦总开关 `enabled` 处于默认关闭状态（`false`） | 在前端隐藏联邦设置面板，或由实例管理员在动态配置中启用联邦 |
| `federation.unavailable` | `503` | 联邦存储层、引擎、密钥生成或签名回执入队暂时不可用 | 保留输入内容并提示稍后重试 |
