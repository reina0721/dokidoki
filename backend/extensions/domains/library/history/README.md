# 观看历史、播放续播与稍后再看（`domains.history`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理当前登录账号的浏览历史、多分 P 浮点秒级视频续播心跳合并、跨体裁阅读/收听消费进度以及有界稍后再看队列，向外提供 `history.watch@1`、`history.merge@1`、`history.search@1`、`history.progress@1`、`history.watch-later@1` 与 `history.consumption@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `PUT /api/v1/me/history/{targetType}/{targetId}` | `RequireSession`（Cookie 写校验 `Origin`；禁言账号允许管理个人历史） | 幂等 · `Interaction` 限流 · `Cache-Control: no-store` | 新增或刷新单条 `video` / `photo` 浏览足迹及定位锚点 `anchor` |
| `DELETE /api/v1/me/history/{targetType}/{targetId}` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Interaction` 限流 | 删除单条浏览足迹记录 |
| `DELETE /api/v1/me/history` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Guarded` 限流 | 清空当前账号的全部浏览历史 |
| `GET /api/v1/me/history` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · 有界列表 · `Cache-Control: no-store` | 按类型与关键词 `query` 分页查询浏览历史，自动水合稿件封面与作者资料 |
| `PUT /api/v1/me/playback-progress/{videoRef}` | `RequireSession`（Cookie 写校验 `Origin`） | 单调幂等 · `Interaction` 限流 · `Cache-Control: no-store` | 上报单分 P 浮点秒级播放进度，经内存分片合并缓冲落库并按阈值联动移出稍后再看 |
| `GET /api/v1/me/playback-progress/{videoRef}` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · 写后立即可见 · `Cache-Control: no-store` | 查询指定视频各分 P 续播秒数与最近播放分 P `lastPartId` |
| `GET /api/v1/me/playback-progress` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · 有界列表 · `Cache-Control: no-store` | 分页列出当前账号近期全部视频续播进度（合并尚未刷盘的内存更新） |
| `GET /api/v1/me/watch-later` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · 有界列表 · `Cache-Control: no-store` | 按作品类型与队列顺序（`position` 或 `addedAt`）分页查询稍后再看队列 |
| `PUT /api/v1/me/watch-later/{targetType}/{targetId}` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Interaction` 限流 · `Cache-Control: no-store` | 将作品幂等加入有界稍后再看队列，或更新已入队条目的备注与快照 |
| `DELETE /api/v1/me/watch-later/{targetType}/{targetId}` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Interaction` 限流 | 从稍后再看队列移除指定作品 |
| `DELETE /api/v1/me/watch-later` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Guarded` 限流 | 清空当前账号的稍后再看队列 |
| `PATCH /api/v1/me/watch-later/reorder` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `Guarded` 限流 · `Cache-Control: no-store` | 批量更新最多 `500` 条稍后再看条目的队列位置 `position` |
| `PUT /api/v1/me/consumption-progress/{targetType}/{targetId}` | `RequireSession`（Cookie 写校验 `Origin`） | 单调幂等 · `Interaction` 限流 · `Cache-Control: no-store` | 单调同步跨体裁阅读百分比、段落哈希或播放时长，达标自动移出稍后再看 |
| `GET /api/v1/me/consumption-progress/{targetType}/{targetId}` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · `Cache-Control: no-store` | 获取单件作品的跨体裁消费进度 |
| `GET /api/v1/me/consumption-progress` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · 有界列表 · `Cache-Control: no-store` | 按作品类型分页查询跨体裁消费进度列表 |

## 能力详解与调用示例

### 多分 P 浮点秒级播放续播、内存合并与无痕偏好联动

- **寻址与字段边界**：
  `{videoRef}` 兼容公开数字 `videoId`、`DK1` 短码或内部 `videoUuid`（经 `videos.resolver@1` 统一解析为 `videoUuid`，未知引用返回 `404 history.video_not_found`）。`partId` 必须匹配 `^[a-zA-Z0-9_-]{1,64}$`；`positionSeconds` 与 `durationSeconds` 为非负有限浮点数（若 `durationSeconds > 0` 且 `positionSeconds > durationSeconds`，服务端自动截断至 `durationSeconds`）；`deviceId` 不超过 `128` 字符；`clientUpdatedAt` 为客户端单调毫秒时间戳（传 `0` 时自动取服务端当前时钟）。
- **16 分片合并缓冲与写后立即可见（Read-Your-Own-Writes）**：
  高频播放心跳在服务端进入按 `(accountId, videoUuid)` 哈希的 `16` 分片内存缓冲（默认每 `250ms` 批量落库一次，单分片待刷盘键达 `512` 时自动降级为同步批写施加有界背压，宿主停机 `Quiesce` 阶段先关准入再排空全部在途批次）。同一 `(accountId, videoUuid, partId)` 严格按 `clientUpdatedAt` 单调决胜：网络乱序迟到的旧心跳不会回退进度，接口仍返回 `200 OK`，但标记 `"accepted": false, "persisted": true` 并回传当前生效的较新 `part` 状态。随后立即调用 `GET /api/v1/me/playback-progress/{videoRef}` 或列表接口时，读取层会将内存未刷盘快照实时叠加到数据库结果之上，刷新页面不会出现 `250ms` 进度回跳。
- **`NoViewHistory` 隐私偏好短路**：
  若用户在 `profiles.preferences@1` 中开启了无痕浏览（`NoViewHistory == true`），`PUT /api/v1/me/playback-progress/{videoRef}` 与 `PUT /api/v1/me/consumption-progress/{targetType}/{targetId}` 均不写入内存缓冲与数据库，直接返回 `200 OK` 且 `"accepted": false, "persisted": false`，播放器无需针对无痕模式编写特殊报错分支。

请求示例（上报第 2 分 P 播放心跳并触发稍后再看自动出队）：

```http
PUT /api/v1/me/playback-progress/DK1a2b3c4d HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "partId": "p2",
  "positionSeconds": 1342.5,
  "durationSeconds": 1440.0,
  "completed": false,
  "deviceId": "web-player-chrome",
  "clientUpdatedAt": 1796644800120
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "videoId": 20480,
    "part": {
      "partId": "p2",
      "positionSeconds": 1342.5,
      "durationSeconds": 1440,
      "completed": false,
      "deviceId": "web-player-chrome",
      "clientUpdatedAt": 1796644800120,
      "updatedAt": "2026-12-07T12:00:00Z"
    },
    "accepted": true,
    "persisted": true,
    "watchLaterRemoved": true
  }
}
```

### 跨体裁消费进度单调同步

- **适用体裁与原子单调管道**：
  `/api/v1/me/consumption-progress/{targetType}/{targetId}` 覆盖 `video`、`article`、`qa`、`post`、`podcast`、`live`、`moment` 七类体裁，同时支持阅读类指标（`readPercent` 闭区间 `[0, 100]`、定位段落哈希 `paragraphHash <= 128` 字符）与音视频/直播时长指标（`positionSeconds`、`durationSeconds`、`watchedDurationSeconds`）。数据库层通过聚合更新管道比较 `$gte: [incoming.clientUpdatedAt, $clientUpdatedAt]` 单次往返完成单调条件覆写；当新心跳省略 `title`（传空串）时自动保留已落库标题不置空。

### 稍后再看有界队列与完播自动出队联动

- **三套 `targetType` 枚举范围对比**：
  | 接口组 | 允许的 `targetType` 枚举 |
  |---|---|
  | 浏览足迹（`/api/v1/me/history*`） | `video`、`photo` |
  | 跨体裁消费进度（`/api/v1/me/consumption-progress*`） | `video`、`article`、`qa`、`post`、`podcast`、`live`、`moment` |
  | 稍后再看队列（`/api/v1/me/watch-later*`） | `video`、`article`、`qa`、`post`、`podcast`、`live`、`moment`、`illustration`、`answer` |

- **队列容量、排序与自动出队副作用**：
  - 单账号稍后再看上限由运行时配置 `library.WatchLaterMaxItems` 控制（默认 `200` 条）。新条目默认追加到队尾（`max(position) + 1`）；对已在队列中的条目重复 `PUT` 更新 `title`（`<= 200` 字符）、`cover`（`<= 256` 字符）或 `note`（`<= 500` 字符）不会改变原有 `position`，且在满队列状态下依然幂等成功，仅净新增超限时返回 `409 history.watch_later_full`。
  - `GET /api/v1/me/watch-later` 通过 `sortBy` 切换队列序 `position`（升序，默认）或入队时间 `addedAt`（降序）；`PATCH /api/v1/me/watch-later/reorder` 单批可调整 `1–500` 项非负 `position`。
  - 当运行时配置 `library.autoRemoveFromWatchLater` 开启（默认 `true`）且本次进度上报 `accepted == true` 时，只要满足 `completed == true`、`readPercent >= autoRemovePercent`（默认 `90%`）或 `(positionSeconds / durationSeconds) * 100 >= autoRemovePercent` 任一条件，服务端自动清理稍后再看队列中的对应作品（视频同步兼容按 `videoUuid`、原始 `{videoRef}` 及十进制 `videoId` 匹配清理），并在响应中返回 `"watchLaterRemoved": true`，客户端可据此即时刷新顶栏稍后再看角标。

## 错误示范与排障

### 混用三套接口的 `targetType` 枚举或向 `PUT /api/v1/me/history/...` 发送空请求体

- **错误写法**：
  1. 向传统浏览足迹端点调用 `PUT /api/v1/me/history/article/1001`（`history` 仅接受 `video` 与 `photo`，专栏应走 `consumption-progress` 或 `watch-later`）；
  2. 调用 `PUT /api/v1/me/history/video/20480` 时完全不传 JSON 请求体（空 Body），导致严格解码器返回 `400 http.bad_request`（注意 `watch-later` 的 `PUT` 允许空请求体，而 `history` 的 `PUT` 至少需传 `{}`）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "history.invalid_target",
      "message": "Invalid history target type or identifier.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：按作品体裁选用对应端点；调用 `PUT /api/v1/me/history/{targetType}/{targetId}` 无附加锚点时固定发送空 JSON 对象 `{}`。

### 多端时钟回拨或传非法 `partId` / `NaN` 导致播放进度未更新或报错

- **错误写法**：
  1. `partId` 传入含斜杠、空格或冒号的字符串（如 `"part:1"` 或 `"ep 01"`），或视频未加载出总时长时将前端 `NaN` / `-1` 序列化进请求；
  2. 切换设备后传入了早于云端记录的固定旧 `clientUpdatedAt`，误以为 `200 OK` 代表进度已被覆盖。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "history.invalid_input",
      "message": "Invalid history update parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`partId` 仅允许字母、数字、下划线与连字符（`1–64` 位），秒数与百分比必须为非负有限数值。客户端应检查 `200 OK` 响应中的 `data.accepted` 与 `data.persisted`：若 `persisted == false` 说明用户开启了无痕偏好；若 `accepted == false && persisted == true` 说明云端已有更新的进度快照（可直接提示用户是否跳转到响应回传的 `data.part.positionSeconds`）。

### 稍后再看队列满载时未引导清理或高频每秒上报触发限流

- **错误写法**：播放器在 `timeupdate` 事件中每 `200ms` 直接发起一次 HTTP `PUT`（触发 `429 history.rate_limited`），或入队遇到 `409 history.watch_later_full` 时静默丢弃提示。
- **错误响应（`409 Conflict` / `429 Too Many Requests`）**：
  ```json
  {
    "error": {
      "code": "history.watch_later_full",
      "message": "Watch-later queue has reached its maximum item limit.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：客户端播放器应按 `5–15s` 节流间隔以及暂停、拖动进度条、切换分 P、页面隐藏（`visibilitychange`）时机上报进度，遇到 `429` 时遵循 `Retry-After` 退避；稍后再看返回 `409` 时提示用户队列已满（默认 `200` 条）并提供跳转清理入口。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `history.invalid_target` | `422` | `targetType` 不属于当前接口允许的枚举，或 `targetId` / `{videoRef}` 为空、超 `128` 字符、包含 `/ \ ? #` 及控制字符 | 核对目标类型枚举表与引用标识符格式 |
| `history.invalid_input` | `422` | `partId` 不匹配 `^[a-zA-Z0-9_-]{1,64}$`、秒数或时间戳为负数、`readPercent` 超出 `[0, 100]`、字段长度超限或重排列表为空/超 `500` 项/含负位置 | 过滤前端未就绪的负数与越界值，按约束裁剪字符串 |
| `history.invalid_pagination` | `422` | `page`、`pageSize`、`sortBy`、`sortOrder` 非法或超出最大偏移窗口（附 `details` 明细） | 重置分页参数为 `page=1&pageSize=20` |
| `history.video_not_found` | `404` | 播放进度接口中的 `{videoRef}` 无法解析到有效视频 | 停止该稿件的进度轮询上报 |
| `history.progress_not_found` | `404` | 当前账号对目标视频尚无任何播放进度记录 | 从头（`0s`）开始起播，无需报错提示用户 |
| `history.consumption_not_found` | `404` | 当前账号对目标作品尚无跨体裁消费进度记录 | 按首次阅读/收听从起始位置渲染 |
| `history.watch_later_full` | `409` | 净新增稍后再看条目超出单账号队列容量上限（默认 `200` 条） | 提示稍后再看队列已满，引导移除已看完或陈旧条目 |
| `history.rate_limited` | `429` | 历史或进度写操作触发账号级速率限制（附 `Retry-After` 响应头） | 按 `Retry-After` 秒数退避并合并本地最新播放位置后单次重发 |
| `history.service_unavailable` | `503` | 存储服务、合并缓冲排空期或视频解析依赖暂时不可用 | 在播放器本地暂存最新进度时间戳，待下次节流周期重试 |
