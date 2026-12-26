# 全域联邦检索与多模态搜索（`domains.search`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 十八类跨体裁联邦搜索、结构化高级检索语法与 `DK1` 短码直达、中日韩繁简归一与拼音联想纠错、反刷量实时热搜榜、云端搜索历史同步、混合语义向量倒数排名融合（RRF）搜索以及基于感知哈希（pHash/dHash）的以图搜图能力，对外暴露索引写入端口 `search.indexer@1` 并汇聚各内容叶贡献的回退数据源槽位 `search.sources@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/search` | `Optional` | 只读 · `Cache-Control: no-store`（首屏非空查询附带热搜计数与历史同步旁路） | 跨 18 种内容体裁联邦检索，解析结构化搜索算子、视频号/`cv`专栏号/`DK1`/`DA1` 直跳与多维过滤，外部引擎故障时按配置自动降级本地回退 |
| `GET /api/v1/search/suggest` | `Optional` | 只读 · `public, max-age=15` · L1 缓存 30 秒 | 中日韩繁简归一、拼音前缀联想补全及基于 Levenshtein 编辑距离的拼写纠错（`didYouMean`） |
| `GET /api/v1/search/hot` | `Optional` | 只读 · `public, max-age=<ttl>` · L1 热缓存 | 读取按小时桶独立访客去重并指数衰减的实时热搜榜（含运营置顶、加权与黑名单剔除） |
| `POST /api/v1/search/semantic` | `Optional` | 只读 · `Cache-Control: no-store` | 执行关键词词法检索与稠密嵌入向量的混合语义检索，通过 RRF 融合排序 |
| `POST /api/v1/search/by-image` | `Optional` | 只读 · `Cache-Control: no-store` | 通过 `multipart/form-data` 上传图片或 JSON 提交 `imageBase64`/`imageHash`/`featureVector` 执行汉明距离以图搜图 |
| `GET /api/v1/me/search-history` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前登录账号去重后的云端最近搜索记录，遵循 `noRecentSearch` 隐私退订开关 |
| `POST /api/v1/me/search-history` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等刷新计数 · `admission.Interaction` 限流 | 写入或刷新一条最近搜索词（超配额自动淘汰最旧记录；退订态返回 `200` 且 `optedOut=true`） |
| `DELETE /api/v1/me/search-history` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 | 清空当前账号名下全部云端搜索历史 |
| `DELETE /api/v1/me/search-history/{termId}` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`） | 按 `termId` 删除单条云端搜索历史 |
| `GET /api/v1/admin/search/stats` | `RequirePermission` + `admin.search.manage` | 只读 · `Cache-Control: no-store` | 获取搜索引擎运行模式（`external` / `local_fallback`）、分体裁文档量、向量/图像覆盖率与已挂载源列表 |
| `POST /api/v1/admin/search/schema/sync` | `RequirePermission` + `admin.search.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 向外部搜索引擎推送最新索引 Schema 与已启用同义词规则表（`?reindex=true` 在本地降级态亦支持从源库回刷） |
| `GET /api/v1/admin/search/synonyms` | `RequirePermission` + `admin.search.manage` | 只读 · `Cache-Control: no-store` | 列出全量搜索同义词等价组配置 |
| `PUT /api/v1/admin/search/synonyms` | `RequirePermission` + `admin.search.manage`（Cookie 写校验 `Origin`） | 幂等全量替换 · 写审计 | 替换搜索同义词等价组（最多 500 组，每组至少 2 个去重词项）并清空联想缓存 |
| `GET /api/v1/admin/search/hot-terms` | `RequirePermission` + `admin.search.manage` | 只读 · `Cache-Control: no-store` | 获取完整运营热搜榜单（含置顶、加权及已屏蔽黑名单词） |
| `PUT /api/v1/admin/search/hot-terms` | `RequirePermission` + `admin.search.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 批量置顶、拉黑屏蔽、调整权重或移除热搜榜词条并立即失效热搜与联想缓存 |
| `GET /api/v1/admin/search/documents` | `RequirePermission` + `admin.search.manage` | 只读 · `Cache-Control: no-store` | 分页检视本地搜索投影文档清单（按 `kind` / `q` 筛选） |
| `POST /api/v1/admin/search/documents/upsert` | `RequirePermission` + `admin.search.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 同步或投递异步队列（`async=true`）写入跨体裁检索文档，自动抽取图像指纹与语义向量 |
| `POST /api/v1/admin/search/documents/{kind}/{id}/reindex` | `RequirePermission` + `admin.search.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 按体裁与主键从源库拉取最新实体或重刷本地投影并同步外部索引 |
| `DELETE /api/v1/admin/search/documents/{kind}/{id}` | `RequirePermission` + `admin.search.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 按体裁 `kind` 与主键 `id` 从本地投影与外部索引同步删除文档 |

## 能力详解与调用示例

### 十八类联邦检索、结构化算子与 `DK1` 短码直达

- **跨体裁范围（`type`）**：支持 `all`（默认）或逗号分隔的任意组合，规范体裁枚举为 `video`、`moment`、`article`、`qa`、`post`、`user`、`favorite`、`live`、`entry`、`topic`、`subtitle`、`illustration`、`manga`、`photo`、`poll`、`debate`、`form`、`tag` 共 18 类（兼容复数别名如 `videos`、`illustrations`、`photos`、`polls`、`debates`、`forms`、`tags`、`entries`、`wiki`、`circle_post`）。
- **内联结构化查询语法（`q`，上限 `300` 字符）**：查询解析器自动从 `q` 中剥离以下四类高级算子并在响应 `data.parsed` 中回显解析结果：
  - `from:<uid>`：限定作者公开正整数 `uid`（例如 `from:10086`）；
  - `"精确短语"`：双引号包裹的词组必须连续完整命中；
  - `-排除词` 或 `-"排除短语"`：剔除标题/正文/标签中包含指定词项的文档；
  - `#话题` 或 `#话题#`：按话题标签过滤。
- **视频号、文章号与 `DK1`/`DA1` 短码直跳（`directMatch`）**：当整段 `q` 恰好为正整数编号（`^[1-9][0-9]{0,17}$`）、`cv<articleNo>` 文章号（`(?i)^cv[1-9][0-9]{0,17}$`）或 12 位公开短码（`^DK1[A-Za-z0-9]{9}$` / `^DA1[A-Za-z0-9]{9}$`）时，服务端通过 `videos.resolver@1` 与 `articles.resolver@1` 校验已发布作品并在响应顶层填充 `directMatch`（含 `kind`、`id`、`videoId`/`articleNo`、`shortCode`、`title` 与 `matchType: "video_id" | "article_no" | "short_code"`），前端可直接渲染顶部一键直达卡片。
- **多维过滤与无感本地降级**：
  - 时间与时长：`publishedFrom` / `publishedTo` 同时接受毫秒时间戳或 `RFC3339` 字符串；`durationBucket` 提供四档预设（`under_10m` `<600s`、`10m_30m` `600..1800s`、`30m_60m` `1800..3600s`、`over_60m` `>3600s`），也可通过 `minDuration` / `maxDuration`（秒）精确覆盖；
  - 排序枚举：`relevance`（默认）、`views`、`latest`、`danmaku`、`favorites`；
  - 降级语义：当外部搜索引擎未挂载或超时且运行配置 `degrade_to_local=true` 时，自动扇出查询本地投影库与各业务叶注册的 `search.sources@1` 回退源，响应标记 `"degraded": true, "source": "local_fallback"`。

请求示例（组合结构化算子与过滤条件检索视频和字幕）：

```http
GET /api/v1/search?q=from:10086+%22live+concert%22+-reaction+%23vocaloid&type=video,subtitle&durationBucket=10m_30m&hasSubtitles=true&sort=views&page=1&pageSize=20 HTTP/1.1
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "query": "from:10086 \"live concert\" -reaction #vocaloid",
    "parsed": {
      "keyword": "",
      "authorUid": 10086,
      "exactPhrases": ["live concert"],
      "excludeTerms": ["reaction"],
      "topics": ["vocaloid"]
    },
    "hits": [
      {
        "id": "0194a200-5b11-7000-8a00-112233445566",
        "kind": "video",
        "shortCode": "DK1a9X2mP7qL",
        "score": 14.8,
        "title": "2026 Winter Live Concert Full Recording",
        "snippet": "...Winter Live Concert Full Recording...",
        "authorUid": 10086,
        "partition": "music",
        "subPartition": "vocaloid-utau",
        "hasSubtitles": true,
        "durationSeconds": 1420,
        "views": 58200,
        "danmakuCount": 3190,
        "favoriteCount": 6400,
        "publishedAt": "2026-12-01T10:00:00Z"
      }
    ],
    "total": 1,
    "tookMs": 6,
    "degraded": false,
    "source": "index"
  },
  "meta": {
    "page": {
      "page": 1,
      "pageSize": 20,
      "total": 1,
      "hasMore": false
    }
  }
}
```

### 混合语义向量检索（RRF）与感知哈希以图搜图

- **混合语义检索（`POST /api/v1/search/semantic`）**：
  - 前置依赖：宿主需挂载 `search.embedder@1` 向量嵌入提供方（未挂载时返回 `503 search.embedder_unavailable`）；
  - 融合权重：`alpha` 取值 `[0.0, 1.0]`（默认读取运行配置 `default_semantic_alpha`）。`alpha=0` 纯词法匹配，`alpha=1` 纯稠密向量余弦相似度，中间值通过倒数排名融合（Reciprocal Rank Fusion）合并词法分 `lexicalScore` 与向量分 `vectorScore`。
- **感知哈希以图搜图（`POST /api/v1/search/by-image`）**：
  - 双编码输入：
    1. `multipart/form-data`：表单文件字段传 `image`（或 `file`），支持 `PNG`、`JPEG`、`GIF`、`WebP` 四种格式，单图上限 `10 MiB`、宽高上限 `8192 px`；其余过滤项（`maxDistance`、`limit`、`kinds`、`featureVector`）作为普通表单字段传递；
    2. `application/json`（请求体上限 `16 MiB`）：支持直接传 `imageBase64`、预计算指纹 `imageHash`（64 位 `pHash` / `dHash` 十六进制串）或稠密视觉特征向量 `featureVector`。
  - 排序规则：按 64 位感知哈希汉明距离 `distance`（阈值 `maxDistance` 范围 `0–64`）升序、综合视觉得分 `score` 降序排列，同时返回查询图像自身的 `queryPHash`、`queryDHash` 与组合指纹 `queryImageHash`。

请求示例（按预提特征哈希与体裁过滤以图搜图）：

```http
POST /api/v1/search/by-image HTTP/1.1
Content-Type: application/json

{
  "imageHash": "p:a3f1c8094e2b7710,d:91e0c44b2a197832",
  "maxDistance": 10,
  "limit": 5,
  "kinds": ["video", "article", "moment"]
}
```

### 云端搜索历史与实时防刷热搜榜

- **云端搜索历史与隐私开关**：当登录用户请求 `GET /api/v1/search` 第 1 页非空关键词，或显式调用 `POST /api/v1/me/search-history`（单条词长上限 `200` 字符）时，服务端按规范化词面去重累加 `searchCount`，超出 `max_history_per_user` 上限时自动裁剪最旧词条。若用户在 `profiles.preferences@1` 中开启了不记录搜索历史（`noRecentSearch = true`），`GET` 返回 `{"items": [], "optedOut": true}`，`POST` 不落库并返回 `200 OK` 与 `{"recorded": false, "optedOut": true}`。
- **反刷量热搜榜**：同一登录账号（匿名访客按客户端 IP 归并）在同一 UTC 小时桶内重复搜索同一规范化词条仅计 `1` 次独立热度事件，由定时重任务按 `hot_decay_half_life_hours` 指数半衰期刷新榜单。管理员可通过 `PUT /api/v1/admin/search/hot-terms` 置顶（`pinned` + `pinOrder`）、屏蔽敏感词（`blocked: true`）或施加热度乘数（`boost`）。

## 错误示范与排障

### 时间或时长过滤区间上下界倒置

- **错误写法**：
  ```http
  GET /api/v1/search?q=music&minDuration=1800&maxDuration=600 HTTP/1.1
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "search.invalid_duration",
      "message": "Duration filter bucket or min/max bounds are invalid.",
      "requestId": "4f91a2c388d0412ea712b3309c4410e1"
    }
  }
  ```
- **原因与正确写法**：当同时传入 `minDuration` 与 `maxDuration`（或 `durationBucket` 与覆盖边界组合后）出现 `minDuration > maxDuration` 时直接拒绝；同理 `publishedFrom > publishedTo` 会触发 `422 search.invalid_time_range`。客户端提交前应校验区间下界小于等于上界。

### 以图搜图上传超限或非支持图像格式，或未提供任何视觉载荷

- **错误写法**：调用 `POST /api/v1/search/by-image` 时既未上传 `image` 文件，也未在 JSON 中提供 `imageBase64`、`imageHash` 或非空 `featureVector`；或上传了损坏字节、BMP/SVG 等未支持格式、超过 `10 MiB` 的原图。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "search.invalid_image",
      "message": "Image payload or perceptual hash is invalid or unsupported.",
      "requestId": "5a02b3d499e1423fb823c441ad5521f2"
    }
  }
  ```
- **原因与正确写法**：客户端应在上传前将图片转码或压缩为 `10 MiB`、`8192x8192` 以内的 `JPEG`/`PNG`/`WebP`（计算感知哈希仅需缩略图分辨率，前端先行缩放到 `512px` 边长可大幅降低上传耗时）。

### 管理端提交少于 2 个有效词项的同义词组或单文档删除误传 `all`

- **错误写法**：
  1. `PUT /api/v1/admin/search/synonyms` 中某组写成 `{"groupId": "g1", "terms": ["MMD", "mmd"]}`（大小写归一后仅剩 1 个唯一词项）；
  2. 调用 `DELETE /api/v1/admin/search/documents/all/123`（把仅限检索聚合的 `all` 当成具体存储体裁）。
- **错误响应（`422 Unprocessable Entity`）**：同义词去重后不足 2 词返回 `search.invalid_input`；文档增删接口传入 `all` 或未知类型返回 `search.invalid_kind`。
- **正确写法**：每组同义词至少包含两个规范化后互异的词项（如 `["初音未来", "Hatsune Miku", "miku"]`）；单文档增删的 `kind` 必须指定 18 种具体体裁之一。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `search.history_not_found` | `404` | `DELETE /api/v1/me/search-history/{termId}` 目标记录不存在或不属于当前账号 | 视为已删除并同步移除本地历史条目 |
| `search.document_not_found` | `404` | 管理端删除的 `<kind>:<id>` 检索文档不存在 | 确认文档主键与体裁是否匹配，无需重复删除 |
| `search.invalid_input` | `422` | `q` 超过 300 字符、历史词为空或超过 200 字符、`alpha` 超出 `[0,1]`、`maxDistance` 超出 `[0,64]`、同义词组不足 2 词或超 500 组、热词变更列表为空或超 200 条 | 按字段长度与数值范围修正请求参数 |
| `search.invalid_kind` | `422` | `type`/`kinds` 含未知体裁名，或在单文档增删路径/消息体中使用 `all` | 限制在 18 种标准内容体裁枚举内 |
| `search.invalid_time_range` | `422` | `publishedFrom` / `publishedTo` 不是合法非负毫秒数或 `RFC3339` 时间，或起始时间晚于结束时间 | 统一格式化为 `RFC3339` UTC 时间并校验起止顺序 |
| `search.invalid_duration` | `422` | `durationBucket` 枚举未知、`minDuration`/`maxDuration` 为负数，或最小时长大于最大时长 | 使用四档标准桶名或非负递增秒数区间 |
| `search.invalid_sort` | `422` | `sort` 不属于 `relevance`、`views`、`latest`、`danmaku`、`favorites`（及其兼容别名） | 回退为默认排序 `relevance` |
| `search.invalid_pagination` | `422` | `page` 超出 `[1, 1000]`，或 `pageSize`/`limit` 超出对应端点上限（搜索/热榜 100、联想 50、历史 200） | 重置页码与条数至端点允许区间 |
| `search.invalid_image` | `422` | 上传图片超过 10 MiB 或 8192px、格式非 PNG/JPEG/GIF/WebP、Base64/哈希串格式错误，或未提供任何图像/特征向量 | 压缩转码为标准 WebP/JPEG 缩略图后重试 |
| `search.rate_limited` | `429` | 写入搜索历史触发 `admission.Interaction` 账号频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数退避，避免输入防抖期逐字写历史 |
| `search.index_unavailable` | `503` | 外部搜索引擎不可用，且管理端执行 `schema/sync` 或运行配置关闭了 `degrade_to_local` | 检查外部搜索引擎连接状态，或临时开启本地回退开关 |
| `search.embedder_unavailable` | `503` | 调用 `POST /api/v1/search/semantic` 时未配置嵌入模型提供方或向量推理失败 | 回退调用标准词法检索 `GET /api/v1/search` |
| `search.service_unavailable` | `503` | 本地搜索存储、队列投递或缓存回源暂时不可用 | 展示稍后重试提示 |
