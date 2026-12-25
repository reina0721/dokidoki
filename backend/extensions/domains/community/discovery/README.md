# 分区导航与推荐发现（`domains.discovery`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 两级频道分区树、多路召回个性化推荐流（For-You）、相似作品关联推荐、实时负反馈抑制、多时间窗热度榜与小时飙升榜、低粉新人冷启动池、编辑精选周刊（每周必看）以及基于 GeoHash 九宫格与城市码的同城附近发现能力，并向内容域提供分区校验与候选池索引端口（`discovery.partitions@1`、`discovery.catalog@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/partitions` | `Optional`（传 `includeHidden=true` 时升级为 `RequirePermission` + `admin.partitions.write`） | 只读 · `ETag` / `public, max-age=60`（含隐藏项时 `private, no-store`） | 获取嵌套两级频道分区树，支持 `If-None-Match` 条件协商返回 `304` |
| `GET /api/v1/partitions/{slug}` | `Optional`（访问隐藏分区需管理员角色） | 只读 | 按分区 `slug` 查询单个一级或二级分区详情及子分区列表 |
| `POST /api/v1/admin/partitions` | `RequirePermission` + `admin.partitions.write`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建一级或二级频道分区并立即清空分区树 L1 缓存 |
| `PATCH /api/v1/admin/partitions/{slug}` | `RequirePermission` + `admin.partitions.write`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 局部更新分区多语言标题、父级、排序权重、可见性或年龄分级 |
| `DELETE /api/v1/admin/partitions/{slug}` | `RequirePermission` + `admin.partitions.write`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除无下属子分区的频道分区 |
| `GET /api/v1/discovery/for-you` | `Optional` + `CheckCompliance`（青少年模式仅召回 `youthApproved` 且 `all` 分级作品） | 只读 · `Cache-Control: no-store` | 获取多路融合个性化推荐流，已登录用户自动记录曝光去重窗口 |
| `POST /api/v1/discovery/signals` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 上报曝光、点击、点赞、投币、收藏或完播正向互动信号并刷新召回缓存 |
| `GET /api/v1/admin/discovery/items` | `RequirePermission` + `admin.discovery.curate` | 只读 · `Cache-Control: no-store` | 按体裁、分区、状态与关键词分页检视推荐发现候选池目录 |
| `POST /api/v1/admin/discovery/items/upsert` | `RequirePermission` + `admin.discovery.curate`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 向发现候选目录写入或更新作品元数据与初始热度分 |
| `DELETE /api/v1/admin/discovery/items/{kind}/{targetId}` | `RequirePermission` + `admin.discovery.curate`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 从推荐发现候选池移除指定作品并失效排行榜缓存 |
| `GET /api/v1/discovery/related/{kind}/{ref}` | `Optional` + `CheckCompliance` | 只读 · `Cache-Control: no-store` | 按标签 Jaccard 相似度、同分区加权与共现消费召回关联作品 |
| `POST /api/v1/discovery/feedback` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 提交实时负反馈（不感兴趣、减少作者推荐、屏蔽标签或话题） |
| `GET /api/v1/me/discovery-feedback` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查看当前账号生效中的推荐负反馈记录 |
| `DELETE /api/v1/me/discovery-feedback/{feedbackId}` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`） | 撤销单条负反馈记录并立即失效当前账号 L1 召回缓存 |
| `GET /api/v1/rankings` | `Optional` + `CheckCompliance` | 只读 · `public, max-age=60` · L1 缓存 2 分钟 | 查询预计算时间衰减排行榜（日榜、三日榜、周榜、分区榜、动态热榜、专栏热榜） |
| `GET /api/v1/rankings/surging` | `Optional` + `CheckCompliance` | 只读 · `public, max-age=30` | 查询最近两小时桶内按 1 小时互动增速排序的实时飙升榜 |
| `GET /api/v1/discovery/newbies` | `Optional` + `CheckCompliance` | 只读 · `Cache-Control: no-store` | 分页浏览粉丝数不超过冷启动阈值的新人创作者作品池 |
| `GET /api/v1/discovery/weekly-picks` | `Optional` + `CheckCompliance`（管理员传 `includeDraft=true` 可含草稿期次） | 只读 | 分页查询每周必看编辑精选期次列表 |
| `GET /api/v1/discovery/weekly-picks/{issueNumber}` | `Optional` + `CheckCompliance` | 只读 | 按正整数期号查询单期每周必看详情、编辑推荐语及水合作品卡 |
| `POST /api/v1/admin/discovery/weekly-picks` | `RequirePermission` + `admin.discovery.curate`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建草稿态或已发布态的每周必看期刊 |
| `PATCH /api/v1/admin/discovery/weekly-picks/{issueNumber}` | `RequirePermission` + `admin.discovery.curate`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 更新指定期号每周必看的标题、封面、状态或推荐条目集合 |
| `DELETE /api/v1/admin/discovery/weekly-picks/{issueNumber}` | `RequirePermission` + `admin.discovery.curate`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定期号的每周必看期刊 |
| `POST /api/v1/discovery/nearby/check-in` | `RequireActiveSession`（非禁言账号；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 发布带经纬度与地标信息的签到条目，自动编码 4/5/6/9 四级精度 GeoHash |
| `GET /api/v1/discovery/nearby` | `Optional` + `CheckCompliance` | 只读 · `Cache-Control: no-store` | 按经纬度中心加八邻域 GeoHash 九宫格或 `cityCode` 查询附近内容并计算球面距离 |

## 能力详解与调用示例

### 两级频道分区树与条件缓存协商

- **层级拓扑约束**：分区树严格固定为两级。`level=1` 的一级主分区要求 `parentSlug` 为空；`level=2` 的二级子分区必须指定已存在的一级分区作为 `parentSlug`（不可挂载到另一个二级分区下）。`slug` 仅允许小写字母、数字、下划线与连字符（正则 `^[a-z0-9][a-z0-9_-]{0,63}$`），`titles` 字典至少包含一个非空语言键值（单标题上限 `200` 字符）。
- **缓存与条件请求**：`GET /api/v1/partitions` 在进程内维护 5 分钟 TTL 的 `discovery-partitions` L1 缓存并输出弱校验头 `ETag: W/"<16-hex>"`。客户端下次拉取时携带 `If-None-Match` 即可在树结构未变更时获得零载荷 `304 Not Modified`。任何管理端增删改操作成功后会立即清空分区缓存。
- **安全删除顺序**：当一级分区下仍挂载有二级子分区时，`DELETE /api/v1/admin/partitions/{slug}` 会拒绝删除；需先移除或迁移全部子分区后再删除父分区。

请求示例（创建二级子分区）：

```http
POST /api/v1/admin/partitions HTTP/1.1
Content-Type: application/json
Authorization: Bearer <admin-session-token>

{
  "slug": "vocaloid-utau",
  "parentSlug": "music",
  "level": 2,
  "titles": {
    "zh-Hans": "虚拟歌手",
    "en": "Virtual Singers",
    "ja": "ボーカロイド"
  },
  "description": "VOCALOID、Synthesizer V 与 UTAU 原创及翻调作品",
  "sortOrder": 10,
  "visible": true,
  "ageRating": "all"
}
```

### 个性化推荐流（For-You）、信号回传与实时负反馈闭环

- **四路混合召回与重排**：
  1. **协同过滤（Item-CF）**：对已登录用户读取最近互动种子（`discovery-recall` L1 缓存 1 分钟 TTL）与共现消费集合计算物品相似度；
  2. **标签与分区亲和度**：结合用户历史互动标签与资料卡 `InterestTags` 兴趣偏好加权；
  3. **全站/分区热榜回填**：从 `3day` 榜（指定 `partition` 参数时切为对应 `partition` 榜）补充高热候选；
  4. **低粉新人冷启动保底**：固定按运行配置 `cold_start_share_percent` 比例注入粉丝数不超过 `cold_start_max_followers` 的新人作品（响应项标记 `"coldStart": true`）。
- **曝光去重、同作者打散与原生推广插槽**：已登录用户每次拉取 `GET /api/v1/discovery/for-you` 后，服务端将本次下发自然条目写入曝光记录，在 `exposure_dedupe_hours` 小时窗口内不再重复下发，并按 `author_scatter_window` 槽位间距打散同一创作者的连续作品。分页通过不透明游标 `meta.page.nextCursor` 向后推进，游标偏移量仅计入自然推荐条目数量；当绑定可选能力 `promotions.feed-injector@1` 时，服务端在自然排序并生成游标之后请求推广槽位（携带 `surface="for_you"`、经 `commerce.entitlements@1` 判定的 `viewerIsVIP`、`youthOnly` 及完整屏蔽上下文），将推广卡片附带 `sponsored`（`isSponsored`、`badge`、`disclosureText`、`campaignId`、`creativeId`、`impressionToken`、`landingUrl`）字段插槽混排，不影响自然分页连续性。
- **正向信号与实时负反馈联动**：
  - `POST /api/v1/discovery/signals` 支持 `impression`、`click`、`like`、`coin`、`favorite`、`complete` 六类正向行为；
  - `POST /api/v1/discovery/feedback` 按 `action` 分支校验必填字段，并在落库后**立即驱逐该账号的 `discovery-recall` L1 缓存**，同时叠加 `blocking.content-policy@1` 屏蔽规则（含作者、关键词/正则以及 `RuleSet.Tags` 标签 ID；绑定 `tags.resolve@1` 时自动展开同义合并与子标签 ID 并解析本地化标签名称）实时生效：

  | `action` 值 | 必填字段 | 长度 / 取值约束 | 对后续召回的影响 |
  |---|---|---|---|
  | `not_interested` | `targetKind` + `targetId` | `targetKind` 属于五种内容类别之一 | 精确剔除目标单品 `<targetKind>:<targetId>` |
  | `less_from_author` | `authorUid` 或 `authorAccountId` | `authorUid > 0`（自动反查 `accountId`）或非空 `authorAccountId` | 在推荐流、新人池与附近流中对该作者施加降权乘数 |
  | `block_tag` | `tag` | `1–40` 个 Unicode 字符 | 过滤携带该标签的候选作品 |
  | `block_topic` | `topic` | `1–40` 个 Unicode 字符 | 过滤携带该话题的候选作品 |

请求示例（提交作者降权负反馈）：

```http
POST /api/v1/discovery/feedback HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "action": "less_from_author",
  "authorUid": 10042
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "feedbackId": "0194a1c8-3e10-7000-9b12-4a5f6c7d8e90",
    "action": "less_from_author",
    "authorAccountId": "0194a001-1111-7000-8000-000000010042",
    "authorUid": 10042,
    "createdAt": "2026-12-07T12:10:00Z"
  }
}
```

### 相似作品召回与隐私退订语义

- `GET /api/v1/discovery/related/{kind}/{ref}`：路径参数 `{ref}` 同时接受作品内部 `targetId` 或对外公开短码 `shortCode`（如 `DK1...`），`limit` 取值范围 `[1, 50]`（默认 `12`）。
- 若当前登录用户在个人偏好（`profiles.preferences@1`）中开启了关闭关联推荐（`noRelatedVideos = true`），接口不报错、不查候选库，直接返回 `200 OK` 与 `{"data": {"items": [], "optedOut": true}}`，客户端据此隐藏侧栏关联列表。

### 多窗口排行榜、小时飙升榜与每周必看

- **预计算排行榜**：后台定时任务 `discovery.compute-rankings` 计算并刷新 `daily`、`3day`、`weekly`、`partition`、`moments_hot`、`articles_hot` 六类榜单。调用 `GET /api/v1/rankings` 时，当 `board=partition` 必须同时提供非空 `partition` 查询参数；其余榜单忽略 `partition`。
- **小时飙升榜**：`GET /api/v1/rankings/surging` 跨当前整点与上一整点两个 UTC 小时桶合并快照，按 `velocityScore` 降序返回每项作品的一小时增量指标（`deltaViews`、`deltaLikes`、`deltaCoins`、`deltaFavorites`、`deltaComments`、`deltaReposts`），避免整点刚切换时出现空榜。
- **每周必看（Weekly Picks）**：期号 `issueNumber` 为正整数主键；普通访客仅能读取 `published` 期次，管理员访问列表传 `includeDraft=true` 或直接按期号读取可预览 `draft` 草稿。`PATCH /api/v1/admin/discovery/weekly-picks/{issueNumber}` 区分“未传 `items` 保留原条目”与“显式传 `"items": []` 清空条目”，单期最多包含 `100` 个作品且单条 `editorialBlurb` 上限 `600` 字符。

### 同城与附近 GeoHash 九宫格发现

- **签到写入**：`POST /api/v1/discovery/nearby/check-in` 要求账号处于非禁言状态（`RequireActiveSession`），必填 `targetId`、`title` 以及合法经纬度 `lat`（`[-90, 90]`）、`lng`（`[-180, 180]`），服务端自动计算 `geohash4`、`geohash5`、`geohash6`、`geohash9` 四级网格索引。
- **邻近检索**：`GET /api/v1/discovery/nearby` 支持两种检索模式（可组合过滤）：
  1. **经纬度模式**：必须成对传入 `lat` 与 `lng`，可选 `precision`（`4–9`，默认取运行配置 `5`）。服务端自动展开中心格与周围 8 个相邻 GeoHash 单元消除网格边界割裂，并在响应中返回精确到 `0.001 km` 的球面 Haversine 距离 `distanceKm`；
  2. **城市码模式**：不传经纬度时，传入非空 `cityCode`（最长 `32` 字节）按同城归属拉取最新签到内容（此时响应不含 `distanceKm`）。

请求示例（按坐标与 GeoHash 精度 6 检索附近动态）：

```http
GET /api/v1/discovery/nearby?lat=31.2304&lng=121.4737&precision=6&kind=moment&page=1&pageSize=10 HTTP/1.1
```

响应示例（`200 OK`）：

```json
{
  "data": [
    {
      "geoItemId": "0194a1d2-9f00-7000-8c33-123456789abc",
      "kind": "moment",
      "targetId": "0194a1d0-0011-7000-8000-abcdef012345",
      "title": "外滩线下快闪打卡",
      "authorUid": 10088,
      "author": {
        "uid": 10088,
        "username": "kotori",
        "nickname": "小鸟游"
      },
      "cityCode": "CN-310100",
      "placeName": "外滩源广场",
      "lat": 31.2397,
      "lng": 121.4901,
      "geohash4": "wtw3",
      "geohash5": "wtw3s",
      "geohash6": "wtw3sj",
      "geohash9": "wtw3sjq6p",
      "distanceKm": 1.867,
      "tags": ["线下活动"],
      "topics": ["周末打卡"],
      "createdAt": "2026-12-07T11:30:00Z"
    }
  ],
  "meta": {
    "page": {
      "page": 1,
      "pageSize": 10,
      "total": 1,
      "hasMore": false
    }
  }
}
```

## 错误示范与排障

### 查询分区排行榜漏传 `partition` 参数

- **错误写法**：
  ```http
  GET /api/v1/rankings?board=partition&page=1&pageSize=20 HTTP/1.1
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "discovery.invalid_board",
      "message": "Ranking board is invalid or requires a partition parameter.",
      "requestId": "7b12e4f091a84d3cb8210e4c9a1102f4"
    }
  }
  ```
- **原因与正确写法**：`board=partition` 按具体频道分区读取预计算榜单，未携带 `partition` 时无法定位榜单分片。应改为 `GET /api/v1/rankings?board=partition&partition=music&page=1&pageSize=20`，或查询全站榜单 `board=daily` / `3day` / `weekly`。

### 直接删除仍包含二级子分区的一级主分区

- **错误写法**：在 `music` 分区下仍存在 `vocaloid-utau` 等子分区时，直接请求 `DELETE /api/v1/admin/partitions/music`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "discovery.partition_has_children",
      "message": "Cannot delete a parent partition that still has child sub-partitions.",
      "requestId": "8c23f5a102b94e4dc9321f5dab221305"
    }
  }
  ```
- **原因与正确写法**：为防止产生悬空孤儿分区，存储层强制检查子分区引用计数。先通过 `GET /api/v1/partitions?includeHidden=true` 确认全部 `children`，逐一删除或通过 `PATCH` 迁移子分区后，再删除父级分区。

### 附近发现只传单一 `lat` 或既无坐标又无 `cityCode`

- **错误写法**：
  ```http
  GET /api/v1/discovery/nearby?lat=31.2304 HTTP/1.1
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "discovery.invalid_coordinates",
      "message": "Supply valid latitude and longitude coordinates or a cityCode.",
      "requestId": "9d3406b213ca4f5eda43206ebc332416"
    }
  }
  ```
- **原因与正确写法**：球面定位要求 `lat` 与 `lng` 必须成对出现且 `precision` 落在 `[4, 9]` 区间；若用户拒绝授予浏览器/设备定位权限，客户端应回退为仅传城市码 `GET /api/v1/discovery/nearby?cityCode=CN-310100`。

### 负反馈 `action` 与目标字段组合不匹配

- **错误写法**：提交 `{"action": "not_interested", "authorUid": 10042}`（漏传具体作品 `targetKind` 与 `targetId`）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "discovery.invalid_feedback",
      "message": "Negative feedback action or target fields are invalid.",
      "requestId": "ae4517c324db406feb54317fcd443527"
    }
  }
  ```
- **原因与正确写法**：`not_interested` 针对单个作品条目（需传 `targetKind` + `targetId`）；针对创作者整体降权应改用 `{"action": "less_from_author", "authorUid": 10042}`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `discovery.forbidden` | `403` | 非管理员访问 `visible=false` 的隐藏分区详情 | 提示该分区暂未开放并返回分区首页 |
| `discovery.partition_not_found` | `404` | 目标分区 `slug` 不存在 | 刷新本地缓存的分区导航树 |
| `discovery.item_not_found` | `404` | `related/{kind}/{ref}` 种子作品未收录或已下架 | 隐藏相似推荐模块，不影响主详情页渲染 |
| `discovery.feedback_not_found` | `404` | 待撤销的 `feedbackId` 不存在或不属于当前账号 | 视为已撤销并同步移除本地列表项 |
| `discovery.weekly_pick_not_found` | `404` | 指定 `issueNumber` 周刊不存在，或非管理员访问 `draft` 草稿期次 | 跳转至最新一期已发布周刊列表 |
| `discovery.partition_slug_taken` | `409` | 创建分区时 `slug` 与既有分区重名 | 更换唯一 `slug` 后重新提交 |
| `discovery.partition_has_children` | `409` | 删除仍包含二级子分区的一级分区 | 先删除或迁移全部子分区后再执行删除 |
| `discovery.weekly_pick_exists` | `409` | 创建每周必看时 `issueNumber` 期号已被占用 | 改用 `PATCH` 更新该期，或递增为新期号 |
| `discovery.invalid_input` | `422` | `kind`/`ageRating`/`status` 枚举非法、`slug` 格式不符、层级与 `parentSlug` 矛盾、必填标题缺失或字符超限 | 按接口字段约束校验表单输入 |
| `discovery.parent_partition_invalid` | `422` | 二级子分区引用的 `parentSlug` 不存在，或目标父分区本身不是一级分区 | 选择有效的一级主分区作为 `parentSlug` |
| `discovery.invalid_pagination` | `422` | `page`/`pageSize`/`limit` 超出允许范围或偏移窗口越界 | 重置为默认分页参数后重新请求 |
| `discovery.invalid_cursor` | `422` | `for-you` 传入的 `cursor` 无法解码或偏移量为负 | 丢弃失效游标，不带 `cursor` 重新拉取首屏 |
| `discovery.invalid_signal` | `422` | `signals` 上报的 `kind`、`targetId` 或 `signal` 类型不合法 | 检查埋点枚举值（仅限 6 种标准信号） |
| `discovery.invalid_feedback` | `422` | 负反馈 `action` 未知，或缺少对应动作要求的 `targetKind`/`targetId`/`authorUid`/`tag`/`topic` | 按负反馈动作分支补齐对应目标字段 |
| `discovery.invalid_board` | `422` | `rankings` 的 `board` 枚举非法，或 `board=partition` 时漏传 `partition` | 限制榜单枚举并在分区榜请求中附带 `partition` |
| `discovery.invalid_coordinates` | `422` | 经纬度超出 `[-90,90]`/`[-180,180]`、仅传单一坐标、`precision` 超出 `[4,9]`，或坐标与 `cityCode` 同时为空 | 成对传递合法 `lat`/`lng`，或回退传 `cityCode` |
| `discovery.rate_limited` | `429` | 信号上报、负反馈或附近签到触发 `admission.Interaction` 账号频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数退避或合并客户端高频曝光上报 |
| `discovery.service_unavailable` | `503` | 存储层或缓存回源暂时不可用 | 展示稍后重试提示并保留当前视图缓存 |
