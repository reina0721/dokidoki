# 社区协作百科（`domains.wiki`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 社区协作百科词条生命周期，覆盖词条创建、协作者编辑提案与语义级 Diff 审阅、带乐观修订冲突校验的事务合并、只增不改（Append-Only）历史版本回滚、管理员锁定保护以及基于 L1 缓存（`wiki-glossary`）的高吞吐批量术语卡查询。词条寻址参数 `{entryRef}` 同时接受不可变 `entryId`（UUIDv7）与规范化小写 `slug`，对外提供跨叶窄端口 `wiki.glossary@1.0.0`，通过 `runtimecfg` 命名空间 `wiki` 热更新运行配额，并向 `comments.targets`、`content.embed-resolvers`、`search.sources`、`tags.content-sources`、`moderation.targets`、`embed.metadata`、`assets.uses`、`dataexport.sources`、`accounts.cleanup` 与 `maintenance.inspect` 暴露标准贡献槽。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/wiki/image-upload-sessions` | `RequireActiveSession`（非禁言；校验上传签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` | 签发 `wiki-image` 用途的对象存储图片直传授权 |
| `POST /api/v1/wiki/entries` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 原子创建百科词条与初始修订快照 `#1` |
| `GET /api/v1/wiki/entries` | `Optional` | 只读 · `admission.Lookup` | 分页检索已发布词条，支持 `q`、`category`、`tagIds` 与 `locked` 筛选 |
| `GET /api/v1/wiki/entries/{entryRef}` | `Optional` | 只读 | 按 `entryId` 或规范化 `slug` 读取词条正文、净化 HTML 与目录 |
| `POST /api/v1/wiki/entries/{entryRef}/proposals` | `RequireActiveSession`（锁定词条需具备 `admin.wiki.moderate`） | 非幂等 · `admission.Interaction` | 提交词条编辑提案，受单用户待审配额约束 |
| `GET /api/v1/wiki/entries/{entryRef}/proposals` | `Optional` | 只读 | 分页查看词条编辑提案列表，支持按 `status` 筛选 |
| `GET /api/v1/wiki/proposals/{proposalId}` | `Optional` | 只读 | 读取提案详情及相对 `baseRevision` 与当前版本的双份语义 Diff |
| `DELETE /api/v1/wiki/proposals/{proposalId}` | `RequireSession`（仅提案提交者本人） | 非幂等（非待审返回 `409`） | 撤回本人名下尚处于 `pending` 状态的编辑提案 |
| `GET /api/v1/wiki/entries/{entryRef}/revisions` | `Optional` | 只读 | 分页读取词条只增历史修订快照摘要（按修订号倒序） |
| `GET /api/v1/wiki/entries/{entryRef}/revisions/diff` | `Optional` | 只读 | 计算 `from` 与 `to` 两个修订快照之间的语义级差异分段与统计 |
| `POST /api/v1/wiki/glossary/batch` | `Optional`（公开接口） | 幂等 · `admission.Lookup` | 按 `entryId`、`slug` 或规范化 `alias` 批量解析术语卡，命中 L1 `hotcache` |
| `GET /api/v1/admin/wiki/proposals` | `RequirePermission` + `admin.wiki.moderate` | 只读 · `no-store` | 管理端全局分页查看所有词条的编辑提案队列（默认 `status=pending`，支持 `entryRef` 筛选并回填词条标题/版本过期态） |
| `POST /api/v1/admin/wiki/proposals/{proposalId}/approve` | `RequirePermission` + `admin.wiki.moderate` | 非幂等（非待审或冲突返回 `409`） | 单事务合并待审提案、递增 `currentRevision`、追加修订快照、失效缓存并记审计 |
| `POST /api/v1/admin/wiki/proposals/{proposalId}/reject` | `RequirePermission` + `admin.wiki.moderate` | 非幂等（非待审返回 `409`） | 驳回待审提案并记录审阅备注与审计事件 |
| `POST /api/v1/admin/wiki/entries/{entryRef}/rollback` | `RequirePermission` + `admin.wiki.moderate` | 非幂等 | 以追加新版本 `N+1` 的方式恢复目标历史快照、失效缓存并记审计 |
| `PUT /api/v1/admin/wiki/entries/{entryRef}/lock` | `RequirePermission` + `admin.wiki.moderate` | 幂等 | 锁定词条并记录 `lockReason`、操作者与时间，失效术语卡缓存并记审计 |
| `DELETE /api/v1/admin/wiki/entries/{entryRef}/lock` | `RequirePermission` + `admin.wiki.moderate` | 幂等（不读取请求体） | 解除词条锁定、失效术语卡缓存并记审计 |

## 能力详解与调用示例

### 词条图片直传与创建

- **调用时序**：
  1. 若词条包含封面或正文插图，先调用 `POST /api/v1/wiki/image-upload-sessions`（固定用途 `wiki-image`，`contentType` 须以 `image/` 开头，默认上限 `10 MiB`，硬上限 `20 MiB`）获取直传授权与 `assetKey`。
  2. 向 `uploadUrl` 上传图片字节。
  3. 调用 `POST /api/v1/wiki/entries`，将 `assetKey` 写入 `coverKey`、`imageKeys` 或 Markdown 图片语法 `![alt](<assetKey>)`。
- **字段与规范化规则**：
  - `slug` 省略时按 `title` 自动派生，规范化为小写 ASCII/CJK 字母数字与 `-` 组合（`1–120` 字符），全站唯一；重复 `slug` 返回 `409 wiki.slug_exists`。
  - `aliases` 自动折叠空白、转小写并去重，数量受 `runtimecfg` `wiki.maxAliasesPerEntry`（默认 `20`）约束，单条上限 `80` 字符。
  - `bodyMarkdown` 上限受 `wiki.maxBodyRunes`（默认 `100000`）控制，服务端经 GFM 渲染与 `bluemonday` UGC 策略剥离脚本与危险属性后生成 `bodyHtml` 与标题目录 `toc`。
  - `tagIds` 数量上限受 `wiki.maxTagsPerEntry`（默认 `15`）控制；接入 `tags.resolve@1` 时写入自动归一化同义词标签，查询按子标签扩展，读取按 `Accept-Language` 水合 `tags`。
- **事务与资产归属**：词条记录与初始修订 `#1` 在同一 `datastore.store@1` 本地事务中原子写入；引用不属于当前账号的图片资产键将回滚并返回 `403 wiki.asset_ownership_mismatch`。

请求示例：

```http
POST /api/v1/wiki/entries HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "slug": "amv-editing",
  "title": "AMV 剪辑术语",
  "aliases": ["AMV", "MAD 剪辑"],
  "summary": "以动画素材配合音乐节奏进行二次创作剪辑的视频体裁。",
  "bodyMarkdown": "## 基本概念\n\nAMV 强调画面转场与节拍卡点。",
  "category": "terminology",
  "tagIds": [101, 205],
  "changeSummary": "创建初始词条"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "entryId": "0194a1b2-3c4d-7000-8a10-112233445566",
    "slug": "amv-editing",
    "title": "AMV 剪辑术语",
    "aliases": ["amv", "mad 剪辑"],
    "summary": "以动画素材配合音乐节奏进行二次创作剪辑的视频体裁。",
    "tagIds": [101, 205],
    "tags": [],
    "category": "terminology",
    "currentRevision": 1,
    "creatorUid": 10042,
    "lastEditorUid": 10042,
    "locked": false,
    "status": "published",
    "createdAt": "2026-12-08T00:00:00Z",
    "updatedAt": "2026-12-08T00:00:00Z",
    "bodyMarkdown": "## 基本概念\n\nAMV 强调画面转场与节拍卡点。",
    "bodyHtml": "<h2 id=\"section-7c1e9f02\">基本概念</h2>\n<p>AMV 强调画面转场与节拍卡点。</p>\n",
    "toc": [
      {
        "id": "section-7c1e9f02",
        "level": 2,
        "text": "基本概念"
      }
    ],
    "imageKeys": []
  },
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

### 协作者编辑提案、语义 Diff 与乐观并发合并

- **锁定与配额前置条件**：
  - 当词条 `locked: true` 时，普通用户调用 `POST /api/v1/wiki/entries/{entryRef}/proposals` 返回 `403 wiki.entry_locked`；持有 `admin.wiki.moderate` 的管理员仍可提交提案。
  - 单个账号待审（`pending`）提案总数达到 `wiki.maxPendingProposalsPerUser`（默认 `20`）时拒绝新提交并返回 `409 wiki.too_many_pending_proposals`。
  - 提案中未提供的 `proposed*` 字段默认继承 `baseRevision` 快照；若最终内容与基准版本完全一致，返回 `422 wiki.no_changes`。
- **双份语义 Diff 与合并校验**：
  - `GET /api/v1/wiki/proposals/{proposalId}` 同时返回相对 `baseRevision` 的 `diffFromBase` 与相对最新版本的 `diffFromCurrent`，并通过 `isStale` 提示版本是否已落后。
  - `POST /api/v1/admin/wiki/proposals/{proposalId}/approve` 在单个 `datastore.store@1` 本地事务中验证提案状态为 `pending` 且 `entry.currentRevision == proposal.baseRevision`；若已有其他提案抢先合并导致版本演进，默认返回 `409 wiki.revision_conflict`，仅当请求体显式传入 `"forceMerge": true` 时覆盖合并。
  - 合并成功后递增 `currentRevision`、追加归属提案提交者与审核员的不可变快照、立即失效 L1 术语卡缓存 `wiki-glossary` 并写入 `audit.recorder@1` 审计记录。

请求示例（审核合并提案）：

```http
POST /api/v1/admin/wiki/proposals/0194a1b3-0000-7000-8a10-223344556677/approve HTTP/1.1
Content-Type: application/json
Authorization: Bearer <admin-session-token>

{
  "reviewNote": "补充时间轴术语定义，核验准确。",
  "forceMerge": false
}
```

### 只增历史修订、版本回滚与锁定保护

- **只增历史不变量**：每次词条创建、提案合并与管理员回滚都会在 `wiki-revisions` 写入新的 `(entryId, revisionNumber)` 不可变快照。调用 `POST /api/v1/admin/wiki/entries/{entryRef}/rollback` 恢复 `targetRevision` 时，系统创建新版本号 `N+1`（携带 `rollbackFromRevision: targetRevision`）写回词条正文与元数据，绝不删除或覆盖既有历史快照。
- **修订差异对比**：`GET /api/v1/wiki/entries/{entryRef}/revisions/diff?from=1&to=3` 使用语义级 Diff 算法输出标题、摘要、别名、标签变更标记以及增删分段统计。
- **锁定与解锁**：`PUT /api/v1/admin/wiki/entries/{entryRef}/lock` 与 `DELETE /api/v1/admin/wiki/entries/{entryRef}/lock` 均即时刷新 L1 `wiki-glossary` 缓存中的 `locked` 标记并记录审计事件；`DELETE` 请求不读取消息体。

### 批量术语卡查询与缓存可见性

- `POST /api/v1/wiki/glossary/batch` 为公开接口，单次最多接受 `wiki.glossaryBatchMaxSize`（默认 `50`）个查找键；每个键同时匹配 `entryId`、规范化 `slug` 或规范化 `aliases`（优先级 `entryId > slug > alias`）。
- 底层由 `hotcache.factory@1` 命名空间 `wiki-glossary` 提供有界 L1 缓存（TTL 由 `runtimecfg` `wiki.glossaryCacheTTLSeconds` 控制，默认 `60` 秒）；本节点内词条创建、提案合并、回滚、锁状态变更及内容下架/恢复均主动删除关联键缓存。

请求示例：

```http
POST /api/v1/wiki/glossary/batch HTTP/1.1
Content-Type: application/json

{
  "keys": ["AMV", "amv-editing", "0194a1b2-3c4d-7000-8a10-112233445566"]
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "items": {
      "AMV": {
        "entryId": "0194a1b2-3c4d-7000-8a10-112233445566",
        "slug": "amv-editing",
        "title": "AMV 剪辑术语",
        "summary": "以动画素材配合音乐节奏进行二次创作剪辑的视频体裁。",
        "aliases": ["amv", "mad 剪辑"],
        "canonicalPath": "/wiki/amv-editing",
        "locked": false
      },
      "amv-editing": {
        "entryId": "0194a1b2-3c4d-7000-8a10-112233445566",
        "slug": "amv-editing",
        "title": "AMV 剪辑术语",
        "summary": "以动画素材配合音乐节奏进行二次创作剪辑的视频体裁。",
        "aliases": ["amv", "mad 剪辑"],
        "canonicalPath": "/wiki/amv-editing",
        "locked": false
      }
    }
  }
}
```

## 错误示范与排障

### 向已锁定词条提交编辑提案

- **错误写法**：
  ```http
  POST /api/v1/wiki/entries/amv-editing/proposals HTTP/1.1
  Content-Type: application/json
  Authorization: Bearer <normal-user-token>

  {
    "proposedSummary": "尝试修改已锁定词条摘要"
  }
  ```
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "wiki.entry_locked",
      "message": "This wiki entry is locked and only moderators may propose edits."
    }
  }
  ```
- **原因与正确写法**：目标词条 `locked` 为 `true` 且当前主体缺少 `admin.wiki.moderate` 权限。前端应先读取词条详情中的 `locked` 与 `lockReason` 禁用编辑按钮，或引导管理员先调用 `DELETE /api/v1/admin/wiki/entries/{entryRef}/lock` 解锁后再开放社区协作。

### 忽略并发修订冲突直接合并过期提案

- **错误写法**：
  ```http
  POST /api/v1/admin/wiki/proposals/0194a1b3-0000-7000-8a10-223344556677/approve HTTP/1.1
  Content-Type: application/json
  Authorization: Bearer <admin-token>

  {
    "reviewNote": "合并旧版提案"
  }
  ```
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "wiki.revision_conflict",
      "message": "The entry has advanced beyond the proposal base revision. Refresh or use forceMerge."
    }
  }
  ```
- **原因与正确写法**：提案提交时的 `baseRevision` 为 `1`，但词条当前 `currentRevision` 已递增至 `2`。应先调用 `GET /api/v1/wiki/proposals/{proposalId}` 审阅 `diffFromCurrent`，确认无内容回退风险后再显式传入 `"forceMerge": true` 执行覆盖合并，或驳回提案通知提交者基于最新版本重新提交。

### 批量术语卡查询超出单批上限

- **错误写法**：
  ```http
  POST /api/v1/wiki/glossary/batch HTTP/1.1
  Content-Type: application/json

  {
    "keys": ["term-1", "term-2", "...共 60 个键..."]
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "wiki.batch_too_large",
      "message": "Requested glossary batch size exceeds the configured maximum."
    }
  }
  ```
- **原因与正确写法**：单次请求 `keys` 长度超过 `runtimecfg` 配置的 `glossaryBatchMaxSize`（默认 `50`）。调用方应将待查术语去重并按每批不超过 `50` 个分片并发请求。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `wiki.asset_ownership_mismatch` | `403` | 词条或提案引用的封面/正文图片资产键不属于提交者账号 | 重新调用图片直传接口上传本人资产后重试 |
| `wiki.batch_too_large` | `422` | 批量术语卡查询 `keys` 数量超出 `glossaryBatchMaxSize` | 将键列表去重并分片请求 |
| `wiki.content_blocked` | `422` | 标题、摘要、正文或别名触发敏感词拦截 | 提示用户修改违规内容后重新提交 |
| `wiki.entry_locked` | `403` | 非管理员向已锁定词条提交编辑提案 | 展示 `lockReason` 并禁用编辑提交入口 |
| `wiki.feature_disabled` | `503` | 动态配置命名空间 `wiki` 的 `enabled` 开关为 `false` | 提示社区百科功能暂时关闭 |
| `wiki.forbidden` | `403` | 非提案提交者尝试撤回他人提案 | 仅对提案本人展示撤回操作 |
| `wiki.invalid_aliases` | `422` | 别名含控制字符、单条超 80 字符或数量超 `maxAliasesPerEntry` | 裁剪或修正别名列表后重试 |
| `wiki.invalid_body` | `422` | Markdown 正文为空或字符数超 `maxBodyRunes` | 补充正文内容或缩短篇幅后重试 |
| `wiki.invalid_input` | `422` | 标题、摘要、分类、标签 ID、备注、上传类型/大小或查询参数越界 | 按字段边界提示用户修正输入 |
| `wiki.invalid_pagination` | `422` | `page` 或 `pageSize` 参数非法或越界 | 校正分页参数后重试 |
| `wiki.invalid_revision` | `422` | 修订版本号非正整数或超过词条当前版本号 | 使用有效的历史修订版本号重新请求 |
| `wiki.invalid_slug` | `422` | 规范化后 `slug` 为空、含控制字符或超过 120 字符 | 调整 `slug` 或标题后重试 |
| `wiki.invalid_status` | `422` | 提案列表 `status` 不属于 `all`/`pending`/`approved`/`rejected`/`withdrawn` | 使用合法状态枚举值重新查询 |
| `wiki.no_changes` | `422` | 提案所有字段与 `baseRevision` 完全一致 | 提示用户至少修改一项内容后再提交 |
| `wiki.not_found` | `404` | 词条不存在或已被下架移除 | 展示词条不存在提示或跳转百科目录 |
| `wiki.origin_denied` | `403` | 签发图片直传授权时 `Origin` 未通过站点白名单校验 | 在受信任站点来源下重新发起请求 |
| `wiki.proposal_not_found` | `404` | 指定的 `proposalId` 不存在 | 刷新提案列表确认提案标识 |
| `wiki.proposal_not_pending` | `409` | 对已通过、已驳回或已撤回的提案执行审阅或撤回 | 刷新提案详情同步最终状态 |
| `wiki.rate_limited` | `429` | 触发读写频控保护 | 读取 `Retry-After` 响应头倒计时退避重试 |
| `wiki.revision_conflict` | `409` | 合并提案时词条版本已高于 `baseRevision` 且未开启 `forceMerge` | 对比 `diffFromCurrent` 后决定强制合并或重提 |
| `wiki.revision_not_found` | `404` | 指定的历史修订快照编号不存在 | 从修订列表中选择存在的版本号 |
| `wiki.service_unavailable` | `503` | 底层存储或依赖服务暂时不可用 | 提示稍后重试并执行指数退避 |
| `wiki.slug_exists` | `409` | 新建词条的规范化 `slug` 已被占用 | 更换 `slug` 或直接向已有词条提交编辑提案 |
| `wiki.too_many_pending_proposals` | `409` | 当前账号待审提案数达到 `maxPendingProposalsPerUser` | 撤回旧提案或等待审核完成后再提交 |
| `wiki.upload_unavailable` | `503` | `assets.purpose-upload` 直传签名服务未就绪 | 提示稍后重试上传 |
