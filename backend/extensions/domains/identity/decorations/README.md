# 数字装扮与表情包背包（`domains.decorations`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理全站六类数字装扮与自定义表情目录、用户装扮背包、五槽位佩戴状态与时效自动摘除，同时向资料卡、互动流与权益履约输出已佩戴装扮 L1 缓存投影（`decorations.equipped@1`）、表情使用权校验端口（`stickers.validate@1`）与跨叶单调发放端口（`decorations.grants@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/decorations/catalog` | `Guard.Optional`（公开匿名或携带会话均可） | 只读 | 查询全部上架中（`active: true`）的数字装扮与表情条目，支持按 `slot` 过滤 |
| `GET /api/v1/me/decorations` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 查询当前账号背包内的装扮授权记录（含 `expired` 标记）与当前有效佩戴槽位 |
| `PUT /api/v1/me/decorations/equipped` | `RequireActiveSession`（非禁言/非封禁；Cookie 写校验同源 `Origin`） | 幂等全量替换 · `admission.Guarded` 限流 | 一次性校验并全量替换五个外观佩戴槽位，立即失效本账号佩戴缓存 |
| `GET /api/v1/admin/decorations/catalog` | `RequirePermission` + `admin.decorations.write` | 只读 · `Cache-Control: no-store` | 管理端全量列出所有装扮与表情条目（包含 `active: false` 下架条目），支持按 `slot` 与 `active=all|true|false` 过滤 |
| `POST /api/v1/admin/decorations/catalog` | `RequirePermission` + `admin.decorations.write`（Cookie 写校验同源 `Origin`） | 幂等 Upsert · 写审计 `decorations.catalog.upsert` | 创建或按 `itemId` 更新装扮/表情目录项并清空全站佩戴缓存 |
| `DELETE /api/v1/admin/decorations/catalog/{itemId}` | `RequirePermission` + `admin.decorations.write`（Cookie 写校验同源 `Origin`） | 非幂等（重复删除返回 `404`）· 写审计 `decorations.catalog.delete` | 从目录删除指定装扮或表情条目并清空全站佩戴缓存 |
| `GET /api/v1/admin/users/{uid}/decorations` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 按公开正整数 `uid` 查看目标用户的装扮背包持有列表与当前佩戴槽位 |
| `POST /api/v1/admin/users/{uid}/decorations` | `RequirePermission` + `admin.decorations.write`（Cookie 写校验同源 `Origin`） | 幂等发放/续期 · 写审计 `decorations.grant` | 按公开正整数 `uid` 向用户发放或续期装扮/表情（支持永久或定时到期） |
| `DELETE /api/v1/admin/users/{uid}/decorations/{itemId}` | `RequirePermission` + `admin.decorations.write`（Cookie 写校验同源 `Origin`） | 非幂等（未持有返回 `404`）· 写审计 `decorations.revoke` | 在单事务内收回用户持有的装扮授权，若当前正在佩戴则自动摘除 |

## 能力详解与调用示例

### 六类装扮槽位与全量佩戴契约

- **槽位分类与可佩戴性边界**：
  目录 `slot` 共有六种枚举，其中前五种对应 `PUT /api/v1/me/decorations/equipped` 的五个外观佩戴字段，第六种 `sticker` 仅通过 `stickers.validate` 供评论/私信发送表情时鉴权，不可放入佩戴槽位：

  | `slot` 枚举值 | 对应佩戴请求字段 | 视觉资源字段 | 说明 |
  |---|---|---|---|
  | `avatar_frame` | `avatarFrameItemId` | `assetKey` | 头像框挂件 |
  | `space_bg` | `spaceBgItemId` | `assetKey` | 个人空间顶部背景图 |
  | `comment_bubble` | `commentBubbleItemId` | `assetKey` | 评论区装扮气泡 |
  | `nickname_color` | `nicknameColorItemId` | `colorHex`（`#RGB` / `#RRGGBB` / `#RRGGBBAA`） | 昵称高亮色值 |
  | `fan_badge` | `fanBadgeItemId` | `assetKey` / `colorHex` | 粉丝团勋章样式 |
  | `sticker` | 不可佩戴 | `assetKey` | 表情包单品，持有未过期授权或 `freeForAll: true` 即可在互动中发送 |

- **全量覆盖语义与免费普惠（`freeForAll`）装扮**：
  - `PUT /api/v1/me/decorations/equipped` 采用 **PUT 全量快照替换** 语义：每次请求传入的五个 `*ItemId` 即为最终目标佩戴状态，**省略某个字段或传空字符串 `""` 会立即卸下该槽位的装扮**；客户端仅切换单个槽位时，必须把其余四个槽位当前佩戴的 `itemId` 原样带回；
  - 目录中标记为 `"freeForAll": true` 且 `"active": true` 的全民免费装扮不会预先写入每个用户的 `GET /api/v1/me/decorations` 背包列表（`items`），但任何活跃用户均可直接在 `PUT /api/v1/me/decorations/equipped` 中填入其 `itemId` 佩戴，无需管理员逐个发放。

请求示例（保留头像框与空间背景，更换昵称颜色并卸下其余槽位）：

```http
PUT /api/v1/me/decorations/equipped HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "avatarFrameItemId": "spring_sakura_frame_2026",
  "spaceBgItemId": "starry_night_bg",
  "commentBubbleItemId": "",
  "nicknameColorItemId": "sakura_pink_hex",
  "fanBadgeItemId": ""
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "avatarFrameItemId": "spring_sakura_frame_2026",
    "spaceBgItemId": "starry_night_bg",
    "nicknameColorItemId": "sakura_pink_hex",
    "updatedAt": "2026-12-07T12:00:00Z"
  }
}
```

### 目录维护、时效发放与过期自动摘除

- **目录 Upsert 与标识符规则**：
  - `POST /api/v1/admin/decorations/catalog` 中 `itemId` 可自定义（匹配 `^[A-Za-z0-9_-]{1,64}$`），已存在时原地更新目录属性，省略或传空时自动生成 `UUIDv7`；`active` 省略时默认为 `true`，设为 `false` 可在不删除历史记录的前提下立即全站下架隐藏该装扮；
  - `name` 长 `1–100` 字符，`description` 最多 `500` 字符，`assetKey` 最多 `512` 字节。
- **时效到期与缓存收敛机制**：
  - `POST /api/v1/admin/users/{uid}/decorations` 接收 `expiresAt`（支持未来的 `RFC3339` 字符串或正整数 Unix 毫秒时间戳；省略、`null`、`""` 或 `0` 表示永久有效），重复对同一用户发放同一 `itemId` 会刷新 `grantedAt` 与 `source`（默认 `"admin_grant"`），并按单调延长语义更新 `expiresAt`（已有永久授权保持永久，传入永久可升级为永久，有限时长取较大值）；
  - 授权到期后，用户背包 `GET /api/v1/me/decorations` 仍保留该条目以便展示“已过期”（`"expired": true`），但在 `equipped` 有效佩戴视图与跨叶 `decorations.equipped` 投影（`decorations-equipped` L1 缓存最大 `8192` 条，默认 TTL `30s`，并按已佩戴限时物品的最早 `expiresAt` 动态截断 TTL）中**到期瞬间即自动隐藏不再生效**，且禁止重新佩戴（返回 `403 decorations.item_expired`）；
  - 管理员调用 `DELETE /api/v1/admin/users/{uid}/decorations/{itemId}` 撤销授权时，服务端在同一事务内删除背包记录、清空该物品占用的佩戴槽位并立即失效该账号缓存。

## 错误示范与排障

### 仅想更换头像框却只传单个字段，导致其他四个槽位被意外卸下

- **错误写法**：用户原本佩戴了空间背景 `starry_night_bg`，前端切换头像框时只发送了 `{"avatarFrameItemId": "spring_sakura_frame_2026"}`。
- **后果与正确写法**：`PUT /api/v1/me/decorations/equipped` 会将未传的 `spaceBgItemId` 等四个字段视为空字符串落盘，导致空间背景被一并卸下。前端在调用该接口时必须基于 `GET /api/v1/me/decorations` 返回的当前 `equipped` 对象做浅拷贝合并后再整包提交。

### 尝试将 `sticker` 表情条目或跨槽位物品填入外观佩戴槽位

- **错误写法**：把 `slot` 为 `"sticker"` 或 `"space_bg"` 的 `itemId` 填入了 `avatarFrameItemId`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "decorations.slot_mismatch",
      "message": "Decoration item cannot be equipped in that slot.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：服务端逐槽位严格比对目录项的 `slot` 属性；`sticker` 类型不参与装备佩戴，客户端衣橱面板应按 `slot` 分页签隔离可选列表。

### 尝试重新佩戴背包中 `"expired": true` 的过期装扮

- **错误写法**：背包列表中未过滤 `expired: true` 的历史装扮，允许用户选中并提交佩戴请求。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "decorations.item_expired",
      "message": "Decoration item has expired and cannot be equipped.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：背包保留过期记录仅供历史展示或引导续期；前端应对 `expired === true` 的条目置灰禁用佩戴按钮。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `decorations.invalid_slot` | `422` | `slot` 不属于 `avatar_frame`、`space_bg`、`comment_bubble`、`nickname_color`、`fan_badge`、`sticker` | 限制槽位选择器为六种受支持枚举 |
| `decorations.invalid_active` | `422` | 管理端目录查询的 `active` 过滤参数不属于 `all`、`true`、`false` 或空值 | 限制启用态筛选器为受支持的枚举值 |
| `decorations.invalid_item_id` | `422` | `itemId` 不符合 `^[A-Za-z0-9_-]{1,64}$` 字符规则 | 仅使用 ASCII 字母、数字、下划线或连字符构造编号 |
| `decorations.invalid_name` | `422` | 目录项 `name` 为空或超过 `100` 个 Unicode 字符 | 校验装扮名称非空且不超过 100 字符 |
| `decorations.invalid_description` | `422` | 目录项 `description` 超过 `500` 个 Unicode 字符 | 限制装扮描述在 500 字符以内 |
| `decorations.invalid_asset_key` | `422` | 目录项 `assetKey` 超过 `512` 字节 | 检查存储对象键长度 |
| `decorations.invalid_color_hex` | `422` | `colorHex` 非空但不匹配 `#RGB`、`#RRGGBB` 或 `#RRGGBBAA` | 使用标准十六进制颜色选择器格式化色值 |
| `decorations.invalid_expires_at` | `422` | 发放装扮时 `expiresAt` 非 `0` 但早于或等于当前时间（如误传秒级时间戳） | 传入未来的 `RFC3339` 时间字符串，永久发放传 `null` 或省略 |
| `decorations.invalid_uid` | `422` | `{uid}` 不是大于 `0` 的 64 位整数 | 传入目标用户正整数公开 `uid` |
| `decorations.item_not_found` | `404` | 目标 `itemId` 不存在或已下架（`active: false`） | 刷新装扮目录与背包列表 |
| `decorations.slot_mismatch` | `422` | 待佩戴的装扮 `slot` 与目标佩戴字段槽位不一致（或尝试佩戴 `sticker`） | 按条目所属 `slot` 填入对应佩戴字段 |
| `decorations.not_owned` | `403` | 待佩戴的非 `freeForAll` 装扮不在当前用户背包中 | 引导用户先获取该装扮后再佩戴 |
| `decorations.item_expired` | `403` | 待佩戴的装扮授权已过 `expiresAt` 有效期 | 在界面标记“已过期”并禁用佩戴操作 |
| `decorations.user_not_found` | `404` | `{uid}` 对应的目标用户不存在 | 核对目标用户 `uid` |
| `decorations.grant_not_found` | `404` | 撤销装扮时目标用户未持有该 `itemId` | 视为已撤销，刷新用户装扮持有列表 |
| `decorations.rate_limited` | `429` | 更新佩戴触发账号级 `admission.Guarded` 频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数节流保存请求 |
| `decorations.service_unavailable` | `503` | 数据库、事务或账号目录服务暂时不可用 | 提示稍后重试 |
