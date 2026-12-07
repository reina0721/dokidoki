# 用户关系与社交图谱（`domains.relationships`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理用户之间的三档关注关系（普通关注 `normal`、特别关注 `special`、悄悄关注 `whisper`）、仅本人可见的关注备注、粉丝移除、公开粉丝/关注统计及二跳共同关注推荐，并向动态流、个人空间与通知系统输出作者集合（`relationships.feed-authors@1`、`relationships.mutual@1`、`relationships.special-followers@1`、`relationships.aliases@1`）。所有外部路径均以正整数公开 `uid` 寻址目标用户。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `PUT /api/v1/me/following/{uid}` | `RequireActiveSession`（非禁言；Cookie 写校验同源 `Origin`） | 幂等 · `admission.Guarded` 限流 | 关注目标用户，可选指定 `normal`、`special` 或 `whisper` 关系档位 |
| `DELETE /api/v1/me/following/{uid}` | `RequireSession`（禁言账号允许取关；Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 取消关注目标用户，并同步清理本人对该用户的私有备注 |
| `PATCH /api/v1/me/following/{uid}/type` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 在已关注前提下切换 `normal`、`special`、`whisper` 档位并原子校准公开计数 |
| `PUT /api/v1/me/following/{uid}/alias` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 为已关注用户设置或覆盖 `1–30` 字符私有备注 |
| `DELETE /api/v1/me/following/{uid}/alias` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 删除本人对指定用户的私有备注 |
| `GET /api/v1/me/aliases` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页列出当前账号设置的全部关注备注（默认每页 `50` 条，上限 `100`） |
| `GET /api/v1/me/friends` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页列出双向公开互关（双方均非 `whisper`）的好友卡片 |
| `DELETE /api/v1/me/followers/{uid}` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 移除指定公开粉丝；若对方为 `whisper` 悄悄关注则静默保持原状且返回 `204` |
| `GET /api/v1/users/{uid}/relationship-stats` | `Optional`（匿名或已登录） | 只读 | 查询目标用户公开关注数、公开粉丝数以及相对于当前访问者的关系标记 |
| `GET /api/v1/users/{uid}/following` | `Optional`（受目标用户隐私配置约束） | 只读（含 `whisper` 时 `no-store`） | 分页查询目标用户的关注列表；仅访问本人主页时可查询 `whisper` 条目 |
| `GET /api/v1/users/{uid}/followers` | `Optional`（受目标用户隐私配置约束） | 只读 | 分页查询目标用户的公开粉丝列表（永不包含 `whisper` 悄悄关注者） |
| `GET /api/v1/users/{uid}/mutual-follows` | `RequireSession`（受目标用户粉丝列表隐私约束） | 只读 · `Cache-Control: no-store` | 查询“我公开关注的人”与“公开关注目标用户的人”的交集总数及分页预览卡片 |
| `GET /api/v1/recommendations/people` | `RequireSession` | 只读 · `Cache-Control: no-store` | 基于二跳共同关注重叠度、互关权重与特别关注权重推荐潜在认识的人 |

## 能力详解与调用示例

### 幂等关注、悄悄关注与档位切换

- **三档关系语义与配额上限**（支持通过 `runtimecfg` 命名空间 `relationships` 热更新）：
  - `normal`（默认）：计入双方公开 `followingCount` / `followersCount`，满足双向非 `whisper` 时构成互关好友（`isMutual: true`），总关注上限默认 `2000`（`RELATIONSHIPS_MAX_FOLLOWING`）。
  - `special`：在 `normal` 公开关系基础上加入特别关注集合（供动态流优先筛选与特别关注开播/发稿通知扇出），单账号默认上限 `100`。
  - `whisper`：单向隐身关注。**不计入**双方公开关注数与粉丝数、**不触发**新粉丝通知、**不出现在**对方的粉丝列表与互关判定中；仅本人在访问 `GET /api/v1/users/{ myUid }/following?includeWhisper=true` 或 `relationType=whisper` 时可见，单账号默认上限 `200`。
- **幂等与跨状态机边界**：
  - `PUT /api/v1/me/following/{uid}` 允许空请求体或省略 `relationType`：首次关注默认建立 `normal` 边；若已关注且未传 `relationType`，保持原档位幂等返回 `200`；若已关注且显式传入新 `relationType`，等价于原地切换档位。
  - 从 `normal`/`special` 切换至 `whisper` 时自动扣减双方公开计数 `1`；从 `whisper` 切换回 `normal`/`special` 时自动回补双方公开计数 `1`。
  - 双方任一方向存在用户拉黑（`blocking.relations@1`）时，关注请求直接以 `403 relationships.blocked` 拒绝。

请求示例（建立悄悄关注）：

```http
PUT /api/v1/me/following/10086 HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "relationType": "whisper"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "uid": 10086,
    "following": true,
    "relationType": "whisper"
  }
}
```

### 关注私有备注与粉丝隐身移除

- **关注备注前置条件**：`PUT /api/v1/me/following/{uid}/alias` 要求当前账号已关注目标 `uid`（含 `normal`、`special` 或 `whisper` 任意一档），否则返回 `404 relationships.not_following`。`alias` 经首尾空白裁剪后须为 `1–30` 个 Unicode 字符且不含控制字符。当本人取消关注或被对方通过移除粉丝解除公开关注边时，对应备注会同步级联清除。
- **反探测移除粉丝**：`DELETE /api/v1/me/followers/{uid}` 仅匹配并移除 `normal` / `special` 公开粉丝边，同步扣减公开计数与清理对方为本人设置的备注；若目标用户并未关注本人，或仅以 `whisper` 悄悄关注本人，接口均统一返回 `204 No Content`，确保无法通过移除粉丝接口探测谁在悄悄关注自己。
- **L1 推荐缓存联动**：`GET /api/v1/recommendations/people?limit=20`（`limit` 取值 `1–50`，默认 `20`）每条候选附带最多 `3` 个共同关注代表（`sampleFollowers`，按互关优先、特别关注次之排序），结果在单账号 L1 缓存默认保留 `300` 秒，并在关注、取关、切档、移除粉丝后立即失效。

请求示例（设置关注备注）：

```http
PUT /api/v1/me/following/10086/alias HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "alias": "每周六晚歌回画师"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "uid": 10086,
    "username": "hoshi_art",
    "nickname": "星野",
    "avatar": "https://cdn.dokidoki.example/avatars/10086.webp",
    "alias": "每周六晚歌回画师",
    "updatedAt": "2026-12-07T12:00:00Z"
  }
}
```

## 错误示范与排障

### 未建立关注关系前直接调用档位切换或设置备注

- **错误写法**：对尚未关注的用户直接发送 `PATCH /api/v1/me/following/10086/type` 或 `PUT /api/v1/me/following/10086/alias`。
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "relationships.not_following",
      "message": "You are not following this user.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`PATCH .../type` 与 `PUT .../alias` 仅作用于已存在的关注边。若客户端希望“一步关注并设为特别关注”，应直接调用幂等的 `PUT /api/v1/me/following/10086` 并在请求体传入 `{"relationType": "special"}`。

### 双方存在拉黑关系时尝试关注

- **错误写法**：拉黑对方尚未解除（或已被对方拉黑）时调用 `PUT /api/v1/me/following/10086`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "relationships.blocked",
      "message": "Cannot follow a user when a block relationship exists.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：用户拉黑在双向维度阻断关注建立。若系当前用户主动拉黑，需先前往 `domains.blocking` 删除对应的 `user` 拉黑规则后再重新发起关注。

### 访问开启隐私限制的他人关注/粉丝列表或传入非法布尔参数

- **错误写法**：
  1. 目标用户将关注或粉丝列表设为私密时，非本人调用 `GET /api/v1/users/10086/followers` 或 `GET /api/v1/users/10086/mutual-follows`；
  2. 查询关注列表时传入无法解析的布尔查询串 `GET /api/v1/users/10086/following?includeWhisper=yes`。
- **错误响应（`403 Forbidden` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "relationships.privacy_restricted",
      "message": "This user's relationship list is private.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：遇到 `403 relationships.privacy_restricted` 时前端应渲染“该用户已隐藏关注/粉丝列表”占位态而非重试；`includeWhisper` 仅接受标准布尔字面量（`true` / `false` / `1` / `0`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `relationships.invalid_uid` | `422` | 路径参数 `{uid}` 不是正整数 | 校验路由参数类型为 `>= 1` 的整数公开 `uid` |
| `relationships.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或偏移窗口越界 | 重置为默认分页参数后重新加载 |
| `relationships.invalid_query` | `422` | `includeWhisper` 非合法布尔值，或推荐接口 `limit` 超出 `[1, 50]` | 修正查询参数类型与取值范围 |
| `relationships.invalid_relation_type` | `422` | `relationType` 不属于 `normal`、`special`、`whisper` | 限制档位枚举输入 |
| `relationships.cannot_follow_self` | `422` | 对当前登录者自身 `uid` 调用关注、切档或设置备注 | 在本人主页隐藏关注与备注操作入口 |
| `relationships.invalid_alias` | `422` | 备注去首尾空白后为空、超过 `30` 个 Unicode 字符或包含控制字符 | 校验单行文本长度并过滤换行/控制符 |
| `relationships.following_limit_exceeded` | `422` | 当前账号总关注数已达上限（默认 `2000`） | 提示关注数量已满，引导清理不再关注的账号 |
| `relationships.special_following_limit_exceeded` | `422` | 当前账号特别关注数已达上限（默认 `100`） | 提示特别关注名额已满，可改为普通关注 |
| `relationships.whisper_following_limit_exceeded` | `422` | 当前账号悄悄关注数已达上限（默认 `200`） | 提示悄悄关注名额已满，引导整理现有悄悄关注 |
| `relationships.blocked` | `403` | 当前用户与目标用户之间存在任一方向的拉黑关系 | 提示由于拉黑限制无法建立关注 |
| `relationships.privacy_restricted` | `403` | 目标用户的隐私设置禁止当前访问者查看其关注、粉丝或共同关注列表 | 展示列表隐私受限空状态，不自动重试 |
| `relationships.target_not_found` | `404` | 路径 `{uid}` 对应的用户账号不存在 | 提示用户不存在并返回上一页 |
| `relationships.not_following` | `404` | 未关注目标用户时调用切换关注档位或设置备注 | 先调用 `PUT /api/v1/me/following/{uid}` 建立关注 |
| `relationships.rate_limited` | `429` | 写操作触发账号级 `admission.Guarded` 频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数退避冷却 |
| `relationships.service_unavailable` | `503` | 数据库或依赖服务暂时不可用 | 提示网络繁忙并允许用户稍后手动重试 |
