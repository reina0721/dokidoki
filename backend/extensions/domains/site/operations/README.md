# 站点运营、征稿活动、客服工单与外部状态页（`domains.operations`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

统一承载全站投放位（首页轮播、分区精选与全站弹窗）、主题征稿活动与加权评奖结算、官方公告/更新日志/帮助中心文档、用户反馈与客服工单，以及含五子系统定时健康采样的外部状态页，协作消费 `space.work-lookup@1`、`growth.coins@1`、`hotcache.factory@1` 与 `audit.recorder@1`，并注册 `operations` 动态配置命名空间与 `operations.health-sample` 定时采样任务。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/site/placements` | `Optional`（公开可读） | 只读 · L1 缓存 + 强 `ETag`/`304` | 查询当前处于生效时间窗内的轮播图、分区精选位与受条数上限保护的弹窗通知 |
| `GET /api/v1/admin/site/placements` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 分页筛选全量投放位配置（含未启用及排期中条目） |
| `POST /api/v1/admin/site/placements` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等 · 自动清空投放缓存 | 创建投放位并写入安全审计 |
| `PATCH /api/v1/admin/site/placements/{placementId}` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 局部幂等更新 · 清空投放缓存 | 按 `UUIDv7` 更新投放位排期、开关、优先级或频控间隔 |
| `DELETE /api/v1/admin/site/placements/{placementId}` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等（重复删返回 `404`）· 清空投放缓存 | 删除指定投放位并写入安全审计 |
| `GET /api/v1/contests` | `Optional`（公开可读） | 只读 | 按活动状态（`draft`/`open`/`judging`/`settled`/`archived`）分页列出主题征稿活动 |
| `GET /api/v1/contests/{contestId}` | `Optional`（公开可读） | 只读 | 按活动 `UUIDv7` 或 `slug` 读取征稿详情与前 `10` 名实时排行榜 |
| `GET /api/v1/contests/{contestId}/entries` | `Optional`（公开可读） | 只读 | 按活动 `UUIDv7` 或 `slug` 分页查询按综合得分降序排列的参赛作品 |
| `POST /api/v1/contests/{contestId}/entries` | `RequireActiveSession`（非禁言账号；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 向开放中的活动提交本人作品（按 `space.work-lookup@1` 校验作品存在性与作者归属） |
| `POST /api/v1/admin/contests` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等 | 创建主题征稿活动、评审/人气权重与无重叠排名奖励档位 |
| `PATCH /api/v1/admin/contests/{contestId}` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 局部幂等更新 | 按活动 `UUIDv7` 更新活动状态、时间窗、权重或奖励阶梯 |
| `POST /api/v1/admin/contests/{contestId}/sync-entries` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 批量幂等同步 | 按活动标签交集批量自动收录候选作品或刷新既有参赛作品的人气分 |
| `POST /api/v1/admin/contests/{contestId}/entries/{entryId}/score` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 幂等覆写评分 | 录入评委打分（及可选人气分修正）并实时重算加权综合分 `finalScore` |
| `POST /api/v1/admin/contests/{contestId}/settle` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 幂等结算与补发 | 固化全量作品最终名次，写入不可变奖励台账并通过 `growth.coins@1` 幂等发放虚拟币 |
| `GET /api/v1/admin/contests/{contestId}/rewards` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 查询指定征稿活动的不可变获奖发放台账与虚拟币入账状态 |
| `GET /api/v1/site/announcements` | `Optional`（公开可读） | 只读 · `60s` 缓存 + 强 `ETag`/`304` | 按分类与语言分页查询已发布的官方站点公告 |
| `GET /api/v1/site/announcements/{docId}` | `Optional`（公开可读） | 只读 · `60s` 缓存 + 强 `ETag`/`304` | 按文档 `UUIDv7` 获取单篇已发布公告全文 |
| `GET /api/v1/site/changelogs` | `Optional`（公开可读） | 只读 · `60s` 缓存 + 强 `ETag`/`304` | 分页查询已发布的产品更新日志 |
| `GET /api/v1/site/help-docs` | `Optional`（公开可读） | 只读 · `60s` 缓存 + 强 `ETag`/`304` | 按分类、语言及关键词 `q` 分页检索帮助中心文章 |
| `GET /api/v1/site/help-docs/{slug}` | `Optional`（公开可读） | 只读 · `60s` 缓存 + 强 `ETag`/`304` | 按规范化 `slug` 与可选 `locale` 读取单篇已发布帮助文档 |
| `GET /api/v1/admin/site/docs` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 分页管理全量公告、更新日志与帮助文档（含未发布草稿） |
| `POST /api/v1/admin/site/docs` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等 · 清空文档缓存 | 创建官方公告、更新日志或帮助文档 |
| `PATCH /api/v1/admin/site/docs/{docId}` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 局部幂等更新 · 清空文档缓存 | 更新文档 Markdown 正文、置顶态或发布开关 |
| `DELETE /api/v1/admin/site/docs/{docId}` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等 · 清空文档缓存 | 删除指定运营文档并记录审计 |
| `POST /api/v1/me/support-tickets` | `RequireSession`（允许禁言账号申诉；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` + 日配额 | 提交新反馈或客服申诉工单（单账号每 UTC 日默认上限 `10` 单） |
| `GET /api/v1/me/support-tickets` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前登录账号名下的工单列表 |
| `GET /api/v1/me/support-tickets/{ticketId}` | `RequireSession`（校验工单归属） | 只读 · `Cache-Control: no-store` | 读取本人工单详情与公开对话消息（自动剥离客服内部备注 `internalNote`） |
| `POST /api/v1/me/support-tickets/{ticketId}/messages` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 向本人未关闭工单追加用户回复（若处于 `waiting_user` 自动流转回待处理态） |
| `GET /api/v1/admin/support-tickets` | `RequirePermission` + `admin.support.manage` | 只读 · `Cache-Control: no-store` | 按状态、分类、优先级与指派人分页检索全站客服工单池 |
| `GET /api/v1/admin/support-tickets/{ticketId}` | `RequirePermission` + `admin.support.manage` | 只读 · `Cache-Control: no-store` | 读取工单完整消息流（含用户 `uid`、指派人与 `internalNote: true` 内部协作备注） |
| `PATCH /api/v1/admin/support-tickets/{ticketId}` | `RequirePermission` + `admin.support.manage`（Cookie 写校验 `Origin`） | 局部幂等更新 | 指派客服负责人或调整工单优先级与状态 |
| `POST /api/v1/admin/support-tickets/{ticketId}/messages` | `RequirePermission` + `admin.support.manage`（Cookie 写校验 `Origin`） | 非幂等 | 发送面向用户的官方客服回复或仅内部可见备注，可同步流转工单 `status` |
| `GET /api/v1/status` | `Optional`（公开可读） | 只读 · `30s` 缓存 + 强 `ETag`/`304` | 获取全站综合状态、五大核心子系统 `24h` 可用率/延迟/最近 `24` 次采样及活跃事件 |
| `GET /api/v1/status/incidents` | `Optional`（公开可读） | 只读 · `30s` 缓存 + 强 `ETag`/`304` | 分页查询外部状态页故障与计划维护历史记录 |
| `POST /api/v1/admin/status/incidents` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等 · 清空状态缓存 | 发布新的状态页故障或计划维护通告（自动升级全站 `overallStatus`） |
| `POST /api/v1/admin/status/incidents/{incidentId}/updates` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等追加时间线 · 清空状态缓存 | 向故障单追加排查进展节点并推进状态（`investigating` → `identified` → `monitoring` → `resolved`） |
| `PATCH /api/v1/admin/status/incidents/{incidentId}` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 局部幂等更新 · 清空状态缓存 | 修改故障通告标题、严重等级、受影响组件列表或状态 |
| `POST /api/v1/admin/status/sample` | `RequirePermission` + `admin.operations.manage`（Cookie 写校验 `Origin`） | 非幂等即时采样 · 清空状态缓存 | 立即同步探测 `database`、`object_storage`、`search`、`jobs`、`realtime` 五大子系统并写入健康样本 |
| `GET /api/v1/admin/system/jobs` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 分页检视全站异步任务队列与各队列状态计数汇总 |
| `POST /api/v1/admin/system/jobs/{jobId}/retry` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 状态机保护 · 写审计 | 重试失败或转人工介入状态的异步任务 |
| `POST /api/v1/admin/system/jobs/{jobId}/cancel` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 状态机保护 · 写审计 | 取消待执行或重试中的异步任务 |
| `GET /api/v1/admin/system/job-schedules` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 列出全部已注册的周期调度任务与最近/下次执行时间 |
| `POST /api/v1/admin/system/job-schedules/{scheduleId}/trigger` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 非幂等立即入队 · 写审计 | 手动立即触发指定周期调度任务执行一次 |
| `GET /api/v1/admin/system/outbox` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 查看事务发件箱投递统计与事件记录（支持按状态与主题过滤） |
| `POST /api/v1/admin/system/outbox/replay` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 幂等重放 · 写审计 | 重放死信发件箱事件回到待投递队列 |
| `GET /api/v1/admin/system/maintenance` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 查询在线一致性巡检、清理与修复目标目录 |
| `POST /api/v1/admin/system/maintenance` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 按模式执行 · 写审计 | 在线执行索引巡检、数据清理或修复计划（`inspect`/`retention`/`plan`/`verify`/`apply`） |
| `GET /api/v1/admin/system/hotcache` | `RequirePermission` + `admin.operations.manage` | 只读 · `Cache-Control: no-store` | 查看 L1 内存热缓存各命名空间命中率、容量与淘汰遥测 |
| `POST /api/v1/admin/system/hotcache` | `RequireBearerOnly` + `admin.operations.manage`（`Bearer-Only` 提权会话直查主库） | 幂等清空 · 写审计 | 按命名空间或全量清空 L1 内存热缓存 |

## 能力详解与调用示例

### 投放位、官方公告文档与外部状态页的强 ETag 缓存协商

- **公开读端点的强 `ETag` 与排期实时重评**：
  - 全部公开投放位（`GET /api/v1/site/placements`）、公告/更新日志/帮助文档（`/api/v1/site/*`）及状态页（`/api/v1/status*`）响应均输出双引号包裹的 SHA-256 强 `ETag`（例如 `"a3f9...c102"`）与 `Cache-Control: public, max-age=<ttl>`；客户端下次轮询携带 `If-None-Match: "<etag>"` 命中时直接返回 `304 Not Modified` 零载荷；
  - 投放位列表虽然在服务端走 `hotcache`（TTL 由动态配置 `operations` 命名空间的 `placementsCacheTTLSeconds` 控制，默认 `60s`），但每次请求命中缓存后仍按当前毫秒时间戳实时重算 `startAt <= now < endAt` 排期窗口，并对 `kind="popup_notice"` 按 `priority DESC, updatedAt DESC` 截断至 `maxActivePopups`（默认最多同时返回 `3` 条弹窗）；
  - 管理员执行任何增删改操作后，服务端同步清空对应 `hotcache` 分区，新 `ETag` 立即生效。

### 主题征稿活动多步生命周期与幂等奖励结算

- **路径主键边界（`UUIDv7` vs `slug`）**：
  - 两个公开读端点 `GET /api/v1/contests/{contestId}` 与 `GET /api/v1/contests/{contestId}/entries` 同时支持传入活动 `id`（`UUIDv7`）或可读 `slug`（如 `winter-music-2026`）；
  - 用户投稿 `POST /api/v1/contests/{contestId}/entries` 以及所有管理端写/结算/查奖路由（`/api/v1/admin/contests/{contestId}*`）仅按不可变主键 `contest.id`（`UUIDv7`）精确寻址，避免活动标题/别名调整引发并发写错位。
- **活动编排与加权计分公式**：
  1. **建赛（`POST /api/v1/admin/contests`）**：指定 `judgeWeightPercent`（`[0, 100]`，人气权重自动互补为 `100 - judgeWeightPercent`）及不重叠的 `rewardTiers`（如第 `1..1` 名、`2..3` 名、`4..10` 名）；
  2. **投稿与标签同步**：活动处于 `status="open"` 且在 `[startAt, endAt)` 窗口内时，非禁言创作者通过 `POST /api/v1/contests/{contestId}/entries` 自主投稿（单用户上限由动态配置 `contestMaxEntriesPerUser` 控制，默认 `5` 件），或由运营通过 `POST .../sync-entries`（单批 `1–200` 条）按标签交集自动收录；
  3. **评委打分（`POST .../entries/{entryId}/score`）**：在 `settled`/`archived` 之前录入 `judgeScore`，综合分按 `finalScore = round4((popularityScore * (100 - judgeWeightPercent) + judgeScore * judgeWeightPercent) / 100)` 实时重算；同分时依次按 `judgeScore DESC`、`popularityScore DESC`、`submittedAt ASC`、`id ASC` 确定性破平；
  4. **高敏幂等结算（`POST .../settle`，`RequireBearerOnly`）**：管理员先完成二次提权获取短期 `Bearer` 令牌后调用该 `Bearer-Only` 隔离路由，锁定全量作品 `1..N` 名次，对命中 `rewardTiers` 的作品写入 `(contestId, entryId)` 唯一奖励台账，并以幂等键 `contest_reward:<contestId>:<entryId>` 调用 `growth.coins@1` 从 `system:treasury` 划拨虚拟币。若首次结算时虚拟币账本暂未就绪（`creditStatus: "skipped_no_ledger"` 或 `"failed"`），重复调用 `settle` 仅对未入账条目安全补发，已入账条目计入 `alreadyIssued`，绝不双花。

请求示例（创建带两档奖励的主题征稿并结算）：

```http
POST /api/v1/admin/contests HTTP/1.1
Authorization: Bearer <admin-token>
Content-Type: application/json

{
  "slug": "winter-acoustic-2026",
  "title": "2026 冬日原声创作祭",
  "description": "围绕冬日主题提交原创音频或混音视频作品。",
  "tagNames": ["冬日创作祭", "原声混音"],
  "status": "open",
  "startAt": 1764547200000,
  "endAt": 1767225600000,
  "judgeWeightPercent": 60,
  "prizePoolCoins": 15000,
  "rewardTiers": [
    {"rankFrom": 1, "rankTo": 1, "coins": 10000, "badgeCode": "winter_2026_gold", "title": "金奖"},
    {"rankFrom": 2, "rankTo": 3, "coins": 2500, "badgeCode": "winter_2026_silver", "title": "优胜奖"}
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "id": "0194a1e0-4410-7000-9100-5b6c7d8e9f00",
    "slug": "winter-acoustic-2026",
    "title": "2026 冬日原声创作祭",
    "description": "围绕冬日主题提交原创音频或混音视频作品。",
    "tagNames": ["冬日创作祭", "原声混音"],
    "status": "open",
    "startAt": 1764547200000,
    "endAt": 1767225600000,
    "judgeWeightPercent": 60,
    "popularityWeightPercent": 40,
    "prizePoolCoins": 15000,
    "rewardTiers": [
      {"rankFrom": 1, "rankTo": 1, "coins": 10000, "badgeCode": "winter_2026_gold", "title": "金奖"},
      {"rankFrom": 2, "rankTo": 3, "coins": 2500, "badgeCode": "winter_2026_silver", "title": "优胜奖"}
    ],
    "entryCount": 0,
    "updatedAt": 1765141200000
  }
}
```

### 客服工单申诉隔离与外部状态页健康升级

- **工单权限与内部备注物理剥离**：
  - 用户端 `/api/v1/me/support-tickets*` 使用 `RequireSession`（而非 `RequireActiveSession`），确保处于禁言期的账号依然能够提交申诉工单与补充证据；
  - 管理端通过 `POST /api/v1/admin/support-tickets/{ticketId}/messages` 发送 `"internalNote": true` 的内部协作记录时，用户端 `GET /api/v1/me/support-tickets/{ticketId}` 在传输投影层强制剔除所有 `internalNote == true` 的消息及客服 `authorAccountId` / `assignee` 字段；
  - 工单流转至 `status="closed"` 后变为只读终态，用户端继续回复会收到 `409` 拒绝。
- **状态页五子系统采样与故障等级联动**：
  - 监控组件固定为 `database`、`object_storage`、`search`、`jobs`、`realtime`（外加故障影响范围可选的 `overall`）；探测报错记为 `outage`，延迟大于等于 `statusDegradedLatencyMs`（默认 `500ms`）记为 `degraded`，其余为 `operational`；
  - 存在未解决（`status != "resolved"`）故障单时，`severity="critical"` 会将全站 `overallStatus` 直接拉升为 `outage`，而 `major` / `minor` / `maintenance` 至少将 `operational` 拉升为 `degraded`。

## 错误示范与排障

### 向投稿或管理写接口传入征稿活动 `slug` 而非 `UUIDv7`

- **错误写法**：前端在路由 `/contests/winter-acoustic-2026` 页面直接拿 URL 中的 `slug` 调用投稿接口：
  ```http
  POST /api/v1/contests/winter-acoustic-2026/entries HTTP/1.1
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>
  Content-Type: application/json

  {"workType": "video", "workRef": "10492"}
  ```
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "operations.contest_not_found",
      "message": "The requested contest does not exist.",
      "requestId": "1f49a0c82b314d88a0123e77c91b5502"
    }
  }
  ```
- **原因与正确写法**：仅公开详情/列表读接口支持 `slug` 别名解析；发起投稿、同步、打分与结算时，必须使用 `GET /api/v1/contests/{contestId}` 返回的 `data.contest.id`（`UUIDv7`，如 `0194a1e0-4410-7000-9100-5b6c7d8e9f00`）拼装写请求路径。

### 提交他人作品参赛或配置重叠的奖励排名区间

- **错误写法**：
  1. 用户尝试将非本人创作的热门视频 `workRef` 提交至征稿活动，触发 `403 operations.work_ownership_mismatch`；
  2. 管理员创建活动时传入区间重叠的奖励档位 `[{"rankFrom": 1, "rankTo": 3, "coins": 5000}, {"rankFrom": 3, "rankTo": 5, "coins": 1000}]`，第 `3` 名同时落入两档，触发 `422 operations.invalid_input`。
- **原因与正确写法**：客户端投稿选择器仅列出当前登录者名下的公开作品；后台奖励档位表单应校验相邻档位满足 `prev.rankTo < next.rankFrom`（闭区间严格不交叠）。

### 对已关闭工单继续追评或超出单日新建工单上限

- **错误写法**：工单 `status` 已变为 `"closed"` 后，用户端未禁用回复框仍调用 `POST /api/v1/me/support-tickets/{ticketId}/messages`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "operations.ticket_closed",
      "message": "This support ticket is closed and can no longer receive replies.",
      "requestId": "1f49a0c82b314d88a0123e77c91b5502"
    }
  }
  ```
- **原因与正确写法**：前端检测到 `ticket.status === "closed"` 时锁定输入框并引导用户如有新问题另开新工单；若当天新建工单数达到 `operations` 动态配置中的 `maxSupportTicketsPerDay` 上限（返回 `429 operations.support_daily_limit_exceeded`），提示用户在既有未关闭工单中补充说明或次日（UTC 零点重置后）再试。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `operations.work_ownership_mismatch` | `403` | 投稿引用的作品作者 `AccountID` 与当前登录账号不一致 | 仅允许选择当前账号本人创作的作品投稿 |
| `operations.ticket_forbidden` | `403` | 用户尝试读取或回复不属于自己账号的 `{ticketId}` | 返回本人客服工单列表页 |
| `operations.placement_not_found` | `404` | `{placementId}` 为空或对应投放位不存在 | 刷新后台投放位列表 |
| `operations.contest_not_found` | `404` | `{contestId}` 不存在，或向写接口误传了活动 `slug` 而非 `UUIDv7` | 确认活动存在并改用 `contest.id`（`UUIDv7`）调用写接口 |
| `operations.contest_entry_not_found` | `404` | 打分指定的 `{entryId}` 不存在或不属于该 `{contestId}` | 刷新活动参赛作品列表后重试 |
| `operations.work_not_found` | `404` | 投稿传入的 `(workType, workRef)` 在 `space.work-lookup@1` 中未找到 | 核实作品是否已发布且类型/标识填写正确 |
| `operations.doc_not_found` | `404` | 请求的公告/更新日志/帮助文档不存在，或公开接口访问了未发布草稿 | 展示文档不存在页或回退至帮助中心首页 |
| `operations.ticket_not_found` | `404` | `{ticketId}` 为空或对应客服工单不存在 | 刷新工单列表 |
| `operations.incident_not_found` | `404` | `{incidentId}` 为空或对应状态页故障记录不存在 | 刷新状态页故障列表 |
| `operations.contest_slug_taken` | `409` | 创建征稿活动时 `slug` 已被其他活动占用 | 更换唯一的活动 URL `slug` |
| `operations.contest_not_open` | `409` | 征稿活动状态非 `open`，或当前时间不在 `[startAt, endAt)` 投稿窗口内 | 禁用投稿入口并展示活动未开始或已截稿状态 |
| `operations.contest_invalid_status` | `409` | 当前活动状态不允许该管理动作（如对 `draft` 直接结算，或对 `settled`/`archived` 同步作品与打分） | 按 `draft` → `open` → `judging` → `settled` → `archived` 生命周期推进状态 |
| `operations.contest_entry_exists` | `409` | 同一件作品 `(workType, workRef)` 已报名该征稿活动 | 提示该作品已在参赛列表中，无需重复报名 |
| `operations.contest_entry_limit_exceeded` | `409` | 当前账号在该活动的投稿数已达 `contestMaxEntriesPerUser` 上限 | 提示已达单人投稿件数上限 |
| `operations.doc_slug_taken` | `409` | 同一 `(docType, slug, locale)` 组合的运营文档已存在 | 修改文档 `slug` 或切换目标语言 `locale` |
| `operations.ticket_closed` | `409` | 尝试向 `status="closed"` 的已关闭工单追加回复 | 禁用当前工单回复框，引导必要时新建工单 |
| `operations.invalid_input` | `422` | 枚举值非法、字段超长、不安全外链、`endAt <= startAt`、奖励名次区间重叠或批量同步超出 `200` 条 | 按字段约束修正表单输入后重提 |
| `operations.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或传入不支持的排序字段 | 重置为默认分页 `page=1&pageSize=20` |
| `operations.support_daily_limit_exceeded` | `429` | 当前账号今日（UTC）新建工单数已达 `maxSupportTicketsPerDay` 配额 | 引导在既有打开中的工单内补充信息，或次日再提交 |
| `operations.rate_limited` | `429` | 投稿或工单写请求触发 `admission.Guarded` 速率限制（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `operations.service_unavailable` | `503` | 存储层或下游作品/账本协作端口暂时不可用 | 保留用户当前编辑内容并提示稍后重试 |
