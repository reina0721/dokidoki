# 全渠道通知收件箱与推送路由（`domains.notifications`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

个人访问令牌仅适用于 OpenAPI 标有 `x-pat-scope` 的操作，所需范围为 `notifications:read`，按操作精确匹配。

管理六大分类（`reply`、`mention`、`interaction`、`follow`、`subscription`、`system`）与五大投递通道（站内信 `inApp`、实时总线 `realtime`、浏览器 `webPush`、移动端 `mobilePush`、离线邮件摘要 `emailDigest`）的通知收件箱、高频互动折叠聚合、本地时区免打扰（DND）偏好矩阵与设备推送凭据，并向兄弟业务域暴露异步投递与订阅扇出端口（`notifications.inbox@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/notifications` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 按分类与未读过滤游标分页查询通知列表，自动水合最近互动参与者资料卡 |
| `GET /api/v1/me/notifications/unread-count` | `RequireSession` | 只读 · `Cache-Control: no-store` | 获取当前账号总未读数与六个分类的原子未读计数映射 |
| `POST /api/v1/me/notifications/{notificationId}/read` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 | 将单条通知标记为已读并同步校准最新未读计数 |
| `POST /api/v1/me/notifications/read-all` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 | 一键将全部或指定 `category` 下的未读通知标记为已读 |
| `DELETE /api/v1/me/notifications/{notificationId}` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`） | 删除当前账号名下的单条通知记录并自动扣减其未读计数 |
| `GET /api/v1/me/notification-settings` | `RequireSession` | 只读 · `Cache-Control: no-store` | 读取当前账号的 `类别 × 通道` 开关矩阵、邮件摘要周期与免打扰时段 |
| `PUT /api/v1/me/notification-settings` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 | 更新通知偏好矩阵、每日/每周摘要发送整点及本地时区免打扰窗口 |
| `POST /api/v1/me/notifications/digest/preview` | `RequireSession`（Cookie 写校验 `Origin`） | 只读预览（不推进发送游标） | 预览当前未读通知渲染生成的多语言邮件摘要 HTML 与纯文本内容 |
| `GET /api/v1/push/vapid-public-key` | `Optional`（公开可读） | 只读 · `Cache-Control: public, max-age=300` | 获取浏览器 Web Push 所需的 VAPID 公钥及服务端 APNs/FCM/WebPush 启用状态 |
| `GET /api/v1/me/push-subscriptions/web` | `RequireSession` | 只读 · `Cache-Control: no-store` | 列出当前账号已注册的浏览器 Web Push 终端订阅 |
| `POST /api/v1/me/push-subscriptions/web` | `RequireSession`（Cookie 写校验 `Origin`） | 按 `endpoint` 幂等覆盖 | 注册或刷新浏览器 Web Push 订阅（支持扁平 `p256dh`/`auth` 或嵌套 `keys`） |
| `DELETE /api/v1/me/push-subscriptions/web` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（不存在返回 `404`） | 按查询串或请求体中的 `subscriptionId` 或 `endpoint` 注销浏览器推送订阅 |
| `GET /api/v1/me/push-subscriptions/device` | `RequireSession` | 只读 · `Cache-Control: no-store` | 列出当前账号已注册的 iOS（APNs）、Android（FCM）与桌面客户端（`desktop`）设备推送令牌 |
| `POST /api/v1/me/push-subscriptions/device` | `RequireSession`（Cookie 写校验 `Origin`） | 按 `token` 幂等覆盖 | 注册或刷新 iOS / Android / Desktop 设备推送令牌（上游返回 `404`/`410` 永久失效时自动清退僵尸设备） |
| `DELETE /api/v1/me/push-subscriptions/device` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（不存在返回 `404`） | 按查询串或请求体中的 `deviceId` 或 `token` 注销移动端推送设备 |
| `GET /api/v1/admin/notifications/system` | `RequirePermission`（`admin.notifications.send`） | 只读 · `Cache-Control: no-store` | 分页查询已发送的系统通知与全站广播历史台账 |
| `POST /api/v1/admin/notifications/system` | `RequirePermission`（`admin.notifications.send`） | 非幂等 · `admission.Guarded` 限流 · 审计 `notifications.system.send` | 管理端向指定 `uid`/账号列表（最多 `1000` 人）或全站广播高优系统通知 |
| `DELETE /api/v1/admin/notifications/system/{broadcastId}` | `RequirePermission`（`admin.notifications.send`） | 幂等 · 审计 `notifications.system.recall` | 撤回指定系统通知或全站广播并同步删除接收人收件箱记录与扣减未读数 |

## 能力详解与调用示例

### 收件箱互动折叠聚合与游标翻页

- **高频互动折叠（Folding）语义**：
  - 当同一目标在滚动折叠时间窗内连续收到多人的 `like`、`coin`、`favorite` 或 `repost`（均归属 `category="interaction"`）且原通知仍处于未读态时，引擎会自动将其折叠进同一条 `notificationId`：递增 `actorCount`、刷新 `updatedAt` 使其浮至收件箱顶部，并在 `recentActors` 中保留最近参与者的水合资料卡，避免热门稿件刷爆作者收件箱与未读红点。
  - 收件箱按 `(updatedAt DESC, notificationId DESC)` 游标分页；点击单条已读（`POST .../read`）或分类一键已读（`POST .../read-all`）均在响应载荷中同步捎带最新的 `unreadCounts`（含 `total` 与六类 `byCategory`），客户端无需在每次点击后再串行请求 `GET /api/v1/me/notifications/unread-count`。

### `类别 × 通道` 偏好矩阵、免打扰（DND）与推送订阅编排

- **偏好矩阵与系统通知保底约束**：
  - `matrix` 由六个固定分类键（`reply`、`mention`、`interaction`、`follow`、`subscription`、`system`）映射到五个布尔通道（`inApp`、`realtime`、`webPush`、`mobilePush`、`emailDigest`）。
  - **关键业务不变量**：`system`（含审核结果、处罚、申诉结果、安全告警等 `critical` 通知）的站内信通道 `matrix.system.inApp` **强制为 `true`**；若客户端在 `PUT /api/v1/me/notification-settings` 中提交 `"system": {"inApp": false, ...}`，服务端直接以 `422 notifications.system_inapp_required` 拒绝。
  - **本地时区免打扰（DND）与摘要调度**：服务端从用户资料偏好（`profiles.preferences@1`）解析用户所属 IANA 时区（未设置时回退 `UTC`，并在设置响应 `timezone` 字段回显）。开启 `dndEnabled: true` 后，在 `[dndStartHour, dndEndHour)`（支持跨零点如 `23` 至 `7`）窗口内仅静默写入站内信，抑制外部 `webPush` 与 `mobilePush` 响铃（`priority="critical"` 的安全/系统通知除外）。
- **浏览器 Web Push 三步接入时序**：
  1. 调用 `GET /api/v1/push/vapid-public-key`，检查 `data.channels.webPush == true` 并读取 `data.publicKey`；
  2. 在浏览器 Service Worker 中调用 `pushManager.subscribe({ userVisibleOnly: true, applicationServerKey })` 获取 W3C `PushSubscription`；
  3. 将订阅对象提交至 `POST /api/v1/me/push-subscriptions/web`（`endpoint` 必须为合法的 `https://` URL，密钥可直接传 W3C 原生嵌套 `"keys": {"p256dh": "...", "auth": "..."}`）。退出登录前调用 `DELETE /api/v1/me/push-subscriptions/web?endpoint=...` 解绑当前浏览器。

请求示例（更新通知偏好矩阵与跨午夜免打扰窗口）：

```http
PUT /api/v1/me/notification-settings HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "matrix": {
    "interaction": {
      "inApp": true,
      "realtime": true,
      "webPush": false,
      "mobilePush": false,
      "emailDigest": false
    },
    "system": {
      "inApp": true,
      "realtime": true,
      "webPush": true,
      "mobilePush": false,
      "emailDigest": true
    }
  },
  "digestFrequency": "daily",
  "digestLocalHour": 9,
  "dndEnabled": true,
  "dndStartHour": 23,
  "dndEndHour": 7
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "matrix": {
      "reply": { "inApp": true, "realtime": true, "webPush": true, "mobilePush": true, "emailDigest": true },
      "mention": { "inApp": true, "realtime": true, "webPush": true, "mobilePush": true, "emailDigest": true },
      "interaction": { "inApp": true, "realtime": true, "webPush": false, "mobilePush": false, "emailDigest": false },
      "follow": { "inApp": true, "realtime": true, "webPush": false, "mobilePush": false, "emailDigest": true },
      "subscription": { "inApp": true, "realtime": true, "webPush": true, "mobilePush": true, "emailDigest": true },
      "system": { "inApp": true, "realtime": true, "webPush": true, "mobilePush": false, "emailDigest": true }
    },
    "digestFrequency": "daily",
    "digestLocalHour": 9,
    "dndEnabled": true,
    "dndStartHour": 23,
    "dndEndHour": 7,
    "timezone": "Asia/Shanghai",
    "updatedAt": 1765114200000
  }
}
```

## 错误示范与排障

### 尝试关闭 `system` 分类的站内信（`inApp: false`）

- **错误写法**：前端“全部关闭”快捷开关在遍历六大分类时将 `matrix.system.inApp` 一并置为 `false` 提交 `PUT /api/v1/me/notification-settings`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "notifications.system_inapp_required",
      "message": "In-app delivery for critical system notifications cannot be disabled.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：账号安全告警、审核回执与违规申诉通知必须保底落入站内收件箱；设置页应将“系统通知 - 站内消息”开关锁定为常开态，仅允许用户切换其外部推送与邮件摘要开关。

### 注册非 `https://` 的 Web Push 端点或漏传加密密钥

- **错误写法**：本地调试时提交 `http://localhost:8080/push-mock` 作为 `endpoint`，或只传 `endpoint` 漏传 `p256dh` 与 `auth`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "notifications.invalid_subscription",
      "message": "Push subscription endpoint or encryption keys are invalid.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：Web Push 协议强制要求 `https` 传输与非空客户端公钥/鉴权秘密（各不超过 `512` 字节）；注销订阅时也必须提供 `subscriptionId` 或 `endpoint` 至少一项（移动端注销须提供 `deviceId` 或 `token` 至少一项）。

### 邮件摘要预览传入非标准时区缩写（如 `CST` / `UTC+8`）或管理端发送系统通知既未开广播又未传接收人

- **错误写法**：
  1. 调用 `POST /api/v1/me/notifications/digest/preview` 时传入 `{"timezone": "UTC+8"}`；
  2. 调用 `POST /api/v1/admin/notifications/system` 时 `broadcast: false` 且 `recipientUids` / `recipientAccountIds` 均为空（或单批超过 `1000` 人）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "notifications.invalid_timezone",
      "message": "Timezone must be a valid IANA timezone identifier.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`timezone` 必须使用标准 IANA 时区名（如 `Asia/Shanghai`、`Asia/Tokyo`、`America/Los_Angeles`）；定向系统通知单次须指定 `1–1000` 名有效接收者，全量发送须显式传 `"broadcast": true`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `notifications.invalid_category` | `422` | `category` 或 `matrix` 键名不属于 `reply`、`mention`、`interaction`、`follow`、`subscription`、`system` | 修正通知分类枚举键名 |
| `notifications.system_inapp_required` | `422` | 尝试将 `matrix.system.inApp` 设为 `false` | 在设置界面锁定系统通知站内信为开启状态 |
| `notifications.invalid_input` | `422` | `unreadOnly` 非法布尔值、小时数超出 `0..23`、摘要频率非法、预览 `limit > 100`，或管理端系统通知标题/接收人批次越界 | 按字段取值约束校验表单输入 |
| `notifications.invalid_pagination` | `422` | 收件箱 `limit` 超出 `[1, 100]` | 重置 `limit=20` 后重试 |
| `notifications.invalid_cursor` | `422` | 收件箱分页 `cursor` 解码失败、时间戳 `<= 0` 或 ID 为空 | 丢弃失效游标，重新加载收件箱第一页 |
| `notifications.invalid_timezone` | `422` | 邮件摘要预览传入无法被时区库识别的非 IANA 时区字符串 | 改用 `Intl.DateTimeFormat().resolvedOptions().timeZone` 标准 IANA 标识 |
| `notifications.invalid_platform` | `422` | 设备推送注册 `platform` 不属于 `ios`、`android` 或 `desktop` | 按客户端运行平台传入 `ios`、`android` 或 `desktop` |
| `notifications.invalid_subscription` | `422` | Web Push `endpoint` 非 `https://`、缺少 `p256dh`/`auth`、设备 `token` 为空/超长，或注销时未传任何定位参数 | 检查浏览器/系统推送权限返回对象完整性 |
| `notifications.not_found` | `404` | `notificationId` 不存在或不属于当前登录账号 | 从本地列表中移除该条目并同步未读数 |
| `notifications.subscription_not_found` | `404` | 待注销的 Web Push 订阅或移动端推送设备不存在 | 视为本地已解绑，直接清理本地缓存状态 |
| `notifications.rate_limited` | `429` | 管理端系统通知发送触发 `admission.Guarded` 频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `notifications.service_unavailable` | `503` | 通知存储或分发引擎暂时不可用 | 展示稍后重试提示，不清空本地已有通知缓存 |
