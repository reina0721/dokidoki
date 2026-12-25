# 社区共创：投票、红蓝辩论、表单报名与二创接力（`domains.cocreate`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载图文单选/多选投票、红蓝立场 PK 辩论场、结构化问卷与零超卖活动报名表（含重任务异步 CSV 导出与公式注入清洗），以及基于物化路径 O(1) 判环的社区接力与二创父子血缘图谱。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/polls/image-upload-sessions` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 签发投票选项配图直传凭证（`purpose = "poll-image"`） |
| `POST /api/v1/polls` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 创建单选或多选图文投票（支持匿名与投前隐藏票数） |
| `GET /api/v1/polls` | `Optional` | 只读 | 分页列出投票列表，支持 `status` 与 `creatorUid` 过滤 |
| `GET /api/v1/polls/{pollId}` | `Optional` | 只读 | 获取投票详情，按 `hideResultsBeforeVote` 规则自动脱敏或展示票数 |
| `POST /api/v1/polls/{pollId}/vote` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单账号单投票唯一 · `admission.Interaction` 限流 | 在单事务内落盘唯一选票并原子累加所选选项票数与投票人数 |
| `POST /api/v1/polls/{pollId}/close` | `RequireActiveSession`（仅创建者或管理员；Cookie 写校验 `Origin`） | 状态推进 · 写审计 | 提前结束投票并公开最终统计结果 |
| `GET /api/v1/polls/{pollId}/voters` | `Optional` | 只读 | 分页读取公开投票的投票人名单；匿名投票固定返回 `403 cocreate.poll_anonymous` |
| `POST /api/v1/debates` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 创建红蓝双方立场 PK 辩论场 |
| `GET /api/v1/debates` | `Optional` | 只读 | 分页列出红蓝辩论列表，支持 `status` 过滤 |
| `GET /api/v1/debates/{debateId}` | `Optional` | 只读 | 获取辩论双方票数、占比、结算结果及当前账号已选阵营 |
| `POST /api/v1/debates/{debateId}/settle` | `RequireActiveSession`（仅创建者或管理员；Cookie 写校验 `Origin`） | 单次结算 · 写审计 | 结束并结算辩论胜方（`red` / `blue` / `draw`），并广播实时比分帧 |
| `PUT /api/v1/debates/{debateId}/stance` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 同立场幂等 · 切立场受冷却保护 | 选择或切换红蓝阵营，单事务原子对调计数并广播实时比分帧 |
| `GET /api/v1/debates/{debateId}/comments` | `Optional` | 只读 | 按 `?stance=red|blue` 阵营池分页浏览辩论短评 |
| `POST /api/v1/debates/{debateId}/comments` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 向当前已选阵营短评池发表短评 |
| `GET /api/v1/debates/{debateId}/danmaku` | `Optional` | 只读 | 按 `?stance=red|blue` 与 `?limit` 拉取辩论弹幕池 |
| `POST /api/v1/debates/{debateId}/danmaku` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 发送阵营弹幕并通过 `realtime.publish@1` 广播至 `room:debate_<debateId>` |
| `POST /api/v1/forms` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 创建结构化问卷（`questionnaire`）或限额活动报名表（`event_registration`） |
| `GET /api/v1/forms` | `Optional` | 只读 | 分页列出表单列表，支持 `kind`、`status`、`ownerUid` 过滤 |
| `GET /api/v1/forms/{formId}` | `Optional` | 只读 | 获取表单题目结构、剩余名额与当前账号有效提交记录 |
| `PATCH /api/v1/forms/{formId}` | `RequireActiveSession`（仅表单拥有者或管理员；Cookie 写校验 `Origin`） | 幂等 | 局部更新表单标题、描述、开放时间窗、上限名额或题目列表 |
| `POST /api/v1/forms/{formId}/close` | `RequireActiveSession`（仅表单拥有者或管理员；Cookie 写校验 `Origin`） | 状态推进 · 写审计 | 手动关闭表单并停止接收新提交或取消操作 |
| `POST /api/v1/forms/{formId}/submissions` | `RequireActiveSession`（Cookie 写校验 `Origin`） | `onePerUser` 或报名表单人唯一 · `admission.Interaction` 限流 | 严格校验 7 类题型答案并在单事务内条件扣减名额后落盘提交 |
| `GET /api/v1/forms/{formId}/submissions` | `RequireSession`（仅表单拥有者或管理员） | 只读 · `Cache-Control: no-store` | 分页查看表单已提交或已取消的答卷明细 |
| `DELETE /api/v1/forms/{formId}/my-submission` | `RequireSession`（Cookie 写校验 `Origin`） | 状态推进 · `admission.Interaction` 限流 | 活动开放期内取消本人有效报名并原子归还名额 |
| `POST /api/v1/forms/{formId}/exports` | `RequireActiveSession`（仅表单拥有者；Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 向 `QueueHeavy` 入队异步 CSV 导出任务 `cocreate.export-form-csv` |
| `GET /api/v1/forms/{formId}/exports/{exportId}` | `RequireSession`（仅表单拥有者） | 只读 · `Cache-Control: no-store` | 查询导出任务状态；完成后签发限时 `PresignGet` 附件下载链接 |
| `POST /api/v1/remixes` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单作品单父节点 · `admission.Interaction` 限流 | 建立子作品到父作品的接力/二创关联并执行 O(1) 判环 |
| `DELETE /api/v1/remixes/{workKind}/{workId}` | `RequireSession`（仅关联作者或版主/管理员；Cookie 写校验 `Origin`） | 幂等移除 · 写审计 | 解除作品父子关联并同步扣减父节点 `childCount` |
| `GET /api/v1/remixes/{workKind}/{workId}/lineage` | `Optional` | 只读 | 获取祖先链、当前节点与直属子节点列表，默认经 `content.embed-lookup@1` 水合作品卡片 |
| `GET /api/v1/remixes/{workKind}/{workId}/tree` | `Optional` | 只读 | 按 `maxDepth` 与 `maxNodes` 上限执行有界 BFS 返回二创子树 |
| `GET /api/v1/admin/cocreate/polls` | `RequirePermission`（`admin.moderation.cases.review`） | 只读 · `no-store` | 管理端按状态、创建者与关键词检索全量投票 |
| `DELETE /api/v1/admin/cocreate/polls/{pollId}` | `RequirePermission`（`admin.moderation.cases.review`） | 非幂等 · 写审计 | 管理端强制删除违规投票并清理关联选票与选项图片引用 |
| `GET /api/v1/admin/cocreate/debates` | `RequirePermission`（`admin.moderation.cases.review`） | 只读 · `no-store` | 管理端按状态、创建者与关键词检索全量红蓝辩论 |
| `DELETE /api/v1/admin/cocreate/debates/{debateId}` | `RequirePermission`（`admin.moderation.cases.review`） | 非幂等 · 写审计 | 管理端强制删除违规辩论并清理立场、短评与弹幕 |
| `GET /api/v1/admin/cocreate/forms` | `RequirePermission`（`admin.moderation.cases.review`） | 只读 · `no-store` | 管理端按类型、状态、创建者与关键词检索全量问卷与报名表 |
| `DELETE /api/v1/admin/cocreate/forms/{formId}` | `RequirePermission`（`admin.moderation.cases.review`） | 非幂等 · 写审计 | 管理端强制删除违规表单并清理提交记录与导出任务 |

## 能力详解与调用示例

### 单选/多选图文投票与匿名/投前隐藏控制

- **图文两步直传**：创建带选项配图的投票时，先调用 `POST /api/v1/polls/image-upload-sessions` 获取 `purpose = "poll-image"` 的直传凭证并上传图片，再将返回的 `assetKey` 填入 `options[].imageKey` 提交至 `POST /api/v1/polls`；服务端经 `assets.references@1` 校验资产归属并在 `assets.uses@1` 持续登记引用。
- **一人一票与隐私隔离**：`cocreate-poll-votes` 持有 `(pollId, accountId)` 唯一索引，在单事务内同时写入选票与原子 `$inc` 所选选项计数及 `totalVoters`/`totalVotes`。当 `anonymous = true` 时，`GET /api/v1/polls/{pollId}/voters` 恒返回 `403 cocreate.poll_anonymous`；当 `hideResultsBeforeVote = true` 且投票未关闭/未到期、调用方既未投票也非创建者时，响应标记 `resultsVisible: false` 并将票数清零。

请求示例（创建带投前隐藏的多选投票）：

```http
POST /api/v1/polls HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "title": "周年庆接力主题投票",
  "selectionMode": "multiple",
  "minChoices": 1,
  "maxChoices": 2,
  "anonymous": true,
  "hideResultsBeforeVote": true,
  "options": [
    { "text": "霓虹赛博夜", "imageKey": "uploads/u1/poll-opt-1.png" },
    { "text": "夏日花火大会" },
    { "text": "复古胶片记忆" }
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "pollId": "0194b100-1000-7000-8000-000000000001",
    "creatorUid": 10042,
    "title": "周年庆接力主题投票",
    "selectionMode": "multiple",
    "minChoices": 1,
    "maxChoices": 2,
    "options": [
      { "optionId": "opt_1", "text": "霓虹赛博夜", "imageKey": "uploads/u1/poll-opt-1.png", "voteCount": 0 },
      { "optionId": "opt_2", "text": "夏日花火大会", "voteCount": 0 },
      { "optionId": "opt_3", "text": "复古胶片记忆", "voteCount": 0 }
    ],
    "anonymous": true,
    "hideResultsBeforeVote": true,
    "resultsVisible": true,
    "totalVoters": 0,
    "totalVotes": 0,
    "status": "open",
    "createdAt": 1765110000000,
    "updatedAt": 1765110000000
  }
}
```

### 红蓝立场 PK 辩论场与实时弹幕广播

- **阵营选择与冷却保护**：用户须先调用 `PUT /api/v1/debates/{debateId}/stance` 选定 `red` 或 `blue` 方可在对应阵营发表短评或弹幕。重复提交相同阵营为幂等无副作用操作；切换阵营在单事务内原子对调 `redCount`/`blueCount`，并受动态配置 `debateSwitchCooldownMinutes`（默认 60 分钟）冷却限制。
- **实时房间事件**：选边、切换、结算与发弹幕成功后，通过可选 `realtime.publish@1` 向房间键 `room:debate_<debateId>` 推送 `debate.stance_score` 与 `debate.danmaku` 帧。

### 结构化问卷、零超卖活动报名与异步 CSV 导出

- **7 类强类型题目校验**：`single_choice`、`multi_choice`、`text`、`number`、`date`（`YYYY-MM-DD`）、`rating`（整数评分）与 `file`（合法对象存储键）。任意缺失必填项、未知 `questionId` 或值越界均返回 `422 cocreate.form_invalid_answers` 与逐字段 `details`。
- **条件更新防超卖**：当 `maxQuota > 0` 时，提交在单事务内以 `FindOneAndUpdate({formId, status: "open", registeredCount: {$lt: maxQuota}}, {$inc: {registeredCount: 1, submissionCount: 1}})` 原子占位，并发满额严格返回 `409 cocreate.quota_exhausted`；同时由部分唯一索引 `(formId, accountId)`（条件 `status = "submitted"` 且 `enforceOnePerUser = true`）杜绝一人多占。活动开放期间调用 `DELETE /api/v1/forms/{formId}/my-submission` 可原子取消报名并归还名额。
- **重任务异步 CSV 导出**：仅表单拥有者可调用 `POST /api/v1/forms/{formId}/exports` 入队 `cocreate.export-form-csv`（`QueueHeavy`）。后台工作单元 `domains.cocreate.export-worker` 输出带 UTF-8 BOM 的 RFC 4180 CSV，并对所有以 `=`、`+`、`-`、`@`、`\t`、`\r` 开头的单元格前置 `'` 防止表格公式注入，上传至 `form-exports/<owner>/<exportId>.csv` 后通过 `GET /api/v1/forms/{formId}/exports/{exportId}` 返回限时 `PresignGet` 附件下载链接（`Content-Disposition: attachment; filename="form-<id>.csv"`，`Cache-Control: no-store`）。

### 社区接力与父子二创血缘图谱

- **物化路径 O(1) 判环**：`cocreate-remix-nodes` 唯一索引 `(workKind, workId)` 持久化根引用、父引用及祖先路径数组 `ancestors: ["kind:id", ...]`。关联前先校验自指或父节点 `ancestors` 是否已包含子节点，O(1) 拒绝成环（`409 cocreate.remix_cycle`），并强制 `depth <= maxRemixDepth`（默认 16）。
- **血缘与子树水合**：`GET /api/v1/remixes/{workKind}/{workId}/lineage` 返回完整祖先链、当前节点与直属子节点；`GET /api/v1/remixes/{workKind}/{workId}/tree` 按 `maxDepth` 与 `maxNodes` 执行有界 BFS 并标记 `truncated`。两者默认通过可选 `content.embed-lookup@1` 批量水合各节点的 `workCard`。

### 动态运行配置（`runtimecfg` 命名空间 `cocreate`）

| 配置键 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `enabled` | `bool` | `true` | 共创写入总开关，关闭时写操作返回 `503 cocreate.disabled` |
| `maxPollOptions` | `int` | `20` | 单投票选项数上限（2..50） |
| `maxPollDurationDays` | `int` | `90` | 投票最长持续天数（1..365） |
| `maxDebateCommentRunes` | `int` | `500` | 辩论短评最大字符数（20..4000） |
| `debateSwitchCooldownMinutes` | `int` | `60` | 辩论切换阵营冷却分钟数（0..10080） |
| `maxFormQuestions` | `int` | `50` | 单表单最大题目数（1..200） |
| `maxFormExportRows` | `int` | `50000` | 单次 CSV 导出最大行数（100..200000） |
| `csvExportTTLSeconds` | `int` | `900` | CSV 下载预签名 URL 有效期秒数（60..86400） |
| `maxRemixDepth` | `int` | `16` | 二创血缘图谱允许的最大深度（1..64） |

## 错误示范与排障

### 匿名投票查询投票人列表或重复投票

- **错误写法**：对 `anonymous: true` 的投票调用 `GET /api/v1/polls/{pollId}/voters`，或同一账号对同一投票第二次调用 `POST /api/v1/polls/{pollId}/vote`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "cocreate.poll_anonymous",
      "message": "Voter identities are hidden because this poll is anonymous."
    }
  }
  ```
- **原因与正确写法**：匿名投票在服务端无条件拒绝任何账号读取投票人列表；前端根据详情响应中的 `anonymous: true` 隐藏投票人明细入口，并根据 `myChoices` 禁用重复投票按钮。

### 辩论未选边发言或冷却期内切换阵营

- **错误写法**：未先调用 `PUT /api/v1/debates/{debateId}/stance` 即提交 `POST /api/v1/debates/{debateId}/comments`，或在选边后未满 `debateSwitchCooldownMinutes` 分钟即请求切换另一阵营。
- **错误响应（`409 Conflict` / `429 Too Many Requests`）**：未选边返回 `409 cocreate.debate_stance_required`；指定阵营与已选阵营不符返回 `403 cocreate.debate_stance_mismatch`；冷却期内切边返回 `429 cocreate.debate_switch_cooldown` 并附带 `Retry-After` 秒数。
- **原因与正确写法**：先完成选边并缓存 `myStance` 与 `stanceSwitchedAt`，冷却倒计时归零后再允许发起切边请求。

### 活动报名名额耗尽或题目答案类型不匹配

- **错误写法**：对 `rating` 题传入小数、漏填必填题，或在 `registeredCount == maxQuota` 时继续调用 `POST /api/v1/forms/{formId}/submissions`。
- **错误响应（`422 Unprocessable Entity` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "cocreate.quota_exhausted",
      "message": "All registration slots for this event are full."
    }
  }
  ```
- **原因与正确写法**：提交前按表单 `questions` 类型约束校验输入；收到 `422 cocreate.form_invalid_answers` 时按 `details[].field` 高亮出错题目，收到 `409 cocreate.quota_exhausted` 时刷新表单剩余名额状态。

### 构造二创血缘环路

- **错误写法**：已存在 `A -> B -> C` 后，尝试调用 `POST /api/v1/remixes` 将 `A` 的父节点指向 `C`（或将作品指向自身）。
- **错误响应（`409 Conflict`）**：返回 `409 cocreate.remix_cycle`。
- **原因与正确写法**：服务端检查目标父节点 `ancestors` 集合，检测到环路立即拒绝；客户端选择父作品时应排除当前作品自身及其后代节点。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `cocreate.disabled` | `503` | 动态配置 `cocreate.enabled = false` | 提示社区共创功能维护中 |
| `cocreate.invalid_input` | `400` / `422` | JSON 格式错误、字段缺失、枚举无效或数值越界 | 提示修正输入参数 |
| `cocreate.invalid_pagination` | `422` | `page`、`pageSize` 或 `limit` 参数非法 | 恢复合法分页范围后重试 |
| `cocreate.not_found` | `404` | 投票、辩论、表单、导出记录或血缘节点不存在 | 提示资源已删除或标识有误 |
| `cocreate.forbidden` | `403` | 非创建者/拥有者/版主越权操作 | 隐藏或禁用无权管理按钮 |
| `cocreate.conflict` | `409` | 并发写入状态冲突 | 重新拉取最新状态后重试 |
| `cocreate.rate_limited` | `429` | 触发写接口频控 | 按 `Retry-After` 退避重试 |
| `cocreate.service_unavailable` | `503` | 底层文档库或依赖服务不可用 | 稍后重试并展示降级提示 |
| `cocreate.content_blocked` | `422` | 文本内容命中内容安全拦截规则 | 提示修改敏感内容后重发 |
| `cocreate.asset_ownership_mismatch` | `403` | 投票选项引用的图片不属于当前账号 | 重新调用直传接口获取自有 `assetKey` |
| `cocreate.upload_unavailable` | `503` | `assets.purpose-upload@1` 不可用 | 稍后重试或改用纯文本选项 |
| `cocreate.poll_closed` | `409` | 投票已手动关闭或已超过 `closesAt` | 刷新投票并展示最终结果 |
| `cocreate.poll_already_voted` | `409` | 当前账号已对该投票投过票 | 刷新展示已选选项 `myChoices` |
| `cocreate.poll_anonymous` | `403` | 对匿名投票请求投票人列表 | 匿名投票不展示投票人名单 |
| `cocreate.debate_closed` | `409` | 辩论已关闭、到期或已结算 | 切换为只读浏览模式 |
| `cocreate.debate_already_settled` | `409` | 辩论已完成结算再次触发结算 | 刷新展示最终胜方结果 |
| `cocreate.debate_stance_required` | `409` | 未先选择红蓝立场即发表评论或弹幕 | 引导用户先完成红蓝选边 |
| `cocreate.debate_stance_mismatch` | `403` | 提交的 `stance` 与用户当前已选立场不一致 | 省略 `stance` 或与 `myStance` 保持一致 |
| `cocreate.debate_switch_cooldown` | `429` | 距离上次切边未满 `debateSwitchCooldownMinutes` | 按 `Retry-After` 展示倒计时 |
| `cocreate.form_closed` | `409` | 表单已关闭或已过 `closesAt`，禁止提交或取消 | 禁用提交与取消报名按钮 |
| `cocreate.form_not_open_yet` | `409` | 当前时间早于表单 `opensAt` | 展示开放倒计时 |
| `cocreate.form_already_submitted` | `409` | `onePerUser` 或报名表重复提交有效答卷 | 展示已有提交状态或提供取消入口 |
| `cocreate.form_invalid_answers` | `422` | 答卷未通过服务端题目结构校验 | 按 `details` 字段逐项定位错误 |
| `cocreate.quota_exhausted` | `409` | 活动报名人数已达到 `maxQuota` 上限 | 展示名额已满并停止提交 |
| `cocreate.remix_cycle` | `409` | 关联目标父作品将形成循环血缘闭环 | 禁止选择自身或后代作为父作品 |
| `cocreate.remix_depth_exceeded` | `422` | 关联后血缘深度超过 `maxRemixDepth` | 提示已达二创接力最大层级 |
| `cocreate.remix_already_linked` | `409` | 子作品已绑定其他父作品 | 如需更换父作品请先解除旧关联 |
