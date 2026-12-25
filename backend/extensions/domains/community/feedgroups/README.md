# 自定义关注分组（`domains.feedgroups`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理用户自定义的关注分组、组内成员集合、分组自定义封面直传授权与管理端分组内容审核，并向综合关注流与图文动态可见性提供作者子集查询端口（`feedgroups.authors@1` 与 `feedgroups.membership@1`）。分组本身以 `UUIDv7`（`groupId`）寻址，添加与移除成员入参统一使用正整数公开 `uid`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/feed-groups` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页列出当前账号创建的关注分组（按创建时间倒序） |
| `POST /api/v1/me/feed-groups` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 创建自定义关注分组，支持携带封面 `assetKey` 与初始成员 `memberUids` |
| `PATCH /api/v1/me/feed-groups/{groupId}` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 局部更新分组名称或封面资产键，修改后自动标记 `pendingReview: true` |
| `DELETE /api/v1/me/feed-groups/{groupId}` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 删除本人名下指定分组并在同一事务内解绑封面资产引用 |
| `POST /api/v1/me/feed-groups/{groupId}/members` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等去重合并 · `admission.Guarded` 限流 | 向本人分组批量并入一个或多个成员 `uids` |
| `DELETE /api/v1/me/feed-groups/{groupId}/members/{uid}` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等（目标用户存在时）· `admission.Guarded` 限流 | 从本人分组移除指定 `uid` 成员 |
| `POST /api/v1/feed-groups/cover-upload-sessions` | `RequireActiveSession` + 签名源校验（`BeginSigningWithRetry`） | 非幂等 · 签名通道限流 | 签发有效期 `660` 秒的分组封面对象存储直传授权 |
| `GET /api/v1/admin/feed-groups/pending` | `RequirePermission`（`admin.feed_groups.write`） | 只读 · `Cache-Control: no-store` | 管理端分页查询新建或编辑后处于待审状态的关注分组 |
| `POST /api/v1/admin/feed-groups/{groupId}/approve` | `RequirePermission`（`admin.feed_groups.write`） | 幂等 · 记录审计事件 `feedgroups.admin.approve` | 审核通过指定分组，清除 `pendingReview` 标记 |
| `POST /api/v1/admin/feed-groups/{groupId}/reject` | `RequirePermission`（`admin.feed_groups.write`） | 幂等 · 记录审计事件 `feedgroups.admin.reject` | 非破坏性驳回违规封面和/或重置分组名称并保留组内成员关系，同步清除 `pendingReview` |
| `DELETE /api/v1/admin/feed-groups/{groupId}` | `RequirePermission`（`admin.feed_groups.write`） | 非幂等 · 记录审计事件 `feedgroups.admin.delete` | 管理端强制删除违规分组并在事务内解绑其封面资产引用 |

## 能力详解与调用示例

### 分组封面直传编排与三态局部更新

- **两步封面上传时序**：
  1. 调用 `POST /api/v1/feed-groups/cover-upload-sessions`（无请求体，需携带受信任同源 `Origin`），获取 `uploadUrl`、`assetKey` 与 `expiresAt`（自签发时刻起 `660` 秒有效）；
  2. 客户端直接向对象存储 `uploadUrl` 上传图片字节后，将返回的 `assetKey` 填入 `POST /api/v1/me/feed-groups` 或 `PATCH /api/v1/me/feed-groups/{groupId}` 的 `cover` 字段。服务端在事务内通过 `assets.references@1` 将资产绑定到 `group/{groupId}` 的 `cover` 槽位，避免被孤儿媒体回收任务清理。
- **字段边界与 `PATCH` 三态语义**：
  - `name`：去首尾空白后 `1–40` 个 Unicode 字符；在 `PATCH` 中省略表示保持原名，显式传 `null` 或空串会返回 `422 feedgroups.invalid_input`。
  - `cover`：不超过 `256` 个字符；在 `PATCH` 中省略表示保持原封面，显式传 `null` 或 `""` 表示清空自定义封面并解绑旧资产引用。
  - 新建分组与 `PATCH` 更新分组元数据均会将 `pendingReview` 置为 `true`，直至具备 `admin.feed_groups.write` 权限的审核员调用 `POST /api/v1/admin/feed-groups/{groupId}/approve`。

请求示例（签发封面直传会话后创建分组）：

```http
POST /api/v1/me/feed-groups HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "name": "独立游戏开发组",
  "cover": "group-covers/0194a1b0-7c42-7000-8a10-3d2e1f004b12.webp",
  "memberUids": [10086, 10204]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "groupId": "0194a1b2-3e10-7000-9c01-4a5b6c7d8e9f",
    "name": "独立游戏开发组",
    "cover": "group-covers/0194a1b0-7c42-7000-8a10-3d2e1f004b12.webp",
    "memberIds": [
      "01949000-1111-7000-8000-000000010086",
      "01949000-1111-7000-8000-000000010204"
    ],
    "pendingReview": true,
    "createdAt": "2026-12-07T12:00:00Z",
    "updatedAt": "2026-12-07T12:00:00Z"
  },
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

### 成员管理、输入输出标识差异与容量约束

- **入参公开 `uid` 与出参内部 `memberIds` 的映射边界**：
  - 创建分组的 `memberUids`、追加成员的 `uids` 以及移除成员的路径参数 `{uid}` **全部接收正整数公开 `uid`**；
  - 响应载荷中的 `memberIds` 返回去重后的成员内部账号 `UUID` 列表（新追加的成员排在数组前部）。
- **容量与拉黑前置校验**：
  - 单个分组最多容纳 `500` 名去重成员（可通过配置项 `FEEDGROUPS_MAX_MEMBERS` 调整）；创建或追加合并后若超出上限，事务回滚并返回 `409 feedgroups.capacity_exceeded`。
  - 待加入的任意成员若与分组创建者之间存在任一方向的拉黑关系（`blocking.relations@1`），整个批次以 `403 feedgroups.member_blocked` 拒绝。

## 错误示范与排障

### 混淆创建与追加成员接口的数组字段名或把响应 `memberIds`（UUID）回传给写接口

- **错误写法**：
  1. 调用 `POST /api/v1/me/feed-groups/{groupId}/members` 时将请求体写成 `{"memberUids": [10086]}`（追加接口字段名为 `uids` 而非 `memberUids`）；
  2. 移除成员时将 `GroupData.memberIds` 中的账号 `UUID` 拼入 `DELETE /api/v1/me/feed-groups/{groupId}/members/01949000-...`。
- **错误响应（`400 Bad Request` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "feedgroups.invalid_uid",
      "message": "User ID must be a positive integer.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：请求解码器拒绝未知字段名（创建用 `memberUids`，追加用 `uids`）；移除成员路径尾部 `{uid}` 必须传正整数公开 `uid`（如 `10086`）。

### `PATCH` 更新分组时将必填 `name` 置为 `null`

- **错误写法**：仅想清空分组封面时发送 `{"name": null, "cover": null}`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "feedgroups.invalid_input",
      "message": "Invalid feed group parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`cover` 支持传 `null` 清空，但分组名称不可为空；不修改名称时应直接省略 `name` 键（仅传 `{"cover": null}`）。

### 非授信来源调用封面直传签发接口或并入存在拉黑关系的用户

- **错误写法**：浏览器端跨域请求未携带白名单 `Origin` 即调用 `POST /api/v1/feed-groups/cover-upload-sessions`，或尝试将已拉黑本人的用户加入分组。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "feedgroups.origin_denied",
      "message": "Request origin is not permitted for cover upload.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：直传签名通道经 `admission.BeginSigningWithRetry` 校验请求源并独立限流，Web 客户端须从站点允许的同源页面发起；若返回 `403 feedgroups.member_blocked`，则需从待添加列表中剔除存在拉黑关系的目标用户。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `feedgroups.invalid_input` | `422` | `name` 为空/`null`/超过 `40` 字符、`cover` 超过 `256` 字符、追加成员 `uids` 为空数组或 `groupId` 为空 | 校验表单字符长度上限，不修改的 `PATCH` 字段省略不传 |
| `feedgroups.invalid_uid` | `422` | `memberUids`、`uids` 或路径 `{uid}` 含 `<= 0` 或非整数值 | 确保传入正整数公开 `uid` |
| `feedgroups.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或偏移越界 | 重置为 `page=1&pageSize=20` |
| `feedgroups.invalid_members` | `422` | 待添加或待移除的某一个 `uid` 在账号目录中不存在 | 剔除已注销或无效的 `uid` 后重新提交 |
| `feedgroups.origin_denied` | `403` | 请求 `Origin` 未通过封面直传签名策略校验 | 检查站点域名配置并从合法同源前端发起请求 |
| `feedgroups.member_blocked` | `403` | 分组所有者与任一目标成员之间存在双向拉黑关系 | 提示存在拉黑限制并从待选成员中移除该用户 |
| `feedgroups.not_found` | `404` | `groupId` 不存在，或普通用户尝试操作不属于自己的分组 | 刷新本地分组列表，清理失效 `groupId` |
| `feedgroups.capacity_exceeded` | `409` | 合并去重后组内成员数超过单组上限（默认 `500`） | 提示本组成员已满，引导拆建新分组或移除旧成员 |
| `feedgroups.rate_limited` | `429` | 写操作或封面签名请求触发账号级频控（附 `Retry-After` 头） | 读取 `Retry-After` 秒数延迟重试 |
| `feedgroups.cover_upload_unavailable` | `503` | 对象存储封面签名器未就绪或签发失败 | 允许用户暂不设置自定义封面直接创建分组，或稍后重试上传 |
| `feedgroups.service_unavailable` | `503` | 数据库事务或依赖服务暂时不可用 | 保留本地编辑态并提示稍后重试 |
