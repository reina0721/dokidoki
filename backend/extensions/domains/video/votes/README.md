# 视频点赞与点踩（`domains.votes`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理已发布视频稿件的幂等点赞（`up`）与点踩（`down`）状态转移及聚合计数，联动 `blocking.relations@1` 双向拉黑守卫，并通过 `votes.summary@1`（含 `5s` L1 热点计数缓存）向视频详情页水合实时票数与当前观众投票态。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `PUT /api/v1/videos/{videoRef}/vote` | `RequireActiveSession`（非禁言；双向拉黑拦截；Cookie 写校验 `Origin`） | 幂等状态设定 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 对已发布视频设定或切换 `up` / `down` 投票，返回最新主库票数汇总 |
| `DELETE /api/v1/videos/{videoRef}/vote` | `RequireSession`（允许禁言账号撤回既有投票；Cookie 写校验 `Origin`） | 幂等（未投过票仍返回 `204`）· `admission.Interaction` 限流 · `Cache-Control: no-store` | 撤回当前账号在指定已发布视频上的点赞或点踩记录 |

## 能力详解与调用示例

### 幂等投票设定与赞踩单步切换

- **多格式 `{videoRef}` 寻址与发布态前置**：路径参数 `{videoRef}` 同时支持公开短码（`DK1...`）、正整数 `videoId` 或 36 位 `UUIDv7`（`videoUuid`），经 `videos.resolver@1` 解析；仅状态为已发布（`published` 且 `videoId > 0`）的稿件允许投票，草稿或审核中稿件统一返回 `404 votes.video_not_found`。
- **单步状态机与无漂移差值结算**：客户端从“点赞”切换为“点踩”时，无需先发 `DELETE` 再发 `PUT`，直接发送 `PUT {"direction": "down"}` 即可在单次请求内原子完成 `upvotes - 1` 与 `downvotes + 1`（计数下限钳制为 `0`）。对同一方向重复发送 `PUT` 为零增量幂等操作，直接返回主库当前汇总而不重复累加票数。
- **撤回投票与禁言豁免**：取消赞或取消踩统一调用不带消息体的 `DELETE /api/v1/videos/{videoRef}/vote`。该端点采用 `RequireSession` 而非 `RequireActiveSession`，处于禁言期的账号无法新增或改投，但仍可撤回自己的历史投票。

请求示例（设定或切换为点赞）：

```http
PUT /api/v1/videos/DK1a2B3c4D/vote HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "direction": "up"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "videoId": 10024,
    "upvotes": 128,
    "downvotes": 3,
    "viewerVote": "up"
  }
}
```

### `5s` L1 计数缓存窗口与读取分工

- **无独立投票查询端点**：本模块不暴露单独的 `GET` HTTP 路由；公开视频详情接口在组装响应时通过 `votes.summary@1` 读取 `upvotes`、`downvotes` 与当前登录观众的 `viewerVote`。
- **L1 缓存可见性与本地写入对账**：`votes.summary@1` 对聚合票数启用进程内 `votes-summary` L1 缓存（容量 `8192` 条，TTL `5s`，底层读偏好 `SecondaryPreferred`），而当前观众个人的 `viewerVote` 每次按 `(videoUuid, accountId)` 实时投影。本机收到 `PUT` 或 `DELETE` 写入并更新 `video-vote-counters` 后会立即淘汰本实例对应 `videoUuid` 的 L1 缓存条目，且 `PUT` 响应直接回传主库最新票数；多实例部署下，其他节点上的匿名/旁观者详情页最多存在 `5s` 的票数收敛窗口，客户端在点击投票后应直接使用 `PUT` 返回的 `data` 更新界面数字，避免紧接着重拉详情页读到从库或其他实例的短暂旧值。

## 错误示范与排障

### 试图通过向 `PUT` 传空方向或 `"none"` 来取消投票

- **错误写法**：
  ```http
  PUT /api/v1/videos/DK1a2B3c4D/vote HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "direction": "none"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "votes.invalid_direction",
      "message": "Vote direction must be up or down.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`PUT` 仅接受 `"up"` 或 `"down"` 两种有效投票状态；取消投票必须调用无请求体的 `DELETE /api/v1/videos/{videoRef}/vote`（返回 `204 No Content`）。

### 与视频作者存在双向拉黑关系或向未发布草稿投票

- **错误写法**：
  1. 当前账号拉黑了UP主，或已被该视频UP主拉黑时发起 `PUT /api/v1/videos/{videoRef}/vote`；
  2. 创作者在稿件尚处草稿/转码阶段即使用内部 `videoUuid` 调用投票接口自测。
- **错误响应（`403 Forbidden` / `404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "votes.blocked",
      "message": "You cannot vote on this video.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`PUT` 在落库前通过 `blocking.relations@1` 检查双方拉黑关系（任一方拉黑均拒绝互动，但允许撤回已有投票的 `DELETE`）；收到 `403 votes.blocked` 时客户端应回滚乐观 UI 状态并提示无法互动。草稿须完成发布分配正式 `videoId` 后才开放投票。

### 连点投票按钮忽略 `429 Retry-After` 立即重试

- **错误写法**：用户高频反复切换赞/踩触发 `admission.Interaction` 限流后，前端拦截器无视响应头自动重发请求。
- **错误响应（`429 Too Many Requests`，含 `Retry-After` 头）**：
  ```json
  {
    "error": {
      "code": "votes.rate_limited",
      "message": "Too many vote requests. Please try again later.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：客户端应对点赞/点踩点击做前端防抖（例如 `250ms` 内合并最终状态），一旦收到 `429 votes.rate_limited`，按 `Retry-After` 秒数锁定按钮并恢复投票前的展示态。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `votes.invalid_ref` | `422` | 路径参数 `{videoRef}` 为空白字符串 | 校验视频标识非空后再拼接请求 URL |
| `votes.invalid_direction` | `422` | `PUT` 请求体 `direction` 不是 `"up"` 或 `"down"` | 设定赞/踩仅传 `"up"` / `"down"`；撤回改调 `DELETE` |
| `votes.video_not_found` | `404` | `{videoRef}` 无法解析到视频，或视频尚未正式发布 | 提示稿件不存在或已下架，禁用互动栏 |
| `votes.blocked` | `403` | 当前用户与视频作者之间存在拉黑关系 | 回滚本地乐观点赞态并提示无法对该作品投票 |
| `votes.rate_limited` | `429` | 投票或撤回操作触发账号级 `admission.Interaction` 频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数退避，避免自动紧循环重试 |
| `votes.service_unavailable` | `503` | 数据库、视频解析器或拉黑关系依赖暂时不可用 | 回滚乐观计数并提示稍后重试 |
