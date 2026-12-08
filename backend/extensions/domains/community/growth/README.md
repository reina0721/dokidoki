# 社区成长与创作者粉丝激励（`domains.growth`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 账号经验值（EXP）与 `LV0–LV6` 等级体系、转正及分区准入限时答题引擎、每日签到/连签里程碑/补签卡与新手及日常任务中心、统一非现金复式记账虚拟硬币账本与原子托管账簿、创作者专属粉丝团与全站佩戴粉丝勋章（`1–30` 级亲密度与不活跃衰减）以及个人年度社区足迹报告，向全站输出等级准入守卫（`sessionguard.level-guard@1`）与跨叶窄端口（`growth.exp@1`、`growth.coins@1`、`growth.escrow@1`、`growth.fan-medals@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/growth` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号总经验、`LV0–LV6` 等级、正式会员标记、已解锁分区、连签天数、补签卡余量及今日各动作经验进度 |
| `GET /api/v1/me/growth/exp-ledger` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号不可变经验值流水，支持按 `action` 筛选 |
| `GET /api/v1/users/{uid}/level` | `Optional` | 只读 | 按公开正整数 `uid` 查询用户等级徽章、正式会员状态、解锁分区与当前佩戴的粉丝勋章 |
| `POST /api/v1/admin/users/{uid}/exp/adjust` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 · 写审计 | 管理端人工增减指定 `uid` 经验值（单次 `[-1000000, 1000000]` 且非 0）并重算等级 |
| `POST /api/v1/quizzes/sessions` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 按类别（`formal_member` 或分区 `slug`）随机抽题创建限时答题会话（下发题目不含正确答案） |
| `POST /api/v1/quizzes/sessions/{sessionId}/submit` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单次 CAS 核销 · `admission.Guarded` 限流 | 提交答卷判分；达标后自动晋升正式会员或解锁对应分区并一次性发放通关经验 |
| `GET /api/v1/me/quizzes/history` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号历史答题会话与得分记录 |
| `GET /api/v1/admin/quizzes/questions` | `RequirePermission` + `admin.growth.manage` | 只读 · `Cache-Control: no-store` | 管理端分页检索题库题目（含 `correctIndex` 答案索引），支持按 `category` 与 `active` 过滤 |
| `POST /api/v1/admin/quizzes/questions` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 向题库新增一道 `2–6` 选项单选题 |
| `PATCH /api/v1/admin/quizzes/questions/{questionId}` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 局部更新题库题干、选项、正确索引、难度或启用状态 |
| `DELETE /api/v1/admin/quizzes/questions/{questionId}` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 按 `questionId` 删除题库题目 |
| `POST /api/v1/me/check-in` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 按日幂等 · `admission.Guarded` 限流 | 执行今日签到、累加连签天数并发放基础及 7/30 天里程碑经验与硬币（当日重复调用返回 `alreadyCheckedIn=true`） |
| `POST /api/v1/me/check-in/retroactive` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单日单次 · `admission.Guarded` 限流 | 消耗补签卡或虚拟硬币补齐回溯窗口内的漏签日期并修复连签链条 |
| `GET /api/v1/me/check-in/calendar` | `RequireSession` | 只读 · `Cache-Control: no-store` | 按 `YYYY-MM` 月份查询签到日历明细、当前连签与补签卡库存 |
| `GET /api/v1/me/tasks` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询生效中的新手任务（`novice`）与日常任务（`daily`）及当前周期完成与领奖状态 |
| `POST /api/v1/me/tasks/{taskId}/claim` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单周期单次 CAS · `admission.Guarded` 限流 | 原子结算并领取已达标任务的经验与硬币奖励 |
| `POST /api/v1/me/tasks/progress` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等累加 · `admission.Interaction` 限流 | 按 `actionKey` 或显式 `taskId` 推进匹配任务的当前周期进度 |
| `GET /api/v1/admin/tasks` | `RequirePermission` + `admin.growth.manage` | 只读 · `Cache-Control: no-store` | 管理端列出全部新手与日常任务定义（含停用项） |
| `POST /api/v1/admin/tasks` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建新手（`lifetime` 终身周期）或日常（按 UTC 日重置）任务定义 |
| `PATCH /api/v1/admin/tasks/{taskId}` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 更新任务标题、描述、触发动作键、目标次数、奖励额或启用状态 |
| `DELETE /api/v1/admin/tasks/{taskId}` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定 `taskId` 任务定义 |
| `GET /api/v1/me/coins/ledger` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号硬币钱包汇总与分页复式记账分录，支持按 `reason` 筛选 |
| `POST /api/v1/me/coins/spend` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 凭 `idempotencyKey` 强幂等 · `admission.Guarded` 限流 | 原子扣减虚拟硬币（支持 `rename`、`bounty`、`retroactive_card` 三种自助消费事由） |
| `POST /api/v1/me/fanclub` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等（单账号唯一）· `admission.Guarded` 限流 | 创作者开通专属粉丝团并设定 `2–6` 字符勋章名 |
| `PATCH /api/v1/me/fanclub` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 创作者修改自身粉丝团勋章名、简介或启停状态 |
| `GET /api/v1/users/{uid}/fanclub` | `Optional` | 只读 | 查询指定创作者 `uid` 的粉丝团公开信息及当前访问者的入团状态 |
| `POST /api/v1/fanclubs/{creatorUid}/join` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Interaction` 限流 | 加入指定 `creatorUid` 创作者的活跃粉丝团（创作者本人不可加入自身粉丝团） |
| `DELETE /api/v1/fanclubs/{creatorUid}/join` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（非成员返回 `404`） | 退出指定 `creatorUid` 的粉丝团并自动卸下对应勋章 |
| `POST /api/v1/fanclubs/{creatorUid}/intimacy` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等（受每日上限封顶）· `admission.Interaction` 限流 | 累加粉丝团互动亲密度，结算不活跃衰减并计算 `1–30` 级勋章升级 |
| `GET /api/v1/me/fanclubs` | `RequireSession` | 只读 · `Cache-Control: no-store` | 列出当前账号已加入的全部粉丝团及实时衰减计算后的勋章等级 |
| `PUT /api/v1/me/fanclubs/{creatorUid}/equip` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等 | 将指定已入团创作者的粉丝勋章设为全站唯一佩戴状态（自动卸下此前佩戴的其他勋章） |
| `GET /api/v1/me/annual-reports/{year}` | `RequireSession` | 只读（首次访问按需聚合并固化快照） | 获取当前账号指定年份（`2020–2100`）的不可变年度社区足迹报告 |
| `POST /api/v1/admin/annual-reports/{year}/generate` | `RequirePermission` + `admin.growth.manage`（Cookie 写校验 `Origin`） | 凭年份+目标账号去重幂等 · 写审计 | 向 `heavy` 异步队列投递全量或指定用户的年度报告预生成批任务 |

## 能力详解与调用示例

### 经验值（`LV0–LV6`）与限时转正/分区准入答题编排

- **经验账本与每日封顶**：经验行为枚举覆盖 `login`、`watch`、`comment`、`publish`、`coin`、`checkin`、`checkin_retroactive`、`quiz_pass`、`task_reward`、`admin_adjust`。日常行为受运行配置 `daily_exp_caps` 按 UTC 日期键封顶，`GET /api/v1/me/growth` 中的 `dailyEarnedToday` 与 `dailyCaps` 实时返回各行为今日已获经验与上限。`sessionguard.level-guard@1` 读取用户 `LV0–LV6` 等级为全站受限操作执行准入拦截。
- **两步限时答题时序**：
  1. **开卷抽题**：调用 `POST /api/v1/quizzes/sessions` 传入 `{"category": "formal_member"}`（正式会员转正）或具体分区 `slug`（如 `{"category": "deep-tech"}`）。服务端从题库激活题目中随机抽取 `quiz_question_count` 题，写入截止时间 `expiresAt`（默认由 `quiz_duration_seconds` 决定），返回的 `questions` 仅含 `questionId`、`prompt`、`options`、`difficulty`；
  2. **限时单次交卷**：在 `expiresAt` 之前调用 `POST /api/v1/quizzes/sessions/{sessionId}/submit` 提交 `answers` 数组。服务端通过原子状态机（`in_progress -> submitted`）防止并发重交；得分 `score >= passScore` 时立即置位 `isFormalMember = true`（或将分区写入 `unlockedPartitions`）并发放一次性通关经验。

请求示例（提交转正答卷）：

```http
POST /api/v1/quizzes/sessions/0194a210-88c1-7000-9123-445566778899/submit HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "answers": [
    { "questionId": "0194a100-0001-7000-8000-000000000001", "selectedIndex": 2 },
    { "questionId": "0194a100-0002-7000-8000-000000000002", "selectedIndex": 0 }
  ]
}
```

### 每日签到、补签回溯与双周期任务中心

- **幂等日签与里程碑**：`POST /api/v1/me/check-in` 无需请求体，同一 UTC 自然日内首次调用发放基础经验/硬币并在连签满 `7` 天倍数、`30` 天倍数时叠加 `milestoneExp` 与 `milestoneCoins`；同日重复调用不报错、不重复发奖，返回 `200 OK` 且 `"alreadyCheckedIn": true`。
- **漏签回溯修复（`POST /api/v1/me/check-in/retroactive`）**：
  - `dayKey` 格式为 `YYYY-MM-DD`，必须落在距今 `retroactive_window_days` 回溯天数内且早于今日、当日尚未签到；
  - `paymentMethod` 支持三态：`auto`（默认，优先扣减 1 张补签卡，无卡时自动按 `retroactive_coin_cost` 扣减硬币）、`card`（强制用卡，无卡报 `409 growth.insufficient_retroactive_cards`）、`coins`（强制扣币，余额不足报 `409 growth.insufficient_coins`）。补签成功后自动重算并桥接前后连签天数。
- **任务周期与领奖分离**：`novice` 新手任务周期键固定为 `lifetime`（终身领一次），`daily` 日常任务周期键为当日 `YYYY-MM-DD`。当 `progress >= targetCount` 时任务进入 `completed=true, claimed=false` 待领奖态，须由客户端显式调用 `POST /api/v1/me/tasks/{taskId}/claim` 完成奖励入账。

### 统一复式记账虚拟硬币账本

- **托管幂等性**。`growth.escrow@1.Hold` 校验原付款人、金额、事由、关联对象和指定的托管编号。`Settle` 合并重复收款人后按账号排序，首次出账和同键重试均校验金额守恒。同键变更收款人或份额返回 `ErrInvalidIdempotencyKey`。托管记录携带实际 `Payouts`、`SettleIdempotencyKey` 和 `SettledAt`。
- **托管对账**。`ListEscrows` 从主库按事由、关联对象类型、创建时间上界筛选，从指定托管编号之后升序返回 1 至 500 条记录。业务方按关联对象判定退款或恢复展示，托管叶只处理资金和流水。
- **复式分录不变量**：每一笔硬币变动均在账本中记录借方（`debitAccount`）与贷方（`creditAccount`）账户（系统对手方为 `system:treasury`、`system:burn` 或托管账户 `system:escrow:<escrowId>`），并通过乐观锁版本号 `version` 保证余额非负。全量账本事由枚举为 `daily_active`、`checkin`、`task_reward`、`tip`、`bounty`、`rename`、`retroactive_card`、`admin_grant`、`contest_reward`、`vip_monthly_grant`。
- **强幂等自助消费（`POST /api/v1/me/coins/spend`）**：
  - 仅开放 `rename`（改名扣费；`amount` 省略或传 `0` 时自动采用运行配置 `rename_coin_cost`）、`retroactive_card`（购买补签卡；扣币同时原子增加 `retroactiveCards` 库存）与 `bounty`（悬赏质押，需显式传正整数 `amount <= 100000`）；
  - **必须携带非空 `idempotencyKey`**：网络超时重试携带相同 `idempotencyKey` 时不会二次扣款，直接返回原分录并标记 `"idempotent": true`。

请求示例（幂等购买补签卡）：

```http
POST /api/v1/me/coins/spend HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "reason": "retroactive_card",
  "idempotencyKey": "buy-retro-card-20261207-01"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "entryId": "0194a225-4d00-7000-8e11-998877665544",
    "txId": "0194a225-4cff-7000-8e10-112233445566",
    "amount": 5,
    "reason": "retroactive_card",
    "balanceAfter": 42,
    "idempotent": false,
    "retroactiveCards": 2
  }
}
```

### 创作者粉丝团、亲密度衰减与全站勋章佩戴

- **路径寻址约定**：粉丝团公开读取与成员互动统一以创作者公开正整数 `uid` / `creatorUid` 寻址（服务端通过 `accounts.directory@1` 解析内部不可变 `accountId`）。勋章名 `medalName` 去除空白后须为 `2–6` 个非空白 Unicode 字符。
- **每日亲密度上限与不活跃衰减**：调用 `POST /api/v1/fanclubs/{creatorUid}/intimacy` 时，单日可累加亲密度受 `fanclub_daily_intimacy_cap` 封顶（达上限时返回 `"capped": true, "dailyRemaining": 0`）；若连续超过 `fanclub_inactivity_decay_days` 天无互动，系统在读取或下次互动时按日自动扣减 `fanclub_daily_decay_amount` 并同步更新勋章等级（`1–30` 级）。
- **单勋章互斥佩戴**：`PUT /api/v1/me/fanclubs/{creatorUid}/equip` 将该粉丝团勋章置为当前佩戴态，评论、直播间与个人资料卡通过 `growth.fan-medals@1` 批量水合展示该勋章。

### 个人年度社区足迹报告

- `GET /api/v1/me/annual-reports/{year}`：年份范围 `[2020, 2100]`。若后台批任务尚未预生成该账号快照，接口会实时聚合该自然年的获得经验、最高等级、签到天数、最长连签、硬币收支、加入粉丝团数与通过测试数，持久化为不可变快照后返回。
- `POST /api/v1/admin/annual-reports/{year}/generate`：请求体可省略（为全站候选用户批量入队 `heavy` 任务）或指定 `{"uid": 10086}` / `{"accountId": "..."}` 为单用户入队；重复提交同一去重键返回 `status: "already_queued"`。

## 错误示范与排障

### 调用硬币消费接口漏传 `idempotencyKey` 或传入非自助消费 `reason`

- **错误写法**：
  1. 请求 `POST /api/v1/me/coins/spend` 时未传 `idempotencyKey`；
  2. 尝试通过 `spend` 接口传入 `"reason": "tip"` 或 `"reason": "admin_grant"`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "growth.invalid_idempotency_key",
      "message": "A valid idempotency key is required.",
      "requestId": "6b11c2d300f24340c934d552be663203"
    }
  }
  ```
- **原因与正确写法**：金融级虚拟资产扣减强制要求客户端生成每次意图唯一的 `idempotencyKey`（例如业务动作加 UUID）；且 `POST /api/v1/me/coins/spend` 仅受理 `rename`、`bounty`、`retroactive_card` 三种自助消费（作品投币走互动域投币接口并通过内部账本端口记账，误传其他 `reason` 返回 `422 growth.invalid_coin_reason`）。

### 答题超时交卷或并发双击重复交卷

- **错误写法**：用户打开答题页搁置超过 `expiresAt` 后点击提交，或前端未锁定提交按钮导致同一 `sessionId` 发出两次 `POST /api/v1/quizzes/sessions/{sessionId}/submit`。
- **错误响应（`409 Conflict`）**：超时返回 `growth.quiz_session_expired`，重复提交返回 `growth.quiz_already_submitted`。
- **正确写法**：前端应根据会话返回的 `expiresAt` 渲染倒计时并在归零时自动引导重新调用 `POST /api/v1/quizzes/sessions` 开新卷；提交期间禁用按钮。

### 创作者尝试加入自己的粉丝团或勋章名包含空格/长度越界

- **错误写法**：
  1. 开通粉丝团时提交 `{"medalName": "A"}`（不足 2 字）或 `{"medalName": "好 朋 友"}`（含空白字符）；
  2. 创作者本人调用 `POST /api/v1/fanclubs/{自身uid}/join`。
- **错误响应（`422 Unprocessable Entity`）**：分别返回 `growth.invalid_medal_name` 与 `growth.cannot_join_own_fanclub`。
- **正确写法**：前端表单校验勋章名为 `2–6` 个无空格字符；在创作者访问自身空间时将“加入粉丝团”按钮替换为“管理粉丝团”（跳转 `PATCH /api/v1/me/fanclub`）。

### 任务未达标或同一周期重复点击领奖

- **错误写法**：`progress < targetCount` 时调用 `POST /api/v1/me/tasks/{taskId}/claim`，或在 `claimed=true` 后再次调用领奖。
- **错误响应（`409 Conflict`）**：未完成返回 `growth.task_not_completed`，已领取返回 `growth.task_already_claimed`。
- **正确写法**：仅对 `completed === true && claimed === false` 的任务渲染高亮可领奖按钮，领奖成功后立即更新本地状态为已领取。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `growth.user_not_found` | `404` | 路径中的目标 `uid` 或 `creatorUid` 对应账号不存在 | 提示用户不存在并返回上一页 |
| `growth.quiz_question_not_found` | `404` | 管理端更新或删除的 `questionId` 不存在 | 刷新后台题库列表 |
| `growth.quiz_session_not_found` | `404` | 提交答卷的 `sessionId` 不存在或不属于当前登录账号 | 引导用户重新发起新的答题会话 |
| `growth.task_not_found` | `404` | 领奖、推进或管理端操作的 `taskId` 不存在（或任务已停用） | 刷新任务中心列表 |
| `growth.fanclub_not_found` | `404` | 目标创作者尚未开通粉丝团，或创作者更新前未开通粉丝团 | 展示“暂未开通粉丝团”状态或引导先调用 `POST /api/v1/me/fanclub` |
| `growth.not_fanclub_member` | `404` | 未加入该粉丝团却尝试退团、累加亲密度或佩戴其粉丝勋章 | 引导用户先加入该创作者粉丝团 |
| `growth.quiz_bank_empty` | `409` | 请求抽题的 `category` 下没有任何 `active=true` 的可用题目 | 提示该分类题库建设中，联系管理员配置题库 |
| `growth.quiz_session_expired` | `409` | 交卷时间已超过会话 `expiresAt` 截止时间 | 提示答题超时并提供“重新抽题”入口 |
| `growth.quiz_already_submitted` | `409` | 同一 `sessionId` 答卷已被提交核销过 | 直接读取历史记录展示判分结果 |
| `growth.already_checked_in` | `409` | 补签目标日期 `dayKey` 实际上已经存在签到记录 | 刷新月度签到日历视图 |
| `growth.insufficient_retroactive_cards` | `409` | `paymentMethod=card` 时当前账号补签卡余量为 `0` | 引导购买补签卡或切换为硬币补签 |
| `growth.task_not_completed` | `409` | 任务当前周期进度尚未达到 `targetCount` | 展示剩余进度差值并引导去完成对应社区动作 |
| `growth.task_already_claimed` | `409` | 当前周期内该任务奖励已领取过 | 刷新任务卡片为“已领取”置灰状态 |
| `growth.insufficient_coins` | `409` | 硬币消费或硬币补签时钱包可用余额不足 | 提示当前硬币余额不足并引导通过日签或日常任务获取 |
| `growth.fanclub_already_exists` | `409` | 已开通粉丝团的创作者重复调用 `POST /api/v1/me/fanclub` | 改用 `PATCH /api/v1/me/fanclub` 修改粉丝团配置 |
| `growth.fanclub_inactive` | `409` | 目标粉丝团已被创作者暂停（`active=false`），无法新入团、加亲密度或佩戴勋章 | 提示该粉丝团当前暂停开放 |
| `growth.invalid_input` | `422` | 必填字段缺失、管理端调经验 `delta=0` 或超 `±1000000`、选项数不在 `2–6` 或 `correctIndex` 越界、文本超长 | 按接口参数边界检查请求字段 |
| `growth.invalid_uid` | `422` | 路径参数 `{uid}` 或 `{creatorUid}` 非正整数 | 检查路由参数拼装，传入公开正整数 `uid` |
| `growth.invalid_pagination` | `422` | `page`/`pageSize`/`sortBy` 分页排序参数非法或偏移窗口越界 | 重置为默认 `page=1&pageSize=20` |
| `growth.invalid_exp_action` | `422` | 经验流水过滤或入账传入了未注册的 `action` 标识 | 使用标准经验行为枚举值 |
| `growth.invalid_quiz_category` | `422` | 答题 `category` 既不是 `formal_member` 也不符合分区 `slug` 规范 | 传入规范化小写分类标识 |
| `growth.invalid_retroactive_day` | `422` | 补签 `dayKey` 格式非 `YYYY-MM-DD`、为今日/未来日期，或超出了最大允许补签回溯天数 | 在日历组件中仅允许点击回溯窗口内的漏签日期 |
| `growth.invalid_coin_reason` | `422` | 账本过滤或消费请求传入了不支持的硬币事由 `reason` | 自助消费仅限 `rename`、`bounty`、`retroactive_card` |
| `growth.invalid_coin_amount` | `422` | 消费金额 `<= 0` 或超过单笔上限 `100000` | 校验正整数金额上限 |
| `growth.invalid_idempotency_key` | `422` | 硬币消费 `idempotencyKey` 为空或格式超限 | 每次独立消费意图生成唯一非空幂等键 |
| `growth.invalid_medal_name` | `422` | 粉丝勋章名长度不在 `2–6` 字符之间或包含空白字符 | 限制输入为 `2–6` 个连续非空白字符 |
| `growth.cannot_join_own_fanclub` | `422` | 创作者尝试加入自己名下的粉丝团 | 对创作者本人隐藏入团按钮 |
| `growth.invalid_year` | `422` | 年度报告 `{year}` 非整数或超出 `[2020, 2100]` | 限制年份选择器在有效运营年份区间内 |
| `growth.rate_limited` | `429` | 签到、抽题交卷、领奖、扣币或粉丝团互动触发 `admission` 账号频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `growth.service_unavailable` | `503` | 存储层、账号目录或异步任务队列暂时不可用 | 提示服务繁忙，稍后重试 |
