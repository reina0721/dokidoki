# 自适应视频转码与播放清单（`domains.transcode`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

编排 DokiDoki 多分 P 视频的异步自适应码率阶梯转码（`360p` 至 `2160p60`，支持 `h264`、`hevc`、`av1`）、前缀作用域 HMAC 签名 CMAF HLS/DASH 与纯音频流分发、大会员高码率/HDR 服务端门控、候选封面关键帧与 BlurHash 抽帧以及进度条 WebVTT 雪碧图预览，并向字幕 ASR 等兄弟扩展叶暴露 `transcode.manifests@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/videos/{videoUuid}/parts/{partId}/transcode` | `RequireActiveSession`（主创作者或已接受联合创作者） | 非幂等（每次投递独立 `jobId`）· `admission.Guarded` 限流 · 记录审计 | 为指定分 P 投递异步媒体转码作业并返回初始 `queued` 作业快照 |
| `GET /api/v1/videos/{videoUuid}/transcode-jobs` | `RequireSession`（主创作者或已接受联合创作者） | 只读 · `Cache-Control: no-store` | 分页查询稿件（或指定 `partId`）的转码作业状态、阶段与百分比进度 |
| `GET /api/v1/videos/{videoRef}/playback-manifest` | `Optional`（继承稿件可见性、合规分级与 `X-Video-Access-Token`） | 只读 · `Cache-Control: no-store`（签发 2 小时流令牌） | 获取指定分 P 的前缀签名 HLS、DASH、纯音频清单地址、清晰度锁态与音视频轨道参数 |
| `GET /api/v1/videos/{videoUuid}/candidate-covers` | `RequireSession`（主创作者或已接受联合创作者） | 只读 · `Cache-Control: no-store`（1 小时预签名） | 获取转码抽帧生成的候选封面关键帧、`assetKey`、预览 URL 与 `blurhash` |
| `GET /api/v1/videos/{videoRef}/parts/{partId}/sprites` | `Optional`（继承稿件可见性、合规分级与 `X-Video-Access-Token`） | 只读 · `Cache-Control: no-store`（签发 2 小时流令牌） | 获取进度条悬停预览所需的前缀签名 WebVTT 时间轴与拼图雪碧图地址 |
| `GET /api/v1/videos/stream/{token}/{subpath...}` | 公开路径令牌鉴权（HMAC-SHA256 校验前缀、有效期与 VIP 清晰度锁，`Streaming: true`） | 只读 · 支持 `Range`（`206`）· 清单 `max-age=300` / 分片 `max-age=3600, immutable` | 按签名目录前缀流式读取主清单、相对路径子播放列表、`.m4s` 分片及 `.vtt`/`.webp` 雪碧图 |
| `GET /api/v1/admin/videos/{videoRef}/playback` | `RequirePermission("admin.videos.moderate")` | 只读 · `Cache-Control: no-store` | 管理端审片播放清单（支持 `pending`/非公开稿件，无清晰度锁并提供原片受控预览回退地址） |
| `GET /api/v1/admin/transcode/jobs` | `RequirePermission("admin.videos.moderate")` | 只读 · `Cache-Control: no-store` | 全局分页检索跨稿件的 `queued`/`processing`/`ready`/`failed` 转码作业队列 |
| `POST /api/v1/admin/videos/{videoUuid}/parts/{partId}/transcode` | `RequirePermission("admin.videos.moderate")` | 非幂等 · 记录审计 | 管理端为任意稿件分 P 触发或重投异步转码作业（可自动从分 P 源链接解析 `sourceObjectKey`） |

## 能力详解与调用示例

### 异步自适应码率转码与候选封面回填时序

- **创作端触发与轮询流程**：
  1. 完成原始视频流上传后，主创或已接受共创者调用 `POST /api/v1/videos/{videoUuid}/parts/{partId}/transcode`，提交对象存储源键 `sourceObjectKey` 及编码参数；
  2. 服务端落库 `queued` 作业并向媒体队列 `jobs.QueueMedia` 投递最多重试 3 次的后台任务，同时发出 `transcode.job.trigger` 审计记录；
  3. 创作端轮询 `GET /api/v1/videos/{videoUuid}/transcode-jobs?partId=1` 跟踪 `status`（`queued` → `processing` → `ready` / `failed`）、`stage` 与 `progressPct`（`0–100`）；
  4. 转码进入 `ready` 后，创作端可调用 `GET /api/v1/videos/{videoUuid}/candidate-covers?partId=1` 展示带 `blurhash` 占位的候选封面，用户选中后将其 `assetKey` 通过 `PATCH /api/v1/videos/{videoUuid}` 写入稿件 `cover` 字段。
- **编码阶梯与默认开关**：
  - `codecs`：去重后最多 3 项，取值范围 `["h264", "hevc", "av1"]`，省略时默认 `["h264"]`；启用多编码时清晰度档位名自动带编码后缀（如 `1080p60_hevc`），并按 `hevc`（`75%`）、`av1`（`65%`）相对 `h264` 基准码率自动折算目标码率；
  - `maxHeight`：最高垂直分辨率上限，范围 `360–2160`，省略或传 `0` 时默认 `2160`（覆盖 `360p`、`480p`、`720p`、`1080p`、`1080p60`、`1440p60`、`2160p60` 七档阶梯中不超过上限的档位）；
  - `preserveHdr`、`normalizeLoudness`、`emitAudioOnly` 三项布尔指针省略时均默认开启（`true`）。

请求示例（触发 4K60 双编码 HDR 转码）：

```http
POST /api/v1/videos/0194a1b0-7c42-7000-8a10-3d2e1f004b12/parts/1/transcode HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "sourceObjectKey": "raw-uploads/10086/0194a1b0-p1.mp4",
  "codecs": ["h264", "av1"],
  "maxHeight": 2160,
  "preserveHdr": true,
  "normalizeLoudness": true,
  "emitAudioOnly": true
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "jobId": "0194a215-6e20-7000-8c01-9a7b3d2e1f04",
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "partId": "1",
    "sourceObjectKey": "raw-uploads/10086/0194a1b0-p1.mp4",
    "codecs": ["h264", "av1"],
    "maxHeight": 2160,
    "preserveHdr": true,
    "normalizeLoudness": true,
    "emitAudioOnly": true,
    "status": "queued",
    "progressPct": 0,
    "stage": "queued",
    "createdAt": "2026-12-07T12:20:00Z",
    "updatedAt": "2026-12-07T12:20:00Z"
  }
}
```

### 前缀签名流式播放、相对路径解析与服务端大会员清晰度门控

- **多步播放调用时序**：
  1. 播放器调用 `GET /api/v1/videos/{videoRef}/playback-manifest`（与可选 `GET /api/v1/videos/{videoRef}/parts/{partId}/sprites`），`{videoRef}` 支持 `videoId`、`DK1` 短码或 `videoUuid`；若视频可见性为 `password` 须附带 `X-Video-Access-Token`，若为 `sponsors_only` / `vip_only` / `paid` 则由 `commerce.entitlements@1.CheckWorkAccess` 闭环核验（拒绝返回 `403 transcode.entitlement_required`）；
  2. 接口返回形如 `/api/v1/videos/stream/{token}/master.m3u8`、`/api/v1/videos/stream/{token}/manifest.mpd`、`/api/v1/videos/stream/{token}/audio_only.m3u8` 与 `/api/v1/videos/stream/{spriteToken}/sprites.vtt` 的同源前缀签名路径（有效期 **2 小时**）；
  3. 浏览器原生 HLS、`hls.js`、`dash.js` 与进度条预览组件在加载主清单或 `sprites.vtt` 后，将其内部相对 URI（如 `video_1080p/playlist.m3u8`、`video_1080p/init.mp4`、`video_1080p/seg_000.m4s`、`audio_0/seg_000.m4s`、`sprite_0.webp#xywh=...`）自动解析到同一 `/api/v1/videos/stream/{token}/...` 前缀下无缝拉取，兼容本地磁盘与私有 S3 存储且无需逐片预签名；
  4. 分片请求可携带 `Range: bytes=start-end` 获取 `206 Partial Content`（附 `Content-Range` 与 `Accept-Ranges: bytes`）；清单与 `.vtt` 返回 `Cache-Control: private, max-age=300`，CMAF 分片与雪碧图返回 `Cache-Control: private, max-age=3600, immutable`。长视频暂停超过 `expiresAt` 后恢复播放时，重新请求 `playback-manifest` 刷新 `{token}`。
- **大会员高码率 / 4K / HDR 双重服务端强门控**：
  - `token` 的 HMAC-SHA256 签名载荷绑定对象目录前缀 `p`（限定于 `renditions/.../` 或 `sprites/.../`）、高画质授权位 `hq`（`allowHQ`）、受锁清晰度列表 `lt` 与过期秒级时间戳 `exp`。
  - 当观众无高画质大会员权益（`!allowHQ`）时，`playback-manifest` 响应中受限档位标记 `locked: true` 与 `requiredEntitlement: "vip"`；同时流端点在返回 `master.m3u8` 与 `manifest.mpd` 时**动态剔除**受锁的 4K / 高帧率 / HDR `#EXT-X-STREAM-INF` 及 `<Representation>` 块，使播放器 ABR 平滑在 `<=1080p` 解锁档位内自动选流而不会中途撞上 `403` 断流；若客户端手工拼接路径越权直连受锁分片目录，服务端立即拦截返回 `403 transcode.high_quality_locked`。

## 错误示范与排障

### 非大会员令牌越权直连受锁的 4K / HDR 分片路径

- **错误写法**：非大会员客户端忽略 `renditions[].locked: true` 与过滤后的 `master.m3u8`，使用非 VIP 流令牌手动拼接请求 `/api/v1/videos/stream/{nonVipToken}/video_2160p60/seg_000.m4s`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "transcode.high_quality_locked",
      "message": "VIP membership is required to stream this high-quality or HDR rendition.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：流令牌签名内嵌了 `allowHQ` 与受锁档位集合，服务端对清单裁剪与分片读取实施一致的权限校验。播放器在用户点击带 `locked: true` 的画质选项时应弹出大会员开通引导，待开通成功后重新调用 `GET /api/v1/videos/{videoRef}/playback-manifest` 换取 `allowHQ: true` 的新流令牌。

### 复用过期流令牌或在流路径中混入路径穿越字符

- **错误写法**：
  1. 视频页面挂起超过 2 小时（已过 `expiresAt`）后仍用旧 `{token}` 拉取后续 `.m4s` 分片（返回 `401 transcode.stream_token_expired`；篡改签名则返回 `401 transcode.stream_token_invalid`）；
  2. 在 `{subpath...}` 中传入 `..`、`%2e%2e`、`\` 或空子路径试图越出签名目录前缀（返回 `400 transcode.invalid_stream_path`）。
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "transcode.stream_token_expired",
      "message": "Playback stream token has expired.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：播放器捕获流端点的 `401 transcode.stream_token_expired`（或在距离 `expiresAt` 不足 5 分钟时主动预刷新）后，应重新请求 `playback-manifest` 并无缝热替换当前播放时间点的流地址；所有子资源请求必须保持清单内声明的规范相对路径。

### 转码作业尚未完成或未携带权限凭据访问受限稿件播放清单

- **错误写法**：调用 `POST .../transcode` 后立即请求 `playback-manifest`（返回 `404 transcode.renditions_not_found`），或匿名未带 `X-Video-Access-Token` 访问 `password` / `followers_only` / `private` 稿件（返回 `403 transcode.video_access_denied`）。
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "transcode.renditions_not_found",
      "message": "Playback manifest is not available yet for this video part.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：创作端应轮询 `transcode-jobs` 直至 `status == "ready"`；观众端应先完成视频访问解锁或关注校验后再拉取播放清单与雪碧图。

### 传入非法 `partId`、`sourceObjectKey` 或越界 `maxHeight`

- **错误写法**：`partId` 含 `/` 或 `..`（触发 `422 transcode.invalid_part`），或请求体传 `"codecs": ["vp9"]`、`"maxHeight": 240`（触发 `422 transcode.invalid_input`）。
- **原因与正确写法**：`partId` 须为不含路径分隔符的非空标识；`codecs` 仅从 `h264`、`hevc`、`av1` 中选取，`maxHeight` 须处于 `[360, 2160]` 区间内。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `transcode.invalid_stream_path` | `400` | 流路径 `{subpath...}` 为空、含前导/尾随 `/`、`\`、`..`（含百分号编码）或组合后非合法对象键 | 仅按主清单或 WebVTT 声明的规范相对 URI 发起分片与雪碧图请求 |
| `transcode.stream_token_invalid` | `401` | 流路径 `{token}` 缺失、格式损坏、HMAC-SHA256 验签失败或前缀超出媒体流白名单 | 重新请求 `playback-manifest` 或 `sprites` 获取服务端签发的合法地址 |
| `transcode.stream_token_expired` | `401` | 流路径 `{token}` 签名合法但当前时间已达到或超过 `exp` 有效期 | 自动重新调用 `playback-manifest` / `sprites` 刷新签名令牌并续播 |
| `transcode.forbidden` | `403` | 非视频主创且非已接受联合创作者尝试触发转码、查看作业列表或候选封面 | 隐藏创作端转码管理与候选封面入口 |
| `transcode.video_access_denied` | `403` | 观众不满足视频的 `private`、`followers_only` 或 `password`（缺有效 `X-Video-Access-Token`）访问条件 | 按视频可见性引导登录关注或输入密码解锁 |
| `transcode.entitlement_required` | `403` | 非创作者访问 `sponsors_only`、`vip_only` 或 `paid` 视频的播放清单或雪碧图，且缺少有效权益或权益服务未装配 | 引导用户开通对应创作者赞助、大会员或购买付费作品 |
| `transcode.high_quality_locked` | `403` | 携带 `!allowHQ` 非大会员流令牌直接请求受锁的高分辨率（`>1080p` / `4K`）、高帧率或 `HDR` 分片/子清单 | 降级切换至已解锁清晰度播放，或引导开通大会员后刷新播放清单 |
| `transcode.video_not_found` | `404` | 目标视频不存在，或视频尚未发布且调用方非主创/已接受共创者 | 提示视频不存在或已删除 |
| `transcode.renditions_not_found` | `404` | 目标视频分 P 尚未产出可用的自适应播放清单 | 提示视频正在转码处理中，稍后轮询刷新 |
| `transcode.sprites_not_found` | `404` | 目标视频分 P 尚未生成进度条预览雪碧图 | 播放器静默降级为纯时间文字进度条悬停提示 |
| `transcode.stream_not_found` | `404` | 有效流令牌前缀下的目标播放清单、CMAF 分片或雪碧图文件不存在 | 检查分片序号是否越界，必要时刷新播放清单 |
| `transcode.range_not_satisfiable` | `416` | 请求头 `Range` 语法非法、包含多段范围或起始偏移超出目标分片字节总长 | 移除非法 `Range` 头或按 `Content-Range` 返回的总长度重算区间 |
| `transcode.invalid_ref` | `422` | 路径参数 `videoUuid` 或 `videoRef` 为空或超过 128 字符 | 校验视频标识参数非空且格式合法 |
| `transcode.invalid_part` | `422` | `partId` 为空、超过 64 字符、为 `.`/`..` 或包含路径/查询分隔控制字符 | 使用规范分 P 标识（如 `"1"`、`"2"`） |
| `transcode.invalid_input` | `422` | `sourceObjectKey` 非法、`codecs` 含不支持的编码或超过 3 项，或 `maxHeight` 不在 `[360, 2160]` 范围内 | 限制编码器选项为 `h264`/`hevc`/`av1` 并修正分辨率上限 |
| `transcode.invalid_pagination` | `422` | `transcode-jobs` 查询 `page`、`pageSize` 越界或偏移窗口超过 `10000` | 重置为默认分页 `page=1&pageSize=20` |
| `transcode.rate_limited` | `429` | 触发转码作业投递 `Guarded` 频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数退避后再触发重转码 |
| `transcode.service_unavailable` | `503` | 数据库、媒体任务队列、对象存储或视频访问校验服务暂时不可用 | 提示转码或播放流服务繁忙，稍后重试 |
