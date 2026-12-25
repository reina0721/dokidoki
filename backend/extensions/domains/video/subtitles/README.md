# 多语言字幕、众包审核与语音转写（`domains.subtitles`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理 DokiDoki 视频分 P 字幕轨道（`SRT`、`ASS/SSA`、`WebVTT`）的语法校验、脚本净化、WebVTT 双格式落盘、观众众包投稿审核流以及后台自动语音识别（ASR）字幕生成，通过 `videos.access@1`、`blocking.relations@1`、`transcode.manifests@1` 与 `rbac.path@1` 联动访问控制和媒体产物。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/videos/{videoRef}/parts/{partId}/subtitles` | `Optional`（继承稿件可见性、合规分级与 `X-Video-Access-Token`） | 只读 · `Cache-Control: no-store`（2 小时预签名） | 列出指定分 P 已生效的字幕轨，同时返回原始格式 `rawUrl` 与标准化 `vttUrl` |
| `POST /api/v1/videos/{videoRef}/parts/{partId}/subtitles` | `RequireActiveSession`（主创作者或已接受联合创作者） | 非幂等 · `admission.Guarded` 限流 | 上传并校验字幕内容（上限 `5 MiB`），净化高危标签并转码生成标准化 WebVTT 后直接发布 |
| `DELETE /api/v1/videos/{videoRef}/subtitles/{subtitleId}` | `RequireActiveSession`（主创、已接受共创者或具备 `admin.subtitles.moderate` 权限） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 · 记录审计 | 删除指定字幕轨道并清理对象存储文件 |
| `POST /api/v1/videos/{videoRef}/parts/{partId}/subtitle-submissions` | `RequireActiveSession`（须具备视频观看权限；双向拉黑拦截；密码稿件校验 `X-Video-Access-Token`） | 非幂等 · `admission.Guarded` 限流 | 观众向指定分 P 提交众包字幕草稿进入 `pending` 待审队列 |
| `GET /api/v1/videos/{videoUuid}/subtitle-submissions` | `RequireSession`（主创作者或已接受联合创作者） | 只读 · `Cache-Control: no-store` | 按审核状态分页查询视频名下的众包字幕投稿及预签名预览链接 |
| `POST /api/v1/videos/{videoUuid}/subtitle-submissions/{submissionId}/approve` | `RequireActiveSession`（主创作者或已接受联合创作者） | 非幂等（状态机互斥）· `admission.Guarded` 限流 · 记录审计 | 在同一数据库事务内审核通过 `pending` 众包投稿并晋升为正式生效字幕轨 |
| `POST /api/v1/videos/{videoUuid}/subtitle-submissions/{submissionId}/reject` | `RequireActiveSession`（主创作者或已接受联合创作者） | 非幂等（状态机互斥）· `admission.Guarded` 限流 · 记录审计 | 驳回 `pending` 众包字幕投稿并记录审阅备注 |
| `POST /api/v1/videos/{videoUuid}/parts/{partId}/asr-subtitles` | `RequireActiveSession`（主创作者或已接受联合创作者） | 去重键合并 · `admission.Guarded` 限流 · 记录审计 | 向媒体队列投递指定分 P 的异步 ASR 自动语音识别字幕生成作业 |
| `GET /api/v1/admin/subtitles` | `RequirePermission("admin.subtitles.moderate")` | 只读 · `Cache-Control: no-store` | 按来源（`author` / `crowd` / `asr`）、视频、贡献者与关键词全局分页巡查已生效字幕轨 |

## 能力详解与调用示例

### 多格式字幕净化与双轨预签名分发

- **格式归一化、安全清洗与字节上限**：
  - `POST .../subtitles` 与 `POST .../subtitle-submissions` 均通过内联 UTF-8 字符串 `content` 接收字幕正文，原始字节上限 `5 MiB`（超限返回 `413 subtitles.payload_too_large`）。
  - `language` 须符合 BCP-47 语言标签正则 `^[a-zA-Z]{2,3}(?:-[a-zA-Z0-9]{2,8}){0,3}$`（如 `zh-Hans`、`zh-Hant`、`en-US`、`ja`）；`label` 长度 `1–64` 字符。
  - `format` 接受 `"srt"`、`"ass"`、`"ssa"`、`"vtt"`、`"webvtt"`（持久化归一化为 `srt`、`ass`、`vtt` 三类）。解析器剥离 UTF-8 BOM、统一换行符、清除嵌套 `<script>`/`<iframe>`/`<svg>` 标签、`on*` 事件属性与 `javascript:`/`data:text/html` 协议头，并统一产出一份无 ASS 特效控制码的纯净 WebVTT 副本。
  - 读取 `GET /api/v1/videos/{videoRef}/parts/{partId}/subtitles` 时，每条轨道同时携带 2 小时有效的 `vttUrl`（供原生 HTML5 `<track>` 使用）与 `rawUrl`（供高级 ASS 特效渲染器按原始样式渲染），并通过 `source` 区分来源（`"author"` 创作者上传、`"crowd"` 众包采纳、`"asr"` 语音识别）。

请求示例（创作者直接上传双语 SRT 字幕）：

```http
POST /api/v1/videos/DK1x9Km3pQ7v/parts/1/subtitles HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "language": "zh-Hans",
  "label": "简体中文",
  "format": "srt",
  "content": "1\n00:00:01,000 --> 00:00:04,200\n欢迎来到 DokiDoki 架构解析。\n"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "subtitleId": "0194a230-4c10-7000-8a11-7d3e2f108b22",
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "partId": "1",
    "language": "zh-Hans",
    "label": "简体中文",
    "format": "srt",
    "source": "author",
    "contributorAccountId": "0194a001-1111-7000-8000-000000000001",
    "contributorUid": 10086,
    "rawUrl": "https://storage.dokidoki.example/subtitles/.../0194a230.srt?X-Amz-Expires=7200...",
    "vttUrl": "https://storage.dokidoki.example/subtitles/.../0194a230.vtt?X-Amz-Expires=7200...",
    "cueCount": 1,
    "createdAt": "2026-12-07T12:25:00Z",
    "updatedAt": "2026-12-07T12:25:00Z"
  }
}
```

### 众包字幕投稿与审核晋升编排

- **跨角色协作时序**：
  1. 具备视频观看权限且与主创不存在双向拉黑关系的登录观众调用 `POST /api/v1/videos/{videoRef}/parts/{partId}/subtitle-submissions` 提交字幕与可选说明 `note`（`<= 500` 字符），创建 `status: "pending"` 记录；
  2. 主创或已接受联合创作者通过 `GET /api/v1/videos/{videoUuid}/subtitle-submissions?status=pending` 查看待审列表，直接用返回的 `vttUrl` / `rawUrl` 在播放器内挂载试看；
  3. 确认采纳时调用 `POST /api/v1/videos/{videoUuid}/subtitle-submissions/{submissionId}/approve`（请求体可省略，或传 `{"reviewNote": "..."}`），服务端在事务内将投稿置为 `approved` 并生成 `source: "crowd"` 的正式字幕轨（保留贡献者 `contributorUid` 署名）；
  4. 拒绝采纳时调用 `POST /api/v1/videos/{videoUuid}/subtitle-submissions/{submissionId}/reject`，**须发送有效 JSON 对象请求体**（如 `{"reviewNote": "时间轴整体偏移 3 秒"}` 或空对象 `{}`）。
- **合规治理删除权限**：
  `DELETE /api/v1/videos/{videoRef}/subtitles/{subtitleId}` 除允许视频主创与已接受共创者自行移除字幕外，亦允许持有 `admin.subtitles.moderate` RBAC 权限的内容审核员跨账号下架违规字幕，并统一写入 `subtitles.delete` 审计事件。

### 异步 ASR 自动语音识别触发

- 主创或共创者调用 `POST /api/v1/videos/{videoUuid}/parts/{partId}/asr-subtitles`（请求体可选，支持 `languageHint`、`label` 与 `sourceObjectKey`）。
- 当 `sourceObjectKey` 省略时，服务端优先在后台作业执行期通过 `transcode.manifests@1` 复用已转码分 P 的 `audioOnly` 纯音频对象，若尚未转码则自动回退读取稿件分 P 绑定的原始媒体键。队列按 `asr:{videoUuid}:{partId}:{languageHint|auto}` 去重键合并同一分 P 同一语种的并发重复请求，识别完成后自动落库 `source: "asr"` 字幕轨。

## 错误示范与排障

### 字幕正文为空、非 UTF-8 编码、格式头缺失或大小超过 `5 MiB`

- **错误写法**：
  1. `format` 传 `"vtt"`，但 `content` 开头缺少 `WEBVTT` 文件头，或传入了 GBK/Shift-JIS 字节流，或所有时间轴行被 XSS 净化后剩余有效台词数为 `0`；
  2. 提交包含大量内嵌字体数据的超长 `ASS` 文本（超过 `5 MiB`）。
- **错误响应（`422 Unprocessable Entity` / `413 Payload Too Large`）**：
  ```json
  {
    "error": {
      "code": "subtitles.invalid_subtitle",
      "message": "Subtitle content is empty, malformed, or not valid UTF-8.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：前端在读取本地字幕文件时应使用 `TextDecoder('utf-8', { fatal: true })` 预检编码、剥离内嵌字体附件控制体积在 `5 MiB` 以内，并确保 `ASS` 包含 `[Events]` / `Dialogue:` 段、`WebVTT` 以 `WEBVTT` 开头。

### 调用众包驳回接口 `/reject` 时发送空请求体，或重复审批已处理投稿

- **错误写法**：
  1. 不带任何 JSON 消息体（`Content-Length: 0`）直接请求 `POST .../subtitle-submissions/{submissionId}/reject`（触发 `400 http.bad_request`）；
  2. 对已经 `approved` 或 `rejected` 的 `submissionId` 再次调用 `/approve` 或 `/reject`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "subtitles.submission_not_pending",
      "message": "Subtitle submission has already been reviewed.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：调用 `/reject` 时即使不填备注也应发送 `{}` JSON 体；收到 `409 subtitles.submission_not_pending` 说明协作成员已完成审阅，刷新投稿列表即可。

### 语言标签不符合 BCP-47 规范（如传入下划线 `zh_CN`）

- **错误写法**：上传字幕或触发 ASR 时传入 `"language": "zh_CN"` 或 `"language": "chinese"`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "subtitles.invalid_input",
      "message": "Invalid subtitle request parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`language` 与 `languageHint` 仅接受连字符分隔的标准 BCP-47 语言标签（如 `zh-Hans`、`zh-Hant`、`en`、`en-US`、`ja`、`ko`），不接受 POSIX 下划线区域格式。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `subtitles.invalid_ref` | `422` | 路径参数 `videoRef` 或 `videoUuid` 为空或超过 128 字符 | 校验视频标识参数非空且长度合法 |
| `subtitles.invalid_part` | `422` | `partId` 为空、超过 64 字符、为 `.`/`..` 或含路径/查询分隔字符 | 使用规范分 P 标识（如 `"1"`） |
| `subtitles.invalid_input` | `400` / `422` | 字幕上传 JSON 语法错误或含未知字段（`400`）；`language`/`languageHint` 非合法 BCP-47 标签、`label` 为空或超 64 字符、`format` 不在支持列表、备注超 500 字符或路径 ID 非法（`422`） | 修正语言标签为 BCP-47 连字符格式并校验各字段长度 |
| `subtitles.invalid_pagination` | `422` | `subtitle-submissions` 查询 `page`、`pageSize` 越界或偏移窗口超过 `10000` | 重置为默认分页 `page=1&pageSize=20` |
| `subtitles.invalid_subtitle` | `422` | 字幕内容为空、非有效 UTF-8、SRT/ASS/WebVTT 语法损坏或净化后无有效时间轴条目 | 检查文件编码与字幕格式头，在前端预览解析后再上传 |
| `subtitles.payload_too_large` | `413` | 字幕内容超过 `5 MiB`（或请求 JSON 总大小超过限制） | 移除 ASS 内嵌字体/图片段或拆分精简字幕文件 |
| `subtitles.video_not_found` | `404` | 目标视频不存在，或视频尚未发布且调用方非主创/已接受共创者 | 提示视频不存在或已删除 |
| `subtitles.not_found` | `404` | 待删除的 `subtitleId` 在目标视频下不存在 | 视为已删除，刷新当前分 P 字幕列表 |
| `subtitles.submission_not_found` | `404` | 待审核的 `submissionId` 在目标视频下不存在 | 刷新众包投稿列表 |
| `subtitles.submission_not_pending` | `409` | 目标众包投稿已被批准或驳回，不再处于 `pending` 状态 | 提示该投稿已由主创或共创伙伴处理，刷新列表状态 |
| `subtitles.forbidden` | `403` | 非主创/非共创者尝试上传字幕、审阅众包投稿、触发 ASR，或无 `admin.subtitles.moderate` 权限尝试删除他人视频字幕 | 区分观众众包入口（`/subtitle-submissions`）与创作者直传入口（`/subtitles`） |
| `subtitles.video_access_denied` | `403` | 观众不满足视频的 `private`、`followers_only` 或 `password`（缺有效 `X-Video-Access-Token`）访问条件 | 先完成关注或密码解锁后再拉取字幕或投递众包字幕 |
| `subtitles.blocked` | `403` | 投稿观众与视频主创之间存在任意方向的拉黑关系 | 提示由于隐私或屏蔽设置无法向该稿件提交字幕 |
| `subtitles.rate_limited` | `429` | 字幕上传、删除、众包投递/审核或 ASR 触发命中 `Guarded` 频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数延迟退避重试 |
| `subtitles.service_unavailable` | `503` | 数据库事务、对象存储读写/预签名、媒体作业队列或访问校验服务暂时不可用 | 保留用户本地字幕文本并提示稍后重试 |
