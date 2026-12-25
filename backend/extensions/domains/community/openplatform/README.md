# 开放平台与内容聚合（`domains.openplatform`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供创作者与同好圈的防 SSRF HMAC-SHA256 签名 Webhook 订阅与指数退避投递、官方机器人斜杠命令网关，以及跨用户、合集、同好圈与标签的 RSS 2.0 / Atom 1.0 / JSON Feed 1.1 标准聚合源（通过 `outboundhttp.safe-client@1`、`syndication.sources@1`、`videos.cards@1` 与 `profiles.cards@1` 协作）。

## 接口与鉴权

创作者与圈子 Webhook 接口接受带 `webhooks:manage` 范围的 PAT。账号封禁、禁言和圈内权限检查同样适用。机器人、后台和聚合源接口不接受该凭据。

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/webhooks` | `RequireActiveSession` | 只读 · `Cache-Control: no-store` | 查询当前登录创作者名下的 Webhook 订阅列表（不含签名密钥） |
| `POST /api/v1/me/webhooks` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 创建创作者公网 HTTPS Webhook 并一次性返回 `whsec_*` 签名密钥 |
| `PATCH /api/v1/me/webhooks/{webhookId}` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等局部更新 · `admission.Interaction` 限流 | 修改创作者 Webhook 的名称、回调地址、事件列表或启用状态 |
| `DELETE /api/v1/me/webhooks/{webhookId}` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等（不存在返回 `404`）· `admission.Interaction` 限流 | 删除创作者名下的指定 Webhook 及其投递日志 |
| `POST /api/v1/me/webhooks/{webhookId}/test` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 向创作者 Webhook 触发一次带签名的 `ping` 连通性测试投递 |
| `GET /api/v1/me/webhooks/{webhookId}/deliveries` | `RequireActiveSession` | 只读 · `Cache-Control: no-store` | 查询创作者指定 Webhook 最近投递记录、耗时与下次重试时间戳（`limit <= 100`） |
| `GET /api/v1/circles/{circleId}/webhooks` | `RequireActiveSession` + 圈主或管理员 | 只读 · `Cache-Control: no-store` | 列出该圈全部订阅，包括停用和待清理的历史条目 |
| `POST /api/v1/circles/{circleId}/webhooks` | `RequireActiveSession` + 圈主或管理员（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 为指定同好圈创建公网 HTTPS Webhook 并一次性返回签名密钥 |
| `DELETE /api/v1/circles/{circleId}/webhooks/{webhookId}` | `RequireActiveSession` + 圈主或管理员 | 非幂等 · `admission.Interaction` 限流 | 删除该圈任一订阅及其投递记录 |
| `GET /api/v1/admin/webhooks` | `RequirePermission("admin.openplatform.manage")` | 只读 · `Cache-Control: no-store` | 平台管理员分页巡检全站出站 Webhook 订阅及近期投递成功/失败/重试统计 |
| `PATCH /api/v1/admin/webhooks/{webhookId}` | `RequirePermission("admin.openplatform.manage")` | 幂等 · 记录持久审计事件 | 平台管理员启停持续失败死信或违规的出站 Webhook |
| `GET /api/v1/admin/bots` | `RequirePermission("admin.openplatform.manage")` | 只读 · `Cache-Control: no-store` | 列出全站官方机器人（含停用机器人与后台 `callbackUrl`） |
| `POST /api/v1/admin/bots` | `RequirePermission("admin.openplatform.manage")` | 非幂等 · 记录持久审计事件 | 注册新官方机器人、允许的斜杠命令白名单及可选外部 HTTPS 回调 |
| `PATCH /api/v1/admin/bots/{botId}` | `RequirePermission("admin.openplatform.manage")` | 幂等局部更新 · 记录持久审计事件 | 更新官方机器人名称、简介、回调地址、命令白名单、激活态，或传入 `rotateSecret: true` 轮换签名密钥 |
| `DELETE /api/v1/admin/bots/{botId}` | `RequirePermission("admin.openplatform.manage")` | 非幂等（不存在返回 `404`）· 记录持久审计事件 | 删除指定官方机器人定义 |
| `GET /api/v1/bots` | `Optional`（匿名公开访问） | 只读 | 查询当前所有启用态官方机器人目录与可用斜杠命令（隐藏内部 `callbackUrl`） |
| `POST /api/v1/bots/{botId}/commands` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 调用启用态官方机器人的白名单斜杠命令并记录执行日志 |
| `GET /api/v1/feeds/users/{uid}/{format}` | `Optional`（匿名公开访问） | 只读 · `ETag` + `Cache-Control: public, max-age=300` | 输出指定创作者的公开 RSS 2.0、Atom 1.0 或 JSON Feed 1.1 订阅流 |
| `GET /api/v1/feeds/anthologies/{anthologyId}/{format}` | `Optional`（匿名公开访问） | 只读 · `ETag` + `Cache-Control: public, max-age=300` | 输出指定合集的公开 RSS 2.0、Atom 1.0 或 JSON Feed 1.1 订阅流 |
| `GET /api/v1/feeds/circles/{circleId}/{format}` | `Optional`（匿名公开访问） | 只读 · `ETag` + `Cache-Control: public, max-age=300` | 输出指定同好圈的公开 RSS 2.0、Atom 1.0 或 JSON Feed 1.1 订阅流 |
| `GET /api/v1/feeds/tags/{tagId}/{format}` | `Optional`（匿名公开访问） | 只读 · `ETag` + `Cache-Control: public, max-age=300` | 输出指定标签的公开 RSS 2.0、Atom 1.0 或 JSON Feed 1.1 订阅流 |
| `GET /api/v1/admin/feeds/items` | `RequirePermission("admin.openplatform.manage")` | 只读 · `Cache-Control: no-store` | 分页检视各订阅域下已手工写入的聚合源条目 |
| `POST /api/v1/admin/feeds/items` | `RequirePermission("admin.openplatform.manage")` | 按 `itemId` 更新插入 · 记录持久审计事件 | 在用户、合集、同好圈或标签订阅源中写入或覆盖聚合条目 |
| `DELETE /api/v1/admin/feeds/items/{itemId}` | `RequirePermission("admin.openplatform.manage")` | 非幂等 · 记录持久审计事件 | 删除指定手工聚合源条目 |

## 能力详解与调用示例

### 防 SSRF HMAC-SHA256 签名 Webhook 订阅与退避投递

- **地址安全门槛与配额**：
  - `targetUrl` 在入库与出站阶段接受双重 SSRF 校验：必须采用 `https://` 协议、禁止携带 URL 用户凭据（`user:pass@`）、拒绝 `localhost` / `*.local` / `*.localhost` / `*.internal` 以及回环、RFC 1918 私网、链路本地、多播与 `100.64.0.0/10` CGNAT 地址，出站请求统一经 `outboundhttp.safe-client@1` 发送。
  - 圈子接口使用不可变的 `circleId`。可先以 `slug` 获取[圈子详情](../circles/README.md)，再使用响应中的圈子 ID。只有处于 `active` 状态且调用者为未受圈内处罚的 `owner` 或 `admin` 时，接口才允许列出、创建和删除订阅。权限查询失败返回 `503`。
  - 创作者全部订阅共用 `maxWebhooksPerCreator`。同一圈子的所有管理员共享统一配额池 `maxWebhooksPerCircle`（启用与停用订阅合并计入同一槽位池，两项设置默认均为 `10`）。响应对象包含 `creatorAccountId`，便于圈主与管理员识别并清理离任或降权管理员遗留的订阅。并发请求争用最后一个名额时仅一项成功。账号注销清理其创建的个人与圈子订阅及投递记录。
  - 未经圈内鉴权的历史订阅以停用状态列出，不占用配额，也不会投递。圈主或管理员核对地址后可删除并重新创建，接收端同步更换密钥。圈子投递在入队和每次出站前复查创建者权限，权限撤销后停止投递。
  - 允许登记的事件包括 `video.published`、`video.updated`、`comment.created`、`article.published`、`moment.created`、`circle.post.created`、`circle.member.joined`、`follower.created`、`ping`。当前仅创作者测试接口触发 `ping`，其余业务事件未接入自动推送。
- **一次性密钥与接收端验签规则**：
  `POST /api/v1/me/webhooks` 与 `POST /api/v1/circles/{circleId}/webhooks` 仅在 `201 Created` 响应体中返回一次 `whsec_` 前缀的 `signingSecret`，后续 `GET` 列表与 `PATCH` 响应永不回显明文密钥。每次出站 `POST` 投递携带以下固定请求头：
  - `X-DokiDoki-Event`：触发事件名（如 `video.published` 或 `ping`）；
  - `X-DokiDoki-Delivery`：本次投递记录唯一 `deliveryId`；
  - `X-DokiDoki-Signature-256`：`sha256=` 拼接以 `signingSecret` 为密钥对**原始请求字节流**计算的 HMAC-SHA256 十六进制摘要（接收端须使用常量时间比较函数验签）。
- **连通性测试与指数退避重试**：
  创建后可立即调用 `POST /api/v1/me/webhooks/{webhookId}/test` 派发 `ping` 事件。单次出站超时由 `webhookTimeoutMs`（默认 `5000ms`）控制；非 `2xx` 响应或网络超时将通过任务队列 `openplatform.webhook-deliver` 按 `10s → 30s → 120s → 600s → 1800s` 指数退避重试（默认最多重试 `5` 次，状态由 `retrying` 最终落入 `succeeded` 或 `failed`），可通过 `GET /api/v1/me/webhooks/{webhookId}/deliveries` 排查 `statusCode`、`outcomeCode` 与 `nextRetryAt`。

请求与响应示例（创建创作者 Webhook）：

```http
POST /api/v1/me/webhooks HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "name": "Discord 投稿播报通知",
  "targetUrl": "https://hooks.studio.example/dokidoki/events",
  "events": ["video.published", "comment.created"],
  "enabled": true
}
```

```json
{
  "data": {
    "webhook": {
      "id": "0194a1e0-1122-7000-9a30-abcdef012345",
      "ownerType": "creator",
      "ownerId": "0194a001-0000-7000-8000-000000000001",
      "creatorAccountId": "0194a001-0000-7000-8000-000000000001",
      "name": "Discord 投稿播报通知",
      "targetUrl": "https://hooks.studio.example/dokidoki/events",
      "events": ["video.published", "comment.created"],
      "enabled": true,
      "createdAt": 1796644800000,
      "updatedAt": 1796644800000
    },
    "signingSecret": "whsec_r9L2kP8mQ4vX7nZ1tB5wF0yC3hJ6dG9sA2eR5uI8oK1"
  }
}
```

### 官方机器人目录与斜杠命令网关

- **注册与白名单归一化**：
  管理员通过 `POST /api/v1/admin/bots` 注册官方机器人：`handle` 须匹配 `^[a-zA-Z0-9][a-zA-Z0-9_-]{1,39}$`，`allowedCommands` 中每个命令会自动剥离前导 `/` 并归一化为小写（匹配 `^[a-z0-9][a-z0-9_-]{0,31}$`）。若配置了公网 HTTPS `callbackUrl` 且未显式传 `signingSecret`，服务端会自动生成并返回 `whsec_*` 签名密钥。
- **用户端发现与命令执行**：
  客户端先通过 `GET /api/v1/bots` 展示激活态机器人及其 `allowedCommands`，再调用 `POST /api/v1/bots/{botId}/commands` 提交 `command`（带或不带前导 `/` 均可）、`args`（`<= 1000` 字符）及可选上下文 `contextType` / `contextId`。绑定了 `callbackUrl` 的机器人由网关向回调地址发送带 `X-DokiDoki-Event: bot.command` 与 `X-DokiDoki-Signature-256` 头的签名请求并截取前 `2048` 字节响应作为 `output`。

### RSS 2.0 / Atom 1.0 / JSON Feed 1.1 标准聚合订阅

- **四类订阅域与三种标准格式**：
  `/api/v1/feeds/{users|anthologies|circles|tags}/{ref}/{format}` 直接返回标准订阅源文档（不使用 `{"data": ...}` 信封），`{format}` 与响应 `Content-Type` 严格对应：
  - `rss`：`application/rss+xml; charset=utf-8`（RSS 2.0）；
  - `atom`：`application/atom+xml; charset=utf-8`（Atom 1.0）；
  - `json`：`application/feed+json; charset=utf-8`（JSON Feed 1.1）。
- **增量条件请求与多源合并**：
  渲染器自动合并各业务域通过 `syndication.sources@1` 实时提供的条目与持久层条目（单流最多 `feedMaxItems` 条，默认 `50`），并通过 `profiles.cards@1` 与 `videos.cards@1` 补全作者昵称与视频标题链接。每次响应携带基于内容 SHA-256 前 16 字节计算的强 `ETag` 与 `Cache-Control: public, max-age=300`；阅读器携带匹配的 `If-None-Match` 请求头时直接返回 `304 Not Modified`。

## 错误示范与排障

### 使用 `http://` 明文地址或内网主机注册 Webhook / Bot 回调

- **错误写法**：本地调试或内网联调时提交 `"targetUrl": "http://hooks.example.com/cb"` 或 `"targetUrl": "https://192.168.1.20:8443/hook"`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "openplatform.invalid_url",
      "message": "Target URL must be a valid public HTTPS endpoint.",
      "requestId": "6c01f3a89d2241e7b3109a44c8e21b90"
    }
  }
  ```
- **原因与正确写法**：`ValidatePublicHTTPSURL` 静态拦截一切非 `https` 协议、本地主机后缀及私网/回环/CGNAT IP 字面量，出站客户端还会在 DNS 解析连接期二次拦截私网解析结果。联调请使用具备公网可路由 IP 与有效 TLS 证书的 HTTPS 域名端点。

### 订阅未注册的事件名或调用机器人白名单外的斜杠命令

- **错误写法**：
  1. 创建或更新 Webhook 时传入 `"events": ["*"]` 或 `"events": ["user.deleted"]`；
  2. 向仅允许 `["summary", "help"]` 的机器人发送 `{"command": "/ban"}`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "openplatform.invalid_events",
      "message": "One or more webhook event subscriptions are not supported.",
      "requestId": "4e82b1d07a194f039c112d80e5f3a401"
    }
  }
  ```
- **原因与正确写法**：Webhook 不支持通配符 `*`，须从 9 个受支持事件枚举中显式勾选；机器人命令调用前应根据 `GET /api/v1/bots` 返回的 `allowedCommands` 校验命令名（不支持的命令会返回 `422 openplatform.command_unsupported`）。

### 订阅源路径使用带文件扩展名的 `{format}` 参数

- **错误写法**：请求 `GET /api/v1/feeds/users/10086/rss.xml` 或 `GET /api/v1/feeds/tags/anime/feed.json`。
- **错误响应（`400 Bad Request`）**：
  ```json
  {
    "error": {
      "code": "openplatform.invalid_format",
      "message": "Syndication feed format must be rss, atom, or json.",
      "requestId": "7d19a4c23b804e15a9021c77f4d18e33"
    }
  }
  ```
- **原因与正确写法**：`{format}` 路径段仅接受不带后缀的 `rss`、`atom` 或 `json` 三种字面值（例如 `GET /api/v1/feeds/users/10086/rss`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `openplatform.invalid_input` | `400` / `422` | 请求体为空、JSON 语法错误、含未知字段、路径引用参数含非法字符（`400`）；名称超 100 字符、简介超 500 字符、命令参数超 1000 字符、机器人 `handle` 或命令格式非法、聚合 `scope` 非法（`422`） | 核对 JSON 字段拼写、标识符字符集与长度上限 |
| `openplatform.invalid_format` | `400` | 订阅源路径 `{format}` 不属于 `rss`、`atom`、`json` 之一 | 修正订阅链接末尾格式段为 `rss`、`atom` 或 `json` |
| `openplatform.invalid_url` | `422` | Webhook `targetUrl` 或机器人 `callbackUrl` 非 `https://`、含内嵌账号密码或指向私网/回环/保留地址 | 更换为公网 HTTPS 回调域名地址 |
| `openplatform.invalid_events` | `422` | Webhook `events` 为空，或包含不在 9 类受支持事件清单中的名称 | 仅从契约声明的受支持事件枚举中选择订阅项 |
| `openplatform.command_unsupported` | `422` | 请求执行的斜杠命令不在目标机器人的 `allowedCommands` 白名单中 | 刷新 `/api/v1/bots` 命令列表并限制可选命令 |
| `openplatform.forbidden` | `403` | 同好圈管理资格不足或受圈内处罚 | 由未受限的圈主或管理员处理 |
| `openplatform.webhooks_disabled` | `403` | 站点动态配置已将 `webhooksEnabled` 设为 `false` | 提示 Webhook 功能当前已停用并隐藏创建/测试按钮 |
| `openplatform.bots_disabled` | `403` | 站点动态配置已将 `botsEnabled` 设为 `false` | 隐藏官方机器人目录与斜杠命令入口 |
| `openplatform.feeds_disabled` | `403` | 站点动态配置已将 `feedsEnabled` 设为 `false` | 隐藏页面 RSS/Atom/JSON Feed 订阅图标 |
| `openplatform.bot_inactive` | `403` | 目标官方机器人已被管理员置为停用状态（`active: false`） | 刷新 `/api/v1/bots` 目录，移除已停用机器人 |
| `openplatform.not_found` | `404` | 圈子不存在或未激活，或目标订阅、机器人不存在或归属不匹配 | 提示目标资源不存在并刷新列表 |
| `openplatform.limit_reached` | `409` | 创作者订阅数或圈子总订阅数（含启用与停用）达到上限 | 引导用户先删除不再使用的旧 Webhook |
| `openplatform.duplicate` | `409` | 官方机器人 `handle` 或唯一资源标识符与既有记录冲突 | 更换唯一的机器人 `handle` 后重新提交 |
| `openplatform.rate_limited` | `429` | Webhook 增删改测或机器人命令调用触发 `Interaction` 频控（附 `Retry-After` 头） | 读取 `Retry-After` 秒数延迟重试 |
| `openplatform.unavailable` | `503` | 存储层、分发器组件或随机数源暂时不可用 | 保留表单输入并提示稍后重试 |
