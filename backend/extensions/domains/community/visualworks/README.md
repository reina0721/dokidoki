# 插画、漫画与摄影作品集（`domains.visualworks`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载高清插画集（`illustration`）、多页连载漫画话（`manga`）与摄影原片组图（`photo`）的直传预签名、异步 EXIF 提取与 GPS 剥离、主色调色板提取、原图下载权限与 EXIF 脱敏门控、漫画连载目录与上下话导航、敏感分级与 AIGC 声明筛选，以及管理端审核。作品与连载均以 `UUIDv7`（`workId`、`seriesId`、`pageId`）寻址，动态配置归口 `runtimecfg` 命名空间 `visualworks`，被动贡献 `comments.targets@1`、`space.works@1`、`content.embed-resolvers@1`、`feed.sources@1`、`search.sources@1`、`tags.content-sources@1`、`moderation.targets@1`、`embed.metadata@1`、`assets.uses@1`、`dataexport.sources@1`、`accounts.cleanup@1` 与 `maintenance.inspect@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/visual-works/upload-sessions` | `RequireActiveSession` + 签名源校验（`BeginSigningWithRetry`） | 非幂等 · 签名通道限流 | 按用途（`illustration-image`、`manga-page`、`photo-original`）签发对象存储直传授权 |
| `POST /api/v1/visual-works` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 发布插画集、漫画章节或摄影作品集，绑定资产引用并投递异步图像处理 |
| `GET /api/v1/visual-works` | `Optional` + 合规守卫 `EvaluateCompliance` | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按体裁、敏感度、AIGC、主色、标签、作者与连载分页浏览公开作品 |
| `GET /api/v1/me/visual-works` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 分页查看当前登录作者名下全部状态的作品 |
| `GET /api/v1/visual-works/{workId}` | `Optional` + 可见性/拉黑/权益/合规守卫 | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 获取单件作品详情，按需从 `assets.metadata@1` 水合同步 EXIF、色板与多规格变体 |
| `PATCH /api/v1/visual-works/{workId}` | `RequireActiveSession`（仅作者本人） | 幂等 · `admission.Interaction` 限流 | 局部更新作品标题、简介、分页、敏感度、AIGC 声明、可见性或下载策略 |
| `DELETE /api/v1/visual-works/{workId}` | `RequireSession`（仅作者本人） | 非幂等 · `admission.Interaction` 限流 | 作者归档移除自身作品并重算所属漫画连载章节数 |
| `GET /api/v1/visual-works/{workId}/navigation` | `Optional` + 可见性/拉黑/青少年模式守卫 | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 返回当前话所属漫画连载信息及上一话、下一话指针 |
| `POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download` | `Optional` + 策略与权益门控 + `admission.Signing` | 非幂等 · 审计 `visualworks.original.download` | 校验原图下载权限与 EXIF 脱敏状态，签发短效 `Content-Disposition: attachment` 预签名下载链接 |
| `POST /api/v1/manga-series` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 创建漫画连载容器并声明默认阅读方向、连载状态与分级标签 |
| `GET /api/v1/manga-series` | `Optional` + 合规守卫 `EvaluateCompliance` | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按作者、连载状态、敏感度、AIGC 与标签分页浏览漫画连载 |
| `GET /api/v1/manga-series/{seriesId}` | `Optional` + 拉黑与青少年模式守卫 | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 获取单个漫画连载详情并输出作者索引控制头 |
| `PATCH /api/v1/manga-series/{seriesId}` | `RequireActiveSession`（仅作者本人） | 幂等 · `admission.Interaction` 限流 | 局部更新连载标题、简介、封面、阅读方向、状态或标签 |
| `DELETE /api/v1/manga-series/{seriesId}` | `RequireSession`（仅作者本人） | 非幂等 · `admission.Interaction` 限流 | 删除连载容器并将关联章节解绑为独立漫画作品 |
| `GET /api/v1/manga-series/{seriesId}/directory` | `Optional` + 拉黑与青少年模式守卫 | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按 `(volumeNumber, chapterNumber, createdAt)` 升序返回连载已发布章节目录 |
| `GET /api/v1/admin/visual-works` | `RequirePermission`（`admin.visualworks.moderate`） | 只读 · `Cache-Control: no-store` | 管理端按状态（含已归档）、体裁、敏感分级、作者 `authorUid` 与关键词 `q` 分页查询作品 |
| `POST /api/v1/admin/visual-works/{workId}/approve` | `RequirePermission`（`admin.visualworks.moderate`） | 非幂等（已发布返回 `409`）· 审计 `visualworks.admin.approve` | 审核通过待审或已驳回作品，可同步覆写 `ageRating` 与 `youthPoolApproved` |
| `POST /api/v1/admin/visual-works/{workId}/reject` | `RequirePermission`（`admin.visualworks.moderate`） | 非幂等（已驳回返回 `409`）· 审计 `visualworks.admin.reject` | 驳回待审或已发布作品并记录驳回原因 |
| `DELETE /api/v1/admin/visual-works/{workId}` | `RequirePermission`（`admin.visualworks.moderate`） | 非幂等 · 审计 `visualworks.admin.delete` | 管理端强制归档下架违规视觉作品并重算所属漫画连载章节数 |

## 能力详解与调用示例

### 原片上传、EXIF / 色板水合与原图下载门控

- **多步上传与异步处理时序**：
  1. 调用 `POST /api/v1/visual-works/upload-sessions`，指定 `purpose`（`illustration-image`、`manga-page` 或 `photo-original`）、`contentType` 与不超过 `runtimecfg` `maxOriginalFileBytes`（默认 `50 MiB`）的 `fileSizeBytes`，获取直传凭证与 `assetKey`；
  2. 客户端按返回的 `method`、`uploadUrl` 与 `headers` 将原图上传至对象存储；
  3. 调用 `POST /api/v1/visual-works` 提交有序 `pages[]`（插画/摄影上限由 `maxPagesPerPortfolio` 控制，默认 `30` 页；漫画单话上限由 `maxPagesPerMangaChapter` 控制，默认 `200` 页）。服务端通过 `assets.references@1` 绑定归属，并向 `assets.processing@1` 投递图像任务（携带 `defaultStripGps`、`paletteMaxColors`、`scrubOriginalExif` 及作者 `profiles.interaction-privacy@1` 水印默认配置）；
  4. 异步 `media-worker` 完成后，后续 `GET /api/v1/visual-works/{workId}` 或原图下载请求会从 `assets.metadata@1` 自动水合结构化 EXIF、主色调数组（`#RRGGBB`）、变体与 `scrubbedKey` 并回写缓存。
- **原图下载权限与脱敏门控（`POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download`）**：
  - 作者本人对自身非归档作品始终放行；非作者依次校验双向拉黑、青少年模式敏感屏蔽、作品可见性，再解析有效下载策略；
  - `downloadPolicy="inherit_profile"` 时回退读取作者 `profiles.interaction-privacy@1.DefaultOriginalImageDownload`（`allow`、`followers`、`deny`；端口未装配时按 `deny` 闭环拒放）；
  - `sponsors` 与 `paid` 策略委派 `commerce.entitlements@1.CheckWorkAccess` 校验赞助档位或付费权益，权益服务未装配或校验不通过时闭环拒绝（`403 visualworks.download_entitlement_required`）；
  - 当作品开启 `scrubOriginalExif=true` 时，下载仅签发 `page.scrubbedKey`；若异步脱敏副本尚未就绪则返回 `409 visualworks.scrub_pending`，不回退暴露原始未脱敏文件。

请求示例（发布摄影组图并开启原图 EXIF 脱敏与赞助者下载）：

```http
POST /api/v1/visual-works HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "kind": "photo",
  "title": "雪夜电车与蓝色时刻",
  "description": "使用 50mm 定焦在北海道小樽站台拍摄。",
  "pages": [
    {
      "assetKey": "photo-original-acct1-0194a201.jpg",
      "caption": "进站前的冷暖对比"
    }
  ],
  "tagIds": [101, 205],
  "topics": ["夜景摄影", "蓝调时刻"],
  "sensitivityRating": "all_ages",
  "aigcDeclaration": "none",
  "visibility": "public",
  "downloadPolicy": "sponsors",
  "requiredTierId": "tier-raw-pack",
  "scrubOriginalExif": true
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "workId": "0194a205-1200-7000-8000-000000000001",
    "authorUid": 10001,
    "kind": "photo",
    "title": "雪夜电车与蓝色时刻",
    "description": "使用 50mm 定焦在北海道小樽站台拍摄。",
    "coverKey": "photo-original-acct1-0194a201.jpg",
    "pages": [
      {
        "pageId": "0194a205-1200-7000-8000-000000000002",
        "pageOrder": 1,
        "assetKey": "photo-original-acct1-0194a201.jpg",
        "exifScrubbed": false,
        "caption": "进站前的冷暖对比",
        "variants": [],
        "dominantColors": ["#1B3A5C", "#E8A45D"],
        "primaryColorHex": "#1B3A5C"
      }
    ],
    "pageCount": 1,
    "dominantColors": ["#1B3A5C", "#E8A45D"],
    "primaryColorHex": "#1B3A5C",
    "tagIds": [101, 205],
    "tags": [],
    "topics": ["夜景摄影", "蓝调时刻"],
    "sensitivityRating": "all_ages",
    "aigcDeclaration": "none",
    "visibility": "public",
    "requiredTierId": "tier-raw-pack",
    "downloadPolicy": "sponsors",
    "scrubOriginalExif": true,
    "commentPolicy": {
      "mode": "open"
    },
    "status": "published",
    "ageRating": "all",
    "youthPoolApproved": true,
    "viewCount": 0,
    "likeCount": 0,
    "commentCount": 0,
    "createdAt": "2026-12-08T08:00:00Z",
    "updatedAt": "2026-12-08T08:00:00Z"
  }
}
```

### 连载漫画目录与上下话导航

- **连载与章节关联**：先通过 `POST /api/v1/manga-series` 创建连载并设定默认 `readingDirection`（`webtoon`、`rtl` 或 `ltr`），随后发布 `kind="manga"` 作品并传入 `seriesId`、`volumeNumber` 与 `chapterNumber`。章节未显式传 `readingDirection` 时自动继承连载方向；同一连载下已存在相同 `(volumeNumber, chapterNumber)` 的非归档章节时返回 `409 visualworks.duplicate_chapter`。
- **目录与前后话跳转**：`GET /api/v1/manga-series/{seriesId}/directory` 返回按 `(volumeNumber, chapterNumber, createdAt)` 升序排列的已发布章节列表；`GET /api/v1/visual-works/{workId}/navigation` 返回 `series`、`currentChapter`、`previousChapter`、`nextChapter` 与 `totalChapters`，在青少年模式下自动剔除 `sensitive_mask` 章节。

### 敏感度分级、AIGC 过滤与动态配置

- **敏感度与青少年模式**：`sensitivityRating` 支持 `all_ages`、`sensitive_mask` 与 `spoiler`（可附 `spoilerReason`）。当合规评估返回 `youthOnly=true` 时，公开列表与目录自动过滤所有 `sensitive_mask` 作品，单件详情与原图下载以 `403 visualworks.youth_mode_restricted` 拒绝。
- **AIGC 声明与色板筛选**：`aigcDeclaration` 支持 `none`、`assisted`、`generated`（可附 `aigcModelNote`）。公开列表支持 `?kind=&sensitivity=&excludeAigc=&aigcOnly=&colorHex=&tagIds=&authorUid=&seriesId=&sort=latest|popular`；未显式传入 `excludeAigc` 或 `aigcOnly` 时按 `runtimecfg` `aigcDefaultFilterMode`（`show_all`、`deprioritize`、`hide_generated`）执行全站默认策略；`colorHex` 统一标准化为大写 `#RRGGBB`；响应头按作者隐私配置附加 `X-Robots-Tag`。

## 错误示范与排障

### 原图 EXIF 脱敏尚未就绪即请求下载

- **错误写法**：
  作品开启 `scrubOriginalExif: true` 后，在 `media-worker` 生成脱敏副本前立即调用原图下载接口：
  ```http
  POST /api/v1/visual-works/0194a205-1200-7000-8000-000000000001/pages/0194a205-1200-7000-8000-000000000002/original-download HTTP/1.1
  Authorization: Bearer <token>
  ```
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "visualworks.scrub_pending",
      "message": "The EXIF-scrubbed original image is still processing. Please retry shortly."
    }
  }
  ```
- **原因与正确写法**：服务端禁止在脱敏副本未就绪时回退返回原始含 EXIF 文件。客户端应等待异步处理完成（轮询详情直至页面 `exifScrubbed` 为 `true` 且 `scrubbedKey` 非空）后重试下载。

### 非漫画体裁提交连载字段或同时开启互斥 AIGC 参数

- **错误写法**：
  1. 在 `POST /api/v1/visual-works` 中设置 `kind: "illustration"` 却附带 `seriesId` 或 `chapterNumber`；
  2. 在 `GET /api/v1/visual-works?excludeAigc=true&aigcOnly=true` 中同时启用两个互斥筛选开关。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "visualworks.invalid_request",
      "message": "The visual work request contains invalid or out-of-range parameters."
    }
  }
  ```
- **原因与正确写法**：仅 `kind="manga"` 允许携带 `seriesId`、`volumeNumber`、`chapterNumber` 与 `readingDirection`；`excludeAigc` 与 `aigcOnly` 至多择一设为 `true`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `visualworks.auth_required` | `401` | 未登录访客请求需要关注、赞助或付费校验的原图下载 | 引导用户登录后重试 |
| `visualworks.access_denied` | `403` | 作品可见性（私密、仅粉丝、赞助、VIP 或付费）不满足访问条件 | 展示权限门槛或赞助/购买引导 |
| `visualworks.asset_ownership_mismatch` | `403` | 提交的 `assetKey` 或 `coverKey` 不属于当前账号或未完成预留 | 重新调用上传会话接口并上传后提交 |
| `visualworks.blocked` | `403` | 访问者与作者存在单向或双向拉黑关系 | 提示内容不可访问并停止重试 |
| `visualworks.download_entitlement_required` | `403` | 有效原图下载策略为 `sponsors` 或 `paid`，且当前用户无对应权益或权益服务未启用 | 引导用户开通赞助档位或购买作品 |
| `visualworks.download_followers_only` | `403` | 有效原图下载策略为 `followers`，但当前用户未关注作者 | 引导用户关注作者后再请求下载 |
| `visualworks.download_forbidden` | `403` | 有效原图下载策略为 `deny` | 隐藏或禁用原图下载入口 |
| `visualworks.forbidden` | `403` | 非作者尝试修改、删除作品/连载，或将章节挂入他人连载 | 核对登录身份与资源归属 |
| `visualworks.origin_forbidden` | `403` | 直传签名请求 `Origin` 未通过签名源白名单校验 | 从合法站点源发起请求 |
| `visualworks.youth_mode_restricted` | `403` | 青少年模式下访问或下载 `sensitive_mask` 作品或连载 | 保持屏蔽并提示青少年模式限制 |
| `visualworks.not_found` | `404` | `workId` 不存在、已归档或未发布且非作者本人访问 | 刷新列表并移除失效条目 |
| `visualworks.page_not_found` | `404` | 指定 `pageId` 不存在于目标作品页面列表中 | 重新拉取作品详情核对 `pageId` |
| `visualworks.series_not_found` | `404` | 指定 `seriesId` 对应的漫画连载不存在 | 检查连载 ID 或刷新连载列表 |
| `visualworks.duplicate_chapter` | `409` | 同一漫画连载下已存在相同 `(volumeNumber, chapterNumber)` 的非归档章节 | 调整卷号或话号后重新提交 |
| `visualworks.invalid_state` | `409` | 当前审核或归档状态不支持该操作（如重复审核通过或驳回） | 刷新作品状态后决策下一步操作 |
| `visualworks.scrub_pending` | `409` | 开启 `scrubOriginalExif` 但脱敏原图副本尚未生成完毕 | 退避重试或等待处理状态变更为就绪 |
| `visualworks.content_rejected` | `422` | 标题、简介、剧透说明或 AIGC 模型说明命中敏感词拒绝策略 | 提示用户修改违规文本后重试 |
| `visualworks.invalid_request` | `422` | 字段缺失、枚举非法、页数/字节超限、非法 `colorHex` 或互斥查询参数 | 读取 `error.details` 修正对应表单字段 |
| `visualworks.rate_limited` | `429` | 触发频控或并发保护 | 依据 `Retry-After` 响应头退避后重试 |
| `visualworks.feature_disabled` | `503` | 动态配置 `enabled`（命名空间 `visualworks`）已关闭 | 提示功能维护中 |
| `visualworks.storage_unavailable` | `503` | 直传签名器或对象存储服务不可用 | 稍后重试上传或下载 |
| `visualworks.service_unavailable` | `503` | 数据库或上游依赖服务暂时异常 | 按指数退避重试 |
