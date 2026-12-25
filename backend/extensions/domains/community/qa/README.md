# 问答社区与悬赏托管（`domains.qa`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理 DokiDoki 结构化问答发布、问题补充、定向邀请回答、硬币悬赏托管采纳与到期最大余数法按票分赏、单用户单题单答约束、不可变回答修订历史、Wilson 加权排序及低质量自动/人工折叠；所有 `{questionId}` 与 `{answerId}` 均为不可变 `UUIDv7`，邀请目标 `inviteeUid` 与筛选参数 `authorUid` 使用公开正整数 `uid`，并由 `runtimecfg` 命名空间 `qa` 控制动态阈值。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/questions/image-upload-sessions` | `RequireActiveSession`（校验上传签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` | 签发 `qa-image` 配图直传授权 |
| `POST /api/v1/questions` | `RequireActiveSession`（校验 `qa.enabled` 与悬赏配置） | 非幂等 · `admission.Guarded` | 发布问题。悬赏问题先冻结硬币，建题成功后调度到期任务 |
| `GET /api/v1/questions` | `Optional`（登录态自动过滤已拉黑作者与标签） | 只读 · `admission.Lookup` | 分页浏览问题列表，支持话题、标签、悬赏、状态、作者及排序 |
| `GET /api/v1/questions/{questionId}` | `Optional` | 只读 | 获取问题详情、净化后 HTML、补充列表、规范标签及悬赏结算记录 |
| `PATCH /api/v1/questions/{questionId}` | `RequireActiveSession`（仅提问者本人） | 幂等 | 局部编辑问题内容、话题、标签、配图或开关状态 |
| `DELETE /api/v1/questions/{questionId}` | `RequireSession`（仅提问者本人，且悬赏不可处于 `held`） | 非幂等 | 软删除无在途托管悬赏的问题 |
| `POST /api/v1/questions/{questionId}/supplements` | `RequireActiveSession`（仅提问者本人，未关闭） | 非幂等 | 追加不可变问题补充说明（GFM Markdown 渲染与 XSS 净化） |
| `POST /api/v1/questions/{questionId}/invitations` | `RequireActiveSession`（校验拉黑、隐私与单题配额） | 非幂等（同题同人返回 `409`） · `admission.Guarded` | 按 `inviteeUid` 定向邀请回答并发送站内提及通知 |
| `GET /api/v1/questions/{questionId}/invitations` | `Optional` | 只读 | 分页查询问题的定向邀请记录 |
| `POST /api/v1/questions/{questionId}/accept-answer` | `RequireActiveSession`（仅提问者本人，禁止采纳本人回答） | 非幂等（已解决返回 `409`） | 采纳有效回答、将问题置为 `resolved`、取消超时任务并全额结算悬赏 |
| `POST /api/v1/questions/{questionId}/answers` | `RequireActiveSession`（每用户每题限 1 条有效回答） | 非幂等（重复作答返回 `409`） · `admission.Guarded` | 提交回答并写入修订版本 `#1`，向提问者发送订阅通知 |
| `GET /api/v1/questions/{questionId}/answers` | `Optional` | 只读 | 分页查询回答列表，支持 `weighted`、`latest`、`votes` 排序及折叠过滤 |
| `GET /api/v1/answers/{answerId}` | `Optional` | 只读 | 获取单条有效回答详情、加权得分与当前访客投票态 |
| `PATCH /api/v1/answers/{answerId}` | `RequireActiveSession`（仅答主本人） | 非幂等（每次递增版本号） | 修订回答正文或配图，原子写入不可变历史快照 |
| `DELETE /api/v1/answers/{answerId}` | `RequireSession`（仅答主本人，已采纳不可删） | 非幂等 | 软删除未被采纳的回答并递减问题回答计数 |
| `GET /api/v1/answers/{answerId}/revisions` | `Optional` | 只读 | 按版本号倒序分页查询回答历史修订快照 |
| `PUT /api/v1/answers/{answerId}/vote` | `RequireActiveSession` | 幂等 · `admission.Guarded` | 投赞成票（`up`）或反对票（`down`），重算加权分与自动折叠态 |
| `DELETE /api/v1/answers/{answerId}/vote` | `RequireSession` | 幂等 | 撤销当前账号对回答的投票并重算加权分与自动折叠态 |
| `GET /api/v1/admin/qa/questions` | `RequirePermission` + `admin.qa.moderate` | 只读 · `no-store` | 管理端按状态（含已删除）、作者、悬赏标记与关键词 `q` 检索全量问题 |
| `DELETE /api/v1/admin/qa/questions/{questionId}` | `RequirePermission` + `admin.qa.moderate` | 非幂等 · `no-store` | 管理端强制下架违规问题并自动触发在途悬赏托管退回，记录审计日志 |
| `DELETE /api/v1/admin/qa/answers/{answerId}` | `RequirePermission` + `admin.qa.moderate` | 非幂等 · `no-store` | 管理端强制移除违规回答并记录审计日志 |
| `PUT /api/v1/admin/answers/{answerId}/collapse` | `RequirePermission` + `admin.qa.moderate` | 幂等 · `no-store` | 管理员人工折叠回答并记录审计日志（后续投票不覆盖人工折叠） |
| `DELETE /api/v1/admin/answers/{answerId}/collapse` | `RequirePermission` + `admin.qa.moderate` | 幂等 · `no-store` | 管理员解除回答折叠状态并记录审计日志 |

## 能力详解与调用示例

### 结构化提问、补充与定向邀请

- **前置条件与多步编排**：
  1. 若问题或回答包含图片，先调用 `POST /api/v1/questions/image-upload-sessions` 获取 `purpose: "qa-image"` 的直传授权，完成对象上传后再将名下 `assetKey`（最多 `16` 个）传入 `imageKeys`。
  2. 调用 `POST /api/v1/questions` 时，`title` 长度限制为 `3–200` 个字符，`bodyMarkdown` 经 `goldmark`（GFM）与 `bluemonday` 净化产出 `bodyHtml`；`topics`（最多 `5` 个）会通过可选 `topics.ensure@1` 以 `kind: "question"` 自动建联，`tagIds` 数量受 `qa.maxTagsPerQuestion`（默认 `10`）约束并经可选 `tags.resolve@1` 归一化为规范标签 ID。
  3. 列表检索 `GET /api/v1/questions` 在登录态自动读取 `blocking.content-policy@1`，屏蔽拉黑作者与拉黑标签对应的问题；传入 `tagIds` 时经 `tags.resolve@1` 自动展开同义词与子标签。
  4. `POST /api/v1/questions/{questionId}/invitations` 依次校验：禁止自我邀请、目标 `inviteeUid` 存在、双方无双向拉黑、对方 `profiles.interaction-privacy@1` 的 `allowMention` 允许当前邀请者（`everyone` / `followers` / `mutual` / `none`）、单题邀请数未超过 `qa.maxInvitationsPerQuestion`（默认 `10`），且 `(questionId, inviteeAccountId)` 唯一；成功后通过 `notifications.inbox@1` 投递提及通知。
- **`PATCH` 三态语义**：
  `PATCH /api/v1/questions/{questionId}` 省略 `topics`、`tagIds` 或 `imageKeys` 时保留原值，显式传入空数组 `[]` 时清空对应集合；`status` 仅允许在 `open` 与 `closed` 间切换，悬赏处于 `held` 时禁止关闭或删除问题。

请求示例（发布带悬赏的结构化问题）：

```http
POST /api/v1/questions HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "title": "MongoDB 8.0 副本集事务内多文档更新冲突如何优雅重试？",
  "bodyMarkdown": "在写高并发投票计数时偶尔遇到 `WriteConflict`，如何保证单叶事务幂等？",
  "topics": ["MongoDB", "Go"],
  "tagIds": [101, 205],
  "imageKeys": ["qa-image-u1001-0194a1f0.webp"],
  "bountyCoins": 100,
  "bountyTTLHours": 72
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "questionId": "0194a1f2-1122-7000-8a10-334455667788",
    "authorUid": 1001,
    "title": "MongoDB 8.0 副本集事务内多文档更新冲突如何优雅重试？",
    "bodyMarkdown": "在写高并发投票计数时偶尔遇到 `WriteConflict`，如何保证单叶事务幂等？",
    "bodyHtml": "<p>在写高并发投票计数时偶尔遇到 <code>WriteConflict</code>，如何保证单叶事务幂等？</p>\n",
    "supplements": [],
    "topics": ["MongoDB", "Go"],
    "tagIds": [101, 205],
    "imageKeys": ["qa-image-u1001-0194a1f0.webp"],
    "status": "open",
    "bountyCoins": 100,
    "bountyEscrowId": "qa-bounty-0194a1f2-1122-7000-8a10-334455667788",
    "bountyStatus": "held",
    "bountyExpiresAt": "2026-12-11T08:00:00Z",
    "bountyPayouts": [],
    "answerCount": 0,
    "viewCount": 0,
    "createdAt": "2026-12-08T08:00:00Z",
    "updatedAt": "2026-12-08T08:00:00Z"
  }
}
```

### 悬赏托管与结算

发布悬赏须启用 `qa.bountyEnabled`。金额范围由 `minBountyCoins`（默认 1）和 `maxBountyCoins`（默认 10000）控制。`bountyTTLHours` 默认取 `defaultBountyTTLHours`（168 小时），上限为 `maxBountyTTLHours`（720 小时）。

1. **冻结与建题**。服务端调用 `growth.escrow@1.Hold` 冻结提问者硬币，写入 `qa-questions` 后投递 `qa.bounty-expire`，任务去重键为 `qa:bounty-expire:<questionId>`。冻结与建题共用 2 分钟上限。写入失败时，服务端在独立的 10 秒期限内确认问题不存在并退款。写入结果不明时保留托管，等待对账。
2. **采纳与分赏**。采纳、到期任务和审核下架竞争同一条问题记录。首次写入的 `bountyDecisionKey` 和 `bountyDecisionPayouts` 固定处理方式、回答、收款人、金额与票数。后续请求继续执行原决定。未结清时仍显示 `held`。审核下架先取得处理权时全额退款，恢复问题不重新扣款。
3. **账本与展示**。采纳使用 `qa:bounty:accept:<questionId>` 全额支付给非提问者的有效回答作者。问答侧核对实际收款明细和结算时间后，在本地事务内写入 `acceptedAnswerId`、`resolved`、`settled_accepted` 与 `bountyPayouts`，更新回答置顶权重并清除待处理记录。采纳成功后取消待执行的到期任务。并发改选失败时返回 409。
4. **到期政策**。未删除、未折叠、非提问者本人且 `netVotes > 0` 的回答按净赞数比例分配。整数最大余数法以 `createdAt` 较早、`answerId` 字典序较小为同余数优先顺序。只记录正额份额，合计等于悬赏金额，状态为 `settled_auto_split`。无合格回答时，`qa.timeoutZeroEligiblePolicy` 默认为 `refund`（全额退还提问者，状态为 `refunded`），`treasury` 则结算至 `system:treasury`。
5. **周期对账**。`domains.qa.worker` 每 5 分钟执行 `qa.bounty-sweep`，重试到期、下架与已选定但未完成的结算。另按托管编号巡检创建满 15 分钟的问答账目，每轮最多 10 页、每页 100 条，进度保存在 `qa-bounty-reconciliation`。缺失问题的在押托管退回原付款人。已结清的旧账按实际收款人和金额修复展示、采纳标记与权重。旧账缺少获奖回答快照时按收款账号追溯结算时已存在的最近回答，不使用当前票数重新分配。

### 单题单答、修订历史、Wilson 加权排序与折叠

- **单用户单题单答数据库级硬约束**：
  集合 `qa-answers` 在 `(questionId, authorAccountId)` 上建立条件唯一索引（`status: "active"`），同一账号对同一问题最多持有 1 条有效回答，重复提交返回 `409 qa.answer_already_exists`。编辑回答须通过 `PATCH /api/v1/answers/{answerId}`，每次编辑原子递增 `currentRevision` 并在 `qa-answer-revisions` 写入不可变快照。
- **Wilson 加权分与自动折叠**：
  `GET /api/v1/questions/{questionId}/answers` 默认 `sort=weighted&includeCollapsed=false`：已采纳回答始终置顶，其余回答按 Wilson 下界置信度与净赞数对数加权分降序排列，高置信赞成比优先于小样本噪声票。当回答满足 `downvotes >= lowQualityMinDownvotes`（默认 `5`）且 `downvotes / (upvotes + downvotes) >= lowQualityDownvoteRatio`（默认 `0.65`）时自动置 `collapsed: true, collapseReason: "low_quality_ratio"`；若后续赞成票拉回比例则自动解除折叠，但不会覆盖管理员通过 `PUT /api/v1/admin/answers/{answerId}/collapse` 施加的人工折叠。

## 错误示范与排障

### 同一用户对同一问题重复发布回答

- **错误写法**：
  ```http
  POST /api/v1/questions/0194a1f2-1122-7000-8a10-334455667788/answers HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>

  {
    "bodyMarkdown": "我再补发一条新的回答。"
  }
  ```
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "qa.answer_already_exists",
      "message": "You have already posted an active answer to this question."
    }
  }
  ```
- **原因与正确写法**：`qa-answers` 的条件唯一索引限制每个账号在每道问题下只能有一条 `active` 回答。补充或更正观点应调用 `PATCH /api/v1/answers/{answerId}` 并附带 `changeSummary` 生成新修订版本。

### 删除仍有悬赏托管在途的问题

- **错误写法**：
  ```http
  DELETE /api/v1/questions/0194a1f2-1122-7000-8a10-334455667788 HTTP/1.1
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>
  ```
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "qa.question_has_held_bounty",
      "message": "A question with an active held bounty cannot be deleted or closed."
    }
  }
  ```
- **原因与正确写法**：当 `bountyStatus` 为 `held` 时，资金正处于托管锁定态，禁止通过删题或关题绕过结算。须先通过 `POST /api/v1/questions/{questionId}/accept-answer` 采纳回答，或等待到期自动结算/退回后再执行删除。

### 提问者采纳自己的回答

- **错误写法**：
  ```http
  POST /api/v1/questions/0194a1f2-1122-7000-8a10-334455667788/accept-answer HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>

  {
    "answerId": "<author-own-answer-id>"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "qa.cannot_accept_own_answer",
      "message": "You cannot accept your own answer."
    }
  }
  ```
- **原因与正确写法**：为防止自问自答套利悬赏，采纳接口禁止指定作者与提问者相同的回答；提问者补充自身解决方案应使用 `POST /api/v1/questions/{questionId}/supplements`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `qa.already_resolved` | `409` | 问题已有采纳回答，重复调用采纳接口 | 刷新问题详情并展示已采纳回答 |
| `qa.answer_already_exists` | `409` | 当前用户在同题下已有 `active` 回答 | 引导用户改为编辑既有回答（`PATCH /api/v1/answers/{answerId}`） |
| `qa.answer_not_found` | `404` | 回答不存在、已删除或不属于该问题 | 提示回答不可用并刷新回答列表 |
| `qa.asset_ownership_mismatch` | `403` | `imageKeys` 包含非本人上传的 `qa-image` 资产键 | 重新调用上传会话接口上传自有图片 |
| `qa.bounty_already_settled` | `409` | 并发采纳时悬赏已被超时任务结算或退回 | 刷新问题详情查看最终 `bountyStatus` 与 `bountyPayouts` |
| `qa.bounty_disabled` | `403` | 动态配置命名空间 `qa` 的 `bountyEnabled` 开关为 `false` 时提交悬赏 | 隐藏悬赏表单项或以 `bountyCoins: 0` 发布普通问题 |
| `qa.cannot_accept_own_answer` | `422` | 提问者尝试采纳自己发布的回答 | 仅对其他用户的有效回答展示“采纳”操作 |
| `qa.cannot_delete_accepted` | `409` | 答主尝试删除已被采纳的回答 | 禁用已采纳回答的删除按钮，仅允许编辑修订 |
| `qa.cannot_invite_self` | `422` | 邀请目标 `inviteeUid` 为当前登录用户本人 | 校验并禁止在邀请选择器中选择本人 |
| `qa.conflict` | `409` | 并发修订版本号冲突或主键冲突 | 重新拉取最新实体后重试提交 |
| `qa.content_blocked` | `422` | 标题、正文、补充、邀请附言或回答命中敏感词拒绝策略 | 提示用户修改违规内容后重新提交 |
| `qa.escrow_unavailable` | `503` | `growth.escrow@1` 未装配或暂不可用 | 提示悬赏托管暂不可用并引导稍后重试 |
| `qa.feature_disabled` | `403` | 动态配置命名空间 `qa` 的 `enabled` 开关关闭问答写入 | 切换为只读浏览态并提示维护公告 |
| `qa.forbidden` | `403` | 非提问者/答主本人操作，或缺少 `admin.qa.moderate` 权限 | 隐藏无权操作入口或引导联系管理员 |
| `qa.insufficient_coins` | `409` | 提问者硬币余额低于 `bountyCoins` | 提示余额不足并引导调整悬赏额 |
| `qa.invalid_bounty` | `422` | `bountyCoins` 或 `bountyTTLHours` 越界，或无悬赏时传了 TTL | 按区间校验悬赏硬币额与有效小时数 |
| `qa.invalid_input` | `422` | 标题、正文、话题、图片键、投票枚举、折叠原因或附言非法 | 按字段长度与格式限制高亮表单校验提示 |
| `qa.invalid_pagination` | `422` | `page`、`pageSize`、`sort`、`status`、`bountyOnly`、`authorUid`、`tagIds` 或 `includeCollapsed` 非法 | 修正查询参数并在合法枚举与页码范围内重发 |
| `qa.invitation_already_exists` | `409` | 该用户已被邀请回答同一问题 | 标记“已邀请”状态避免重复提交 |
| `qa.invitation_blocked` | `403` | 邀请者与被邀请者之间存在单向或双向拉黑关系 | 提示无法邀请该用户 |
| `qa.invitation_limit_reached` | `409` | 问题定向邀请总数已达命名空间 `qa` 的 `maxInvitationsPerQuestion` 上限 | 禁用继续邀请入口并提示已达上限 |
| `qa.invitation_privacy_denied` | `403` | 被邀请者的 `allowMention` 隐私设置拒绝当前邀请者 | 提示对方隐私设置限制邀请 |
| `qa.invitee_not_found` | `404` | 目标 `inviteeUid` 对应账号不存在 | 核对目标用户 UID 后重试 |
| `qa.origin_denied` | `403` | 上传签名请求 `Origin` 未通过校验 | 确认前端在受信任站点域名下发起请求 |
| `qa.question_closed` | `409` | 问题已关闭或删除，禁止补充、邀请、采纳或新增回答 | 刷新问题态并关闭交互写入入口 |
| `qa.question_has_held_bounty` | `409` | 问题存在 `held` 状态悬赏时尝试删除或关闭 | 等待悬赏采纳结算或超时退回后再操作 |
| `qa.question_not_found` | `404` | 问题不存在或已被软删除 | 提示问题不存在并返回问答列表 |
| `qa.rate_limited` | `429` | 触发限流准入控制（附带 `Retry-After` 秒数） | 按 `Retry-After` 倒计时退避重试 |
| `qa.service_unavailable` | `503` | 数据库或依赖服务暂时不可用 | 展示暂时不可用提示并提供退避重试 |
| `qa.too_many_tags` | `422` | 传入 `tagIds` 数量超过命名空间 `qa` 的 `maxTagsPerQuestion` 上限 | 限制标签选择器最大勾选数量 |
| `qa.upload_unavailable` | `503` | `assets.purpose-upload@1` 直传签名服务暂不可用 | 提示图片上传服务暂不可用，可先提交纯文本 |
