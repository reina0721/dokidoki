# 多分P弹幕、防挡蒙版与历史快照（`domains.danmaku`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理已发布视频各分P（`partId`）隔离的三类弹幕池（标准池、高级定位脚本池、保护字幕池）、幂等 `+1` 高权重点赞、经严格 XML 白名单净化的防遮挡几何 SVG/WebMask 关键帧蒙版、按 UTC 自然日回溯的历史弹幕快照、创作中心批量保护/清理及同房间实时广播（`realtime.publish@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/videos/{videoRef}/danmaku` | `Optional`（按当前观众水合 `viewerUpvoted` 并过滤个人屏蔽规则） | 只读 | 按时间窗（`fromSeconds`–`toSeconds`）、`partId`（默认 `1`）与 `pool` 拉取弹幕列表（单次上限 `2000` 条） |
| `POST /api/v1/videos/{videoRef}/danmaku` | `RequireActiveSession`（非禁言；双向拉黑、内容风控与高级池权限守卫；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 向视频发送弹幕（`partId` 默认 `1`），落库后向 `video:<videoUuid>` 房间广播实时帧 |
| `GET /api/v1/videos/{videoRef}/parts/{partId}/danmaku` | `Optional`（过滤观众个人拉黑与关键词/正则屏蔽） | 只读 | 拉取指定分P `{partId}`（`1–10000`）隔离池内的时间序弹幕列表 |
| `POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku` | `RequireActiveSession`（非禁言；双向拉黑、内容风控与高级池权限守卫；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 · `Cache-Control: no-store` | 向指定分P `{partId}` 弹幕池发送弹幕并触发同房间实时广播 |
| `DELETE /api/v1/danmaku/{danmakuId}` | `RequireSession`（仅弹幕发送者本人或目标视频作者；Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 · `Cache-Control: no-store` | 撤回自身发送的弹幕或清理本人稿件下的弹幕，归档至 `removed-danmakus` |
| `GET /api/v1/admin/danmaku` | `RequirePermission("admin.danmaku.moderate")`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 管理端全站弹幕巡查流（含发送者 `authorUid`，支持按稿件、分P、池类别、用户与关键词筛选） |
| `POST /api/v1/admin/danmaku/batch-delete` | `RequirePermission("admin.danmaku.moderate")`（Cookie / 会话 Bearer） | 非幂等（单批 `1–100` 条）· `Cache-Control: no-store` | 管理端跨稿件批量删除违规弹幕并归档至 `removed-danmakus`，写入 `danmaku.admin.batch_delete` 审计 |
| `DELETE /api/v1/admin/danmaku/{danmakuId}` | `RequirePermission("admin.danmaku.moderate")`（Cookie / 会话 Bearer） | 非幂等 · `Cache-Control: no-store` | 管理端删除任意弹幕并写入 `danmaku.admin.delete` 审计记录 |
| `POST /api/v1/admin/danmaku/migrate-parts` | `RequirePermission("admin.danmaku.moderate")`（Cookie / 会话 Bearer） | 幂等批处理 · `Cache-Control: no-store` | 将缺失 `partId` 的存量弹幕分批回填为 `partId = 1`，记录 `danmaku.admin.migrate_parts` 审计 |
| `PUT /api/v1/danmaku/{danmakuId}/upvote` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等 `+1` · `admission.Interaction` 限流 · `Cache-Control: no-store` | 对弹幕幂等点赞（`+1`），返回最新 `upvoteCount` 与 `highWeight` 标记 |
| `DELETE /api/v1/danmaku/{danmakuId}/upvote` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等撤回（返回 `200 OK`）· `admission.Interaction` 限流 · `Cache-Control: no-store` | 幂等取消本人对弹幕的点赞，在 `200 OK` 信封中返回更新后的点赞状态 |
| `PUT /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks` | `RequireActiveSession`（视频作者或具备 `admin.danmaku.moderate` 角色） | 幂等分段更新 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 上传或整组替换经 XML 白名单净化的防挡几何 SVG/WebMask 关键帧分段，记录 `danmaku.mask.upsert` 审计 |
| `GET /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks` | `Optional` | 只读 · `Cache-Control: public, max-age=60` + 强 `ETag` | 按毫秒区间（`fromMs`–`toMs`）拉取分P防挡蒙版分段，携带匹配 `If-None-Match` 时返回 `304 Not Modified` |
| `POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks/generate` | `RequireActiveSession`（视频作者或具备 `admin.danmaku.moderate` 角色） | 去重入队（在途重复返回 `409`）· `admission.Guarded` 限流 · `Cache-Control: no-store` | 异步投递人像/字幕防遮挡基线蒙版生成任务（`danmaku.generate-mask`），记录 `danmaku.mask.generate` 审计 |
| `GET /api/v1/videos/{videoRef}/danmaku/history/dates` | `Optional` | 只读 | 按自然日倒序列出指定视频分P存在历史弹幕的 UTC 日期与每日条数（上限 `366` 天） |
| `GET /api/v1/videos/{videoRef}/danmaku/history` | `Optional`（过滤观众个人屏蔽规则） | 只读 | 按必填 `date=YYYY-MM-DD` 加载截至该 UTC 自然日结束时刻的历史弹幕快照 |
| `GET /api/v1/studio/danmaku` | `RequireSession` | 只读 · `Cache-Control: no-store` | 创作中心跨本人名下稿件按 `videoRef`、`partId`、`pool` 与关键词 `q` 分页检索弹幕 |
| `POST /api/v1/studio/danmaku/batch-action` | `RequireActiveSession`（校验全部命中弹幕所属视频均归属当前创作者） | 幂等/批处理（单批 `1–100` 条）· `admission.Guarded` 限流 · `Cache-Control: no-store` | 创作中心批量删除（`delete`）、移入保护池（`protect`）或移回标准池（`unprotect`） |

## 能力详解与调用示例

### 多分P隔离、三类弹幕池配额、高权重 `+1` 点赞与实时广播

- **分P寻址（`partId`）**：单P与多P稿件统一通过 `1–10000` 的正整数 `partId` 隔离弹幕与蒙版。调用 `/api/v1/videos/{videoRef}/parts/{partId}/danmaku` 时，若请求体同时带了非零 `partId`，其值必须与路径 `{partId}` 一致；调用不带 `/parts/{partId}` 的简写路由时默认读写 `partId = 1`。
- **三类弹幕池（`pool`）准入、配额与淘汰保护**（配额阈值支持在 `runtimecfg` 的 `danmaku` 命名空间热更新）：

  | `pool` 值 | 发送权限门槛 | `script` 字段要求 | 默认容量 / 配额上限 | 满池处置策略 |
  |---|---|---|---|---|
  | `standard`（默认） | 任意非禁言登录用户（未与作者互拉黑） | 禁止携带（非空返回 `422`） | 每分P `5000` 条（`standardPoolLimitPerPart`） | 按 `createdAt` 先进先出淘汰最早的标准池弹幕（单次最多淘汰 `50` 条），**绝不波及高级脚本池与保护字幕池** |
  | `advanced_script` | 视频作者本人、具备 `danmaku.advanced_script.emit` / `admin.danmaku.moderate` 权限，或拥有 `advancedScriptAllowedRoles`（默认含 `creator_verified`、`danmaku_scripter`、`admin`） | **必填**（坐标 `[-100, 200]`、旋转 `[-360, 360]`、时长 `100–30000ms`、`zIndex` `0–1000`） | 每视频分P `100` 条、单用户 `20` 条 | 超额拒绝并返回 `409 danmaku.quota_exceeded` |
  | `subtitle_protected` | 视频作者本人，或具备 `danmaku.subtitle_pool.emit` / `admin.danmaku.moderate` 权限（创作者亦可在 Studio 通过 `protect` 批量转入） | 禁止携带 | 每视频分P `500` 条（`protectedSubtitleQuotaPerVideo`） | 免受标准池滚动淘汰，超额返回 `409 danmaku.quota_exceeded` |

- **内容风控与同房间实时推送**：发送文本（`1–200` Unicode 字符）在落库前经 `contentfilter.checker@1` 检测（命中拦截或静默进审策略直接返回 `422 danmaku.content_rejected`，命中掩码脱敏则落库脱敏文本）。持久化成功后，服务端尽力向 `video:<videoUuid>` 实时频道广播 `danmaku.new` 事件帧，同在观看该稿件的在线播放器无需轮询即可即时渲染新弹幕（注意按当前分P `partId` 过滤渲染）。
- **`+1` 点赞与 `highWeight` 视觉加权**：`PUT` 与 `DELETE /api/v1/danmaku/{danmakuId}/upvote` 均为无请求体的幂等接口，且**两者成功均返回 `200 OK` 及最新 `UpvoteData`**。当 `upvoteCount >= highUpvoteThreshold`（默认 `10`）时响应标记 `highWeight: true`，播放器在同屏高密度抽稀时优先保留高权重弹幕。

请求示例（向第 2 分P发送高级定位脚本弹幕）：

```http
POST /api/v1/videos/DK1a2B3c4D/parts/2/danmaku HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "timeSeconds": 42.5,
  "text": "Chapter 02 · 星海序曲",
  "color": "#FFD166",
  "mode": "top",
  "fontSize": "large",
  "enableRainbow": false,
  "pool": "advanced_script",
  "script": {
    "x": 50,
    "y": 15,
    "endX": 50,
    "endY": 18,
    "durationMs": 4500,
    "opacity": 0.95,
    "fontFamily": "Noto Sans",
    "zIndex": 20,
    "anchor": "top_center",
    "rotationDeg": 0
  }
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "danmakuId": "0194a1c0-8b10-7000-9d21-1f2e3d4c5b6a",
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "partId": 2,
    "timeSeconds": 42.5,
    "text": "Chapter 02 · 星海序曲",
    "color": "#FFD166",
    "mode": "top",
    "fontSize": "large",
    "pool": "advanced_script",
    "script": {
      "x": 50,
      "y": 15,
      "endX": 50,
      "endY": 18,
      "durationMs": 4500,
      "opacity": 0.95,
      "fontFamily": "Noto Sans",
      "zIndex": 20,
      "anchor": "top_center",
      "rotationDeg": 0
    },
    "upvoteCount": 0,
    "dayKey": "2026-12-07",
    "createdAt": "2026-12-07T12:10:00Z"
  }
}
```

### 防遮挡 SVG/WebMask 关键帧蒙版、历史日期快照与 Studio 批量治理

- **防遮挡蒙版双通道（自定义上传与异步基线生成）**：
  - 视频作者或管理员可通过 `PUT /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks` 按 `segmentIndex` 增量更新或全量替换（`replaceAll: true`）蒙版（单次 `1–120` 个分段，每分段 `1–240` 帧，每帧 `timeMs` 落在 `[startMs, endMs]` 内且 `svg` 不超过 `64 KiB`）。`masksvg.Sanitize` 仅放行纯几何图形元素（`svg`、`g`、`defs`、`mask`、`clipPath`、`path`、`rect`、`circle`、`ellipse`、`polygon`、`polyline`、`line`）与几何/填充属性，拒绝一切脚本、事件属性、`style`、文本节点或外部 URI。
  - 若需显式生成静态几何安全区基线模板，可调用 `POST .../danmaku-masks/generate`（传 `durationMs`、`mode`：`subtitle_safe` | `center_portrait` | `combined` 及 `useBaseline: true`）按 `danmaku-mask:<videoUuid>:<partId>` 去重投递后台生成任务；未装配真实视频人像分割引擎且未显式开启 `useBaseline: true` 的自动任务将静默跳过，绝不写入伪造静态遮罩。
  - 播放器按播放进度调用 `GET .../danmaku-masks?fromMs=0&toMs=60000` 并缓存返回的强 `ETag`（如 `"dm-mask-v3-..."`），复访时携带 `If-None-Match` 可直接命中 `304 Not Modified`。
- **历史自然日快照回溯**：播放器“历史弹幕日历”先调用 `GET /api/v1/videos/{videoRef}/danmaku/history/dates?partId=1` 渲染有弹幕记录的 UTC 日期列表，用户点选具体某天后调用 `GET /api/v1/videos/{videoRef}/danmaku/history?date=2026-12-07&partId=1` 加载截至当日 `24:00:00 UTC` 前发出的历史弹幕截面。
- **创作中心原子所有权批量操作**：`POST /api/v1/studio/danmaku/batch-action` 单批接受 `1–100` 个去重 `danmakuIds`。服务端在执行任何写操作前会逐一核验命中弹幕关联的全部 `videoUuid` 是否归属当前创作者——只要混入任何一条他人稿件的弹幕，整批操作立即原子拒绝并返回 `403 danmaku.forbidden`。

## 错误示范与排障

### 向普通标准池发送 `script` 载荷或在高级脚本池漏传 `script`

- **错误写法**：未将 `pool` 设为 `"advanced_script"`（默认落入 `"standard"`），却在请求体中附带了 `script` 定位参数；或指定了 `"pool": "advanced_script"` 却传了越界 `durationMs`（如 `60000` 超过 `30000ms` 上限）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "danmaku.invalid_script",
      "message": "Invalid positioned script danmaku parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`script` 字段与 `pool == "advanced_script"` 严格绑定——标准池与保护字幕池请求严禁附带 `script` 属性；发送高级脚本弹幕时须同时确认当前账号具备 `danmaku.advanced_script.emit` 权限（或为该视频作者/允许角色），否则将返回 `403 danmaku.pool_forbidden`。

### 上传的防挡 SVG 蒙版包含 `style` 属性、`<text>` 节点或外部链接

- **错误写法**：直接将图形软件导出的带内联 `style="fill:#000"`、`<?xml ...?>` 声明或 `xlink:href` 的原始 SVG 填入 `keyframes[].svg` 上传。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "danmaku.invalid_mask",
      "message": "Danmaku mask payload is invalid or contains unsafe SVG content.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：为彻底阻断存储型 XSS 与外部资源探测，蒙版净化器拒收 XML 处理指令、`<!DOCTYPE`、`style`、`href` 及一切文本节点。上传前请在工具链中剥离 XML 头并将样式展开为显式属性（如 `fill="#000000" fill-opacity="1"`），仅保留纯几何路径标签。

### 路径 `{partId}` 与请求体 `partId` 不一致或重复点击异步蒙版生成

- **错误写法**：
  1. 请求 `POST /api/v1/videos/DK1a2B3c4D/parts/2/danmaku`，但 JSON 体仍硬编码了 `"partId": 1`（返回 `422 danmaku.invalid_part`）；
  2. 在后台基线蒙版生成任务尚未完成时再次点击调用 `POST .../danmaku-masks/generate`（返回 `409 danmaku.mask_job_exists`）。
- **正确写法**：调用 `/parts/{partId}/danmaku` 分P路由时直接省略请求体中的 `partId` 字段；收到 `409 danmaku.mask_job_exists` 时提示用户后台正在生成中，轮询 `GET .../danmaku-masks` 观察 `version` 递增即可。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `danmaku.invalid_ref` | `422` | 路径参数 `{videoRef}` 为空白字符串 | 校验视频标识非空后再发起请求 |
| `danmaku.invalid_part` | `422` | `partId` 非整数、超出 `[1, 10000]`，或请求体 `partId` 与路径 `{partId}` 不一致 | 校验分P号在有效区间，分P路由省略请求体 `partId` |
| `danmaku.invalid_input` | `422` | `text` 为空或超 `200` 字符、`timeSeconds < 0`、`color` 非 `#RRGGBB`、`mode`/`fontSize`/`pool` 枚举非法、`danmakuId` 为空、Studio `q > 100` 字符，或迁移/蒙版生成参数越界 | 按枚举与数值区间校验弹幕参数 |
| `danmaku.invalid_script` | `422` | `advanced_script` 池缺失或越界传参 `script`（坐标/时长/透明度/层级/锚点/字体不合规），或非脚本池误传 `script` | 非脚本池移除 `script` 字段；脚本池按坐标与 `100–30000ms` 时长裁剪 |
| `danmaku.content_rejected` | `422` | 弹幕正文命中内容安全风控（`contentfilter.checker@1`）拦截或进审规则 | 提示用户修改敏感词后重新发送 |
| `danmaku.invalid_range` | `422` | `fromSeconds` / `toSeconds` / `fromMs` / `toMs` 为负、起点大于终点，或 `limit` 超出对应端点上限 | 修正查询时间窗口与 `limit` 范围 |
| `danmaku.invalid_date` | `422` | `/danmaku/history` 缺失 `date` 参数或格式不是合法的 `YYYY-MM-DD` | 优先从 `/history/dates` 返回的日期列表中取值传参 |
| `danmaku.invalid_pagination` | `422` | `/studio/danmaku` 的 `page` 或 `pageSize`（`1–100`）越界 | 重置为 `page=1&pageSize=20` |
| `danmaku.invalid_mask` | `422` | 蒙版 `format` 非 `svg`/`webmask`、分段为空或超 `120` 段、时间轴不满足 `0 <= startMs <= timeMs <= endMs`、单帧超 `64 KiB` 或含不安全 SVG 元素/属性 | 净化为白名单纯几何 SVG 并校验分段起止毫秒时间戳 |
| `danmaku.invalid_batch` | `422` | `/studio/danmaku/batch-action` 的 `action` 不属于 `delete`/`protect`/`unprotect`，或有效 `danmakuIds` 数量不在 `1–100` 之间 | 按每批最多 `100` 条拆分请求并校验 `action` 枚举 |
| `danmaku.video_not_found` | `404` | `{videoRef}` 对应的视频不存在或尚未正式发布 | 提示视频不存在或未开放弹幕 |
| `danmaku.not_found` | `404` | 指定 `{danmakuId}` 不存在或已被删除 | 从本地弹幕轨道与列表中移除该条目 |
| `danmaku.blocked` | `403` | 当前用户与视频作者之间存在双向拉黑关系 | 提示由于拉黑限制无法在该视频发送弹幕 |
| `danmaku.pool_forbidden` | `403` | 当前账号无权向 `advanced_script` 或 `subtitle_protected` 特权弹幕池投稿 | 切换回 `standard` 标准池发送，或校验创作者/脚本师权限 |
| `danmaku.forbidden` | `403` | 非本人且非视频作者尝试删弹幕、非作者/管理员操作蒙版，或在 Studio 查询/批量操作他人视频的弹幕 | 仅对本人发送或本人稿件下的弹幕暴露管理操作 |
| `danmaku.quota_exceeded` | `409` | `advanced_script` 或 `subtitle_protected` 池已达单分P或单用户配额上限 | 清理旧脚本/保护弹幕释放配额，或改投 `standard` 池 |
| `danmaku.mask_job_exists` | `409` | 同一 `(videoUuid, partId)` 已有未完成的异步基线蒙版生成任务 | 禁用重复点击，等待现有后台任务完成后刷新蒙版 |
| `danmaku.rate_limited` | `429` | 发弹幕、删弹幕、点赞、蒙版更新或批量操作触发账号级频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数展示发送冷却倒计时 |
| `danmaku.jobs_unavailable` | `503` | 后台任务入队器未装配或队列暂时不可用 | 提示自动蒙版生成暂不可用，稍后重试或改用 `PUT` 直接上传蒙版 |
| `danmaku.service_unavailable` | `503` | 弹幕存储层或下游依赖服务暂时不可用 | 保留弹幕输入框内容并提示稍后重试 |
