# 创作者变现与统一商业结算内核（`domains.monetization`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 统一内部商业原子结算核心（预付钱包、托管冻结/分阶段释放/退款、HMAC-SHA256 支付回调验签与不可变复式总账）、单次充电打赏与月度/总榜鸣谢墙、创作者多档包月赞助与续费状态机、基于反作弊信任系数的流量分成月度激励结算以及多创作者联合投稿按基点无损分账账本；对外输出 `commerce.settlement@1.0.0`、`billing.checkout@1.0.0` 及聚合被动提供方槽 `commerce.entitlement-providers@1` 的统一权益守卫 `commerce.entitlements@1.0.0`，向 `runtimecfg.schemas@1` 注册 `monetization` 配置命名空间，并向 `analytics.collectors@1` 上报每日营收指标。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/commerce/wallet` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号预付余额、托管冻结额、创作者可结收益及分页复式总账流水 |
| `GET /api/v1/admin/commerce/wallets/{uid}` | `RequirePermission` + `admin.commerce.wallet.write` | 只读 · `Cache-Control: no-store` | 管理端按 `uid` 检视指定账号钱包余额、托管额、冻结状态与近期流水 |
| `POST /api/v1/admin/commerce/wallets/{uid}/credit` | `RequireBearerOnly` + `admin.commerce.wallet.write`（拒收 Cookie 与 PAT，直查主库） | 凭 `idempotencyKey` 强幂等 · `admission.Guarded` 限流 · 写审计 | 管理端或沙盒环境为指定正整数 `uid` 账号充值预付钱包余额 |
| `POST /api/v1/admin/commerce/wallets/{uid}/debit` | `RequireBearerOnly` + `admin.commerce.wallet.write`（拒收 Cookie 与 PAT，直查主库） | 凭 `idempotencyKey` 强幂等 · `admission.Guarded` 限流 · 写审计 | 管理端针对指定订单执行预付钱包扣减冲正（强制关联订单与原因） |
| `GET /api/v1/admin/commerce/ledger` | `RequirePermission` + `admin.commerce.wallet.write` | 只读 · `Cache-Control: no-store` | 管理端分页检索全站复式总账流水（支持按用户 `uid` 与交易类型筛选） |
| `GET /api/v1/admin/commerce/orders` | `RequirePermission` + `admin.commerce.wallet.write` | 只读 · `Cache-Control: no-store` | 管理端分页检索全站充电打赏订单（支持按状态、买家/创作者 `uid` 筛选并水合资料卡） |
| `GET /api/v1/admin/commerce/refund-disputes` | `RequireBearerOnly` + `admin.commerce.wallet.write`（拒收 Cookie 与 PAT，直查主库） | 只读 · `Cache-Control: no-store` | 分页列出因创作者可结收益不足转入人工审核（`refund_disputed`）的退款争议订单 |
| `POST /api/v1/admin/commerce/orders/{orderId}/resolve-refund-dispute` | `RequireBearerOnly` + `admin.commerce.wallet.write`（拒收 Cookie 与 PAT，直查主库） | 状态机 CAS · 写审计 | 裁决退款争议订单：`complete_refund` 补记退款总账并解冻收益提现，`dismiss` 恢复已结算态并解冻 |
| `POST /api/v1/commerce/payments/callback` | 公开回调（`X-Payment-Signature` + `X-Payment-Timestamp` HMAC-SHA256 验签） | 凭 `eventId`/`orderId` 强幂等 | 接收支付网关白名单事件（`settled` / `failed` / `refunded`），校验签名、载荷一致与金额币种后执行原子结算或已结算订单退款冲正 |
| `POST /api/v1/monetization/charges` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 凭 `idempotencyKey` 强幂等 · `admission.Guarded` 限流 | 发起单次创作者充电或指定作品打赏（支持 `wallet` 即时原子结算与 `callback` 待回调支付意图） |
| `GET /api/v1/monetization/charges/{orderId}` | `RequireSession`（仅买家或收款创作者可读） | 只读 · `Cache-Control: no-store` | 查询单笔充电订单明细；匿名订单向收款方脱敏隐藏付款人身份 |
| `GET /api/v1/monetization/creators/{uid}/thank-you-board` | `Optional` | 只读 | 读取创作者预聚合月度（`monthly`）或总榜（`all_time`）鸣谢墙，自动水合非匿名支持者资料卡 |
| `GET /api/v1/monetization/works/{workKind}/{workId}/thank-you-board` | `Optional` | 只读 | 读取单个作品的预聚合月度或总榜鸣谢墙 |
| `POST /api/v1/creator/sponsorship-tiers` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 创作者新增一个包月赞助档位（受 `maxSponsorshipTiers` 上限与创作者内唯一 `rank` 约束） |
| `GET /api/v1/creator/sponsorship-tiers` | `RequireSession` | 只读 · `Cache-Control: no-store` | 列出当前创作者的全部包月赞助档位（含停用档位），按 `rank` 升序排列 |
| `PATCH /api/v1/creator/sponsorship-tiers/{tierId}` | `RequireActiveSession`（仅档位所有者） | 幂等 · `admission.Guarded` 限流 | 局部更新赞助档位名称、简介、价格、等级序号、原图下载权、权益列表或启停状态 |
| `DELETE /api/v1/creator/sponsorship-tiers/{tierId}` | `RequireActiveSession`（仅档位所有者） | 非幂等 · `admission.Guarded` 限流 | 删除无生效中或宽限期订阅者的赞助档位 |
| `GET /api/v1/creators/{uid}/sponsorship-tiers` | `Optional` | 只读 | 公开读取指定创作者 `uid` 当前启用的包月赞助档位列表 |
| `POST /api/v1/creators/{uid}/sponsorships` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 凭 `idempotencyKey` 强幂等 · `admission.Guarded` 限流 | 从预付钱包原子扣款订阅或升级指定创作者的包月赞助档位（单周期 30 天） |
| `POST /api/v1/me/sponsorships/{sponsorshipId}/cancel` | `RequireSession`（仅订阅者本人） | 幂等 · `admission.Guarded` 限流 | 关闭自动续费并将当前订阅标记为 `canceled` |
| `POST /api/v1/me/sponsorships/{sponsorshipId}/renew` | `RequireActiveSession`（仅订阅者本人） | 凭 `idempotencyKey` 强幂等 · `admission.Guarded` 限流 | 手动扣款续期或重新激活宽限期/已过期/已取消的包月赞助 |
| `GET /api/v1/me/sponsorships` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号已订阅的全部创作者赞助及状态，支持按 `status` 筛选 |
| `GET /api/v1/creator/sponsorships/subscribers` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前创作者名下的赞助订阅者列表，支持按 `status` 与 `tierId` 过滤 |
| `POST /api/v1/admin/monetization/incentives/telemetry` | `RequireBearerOnly` + `admin.commerce.incentives.write`（拒收 Cookie 与 PAT，直查主库） | 按周期与作品幂等覆盖/增量 · 写审计 | 管理端批量写入指定月度周期（`YYYY-MM`）的作品有效完播时长与加权互动指标 |
| `POST /api/v1/admin/monetization/incentives/runs` | `RequireBearerOnly` + `admin.commerce.incentives.write`（Bearer-Only 直查主库） | 按 `periodKey` 强幂等 · 写审计 | 手动触发指定月份的平台流量分成激励批结算，结合反作弊系数分配奖金池并按联合分账路由入账 |
| `GET /api/v1/admin/monetization/incentives/runs` | `RequireBearerOnly` + `admin.commerce.incentives.read`（Bearer-Only 直查主库） | 只读 · `Cache-Control: no-store` | 分页查询历次流量分成激励结算批次记录与资金分配汇总 |
| `GET /api/v1/admin/monetization/incentives/runs/{runId}/statements` | `RequirePermission` + `admin.commerce.incentives.read` | 只读 · `Cache-Control: no-store` | 管理端分页检视指定结算批次下的逐创作者激励分成明细账单 |
| `GET /api/v1/creator/incentives/statements` | `RequireSession` | 只读 · `Cache-Control: no-store` | 创作者分页查询个人各月度流量分成激励结算账单及单作品得分与反作弊明细 |
| `PUT /api/v1/creator/works/{workKind}/{workId}/split-agreement` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 替换待确认提案 · `admission.Guarded` 限流 | 发起或更新联合创作作品的基点分账协议（所有收款方正整数 `shareBps` 之和必须严格为 `10000`） |
| `GET /api/v1/creator/works/{workKind}/{workId}/split-agreement` | `RequireSession`（仅协议参与方可读） | 只读 · `Cache-Control: no-store` | 查询指定作品当前生效中（`active`）及待确认（`pending`）的分账协议详情 |
| `POST /api/v1/me/split-agreements/{agreementId}/respond` | `RequireActiveSession`（仅受邀参与方） | 状态机 CAS · `admission.Guarded` 限流 | 参与方对 `pending_acceptance` 状态的分账协议执行 `accept` 或 `reject`；全员接受后原子激活 |
| `GET /api/v1/me/split-agreements` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号参与的全部联合创作分账协议，支持按 `status` 筛选 |
| `GET /api/v1/creator/split-ledger` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前创作者作为联合分账收款方入账的逐笔分成明细 |

## 支付与托管重试

同一支付幂等键绑定付款人、收款人、金额、业务对象和分账明细。收款人顺序不影响明细摘要。托管释放与退款重试还需匹配原托管单及请求金额。旧记录缺少用于验证的分账或托管字段时，无法证明等价的请求返回冲突，已有账本保持不变。

## 能力详解与调用示例

### 预付钱包、Bearer-Only 管理充值与 HMAC-SHA256 回调结算

- **隔离账户与零透支不变量**：每个 `(accountId, currency)` 钱包区分买家预付余额（`balanceCents`）、托管冻结额（`frozenCents`）与创作者可结收益（`earningsAvailableCents`）。全部扣款、托管冻结、平台抽成（`billing.ComputeFee`）与分账入账均在单次 `datastore.store@1` 本地事务中以条件原子更新 `balanceCents >= amountCents` 执行，确保高并发下零透支、整数分零舍入误差。
- **管理端充值（`RequireBearerOnly`）**：`POST /api/v1/admin/commerce/wallets/{uid}/credit` 要求携带内存态管理会话 `Authorization: Bearer <session-token>` 且具备 `admin.commerce.wallet.write` 权限，拒绝浏览器 Cookie 与 `dk_pat_` 令牌，并记录 `monetization.wallet.admin_credit` 审计事件。
- **签名回调验签时序**：
  1. 客户端调用 `POST /api/v1/monetization/charges` 并传 `"payMode": "callback"`，获取 `status: "pending"` 的订单及 `paymentIntent`；
  2. 上游支付网关以 `timestamp + "." + rawBody` 作为签名原文、使用运行配置 `monetization.callbackSecretKey` 计算十六进制 HMAC-SHA256，放入请求头 `X-Payment-Signature` 与 `X-Payment-Timestamp`（须在服务端时钟 `±300` 秒窗口内）；
  3. 调用 `POST /api/v1/commerce/payments/callback` 后，服务端校验签名、状态白名单（仅接受 `settled`、`failed`、`refunded`）、载荷一致性与订单金额币种：
     - `settled` 回调原子写入总账、分账明细、更新充电单状态并累加月度及总榜鸣谢墙；同 `eventId` 携带等价载荷重放返回 `200 OK` 且 `"idempotent": true`，载荷不一致返回 `409 monetization.idempotency_conflict`。
     - 已结算（`settled`）订单收到 `refunded` 回调时，冲正平台分成、分账明细、鸣谢墙及收款创作者可结收益；当任一收款方可用收益低于应扣退款份额时，按热配置 `monetization.refundInsufficientEarningsPolicy` 处理：默认 `allow_negative` 直接扣减（允许负收益余额后续冲抵），`manual_review` 则将订单置为 `refund_disputed` 并按引用计数冻结受影响创作者钱包的收益提现（`earningsWithdrawalFrozen`），由管理员经 `GET /api/v1/admin/commerce/refund-disputes` 与 `POST /api/v1/admin/commerce/orders/{orderId}/resolve-refund-dispute` 裁决完成退款或驳回争议并解冻。

请求示例（发起钱包即时充电）：

```http
POST /api/v1/monetization/charges HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "recipientUid": 2001,
  "workKind": "video",
  "workId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
  "amountCents": 1000,
  "currency": "CNY",
  "payMode": "wallet",
  "anonymous": false,
  "message": "Great work!",
  "idempotencyKey": "charge-20261208-001"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "charge": {
      "orderId": "0194a301-1100-7000-8a01-112233445566",
      "buyerAccountId": "acct-buyer-1",
      "buyerUid": 1001,
      "recipientAccountId": "acct-creator-1",
      "recipientUid": 2001,
      "workKind": "video",
      "workId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
      "amountCents": 1000,
      "platformFeeCents": 150,
      "netCents": 850,
      "currency": "CNY",
      "payMode": "wallet",
      "status": "settled",
      "anonymous": false,
      "message": "Great work!",
      "txId": "0194a301-1101-7000-8a02-112233445566",
      "splitApplied": false,
      "monthKey": "2026-12",
      "createdAt": 1796689989000,
      "settledAt": 1796689989000
    },
    "buyerBalanceAfter": 9000,
    "idempotent": false
  }
}
```

### 创作者包月赞助与统一权益聚合守卫（`commerce.entitlements@1`）

- **档位与订阅状态机**：创作者通过 `POST/GET/PATCH/DELETE /api/v1/creator/sponsorship-tiers` 管理最多 `maxSponsorshipTiers` 个按 `rank` 递进的档位，并可按档位开启 `allowOriginalDownload`。粉丝通过 `POST /api/v1/creators/{uid}/sponsorships` 扣款订阅或升级。
- **后台自动续费与宽限期**：重任务 `monetization.sponsorship-sweep` 每 15 分钟扫描到期 `active` 订阅——若开启 `autoRenew` 且余额充足则自动扣款顺延 30 天，否则进入 `grace_period` 并在 `sponsorshipGraceDays` 天内继续保留赞助访问权限，宽限期届满后流转为 `expired`。
- **无环权益聚合单元**：独立上层单元 `domains.monetization.entitlements` 消费 `monetization.store@1` 并接收被动提供方槽 `commerce.entitlement-providers@1`（如 `storefront` 的 VIP 与专栏/课程付费提供方），按“作者本人直通 → 试看预览放行 → 创作者赞助档位 `rank` 匹配 → 被动提供方依次裁决”的顺序对外输出 `commerce.entitlements@1.0.0`。

### 平台流量分成月度激励批结算

- **反作弊校准与精确分池**：管理端通过 `POST /api/v1/admin/monetization/incentives/telemetry` 写入月度作品指标后，经由月度计划任务 `monetization.incentive-settlement` 或 `POST /api/v1/admin/monetization/incentives/runs` 触发结算。算法按 `effectiveCompletionSeconds * incentiveWatchWeight + weightedInteractions * incentiveInteractionWeight` 计算原始质量分，调用可选端口 `riskcontrol.trust-signals@1.EvaluateWorkTrust` 乘以 `[0, 1]` 区间反作弊系数 `FraudFactor`，剔除低于 `incentiveMinQualityScore` 的作品后，用大整数最大余数法无损分配 `incentivePoolCentsPerPeriod` 奖金池，再按作品生效中的联合分账协议入账并固化月度账单。

### 多创作者联合投稿分账协议与全员确认

- **校验与握手生效**：`PUT /api/v1/creator/works/{workKind}/{workId}/split-agreement` 校验收款方唯一且 `sum(shareBps) == 10000`；当 `workKind == "video"` 且装配 `videos.access@1` 时，自动核验所有收款方均为作品主作者或已接受协作的联合创作者。发起人自动标记已接受，其余共创者通过 `POST /api/v1/me/split-agreements/{agreementId}/respond` 响应 `accept` 或 `reject`。仅在全员接受后，新协议在单事务内原子升为 `active` 并替代旧协议，此后该作品的充电打赏、托管释放与流量激励均自动按基点最大余数法无损分账并记入 `monetization-split-ledger`。

## 错误示范与排障

### 使用 Cookie 或 PAT 调用管理端钱包充值或激励结算端点

- **错误写法**：浏览器控制台携带 `Cookie: dokidoki_session=...` 或 `Authorization: Bearer dk_pat_...` 调用 `POST /api/v1/admin/commerce/wallets/1001/credit`、`POST /api/v1/admin/monetization/incentives/telemetry`、`POST /api/v1/admin/monetization/incentives/runs` 或 `GET /api/v1/admin/monetization/incentives/runs`。
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "auth.bearer_required",
      "message": "A direct session bearer token is required for this endpoint."
    }
  }
  ```
- **原因与正确写法**：资金充值与激励池批结算属于高危商业管理操作，四个管理端点统一由 `RequireBearerOnly` 守卫并直查主库角色权限。管理客户端必须使用内存态管理会话令牌置于 `Authorization: Bearer <session-token>` 请求头。

### 支付回调签名不匹配、时间戳超窗或金额被篡改

- **错误写法**：网关回调 `POST /api/v1/commerce/payments/callback` 遗漏 `X-Payment-Signature`/`X-Payment-Timestamp`，或签名原文未按 `<timestamp>.<rawBody>` 拼接，或回调 JSON 中的 `amountCents` 与待结算订单不一致。
- **错误响应（`401 Unauthorized` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "monetization.invalid_callback_signature",
      "message": "Payment callback signature or timestamp is invalid or expired."
    }
  }
  ```
- **原因与正确写法**：当运行配置 `callbackSignatureRequired=true` 时，必须先在控制台配置非空敏感键 `callbackSecretKey`（否则返回 `503 monetization.callback_unavailable`），按原始字节流计算 HMAC-SHA256 并在 300 秒内投递；回调金额与币种必须与原待支付订单严格一致，否则拒收并返回 `409 monetization.amount_mismatch`。

### 联合分账基点总和不为 `10000` 或包含非共创成员

- **错误写法**：提交 `PUT /api/v1/creator/works/video/{workId}/split-agreement` 时传入 `[{"uid": 1001, "shareBps": 6000}, {"uid": 1002, "shareBps": 3000}]`（合计 9000），或填入未接受协作邀请的第三方账号。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "monetization.invalid_split_rules",
      "message": "Split rules must contain unique recipients with positive shares summing strictly to 10000 basis points."
    }
  }
  ```
- **原因与正确写法**：前端提交前应校验全部参与方为正整数基点且总和严格等于 `10000`（`100.00%`），且对于视频作品需先完成联合投稿邀请与接受流程（否则返回 `422 monetization.invalid_split_participant`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `monetization.invalid_callback_signature` | `401` | 支付回调签名无效、缺失或时间戳超出防重放窗口 | 检查共享密钥、`X-Payment-Timestamp` 时钟同步与原始请求体拼接方式 |
| `monetization.forbidden` | `403` | 访问或操作不属于当前账号的充电单、赞助档位、订阅或分账协议 | 校验当前登录主体身份，隐藏非本人管理入口 |
| `monetization.order_not_found` | `404` | 查询或回调结算的目标 `orderId` 不存在 | 核对订单号并刷新订单列表 |
| `monetization.escrow_not_found` | `404` | 托管释放或退款引用的 `escrowId` 不存在 | 校验关联托管单号 |
| `monetization.tier_not_found` | `404` | 订阅、更新或删除的 `tierId` 不存在或不属于目标创作者 | 重新拉取该创作者最新赞助档位列表 |
| `monetization.sponsorship_not_found` | `404` | 取消或续费的 `sponsorshipId` 不存在 | 刷新我的赞助列表 |
| `monetization.split_agreement_not_found` | `404` | 目标作品尚无分账协议或指定的 `agreementId` 不存在 | 引导主作者创建新的联合分账协议 |
| `monetization.user_not_found` | `404` | 路径或请求体中的正整数 `uid` 对应账号不存在 | 提示目标用户不存在 |
| `monetization.work_not_found` | `404` | 创建视频分账协议时关联的 `workId` 在视频目录中不存在 | 确认作品 ID 有效后再提交 |
| `monetization.idempotency_conflict` | `409` | 相同 `idempotencyKey` 被复用于金额、币种或收款方不同的请求 | 为每次新的交易意图生成全新唯一幂等键 |
| `monetization.insufficient_funds` | `409` | 钱包预付可用余额 `balanceCents` 低于本次交易扣款金额 | 引导用户先充值预付钱包再重试 |
| `monetization.invalid_order_state` | `409` | 支付回调尝试变更非法状态的订单，或对非 `refund_disputed` 订单执行争议裁决 | 查询订单当前状态，勿对终结态订单重复结算 |
| `monetization.amount_mismatch` | `409` | 支付回调中的金额或币种与系统记录的待支付订单不一致 | 拒绝入账并人工核对支付网关对账单 |
| `monetization.invalid_escrow_state` | `409` | 托管余额不足或托管已全部释放/退款 | 刷新托管状态确认剩余可操作金额 |
| `monetization.tier_limit_reached` | `409` | 创作者名下赞助档位数量已达 `maxSponsorshipTiers` 上限 | 复用或删除闲置档位后再新增 |
| `monetization.tier_rank_conflict` | `409` | 同一创作者下已有其他赞助档位占用该 `rank` 序号 | 指定未被占用的正整数档位等级序号 |
| `monetization.tier_inactive` | `409` | 尝试订阅或续费的赞助档位已被创作者停用 | 引导用户切换至该创作者其他启用中的档位 |
| `monetization.tier_has_active_subscribers` | `409` | 尝试删除仍有生效中或宽限期订阅者的赞助档位 | 改用 `PATCH` 将档位 `active` 设为 `false` 停止新订 |
| `monetization.invalid_split_state` | `409` | 对非 `pending_acceptance` 状态的分账协议执行接受或拒绝 | 刷新分账协议最新状态 |
| `monetization.invalid_input` | `422` | 必填字段缺失、工作类型非法、留言超 200 字、不支持的回调状态或争议裁决动作 | 按接口契约修正输入字段 |
| `monetization.invalid_amount` | `422` | 金额非正整数 | 传入大于 0 的整数最小货币单位 |
| `monetization.invalid_currency` | `422` | 币种非 3 位大写 ISO-4217 代码 | 传入如 `CNY`、`USD` 等合法币种代码 |
| `monetization.invalid_idempotency_key` | `422` | `idempotencyKey` 为空或超过 128 字符 | 生成非空且长度不超限的幂等键 |
| `monetization.charge_amount_out_of_range` | `422` | 单次充电金额低于 `minChargeCents` 或高于 `maxChargeCents` | 调整金额至运行配置允许区间内 |
| `monetization.cannot_tip_self` | `422` | 用户尝试向自己的账号发起充电打赏 | 对本人页面隐藏充电按钮 |
| `monetization.cannot_sponsor_self` | `422` | 用户尝试订阅自己的创作者包月赞助 | 对本人主页隐藏赞助订阅入口 |
| `monetization.invalid_pagination` | `422` | `page`、`pageSize`、`limit` 或 `sortBy` 参数非法或越界 | 重置为合法分页参数 |
| `monetization.invalid_period_key` | `422` | 周期或月份参数不符合 `YYYY-MM` 格式 | 传入规范化月份键如 `2026-12` |
| `monetization.invalid_split_rules` | `422` | 分账规则为空、收款方重复、含非正基点或总和不等于 `10000` | 调整各共创者基点使其严格合计为 `10000` |
| `monetization.invalid_split_participant` | `422` | 分账规则包含非该视频主作者或未接受邀请的第三方账号 | 先通过联合投稿确认共创成员身份 |
| `monetization.invalid_uid` | `422` | 路径或请求体中的用户 `uid` 非正整数 | 传入正整数公开 UID |
| `monetization.rate_limited` | `429` | 触发 `admission.Guarded` 账号级频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数退避重试 |
| `monetization.feature_disabled` | `503` | 运行配置 `monetization` 命名空间的 `enabled` 为 `false` | 提示商业化功能暂未开放 |
| `monetization.callback_unavailable` | `503` | 启用回调验签但未配置 `callbackSecretKey` 或结算适配器未就绪 | 在控制台配置回调签名密钥后重试 |
| `monetization.service_unavailable` | `503` | 存储层或账号目录服务暂时不可用 | 提示服务繁忙，稍后重试 |
