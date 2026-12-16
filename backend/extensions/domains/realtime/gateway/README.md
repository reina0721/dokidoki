# 实时长连接网关（`domains.gateway`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供一次性连接票据签发（`transport.http.routes`）以及 WebSocket 与 Server-Sent Events 实时消息接入（`transport.stream.routes`），可独立部署于 `cmd/realtime-gateway` 或随 `serverfull` 同进程运行，并接入 `realtime.drain@1` 实现停机平滑驱离重连。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/realtime/tickets` | `RequireSession`（Cookie / 会话 Bearer；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 签发 `30s` 有效期的单次连接票据，并默认自动注入当前账号专属频道 `user:<accountId>` |
| `GET /api/v1/realtime/ws` | `Origin` 防 CSWSH 校验 + 可选 `?ticket=` 单次核销（无 `ticket` 仅限订阅公开 `video:*` 流） | 流式升级 · `admission.Interaction` 限流 | 升级为双向 WebSocket 连接（单帧上限 `16 KiB`，默认 `25s` 心跳，`10s` 写超时，支持运行期动态增减已授权频道） |
| `GET /api/v1/realtime/sse` | `Origin` 校验 + 可选 `?ticket=` 单次核销（无 `ticket` 仅限订阅公开 `video:*` 流） | 流式长连接 · `admission.Interaction` 限流 | 建立 `text/event-stream` 单向下行流（每次写刷均受 `10s` 写截止时间保护，适合仅接收通知或弱网代理降级场景） |

## 能力详解与调用示例

### 两步认证接入与频道寻址规范

跨源连接到独立 `realtime-gateway`（或浏览器原生 `WebSocket` / `EventSource` 无法自定义 `Authorization` 头）时，采用 **「先换单次票据 → 再带票握手」** 两步编排；若仅订阅公开视频弹幕与在线人数（`video:<id>`）且无需登录态，可直接省略 `ticket` 匿名直连（匿名连接严禁加入 `user:*`、`room:*` 或 `private:*` 频道）。

1. **第一步：调用主站 API 签发单次票据（`POST /api/v1/realtime/tickets`）**
   - 请求体完全可选（允许传空消息体或 `{}`）；
   - **合法频道命名语法**：`<prefix>:<id>`（总长 `<= 160`，`<id>` 仅含字母、数字、`_`、`-` 且长度 `<= 128`），支持以下频道域：
     - `user:<accountId>`：仅限当前认证账号自身的内部 `UUIDv7` `accountId`，**服务端在签发票据时会自动将 `user:<accountId>` 加入订阅列表并占用 1 个频道槽位**；
     - `video:<id>`：公开视频播放页实时弹幕与在线人数频道（允许匿名只读订阅与认证会话订阅）；
     - `room:<id>`：需携带有效认证票据方可接入的互动房间频道（其中 `room:private_*` / `room:private-*` 与 `private:<id>` 私有房间仅允许凭显式授权签入票据 `channels` 声明的连接加入）。
   - **单连接频道上限**：每个实时会话最多同时订阅 **`16` 个频道**（含自动注入的 `user:<accountId>`，因此认证用户在 `channels` 中最多还能附加 `15` 个额外频道）。

请求示例：

```http
POST /api/v1/realtime/tickets HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "channels": ["video:10024"]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "ticket": "rtk_0194a1c8f9207b1e9d04a2e7110b9c44",
    "expiresAt": "2026-12-07T12:00:30Z",
    "channels": [
      "user:0194a100-3b12-7000-8000-112233445566",
      "video:10024"
    ]
  },
  "meta": {
    "requestId": "7a12e904c3b149108f22019c4d8e3a10"
  }
}
```

2. **第二步：携带票据建立 WebSocket 或 SSE 连接**
   - 连接 URL：`GET /api/v1/realtime/ws?ticket=<ticket>&channels=room:lobby`（查询参数同时兼容 `channel`、`channels`、`room`，支持逗号分隔追加公开频道，合并后总数仍受 `16` 个上限约束）。
   - 单体零配置模式下（未设置 `REALTIME_LISTEN_PORT`），`/api/v1/realtime/ws` 与 `/api/v1/realtime/sse` 自动挂载在主站 HTTP 监听端口上；独立部署 `cmd/realtime-gateway` 时，通过无状态 HMAC-SHA256 签名票据（优先读取 `REALTIME_TICKET_SECRET`，其次由 `CONFIG_MASTER_KEY` 域分离派生，本地同机共享 `DATA_DIR/.realtime-ticket.key`）跨进程验签并执行单次核销防重放。
   - `Origin` 白名单：优先读取 `site/runtimeconfig` 的 `realtime.gateway` 动态配置，未配置时回退环境变量 `REALTIME_ALLOWED_ORIGINS` 或 `admission.Interaction` 同源策略。

### 流式下行帧、客户端控制帧与停机平滑重连

- **统一下行消息信封（WebSocket JSON 帧 / SSE `data:` 行）**：
  连接建立后首帧立即推送 `system` 频道的 `connected` 事件：
  ```json
  {
    "channel": "system",
    "event": "connected",
    "payload": {
      "sessionId": "0194a1c9-0102-7000-9123-445566778899",
      "authenticated": true,
      "channels": [
        "user:0194a100-3b12-7000-8000-112233445566",
        "video:10024"
      ]
    },
    "timestamp": 1796644801000
  }
  ```
- **WebSocket 客户端上行控制帧**：
  已建立的 WebSocket 连接无需断开重连即可发送控制帧（`type` 支持 `ping`、`subscribe`、`unsubscribe`）：
  ```json
  { "type": "subscribe", "channel": "video:10025" }
  ```
- **跨实例主题对齐、S/B 双级优先级削峰与慢连接保护**：
  - 网关通过 `realtime.broker@1` 统一按 `rt:room:<channel>` 与 `rt:user:<accountId>` 订阅并解码标准 `BrokerFrame`，与 `realtime.publish@1`（`platform/realtimehub`）推送的 `danmaku.new`、`notification.new` 等事件 1:1 互通；当房间最后一名订阅者离开时立即释放对应的在线人数节流状态与背板订阅。
  - 每个会话维护独立的 **S 级高优队列**（`32` 帧缓冲，承载 `notification.*`、`moderation.*`、`payment.*`、`gift.*`、`commerce.*`、`control.*`、`system.*`、`session.*` 等关键事件，优先于普通队列出队）与 **B 级普通队列**（`64` 帧缓冲，承载 `danmaku.new`、`presence`、`message`）。B 级洪峰满载时仅丢弃溢出普通帧、不断开连接；S 级高优队列一旦因客户端僵死而溢出，网关立即主动断开该慢连接，迫使客户端重连并拉取完整权威状态。
  - WebSocket 与 SSE 每次写帧及心跳刷盘均施加 `10s` 写截止时间，防止半开移动网络 TCP 连接长期钉死服务端协程。
- **宿主停机排空（Drain）信号**：
  当网关进程进入优雅停机排空期时，新握手请求立即返回 `503 gateway.draining`（附 `Retry-After: 5`）；存量 SSE 连接会收到 `event: reconnect` 帧（载荷含 `reason: "server_draining"` 与 `retryAfterMs`），存量 WebSocket 连接会收到 RFC 6455 `1001 Going Away`（原因 `"server_draining"`），客户端应按随机抖动退避后重新申请新票据重连。

## 错误示范与排障

### 断线重连时重复使用同一张 `ticket` 或使用公开 `uid` 订阅 `user:` 频道

- **错误写法**：
  1. 网络闪断后直接拿上一次用过的 `?ticket=rtk_...` 重新发起 `GET /api/v1/realtime/ws`；
  2. 请求订阅 `{"channels": ["user:10086"]}`（传入公开整数 `uid` 或他人 `accountId`）。
- **错误响应（`401 Unauthorized` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "gateway.invalid_ticket",
      "message": "Realtime authentication ticket is invalid, expired, or already used."
    }
  }
  ```
- **原因与正确写法**：票据采用原子单次核销（CAS Redeem）且仅存活 `30` 秒，每次重连认证流前必须重新调用 `POST /api/v1/realtime/tickets` 获取新票据；当前用户专属的 `user:<accountId>` 已由服务端自动绑定，客户端无需也不可手传 `user:<uid>`。

### 认证票据一次性传入 16 个额外公开频道导致超限

- **错误写法**：在 `POST /api/v1/realtime/tickets` 的 `channels` 数组中传入 16 个不同的 `video:*` 频道。
- **错误响应（`422 Unprocessable Entity`）**：返回 `gateway.too_many_channels`。
- **原因与正确写法**：认证会话固定预留 1 个槽位给自动注入的 `user:<accountId>`，因此额外订阅的 `video:*` / `room:*` 频道最多为 `15` 个（匿名无票据连接最多可订阅 `16` 个公开 `video:*` 频道）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `gateway.invalid_ticket` | `401` | `?ticket=` 令牌不存在、已超过 30 秒有效期或已被核销过一次 | 重新调用 `POST /api/v1/realtime/tickets` 换取新票据后再连接 |
| `gateway.origin_denied` | `403` | 请求 `Origin` 头格式非法或不在 `REALTIME_ALLOWED_ORIGINS` / 动态配置白名单内 | 核对前端站点域名是否已加入网关允许源列表 |
| `gateway.upgrade_failed` | `400` | `GET /api/v1/realtime/ws` 缺少合法的 WebSocket `Upgrade` 握手头 | 使用标准 WebSocket 客户端发起升级，或改走 `/api/v1/realtime/sse` |
| `gateway.invalid_channel` | `401` / `403` / `422` | 匿名连接请求受限 `user:*` / `room:*` / `private:*`（`401`）、认证会话越权订阅他人 `user:*` 或未授权私有房（`403`），或频道名不满足 `<prefix>:<id>` 语法（`422`） | 订阅受限房间前先换取有效票据，移除越权频道并校验 `video:<id>` / `room:<id>` 格式 |
| `gateway.too_many_channels` | `422` | 单会话合并订阅频道总数超过 `16` 个上限 | 在切换视频页时先 `unsubscribe` 旧频道，控制并发订阅数 `<= 16` |
| `gateway.rate_limited` | `429` | 票据签发或握手频率触发 `Interaction` 限流（附 `Retry-After` 头） | 按 `Retry-After` 秒数加随机抖动退避重连，严禁无间隔死循环重连 |
| `gateway.draining` | `503` | 当前网关实例正在优雅停机排空（附 `Retry-After: 5`） | 等待约 5 秒（加抖动）重新申请票据并重连至健康实例 |
| `gateway.service_unavailable` | `503` | 票据存储或实时背板暂时不可用 | 按指数退避策略延迟重连 |
