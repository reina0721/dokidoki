# 社区文章与讨论内核（`domains.articles`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 统一富文档文章、技术教程、深度评测与可选挂载至单个兴趣圈子的带标题讨论帖生命周期，与 `video/videos` 物理集合隔离并支持通过 `extensions["domains.articles"]` 路由至独立数据库实例。域内提供双模富文本（16 种结构化 AST 块与扩展 GFM Markdown + 前置 LaTeX 公式保护）、草稿与线上版本双轨隔离（`expectedDraftVersion` CAS 自动保存）、`cv<articleNo>` 与 12 位 `DA1...` 双轨公开寻址、9 种可见性与服务端物理试读截断、魔数白名单受控附件、多人联名握手、圈子非破坏性版务移出、不可变修订快照与语义 Diff、读者勘误协同及连载文集编排。

对外暴露 `articles.store@1`、`articles.resolver@1`、`articles.circle-board@1`、`articles.views@1` 四项能力，并向 `space.works`、`feed.sources`、`tags.content-sources`、`comments.targets`（`"article"` 与 `"post"`）、`content.embed-resolvers`（`"article"` 与 `"anthology"`）、`embed.metadata`、`search.sources`、`moderation.targets`、`studio.publish-hooks`、`syndication.sources`（`"user"`、`"anthology"`、`"circle"`）、`risk.rollback-hooks`、`assets.uses`、`dataexport.sources`、`accounts.cleanup` 与 `maintenance.inspect` 贡献标准被动插槽。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/articles` | `Optional`（自动应用青少年分级与屏蔽规则） | 只读 · `admission.Lookup` | 分页查询公开文章与公开圈子讨论帖，支持分区、圈子/独立场域、数学公式/代码/附件特征、标签、作者与关键词筛选 |
| `POST /api/v1/articles` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 直接创建文章或草稿；首次发布自动分配 `articleNo`（`cv...`）与 `DA1...` 短码并生成修订 `#1` |
| `GET /api/v1/me/articles` | `RequireSession` | 只读 | 分页查询当前作者名下各状态（草稿/待审/已发布/已驳回/已归档）文章 |
| `POST /api/v1/articles/image-upload-sessions` | `RequireActiveSession`（校验上传签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` | 签发文章封面（`article-cover`）或正文插图（`article-image`）直传授权 |
| `POST /api/v1/articles/attachment-upload-sessions` | `RequireActiveSession`（校验上传签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` | 校验文件名后缀与白名单 MIME，签发受控非图片附件（`article-attachment`）直传授权 |
| `POST /api/v1/articles/drafts` | `RequireActiveSession` | 非幂等 · `admission.Guarded` | 初始化允许空标题/空正文的独立工作草稿记录（`draftVersion: 1`） |
| `GET /api/v1/articles/{articleId}/working-draft` | `RequireSession`（仅主作者） | 只读（未建工作草稿时按当前线上版本派生镜像） | 读取文章独立工作草稿，编辑期间不影响线上已发布版本 |
| `PUT /api/v1/articles/{articleId}/working-draft` | `RequireActiveSession`（仅主作者） | CAS 乐观锁（`expectedDraftVersion`） | 自动保存工作草稿并递增 `draftVersion`，不会推进线上 `currentRevision`；版本失配返回 `409` 及最新 `serverDraft` |
| `DELETE /api/v1/articles/{articleId}/working-draft` | `RequireSession`（仅主作者） | 幂等 | 放弃未发布工作草稿改动，恢复指向当前线上版本 |
| `POST /api/v1/articles/{articleId}/publish` | `RequireActiveSession`（仅主作者） | 非幂等 · `admission.Guarded` | 编译并发布工作草稿，执行分级风控/圈子模板校验、生成新不可变修订快照并清理工作草稿标记 |
| `GET /api/v1/articles/{articleId}` | `Optional`（支持 `UUIDv7`、`cv10042`、`10042`、`DA1...` 寻址） | 只读 | 获取文章详情；未解锁门槛稿件返回 `200 OK` 经服务端物理截断后的试读正文与 `accessGate` 元信息 |
| `PATCH /api/v1/articles/{articleId}` | `RequireActiveSession`（仅主作者） | 非幂等 · `admission.Guarded` | 直接局部更新文章元数据或正文；正文属性变更时追加新不可变修订快照 |
| `DELETE /api/v1/articles/{articleId}` | `RequireSession`（仅主作者） | 非幂等（重复删除返回 `404`） | 归档删除作者名下文章，同步扣减挂载圈子帖数并清理搜索/推荐索引 |
| `POST /api/v1/articles/{articleId}/unlock` | `Optional` | 幂等 · `admission.Interaction` | 校验 `visibility: "password"` 稿件访问密码，签发绑定当前密码摘要的无状态 HMAC `unlockToken` |
| `POST /api/v1/articles/{articleId}/views` | `Optional` | 6 小时窗口幂等去重 | 通过 16 分片异步缓冲池记录真实阅读计数（仅处于未解锁试读态时不计入阅读量） |
| `POST /api/v1/articles/{articleId}/attachments` | `RequireActiveSession`（仅主作者） | 非幂等 | 读取已上传对象前 `512 B` 魔数检验白名单文件签名并计算全量 `SHA-256`，绑定为文章附件 |
| `DELETE /api/v1/articles/{articleId}/attachments/{attachmentId}` | `RequireSession`（仅主作者） | 非幂等 | 解绑并移除指定文章附件，同步递减 `attachmentCount` |
| `POST /api/v1/articles/{articleId}/attachments/{attachmentId}/download` | `Optional`（强制完整阅读解锁权限） | 非幂等（递增 `downloadCount`） | 校验完整阅读权限后签发带 `Content-Disposition: attachment` 与 `nosniff` 约束的短效下载凭证 |
| `GET /api/v1/articles/{articleId}/collaborators` | `Optional` | 只读 | 列出文章联名共创作者（主作者可见 `pending` 邀请，普通访客仅见 `accepted` 联名者） |
| `POST /api/v1/articles/{articleId}/collaborators` | `RequireActiveSession`（仅主作者） | 非幂等 | 向目标 `uid` 发送带职能标签 `roleLabel` 的联名共创邀请并投递通知 |
| `DELETE /api/v1/articles/{articleId}/collaborators/{uid}` | `RequireSession`（主作者或被邀共创者本人） | 非幂等 | 主作者撤销共创署名或共创者主动退出联名 |
| `GET /api/v1/me/article-collaborations` | `RequireSession` | 只读 | 分页查询当前用户收到的文章联名共创邀请列表 |
| `POST /api/v1/me/article-collaborations/{articleId}/accept` | `RequireActiveSession` | 非幂等（非 `pending` 返回 `409`） | 接受联名邀请，挂载至共创者个人空间与粉丝流 |
| `POST /api/v1/me/article-collaborations/{articleId}/decline` | `RequireActiveSession` | 非幂等（非 `pending` 返回 `409`） | 婉拒待处理的联名共创邀请 |
| `POST /api/v1/articles/{articleId}/circle-mount` | `RequireActiveSession`（仅主作者 + 目标圈子活跃成员） | 幂等 | 将文章挂载或迁移至指定兴趣圈子并校验子板块 Flair 模板键值 |
| `DELETE /api/v1/articles/{articleId}/circle-mount` | `RequireActiveSession`（主作者或所属圈子 `moderator+`） | 非幂等（未挂载返回 `409`） | 作者主动撤出圈子（`200`）或圈子版务非破坏性移出本圈（`204`，写公开版务日志并通知作者，不删原稿） |
| `GET /api/v1/articles/{articleId}/revisions` | `Optional`（强制完整阅读解锁权限） | 只读 | 分页列出文章历史修订摘要 |
| `GET /api/v1/articles/{articleId}/revisions/{revision}` | `Optional`（强制完整阅读解锁权限） | 只读 | 按正整数修订号读取单次历史快照原文与 AST 块 |
| `GET /api/v1/articles/{articleId}/revisions/{fromRev}/diff/{toRev}` | `Optional`（强制完整阅读解锁权限） | 只读 | 计算两个修订版本之间的语义级文本差异分段与增删字数统计 |
| `POST /api/v1/articles/{articleId}/errata` | `RequireActiveSession`（强制完整阅读解锁权限） | 非幂等 · `admission.Interaction` | 针对当前修订版本及可选 `blockId` / `paragraphHash` 提交读者勘误建议 |
| `GET /api/v1/articles/{articleId}/errata` | `Optional`（强制完整阅读解锁权限） | 只读 | 分页查询文章勘误列表（作者可见全状态，读者仅见已采纳及本人提交项） |
| `POST /api/v1/articles/{articleId}/errata/{errataId}/accept` | `RequireActiveSession`（仅主作者） | 非幂等（已审返回 `409`） | 采纳待处理勘误，默认按锚点替换原文并生成带 `errataId` 归属的新修订版本 |
| `POST /api/v1/articles/{articleId}/errata/{errataId}/reject` | `RequireActiveSession`（仅主作者） | 非幂等（已审返回 `409`） | 驳回待处理勘误并附可选审阅备注 |
| `POST /api/v1/anthologies` | `RequireActiveSession` | 非幂等 · `admission.Guarded` | 创建连载专栏文集 |
| `GET /api/v1/anthologies` | `Optional` | 只读 | 分页查询公开文集，支持关键词 `q` 与完结状态 `completed` 筛选 |
| `GET /api/v1/anthologies/{anthologyId}` | `Optional`（校验双向拉黑与订阅状态） | 只读 | 获取文集详情与按可见性过滤后的有序章节目录 |
| `PATCH /api/v1/anthologies/{anthologyId}` | `RequireActiveSession`（仅文集作者） | 幂等 | 局部更新文集标题、简介、封面或完结标记 |
| `DELETE /api/v1/anthologies/{anthologyId}` | `RequireSession`（仅文集作者） | 非幂等（重复删除返回 `404`） | 删除文集并清理关联订阅记录 |
| `PUT /api/v1/anthologies/{anthologyId}/articles` | `RequireActiveSession`（仅文集作者且所有文章归属本人） | 幂等 | 全量替换文集内文章章节编排顺序与章节标题 |
| `PUT /api/v1/anthologies/{anthologyId}/subscription` | `RequireActiveSession` | 幂等 · `admission.Interaction` | 订阅指定文集并原子递增订阅人数 |
| `DELETE /api/v1/anthologies/{anthologyId}/subscription` | `RequireActiveSession` | 幂等 | 取消订阅指定文集并原子递减订阅人数 |
| `GET /api/v1/me/anthology-subscriptions` | `RequireSession` | 只读 | 分页查询当前账号已订阅的文集列表 |
| `GET /api/v1/users/{uid}/anthologies` | `Optional`（校验双向拉黑） | 只读 | 按作者公开正整数 `uid` 分页查询其创建的文集 |
| `GET /api/v1/admin/articles` | `RequirePermission` + `admin.articles.moderate` | 只读 | 后台按状态、圈子/独立场域 `venue`、先发后审标记 `flagged`、附件存在性、作者、标签及 `cv`/`DA1`/关键词检索全量文章 |
| `GET /api/v1/admin/articles/pending` | `RequirePermission` + `admin.articles.moderate` | 只读 | 后台分页查询待审核文章队列 |
| `GET /api/v1/admin/articles/pending/{articleId}` | `RequirePermission` + `admin.articles.moderate` | 只读 | 查看待审稿件的完整正文、AST 块、附件清单与净化 HTML（已离开待审队列返回 `404`） |
| `GET /api/v1/admin/articles/{articleId}` | `RequirePermission` + `admin.articles.moderate` | 只读 | 后台按任意文章标识符读取任意状态（含草稿、私密与已归档）完整正文与附件 |
| `POST /api/v1/admin/articles/{articleId}/approve` | `RequirePermission` + `admin.articles.moderate` | 非幂等（已发布返回 `409`） | 后台审核通过待审或已驳回文章，首次发布自动补齐 `articleNo`/`DA1` 并记录审计事件 |
| `POST /api/v1/admin/articles/{articleId}/reject` | `RequirePermission` + `admin.articles.moderate` | 非幂等（已发布返回 `409`） | 后台驳回文章，写入 `rejectReason` 并记录审计事件 |
| `DELETE /api/v1/admin/articles/{articleId}` | `RequirePermission` + `admin.articles.moderate` | 非幂等 | 后台强制归档删除违规文章并记录审计事件 |

## 动态配置（`runtimecfg` 命名空间 `articles`）

| 键名 | 类型 | 默认值 | 取值范围 | 说明 |
|---|---|---|---|---|
| `publishReviewMode` | `string` | `"risk_tiered"` | `"risk_tiered"` \| `"strict_pre_review"` | 发文审核模式：`risk_tiered` 按敏感词风险分级直出/先发后审/静默待审，`strict_pre_review` 强制全量先进待审池 |
| `defaultPreviewBlocks` | `int` | `3` | `1..20` | 未显式插入 `paywall_divider` 的门槛文章默认保留试读顶层块数（同时受总块数 `30%` 上限约束） |
| `maxAttachmentsPerArticle` | `int` | `16` | `0..64` | 单篇文章允许绑定的受控非图片附件数量上限 |
| `hotGravity` | `float` | `1.5` | `0.2..5.0` | 文章与圈子讨论热度分的时间衰减指数 |
| `unlockTokenTTLHours` | `int` | `168` | `1..8760` | 密码保护文章解锁令牌 `unlockToken` 的有效时长（小时） |

## 能力详解与调用示例

### 双轨寻址、草稿与线上版本隔离及 CAS 自动保存

- **四形态统一寻址**：
  所有 `{articleId}` 路径参数（以及全站搜索 `GET /api/v1/search` 的 `directMatch` 直达卡片、评论目标 `comments.targets`）同时兼容内部主键 `UUIDv7`、首次发布自动分配的自增专栏号 `cv10042`（或纯正整数 `10042`）、以及由 `articleNo` 经可逆 Feistel 双射生成的 12 位 `DA1...` Base58 短码。草稿阶段不占用公开专栏号，仅在首次转入 `published` 时原子分配且终身不变。
- **线上已发布版本与在编工作草稿物理隔离**：
  1. 创作台点击新建时调用 `POST /api/v1/articles/drafts`（允许空请求体 `{}`，零必填校验），获得 `articleId` 与 `draftVersion: 1`。
  2. 编辑任何状态（包括线上已发布的 `v1` 文章）时，先调用 `GET /api/v1/articles/{articleId}/working-draft` 拉取工作草稿；每次自动保存调用 `PUT /api/v1/articles/{articleId}/working-draft` 并携带上一次响应的 `expectedDraftVersion`。自动保存仅推进 `article-working-drafts.draftVersion` 并将主表标记 `hasUnpublishedDraft: true`，**绝不覆盖线上已发布的 `v1` 正文，也不虚增 `currentRevision`**。
  3. 确认发布时调用 `POST /api/v1/articles/{articleId}/publish`：服务端对工作草稿执行完整富文本编译、内嵌存活校验、分区与圈子 Flair 模板校验及 `publishReviewMode` 审核路由，生成正式不可变修订快照（`v1`、`v2`...）并清除未发布草稿标记；若想放弃未发布修改，调用 `DELETE /api/v1/articles/{articleId}/working-draft` 即可一键回退至线上版本。

请求示例（携带乐观锁版本号自动保存双模工作草稿）：

```http
PUT /api/v1/articles/0194a1b2-3c4d-7000-8a10-112233445566/working-draft HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "expectedDraftVersion": 1,
  "title": "物理弹簧动画与频次反比曲线推导",
  "subtitle": "兼谈 CJK 混排阅读器零布局偏移实践",
  "format": "markdown",
  "markdown": "## 临界阻尼方程\n\n当阻尼比 $\\zeta = 1$ 时系统最快无超调收敛：\n\n$$\nm\\ddot{x} + c\\dot{x} + kx = 0\n$$\n\n:::tip[交互准则]\n高频微交互保持 `<= 150ms` 瞬时响应。\n:::\n\n::paywall\n\n后续章节给出完整状态机推导与压测数据。",
  "partition": "tech",
  "visibility": "sponsors_only",
  "requiredTierId": "tier-pro"
}
```

### 16 种结构化 AST 块、LaTeX 公式前置保护与 13 类站内内嵌

- **双输入双向无损编译与前置公式保护**：
  - `format: "markdown"`（上限 `1 MiB`）在进入 GFM Markdown 解析器前，先将行内公式 `$...$` 与独立公式块 `$$...$$` 提取为不可变占位符，防止下划线 `_`、星号 `*` 与反斜杠 `\` 被误解析为斜体或转义符，解析完成后再无损还原并标记 `hasMath: true`。
  - `format: "ast"`（最多 `3000` 块）与扩展 GFM 指令双向互转，支持 16 种块类型：`heading`（`1..6`）、`paragraph`、`code`（支持 `language`、`filename` 与 `highlightLines`，如 ```` ```go title="buffer.go" {12,18-24} ````）、`math_block`、`quote`（含 `attribution`）、`list`（`bullet` / `ordered` / `task` 勾选态 `checked`）、五级 `callout`（`:::note|tip|important|warning|caution[标题]`）、可折叠/防剧透 `details`（`:::details[标题]{spoiler}`，支持嵌套子块 `children`）、GFM `table`（含列对齐 `alignments`）、`mermaid`（源码上限 `32 KiB`，仅由客户端无脚本 SVG 沙箱渲染）、单图与多图画廊 `image`（单块 `1..12` 张，携带宽高与 `blurHash` 消除 CLS）、`embed`、`attachment`（`::attachment[attId]`）、`footnote_def`、单篇最多 1 处的试读分割线 `paywall_divider`（`::paywall`）以及 `divider`。
  - **持久化块锚点 `blockId`**：未显式指定 `id` 的块由服务端按块序号与内容指纹分配稳定 `blk_<12hex>`，并在跨次改稿与勘误自动采纳时按内容哈希匹配继承旧 `blockId`，使锚定在该段落上的页边段评（`GET /api/v1/comments/article/{articleRef}?blockId=...`）在改稿后依然稳固吸附。
- **13 类多态站内卡片内嵌**：
  单篇最多内嵌 `32` 个站内对象，`kind` 覆盖 `video`（支持时间戳深链 `::embed[video:DK1x9z8y7@125]` 或 `startSeconds: 125`）、`moment`、`article`（禁止自引用）、`anthology`、`collection`、`poll`、`debate`、`form`、`question`、`answer`、`visual_work`、`entry`、`circle`。

### 9 种可见性、服务端物理试读截断与密码解锁令牌

- **9 种可见范围**：
  `public`、`followers_only`、`circle_members_only`（仅所属圈子活跃未封禁成员可读；挂载至 `invite_private` 私密圈子时服务端强制钳制为此可见性，且绝不流入公开作者空间、搜索、推荐流与 RSS）、`sponsors_only`、`vip_only`、`paid`、`password`、`unlisted`（持链接可读，不入公开列表/搜索）、`private`。
- **服务端物理试读截断（杜绝前端 CSS 假遮罩泄密）**：
  当未满足门槛的访客请求 `GET /api/v1/articles/{articleId}` 访问 `followers_only`、`sponsors_only`、`vip_only`、`paid` 或未解锁 `password` 稿件时，接口不返回粗暴的整页 `403`，而是返回 **`200 OK`**：
  - 保留文章标题、作者/共创者卡片、完整 `toc` 大纲以及 `paywall_divider` 之前的试读块（若作者未手动放置分割线，则按 `defaultPreviewBlocks` 截取开头并封顶不超过总块数的 `30%`，单块短帖仅暴露摘要与 `0` 正文块）；
  - **分割线之后的 `astBlocks`、`markdown`、`sanitizedHtml`、`paragraphs`、`embeddedRefs`、`embeddedCards` 与全部 `attachments` 在 Go 进程内存中物理剥离**，同时返回 `accessGate`（含 `gateKind`、`requiredTierId`、`hiddenBlockCount`、`hiddenWordCount`、`hiddenAttachmentCount`）供阅读器渲染解锁卡片；
  - 所有子资源端点（`/revisions*`、`/errata*`、`/attachments/{attachmentId}/download`）对未完全解锁访客严格执行完整权限校验并返回 `403`，封死绕过正文接口偷读全文或下载付费附件的旁路。
- **无状态密码解锁**：
  对 `visibility: "password"` 稿件，访客调用 `POST /api/v1/articles/{articleId}/unlock` 提交 `{"password": "..."}`，校验通过后获得无状态 HMAC 签名的 `unlockToken`（绑定 `articleId`、当前 `passwordHash` 与过期时间；作者一旦修改或清除密码，旧令牌立即自动失效）。后续请求详情、段评或附件下载时通过请求头 `X-Article-Unlock-Token: <token>`（或查询参数 `?unlockToken=`）携带即可读取全文。

### 魔数白名单受控附件与防 XSS 强制下载

1. 作者先调用 `POST /api/v1/articles/attachment-upload-sessions` 提交 `filename`、`contentType` 与 `sizeBytes`（按会员等级配额 `25 / 100 / 150 / 250 MiB`；后缀黑名单直接拦截 `.exe`、`.dll`、`.bat`、`.ps1`、`.js`、`.sh`、`.elf`、`.html`、`.svg` 等高危扩展名），获取 `purpose: "article-attachment"` 直传凭证。
2. 客户端直传完成后，调用 `POST /api/v1/articles/{articleId}/attachments` 绑定附件：服务端从对象存储拉取文件头部前 `512 B` 实测文件魔数签名（仅放行 `%PDF-`、`PK\x03\x04` ZIP/EPUB、`7z`、`gzip`、`ustar` TAR 及无 NUL 字节且不含 `<!doctype html`/`<html`/`<script`/`<svg` 多态伪装头部的合法 UTF-8 纯文本/Markdown/JSON/CSV；命中 `MZ`、`0x7F ELF`、Mach-O、`#!` 或伪装脚本立即拒绝并返回 `422 articles.attachment_unsafe_file`），同时流式校验全量 `SHA-256` 摘要与真实字节数。
3. 读者下载时调用 `POST /api/v1/articles/{articleId}/attachments/{attachmentId}/download`：通过文章完整阅读权限校验后递增 `downloadCount`，返回强制携带 `Content-Disposition: attachment; filename*=UTF-8''...` 与 `X-Content-Type-Options: nosniff` 的短效下载链接。

### 单圈挂载、非破坏性版务移出与多人联名握手

- **单圈归属与主场隔离（`circleOnly`）**：
  每篇文章可独立发表（`circleId: ""`），也可挂载至 `1` 个已加入的活跃圈子（`circleId` + 可选 `flairId` + `templateValues`）。默认挂载公开圈子的文章同时出现在圈子信息流、作者个人空间与关注流；若勾选 `circleOnly: true`，则仅在该圈子信息流展示，不刷屏作者个人主页与粉丝关注流。
- **非破坏性版务「移出本圈」**：
  圈子 `moderator` 及以上版务调用 `DELETE /api/v1/articles/{articleId}/circle-mount`（或兼容路径 `POST /api/v1/circle-posts/{postId}/remove`）时，仅解除该文章与本圈的挂载关系（清空 `circleId`/`flairId` 与圈内置顶/加精/锁帖标记、扣减圈子 `postCount`、写入不可变公开版务日志并向作者发送原因通知；若原圈为 `invite_private` 私密圈子则同步把文章可见性降为 `private` 防意外外泄），**绝不销毁作者名下的文章原稿、历史修订与评论资产**。
- **双向确认联名共创**：
  主作者调用 `POST /api/v1/articles/{articleId}/collaborators` 邀请共创者；受邀者在创作中心调用 `POST /api/v1/me/article-collaborations/{articleId}/accept` 确认后，双方头像与 `roleLabel` 并列展示于文章页眉，作品自动聚合进共创者个人空间与粉丝动态流（联名者不越权删除原稿或修改付费收款配置）。

## 错误示范与排障

### 多端并发自动保存触发 `409 articles.draft_version_conflict`

- **错误写法**：作者在桌面端与平板端同时打开同一篇写作台，平板端已保存至 `draftVersion: 4`，桌面端仍携带旧的 `expectedDraftVersion: 3` 调用 `PUT /api/v1/articles/{articleId}/working-draft`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "articles.draft_version_conflict",
      "message": "Working draft has been updated elsewhere. Compare with the latest server draft.",
      "params": {
        "currentDraftVersion": 4,
        "serverDraft": {
          "articleId": "0194a1b2-3c4d-7000-8a10-112233445566",
          "draftVersion": 4,
          "title": "平板端更新后的标题"
        }
      },
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`expectedDraftVersion > 0` 且不等于服务端最新 `draftVersion` 时拒绝盲目覆盖，并在 `error.params.serverDraft` 中直接带回最新服务端草稿快照。客户端应弹出本地缓冲与 `serverDraft` 的差异对比视图，由作者选择保留本地（以最新 `currentDraftVersion` 重试）或加载服务端版本。

### 伪造 `.txt` / `.pdf` 扩展名上传可执行文件或 HTML 脚本多态附件

- **错误写法**：将 Windows `MZ` 可执行文件或含 `<script>` 的 HTML 页面重命名为 `notes.txt` 直传对象存储后，调用 `POST /api/v1/articles/{articleId}/attachments` 绑定。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "articles.attachment_unsafe_file",
      "message": "Uploaded attachment failed file signature safety verification.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：绑定接口不信任客户端声明的扩展名或 `mimeType`，强制读取对象存储真实头部字节校验魔数签名与 `SHA-256`。请仅上传真实符合 PDF、ZIP/EPUB、7z、GZIP、TAR 或无脚本标签的 UTF-8 文本/数据附件。

### 未解锁付费/密码试读文章直接请求历史修订或附件下载

- **错误写法**：访客通过 `GET /api/v1/articles/{articleId}` 拿到 `200 OK` 试读响应（`accessGate.locked == true`）后，直接请求 `GET /api/v1/articles/{articleId}/revisions/1` 或 `POST /api/v1/articles/{articleId}/attachments/{attachmentId}/download`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "articles.password_required",
      "message": "This article is protected by an access password.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：仅主详情接口开启非阻断试读截断；修订历史、Diff、勘误与附件下载均强制校验完整阅读权限。客户端在 `accessGate.locked == true` 时应隐藏或禁用历史修订与附件下载触发器，待完成关注、赞助/购入或密码解锁拿到 `unlockToken` 后再发起调用。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `articles.already_published` | `409` | 后台对已处于 `published` 状态的文章执行 `approve` 或 `reject` | 刷新待审列表，提示稿件已发布 |
| `articles.anthology_article_forbidden` | `403` | 编排文集章节时包含不存在或不属于当前作者的文章 | 仅从当前登录作者的文章列表中选取章节 |
| `articles.anthology_not_found` | `404` | 目标 `anthologyId` 不存在 | 提示文集不存在或已删除并返回上一级页面 |
| `articles.asset_ownership_mismatch` | `403` | `cover`、正文插图或附件 `assetKey` 不属于当前作者账号 | 重新通过当前会话的上传签名接口直传资产 |
| `articles.attachment_limit_reached` | `409` | 单篇文章绑定附件数已达 `maxAttachmentsPerArticle` 上限 | 移除旧附件或打包压缩后再绑定 |
| `articles.attachment_not_found` | `404` | 指定 `attachmentId` 在当前文章下不存在 | 刷新文章详情附件清单 |
| `articles.attachment_unsafe_file` | `422` | 附件对象不存在、`SHA-256` 失配，或文件头部魔数命中可执行二进制/HTML/SVG 脚本特征 | 提示文件签名校验未通过，引导上传合规文档或压缩包 |
| `articles.circle_banned` | `403` | 作者处于目标圈子封禁期内，尝试挂载或向该圈发文 | 提示用户已被该圈子封禁 |
| `articles.circle_locked` | `409` | 文章挂载于圈子且已被版务锁帖，作者尝试修改或重新发布 | 提示讨论帖已被圈子版务锁定 |
| `articles.circle_members_only` | `403` | 非圈子成员尝试向圈子发文，或访问私密圈子 / `circle_members_only` 文章 | 引导访客先申请或核销邀请码加入对应圈子 |
| `articles.circle_muted` | `403` | 作者处于目标圈子禁言期内，尝试挂载或向该圈发文 | 展示圈内禁言提示 |
| `articles.circle_not_found` | `404` | 挂载的目标 `circleId` / `slug` 不存在或未激活 | 刷新已加入圈子列表重新选择 |
| `articles.circle_not_mounted` | `409` | 对当前未挂载任何圈子的文章调用 `DELETE /circle-mount` | 刷新文章圈子挂载状态 |
| `articles.collaborator_conflict` | `409` | 邀请作者本人、重复邀请已确认共创者，或对非 `pending` 邀请执行 `accept`/`decline` | 刷新共创协作者状态列表 |
| `articles.collaborator_not_found` | `404` | 目标共创用户 `uid` 或联名邀请记录不存在 | 核对目标用户 `uid` 或刷新邀请收件箱 |
| `articles.content_blocked` | `422` | 标题、副标题、摘要或正文命中敏感词拦截（`reject`）策略 | 提示作者修改违规措辞后重新提交 |
| `articles.draft_version_conflict` | `409` | `expectedDraftVersion` 与服务端当前 `draftVersion` 不一致（`params.serverDraft` 含最新草稿） | 展示本地与云端草稿对比面板，合并后更新版本号保存 |
| `articles.duplicate_anthology_article` | `422` | `PUT /api/v1/anthologies/{anthologyId}/articles` 的 `items` 存在重复 `articleId` | 去重章节数组后重新保存顺序 |
| `articles.entitlement_required` | `403` | 未满足 `sponsors_only`、`vip_only` 或 `paid` 权益时请求历史修订、勘误或附件下载 | 引导访客完成赞助、开通会员或单篇解锁 |
| `articles.errata_already_reviewed` | `409` | 对非 `pending` 状态的勘误重复执行 `accept` 或 `reject` | 刷新勘误列表展示最新审阅结果 |
| `articles.errata_excerpt_mismatch` | `409` | 采纳勘误且 `apply: true` 时，`originalExcerpt` 在当前修订正文中已无法匹配 | 刷新最新正文核对；若已手工修复则以 `apply: false` 提交采纳 |
| `articles.errata_not_found` | `404` | 指定 `errataId` 在当前文章下不存在 | 刷新勘误列表状态 |
| `articles.flair_not_found` | `404` | 挂载指定的 `flairId` 在目标圈子下不存在 | 重新拉取目标圈子子板块列表 |
| `articles.followers_only` | `403` | 未关注作者时请求 `followers_only` 文章的历史修订、勘误或附件下载 | 引导关注作者后再执行操作 |
| `articles.forbidden` | `403` | 非主作者尝试修改/删除文章、管理工作草稿/附件/共创者，或无圈子版务权限尝试移出文章 | 隐藏非授权角色的管理操作入口 |
| `articles.invalid_content` | `413` / `422` | 请求体超 `RichJSONMaxBytes`（`413`），或正文为空、超 `1 MiB` / `3000` 个 AST 块、Mermaid 超 `32 KiB`、内嵌超 `32` 个 | 检查正文体积、块结构完整性与内嵌数量上限 |
| `articles.invalid_embed` | `422` | 内嵌引用类型不受支持、目标实体不存在/不可见或文章自引用（见 `details`） | 按 `details` 高亮失效内嵌卡片并提示移除或替换 |
| `articles.invalid_format` | `422` | `format` 既不是 `markdown` 也不是 `ast` | 固定传 `markdown` 或 `ast` |
| `articles.invalid_input` | `400` / `422` | JSON 语法错误/含未知字段（`400`），或标题/摘要/标签/角色名/附件 MIME 与后缀越界（`422`） | 按 OpenAPI 契约长度与枚举范围修正请求参数 |
| `articles.invalid_pagination` | `422` | `page`、`pageSize`、`sortBy` 或 `sortOrder` 超出允许范围 | 重置为默认分页 `page=1&pageSize=20` |
| `articles.invalid_paragraph_hash` | `422` | 提交勘误携带的 `blockId` 或 `paragraphHash` 未命中当前修订的任何块锚点 | 重新拉取文章详情刷新 `paragraphs` / `astBlocks` 锚点 |
| `articles.invalid_partition` | `422` | `partition` / `subPartition` 长度越界、子分区无父分区或未在发现域分区目录注册 | 从 `GET /api/v1/partitions` 选择有效分区标识 |
| `articles.invalid_password` | `403` / `422` | 解锁密码错误（`403`），或设置 `visibility: "password"` 时密码为空/超 `128` 字符（`422`） | 提示重新输入正确访问密码，或补齐合规密码 |
| `articles.invalid_purpose` | `422` | 图片上传会话 `purpose` 不是 `article-cover` 或 `article-image` | 按槽位传入 `article-cover` 或 `article-image`（附件请走 `attachment-upload-sessions`） |
| `articles.invalid_revision` | `422` | 路径参数 `{revision}`、`{fromRev}` 或 `{toRev}` 不是正整数 | 传入大于等于 `1` 的整数修订号 |
| `articles.invalid_status` | `422` | 文章、勘误或协作邀请的 `status` 不在对应端点允许枚举内 | 检查各端点允许的状态枚举集合 |
| `articles.invalid_uid` | `422` | `authorUid` 查询参数或路径 `{uid}` 不是正整数 | 传入正整数公开用户 `uid` |
| `articles.invalid_visibility` | `422` | `visibility` 不在 9 种枚举内、未挂载圈子却传 `circle_members_only`、或对非密码文章调用 `/unlock` | 按当前挂载场域限制可见性枚举 |
| `articles.multiple_paywalls` | `422` | 单篇文章包含超过 `1` 处 `paywall_divider`（`::paywall`） | 保留唯一一处试读分割线后重新保存 |
| `articles.not_found` | `404` | 文章标识符不存在，或非作者/共创者访问未发布 / `private` 状态的文章 | 展示稿件不存在或暂不可见页 |
| `articles.origin_denied` | `403` | 调用图片或附件直传签名接口时请求 `Origin` 未通过站点上传源策略校验 | 确保从受信任的前端站点同源发起直传签名请求 |
| `articles.password_required` | `403` | 未携带有效 `unlockToken` 请求 `password` 保护文章的历史修订、勘误或附件下载 | 弹出密码解锁框调用 `POST /unlock` 获取令牌后重试 |
| `articles.rate_limited` | `429` | 触发查询、发文、草稿创建、解锁或互动频控守卫（附 `Retry-After` 响应头） | 按 `Retry-After` 秒数退避冷却后再重试 |
| `articles.revision_not_found` | `404` | 指定的历史修订号在该文章下不存在 | 刷新修订列表确认有效 `currentRevision` 范围 |
| `articles.service_unavailable` | `503` | 存储、对象校验、圈子场域或内嵌水合依赖暂时不可用 | 保留本地草稿缓存并提示稍后重试 |
| `articles.template_validation_failed` | `422` | 挂载或发往圈子时 `templateValues` 未通过子板块 Flair 模板校验（见 `details`） | 按 `details[].field` 高亮对应模板字段修正后重试 |
| `articles.upload_unavailable` | `503` | 媒体或附件直传签名服务未就绪或暂时不可用 | 提示上传服务暂不可用，稍后重试 |
| `articles.user_blocked` | `403` | 当前访客与文章或文集作者之间存在双向拉黑关系 | 展示因隐私或屏蔽设置无法访问提示 |
