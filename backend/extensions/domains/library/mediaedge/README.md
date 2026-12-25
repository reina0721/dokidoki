# 媒体直传边缘与衍生元数据（`domains.mediaedge`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载媒体资产的分片直传会话编排（兼容 S3/R2/MinIO 与本地存储驱动）、本地签名令牌流式上传与 `Range` 字节范围下载，以及异步图片衍生规格（`BlurHash`、`WebP`、`AVIF`）元数据查询，消费 `assets.multipart@1`、`assets.metadata@1`、`storage.objects@1` 与 `storage.local-tokens@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/media/upload-policy` | `Optional`（按当前登录角色解析 `member`/`creator`/`vip`/`admin` 等级） | 只读 · `Cache-Control: no-store` | 获取当前用户等级生效的全用途上传体积上限、MIME 白名单、推荐分片大小、单批最大预签名分片数与生效传输模式（`auto`/`proxy`/`direct`） |
| `POST /api/v1/media/multipart-uploads` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `BeginSigningWithRetry` 账号级签名限流 · `Cache-Control: no-store` | 校验等级上传配额与 MIME 白名单后初始化分片上传会话，预留 `assetKey` 并分配会话 `uploadId`（`UUIDv7`） |
| `GET /api/v1/media/multipart-uploads/{uploadId}` | `RequireActiveSession`（严格校验会话归属） | 只读 · `Cache-Control: no-store` | 查询本人仍处于 `open` 状态的分片会话已持久化确认的分片列表（`partNumber`、`etag`、`sizeBytes`）与过期时间，供 Web / 桌面端 / 移动端断网或杀后台后断点续传 |
| `POST /api/v1/media/multipart-uploads/{uploadId}/parts` | `RequireActiveSession`（校验会话归属与 `Origin`） | 幂等签发 · `Cache-Control: no-store` | 为指定 `partNumber`（`1–10000`）签发单分片预签名上传地址与附加请求头 |
| `POST /api/v1/media/multipart-uploads/{uploadId}/parts/batch` | `RequireActiveSession`（校验会话归属与 `Origin`） | 幂等签发 · `Cache-Control: no-store` | 单次往返批量签发最多 `maxBatchSignParts`（默认 `50`）个分片预签名上传授权，消除逐片串行网络往返 |
| `POST /api/v1/media/multipart-uploads/{uploadId}/complete` | `RequireActiveSession`（校验会话归属与 `Origin`） | 非幂等（完结后会话转为 `completed`） | 提交各分片 `partNumber` 与 `etag` 合并对象；图片类用途自动入队异步衍生处理 |
| `DELETE /api/v1/media/multipart-uploads/{uploadId}` | `RequireActiveSession`（校验会话归属与 `Origin`） | 非幂等（重复中止返回 `404`） | 中止仍处于 `open` 状态的分片会话并释放底层暂存分片 |
| `PUT /api/v1/media/direct/{token}` | URL 路径签名上传令牌（无需会话凭据） | 幂等覆盖 · 流式空闲读写超时扩展 | 同源流式中继与本地存储驱动的单次直传或单分片二进制字节写入入口，返回 `ETag` 响应头与载荷 |
| `GET /api/v1/media/objects/{token}` | URL 路径签名下载令牌（无需会话凭据） | 只读 · 流式 `5min` 写超时扩展 | 本地存储驱动的对象流与单段 `Range`（`206 Partial Content`）媒体下载入口 |
| `GET /api/v1/media/assets/{assetKey}` | `Optional`（匿名或携带会话均可访问） | 只读 | 按 `assetKey` 查询异步图片处理产出的宽高、`blurhash` 与多规格衍生变体列表 |
| `GET /api/v1/admin/media/preview` | `RequirePermission("admin.media.preview")` | 只读 · `Cache-Control: private, max-age=300` · 支持 `Range` | 管理后台受控预览与视频流审片端点，按 `assetKey`（及可选衍生规格 `variant`）返回私有字节流，不向公网匿名暴露审核附件 |

## 能力详解与调用示例

### 分片直传编排与会话生命周期

- **前置条件与调用时序**：
  大体积视频流、字幕或高分辨率图片采用四步直传编排，业务写接口本身不中转大文件字节：
  1. **初始化会话**：调用 `POST /api/v1/media/multipart-uploads` 声明 `purpose`、`contentType` 与 `fileSizeBytes`（`> 0`），获取 `uploadId`（有效期 `6h`）与预留的 `assetKey`。
  2. **按分片签发上传授权**：对每个切分块调用 `POST /api/v1/media/multipart-uploads/{uploadId}/parts`（`partNumber` 取值 `1–10000`），获取有效期 `30min` 的 `uploadUrl`、`method`（通常为 `PUT`）与可选必传 `headers`。
  3. **向存储边缘传输字节并采集 `ETag`**：客户端直接向 `uploadUrl` 发送原始二进制字节流（S3 兼容驱动直连对象存储，本地驱动落到 `PUT /api/v1/media/direct/{token}`），从响应头 `ETag`（或本地驱动 JSON 响应 `data.etag`）记录该分片实体标签。
  4. **合并或中止**：全部分片上传完毕后调用 `POST /api/v1/media/multipart-uploads/{uploadId}/complete` 提交 `parts` 列表，合并完成后再将 `assetKey` 提交给对应业务域（如稿件、收藏夹封面、动态附图）；若用户中途取消上传，调用 `DELETE /api/v1/media/multipart-uploads/{uploadId}` 回收孤儿分片。
- **用途白名单与异步图片衍生联动**：
  `purpose` 仅接受已注册资产用途枚举（`avatar`、`profile-banner`、`video-cover`、`group-cover`、`favorite-cover`、`circle-icon`、`circle-banner`、`circle-image`、`topic-cover`、`banner-image`、`watermark-image`、`moment-image`、`moment-live-video`、`article-cover`、`article-image`、`comment-image`、`collection-cover`、`subtitle-file`、`video-stream`、`data-export`、`studio-report`、`appeal-evidence`、`copyright-evidence`）。其中图片类用途在 `complete` 成功后会自动向 `media` 队列投递 `assets.process_image` 作业（按 `imgproc:<assetKey>` 去重），原图在合并返回当下即可被业务绑定，无需阻塞等待缩略图生成。

请求示例（初始化视频流分片会话）：

```http
POST /api/v1/media/multipart-uploads HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "purpose": "video-stream",
  "contentType": "video/mp4",
  "fileSizeBytes": 104857600
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "uploadId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "assetKey": "video-stream-0194a000-0000-7000-8000-000000000001/2026/12/07/f4c9a1e2b3d84710.mp4",
    "purpose": "video-stream",
    "expiresAt": "2026-12-07T18:00:00Z"
  }
}
```

请求示例（签发第 1 分片并在上传后完结会话）：

```http
POST /api/v1/media/multipart-uploads/0194a1b0-7c42-7000-8a10-3d2e1f004b12/complete HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "parts": [
    { "partNumber": 1, "etag": "\"d41d8cd98f00b204e9800998ecf8427e\"" },
    { "partNumber": 2, "etag": "\"e2fc714c4727ee9395f324cd2e7f331f\"" }
  ]
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "uploadId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "assetKey": "video-stream-0194a000-0000-7000-8000-000000000001/2026/12/07/f4c9a1e2b3d84710.mp4",
    "etag": "\"7c9e6679742540de944be07fc1f90ae7-2\"",
    "sizeBytes": 104857600
  }
}
```

### 本地签名流式上传与字节范围下载

- **本地直传边缘（`PUT /api/v1/media/direct/{token}`）**：当部署环境选用本地文件存储驱动时，各业务域签发的 `uploadUrl` 或分片 `uploadUrl` 会指向该路径。客户端必须按授权返回的 `method`（`PUT`）直接将文件原始字节作为请求体发送（**不要**包装为 `multipart/form-data` 或 JSON），连接读写截止时间自动延长 `5min`；成功后响应头写入 `ETag` 并返回 `{"data": {"etag": "...", "sizeBytes": ...}}`。
- **单段字节范围流式读取（`GET /api/v1/media/objects/{token}`）**：支持 `Range: bytes=<start>-<end>`、`bytes=<start>-` 或 `bytes=-<suffix>` 单段范围请求，命中范围时返回 `206 Partial Content`、`Accept-Ranges: bytes` 与 `Content-Range` 头；若未携带 `Range` 头，或传入含逗号的多段范围（如 `bytes=0-99,200-299`），服务端自动回退为 `200 OK` 全量流式传输。

### 衍生图片元数据与 BlurHash 查询

- **查询契约与异步可见性**：`GET /api/v1/media/assets/{assetKey}` 读取异步图片管线生成的尺寸与多规格变体信息（`thumb` `400×400` `webp`、`medium` `1280×1280` `webp`、`large` `2048×2048` `avif`，衍生对象键格式为 `variants/{assetKey}/{preset}.{format}`）。
- **未就绪回退**：由于衍生处理在后台队列异步执行，刚完成上传的图片或非图片类资产在衍生记录落库前调用此接口会返回 `404 mediaedge.not_found`，前端应降级展示原图 URL 并在稍后按需刷新，不应将其视为原图上传失败。

响应示例（`200 OK`）：

```json
{
  "data": {
    "assetKey": "favorite-cover-0194a000-0000-7000-8000-000000000001/2026/12/07/8a1f02c9d4e71122.jpg",
    "purpose": "favorite-cover",
    "width": 1920,
    "height": 1080,
    "blurhash": "LEHV6nWB2yk8pyo0adR*.7kCMdnj",
    "status": "ready",
    "variants": [
      {
        "preset": "thumb",
        "format": "webp",
        "width": 400,
        "height": 225,
        "key": "variants/favorite-cover-0194a000-0000-7000-8000-000000000001/2026/12/07/8a1f02c9d4e71122.jpg/thumb.webp",
        "bytes": 18432
      },
      {
        "preset": "medium",
        "format": "webp",
        "width": 1280,
        "height": 720,
        "key": "variants/favorite-cover-0194a000-0000-7000-8000-000000000001/2026/12/07/8a1f02c9d4e71122.jpg/medium.webp",
        "bytes": 94208
      },
      {
        "preset": "large",
        "format": "avif",
        "width": 1920,
        "height": 1080,
        "key": "variants/favorite-cover-0194a000-0000-7000-8000-000000000001/2026/12/07/8a1f02c9d4e71122.jpg/large.avif",
        "bytes": 131072
      }
    ],
    "updatedAt": "2026-12-07T12:00:05Z"
  }
}
```

## 错误示范与排障

### 完结分片漏传 `parts` / 未注册 `purpose` 或复用已关闭会话

- **错误写法**：
  1. 初始化时传入未注册用途（如 `"purpose": "custom-temp"`）或 `fileSizeBytes: 0`；
  2. 调用 `complete` 时传入空数组 `{"parts": []}`，或在会话已 `complete`/`DELETE` 后再次请求签发分片。
- **错误响应（`422 Unprocessable Entity` / `404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "mediaedge.invalid_request",
      "message": "The media upload request parameters are invalid.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`purpose` 必须属于系统预注册枚举，`partNumber` 限定在 `[1, 10000]`，且完结时必须按序携带每个已上传分片的真实 `etag`。会话状态一旦离开 `open`（已完成或已中止），再次操作该 `uploadId` 会返回 `404 mediaedge.not_found`，客户端若需重传应重新调用初始化端点建立新会话。

### 跨账号操作分片会话或复用过期本地边缘令牌

- **错误写法**：账号 B 尝试为账号 A 创建的 `uploadId` 签发分片或完结上传；或客户端缓存 `PUT /api/v1/media/direct/{token}` 的地址超过签名有效期后再发起写入。
- **错误响应（`403 Forbidden` / `401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "mediaedge.forbidden",
      "message": "You do not have permission to access this upload session.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：分片会话严格绑定初始化者的 `AccountID`，跨账号访问固定拒绝为 `403 mediaedge.forbidden`。本地直传与下载令牌均带防篡改签名与过期时间戳，失效时返回 `401 mediaedge.invalid_token`；断点续传恢复时若单分片 URL 已过 `30min` 有效期，可在同一 `open` 会话内重新调用 `parts` 端点刷新该分片预签名 URL，无需丢弃已传完的其他分片。

### 忽略初始化签名频控 `Retry-After` 立即紧密重试

- **错误写法**：批量并发初始化数十个分片上传会话触发 `429` 后，客户端无延迟循环重发请求。
- **错误响应（`429 Too Many Requests`，含 `Retry-After` 头）**：
  ```json
  {
    "error": {
      "code": "mediaedge.signing_denied",
      "message": "Too many media upload requests. Please try again later.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`POST /api/v1/media/multipart-uploads` 受账号级签名准入策略保护。客户端应限制并发上传队列宽度（建议同时活跃初始化不超过 `2–3` 个文件），遇到 `429` 时严格按响应头 `Retry-After` 秒数退避等待。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `mediaedge.invalid_request` | `400` / `422` | `purpose` 为空或未注册、`fileSizeBytes <= 0`、`partNumber` 超出 `1–10000`、批量签发为空或重复、`parts` 为空或路径参数为空 | 核对用途枚举、分片序号边界及各分片回传的 `ETag` 完整性 |
| `mediaedge.unsupported_media_type` | `422` | `contentType` 不在当前 `purpose` 运行时配置允许的 MIME 列表中 | 先读取 `GET /api/v1/media/upload-policy` 中的 `allowedMimes` 在前端预检文件类型 |
| `mediaedge.file_too_large` | `413` | `fileSizeBytes` 超出当前账号等级在该 `purpose` 下的 `maxFileBytes` 上限 | 读取 `GET /api/v1/media/upload-policy` 在上传前提示等级体积上限 |
| `mediaedge.invalid_token` | `401` | 本地直传 `PUT` 或对象下载 `GET` 的路径签名令牌为空、签名校验失败、字节长度越界或令牌已过期 | 重新向原业务端点或分片 `parts` 端点申请新的预签名 URL |
| `mediaedge.forbidden` | `403` | 当前登录账号并非目标分片会话 `uploadId` 的创建者 | 校验当前登录身份，不为其他账号的会话续传或完结 |
| `mediaedge.not_found` | `404` | 分片会话不存在、会话已完成/已中止、下载对象不存在或图片衍生元数据尚未生成 | 分片会话失效时重新初始化；衍生元数据 `404` 时回退渲染原图并延迟重试 |
| `mediaedge.signing_denied` | `429` | 分片上传初始化触发账号级签名速率限制（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数执行退避，降低客户端并发上传文件数 |
| `mediaedge.unavailable` | `503` | 对象存储驱动或元数据存储暂时不可用 | 保留本地已切分进度，稍后重试当前分片或合并请求 |
