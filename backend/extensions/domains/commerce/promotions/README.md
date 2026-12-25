# 品牌商单撮合与自助原生推广（`domains.promotions`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 官方品牌商单撮合（需求发布、创作者报价签约、基于 `commerce.settlement@1` 的托管资金冻结/验收放款/争议仲裁、逾期自动验收及作品「含商业推广」不可撤回强制披露锁）与自助原生信息流推广投放（`promo-creative` 素材直传、预算托管冻结与未耗退款、审核上下架、定向频控、青少年/VIP 零推广屏蔽、HMAC 签名曝光令牌防重放扣费及用户负反馈隐藏），对外提供 `promotions.feed-injector@1` 与 `promotions.disclosures@1` 跨叶窄端口。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/brand-deals/briefs` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 品牌方发布官方商单需求，配置预算区间、目标作品类型/分区与商业披露文案 |
| `GET /api/v1/brand-deals/briefs` | `Optional`（传 `mine=true` 需已登录） | 只读 | 分页浏览开放中的商单需求，支持按 `status`、`partition`、`kind` 与 `mine` 筛选 |
| `GET /api/v1/brand-deals/briefs/{briefId}` | `Optional` | 只读 | 查询单条商单需求详情 |
| `PATCH /api/v1/brand-deals/briefs/{briefId}` | `RequireActiveSession`（仅需求发布方；Cookie 写校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 修改商单需求信息或切换状态（`open` / `closed` / `archived`） |
| `POST /api/v1/brand-deals/briefs/{briefId}/quotes` | `RequireActiveSession`（不可报价本人需求） | 非幂等 · `admission.Guarded` 限流 | 创作者对开放中的商单需求提交报价与合作提案，生成 `quoted` 商单 |
| `GET /api/v1/brand-deals` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号作为品牌方或创作者参与的商单，支持 `role`、`briefId`、`status` |
| `GET /api/v1/brand-deals/{dealId}` | `RequireSession`（仅商单双方） | 只读 · `Cache-Control: no-store` | 查询单笔商单状态、托管编号、交付作品与商业披露锁定信息 |
| `POST /api/v1/brand-deals/{dealId}/fund` | `RequireActiveSession`（仅品牌方） | 强幂等（按 `dealId` 幂等冻结）· 写审计 | 签约并调用 `commerce.settlement@1.FreezeEscrow` 冻结商单全额托管资金 |
| `POST /api/v1/brand-deals/{dealId}/submit-deliverable` | `RequireActiveSession`（仅创作者） | 单次原子绑定 · `admission.Guarded` 限流 | 绑定交付作品 `(workKind, workId)`，原子写入锁定披露记录并设定自动验收截止时间 |
| `POST /api/v1/brand-deals/{dealId}/accept` | `RequireActiveSession`（仅品牌方） | 强幂等（按 `dealId` 幂等放款）· 写审计 | 验收交付作品，调用 `ReleaseEscrow` 扣除平台抽成并结算给创作者（联动分账账本） |
| `POST /api/v1/brand-deals/{dealId}/dispute` | `RequireActiveSession`（商单双方） | 状态机保护 · `admission.Guarded` 限流 | 对托管中或已交付商单发起争议仲裁，暂停到期自动验收 |
| `POST /api/v1/brand-deals/{dealId}/cancel` | `RequireActiveSession`（仅品牌方，交付前） | 强幂等 · 写审计 | 交付前取消商单；若已冻结托管资金，调用 `RefundEscrow` 全额退回品牌钱包 |
| `GET /api/v1/admin/brand-deals` | `RequirePermission` + `admin.commerce.promotions.write` | 只读 · `Cache-Control: no-store` | 管理端按 `status`（如 `disputed`）与 `briefId` 分页检索全站商单队列 |
| `GET /api/v1/admin/brand-deals/briefs` | `RequirePermission` + `admin.commerce.promotions.write` | 只读 · `Cache-Control: no-store` | 管理端分页浏览全部品牌商单需求（含已关闭与已归档需求） |
| `POST /api/v1/admin/brand-deals/briefs/{briefId}/takedown` | `RequirePermission` + `admin.commerce.promotions.write` | 幂等 · 写审计 | 管理端强制下架关闭违规品牌商单需求 |
| `GET /api/v1/admin/brand-deals/{dealId}` | `RequirePermission` + `admin.commerce.promotions.write` | 只读 · `Cache-Control: no-store` | 管理端在二次提权裁决前核对商单品牌方、创作者、托管金额与争议详情 |
| `POST /api/v1/admin/brand-deals/{dealId}/resolve` | `RequireBearerOnly` + `admin.commerce.promotions.write`（`Bearer-Only` 提权会话直查主库） | 状态机保护 · 写审计 | 管理员对 `disputed` 商单执行 `release`（放款创作者）或 `refund`（退款品牌方） |
| `POST /api/v1/promotions/creative-upload-sessions` | `RequireActiveSession`（校验签发来源） | 非幂等 · `admission.Signing` 限流 | 签发 `promo-creative` 推广素材封面直传授权会话 |
| `POST /api/v1/promotions/campaigns` | `RequireActiveSession` | 非幂等 · 写审计 | 创建原生信息流推广计划并全额冻结预算托管（开启审核时进入 `pending_review`） |
| `GET /api/v1/promotions/campaigns` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前广告主自有推广计划及消耗/曝光/点击汇总 |
| `GET /api/v1/promotions/campaigns/{campaignId}` | `RequireSession`（仅广告主本人） | 只读 · `Cache-Control: no-store` | 查询单条推广计划详情与剩余预算 |
| `PATCH /api/v1/promotions/campaigns/{campaignId}` | `RequireActiveSession`（仅广告主本人） | 幂等 · `admission.Guarded` 限流 | 更新定向、出价、排期或素材字段；修改素材在开启审核时重新进入 `pending_review` |
| `POST /api/v1/promotions/campaigns/{campaignId}/pause` | `RequireActiveSession`（仅广告主本人） | 状态机保护 · `admission.Guarded` 限流 | 暂停 `active` 推广计划 |
| `POST /api/v1/promotions/campaigns/{campaignId}/resume` | `RequireActiveSession`（仅广告主本人） | 状态机保护 · `admission.Guarded` 限流 | 恢复仍有足够剩余预算且未过期的 `paused` 推广计划 |
| `POST /api/v1/promotions/campaigns/{campaignId}/complete` | `RequireActiveSession`（仅广告主本人） | 强幂等（先冻状态后退款）· 写审计 | 终止推广计划并调用 `RefundEscrow` 退回剩余未消耗预算（`budgetCents - spentCents`） |
| `GET /api/v1/admin/promotions/campaigns` | `RequirePermission` + `admin.commerce.promotions.write` | 只读 · `Cache-Control: no-store` | 管理端按状态与 `advertiserUid` 分页查看全站推广计划审核队列 |
| `POST /api/v1/admin/promotions/campaigns/{campaignId}/approve` | `RequirePermission` + `admin.commerce.promotions.write` | 状态机保护 · 写审计 | 管理员审核通过 `pending_review` 推广计划并置为 `active` |
| `POST /api/v1/admin/promotions/campaigns/{campaignId}/reject` | `RequirePermission` + `admin.commerce.promotions.write` | 强幂等 · 写审计 | 管理员驳回 `pending_review` 推广计划并全额退回托管冻结预算 |
| `POST /api/v1/admin/promotions/campaigns/{campaignId}/pause` | `RequirePermission` + `admin.commerce.promotions.write` | 状态机保护 · 写审计 | 管理员紧急暂停违规投放中的 `active` 推广计划 |
| `POST /api/v1/promotions/events` | `Optional` | 按签名令牌+事件类型唯一去重 · `admission.Interaction` 限流 | 验签 `impressionToken` 并上报 `impression` 或 `click`，原子扣减预算并检测耗尽 |
| `POST /api/v1/promotions/feedback` | `RequireActiveSession` | 按 `(viewer, scope, targetValue)` 幂等 upsert | 观众提交负反馈规则，立即在信息流注入中屏蔽对应素材、计划、广告主或类目 |
| `GET /api/v1/promotions/feedback` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号已生效的推广负反馈屏蔽列表 |
| `DELETE /api/v1/promotions/feedback/{feedbackId}` | `RequireSession` | 非幂等（不存在返回 `404`） | 移除单条推广负反馈屏蔽规则 |

## 能力详解与调用示例

### 官方品牌商单托管闭环与作品强制商业披露

- **完整状态机与资金流**：
  1. 品牌方调用 `POST /api/v1/brand-deals/briefs` 发布需求（预算单位为货币最小整数单位分/Cent，默认币种 `CNY`，未传 `disclosureLabel` 时自动取本地化默认标签「含商业推广」）；
  2. 创作者调用 `POST /api/v1/brand-deals/briefs/{briefId}/quotes` 提交报价，生成 `quoted` 状态商单；
  3. 品牌方调用 `POST /api/v1/brand-deals/{dealId}/fund` 签约并通过 `commerce.settlement@1.FreezeEscrow` 冻结全额资金（托管编号 `bdeal:<dealId>`），商单进入 `escrow_funded`；
  4. 创作者发布作品后调用 `POST /api/v1/brand-deals/{dealId}/submit-deliverable` 提交 `(workKind, workId)`（`workKind` 支持 `video`、`moment`、`article`、`visual_work`）。服务端在同一数据存储事务内向 `promotions-work-disclosures` 写入唯一键 `<workKind>:<workId>` 的永久锁定记录（`locked: true`），立即失效 L1 `hotcache` 缓存并写入 `autoAcceptAt = now + brandDealAutoAcceptDays`；
  5. 品牌方调用 `POST /api/v1/brand-deals/{dealId}/accept` 验收，或由后台重任务 `promotions.auto-accept` 在超过 `autoAcceptAt` 后自动验收，调用 `ReleaseEscrow` 附带 `WorkKind`/`WorkID` 与 `brandDealCommissionBps`（默认 `1000` 即 `10%`）完成放款与合创分账；若任一方发起 `dispute`，自动验收暂停并由具备 `admin.commerce.promotions.write` 权限的管理员先完成二次提权获取短期 `Bearer` 令牌，再通过 `RequireBearerOnly` 隔离路由 `POST /api/v1/admin/brand-deals/{dealId}/resolve` 裁决放款或退款。
- **跨叶强制披露查询**：内容域消费 `promotions.disclosures@1.BatchWorkDisclosures(ctx, keys)`，所有已绑定作品持续返回 `containsCommercialPromotion: true`、`locked: true` 与锁定标签，验收后仍不可撤销。

请求示例（提交商单交付作品）：

```http
POST /api/v1/brand-deals/0194a301-1111-7000-8000-000000000001/submit-deliverable HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "workKind": "video",
  "workId": "0194a300-2222-7000-8000-000000000002"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "deal": {
      "dealId": "0194a301-1111-7000-8000-000000000001",
      "briefId": "0194a300-0001-7000-8000-000000000001",
      "brandAccountId": "brand-acc-1",
      "brandName": "Doki Studio",
      "creatorAccountId": "creator-acc-1",
      "creatorUid": 2001,
      "quotedCents": 50000,
      "currency": "CNY",
      "status": "submitted",
      "escrowId": "bdeal:0194a301-1111-7000-8000-000000000001",
      "deliverableWorkKind": "video",
      "deliverableWorkId": "0194a300-2222-7000-8000-000000000002",
      "disclosureLabel": "含商业推广",
      "disclosureLocked": true,
      "submittedAt": 1765152000000,
      "autoAcceptAt": 1765756800000,
      "createdAt": 1765148400000,
      "updatedAt": 1765152000000
    },
    "workKey": "video:0194a300-2222-7000-8000-000000000002",
    "disclosure": {
      "containsCommercialPromotion": true,
      "disclosureLabel": "含商业推广",
      "brandDealId": "0194a301-1111-7000-8000-000000000001",
      "brandName": "Doki Studio",
      "locked": true
    }
  }
}
```

### 自助原生信息流推广、频控注入与签名事件扣费

- **素材直传与预算托管**：
  1. 先调用 `POST /api/v1/promotions/creative-upload-sessions` 传入 `contentType`（仅限 `image/*`）获取 `promo-creative` 直传授权与 `assetKey`；
  2. 完成直传后调用 `POST /api/v1/promotions/campaigns` 携带 `coverKey`、`billingModel`（`cpm` 或 `cpc`）、`bidCents` 与 `budgetCents`（不得低于 `minCampaignBudgetCents`，且 `cpm` 出价不得低于 `minCpmCents`）。服务端通过 `FreezeEscrow` 冻结全额预算（托管编号 `promo:<campaignId>`），当 `requireCampaignReview=true` 时进入 `pending_review`，管理员审核通过后进入 `active`；
  3. 推广终止调用 `POST /api/v1/promotions/campaigns/{campaignId}/complete`（或被审核驳回 `reject`）时，服务端先原子冻结计划状态再计算未消耗余额并调用 `RefundEscrow` 原路退回钱包。
- **信息流注入与负反馈过滤（`promotions.feed-injector@1.SelectSlots`）**：
  - 青少年模式（`youthOnly && suppressAdsInYouthMode`）、VIP 会员（`viewerIsVIP && suppressAdsForVip`）或当页自然条目不足 `adInjectEveryNOrganic` 时直接返回空切片；
  - 过滤有效排期且剩余预算覆盖单次最小计费步长的 `active` 计划，排除已出现自然作品、屏蔽作者/标签/话题、用户 `promotions-negative-feedback`（按 `creative` / `campaign` / `advertiser` / `category`）及 `promotions-viewer-freq` 单计划日上限与跨计划总日上限；
  - 在 `N, 2*N, ...` 确定性位置最多注入 `maxAdsPerPage` 张卡片，强制附带 `badge: "sponsored"`、披露文本及 24 小时有效的 HMAC-SHA256 签名 `impressionToken`。
- **防重放事件扣费（`POST /api/v1/promotions/events`）**：
  - 校验 `impressionToken` 的 HMAC 签名、过期时间与登录态绑定；以 `<tokenId>:<eventType>` 为唯一 `eventId` 落库去重，同一令牌至多产生一次 `impression` 与一次 `click`，重复重放返回 `deduplicated: true, chargedCents: 0`；
  - `cpm` 仅在 `impression` 扣费（单次步长 `ceil(bidCents / 1000)`），`cpc` 仅在 `click` 扣费（单次 `bidCents`），原子条件 `$expr: spentCents + cost <= budgetCents` 保证永不超扣，剩余不足单次步长时自动转入 `exhausted`。

请求示例（上报曝光扣费事件）：

```http
POST /api/v1/promotions/events HTTP/1.1
Content-Type: application/json

{
  "impressionToken": "v1.<base64url-payload>.<base64url-hmac-sha256>",
  "eventType": "impression"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "eventId": "0194a310-0001-7000-8000-000000000010:impression",
    "campaignId": "0194a305-0001-7000-8000-000000000005",
    "creativeId": "0194a305-0002-7000-8000-000000000006",
    "eventType": "impression",
    "recorded": true,
    "deduplicated": false,
    "chargedCents": 1,
    "remainingBudgetCents": 999,
    "campaignStatus": "active"
  }
}
```

## 错误示范与排障

### 伪造或篡改 `impressionToken` 上报扣费事件

- **错误写法**：客户端自行拼接 `campaignId` 或篡改 `impressionToken` 载荷后调用 `POST /api/v1/promotions/events`。
  ```http
  POST /api/v1/promotions/events HTTP/1.1
  Content-Type: application/json

  {
    "impressionToken": "v1.eyJjIjoiZmFrZSJ9.invalid-signature",
    "eventType": "click"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "promotions.invalid_impression_token",
      "message": "The promotion impression token is missing or invalid."
    }
  }
  ```
- **原因与正确写法**：服务端仅受理 `SelectSlots` 签发且通过 HMAC-SHA256 验签与观众一致性校验的 `impressionToken`；客户端须原样透传信息流响应中的 `impressionToken`，超过 24 小时有效期将返回 `409 promotions.expired_impression_token`。

### 作品交付后尝试直接取消商单或重复绑定同一作品

- **错误写法**：
  1. 创作者已调用 `submit-deliverable` 后，品牌方再调用 `POST /api/v1/brand-deals/{dealId}/cancel`；
  2. 创作者将已绑定至商单 A 的同一 `(workKind, workId)` 再次提交至商单 B。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "promotions.invalid_deal_state",
      "message": "The brand deal state does not permit this operation."
    }
  }
  ```
- **原因与正确写法**：作品交付后商单不可单方取消，品牌方应调用 `accept` 验收放款或调用 `dispute` 提交争议由管理员裁决；每件作品在 `promotions-work-disclosures` 仅允许绑定一笔商业推广商单，重复提交返回 `409 promotions.work_already_disclosed`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `promotions.service_unavailable` | `503` | 存储未就绪或内部持久化故障 | 稍后重试并提示服务暂不可用 |
| `promotions.settlement_unavailable` | `503` | 托管清结算端口未接入或暂时不可用 | 提示资金托管服务维护中，稍后重试 |
| `promotions.upload_unavailable` | `503` | 素材直传签发服务未配置或调用失败 | 提示上传通道暂不可用，稍后重试 |
| `promotions.disabled` | `503` | 运行配置 `promotions.enabled=false` | 隐藏或置灰商单与推广入口 |
| `promotions.native_ads_disabled` | `503` | 运行配置 `promotions.nativeAdsEnabled=false` | 提示自助原生推广功能暂未开放 |
| `promotions.rate_limited` | `429` | 触发接口写限流或签发限流 | 按 `Retry-After` 响应头退避等待后重试 |
| `promotions.origin_denied` | `403` | 素材上传会话请求来源不在签发白名单内 | 使用受信任站点域名发起上传签发请求 |
| `promotions.invalid_input` | `422` | 必填字段缺失、超长、分页参数越界或枚举非法 | 校验表单输入字段并高亮错误项 |
| `promotions.invalid_currency` | `422` | `currency` 不是合法 3 位 ISO-4217 代码 | 传入如 `CNY`、`USD` 等标准三字码 |
| `promotions.invalid_budget` | `422` | 预算区间倒挂、非正数或低于 `minCampaignBudgetCents` / 单次计费步长 | 提高预算至配置最低门槛以上 |
| `promotions.invalid_bid` | `422` | `cpm` 出价低于 `minCpmCents` 或 `cpc` 出价小于等于 `0` | 调整出价至最低门槛以上 |
| `promotions.invalid_schedule` | `422` | 截止时间已过期、排期 `endAt <= startAt` 或尝试恢复已过期计划 | 修正开始与结束时间戳 |
| `promotions.invalid_landing_url` | `422` | `landingUrl` 含危险协议（如 `javascript:`）或格式非法 | 仅填写 `http(s)://` 地址或 `/` 开头站内路径 |
| `promotions.invalid_work_ref` | `422` | `workKind` 不在允许集合或 `targetKind`/`targetId` 未成对提供 | 选择合法作品类型并填写完整作品标识 |
| `promotions.brief_not_found` | `404` | 指定 `briefId` 不存在 | 刷新商单需求列表 |
| `promotions.brief_not_open` | `409` | 需求已关闭、归档或已过 `deadlineAt` 截止时间 | 提示该需求已停止接单 |
| `promotions.self_quote_not_allowed` | `422` | 品牌方尝试对本人发布的需求提交创作者报价 | 仅允许其他创作者账号提交报价 |
| `promotions.deal_not_found` | `404` | 指定 `dealId` 不存在 | 刷新商单列表 |
| `promotions.deal_forbidden` | `403` | 非需求发布方或非商单参与方尝试读写/操作 | 仅对有权限的参与方展示操作按钮 |
| `promotions.invalid_deal_state` | `409` | 商单当前状态不允许执行冻结、交付、验收、争议、取消或裁决 | 重新拉取商单最新状态并刷新界面 |
| `promotions.work_already_disclosed` | `409` | 目标作品 `<workKind>:<workId>` 已绑定其他商业推广商单 | 更换尚未绑定商单的作品提交交付 |
| `promotions.insufficient_balance` | `409` | 钱包余额不足，无法冻结商单或推广预算托管资金 | 引导用户先充值钱包再发起冻结 |
| `promotions.campaign_not_found` | `404` | 指定 `campaignId` 不存在 | 刷新推广计划列表 |
| `promotions.campaign_forbidden` | `403` | 非计划所属广告主尝试查看、编辑、启停或终止计划 | 核对登录账号权限 |
| `promotions.invalid_campaign_state` | `409` | 计划状态不允许当前编辑、暂停、恢复、审核或终止动作 | 刷新计划最新状态后重试允许操作 |
| `promotions.invalid_feedback_scope` | `422` | `scope` 不属于 `creative`、`campaign`、`advertiser`、`category` | 修正负反馈维度枚举值 |
| `promotions.feedback_not_found` | `404` | 指定 `feedbackId` 不存在或不属于当前账号 | 刷新负反馈列表 |
| `promotions.invalid_event_type` | `422` | `eventType` 不是 `impression` 或 `click` | 修正事件上报类型 |
| `promotions.invalid_impression_token` | `422` | `impressionToken` 缺失、格式非法、HMAC 验签失败或与登录观众不匹配 | 仅透传信息流下发的原始令牌 |
| `promotions.expired_impression_token` | `409` | `impressionToken` 已超过 24 小时有效期 | 丢弃过期上报事件，不再重试 |
| `promotions.budget_exhausted` | `409` | 推广计划剩余预算不足单次计费步长，无法恢复投放 | 新建计划或结束当前已耗尽计划 |
