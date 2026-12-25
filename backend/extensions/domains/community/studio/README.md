# 创作者工作台与版权中心（`domains.studio`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

统一承载 DokiDoki 跨体裁（`video` / `moment` / `article` / `post` / `podcast`）云端多版本草稿、分钟级定时发布、无损视频源替换、双封面 A/B 点击率实验、复合水印模板、批量改稿、全作品评论与弹幕集中管理、创作者 KPI 与完播漏斗分析、异步 CSV/PDF 经营报表导出以及感知指纹查重与 DMCA 版权投诉裁决。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/studio/drafts` | `RequireSession` | 只读 | 分页查询当前创作者名下的跨体裁云端草稿 |
| `POST /api/v1/studio/drafts` | `RequireActiveSession` | 非幂等 · `admission.Interaction` | 创建云端草稿并生成不可变初始版本快照 `#1` |
| `GET /api/v1/studio/drafts/{draftId}` | `RequireSession`（仅草稿所有者） | 只读 | 获取单个云端草稿详情 |
| `PUT /api/v1/studio/drafts/{draftId}` | `RequireActiveSession`（仅草稿所有者） | 非幂等（每次追加版本快照） | 保存草稿最新内容并按 `maxDraftVersions` 滑动淘汰最旧快照 |
| `DELETE /api/v1/studio/drafts/{draftId}` | `RequireSession`（仅草稿所有者） | 非幂等 | 删除云端草稿及其全部历史版本快照 |
| `GET /api/v1/studio/drafts/{draftId}/versions` | `RequireSession`（仅草稿所有者） | 只读 | 分页查看云端草稿的不可变历史保存版本 |
| `POST /api/v1/studio/drafts/{draftId}/rollback` | `RequireActiveSession`（仅草稿所有者） | 非幂等 | 将草稿回滚至指定历史版本号并追加为最新头版本 |
| `GET /api/v1/studio/schedules` | `RequireSession` | 只读 | 分页查询当前创作者的分钟级定时发布计划 |
| `POST /api/v1/studio/schedules` | `RequireActiveSession` | 非幂等 · `admission.Interaction` | 创建分钟级精度持久化定时发布任务 |
| `PATCH /api/v1/studio/schedules/{scheduleId}` | `RequireActiveSession`（仅所有者且处于 `pending`） | 幂等 | 更新待执行定时发布任务的时间戳、标题或发布载荷 |
| `DELETE /api/v1/studio/schedules/{scheduleId}` | `RequireSession`（仅所有者且可取消状态） | 非幂等 | 取消定时发布计划 |
| `POST /api/v1/studio/videos/{videoRef}/source-replacements` | `RequireActiveSession`（仅视频作者） | 非幂等 | 提交无损视频分P流媒体源替换工单进入后台审核 |
| `GET /api/v1/studio/videos/{videoRef}/source-replacements` | `RequireSession`（仅视频作者） | 只读 | 分页查看指定视频的历史无损换源工单 |
| `GET /api/v1/admin/studio/source-replacements` | `RequirePermission` + `admin.videos.moderate` | 只读 | 后台分页查询全站视频无损换源待审工单 |
| `POST /api/v1/admin/studio/source-replacements/{replacementId}/approve` | `RequirePermission` + `admin.videos.moderate` | 非幂等（非 `pending` 返回 `409`） | 批准换源工单，原位替换流媒体分P且保留 `videoId`、计数、评论与弹幕 |
| `POST /api/v1/admin/studio/source-replacements/{replacementId}/reject` | `RequirePermission` + `admin.videos.moderate` | 非幂等（非 `pending` 返回 `409`） | 驳回视频无损换源工单并记录审计事件 |
| `POST /api/v1/studio/works/{kind}/{ref}/cover-experiments` | `RequireActiveSession` | 非幂等 | 为指定作品创建双封面 A/B 点击率分流实验 |
| `GET /api/v1/studio/works/{kind}/{ref}/cover-experiments` | `RequireSession` | 只读 | 查询指定作品名下的 A/B 封面实验列表 |
| `DELETE /api/v1/studio/works/{kind}/{ref}/cover-experiments` | `RequireSession` | 幂等 | 删除指定作品的封面实验记录 |
| `POST /api/v1/studio/cover-experiments/{experimentId}/assign` | `Optional` | 非幂等（累加对应桶曝光） | 按 `FNV-1a` 哈希为访客确定性分配 `A` 或 `B` 封面桶并记录曝光 |
| `POST /api/v1/studio/cover-experiments/{experimentId}/click` | `Optional` | 非幂等（累加对应桶点击） | 上报 A/B 实验封面的访客点击转化 |
| `POST /api/v1/studio/cover-experiments/{experimentId}/conclude` | `RequireActiveSession`（仅实验创建者） | 非幂等 | 结项封面实验，计算双桶 CTR、`zScore`、置信度并选出胜出封面 |
| `GET /api/v1/studio/watermark-template` | `RequireSession` | 只读 | 获取当前创作者默认复合水印模板配置 |
| `PUT /api/v1/studio/watermark-template` | `RequireActiveSession` | 幂等 | 更新创作者复合水印开关、四角锚点、文本、图片、透明度与缩放比例 |
| `POST /api/v1/studio/watermark-upload-sessions` | `RequireActiveSession` | 非幂等 | 签发 `watermark-image` 水印图片对象存储直传授权 |
| `POST /api/v1/studio/works/batch` | `RequireActiveSession` | 幂等 · `admission.Interaction` | 批量原子更新多部本人视频的增删标签、分区、子分区与可见性 |
| `GET /api/v1/studio/interactions` | `RequireSession` | 只读 | 集中分页检索跨作品评论与弹幕收件箱，支持未读、作品与关键词过滤 |
| `POST /api/v1/studio/interactions/batch-moderate` | `RequireActiveSession` | 幂等 | 对互动收件箱条目执行批量已读、删除、置顶或精选放行 |
| `GET /api/v1/studio/blocked-words` | `RequireSession` | 只读 | 获取创作者个人互动屏蔽词列表（同步供 `studio.creator-filter@1` 热缓存读取） |
| `PUT /api/v1/studio/blocked-words` | `RequireActiveSession` | 幂等 | 全量替换创作者个人互动屏蔽词列表（受 `maxBlockedWords` 上限约束） |
| `GET /api/v1/studio/analytics/overview` | `RequireSession` | 只读 | 查询 `7d` / `30d` / `90d` 每日 KPI 预聚合序列、当期总计与环比涨跌幅 |
| `POST /api/v1/studio/analytics/events` | `RequireActiveSession` | 非幂等 | 原子写入创作者日维度 KPI 增量、作品漏斗与匿名受众分布桶 |
| `GET /api/v1/studio/analytics/works/{kind}/{ref}/funnel` | `RequireSession` | 只读 | 查询单作品曝光点击率、`0–100%` 完播留存曲线与六大流量来源归因 |
| `POST /api/v1/studio/analytics/works/{kind}/{ref}/telemetry` | `Optional` | 非幂等 | 上报单作品曝光、点击、留存进度分桶与流量来源遥测 |
| `GET /api/v1/studio/analytics/audience` | `RequireSession` | 只读 | 查询严格匿名聚合的 24 小时活跃分布、终端占比、新老访客比与兴趣标签 Top 20 |
| `POST /api/v1/studio/analytics/exports` | `RequireActiveSession` | 非幂等 · `admission.Interaction` | 投递异步重队列任务生成 `csv` 或 `pdf` 创作者经营分析报表 |
| `GET /api/v1/studio/analytics/exports` | `RequireSession` | 只读 | 分页查询历史经营分析报表导出任务列表 |
| `GET /api/v1/studio/analytics/exports/{exportId}` | `RequireSession`（仅任务所有者） | 只读 | 查询单个报表导出状态；完成后动态签发带时效的对象存储下载链接 |
| `GET /api/v1/studio/works/{kind}/{ref}/copyright` | `Optional` | 只读 | 查询指定作品的原创/转载/二创声明与知识共享（CC）许可协议 |
| `PUT /api/v1/studio/works/{kind}/{ref}/copyright` | `RequireActiveSession`（仅作品声明所有者） | 幂等 | 创建或更新作品版权原创声明、CC 协议及原出处信息 |
| `POST /api/v1/studio/fingerprints/check` | `RequireActiveSession` | 幂等（按作品更新指纹） | 登记关键帧感知哈希与音频能量签名，对汉明距离不高于阈值的作品生成撞车预警 |
| `GET /api/v1/studio/copyright/alerts` | `RequireSession` | 只读 | 分页查询当前创作者名下的感知指纹疑似撞车预警记录 |
| `POST /api/v1/copyright/claims` | `RequireActiveSession` | 非幂等 · `admission.Interaction` | 提交含不可变证据快照与附件键的 DMCA 版权侵权下架申诉单 |
| `GET /api/v1/me/copyright/claims` | `RequireSession` | 只读 | 分页查看当前账号发起的 DMCA 版权申诉进度与裁决备注 |
| `GET /api/v1/admin/copyright/claims` | `RequirePermission` + `admin.copyright.moderate` | 只读 | 后台分页查询全站 DMCA 版权投诉裁决队列 |
| `POST /api/v1/admin/copyright/claims/{claimId}/resolve` | `RequirePermission` + `admin.copyright.moderate` | 非幂等（按状态机推进） | 后台裁决与流转 DMCA 申诉（`open -> upheld/rejected/counter_noticed -> restored/upheld_final`），联动下架/恢复视频并写审计 |
| `GET /api/v1/admin/copyright/alerts` | `RequirePermission` + `admin.copyright.moderate` | 只读 | 后台分页巡检全站感知指纹撞车预警队列 |
| `PATCH /api/v1/admin/copyright/alerts/{alertId}` | `RequirePermission` + `admin.copyright.moderate` | 幂等 | 后台更新指纹撞车预警状态（`open` / `acknowledged` / `dismissed`）并记录审计 |

## 能力详解与调用示例

### 多版本云端草稿与分钟级定时发布

- **滑动窗口不可变版本链**：
  `POST /api/v1/studio/drafts` 与 `PUT /api/v1/studio/drafts/{draftId}` 支持 `video`、`moment`、`article`、`post`、`podcast` 五种体裁。每次 `PUT` 保存都会递增 `currentVersion` 并写入一条不可变 `DraftVersionDTO` 快照；当快照总数超过 `runtimecfg` 配置的 `maxDraftVersions`（默认 `30`，上限 `200`）时自动裁剪最旧快照。调用 `POST /api/v1/studio/drafts/{draftId}/rollback` 传入历史 `version` 号不会覆盖旧记录，而是将历史快照内容复制为新的最高版本并标记 `restoredFromVersion`。
- **分钟级定时发布（`scheduledAt` 截断与状态机）**：
  `POST /api/v1/studio/schedules` 接受 `RFC3339` 字符串或正整数毫秒时间戳，服务端统一按分钟向下截断（`truncateToMinuteMillis`），且截断后的时间不得早于当前分钟。后台定时扫描任务 `studio.publish-sweep` 与执行器 `studio.publish-due` 到点后回调各体裁注册进 `studio.publish-hooks@1` 的发布钩子，状态从 `pending` 演进为 `running` → `published`（回填 `publishedId` 与 `publishedAt`）或 `failed`（回填 `failureCode`）；仅处于 `pending` 状态的任务支持 `PATCH` 改期或 `DELETE` 取消。

### 无损视频换源、双封面 A/B 实验、水印与批量改稿

- **无损视频源替换（保留互动资产）**：
  路径 `{videoRef}` 兼容公开正整数 `videoId`、`DK1` 短码与内部 `videoUuid`。创作者调用 `POST /api/v1/studio/videos/{videoRef}/source-replacements` 提交替换后的分P列表 `parts`（至少 1 个分P，含 `link`、`partId`、`title`、`duration`）与修改原因 `reason`，生成 `pending` 工单；拥有 `admin.videos.moderate` 权限的审核员调用 `approve` 后，通过 `videos.studio@1` 原位替换视频流分P，原视频的 `videoId`、`DK1` 短码、播放/点赞计数、评论楼层与时间轴弹幕完整保留。
- **双封面 A/B 点击率实验编排**：
  1. 创作者调用 `POST /api/v1/studio/works/{kind}/{ref}/cover-experiments` 配置 `variantACoverKey`、`variantBCoverKey` 与目标样本量 `targetSampleSize`（缺省取 `defaultExperimentSampleSize`，默认 `1000`）。
  2. 推荐流或列表页渲染时调用 `POST /api/v1/studio/cover-experiments/{experimentId}/assign`（可传 `viewerKey`，未传则依次回退登录 `AccountID` 与客户端地址），服务端通过 `FNV-1a` 哈希将同一访客稳定分入 `A` 或 `B` 桶并递增曝光。
  3. 访客点击卡片时调用 `POST /api/v1/studio/cover-experiments/{experimentId}/click` 记录转化；样本充足后创作者调用 `conclude` 计算双比例检验 `zScore`、`confidence` 与 `winnerVariant`（`A`、`B` 或 `tie`）。
- **复合水印与批量改稿**：
  - 水印图片先通过 `POST /api/v1/studio/watermark-upload-sessions`（默认上限 `5 MiB`，硬上限 `10 MiB`）直传获取 `assetKey`，再通过 `PUT /api/v1/studio/watermark-template` 保存四角位置（`top_left` / `top_right` / `bottom_left` / `bottom_right`）、`opacity`（`0.1–1.0`）与 `scale`（`0.1–2.0`）。
  - `POST /api/v1/studio/works/batch` 单次最多批量修改 `batchMaxItems`（默认 `50`）个本人名下 `videoUuids`，支持一次原子增删标签 ID 与更新分区/可见性。

请求示例（提交已发布视频的无损分P源替换工单）：

```http
POST /api/v1/studio/videos/DK1x9z8y7/source-replacements HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<creator-session>

{
  "parts": [
    {
      "partId": 1,
      "title": "P1 音频响度修复版",
      "link": "media/videos/2026/12/0194a1e0-remastered.m3u8",
      "duration": 428.5
    }
  ],
  "reason": "修正第 3 分钟右声道爆音，画面时间轴无变化"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "replacementId": "0194a1e2-5566-7000-8a10-778899aabbcc",
    "videoUuid": "01949f00-1122-7000-8a10-334455667788",
    "videoId": 20480,
    "shortCode": "DK1x9z8y7",
    "authorUid": 10042,
    "parts": [
      {
        "partId": 1,
        "title": "P1 音频响度修复版",
        "link": "media/videos/2026/12/0194a1e0-remastered.m3u8",
        "duration": 428.5
      }
    ],
    "reason": "修正第 3 分钟右声道爆音，画面时间轴无变化",
    "status": "pending",
    "createdAt": "2026-12-07T12:00:00Z"
  }
}
```

### 集中互动收件箱、个人屏蔽词、经营分析与异步报表导出

- **全作品评论/弹幕集中治理与个人屏蔽词**：
  `GET /api/v1/studio/interactions` 聚合当前创作者名下各作品收到的 `comment` 与 `danmaku`；`POST /api/v1/studio/interactions/batch-moderate` 单次最多对 `maxInteractionBatchItems`（默认 `100`）条记录执行 `mark_read`、`delete`、`pin` 或 `approve`。`PUT /api/v1/studio/blocked-words` 配置最多 `maxBlockedWords`（默认 `200`）个创作者专属屏蔽词，保存后即时更新 `studio.creator-filter@1` 热缓存供评论与弹幕发送链路拦截。
- **KPI 环比、单作品留存漏斗、匿名受众画像与异步 CSV/PDF 导出**：
  - `GET /api/v1/studio/analytics/overview?range=7d|30d|90d` 返回指定窗口的日指标序列 `series`、当期汇总 `totals`、上一等长周期汇总 `previousTotals` 以及各项环比百分比 `deltaPercent`。
  - `GET /api/v1/studio/analytics/works/{kind}/{ref}/funnel` 返回作品点击率 `ctr`、`0–100%` 留存分布桶 `buckets`、平均完播率 `avgCompletionRate` 与 `feed`/`search`/`ranking`/`related`/`external`/`direct` 六路流量归因。
  - `GET /api/v1/studio/analytics/audience` 仅输出跨访客聚合的 24 小时活跃样本数组、五类终端分布、新老访客比例与 Top 20 兴趣标签，不包含任何个体访客标识。
  - `POST /api/v1/studio/analytics/exports` 创建 `format: "csv" | "pdf"` 导出单并投递重任务 `studio.export-report`（返回 `201`，初始 `status: "pending"`）；客户端轮询 `GET /api/v1/studio/analytics/exports/{exportId}`，当 `status == "completed"` 时响应自动附带有效期为 `exportDownloadTTLMinutes`（默认 `60` 分钟）的预签名 `downloadUrl` 与 `expiresAt`。

### 版权协议声明、感知指纹查重与 DMCA 投诉裁决

- **原创声明与 CC 许可**：
  `PUT /api/v1/studio/works/{kind}/{ref}/copyright` 支持 `declaration` 为 `original`、`repost` 或 `derivative`，`ccLicense` 支持 `all_rights_reserved`（默认）、`CC-BY-4.0`、`CC-BY-NC-4.0`、`CC-BY-SA-4.0`、`CC0-1.0`。
- **感知哈希与音频签名撞车检测**：
  `POST /api/v1/studio/fingerprints/check` 接收关键帧 64 位感知哈希 `keyframeHashes`（支持 `p:<16位hex>`、`d:<hex>`、`a:<hex>` 或裸 16 位十六进制摘要）与归一化音频能量向量 `audioSignature`（两者至少传其一）。服务端与同体裁其他作品比对：存在关键帧哈希时，最小汉明距离 `<= fingerprintMaxHamming`（默认 `10`）即触发撞车预警；纯音频比对时，余弦相似度 `>= 0.85` 触发撞车预警，写入 `CollisionAlertDTO` 并在响应 `alerts` 中同步返回。
- **DMCA 侵权投诉与后台裁决**：
  权利人通过 `POST /api/v1/copyright/claims` 提交实名联系信息、目标作品 `{targetWorkKind, targetWorkRef}`、权利依据 `claimBasis` 与不可变证据快照 `evidenceSnapshot`，并通过 `GET /api/v1/me/copyright/claims` 跟踪进度；拥有 `admin.copyright.moderate` 权限的管理员通过 `POST /api/v1/admin/copyright/claims/{claimId}/resolve` 将 `open` 申诉单裁决为 `upheld`（成立）、`rejected`（驳回）或 `counter_noticed`（反通知处理），全程生成不可变审计记录。

## 错误示范与排障

### 提交早于当前分钟的定时发布时间或修改已非 `pending` 的排期

- **错误写法**：
  1. `POST /api/v1/studio/schedules` 传入已过去的 `scheduledAt` 时间戳；
  2. 排期已进入 `running` / `published` / `canceled` 状态后，继续调用 `PATCH /api/v1/studio/schedules/{scheduleId}` 修改发布时间。
- **错误响应（`422 Unprocessable Entity` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "studio.invalid_state",
      "message": "The resource cannot transition from its current state.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：新建与改期时 `scheduledAt` 按分钟截断后必须不早于服务端当前分钟（早于当前分钟返回 `422 studio.invalid_input`）；一旦后台调度器认领或已完成发布，排期不可再原位改期（返回 `409 studio.invalid_state`），客户端应刷新排期状态并引导直接通过对应作品接口编辑已发布稿件。

### 批量改稿、批量审评或个人屏蔽词数量超出动态配额

- **错误写法**：单次向 `POST /api/v1/studio/works/batch` 传入 120 个 `videoUuids`（默认上限 `50`），或向 `PUT /api/v1/studio/blocked-words` 传入 500 个词条（默认上限 `200`）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "studio.limit_exceeded",
      "message": "The request exceeds the configured creator studio limit.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：批量改稿（`batchMaxItems`）、互动批量治理（`maxInteractionBatchItems`）与个人屏蔽词（`maxBlockedWords`）均受 `runtimecfg` 动态上限保护。前端多选批量操作应按每批不超过 `50` 项分片提交。

### 感知指纹查重传入空特征或非 64 位十六进制哈希串

- **错误写法**：
  ```json
  {
    "workKind": "video",
    "workRef": "DK1x9z8y7",
    "keyframeHashes": ["not-a-valid-phash"]
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "studio.invalid_fingerprint",
      "message": "Invalid perceptual fingerprint hash or audio energy signature.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`keyframeHashes` 与 `audioSignature` 不可同时为空，且每个关键帧哈希必须是合法的 `goimagehash` 编码（如 `"p:f0e1d2c3b4a59687"`）或 `1–16` 位十六进制无符号 64 位整数摘要。

### 经营分析查询传入不支持的 `range` 窗口或未等待异步导出完成即读取下载链接

- **错误写法**：调用 `GET /api/v1/studio/analytics/overview?range=365d`，或在 `POST /api/v1/studio/analytics/exports` 返回 `201` 时直接从创建响应中读取 `downloadUrl`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "studio.invalid_range",
      "message": "Invalid analytics date range; expected 7d, 30d, or 90d.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：分析与报表导出的 `range` 严格限定为 `7d`、`30d`、`90d` 三档；报表导出为异步后台任务，创建响应与列表接口不生成预签名地址，必须轮询单条详情 `GET /api/v1/studio/analytics/exports/{exportId}` 直至 `status == "completed"` 后再跳转 `downloadUrl`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `studio.conflict` | `409` | 资源唯一约束或并发写冲突（如同一作品存在冲突的运行中状态） | 刷新当前工作台资源状态后重试 |
| `studio.forbidden` | `403` | 操作非本人拥有的草稿、排期、视频换源、封面实验、导出任务或作品版权声明 | 校验当前登录创作者身份并隐藏无权限入口 |
| `studio.invalid_fingerprint` | `422` | 指纹查重缺少有效作品引用、`keyframeHashes` 与 `audioSignature` 同时为空或感知哈希格式非法 | 检查端侧关键帧 pHash 提取格式后重新提交 |
| `studio.invalid_input` | `400` / `422` | 可选请求体 JSON 语法错误/含未知字段（`400`），或体裁枚举、排期时间、水印透明度/缩放、导出格式、CC 协议等参数不合法（`422`） | 按 OpenAPI 契约枚举与数值区间校验表单参数 |
| `studio.invalid_pagination` | `422` | `page < 1` 或 `pageSize` 超出 `[1, 100]` | 重置为默认分页 `page=1&pageSize=20` |
| `studio.invalid_range` | `422` | 经营分析概览、受众画像或报表导出的 `range` 不属于 `7d`、`30d`、`90d` | 将时间范围选择器限制为 `7d`、`30d`、`90d` |
| `studio.invalid_state` | `409` | 修改/取消非 `pending` 排期、重复审核非 `pending` 换源工单、操作已结项封面实验或重复裁决非 `open` 的 DMCA 申诉 | 刷新单据最新状态并禁用已终态操作按钮 |
| `studio.limit_exceeded` | `422` | 批量改稿数超 `batchMaxItems`、批量审评数超 `maxInteractionBatchItems` 或屏蔽词数超 `maxBlockedWords` | 按配额上限拆分批次或精简屏蔽词条 |
| `studio.not_found` | `404` | 目标草稿、版本号、排期、视频引用、换源工单、封面实验、报表导出任务、版权声明或 DMCA 申诉不存在 | 提示资源不存在或已删除并刷新列表 |
| `studio.rate_limited` | `429` | 写操作（建草稿、建排期、批量改稿、创建导出、提交 DMCA）触发 `admission.Interaction` 频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `studio.service_unavailable` | `503` | 工作台存储层或下游基础设施暂时不可用 | 保留本地编辑状态并提示稍后重试 |
| `studio.upload_unavailable` | `503` | 水印图片直传签名服务未就绪或暂时不可用 | 提示水印上传服务暂不可用，稍后重试 |
| `studio.video_service_unavailable` | `503` | 视频解析端口或流媒体换源/批量改稿服务未挂载或暂时不可用 | 提示视频管理服务暂不可用，稍后重试 |
