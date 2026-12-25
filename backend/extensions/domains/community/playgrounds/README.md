# 社区游乐场、成就证书与互动玩法（`domains.playgrounds`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 全局单调递增编号成就证书墙、带 SHA-256 可验证随机证明与小号过滤的评论踩楼抽奖、支持灰度预览白名单与紧急熔断开关（Kill-Switch）的定时全站节日主题、零超发原子口令空投以及到期前严格脱敏的时间胶囊。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/achievements` | `Optional` | 只读 | 获取公开启用的成就目录、全站累计解锁人数与稀有度解锁率 |
| `GET /api/v1/users/{uid}/achievements` | `Optional` | 只读 | 按公开正整数 `uid` 查询用户的成就证书展示墙及全局唯一证书编号（如 `FOUNDER-#0001`） |
| `POST /api/v1/me/achievements/{achievementId}/claim` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 单账号单成就唯一 · `admission.Interaction` 限流 | 校验解锁条件并原子签发下一枚全局递增证书编号 |
| `GET /api/v1/admin/achievements` | `RequirePermission` + `admin.playgrounds.manage` | 只读 | 管理端列出全量成就定义（含 `enabled=false` 已停用项） |
| `POST /api/v1/admin/achievements` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建新的成就定义（含解锁条件、限量库存 `maxSupply` 与隐藏彩蛋标记） |
| `PATCH /api/v1/admin/achievements/{achievementId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 局部更新成就标题、线索文案、证书前缀、解锁门槛或启停状态 |
| `DELETE /api/v1/admin/achievements/{achievementId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定 `achievementId` 成就定义 |
| `POST /api/v1/admin/users/{uid}/achievements/{achievementId}/grant` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 单账号单成就唯一 · 写审计 | 管理端直接向指定 `uid` 用户授予成就证书（适用于 `manual` 荣誉成就） |
| `POST /api/v1/raffles` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 绑定视频、动态、专栏或话题创建可验证评论踩楼抽奖活动 |
| `GET /api/v1/raffles/{raffleId}` | `Optional` | 只读 | 查询踩楼抽奖规则、开奖状态、不可变中奖名单及 SHA-256 摘要证明 |
| `POST /api/v1/raffles/{raffleId}/draw` | `RequireActiveSession`（仅发起人或管理员可调用；Cookie 写校验 `Origin`） | 单次冻结 · `admission.Interaction` 限流 · 写审计 | 执行确定性反小号过滤与开奖计算，永久冻结中奖楼层与验证哈希 |
| `GET /api/v1/admin/raffles` | `RequirePermission` + `admin.playgrounds.manage` | 只读 | 管理端分页检索全站踩楼抽奖活动及其开奖结果摘要 |
| `GET /api/v1/site/festival-theme` | `Optional` | 只读 · `ETag` / `304` · L1 缓存（灰度预览时 `private, no-store`） | 获取当前时刻命中的最高优先级节日主题皮肤与粒子配置，支持全局与单主题紧急熔断 |
| `GET /api/v1/admin/site/festival-themes` | `RequirePermission` + `admin.playgrounds.manage` | 只读 | 列出全部已编排的定时节日主题 |
| `POST /api/v1/admin/site/festival-themes` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建定时节日主题（支持 `previewOnly` + `previewAllowUids` 白名单灰度验收）并清空主题缓存 |
| `PATCH /api/v1/admin/site/festival-themes/{themeId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 更新节日主题视觉参数、生效时间窗或一键切换 `killSwitch` 并立即失效 L1 缓存 |
| `DELETE /api/v1/admin/site/festival-themes/{themeId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定 `themeId` 节日主题并清空缓存 |
| `POST /api/v1/airdrops/claim` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单账号单活动唯一 · `admission.Interaction` 限流 · 写审计 | 凭活动口令原子扣减库存并领取限量空投奖励（零超发保证） |
| `GET /api/v1/admin/airdrops` | `RequirePermission` + `admin.playgrounds.manage` | 只读 | 列出全部口令空投活动及剩余配额（不回显明文口令或哈希） |
| `POST /api/v1/admin/airdrops` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建限量口令空投（服务端仅持久化规范化口令的 SHA-256 哈希） |
| `PATCH /api/v1/admin/airdrops/{airdropId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 更新口令空投配额、口令、账龄门槛、时间窗或启停开关 |
| `DELETE /api/v1/admin/airdrops/{airdropId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定 `airdropId` 口令空投活动 |
| `POST /api/v1/time-capsules` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Interaction` 限流 | 封存一枚未来定时开启的时间胶囊（支持 `private` 私密与 `public` 公开两种可见性） |
| `GET /api/v1/me/time-capsules` | `RequireSession` | 只读 | 列出当前账号创建的全部时间胶囊（未到 `unlockAt` 前响应严格省略 `content` 正文） |
| `GET /api/v1/time-capsules/{capsuleId}` | `Optional`（`private` 胶囊仅创建者本人可读） | 只读 | 读取单枚时间胶囊详情与剩余倒计时秒数，到达 `unlockAt` 后自动揭晓 `content` |
| `GET /api/v1/admin/time-capsules` | `RequirePermission` + `admin.playgrounds.manage` | 只读 | 管理端分页巡检全站时间胶囊元数据与公开摘要（未到期胶囊仍严格脱敏 `content`） |
| `DELETE /api/v1/admin/time-capsules/{capsuleId}` | `RequirePermission` + `admin.playgrounds.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 下架删除违规公开或私密时间胶囊 |

## 能力详解与调用示例

### 全局单调编号成就证书与五类解锁准则

- **五种 `criteriaType` 解锁条件**：
  - `open`：无门槛开放申领（常配合 `maxSupply` 用于限时纪念章）；
  - `account_age_days`：服务端反查 `accounts.directory@1` 校验注册时长 `>= minAccountAgeDays` 天；
  - `uid_range`：校验当前账号公开 `uid <= maxUid`（如创世元老勋章）；
  - `claim_code`：请求体须携带 `{"claimCode": "..."}`，空白折叠转小写后以常量时间（`subtle.ConstantTimeCompare`）比对 SHA-256 指纹；
  - `manual`：禁止用户自助申领（自助调用固定返回 `403 playgrounds.achievement_criteria_not_met`），仅由管理员调用 `POST /api/v1/admin/users/{uid}/achievements/{achievementId}/grant` 颁发。
- **原子全局证书号**：每次成功解锁在独立序列上原子自增 `certNumber`（格式化为 `certLabel: "#0001"` 与带前缀 `certCode: "<certPrefix>-#0001"`），当 `maxSupply > 0` 且配额耗尽时严格拒绝超发。

请求示例（凭彩蛋兑换码领取限量成就）：

```http
POST /api/v1/me/achievements/winter-2026-easter-egg/claim HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "claimCode": "DokiDoki Winter Live"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "unlockId": "0194a260-3300-7000-8a00-112233445566",
    "achievementId": "winter-2026-easter-egg",
    "title": "冬日演出见证者",
    "accountId": "0194a001-1111-7000-8000-000000010042",
    "uid": 10042,
    "certNumber": 7,
    "certLabel": "#0007",
    "certCode": "WINTER26-#0007",
    "unlockedAt": 1765110000000
  }
}
```

### 可验证评论踩楼抽奖（`tail_number` / `verifiable_random`）

- **两步创建与开奖时序**：
  1. **发起抽奖（`POST /api/v1/raffles`）**：指定挂载目标 `targetType`（`video`、`moment`、`article`、`topic`）与 `targetRef`、开奖模式 `drawMode`（`tail_number` 楼层尾号命中，或 `verifiable_random` 基于公开种子的 SHA-256 确定性随机排序）、中奖名额 `winnerCount`（上限受运行配置 `raffleMaxWinners` 约束）、最早开奖时间戳 `drawAt` 以及可选公开种子 `publicSeed`；
  2. **冻结开奖（`POST /api/v1/raffles/{raffleId}/draw`）**：到达 `drawAt` 后，仅活动发起人或管理员可触发开奖。引擎自动过滤已删除楼层、未满足账龄（取活动与全局 `raffleMinAccountAgeDays` 较大值）及等级（取活动与全局 `raffleMinLevel` 较大值）的小号，并在 `dedupeByAccount=true`（默认）时按账号最早有效楼层去重；最终将每名中奖者的 `proofHash` 与整场 `resultDigest` 永久冻结写入结果表，任何人均可通过 `GET /api/v1/raffles/{raffleId}` 独立复算核验。

### 定时节日主题、灰度白名单与紧急熔断

- **L1 缓存与三态强 `ETag`**：`GET /api/v1/site/festival-theme` 始终输出强 `ETag`（全局熔断时为 `"festival:killswitch"`，无生效主题时为 `"festival:none"`，命中主题时为 `"festival:<16-hex>"`）。客户端轮询或首屏加载携带 `If-None-Match` 可直接命中 `304 Not Modified`。
- **灰度预览与双层熔断**：
  - 当主题开启 `previewOnly: true` 时，仅 `uid` 位于 `previewAllowUids` 白名单内的登录测试人员可见，且响应头自动降级为 `Cache-Control: private, no-store`，避免 CDN 污染普通访客；
  - 线上突发渲染故障时，运营既可通过动态配置 `festivalKillSwitch = true` 一键切断全站所有节日皮肤（响应 `{"active": false, "killSwitched": true}`），也可对单个主题 `PATCH` 设置 `{"killSwitch": true}`。

### 原子口令空投与定时解锁时间胶囊

- **零超发口令空投（`POST /api/v1/airdrops/claim`）**：口令自动执行首尾去空、连续空白折叠为单空格及小写化归一，因此大小写或多余空格不影响匹配。校验活动生效时间窗 `[startAt, endAt)` 与用户账龄 `minAccountAgeDays` 后，在单条条件更新/事务内原子执行 `remainingQuota > 0` 扣减与一人一领唯一键写入。
- **时间胶囊服务端硬脱敏（`/api/v1/time-capsules`）**：创建胶囊时 `unlockAt` 必须晚于当前服务器时间且不超过 `timeCapsuleMaxFutureDays` 天上限。**在服务器时钟到达 `unlockAt` 之前，无论是公开访问 `GET /api/v1/time-capsules/{capsuleId}`、创建者本人查看 `GET /api/v1/me/time-capsules`，还是个人数据导出（`dataexport.sources@1`），服务端一律物理剥离 `content` 字段**，仅返回 `unlocked: false`、`remainingSeconds` 倒计时与公开寄语摘要 `sealedSummary`。

请求示例（封存一枚公开时间胶囊）：

```http
POST /api/v1/time-capsules HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "title": "写给 2027 周年庆的信",
  "visibility": "public",
  "unlockAt": 1796644800000,
  "sealedSummary": "一年后再一起打开这份歌单约定",
  "content": "希望那时候大家还在同一个直播间刷满屏弹幕！"
}
```

响应示例（`201 Created`，封存期内 `content` 自动隐藏）：

```json
{
  "data": {
    "capsuleId": "0194a270-7788-7000-8b11-ccddeeff0011",
    "uid": 10042,
    "title": "写给 2027 周年庆的信",
    "visibility": "public",
    "unlockAt": 1796644800000,
    "unlocked": false,
    "remainingSeconds": 31534800,
    "sealedSummary": "一年后再一起打开这份歌单约定",
    "createdAt": 1765110000000,
    "updatedAt": 1765110000000
  }
}
```

## 错误示范与排障

### 未达预定开奖时间提前调用开奖或非发起人尝试开奖

- **错误写法**：当前时间尚早于抽奖单设定的 `drawAt`，调用 `POST /api/v1/raffles/{raffleId}/draw`；或由非创建者且非管理员的普通围观用户调用开奖端点。
- **错误响应**：时间未到返回 `409 playgrounds.raffle_draw_not_ready`；非创建者且无管理员角色返回 `403 playgrounds.forbidden`；开奖后重复调用返回 `409 playgrounds.raffle_already_drawn`。
- **原因与正确写法**：为杜绝发起人在看到特定楼层后提前截胡开奖，服务端硬性校验 `now >= drawAt`。客户端仅对创建者（或管理员）且倒计时归零后的 `status === "open"` 抽奖单激活开奖按钮。

### 用户直接申领 `manual` 人工授予类成就或兑换码不匹配

- **错误写法**：对 `criteriaType: "manual"` 的社区贡献荣誉章调用自助端点 `POST /api/v1/me/achievements/{achievementId}/claim`，或对 `claim_code` 成就漏传 `claimCode`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "playgrounds.achievement_criteria_not_met",
      "message": "This account does not yet satisfy the unlock criteria for this achievement.",
      "requestId": "2c33d4e5f6a74890b123c456d789e012"
    }
  }
  ```
- **原因与正确写法**：`manual` 成就在自助通道恒为不可满足，前端应根据成就目录中的 `criteriaType` 隐藏“立即领取”按钮（改展示获取途径文案 `clueText`），由后台运营通过 `POST /api/v1/admin/users/{uid}/achievements/{achievementId}/grant` 颁发。

### 口令空投在时间窗外领取（`410`）与配额抢光（`409`）混淆处理

- **错误写法**：客户端将所有空投领取失败笼统提示为“口令错误”。
- **错误响应对比**：
  - 口令本身不存在：`404 playgrounds.airdrop_not_found`；
  - 口令正确但活动尚未开始、已过 `endAt` 或被后台停用：`410 playgrounds.airdrop_inactive`；
  - 账号注册天数不足 `minAccountAgeDays`：`403 playgrounds.airdrop_account_too_new`；
  - 已领取过同一活动：`409 playgrounds.airdrop_already_claimed`；
  - 限量库存已被抢空：`409 playgrounds.airdrop_quota_exhausted`。
- **正确写法**：按上述精确业务错误码分支给出针对性文案提示，避免用户在手速慢抢光（`409`）或活动未到点（`410`）时反复怀疑口令拼写。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `playgrounds.invalid_input` | `400` / `422` | JSON 请求体缺失/包含未知字段（`400`），或参数格式、枚举值、获奖人数上限、口令/胶囊字数、未来解锁时间范围不合法（`422`） | 检查 JSON 字段名拼写与各字段取值约束 |
| `playgrounds.forbidden` | `403` | 非抽奖发起人且非管理员尝试执行 `raffles/{raffleId}/draw`，或无权限执行对应游乐场操作 | 隐藏管理/开奖操作入口并提示权限不足 |
| `playgrounds.achievement_criteria_not_met` | `403` | 当前账号不满足该成就的账龄、`UID` 区间、兑换码校验，或该成就为 `manual` 人工颁发类型 | 展示成就线索 `clueText` 与差距提示 |
| `playgrounds.airdrop_account_too_new` | `403` | 领取口令空投的账号注册天数未达到活动设定的 `minAccountAgeDays` | 提示该活动面向满足最低注册天数门槛的账号 |
| `playgrounds.capsule_private` | `403` | 匿名或其他登录用户尝试读取 `visibility="private"` 的私密时间胶囊 | 提示该时间胶囊仅创建者本人可见 |
| `playgrounds.not_found` | `404` | 目标用户 `uid`、成就、抽奖单、节日主题、管理端空投 `airdropId` 或时间胶囊 `capsuleId` 不存在 | 展示资源不存在状态并返回列表 |
| `playgrounds.airdrop_not_found` | `404` | 提交的口令未匹配到任何已配置的空投活动 | 提示口令无效，引导核对口令文字 |
| `playgrounds.conflict` | `409` | 创建成就、节日主题或口令空投时唯一标识或口令哈希冲突 | 更换唯一 `achievementId` / `themeId` 或口令文本 |
| `playgrounds.achievement_already_unlocked` | `409` | 目标账号已拥有该成就证书（自助重复申领或管理端重复授予） | 直接刷新成就墙展示已有证书编号 |
| `playgrounds.achievement_supply_exhausted` | `409` | 限量成就已发满 `maxSupply` 枚证书 | 在成就卡片上展示“限量已领完”徽标 |
| `playgrounds.achievement_disabled` | `409` | 目标成就当前处于 `enabled=false` 停用状态 | 提示该成就当前暂未开放申领 |
| `playgrounds.raffle_already_drawn` | `409` | 该踩楼抽奖已完成开奖，不可二次重抽 | 重新拉取 `GET /api/v1/raffles/{raffleId}` 展示固态中奖结果 |
| `playgrounds.raffle_draw_not_ready` | `409` | 当前服务器时间尚未到达抽奖单设定的 `drawAt` 开奖时刻 | 按 `drawAt` 渲染剩余开奖倒计时 |
| `playgrounds.airdrop_already_claimed` | `409` | 当前账号已成功领取过该口令空投 | 提示“你已领取过该空投奖励” |
| `playgrounds.airdrop_quota_exhausted` | `409` | 口令空投 `remainingQuota` 已归零 | 提示“手慢了，本次空投配额已领完” |
| `playgrounds.airdrop_inactive` | `410` | 口令命中的空投活动已被停用，或当前时间不在 `[startAt, endAt)` 有效期内 | 提示该口令活动尚未开始或已结束 |
| `playgrounds.raffle_no_eligible_entries` | `422` | 剔除删除楼层、小号门槛与尾号规则后，无任何合格候选楼层可抽取 | 检查候选评论列表或调整新活动的门槛条件 |
| `playgrounds.rate_limited` | `429` | 申领成就、发起/开奖踩楼、抢口令空投或封存时间胶囊触发 `admission.Interaction` 频控（含 `Retry-After` 头） | 读取 `Retry-After` 秒数退避后重试 |
| `playgrounds.service_unavailable` | `503` | 存储层或依赖服务暂时不可用 | 展示稍后重试提示 |
