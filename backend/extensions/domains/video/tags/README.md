# 全体裁多语言标签（`domains.tags`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理跨视频、图文、动态、画作、同好圈、问答与维基共用的多语言 UGC 标签词库（自增正整数 `tagId`），提供标签百科与不可变修订记录、父子层级拓扑、同义词合并重定向、高热度自动与人工锁定、用户订阅、跨体裁精选/最新/热门作品聚合，以及通过 `tags.cards@1`、`tags.resolve@1` 与 `syndication.sources@1` 向全站提供标签解析、同义词展开与 RSS/Atom/JSON Feed 聚合。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/tags` | 公开只读（识别 `Accept-Language`） | 只读 · 查询超时默认 `5s`（`TAG_SEARCH_QUERY_TIMEOUT`） | 按关键词搜索多语种主名与别名，或按逗号分隔 `ids` 批量查询标签 |
| `POST /api/v1/tags` | `RequireActiveSession`（非禁言；关闭 `allowUserCreateTags` 时需 `admin.tags.moderate`） | 非幂等 · `admission.Guarded` · `Cache-Control: no-store` | 创建含多语种主名与别名的标签并分配自增 `tagId` |
| `GET /api/v1/tags/{tagId}` | 公开只读（识别 `Accept-Language`） | 只读 | 按正整数 `tagId` 获取单个标签词条与协商显示名 |
| `PATCH /api/v1/tags/{tagId}` | `RequireActiveSession`（锁定或热度锁定标签需 `admin.tags.moderate`） | 幂等覆盖 · `admission.Guarded` · `Cache-Control: no-store` | 更新指定标签的 `defaultLocale` 或整组替换多语种 `names` |
| `GET /api/v1/tags/{tagId}/wiki` | `Guard.Optional`（识别 `Accept-Language`） | 只读 | 获取本地化标签百科、父子层级、同义词列表、规范合并重定向、锁定状态、使用/订阅计数与当前用户订阅标记 |
| `PATCH /api/v1/tags/{tagId}/wiki` | `RequireActiveSession`（锁定或热度锁定标签需 `admin.tags.moderate`） | 非幂等（递增 `revisionNumber`）· `admission.Guarded` · `Cache-Control: no-store` | 编辑多语种百科简介、正文或封面并在 `tag-wiki-revisions` 记录不可变修订历史 |
| `GET /api/v1/tags/{tagId}/wiki/revisions` | 公开只读 | 只读 · 分页 | 按修订号倒序查询标签百科不可变历史修订记录 |
| `PUT /api/v1/tags/{tagId}/subscription` | `RequireActiveSession`（非禁言） | 幂等 · `admission.Guarded` · `Cache-Control: no-store` | 订阅标签（已合并标签自动归一化至规范 `tagId`），受 `maxSubscriptionsPerUser` 配额限制 |
| `DELETE /api/v1/tags/{tagId}/subscription` | `RequireSession`（允许禁言账号取消订阅） | 幂等 · `Cache-Control: no-store` | 取消订阅标签并原子递减 `subscriberCount` |
| `GET /api/v1/me/subscribed-tags` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页列出当前用户订阅的标签及本地化 `displayName` 与 `wikiSummary` |
| `GET /api/v1/tags/{tagId}/works` | `Guard.Optional`（叠加青少年模式与屏蔽规则） | 只读 · 游标分页 | 按 `tab=featured\|latest\|hot`、可选 `kind` 与 `includeChildren` 聚合跨体裁作品流 |
| `DELETE /api/v1/admin/tags/{tagId}` | `RequirePermission("admin.tags.moderate")` | 非幂等（重复返回 `404`）· `Cache-Control: no-store` | 管理端删除标签、清理关联订阅与层级引用，记录 `tags.admin.delete` 审计 |
| `PUT /api/v1/admin/tags/{tagId}/parents/{parentTagId}` | `RequirePermission("admin.tags.moderate")` | 幂等 · `Cache-Control: no-store` | 为子标签挂载父标签（拒绝自环、已合并标签、循环与超深度），记录 `tags.admin.parent.add` 审计 |
| `DELETE /api/v1/admin/tags/{tagId}/parents/{parentTagId}` | `RequirePermission("admin.tags.moderate")` | 幂等 · `Cache-Control: no-store` | 解除指定父子标签关联，记录 `tags.admin.parent.remove` 审计 |
| `POST /api/v1/admin/tags/{tagId}/merge` | `RequirePermission("admin.tags.moderate")` | 幂等（同一目标重复合并无副作用）· `Cache-Control: no-store` | 将同义标签合并至规范目标 `targetTagId`，扁平化历史别名指针并迁移订阅，记录 `tags.admin.merge` 审计 |
| `DELETE /api/v1/admin/tags/{tagId}/merge` | `RequirePermission("admin.tags.moderate")` | 幂等 · `Cache-Control: no-store` | 解除同义标签的合并重定向，记录 `tags.admin.unmerge` 审计 |
| `PUT /api/v1/admin/tags/{tagId}/lock` | `RequirePermission("admin.tags.moderate")` | 幂等 · `Cache-Control: no-store` | 人工锁定标签并记录原因，限制普通用户修改名称与百科，记录 `tags.admin.lock` 审计 |
| `DELETE /api/v1/admin/tags/{tagId}/lock` | `RequirePermission("admin.tags.moderate")` | 幂等 · `Cache-Control: no-store` | 解除人工锁定并豁免当前标签的高热度自动锁定，记录 `tags.admin.unlock` 审计 |
| `PUT /api/v1/admin/tags/{tagId}/featured` | `RequirePermission("admin.tags.moderate")` | 幂等覆盖 · `Cache-Control: no-store` | 设置标签页精选作品清单（上限 `maxFeaturedWorksPerTag`），记录 `tags.admin.featured.set` 审计 |
| `DELETE /api/v1/admin/tags/{tagId}/featured/{kind}/{workId}` | `RequirePermission("admin.tags.moderate")` | 幂等 · `Cache-Control: no-store` | 从标签页移除单条精选作品，记录 `tags.admin.featured.remove` 审计 |

## 能力详解与调用示例

### 多语种词条与语言协商

- **词条与长度约束**：每个标签包含 `1–32` 条大小写不敏感唯一的规范 BCP-47 语种词条。`primaryName` 全局唯一且长度 `1–40` 个 Unicode 字符；`aliases` 单条不超过 `40` 个 Unicode 字符。`defaultLocale` 省略时默认取 `names[0].locale`。
- **回退链**：读接口按请求 `Accept-Language` 依次匹配精确语种 → 主语言子标签 → 标签 `defaultLocale` → `en` → 首条可用词条，同时应用于 `displayName`、`wikiSummary` 与 `wikiDescription`。
- **跨叶解析契约**：`domains.tags.repository` 提供 `tags.cards@1`（`BatchByIDs`、`BatchTermsByIDs`，后者自动并入同义词与规范标签的多语种词条）及 `tags.resolve@1`（`CanonicalizeIDs`、`ExpandQueryIDs`、`BatchCardsLocalized`），供检索、投稿与屏蔽域复用。

### 标签百科、层级拓扑、同义词合并与高热度锁定

- **百科与修订审计**：`PATCH /api/v1/tags/{tagId}/wiki` 仅更新请求体中显式出现的 `wikiSummary`、`wikiDescription` 或 `coverKey`，并在 `tag-wiki-revisions` 中按 `(tagId, revisionNumber)` 唯一键写入完整不可变快照。
- **父子层级约束**：`PUT /api/v1/admin/tags/{tagId}/parents/{parentTagId}` 校验双方均未处于已合并状态，执行祖先与后代遍历拒绝自环及任意长度循环，同时确保新增边后的最长路径深度不超过 `maxParentDepth`（默认 `5`）、单标签父节点数不超过 `maxParentsPerTag`（默认 `5`）。
- **同义词合并**：`POST /api/v1/admin/tags/{tagId}/merge` 自动追踪目标的规范主标签，在事务内写入 `mergedIntoTagId`、清理层级挂接、将所有指向源标签的旧同义词直接重指规范主标签，并幂等迁移 `tag-subscriptions` 重算 `subscriberCount`。
- **人工锁定与高热度自动锁定**：当标签处于人工锁定状态（`locked: true`），或实时全站使用量达到动态配置 `autoLockUsageThreshold`（默认 `1000`）且未被管理员显式解锁时，`PATCH /api/v1/tags/{tagId}` 与 `PATCH /api/v1/tags/{tagId}/wiki` 对不具备 `admin.tags.moderate` 权限的用户返回 `403 tags.locked`。

请求示例（编辑标签百科）：

```http
PATCH /api/v1/tags/1042/wiki HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "wikiSummary": {
    "zh-Hans": "由创作者逐帧手绘制作的动画作品集合。",
    "en": "Frame-by-frame hand-drawn animation works."
  },
  "wikiDescription": {
    "zh-Hans": "涵盖手书、手绘 MAD 与独立逐帧短片。",
    "en": "Covers hand-drawn MADs and independent frame-by-frame shorts."
  },
  "editComment": "补充中英文百科说明"
}
```

### 订阅、跨体裁作品流与 RSS 聚合

- **用户订阅与数据导出/注销清理**：`PUT /api/v1/tags/{tagId}/subscription` 对已合并标签自动落盘至规范 `tagId`，防止重复订阅同一概念；个人数据导出通过 `domains.tags.export` 输出 `tags-subscriptions.json`，账号注销冷静期后由 `domains.tags.cleanup` 清理订阅并回落计数。
- **跨体裁聚合流（`GET /api/v1/tags/{tagId}/works`）**：
  - `tab=featured`：按 `order` 读取管理员编排的精选作品并通过可选 `space.work-lookup@1` 补全摘要，自动过滤屏蔽作者、屏蔽关键词、成人分级与非青少年池稿件。
  - `tab=latest` / `tab=hot`：经 `ExpandQueryIDs` 展开同义词（当 `includeChildren=true` 时同时展开后代子标签），扇出调用被动槽位 `tags.content-sources@1` 注册的全部体裁来源，按 `(publishedAt DESC, kind ASC, id DESC)` 或 `(popularity DESC, publishedAt DESC, kind ASC, id DESC)` 确定性归并，并应用用户屏蔽作者、屏蔽标签（含同义词展开）与屏蔽词过滤。
- **RSS / Atom / JSON Feed 与搜索/嵌入元数据**：`domains.tags.syndication` 接收 `tags.content-sources@1` 并向 `syndication.sources@1` 贡献 `scope="tag"`，点亮 `GET /api/v1/feeds/tags/{tagId}/{format}`；`domains.tags.search-source` 与 `domains.tags.embed-metadata` 分别贡献 `kind="tag"` 的站内搜索回退与 OpenGraph/oEmbed 卡片。

### 动态运行配置（命名空间 `tags`）

| 配置键 | 类型 | 默认值 | 范围 | 说明 |
|---|---|---|---|---|
| `allowUserCreateTags` | `bool` | `true` | `true` / `false` | 是否允许普通登录用户直接创建新标签 |
| `autoLockUsageThreshold` | `int` | `1000` | `0–10000000` | 触发高热度自动锁定的使用量阈值（`0` 表示关闭） |
| `maxParentDepth` | `int` | `5` | `1–16` | 父子标签层级允许的最大路径深度 |
| `maxParentsPerTag` | `int` | `5` | `1–32` | 单个标签允许挂载的父标签数量上限 |
| `maxSubscriptionsPerUser` | `int` | `200` | `1–5000` | 单个用户最多可订阅的标签数 |
| `maxFeaturedWorksPerTag` | `int` | `50` | `1–200` | 单个标签页最多可设置的精选作品数 |

## 错误示范与排障

### 对已合并或热度锁定的标签发起普通用户编辑

- **错误写法**：普通用户直接对已合并别名标签或高热度锁定标签调用 `PATCH /api/v1/tags/1042/wiki`。
- **错误响应（`409 Conflict` / `403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "tags.locked",
      "message": "This tag is locked and requires moderator permission to edit.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **正确写法**：先调用 `GET /api/v1/tags/{tagId}/wiki` 检查 `canonicalTagId` 与 `locked` 状态；若 `canonicalTagId != tagId` 应跳转至规范标签编辑，若 `locked: true` 则仅向具备 `admin.tags.moderate` 权限的管理端开放编辑入口。

### 添加父标签形成环路或超出最大层级深度

- **错误写法**：已有层级 `A -> B -> C` 时，管理员调用 `PUT /api/v1/admin/tags/A/parents/C` 形成循环。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "tags.hierarchy_cycle",
      "message": "Tag hierarchy or synonym merge cannot form a cycle.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **正确写法**：父子关系必须保持有向无环图（DAG），且任意根到叶路径边数不超过 `maxParentDepth`；需调整归属时先 `DELETE` 旧父边再挂载新父节点。

### 跨 tab 复用游标或对 `PATCH /api/v1/tags/{tagId}` 仅传单语种增量

- **错误写法**：将 `tab=latest` 返回的 `nextCursor` 传给 `tab=hot` 请求，或在更新名称时只传单个新语种导致既有语种被覆盖。
- **后果与正确写法**：跨 `tab` 游标会返回 `422 tags.invalid_cursor`，切换 `tab`、`kind` 或 `includeChildren` 时必须清空 `cursor` 重新拉取首页；修改 `names` 前须先读取完整数组并在客户端合并后整组提交。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `tags.invalid_input` | `422` / `400` | 请求体畸形或含未知字段、词条或百科正文超长、重复语种、`tab`/`kind`/`includeChildren` 非法或 `PATCH` 未提供变更字段 | 按契约上限与枚举校验输入后重试 |
| `tags.invalid_locale` | `422` | `defaultLocale`、`names[].locale` 或百科多语种键不是规范 BCP-47 标签 | 统一转换为规范 BCP-47 标签（如 `zh-Hans`、`ja`、`en`） |
| `tags.invalid_id` | `422` | 路径 `tagId`、`parentTagId`、请求体 `targetTagId` 或查询 `ids` 包含非正整数 | 校验标签编号为正整数后再请求 |
| `tags.invalid_pagination` | `422` | 偏移分页 `page`/`pageSize` 或游标分页 `limit` 超出合法范围（附 `details[]` 明细） | 重置为默认分页参数 |
| `tags.invalid_cursor` | `422` | `cursor` 格式损坏、含未知字段或与当前 `tab` 不匹配 | 丢弃旧游标并从首页重新加载 |
| `tags.duplicate_name` | `409` | 提交的 `names[].primaryName` 已被其他标签占用 | 搜索并复用既有标签或更换主名 |
| `tags.not_found` | `404` | 指定标签或目标父/合并标签不存在 | 刷新本地标签列表并移除失效条目 |
| `tags.locked` | `403` | 标签处于人工锁定或高热度自动锁定状态且调用方无 `admin.tags.moderate` 权限 | 以只读模式展示标签详情并提示锁定状态 |
| `tags.tag_merged` | `409` | 对已合并的同义标签执行名称编辑、百科编辑、层级挂接或精选设置 | 根据 `canonicalTagId` 跳转至规范主标签操作 |
| `tags.hierarchy_cycle` | `409` | 自环父子挂接、自身合并或形成循环依赖 | 取消成环操作并调整层级/合并方向 |
| `tags.parent_depth_exceeded` | `422` | 新增父边将使层级路径深度超出 `maxParentDepth` | 展平过深分类结构后再挂载 |
| `tags.parent_limit_reached` | `409` | 子标签的父标签数量已达到 `maxParentsPerTag` | 移除冗余父标签后再添加 |
| `tags.subscription_limit_reached` | `409` | 当前账号订阅标签数已达到 `maxSubscriptionsPerUser` | 引导用户取消部分旧订阅后再订阅 |
| `tags.featured_limit_reached` | `422` | 提交的精选作品数量超出 `maxFeaturedWorksPerTag` | 精简精选清单至允许上限内 |
| `tags.user_creation_disabled` | `403` | 站点已关闭 `allowUserCreateTags` 且调用方无 `admin.tags.moderate` 权限 | 隐藏新建按钮并仅提供既有标签搜索选择 |
| `tags.rate_limited` | `429` | 触发账号级 `admission.Guarded` 频控（附 `Retry-After` 响应头） | 按 `Retry-After` 秒数冷却后重试 |
| `tags.service_unavailable` | `503` | 存储连接异常、查询超时或下游聚合来源全部不可用 | 保留输入状态并提示稍后重试 |
