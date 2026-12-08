# 自适应视频转码与播放清单（`domains.transcode`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

编排 DokiDoki 多分 P 视频的异步自适应码率阶梯转码（`360p` 至 `2160p60`，支持 `h264`、`hevc`、`av1`）、CMAF HLS/DASH 与纯音频播放清单签名分发、候选封面关键帧与 BlurHash 抽帧以及进度条 WebVTT 雪碧图预览，并向字幕 ASR 等兄弟扩展叶暴露 `transcode.manifests@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/videos/{videoUuid}/parts/{partId}/transcode` | `RequireActiveSession`（主创作者或已接受联合创作者） | 非幂等（每次投递独立 `jobId`）· `admission.Guarded` 限流 · 记录审计 | 为指定分 P 投递异步媒体转码作业并返回初始 `queued` 作业快照 |
| `GET /api/v1/videos/{videoUuid}/transcode-jobs` | `RequireSession`（主创作者或已接受联合创作者） | 只读 · `Cache-Control: no-store` | 分页查询稿件（或指定 `partId`）的转码作业状态、阶段与百分比进度 |
| `GET /api/v1/videos/{videoRef}/playback-manifest` | `Optional`（继承稿件可见性、合规分级与 `X-Video-Access-Token`） | 只读 · `Cache-Control: no-store`（2 小时预签名） | 获取指定分 P 的 HLS、DASH、纯音频流预签名地址与音视频轨道参数 |
| `GET /api/v1/videos/{videoUuid}/candidate-covers` | `RequireSession`（主创作者或已接受联合创作者） | 只读 · `Cache-Control: no-store`（1 小时预签名） | 获取转码抽帧生成的候选封面关键帧、`assetKey`、预览 URL 与 `blurhash` |
| `GET /api/v1/videos/{videoRef}/parts/{partId}/sprites` | `Optional`（继承稿件可见性、合规分级与 `X-Video-Access-Token`） | 只读 · `Cache-Control: no-store`（2 小时预签名） | 获取进度条悬停预览所需的 WebVTT 时间轴与拼图雪碧图预签名地址 |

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
  - `preserveHdr`、`normalizeLoudness`、`emitAudioOnly` 三项布尔指针省略时均默认开启（`true`）；其中 `emitAudioOnly: true` 生成的纯音频轨道同时供后台语音识别（`domains.subtitles` ASR）直接读取，免去重复解复用开销。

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

### 播放器自适应清单与进度条雪碧图拉取

- **预签名有效期、权益守卫与高码率档位门控**：
  - `GET /api/v1/videos/{videoRef}/playback-manifest` 与 `GET /api/v1/videos/{videoRef}/parts/{partId}/sprites` 面向观众开放，`{videoRef}` 支持 `videoId`、`DK1` 短码或 `videoUuid`；若视频配置了访问密码，须携带请求头 `X-Video-Access-Token`。
  - 对于可见性为 `sponsors_only`、`vip_only` 或 `paid` 的宿主视频，主创与已接受共创者直接放行；其他观众委派 `commerce.entitlements@1.CheckWorkAccess` 校验权益，权益服务未装配或校验拒绝时闭环返回 `403 transcode.entitlement_required`。
  - `playback-manifest` 在装配 `commerce.entitlements@1` 时调用 `GetPlaybackPolicy` 返回 `viewerIsVip`、`maxAllowedHeight`、`maxAllowedFps` 与 `allowHdr`；当观众非大会员（`viewerIsVip: false`）时，达到大会员高帧率/高分辨率阈值或要求大会员的 HDR 清晰度档位自动标注 `locked: true` 与 `requiredEntitlement: "vip"`。
  - `playback-manifest` 的查询参数 `partId` 省略时，优先定位稿件首个分 P（如 `"1"`），若首个分 P 尚无产物则自动回退至该稿件首个已完成转码的分 P。
  - 返回的 `hlsMasterUrl`、`dashManifestUrl`、`audioOnlyUrl`、`webvttUrl` 与 `spriteUrls` 均为有效期 **2 小时** 的对象存储临时预签名 URL（响应头固定 `Cache-Control: no-store`）。长视频暂停超过 `expiresAt` 后恢复播放时，播放器应重新请求 `playback-manifest` 刷新签名地址。

## 错误示范与排障

### 转码作业尚未完成时立即请求 `playback-manifest` 或 `sprites`

- **错误写法**：调用 `POST .../transcode` 收到 `201 Created` 后不等待后台作业完成，直接初始化播放器请求 `GET /api/v1/videos/{videoRef}/playback-manifest?partId=1`。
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
- **原因与正确写法**：`201` 仅代表转码作业已入队。创作端预览应先轮询 `GET /api/v1/videos/{videoUuid}/transcode-jobs` 直至 `status` 变为 `"ready"`；消费端收到 `transcode.renditions_not_found` 或 `transcode.sprites_not_found` 时应展示“高清编码处理中”占位提示或隐藏进度条缩略图预览。

### 传入含路径穿越符的 `sourceObjectKey`、`partId` 或越界 `maxHeight`

- **错误写法**：
  1. `partId` 传入 `"../1"` 或包含 `/`、`?`、`#`（触发 `422 transcode.invalid_part`）；
  2. 请求体传入 `"codecs": ["vp9"]` 或 `"maxHeight": 240`（低于最低档位 `360`）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "transcode.invalid_input",
      "message": "Invalid transcode request parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`partId` 须为不含路径分隔符的非空标识（如 `"1"`）；`sourceObjectKey` 须为合法对象存储相对键；`codecs` 仅从 `h264`、`hevc`、`av1` 中选取，`maxHeight` 须处于 `[360, 2160]` 区间内。

### 未携带权限凭据访问受限稿件的播放清单

- **错误写法**：匿名或未传 `X-Video-Access-Token` 的客户端直接拉取 `followers_only`、`password` 或 `private` 视频的 `playback-manifest`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "transcode.video_access_denied",
      "message": "Access to this video is restricted.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：预签名媒体清单签发前会严格复核宿主视频的可见性与年龄分级。请先通过视频详情接口确认访问门槛或调用解锁接口拿到 `X-Video-Access-Token`，再请求播放清单与雪碧图。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `transcode.invalid_ref` | `422` | 路径参数 `videoUuid` 或 `videoRef` 为空或超过 128 字符 | 校验视频标识参数非空且格式合法 |
| `transcode.invalid_part` | `422` | `partId` 为空、超过 64 字符、为 `.`/`..` 或包含路径/查询分隔控制字符 | 使用规范分 P 标识（如 `"1"`、`"2"`） |
| `transcode.invalid_input` | `422` | `sourceObjectKey` 非法、`codecs` 含不支持的编码或超过 3 项，或 `maxHeight` 不在 `[360, 2160]` 范围内 | 限制编码器选项为 `h264`/`hevc`/`av1` 并修正分辨率上限 |
| `transcode.invalid_pagination` | `422` | `transcode-jobs` 查询 `page`、`pageSize` 越界或偏移窗口超过 `10000` | 重置为默认分页 `page=1&pageSize=20` |
| `transcode.video_not_found` | `404` | 目标视频不存在，或视频尚未发布且调用方非主创/已接受共创者 | 提示视频不存在或已删除 |
| `transcode.renditions_not_found` | `404` | 目标视频分 P 尚未产出可用的自适应播放清单 | 提示视频正在转码处理中，稍后轮询刷新 |
| `transcode.sprites_not_found` | `404` | 目标视频分 P 尚未生成进度条预览雪碧图 | 播放器静默降级为纯时间文字进度条悬停提示 |
| `transcode.forbidden` | `403` | 非视频主创且非已接受联合创作者尝试触发转码、查看作业列表或候选封面 | 隐藏创作端转码管理与候选封面入口 |
| `transcode.video_access_denied` | `403` | 观众不满足视频的 `private`、`followers_only` 或 `password`（缺有效 `X-Video-Access-Token`）访问条件 | 按视频可见性引导登录关注或输入密码解锁 |
| `transcode.entitlement_required` | `403` | 非创作者访问 `sponsors_only`、`vip_only` 或 `paid` 视频的播放清单或雪碧图，且缺少有效赞助/大会员/付费权益或权益服务未装配 | 引导用户开通对应创作者赞助、大会员或购买付费课程/单集 |
| `transcode.rate_limited` | `429` | 触发转码作业投递 `Guarded` 频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数退避后再触发重转码 |
| `transcode.service_unavailable` | `503` | 数据库、媒体任务队列、对象存储预签名器或视频访问校验服务暂时不可用 | 提示转码或播放签名服务繁忙，稍后重试 |
