# 社区治理与内容审核（`domains.moderation`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理全站四档敏感词规则库、带独占租约锁与质检抽样的优先审核队列、全场景用户举报快照、八类细粒度能力限制、社区信用分账本与证据申诉、风纪委员会众包匿名裁决、社区附注跨视角桥接共识以及无个人隐私的月度治理透明度报告，并通过 `moderation.targets@1`、`sessionguard.capability-guard@1` 与 `moderation.demotion@1` 衔接内容域下架恢复与账号能力准入。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/moderation/sensitive-words` | `RequirePermission("admin.moderation.words.manage")` | 只读 · `Cache-Control: no-store` | 按动作分档、分类、关键词与启用态分页查询敏感词规则 |
| `POST /api/v1/admin/moderation/sensitive-words` | `RequirePermission("admin.moderation.words.manage")` | 非幂等 · `admission.Guarded` 限流 | 新增单条敏感词（或通过 `items` 批量导入）并触发跨实例热重载 |
| `POST /api/v1/admin/moderation/sensitive-words/import` | `RequirePermission("admin.moderation.words.manage")` | 幂等按词面更新插入 · `admission.Guarded` 限流 | 批量导入或更新敏感词（单批上限 `500` 条）并原子热重载 |
| `PATCH /api/v1/admin/moderation/sensitive-words/{wordId}` | `RequirePermission("admin.moderation.words.manage")` | 幂等局部更新 · `admission.Guarded` 限流 | 按 `wordId` 修改词面、分档、替换符或启用状态并热重载 |
| `DELETE /api/v1/admin/moderation/sensitive-words/{wordId}` | `RequirePermission("admin.moderation.words.manage")` | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 删除指定敏感词规则并刷新 `contentfilter` 内存字典 |
| `POST /api/v1/admin/moderation/sensitive-words/test` | `RequirePermission("admin.moderation.words.manage")` | 只读干跑 · `Cache-Control: no-store` | 在线测试文本变体归一化、命中词表、脱敏预览与最高生效分档 |
| `GET /api/v1/admin/moderation/cases` | `RequirePermission("admin.moderation.cases.review")` | 只读 · `Cache-Control: no-store` | 按状态、目标类型、最低优先级、关键词 `q` 与排序方式分页查询审核工单队列 |
| `GET /api/v1/admin/moderation/cases/{caseId}` | `RequirePermission("admin.moderation.cases.review")` | 只读 · `Cache-Control: no-store` | 查询工单详情，含冻结快照、合并举报记录与不可变裁决历史 |
| `POST /api/v1/admin/moderation/cases/{caseId}/claim` | `RequirePermission("admin.moderation.cases.review")` | 同审核员续租幂等 · `Cache-Control: no-store` | 对待审或租约已过期的工单获取独占审核租约锁 |
| `POST /api/v1/admin/moderation/cases/{caseId}/release` | `RequirePermission("admin.moderation.cases.review")` | 非幂等 · `Cache-Control: no-store` | 释放当前审核员持有的独占租约锁，将工单退回待审队列 |
| `POST /api/v1/admin/moderation/cases/{caseId}/resolve` | `RequirePermission("admin.moderation.cases.review")` | 非幂等 · `admission.Guarded` 限流 | 裁决单笔工单，联动内容下架、能力限制、扣减信用分与处罚通知 |
| `POST /api/v1/admin/moderation/cases/{caseId}/reopen` | `RequirePermission("admin.moderation.cases.review")` | 非幂等 · `admission.Guarded` 限流 | 重开已结案或已驳回工单回到 `open` 状态并记录审计与操作日志 |
| `POST /api/v1/admin/moderation/cases/batch-resolve` | `RequirePermission("admin.moderation.cases.review")` | 非幂等 · `admission.Guarded` 限流 | 批量裁决有界工单列表，逐笔返回成功实体与失败错误码 |
| `POST /api/v1/admin/moderation/qa-samples/draw` | `RequirePermission("admin.moderation.qa.manage")` | 非幂等 · `Cache-Control: no-store` | 从已结案且未抽检的工单中随机抽取事后质检样本 |
| `GET /api/v1/admin/moderation/qa-samples` | `RequirePermission("admin.moderation.qa.manage")` | 只读 · `Cache-Control: no-store` | 分页查询质检样本列表及审核员准确率统计指标 |
| `POST /api/v1/admin/moderation/qa-samples/{sampleId}/review` | `RequirePermission("admin.moderation.qa.manage")` | 非幂等 · `Cache-Control: no-store` | 提交质检复核结论（`accurate` / `overturned`）并更新准确率 |
| `POST /api/v1/reports` | `RequireActiveSession`（校验 `report` 能力未被限制） | 非幂等 · `admission.Interaction` 限流 | 提交用户举报，冻结目标快照并按目标归并工单与自动提级 |
| `GET /api/v1/me/reports` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页查询当前用户提交的举报及关联工单结案回执 |
| `GET /api/v1/admin/users/{uid}/capability-restrictions` | `RequirePermission("admin.moderation.users.restrict")` | 只读 · `Cache-Control: no-store` | 按公开 `uid` 查询用户当前生效（或含历史）的单项能力限制 |
| `PUT /api/v1/admin/users/{uid}/capability-restrictions` | `RequirePermission("admin.moderation.users.restrict")` | 幂等覆盖同项能力 · `admission.Guarded` 限流 | 对用户签发或更新限时/永久单项能力限制，可选联动扣分与罚单 |
| `DELETE /api/v1/admin/users/{uid}/capability-restrictions/{capability}` | `RequirePermission("admin.moderation.users.restrict")` | 非幂等（无生效限制返回 `404`）· `admission.Guarded` 限流 | 提前解除用户指定单项能力限制 |
| `GET /api/v1/me/restrictions` | `RequireSession`（禁言或受限账号可查看自身状态） | 只读 · `Cache-Control: no-store` | 查看当前登录账号全部生效中的单项能力限制与到期时间戳 |
| `GET /api/v1/me/credit-score` | `RequireSession`（Cookie / 会话 Bearer） | 只读（满足清洁周期时顺带结算恢复分） | 查询当前账号社区信用分、区间上下限、等级状态与下次恢复时间 |
| `GET /api/v1/me/credit-score/ledger` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页查询当前账号不可变社区信用分变更流水 |
| `GET /api/v1/admin/users/{uid}/governance` | `RequirePermission("admin.moderation.users.restrict")` | 只读 · `Cache-Control: no-store` | 聚合查询指定用户当前信用分、近 20 条流水、处罚通知与能力限制 |
| `POST /api/v1/admin/users/{uid}/credit-score/adjust` | `RequirePermission("admin.moderation.users.restrict")` | 非幂等 · `admission.Guarded` 限流 | 在配置上下限内增减用户信用分、写入流水并可选签发处罚通知 |
| `GET /api/v1/me/penalties` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页查询当前账号收到的正式处罚通知书与申诉截止时间戳 |
| `POST /api/v1/me/appeals` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等（每张罚单限申诉一次）· `admission.Interaction` 限流 | 在申诉窗口截止前针对生效处罚通知提交陈述与证据附件键 |
| `GET /api/v1/me/appeals` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 分页查询当前账号提交的处罚申诉与复核结果 |
| `GET /api/v1/admin/appeals` | `RequirePermission("admin.moderation.appeals.review")` | 只读 · `Cache-Control: no-store` | 按状态筛选并分页查询全站待审与已审处罚申诉队列 |
| `POST /api/v1/admin/appeals/{appealId}/resolve` | `RequirePermission("admin.moderation.appeals.review")` | 非幂等 · `admission.Guarded` 限流 | 批准或驳回申诉；批准时自动回补扣分、解除限制并恢复原内容 |
| `GET /api/v1/governance/transparency/{month}` | `Optional`（匿名公开访问） | 只读 · `Cache-Control: public, max-age=300` | 获取指定 `YYYY-MM` 月份的全站汇总去隐私治理透明度报告 |
| `POST /api/v1/jury/apply` | `RequireActiveSession`（需满足信用分门槛且无生效处罚） | 幂等激活 · `admission.Interaction` 限流 | 申请加入风纪委员会众包评审团 |
| `GET /api/v1/me/jury/status` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 查询当前账号风纪委员资格判定、最低信用分要求与历史共识率 |
| `GET /api/v1/admin/jury/cases` | `RequirePermission("admin.moderation.cases.review")` | 只读 · `Cache-Control: no-store` | 分页查询持久化风纪委员会案件列表与实时投票分布 |
| `POST /api/v1/admin/jury/cases` | `RequirePermission("admin.moderation.cases.review")` | 非幂等 · `admission.Guarded` 限流 | 将争议评论或弹幕工单脱敏抹除作者标识后移交风纪委员会 |
| `POST /api/v1/admin/jury/cases/{juryCaseId}/override` | `RequirePermission("admin.moderation.cases.review")` | 非幂等 · `admission.Guarded` 限流 | 管理员手动结算或覆盖风纪案件最终裁决并同步目标内容与原工单 |
| `GET /api/v1/jury/cases/next` | `RequireActiveSession`（仅限生效风纪委员） | 只读随机派单 · `Cache-Control: no-store` | 抽取一笔排除本人作品、本人举报及已投案件的匿名风纪案件 |
| `POST /api/v1/jury/cases/{juryCaseId}/vote` | `RequireActiveSession`（仅限生效风纪委员） | 非幂等（每案限投一票）· `admission.Interaction` 限流 | 提交风纪裁决票，达到法定票数与绝对多数比例时自动结案执行 |
| `POST /api/v1/community-notes` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 为目标作品撰写附带 `http`/`https` 引用来源的社区背景附注 |
| `GET /api/v1/community-notes/{targetType}/{targetRef}` | `Optional`（仅已登录调用方传 `includePending=true` 时返回待评附注） | 只读 · 公开态 `max-age=60` / 含待评 `no-store` | 获取目标作品已达成共识公开的社区附注（或登录评分者可见的待评附注） |
| `POST /api/v1/community-notes/{noteId}/rate` | `RequireActiveSession`（作者本人不可自评） | 非幂等（每人每条限评一次）· `admission.Interaction` 限流 | 对社区附注提交有用性评分并实时重算跨视角桥接共识状态 |
| `GET /api/v1/admin/community-notes` | `RequirePermission("admin.moderation.cases.review")` | 只读 · `Cache-Control: no-store` | 全局分页检索社区附注并按共识状态、目标类型与关键词过滤 |
| `PATCH /api/v1/admin/community-notes/{noteId}` | `RequirePermission("admin.moderation.cases.review")` | 幂等 · `admission.Guarded` 限流 | 管理员强制覆盖社区附注发布状态并记录审计日志 |

## 能力详解与调用示例

### 四档敏感词规则库与变体归一化干跑

- **分档语义与热生效边界**：
  每条敏感词词面去首尾空白后为 `1–128` 个 Unicode 字符，`tier` 固定取四档之一：
  1. `reject`：发布请求直接拦截拒绝；
  2. `mask`：允许发布，但按 `replacement`（为空时默认 `***`）脱敏替换命中片段；
  3. `post_then_review`：允许先发后审，自动压入审核跟进链路；
  4. `silent_queue`：前端无感放行，后台静默进审。
- **批量导入与干跑预演**：
  `POST /api/v1/admin/moderation/sensitive-words/import`（或向 `POST /api/v1/admin/moderation/sensitive-words` 传入非空 `items` 数组）单次最多接收 `500` 条规则，持久化后通过 `contentfilter.reloader@1` 与 `realtime.broker@1` 广播跨副本原子热重载。上线新词前可调用 `POST /api/v1/admin/moderation/sensitive-words/test` 验证全半角、大小写及干扰符归一化后的 `normalized`、`effectiveTier` 与 `sanitized` 结果。

请求示例（在线干跑检测）：

```http
POST /api/v1/admin/moderation/sensitive-words/test HTTP/1.1
Content-Type: application/json
Authorization: Bearer <admin-session-token>

{
  "text": "加薇信 ＶＸ_8899 领福利"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "original": "加薇信 ＶＸ_8899 领福利",
    "normalized": "加薇信vx8899领福利",
    "effectiveTier": "post_then_review",
    "sanitized": "加薇信 ＶＸ_8899 领福利",
    "matchedWords": ["薇信"],
    "categories": ["spam"]
  }
}
```

### 全场景举报归并、独占租约审核与事后质检抽样

- **举报快照冻结与自动提级**：
  1. 用户调用 `POST /api/v1/reports` 提交 `targetType`、`targetId`、`reasonCategory`（`illegal` / `violence` 初始权重 `40`；`pornography` / `hate_speech` / `privacy` 为 `30`；`harassment` / `misinformation` / `impersonation` 为 `20`；其余 `spam` / `copyright` / `other` 为 `10`）、`description`（不超过 `1000` 字符）及最多 `8` 个 `evidenceKeys`。
  2. 引擎先校验举报人的 `report` 能力未被限制，再通过 `moderation.targets@1` 抓取目标在被举报瞬间的不可变快照（`snapshot`），即使原作者事后删改正文也不会篡改证据。
  3. 针对同一 `(targetType, targetId)` 的未结案举报自动归并到同一 `caseId`（同一举报人在工单未结案前不可重复举报）；当独立举报人数达到 `escalationThreshold`（默认 `5`）时，工单自动标记 `escalated: true` 并追加优先级权重。
- **独占租约与裁决时序**：
  1. 审核员先调用 `POST /api/v1/admin/moderation/cases/{caseId}/claim` 锁定工单（状态转为 `in_review`，租约默认 `15` 分钟，由 `caseLeaseMinutes` 控制）；放弃处理时调用 `.../release` 退回队列。
  2. 调用 `POST /api/v1/admin/moderation/cases/{caseId}/resolve` 传入 `decision`（`dismiss`、`remove_content`、`restrict_capability` 或 `deduct_credit`）：
     - `remove_content` 会回调目标业务叶注册的 `Remove` 钩子下架原内容；
     - `restrict_capability` 须同时指定有效 `capability`（`durationSeconds > 0` 为限时，`0` 为永久）；
     - `deduct_credit` 须传入非零扣分值 `creditDelta`（传正负整数均按扣分幅度规范化为负向流水）。
  3. 非 `dismiss` 裁决自动追加不可变 `ModerationAction`、生成带申诉截止时间（默认 `14` 天）的正式 `PenaltyNotice`，并向被处罚人与举报人投递系统通知；批量裁决 `POST /api/v1/admin/moderation/cases/batch-resolve` 单批上限由 `batchResolveMaxItems`（默认 `50`，硬上限 `200`）约束。
- **质检抽样闭环**：
  拥有 `admin.moderation.qa.manage` 权限的质检员调用 `POST /api/v1/admin/moderation/qa-samples/draw`（请求体可选，支持按 `reviewerAccountId`、`rate`、`limit <= 100` 抽样），再通过 `POST /api/v1/admin/moderation/qa-samples/{sampleId}/review` 判定 `accurate` 或 `overturned`，实时累计审核员 `accuracyRate`。

请求示例（裁决下架并限制评论能力 24 小时、扣减 10 信用分）：

```http
POST /api/v1/admin/moderation/cases/0194a1c0-3b10-7000-9a00-112233445566/resolve HTTP/1.1
Content-Type: application/json
Authorization: Bearer <reviewer-token>

{
  "decision": "remove_content",
  "reason": "发布恶意引战与人身攻击评论",
  "violationClause": "community.conduct.section_2_1",
  "capability": "comment",
  "durationSeconds": 86400,
  "creditDelta": -10
}
```

### 八类细粒度能力限制、信用分恢复与证据申诉回滚

- **单项能力隔离**：
  路径与载荷中的 `capability` 枚举固定为 `danmaku`、`profile_edit`、`dm`、`comment`、`post`、`recommend_demote`、`upload`、`report`。管理端接口 `/api/v1/admin/users/{uid}/capability-restrictions` 按公开正整数 `uid` 寻址目标账号：限制 `comment` 仅阻断发表评论，不影响观看、改资料或提交申诉；限制 `recommend_demote` 通过 `moderation.demotion@1` 供推荐流消费降权。
- **信用分等级与清洁期自动回血**：
  初始信用分默认 `100`（区间 `[0, 100]`，`>= 90` 为 `excellent`、`70–89` 为 `good`、`40–69` 为 `warning`、`< 40` 为 `restricted`）。当账号无任何生效中的能力限制、且距最近一次受罚或恢复已满 `creditRecoveryDays`（默认 `30` 天）时，调用 `GET /api/v1/me/credit-score` 会按经过的完整清洁周期自动结算 `creditRecoveryPoints`（默认每周期 `+5` 分）并写入 `refType: "clean_recovery"` 账本流水。
- **处罚申诉与一键回滚**：
  用户从 `GET /api/v1/me/penalties` 获取 `penaltyId` 与 `appealDeadline`（毫秒时间戳），在截止前调用 `POST /api/v1/me/appeals` 提交 `statement`（`1–2000` 字符）与最多 `8` 个 `evidenceAssetKeys`。管理员通过 `POST /api/v1/admin/appeals/{appealId}/resolve` 传入 `{"decision": "approve"}` 后，引擎在同一流程内将罚单标为 `overturned`、按原扣分额反向补回信用分、解除关联单项能力限制，并调用 `moderation.targets@1` 的 `Restore` 钩子恢复原内容。

### 风纪委员会众包裁决、社区附注桥接共识与月度透明度报告

- **风纪委员会（Discipline Jury）**：
  1. **准入门槛**：信用分 `>= juryMinCreditScore`（默认 `90`）、当前无生效中的能力限制与生效罚单、且委员状态非 `suspended` 的活跃账号，调用 `POST /api/v1/jury/apply` 即可激活委员身份。
  2. **双向匿名洗白与利益回避**：管理员通过 `POST /api/v1/admin/jury/cases` 移交争议案件时，`ScrubJuryText` 自动抹除正文与上下文中的作者 `accountId`、`uid`、邮箱、`@提及` 与个人空间链接；委员调用 `GET /api/v1/jury/cases/next` 抽取待审案件（队列为空时返回 `"data": null`），系统自动剔除本人创作、本人举报及本人已投票案件。
  3. **法定人数与绝对多数结算**：委员调用 `POST /api/v1/jury/cases/{juryCaseId}/vote` 投出 `violation`、`no_violation` 或 `abstain`（附可选 `reasonTag <= 128` 字符）。当总票数达到 `juryQuorum`（默认 `9` 票）且有效决断票中某一方占比 `>= juryConsensusRatio`（默认 `0.67`）时，案件自动结算为 `violation`（自动联动下架目标内容并结案原工单）或 `no_violation`；若总票数达到 `2 * juryQuorum` 仍未达成绝对多数，则以 `inconclusive` 封存结案。
- **社区附注（Community Notes）跨视角桥接共识**：
  登录用户调用 `POST /api/v1/community-notes` 提交 `10–2000` 字符的 `summary`、`classification`（`misleading_or_missing_context` 或 `not_misleading`）及 `1–10` 条合法 `http`/`https` 引用链接 `sources`，初始状态为 `needs_more_ratings`。其他用户通过 `GET /api/v1/community-notes/{targetType}/{targetRef}?includePending=true` 拉取待评附注并调用 `POST /api/v1/community-notes/{noteId}/rate` 评价 `helpful`、`somewhat_helpful` 或 `not_helpful`。仅当评分人数达到 `noteMinRaters`（默认 `5`）、总体有用率 `>= noteMinHelpfulRatio`（默认 `0.70`）且历史观点分群 A 与分群 B 各自有用率均 `>= noteMinClusterHelpfulRatio`（默认 `0.60`）时，附注才晋升为 `helpful` 并对匿名访客公开展示。
- **月度治理透明度报告**：
  `GET /api/v1/governance/transparency/{month}`（如 `2026-11`）无需登录，汇总返回当月举报总量、结案与驳回分布、各能力限制签发量、风纪委员会结案统计、申诉翻案率及社区附注发布数，响应不含任何用户标识字段并携带 `Cache-Control: public, max-age=300`。

## 错误示范与排障

### 未抢占或他人在途持有租约时强行裁决工单

- **错误写法**：审核员 B 未先调用 `claim`，或工单正处于审核员 A 未过期的独占租约期内，直接调用 `POST /api/v1/admin/moderation/cases/{caseId}/resolve`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "moderation.lease_conflict",
      "message": "This moderation case is currently claimed by another reviewer.",
      "requestId": "7b19e4a20d814c5aa91e3301f8a2b711"
    }
  }
  ```
- **原因与正确写法**：工单处于他人有效租约期内（`leasedBy != caller && leaseExpiresAt > now`）时拒绝越权裁决。审核工作台应先调用 `POST /api/v1/admin/moderation/cases/{caseId}/claim` 获取租约；若收到 `409 moderation.lease_conflict`，应刷新列表领取其他 `open` 工单，等待原租约释放或超时后再试。

### 社区附注缺少可解析的 `http`/`https` 来源链接或作者尝试自评

- **错误写法**：
  1. 创建社区附注时 `sources` 传空数组、纯文本出处名称（如 `"官方公告"`）或无主机名的相对路径；
  2. 附注作者本人调用 `POST /api/v1/community-notes/{noteId}/rate` 为自己的附注刷 `helpful`。
- **错误响应（`422 Unprocessable Entity` / `403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "moderation.cannot_rate_own_note",
      "message": "You cannot rate your own community note.",
      "requestId": "3d84a912c0f54e129b771a098c541200"
    }
  }
  ```
- **原因与正确写法**：`CreateCommunityNote` 强制要求 `1–10` 条经 URL 解析具备 `http` 或 `https` 协议及非空主机名的外部或站内完整链接（每条 `<= 2048` 字节），摘要长度须在 `10–2000` 字符之间；评分接口会核对 `note.AuthorAccountID == caller.AccountID`，客户端应对作者本人隐藏评分按钮。

### 超过申诉有效期或用非整数主键调用管理端用户限制接口

- **错误写法**：
  1. 罚单的 `appealDeadline` 已过仍提交 `POST /api/v1/me/appeals`，或对同一 `penaltyId` 重复提交第二次申诉；
  2. 调用 `PUT /api/v1/admin/users/{uid}/capability-restrictions` 时在 `{uid}` 路径段传入内部 UUID `accountId` 字符串而非公开整数 `uid`。
- **错误响应（`422 Unprocessable Entity` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "moderation.appeal_expired",
      "message": "The appeal window for this penalty notice has expired.",
      "requestId": "5a90e1c4b2334890a4129c01e7f3a118"
    }
  }
  ```
- **原因与正确写法**：前端展示罚单详情时应对比当前时间与 `appealDeadline`、以及是否已有关联申诉记录；逾期或已存在申诉（返回 `409 moderation.duplicate_appeal`）时置灰申诉入口。管理端 `/api/v1/admin/users/{uid}/...` 路径统一使用正整数公开 `uid`，由服务端通过 `accounts.directory@1` 解析对应账户。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `moderation.invalid_input` | `422` | 枚举值非法（如未知 `tier`/`decision`/`capability`/`reasonCategory`/`verdict`）、必填项缺失、字数越界、引用 URL 无效或 `{uid}` 非正整数 | 校验表单枚举与字符上限并提示用户修正输入 |
| `moderation.invalid_month` | `422` | 透明度报告路径 `{month}` 不符合 `YYYY-MM`（`20xx-01` 至 `20xx-12`）格式 | 使用标准四位年份与两位月份格式重新请求 |
| `moderation.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或分页参数格式非法 | 重置为默认分页 `page=1&pageSize=20` |
| `moderation.limit_exceeded` | `422` | 敏感词单次批量导入超过 `500` 条，或工单批量裁决数量超过 `batchResolveMaxItems` | 按批次上限切分请求数组后分批提交 |
| `moderation.appeal_expired` | `422` | 当前时间已超过处罚通知书的 `appealDeadline` 截止时间 | 在界面标识已过申诉期并禁用提交按钮 |
| `moderation.forbidden` | `403` | 尝试对不属于当前登录账号的 `penaltyId` 提交申诉或执行越权治理操作 | 提示无权操作并刷新当前账号罚单列表 |
| `moderation.capability_denied` | `403` | 当前账号的 `report` 等对应单项能力正处于生效限制期内 | 引导用户前往 `/api/v1/me/restrictions` 查看限制原因与解封时间 |
| `moderation.jury_ineligible` | `403` | 账号信用分低于 `juryMinCreditScore`、存在生效处罚/能力限制、已被暂停委员资格或尚未申请加入风纪委员会 | 调用 `GET /api/v1/me/jury/status` 展示具体不满足条件项 |
| `moderation.jury_self_judge` | `403` | 风纪委员尝试对本人发布的内容或本人参与举报的案件投票 | 自动跳过该案件并重新请求 `GET /api/v1/jury/cases/next` |
| `moderation.cannot_rate_own_note` | `403` | 社区附注作者本人尝试对自己的附注提交评分 | 对作者本人隐藏有用性评分控件 |
| `moderation.not_found` | `404` | 指定的 `wordId`、`caseId`、`sampleId`、`penaltyId`、`appealId`、`juryCaseId`、`noteId` 或待解除的能力限制不存在 | 提示目标记录不存在或已移除并刷新列表 |
| `moderation.target_not_found` | `404` | 举报的目标内容（如视频、评论、弹幕、动态）在对应业务域中不存在 | 提示目标内容已被删除或不存在 |
| `moderation.user_not_found` | `404` | 管理端路径参数 `{uid}` 在账号目录中查无此用户 | 核对目标用户公开 `uid` 是否正确 |
| `moderation.lease_conflict` | `409` | 工单正被其他审核员持有未过期的独占租约，或尝试释放非本人持有的租约 | 刷新工单列表改领其他待审工单 |
| `moderation.duplicate_report` | `409` | 同一举报人在目标关联的审核工单结案前重复举报同一目标 | 提示举报已受理跟进中，引导至 `/api/v1/me/reports` 查看进度 |
| `moderation.duplicate_word` | `409` | 新增或改名后的敏感词词面与现有规则重复 | 改为编辑既有词条或使用批量导入更新接口 |
| `moderation.duplicate_appeal` | `409` | 同一张 `penaltyId` 处罚通知书已提交过申诉 | 引导用户前往 `/api/v1/me/appeals` 查看既有申诉状态 |
| `moderation.already_voted` | `409` | 当前风纪委员已对该 `juryCaseId` 投过票 | 刷新并拉取下一笔待审风纪案件 |
| `moderation.already_rated` | `409` | 当前用户已对该 `noteId` 社区附注提交过评分 | 提示已完成评价并刷新附注共识状态 |
| `moderation.invalid_state` | `409` | 对已结案工单再次裁决、对已复核质检样本重复提交、对非 `active` 罚单申诉、对已审结申诉重复审批或对已结算风纪案件投票 | 刷新资源最新状态，避免重复提交终态操作 |
| `moderation.conflict` | `409` | 并发更新导致资源版本或唯一性状态冲突 | 重新拉取最新资源状态后按需重试 |
| `moderation.self_action_forbidden` | `409` | `accounts.preventSelfLockout` 开启时管理员对当前登录本人施加能力限制或扣减信用分 | 禁用对本人的能力限制与扣分处罚按钮 |
| `moderation.privilege_hierarchy_denied` | `403` | `accounts.enforcePrivilegeHierarchy` 开启时，非 `super_admin` 越级限制或扣减高阶管理员信用分 | 提示当前账号层级不足 |
| `moderation.admin_role_unassign_required` | `409` | `accounts.adminTargetActionPolicy` 为 `require_role_unassign` 时对仍持有管理角色的目标直接施加能力限制或扣减信用分 | 引导先在 RBAC 卸除目标管理角色 |
| `moderation.rate_limited` | `429` | 写请求触发账号级 `Guarded` 或 `Interaction` 频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数倒计时退避重试 |
| `moderation.service_unavailable` | `503` | 存储层或账号目录等下游依赖暂时不可用 | 保留用户当前输入并提示稍后重试 |
