# 长文专栏与文集（`domains.articles`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 长文专栏与连载文集生命周期，支持 Markdown 与结构化 AST 双格式渲染净化、确定性段落锚点哈希、不可变修订快照与 Diff 对比、读者勘误协同采纳及后台专栏审核，并向个人空间（`space.works`）、关注流（`feed.sources`）、结构化标签内容源（`tags.content-sources`）、评论目标（`comments.targets`）、站内卡片内嵌（`content.embed-resolvers`）与资产引用审计（`assets.uses`）暴露标准贡献槽。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/articles` | `Optional`（自动应用青少年模式过滤） | 只读 · `admission.Lookup` | 分页查询公开已发布长文，支持关键词、标签与作者 `authorUid` 筛选 |
| `POST /api/v1/articles` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 创建 Markdown 或 AST 长文并生成修订快照 `#1` |
| `GET /api/v1/me/articles` | `RequireSession`（Cookie / 会话 Bearer） | 只读 | 分页查询当前作者名下各状态（草稿/待审/已发布/已驳回/已归档）长文 |
| `POST /api/v1/articles/image-upload-sessions` | `RequireActiveSession`（校验上传签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` | 签发长文封面或正文插图对象存储直传授权 |
| `GET /api/v1/articles/{articleId}` | `Optional`（校验可见性、关注、拉黑与合规分级） | 只读 | 获取长文详情、净化 HTML、TOC 目录、段落哈希与内嵌卡片，按作者隐私输出 `X-Robots-Tag` |
| `PATCH /api/v1/articles/{articleId}` | `RequireActiveSession`（仅作者本人） | 非幂等 · `admission.Guarded` | 更新长文元数据或正文；正文变更时自动追加不可变修订快照 |
| `DELETE /api/v1/articles/{articleId}` | `RequireSession`（仅作者本人） | 非幂等（重复删除返回 `404`） | 归档并删除作者名下长文 |
| `GET /api/v1/articles/{articleId}/revisions` | `Optional`（复用文章可读性守卫） | 只读 | 分页列出长文历史修订摘要 |
| `GET /api/v1/articles/{articleId}/revisions/{revision}` | `Optional`（复用文章可读性守卫） | 只读 | 按正整数修订号读取单次历史快照原文与 AST 块 |
| `GET /api/v1/articles/{articleId}/revisions/{fromRev}/diff/{toRev}` | `Optional`（复用文章可读性守卫） | 只读 | 计算两个修订版本之间的语义级文本差异分段与增删字数统计 |
| `POST /api/v1/articles/{articleId}/errata` | `RequireActiveSession`（校验文章对当前读者可读） | 非幂等 · `admission.Interaction` | 针对当前修订版本或指定段落哈希提交读者勘误建议 |
| `GET /api/v1/articles/{articleId}/errata` | `Optional`（作者可见全部状态；读者仅见已采纳及本人提交项） | 只读 | 分页查询文章勘误列表 |
| `POST /api/v1/articles/{articleId}/errata/{errataId}/accept` | `RequireActiveSession`（仅文章作者） | 非幂等（已审返回 `409`） | 采纳待处理勘误，默认自动替换原文并生成带 `errataId` 归属的新修订版本 |
| `POST /api/v1/articles/{articleId}/errata/{errataId}/reject` | `RequireActiveSession`（仅文章作者） | 非幂等（已审返回 `409`） | 驳回待处理勘误并附可选审阅备注 |
| `POST /api/v1/anthologies` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 创建连载专栏文集 |
| `GET /api/v1/anthologies` | `Optional` | 只读 | 分页查询公开文集，支持关键词 `q` 与完结状态 `completed` 筛选 |
| `GET /api/v1/anthologies/{anthologyId}` | `Optional`（登录态下校验双向拉黑与订阅状态） | 只读 | 获取文集详情与按可见性过滤后的有序章节目录 |
| `PATCH /api/v1/anthologies/{anthologyId}` | `RequireActiveSession`（仅文集作者） | 幂等 | 局部更新文集标题、简介、封面或完结标记 |
| `DELETE /api/v1/anthologies/{anthologyId}` | `RequireSession`（仅文集作者） | 非幂等（重复删除返回 `404`） | 删除文集并清理关联订阅记录 |
| `PUT /api/v1/anthologies/{anthologyId}/articles` | `RequireActiveSession`（仅文集作者且所有文章归属本人） | 幂等 | 全量替换文集内文章章节编排顺序与章节标题 |
| `PUT /api/v1/anthologies/{anthologyId}/subscription` | `RequireActiveSession` | 幂等 · `admission.Interaction` | 订阅指定文集并原子递增订阅人数 |
| `DELETE /api/v1/anthologies/{anthologyId}/subscription` | `RequireActiveSession` | 幂等 | 取消订阅指定文集并原子递减订阅人数 |
| `GET /api/v1/me/anthology-subscriptions` | `RequireSession` | 只读 | 分页查询当前账号已订阅的文集列表 |
| `GET /api/v1/users/{uid}/anthologies` | `Optional`（校验双向拉黑） | 只读 | 按作者公开正整数 `uid` 分页查询其创建的文集 |
| `GET /api/v1/admin/articles` | `RequirePermission` + `admin.articles.moderate` | 只读 | 后台按状态（含草稿/待审/已发布/已驳回/已归档）、作者、标签与关键词检索全量长文 |
| `GET /api/v1/admin/articles/pending` | `RequirePermission` + `admin.articles.moderate` | 只读 | 后台分页查询待审核长文队列 |
| `GET /api/v1/admin/articles/pending/{articleId}` | `RequirePermission` + `admin.articles.moderate` | 只读 | 查看待审稿件的正文、净化后的 HTML、目录与内嵌卡片 |
| `GET /api/v1/admin/articles/{articleId}` | `RequirePermission` + `admin.articles.moderate` | 只读 | 后台按 `articleId` 读取任意状态（含已归档）长文完整正文与渲染预览 |
| `POST /api/v1/admin/articles/{articleId}/approve` | `RequirePermission` + `admin.articles.moderate` | 非幂等（已发布返回 `409`） | 后台审核通过待审或已驳回长文，可选标记 `youthPoolApproved` 并记录审计事件 |
| `POST /api/v1/admin/articles/{articleId}/reject` | `RequirePermission` + `admin.articles.moderate` | 非幂等（已发布返回 `409`） | 后台驳回长文，写入 `rejectReason` 并记录审计事件 |
| `DELETE /api/v1/admin/articles/{articleId}` | `RequirePermission` + `admin.articles.moderate` | 非幂等 | 后台强制归档删除违规长文并记录审计事件 |


### 待审正文与裁决

审核员从待审列表取出 `articleId` 后，通过 `GET /api/v1/admin/articles/pending/{articleId}` 查看完整稿件。Markdown 和结构化 AST 稿件均提供 `sanitizedHtml`。公开详情仍会对非作者隐藏待审稿。若稿件在列表加载后已离开待审队列，审核详情返回 `404 articles.not_found`，应刷新队列并取消本次裁决。

## 能力详解与调用示例

### 双格式富文本管线、图片直传与站内卡片内嵌

- **直传授权与资产归属校验**：
  长文封面（`purpose: "article-cover"`）与正文插图（`purpose: "article-image"`）统一先调用 `POST /api/v1/articles/image-upload-sessions` 获取预签名直传地址（默认上限 `10 MiB`，硬上限 `20 MiB`，`contentType` 须以 `image/` 开头）。客户端向 `uploadUrl` 完成二进制直传后，将返回的 `assetKey` 填入 `cover`、Markdown 图片链接 `![alt](<assetKey>)` 或 AST `image` 块的 `imageKey`。创建与更新落库时会核验所有引用资产键均归属当前作者账号，跨账号盗用资产键直接拒绝并返回 `403 articles.asset_ownership_mismatch`。
- **Markdown / AST 双输入与服务端确定性索引**：
  - `format: "markdown"`：`markdown` 正文上限 `512 KiB`，按 GFM 语法渲染并通过 `bluemonday` UGC 策略剥离 `<script>`、内联事件与危险协议链接，仅放行标题 `id` 与代码块 `language-*` 类名。
  - `format: "ast"`：`astBlocks` 最多 `2000` 块，支持 `heading`（`level` `1–6`）、`paragraph`、`code`（`language` `<= 40` 字符）、`quote`、`list`（`items` 非空）、`image`（必填 `imageKey`）、`embed`（必填 `embedKind` 与 `embedId`）、`divider` 八种块类型；服务端自动同步派生规范化 `markdown` 与 `sanitizedHtml`。
  - **目录、字数与段落锚点**：管线遍历顶层块生成唯一标题锚点 `toc`，按中日韩单字 300 字/分钟、拉丁词 220 词/分钟估算 `wordCount` 与 `readingTimeSeconds`（最低 `15` 秒），并对每个顶层正文块经空白折叠后计算 `SHA-256` 前 16 位十六进制摘要写入 `paragraphs[].hash`。
  - **站内卡片内嵌**：单篇最多内嵌 `32` 个站内实体（`kind` 支持 `video`、`moment`、`article`、`collection`），可通过 `embeddedRefs` 数组、Markdown 指令 `::embed[video:DK1ab23cd]`、链接 `dokidoki://video/DK1ab23cd` 或 AST `embed` 块声明。写操作实时校验目标实体对作者可见且禁止文章自引用；读操作按当前访客身份水合 `embeddedCards`（目标不可见时降级为 `available: false`）。
- **字段配额、标签与权益/商业披露**：
  `title` 为 `1–200` 字符，`summary` `<= 500` 字符，`changeSummary` `<= 300` 字符，自由文本 `tags` 最多 `16` 个（单标签 `<= 40` 字符，向后兼容保留），结构化 `tagIds` 最多 `20` 个正整数（写入时经可选 `tags.resolve@1` 归一到规范标签 ID；公开列表 `GET /api/v1/articles` 经可选 `blocking.content-policy@1` 过滤已屏蔽作者与标签）。可见范围除 `public`、`followers_only`、`unlisted`、`private` 外，支持增量权益门槛 `sponsors_only`、`vip_only`、`paid`（可选配合 `requiredTierId` `<= 128` 字节与试读标记 `isTrialPreview`：试读章节放行，否则由可选 `commerce.entitlements@1` 鉴权，缺省或未授权返回 `403 articles.entitlement_required`）。`containsCommercialPromotion` 与 `disclosureLabel`（`<= 120` 字符）支持创作者自声明，响应 `commercialDisclosure` 同时叠加可选 `promotions.disclosures@1` 锁定的商单披露信息（键 `"article:<articleId>"`）。`commentPolicy.mode` 支持 `open`、`followers_only`、`followers_min_days`（`minFollowDays` 须在 `1–3650` 之间）、`pre_moderation`、`closed`。读取详情时，若作者隐私设置开启了禁止搜索索引或禁止 AI 抓取，响应自动附带对应的 `X-Robots-Tag` 头。

请求示例（创建带站内视频内嵌与粉丝评论门槛的 Markdown 长文）：

```http
POST /api/v1/articles HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "title": "渲染管线色彩空间校对笔记",
  "summary": "梳理线性工作流与 Web 端封面导出的色差排查步骤。",
  "cover": "uploads/article-cover/2026/12/0194a1b0.webp",
  "format": "markdown",
  "markdown": "## 色彩配置基线\n\n导出前请先核对工程监看配置，确保输出曲线一致。\n\n::embed[video:DK1x9z8y7]",
  "tags": ["渲染", "色彩管理"],
  "visibility": "public",
  "status": "published",
  "ageRating": "all",
  "commentPolicy": {
    "mode": "followers_min_days",
    "minFollowDays": 7
  },
  "changeSummary": "初版发布"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "articleId": "0194a1b2-3c4d-7000-8a10-112233445566",
    "authorUid": 10042,
    "author": {
      "uid": 10042,
      "username": "reina",
      "nickname": "Reina"
    },
    "title": "渲染管线色彩空间校对笔记",
    "summary": "梳理线性工作流与 Web 端封面导出的色差排查步骤。",
    "cover": "uploads/article-cover/2026/12/0194a1b0.webp",
    "format": "markdown",
    "wordCount": 32,
    "readingTimeSeconds": 15,
    "tags": ["渲染", "色彩管理"],
    "visibility": "public",
    "status": "published",
    "ageRating": "all",
    "youthPoolApproved": false,
    "commentPolicy": {
      "mode": "followers_min_days",
      "minFollowDays": 7
    },
    "currentRevision": 1,
    "viewCount": 0,
    "createdAt": "2026-12-07T12:00:00Z",
    "updatedAt": "2026-12-07T12:00:00Z",
    "markdown": "## 色彩配置基线\n\n导出前请先核对工程监看配置，确保输出曲线一致。\n\n::embed[video:DK1x9z8y7]",
    "sanitizedHtml": "<h2 id=\"section-7c1e9f02\">色彩配置基线</h2>\n<p>导出前请先核对工程监看配置，确保输出曲线一致。</p>\n<p>::embed[video:DK1x9z8y7]</p>\n",
    "toc": [
      {
        "id": "section-7c1e9f02",
        "level": 2,
        "text": "色彩配置基线"
      }
    ],
    "paragraphs": [
      {
        "index": 0,
        "hash": "4a8b19c0d2e3f451",
        "preview": "导出前请先核对工程监看配置，确保输出曲线一致。"
      }
    ],
    "embeddedRefs": [
      {
        "kind": "video",
        "id": "DK1x9z8y7"
      }
    ],
    "embeddedCards": [
      {
        "kind": "video",
        "id": "DK1x9z8y7",
        "title": "色彩监看实操演示",
        "available": true
      }
    ]
  }
}
```

### 不可变修订历史、语义 Diff 与读者勘误协同

- **局部更新与修订递增规则**：
  `PATCH /api/v1/articles/{articleId}` 采用指针局部更新语义：仅更新请求 JSON 中显式传入的字段。只有当 `format`、`markdown`、`astBlocks` 或 `embeddedRefs` 任一正文属性出现在请求体中时，才会重跑富文本管线并递增 `currentRevision` 生成新的不可变修订快照；单纯修改 `tags`、`visibility` 或 `commentPolicy` 不会产生新修订号。
- **读者勘误闭环时序**：
  1. 读者从文章详情 `paragraphs[].hash` 定位目标段落锚点，调用 `POST /api/v1/articles/{articleId}/errata` 提交 `paragraphHash`（可选，传入时必须命中当前修订某一段落哈希）、`originalExcerpt` 与 `suggestedExcerpt`（各 `1–1000` 字符且两者不可相同）。
  2. `GET /api/v1/articles/{articleId}/errata` 按身份隔离可见范围：文章作者可查看 `pending`、`accepted`、`rejected` 全部勘误；普通访客仅返回 `accepted` 勘误，已登录读者额外返回本人提交的待审或被拒勘误。
  3. 作者调用 `POST /api/v1/articles/{articleId}/errata/{errataId}/accept` 采纳勘误：默认 `apply: true` 会优先在 `paragraphHash` 命中的段落内将 `originalExcerpt` 替换为 `suggestedExcerpt`（若作者后续已改写原文导致片段失配则返回 `409 articles.errata_excerpt_mismatch`，此时可先手工修改正文再传 `{"apply": false, "reviewNote": "已手动合并"}` 仅做归属确认）。自动替换成功时，新生成的 `RevisionDetailDTO` 会记录 `errataId` 以保留贡献溯源。
  4. 调用 `GET /api/v1/articles/{articleId}/revisions/{fromRev}/diff/{toRev}` 可获取任意两版之间的 `equal` / `insert` / `delete` 语义差异块及字符/行数变更汇总。

请求示例（读者提交锚定段落哈希的勘误建议）：

```http
POST /api/v1/articles/0194a1b2-3c4d-7000-8a10-112233445566/errata HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<reader-session>

{
  "paragraphHash": "4a8b19c0d2e3f451",
  "originalExcerpt": "确保输出曲线一致",
  "suggestedExcerpt": "确保 Rec.709 输出传递函数一致",
  "reason": "补充具体的目标色彩传递函数名称以避免歧义"
}
```

### 连载文集编排与订阅

- **所有权与幂等编排**：
  作者通过 `POST /api/v1/anthologies` 创建文集（`title` `1–120` 字符，`description` `<= 1000` 字符），再调用 `PUT /api/v1/anthologies/{anthologyId}/articles` 提交有序章节列表 `items`（最多 `500` 篇，单章 `chapterTitle` `<= 120` 字符，`order` 传 `0` 时按数组下标从 `1` 自动编号）。列表中每篇 `articleId` 必须真实存在、归属当前作者本人且不可重复。
- **访客章节过滤**：
  `GET /api/v1/anthologies/{anthologyId}` 水合章节摘要时，作者本人可见草稿与私有文章槽位；非作者访客自动过滤未发布及 `private` 章节，`followers_only` 章节仅向已关注该作者的访客展示。
- **订阅计数一致性**：
  `PUT` 与 `DELETE /api/v1/anthologies/{anthologyId}/subscription` 均为幂等接口：重复订阅或重复退订均返回 `200 OK` 与最新 `subscriberCount`，底层仅在订阅关系实际新增或删除时原子增减计数。

## 错误示范与排障

### 传入失效段落哈希或并发改稿后直接自动采纳勘误

- **错误写法**：
  1. 读者基于旧缓存提交 `paragraphHash`，但作者刚刚发布了新修订导致该段落哈希已变化；
  2. 作者已经手工改写了错别字所在句子，随后又以默认参数调用 `POST /api/v1/articles/{articleId}/errata/{errataId}/accept`。
- **错误响应（`422 Unprocessable Entity` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "articles.errata_excerpt_mismatch",
      "message": "The original excerpt could not be found in the current article revision.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`createErrata` 会校验非空 `paragraphHash` 必须存在于当前最新修订的 `paragraphs` 列表中（否则返回 `422 articles.invalid_paragraph_hash`）；`acceptErrata` 在 `apply: true` 时要求 `originalExcerpt` 仍能在当前正文中精确命中。若作者已手工合入修改，采纳时应显式传 `{"apply": false, "reviewNote": "已在最新修订合入"}`。

### 将他人文章或重复 `articleId` 编入文集

- **错误写法**：
  ```http
  PUT /api/v1/anthologies/0194a1c0-0000-7000-8a10-000000000001/articles HTTP/1.1
  Content-Type: application/json

  {
    "items": [
      { "articleId": "0194a1b2-3c4d-7000-8a10-112233445566", "order": 1 },
      { "articleId": "0194a1b2-3c4d-7000-8a10-112233445566", "order": 2 }
    ]
  }
  ```
- **错误响应（`422 Unprocessable Entity` / `403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "articles.duplicate_anthology_article",
      "message": "Duplicate article entry in anthology ordering.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：同一文集禁止重复收录同一篇 `articleId`，且不支持跨作者合辑（引用不存在或非本人名下的 `articleId` 会返回 `403 articles.anthology_article_forbidden`）。客户端提交章节排序前应在本地去重并仅从 `GET /api/v1/me/articles` 选择本人文章。

### 文章自引用内嵌或跨账号复用未授权图片 `assetKey`

- **错误写法**：在 `PATCH /api/v1/articles/{articleId}` 中通过 `::embed[article:<自身articleId>]` 内嵌当前文章自己，或将其他账号上传的 `assetKey` 填入 `cover`。
- **错误响应（`422 Unprocessable Entity` / `403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "articles.invalid_embed",
      "message": "One or more embedded internal references are invalid or inaccessible.",
      "details": [
        {
          "field": "embeddedRefs",
          "code": "articles.invalid_embed",
          "message": "article cannot embed itself"
        }
      ],
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`verifyEmbeds` 显式拦截文章自引用及不存在/不可见的站内目标；媒体存储层则强制核验 `cover` 与正文图片 `assetKey` 的上传所有者（不匹配返回 `403 articles.asset_ownership_mismatch`）。所有新图片均须通过当前作者会话调用 `POST /api/v1/articles/image-upload-sessions` 独立申请上传。

### 对已发布长文重复执行后台审核动作

- **错误写法**：两个审核员并发处理同一篇待审稿件，前一人已调用 `approve`，后一人继续调用 `approve` 或 `reject`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "articles.already_published",
      "message": "This article is already published.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：后台 `approve` 与 `reject` 仅允许作用于非 `published` 稿件。收到 `409 articles.already_published` 时，管理台应刷新待审队列并提示该稿件已被其他审核员放行。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `articles.already_published` | `409` | 后台对处于 `published` 状态的长文执行 `approve` 或 `reject` | 刷新待审列表，提示稿件已发布 |
| `articles.anthology_article_forbidden` | `403` | 编排文集章节时包含不存在或不属于当前作者的 `articleId` | 仅从当前登录作者的文章列表中选取章节 |
| `articles.anthology_not_found` | `404` | 目标 `anthologyId` 不存在 | 提示文集不存在或已删除并返回上一级页面 |
| `articles.asset_ownership_mismatch` | `403` | `cover` 或正文引用的图片 `assetKey` 不属于当前作者账号 | 重新通过 `image-upload-sessions` 上传图片后提交 |
| `articles.duplicate_anthology_article` | `422` | `PUT /api/v1/anthologies/{anthologyId}/articles` 的 `items` 存在重复 `articleId` | 去重章节数组后重新保存顺序 |
| `articles.entitlement_required` | `403` | 访问 `sponsors_only`、`vip_only` 或 `paid` 门槛的非试读长文且未满足赞助/会员/购买权益 | 引导访客完成赞助、开通会员或购买后重试 |
| `articles.errata_already_reviewed` | `409` | 对非 `pending` 状态的勘误重复执行 `accept` 或 `reject` | 刷新勘误列表展示最新审阅结果 |
| `articles.errata_excerpt_mismatch` | `409` | 采纳勘误且 `apply: true` 时，`originalExcerpt` 在当前修订正文中已无法匹配 | 刷新最新正文核对；若已手工修复则以 `apply: false` 提交采纳 |
| `articles.errata_not_found` | `404` | 指定 `errataId` 在当前文章下不存在 | 刷新勘误列表状态 |
| `articles.followers_only` | `403` | 访问 `visibility: "followers_only"` 的长文但当前访客未登录或未关注作者 | 展示关注作者后可读引导卡片 |
| `articles.forbidden` | `403` | 非作者本人尝试修改/删除长文、审阅勘误或修改/删除文集 | 隐藏非本人资源的编辑与管理操作入口 |
| `articles.invalid_content` | `422` | 正文为空、超过 `512 KiB` / `2000` 个 AST 块、内嵌超过 `32` 个或 AST 块字段不合法 | 检查编辑器非空状态、块结构完整性与字数体积上限 |
| `articles.invalid_embed` | `422` | 内嵌引用类型不受支持、目标实体不存在/不可见或长文自引用（见 `details`） | 按 `details` 高亮失效内嵌卡片并提示作者移除或替换 |
| `articles.invalid_format` | `422` | `format` 既不是 `markdown` 也不是 `ast` | 固定传 `markdown` 或 `ast` |
| `articles.invalid_input` | `422` | 标题/摘要/标签/修订说明/勘误字数越界、分级或评论策略参数不合法、上传非 `image/*` 或超 `20 MiB` | 按契约字段长度与枚举范围修正表单输入 |
| `articles.invalid_pagination` | `422` | `page`、`pageSize`、`sortBy` 或 `sortOrder` 超出允许范围 | 重置为默认分页 `page=1&pageSize=20` |
| `articles.invalid_paragraph_hash` | `422` | 提交勘误携带的 `paragraphHash` 未命中当前文章修订的任何段落锚点 | 重新拉取文章详情刷新 `paragraphs` 锚点后再定位提交 |
| `articles.invalid_purpose` | `422` | 图片上传会话 `purpose` 不是 `article-cover` 或 `article-image` | 按上传位置固定传 `article-cover` 或 `article-image` |
| `articles.invalid_revision` | `422` | 路径参数 `{revision}`、`{fromRev}` 或 `{toRev}` 不是正整数 | 传入大于等于 `1` 的整数修订号 |
| `articles.invalid_status` | `422` | 文章或勘误筛选/写入的 `status` 不在对应端点允许枚举内 | 检查各端点允许的状态集合（如作者创建不可直接传 `archived`） |
| `articles.invalid_uid` | `422` | `authorUid` 查询参数或路径 `{uid}` 不是正整数 | 传入正整数公开用户 `uid` |
| `articles.invalid_visibility` | `422` | `visibility` 不属于 `public`、`followers_only`、`sponsors_only`、`vip_only`、`paid`、`unlisted`、`private` 之一 | 限制可见性选择器枚举值 |
| `articles.not_found` | `404` | `articleId` 不存在，或非作者访问未发布 / `private` 状态的长文 | 展示稿件不存在或暂不可见页 |
| `articles.origin_denied` | `403` | 调用图片直传签名接口时请求 `Origin` 未通过站点上传源策略校验 | 确保从受信任的前端站点同源发起直传签名请求 |
| `articles.rate_limited` | `429` | 触发查询、发文或互动频控守卫（附 `Retry-After` 响应头） | 按 `Retry-After` 秒数退避冷却后再重试 |
| `articles.revision_not_found` | `404` | 指定的历史修订号在该文章下不存在 | 刷新修订列表确认有效 `currentRevision` 范围 |
| `articles.service_unavailable` | `503` | 文章存储、关系查询或内嵌水合依赖暂时不可用 | 保留本地草稿内容并提示稍后重试 |
| `articles.upload_unavailable` | `503` | 媒体直传签名服务未就绪或暂时不可用 | 提示图片上传服务暂不可用，稍后重试 |
| `articles.user_blocked` | `403` | 当前访客与文章或文集作者之间存在拉黑关系 | 展示因隐私或屏蔽设置无法访问提示 |
