# 话题主页、进展脉络与主持人治理（`domains.topics`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理 `#话题#` 实体的 NFKC 归一化自动创建、时间衰减热榜（L1 热缓存加速）、话题主持人（Host）任命、事件进展脉络（Timeline）编排及跨体裁稿件挂载聚合，并向发稿域、搜索引擎与站外分享卡片暴露话题确保与索引端口（`topics.ensure@1`、`search.sources@1`、`embed.metadata@1`）。路径参数 `{topicRef}` 同时支持传入 `topicId`（`UUID`）或归一化后的话题名称 `normalizedName`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/topics/cover-upload-sessions` | `RequireActiveSession` + 签名源校验（`BeginSigningWithRetry`） | 非幂等 · 签名通道限流 | 签发 `purpose="topic-cover"` 的话题封面直传授权（硬上限 `20 MiB`） |
| `GET /api/v1/topics/trending` | `Optional` | 只读 · `admission.Lookup` 限流 · L1 缓存（默认 `60s`） | 按时间衰减 `hotScore` 获取热门活跃话题榜（可选按 `category` 过滤） |
| `POST /api/v1/topics` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 按 NFKC 归一化名幂等 · `admission.Guarded` 限流 | 创建或幂等确保 `#话题#` 实体（新建返回 `201`，已存在返回 `200`） |
| `GET /api/v1/topics` | `Optional` | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按搜索词 `q`、分类 `category` 与排序（`hot`/`works`/`latest`）分页浏览活跃话题 |
| `GET /api/v1/topics/{topicRef}` | `Optional` | 只读 · `Cache-Control: no-store` | 查询话题详情、主持人卡片列表、精选置顶作品及 `viewerIsHost` 标记 |
| `PATCH /api/v1/topics/{topicRef}` | `RequireActiveSession` +（该话题主持人或管理员角色） | 幂等 | 编辑话题简介、封面、分类、置顶作品列表或锁定状态 `locked` |
| `GET /api/v1/topics/{topicRef}/timeline` | `Optional` | 只读 · `Cache-Control: no-store` | 按正序/倒序（`asc`/`desc`）与可选阶段标签 `stageTag` 分页查询事件进展脉络 |
| `POST /api/v1/topics/{topicRef}/timeline` | `RequireActiveSession` +（该话题主持人或管理员角色） | 非幂等 | 在话题脉络下新增一条事件进展节点（可关联站内作品与外部来源链接） |
| `PATCH /api/v1/topics/{topicRef}/timeline/{eventId}` | `RequireActiveSession` +（该话题主持人或管理员角色） | 幂等 | 局部更新话题事件进展节点的标题、时间、阶段标签或关联作品 |
| `DELETE /api/v1/topics/{topicRef}/timeline/{eventId}` | `RequireActiveSession` +（该话题主持人或管理员角色） | 非幂等（重复删除返回 `404`） | 删除指定的话题事件进展节点 |
| `POST /api/v1/topics/{topicRef}/works` | `RequireActiveSession`（普通用户仅限本人公开作品；锁定话题仅主持人/管理员可挂） | 按 `(workKind, workId)` 幂等 · `admission.Interaction` 限流 | 将公开作品挂载至话题（首次 `201`，更新 `200`）并实时重算话题 `hotScore` |
| `GET /api/v1/topics/{topicRef}/works` | `Optional` + 合规守卫 `CheckCompliance` | 只读 · `Cache-Control: no-store` | 分页获取话题聚合作品流（支持 `hot`/`latest` 排序，自动执行拉黑与屏蔽词过滤） |
| `PUT /api/v1/admin/topics/{topicRef}/hosts/{uid}` | `RequirePermission`（`admin.topics.manage`） | 幂等 · 审计 `topics.host.assign` | 管理端任命指定 `uid` 用户为该话题的主持人 |
| `DELETE /api/v1/admin/topics/{topicRef}/hosts/{uid}` | `RequirePermission`（`admin.topics.manage`） | 非幂等（非主持人返回 `404`）· 审计 `topics.host.revoke` | 管理端撤销指定 `uid` 用户在该话题的主持人资格 |

## 能力详解与调用示例

### `#话题#` 归一化创建、双形态寻址与稿件挂载

- **NFKC 名称归一化与双状态码幂等返回**：
  - `POST /api/v1/topics` 接收 `name` 时自动剥离外层成对或单侧 `#`，执行 Unicode `NFKC` 规范化与首尾空白裁剪：归一化后长度须为 `1–50` 个字符，且内部不可再包含 `#` 或控制字符（否则返回 `422 topics.invalid_name`）。标题与简介均通过 `contentfilter.checker@1` 审查，命中拦截词返回 `422 topics.content_blocked`。
  - 若同名归一化键（`normalizedName`）尚未存在，新建话题并返回 `201 Created`（`data.created: true`）；若已存在，不覆盖既有简介/封面，直接幂等返回 `200 OK`（`data.created: false`）。
  - 后续所有带 `{topicRef}` 的端点既可传不可变 `topicId`（`UUID`），也可直接传 URL 编码后的 `normalizedName`（例如 `/api/v1/topics/2026%E5%86%AC%E5%AD%A3%E6%96%B0%E7%95%AA`）。
- **跨体裁公开作品挂载（`POST /api/v1/topics/{topicRef}/works`）**：
  - `workKind` 支持十二种体裁：`video`、`moment`、`article`、`circle_post`、`question`、`audio`、`illustration`、`manga`、`photo`、`entry`、`poll`、`debate`。
  - **所有权与公开性校验**：当装配了 `space.work-lookup@1` 时，服务端校验目标作品必须存在（否则 `404 topics.work_not_found`）且 `visibility` 必须为 `public`（非公开作品返回 `403 topics.work_not_public`）；普通用户只能把**本人创作**的作品挂入未锁定的话题，挂载他人作品或向已锁定（`locked: true`）的话题追加作品仅限该话题主持人或管理员。

### 主持人（Host）策展与事件进展脉络（Timeline）编排

- **角色分工**：
  1. 具备 `admin.topics.manage` 权限的管理员调用 `PUT /api/v1/admin/topics/{topicRef}/hosts/{uid}` 任命社区主持人（单话题默认上限 `10` 名，可通过 `runtimecfg` `topics.maxHostsPerTopic` 调整至最高 `50` 名）；
  2. 被任命用户在访问 `GET /api/v1/topics/{topicRef}` 时看到 `"viewerIsHost": true`，即可调用 `PATCH /api/v1/topics/{topicRef}` 维护封面（需先通过 `POST /api/v1/topics/cover-upload-sessions` 由**当前操作者本人账号**申请直传 `assetKey`）、置顶精选作品 `pinnedWorks`（默认上限 `10` 条）及话题锁定开关 `locked`；
  3. 主持人或管理员通过 `POST /api/v1/topics/{topicRef}/timeline` 编排大型活动或连载事件的进展脉络节点（单话题默认上限 `200` 条）：每个节点包含 `title`（`1–160` 字符）、`occurredAt`（RFC3339 时间戳，省略默认取当前时间）、同毫秒次序 `sortOrder`、阶段标签 `stageTag`（如 `"预热"`、`"决赛"`，`<= 32` 字符）、可选成对传入的站内关联作品（`linkedWorkKind` + `linkedWorkId`）以及外部 `http(s)://` 参考链接 `sourceUrl`。

请求示例（主持人新增带关联视频的事件进展节点）：

```http
POST /api/v1/topics/0194a1e0-3300-7000-8abc-001122334455/timeline HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "title": "主视觉 PV 正式公开",
  "summary": "官方发布两分钟正式预告片并公布演出阵容。",
  "occurredAt": "2026-12-07T12:00:00Z",
  "sortOrder": 10,
  "stageTag": "正式官宣",
  "linkedWorkKind": "video",
  "linkedWorkId": "104208",
  "sourceUrl": "https://live.dokidoki.example/events/winter-2026"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "eventId": "0194a1e5-9900-7000-9def-556677889900",
    "topicId": "0194a1e0-3300-7000-8abc-001122334455",
    "title": "主视觉 PV 正式公开",
    "summary": "官方发布两分钟正式预告片并公布演出阵容。",
    "occurredAt": "2026-12-07T12:00:00Z",
    "sortOrder": 10,
    "stageTag": "正式官宣",
    "linkedWorkKind": "video",
    "linkedWorkId": "104208",
    "sourceUrl": "https://live.dokidoki.example/events/winter-2026",
    "authorUid": 10086,
    "createdAt": "2026-12-07T13:10:00Z",
    "updatedAt": "2026-12-07T13:10:00Z"
  }
}
```

## 错误示范与排障

### 话题名内嵌 `#` 号，或时间线节点只传 `linkedWorkId` 漏传 `linkedWorkKind`

- **错误写法**：
  1. 创建话题时传入带内部井号的字符串 `{"name": "冬季#新番"}`；
  2. 创建或更新脉络节点时仅传 `{"title": "...", "linkedWorkId": "104208"}` 而未传 `linkedWorkKind`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "topics.invalid_name",
      "message": "Topic name must be 1 to 50 characters without inner '#' or control characters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`#` 是正文话题解析定界符，仅允许出现在首尾外侧，名称内部请改用空格或连字符；脉络节点的 `linkedWorkKind` 与 `linkedWorkId` 必须同时为空或同时非空（否则返回 `422 topics.invalid_input`）。

### 复用其他主持人签发的封面 `assetKey` 或普通用户向已锁定话题挂载非公开作品

- **错误写法**：主持人 B 把主持人 A 账号签发的封面 `assetKey` 提交到 `PATCH /api/v1/topics/{topicRef}`，或普通用户尝试将 `followers_only` 仅粉丝可见的动态挂入话题，或向 `locked: true` 的话题提交作品。
- **错误响应（`403 Forbidden` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "topics.asset_ownership_mismatch",
      "message": "The referenced cover asset does not belong to your account.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`assets.references@1` 校验资产归属权与当前提交者 `AccountID` 必须一致，每位编辑封面的主持人须由当前登录会话自行调用 `POST /api/v1/topics/cover-upload-sessions` 上传；挂载作品前客户端应确认作品可见性为 `public` 且话题 `locked == false`。

### 普通创作者调用 `PATCH /api/v1/topics/{topicRef}` 尝试修改自己创建的话题资料

- **错误写法**：用户首次发稿自动创建了某话题（`creatorUid` 为本人），但未被管理员任命为该话题主持人（`viewerIsHost == false`），客户端仍向其开放话题简介/置顶编辑并调用 `PATCH /api/v1/topics/{topicRef}`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "topics.forbidden",
      "message": "You do not have permission to perform this action on this topic.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：公共 `#话题#` 属于全站共享实体，首发创建者不自动获得长期主持特权；前端必须严格依据详情返回的 `viewerIsHost`（或管理端角色）控制话题装修与进展脉络编辑入口。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `topics.invalid_name` | `422` | 话题名称剥离外层 `#` 并经 NFKC 归一化后为空、超过 `50` 字符、含内部 `#` 或控制字符 | 提示话题名称格式规范并高亮非法字符 |
| `topics.invalid_input` | `400` / `422` | `PATCH` 请求体格式错误或含未知字段、简介/标题/分类/搜索词超长、封面非 `image/*` 或超 `20 MiB`、`linkedWorkKind` 与 `linkedWorkId` 未成对出现、非法 RFC3339 时间或非 `http(s)` 来源链接 | 按字段约束校验表单输入与时间戳格式 |
| `topics.invalid_work_kind` | `422` | `workKind` / `linkedWorkKind` / `kind` 不属于 `video`、`moment`、`article`、`circle_post`、`question`、`audio`、`illustration`、`manga`、`photo`、`entry`、`poll`、`debate` | 使用受支持的十二类作品体裁标识 |
| `topics.invalid_pagination` | `422` | `page < 1`、`pageSize` / `limit` 超出 `[1, 100]`，或 `sort` / `order` 取值非法 | 重置为默认分页与排序枚举 |
| `topics.invalid_uid` | `422` | 主持人任命或撤销路径 `{uid}` 不是正整数 | 传入正整数公开 `uid` |
| `topics.content_blocked` | `422` | 话题名称、话题简介或脉络节点标题/摘要/阶段标签命中敏感词拦截策略 | 提示修改违规文本后重新提交 |
| `topics.origin_denied` | `403` | 话题封面直传会话请求 `Origin` 未通过签名源白名单校验 | 从授信同源站点发起上传签发请求 |
| `topics.asset_ownership_mismatch` | `403` | `cover` 引用的 `assetKey` 不属于当前发起请求的用户账号 | 重新调用封面直传接口上传新图片后再保存 |
| `topics.forbidden` | `403` | 非话题主持人且非管理员尝试编辑话题/脉络，或普通用户尝试替他人作品挂载话题 | 根据 `viewerIsHost` 隐藏管理操作入口 |
| `topics.work_not_public` | `403` | 尝试将非 `public` 可见性的私密/粉丝可见作品挂载到公开话题下 | 提示仅公开作品可参与话题聚合 |
| `topics.not_found` | `404` | `{topicRef}` 指向的话题不存在，或话题已归档下架且当前访问者非管理员 | 提示话题不存在或已关闭 |
| `topics.timeline_event_not_found` | `404` | `{eventId}` 在当前话题脉络下不存在 | 刷新话题脉络列表 |
| `topics.work_not_found` | `404` | 待挂载的 `(workKind, workId)` 作品不存在或对当前用户不可见 | 检查作品 ID 是否已发布生效 |
| `topics.account_not_found` | `404` | 管理端任命主持人时目标 `{uid}` 对应的用户账号不存在 | 核对目标用户 `uid` |
| `topics.host_not_found` | `404` | 管理端撤销主持人时目标 `{uid}` 当前并非该话题主持人 | 刷新话题详情中的 `hosts` 列表 |
| `topics.locked` | `409` | 话题处于 `locked: true` 锁定状态，非主持人/非管理员尝试挂载新作品 | 展示“该话题已锁定，暂停投稿参与”提示 |
| `topics.host_limit_reached` | `409` | 当前话题主持人数量已达单话题配额上限（默认 `10` 人） | 先撤销闲置主持人或调高 `maxHostsPerTopic` 配置 |
| `topics.timeline_limit_reached` | `409` | 当前话题事件进展脉络节点数已达单话题上限（默认 `200` 条） | 精简合并早期节点后再新增 |
| `topics.rate_limited` | `429` | 触发封面签名、话题创建、作品挂载或列表检索频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `topics.upload_unavailable` | `503` | 话题封面直传签名服务未配置或暂时不可用 | 允许先不传封面创建话题，稍后再补传封面 |
| `topics.service_unavailable` | `503` | 话题存储或依赖服务暂时不可用 | 提示服务繁忙并支持稍后重试 |
