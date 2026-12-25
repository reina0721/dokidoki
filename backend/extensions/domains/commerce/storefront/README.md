# 平台会员、付费内容、装扮商城与商品橱窗（`domains.storefront`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 平台大会员订阅与自动续费宽限期、月度硬币与满减券自动发放、付费专栏/视频课程/单次点播（PPV）与试看章节及学习进度、装扮商城套装限量库存与联名创作者分账、创作者实体周边及数字商品橱窗的库存预占与履约下载，向全站贡献 `commerce.entitlement-providers@1` 播放画质与付费准入判定、`analytics.collectors@1` 商业指标采集、`jobs.heavy-handlers@1` / `jobs.heavy-schedules@1` 周期巡检及重试任务，并经由 `commerce.settlement@1`、`decorations.grants@1`、`growth.coins@1`、`storage.objects@1` 等窄端口与兄弟扩展协作。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/vip/plans` | `Optional` | 只读 | 列出全部启用中的平台大会员套餐 |
| `GET /api/v1/admin/vip/plans` | `RequirePermission` + `admin.commerce.vip.write` | 只读 · `Cache-Control: no-store` | 管理端列出全部大会员套餐（含停用项） |
| `POST /api/v1/admin/vip/plans` | `RequirePermission` + `admin.commerce.vip.write`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建大会员套餐定义 |
| `PATCH /api/v1/admin/vip/plans/{planId}` | `RequirePermission` + `admin.commerce.vip.write`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 局部更新大会员套餐价格、月度权益或启停状态 |
| `DELETE /api/v1/admin/vip/plans/{planId}` | `RequirePermission` + `admin.commerce.vip.write`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定大会员套餐 |
| `GET /api/v1/admin/vip/subscriptions/{uid}` | `RequirePermission` + `admin.commerce.vip.write` | 只读 · `Cache-Control: no-store` | 管理端按 UID 查询指定用户大会员订阅与权益状态 |
| `POST /api/v1/admin/vip/subscriptions/{uid}/grant` | `RequireBearerOnly` + `admin.commerce.vip.write`（高危） | 非幂等 · 写审计 | 客服发放、顺延或撤销指定用户大会员权益 |
| `GET /api/v1/admin/paid-offerings` | `RequirePermission` + `admin.commerce.mall.write` | 只读 · `Cache-Control: no-store` | 管理端分页浏览全部创作者付费内容 |
| `POST /api/v1/admin/paid-offerings/{offeringId}/takedown` | `RequirePermission` + `admin.commerce.mall.write`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 下架归档违规付费内容并保全已购用户权益 |
| `GET /api/v1/admin/showcase/products` | `RequirePermission` + `admin.commerce.mall.write` | 只读 · `Cache-Control: no-store` | 管理端分页浏览全部创作者橱窗商品 |
| `POST /api/v1/admin/showcase/products/{productId}/takedown` | `RequirePermission` + `admin.commerce.mall.write`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 强制下架违规创作者橱窗商品 |
| `GET /api/v1/me/vip` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号大会员订阅状态及生效播放画质策略 |
| `POST /api/v1/me/vip/subscribe` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 凭 `idempotencyKey` 幂等 · `admission.Guarded` · 写审计 | 开通或续期大会员并触发当月硬币与优惠券发放 |
| `POST /api/v1/me/vip/cancel` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 关闭自动续费（默认保留已购周期至到期，传 `immediate=true` 立即失效） |
| `GET /api/v1/me/coupons` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号优惠券，支持 `status=all\|available\|used\|expired` |
| `POST /api/v1/creator/paid-offerings` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 创作者创建付费专栏、视频课程或单次点播（PPV） |
| `GET /api/v1/creator/paid-offerings` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页列出当前创作者名下的全部付费内容 |
| `PATCH /api/v1/creator/paid-offerings/{offeringId}` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等 | 创作者更新自有付费内容元信息、状态与章节列表 |
| `DELETE /api/v1/creator/paid-offerings/{offeringId}` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 | 无购买记录时删除，存在已购用户时自动归档以保全已购权益 |
| `GET /api/v1/paid-offerings` | `Optional` | 只读 | 分页浏览已发布的付费内容，附带当前访问者是否已购与大会员折后价 |
| `GET /api/v1/paid-offerings/{offeringId}` | `Optional` | 只读 | 查询付费内容详情、有效价格及每章 `isTrialPreview` 与 `locked` 标记 |
| `POST /api/v1/paid-offerings/{offeringId}/purchase` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 凭 `idempotencyKey` 幂等 · `admission.Guarded` · 写审计 | 购买付费内容（支持大会员价、叠加优惠券及联合创作分成自动结算） |
| `GET /api/v1/me/paid-offerings` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页列出当前账号已购付费内容及对应课程学习进度 |
| `PUT /api/v1/me/courses/{offeringId}/progress` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等 | 上报单章播放/阅读位置与完成状态并重算课程完成百分比 |
| `GET /api/v1/me/courses/{offeringId}/progress` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号在指定课程的学习进度 |
| `GET /api/v1/mall/decorations` | `Optional` | 只读 | 分页浏览上架中的装扮商城套装与限量单品 |
| `GET /api/v1/mall/decorations/{skuId}` | `Optional` | 只读 | 查询单个装扮商城 SKU 详情、剩余库存与大会员价 |
| `POST /api/v1/mall/decorations/{skuId}/purchase` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 凭 `idempotencyKey` 幂等 · `admission.Guarded` · 写审计 | 购买装扮商城 SKU（原子扣减限量库存、联名分账并异步重试发奖） |
| `GET /api/v1/me/mall/orders` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号的装扮商城订单与发放明细 |
| `GET /api/v1/admin/mall/decorations` | `RequirePermission` + `admin.commerce.mall.write` | 只读 · `Cache-Control: no-store` | 管理端分页列出全部装扮商城 SKU（含下架项） |
| `POST /api/v1/admin/mall/decorations` | `RequirePermission` + `admin.commerce.mall.write`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 创建装扮商城套装/限量/联名 SKU |
| `PATCH /api/v1/admin/mall/decorations/{skuId}` | `RequirePermission` + `admin.commerce.mall.write`（Cookie 写校验 `Origin`） | 幂等 · 写审计 | 更新装扮商城 SKU 价格、库存上限、联名分成或上架状态 |
| `DELETE /api/v1/admin/mall/decorations/{skuId}` | `RequirePermission` + `admin.commerce.mall.write`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 删除指定装扮商城 SKU |
| `POST /api/v1/creator/showcase/products` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 创作者上架实体周边或数字商品（受 `maxShowcaseProductsPerCreator` 限制） |
| `GET /api/v1/creator/showcase/products` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页列出当前创作者的全部橱窗商品（含数字商品资产键与库存明细） |
| `PATCH /api/v1/creator/showcase/products/{productId}` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 幂等 | 更新橱窗商品信息或库存总量（不得低于已预占与已售之和） |
| `DELETE /api/v1/creator/showcase/products/{productId}` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 | 存在预占订单时拒绝；已有历史销量时下架归档，否则直接删除 |
| `GET /api/v1/creators/{uid}/showcase` | `Optional` | 只读 | 按创作者公开正整数 `uid` 查询其上架中的商品橱窗 |
| `POST /api/v1/showcase/products/upload-sessions` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 申请 `merch-image`、`commerce-asset` 或 `commerce-cover` 直传授权 |
| `POST /api/v1/showcase/orders` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` | 下单并原子预占库存，生成带超时时间的 `reserved` 订单 |
| `GET /api/v1/me/showcase/orders` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前买家的橱窗订单 |
| `POST /api/v1/me/showcase/orders/{orderId}/pay` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单次 CAS · `admission.Guarded` · 写审计 | 支付预占订单并结转库存（数字商品自动直达 `delivered`） |
| `POST /api/v1/me/showcase/orders/{orderId}/cancel` | `RequireSession`（Cookie 写校验 `Origin`） | 单次 CAS | 取消未支付的 `reserved` 订单并原子返还预占库存 |
| `POST /api/v1/me/showcase/orders/{orderId}/confirm-receipt` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单次 CAS | 买家对 `shipped` 或 `delivered` 订单确认收货并结单为 `completed` |
| `POST /api/v1/me/showcase/orders/{orderId}/digital-download` | `RequireSession`（Cookie 写校验 `Origin`） | 只读签发 · `Cache-Control: no-store` | 为已支付/已交付的数字商品订单签发短效预签名下载链接 |
| `GET /api/v1/creator/showcase/orders` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前创作者收到的橱窗订单 |
| `PATCH /api/v1/creator/showcase/orders/{orderId}/fulfillment` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 状态机推进 · 写审计 | 创作者推进实体订单履约状态（`preparing` → `shipped` 附承运商与单号 → `delivered`） |

## 能力详解与调用示例

### 平台大会员订阅、宽限期与月度权益自动发放

- **状态机与播放策略**：大会员订阅状态在 `active`、`grace_period`、`canceled`、`expired` 间流转。`domains.storefront.worker` 周期巡检到期 `active` 订阅：开启 `autoRenew` 时经由 `commerce.settlement@1.ChargeBuyer` 自动扣款续期，扣款失败则转入 `grace_period`（持续 `vipGracePeriodDays` 天，默认 7 天）；宽限期满后转入 `expired`。在 `active`、`grace_period` 或未过期的 `canceled` 状态下，`commerce.entitlement-providers@1` 开放 `4320p / 120fps / HDR` 播放策略与 `vip_only` 作品准入。
- **月度硬币与满减券幂等发放**：订阅激活与周期巡检时，针对 `lastBenefitMonth != YYYY-MM` 的活跃大会员，先以幂等键 `vip:monthly-coin:<accountId>:<YYYY-MM>` 调用 `growth.coins@1.Credit`（事由固定为 `vip_monthly_grant`），再按唯一键 `(accountId, monthKey, source)` 写入满减券并推进 `lastBenefitMonth`。

请求示例（订阅大会员）：

```http
POST /api/v1/me/vip/subscribe HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "planId": "vip-monthly",
  "autoRenew": true,
  "idempotencyKey": "sub-202612-001"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "subscription": {
      "accountId": "0194a100-0001-7000-8000-000000000001",
      "planId": "vip-monthly",
      "planName": "Monthly VIP",
      "billingMonths": 1,
      "priceCents": 2500,
      "currency": "CNY",
      "monthlyCoins": 5,
      "monthlyCouponCents": 500,
      "status": "active",
      "autoRenew": true,
      "currentPeriodStart": 1796601600000,
      "currentPeriodEnd": 1799280000000,
      "graceEndsAt": 0,
      "lastBenefitMonth": "2026-12",
      "canceledAt": 0,
      "createdAt": 1796601600000,
      "updatedAt": 1796601600000
    },
    "txId": "tx-0194a200",
    "amountCents": 2500,
    "currency": "CNY",
    "idempotent": false
  }
}
```

### 付费专栏、视频课程、单次点播与学习进度

- **试看放行与定价计算**：`GET /api/v1/paid-offerings/{offeringId}` 依据访问者大会员状态计算 `effectivePriceCents`，并为每个章节计算 `locked`（创作者、已购用户及 `isTrialPreview=true` 的试看章节均返回 `locked=false`）。`commerce.entitlement-providers@1` 的 `CheckWorkAccess` 同步对试看章节直接放行。
- **优惠券核销与联合创作分账**：`POST /api/v1/paid-offerings/{offeringId}/purchase` 支持传入 `couponId` 原子核销大会员满减券（若结算失败自动回滚优惠券），并向 `commerce.settlement@1.ChargeBuyer` 透传首章 `targetKind`/`targetId` 触发联合创作分成协议。
- **学习进度追踪**：已购用户或试看章节访问者通过 `PUT /api/v1/me/courses/{offeringId}/progress` 持久化单章 `positionSeconds` 与 `completed` 状态，服务端实时重算 `completionPercent`。

### 装扮商城套装、限量库存与联名分账

- **四步结账编排**：`POST /api/v1/mall/decorations/{skuId}/purchase` 按序执行：① 调用 `decorations.grants@1.BatchCatalogItems` 校验全部装扮项处于激活态；② 条件原子更新 `stockSold < stockLimit`（`stockLimit=0` 表示不限量）预占库存，售罄返回 `409 storefront.out_of_stock`；③ 调用 `commerce.settlement@1.ChargeBuyer`，当 SKU 绑定 `coBrandCreatorAccountId` 时通过 `ExtraSplit` 将联名分成原路记入创作者收益（结算失败时原子回滚 `stockSold`）；④ 在数据库事务外调用 `decorations.grants@1.GrantItems`，若短暂失败则置为 `grant_pending` 并向 `heavy` 队列投递 `storefront.retry-decoration-grant` 重试任务。

### 创作者商品橱窗、库存预占与履约下载

- **多步直传与上架**：先调用 `POST /api/v1/showcase/products/upload-sessions`（用途取 `merch-image`、`commerce-asset` 或 `commerce-cover`）获取预签名上传地址并完成上传，再携带 `assetKey` 提交 `POST /api/v1/creator/showcase/products`。
- **库存预占、支付结转与超时释放**：`POST /api/v1/showcase/orders` 通过条件原子更新验证 `totalStock - reservedStock - soldStock >= quantity` 后累加 `reservedStock`，并设置 `merchReservationTTLMinutes` 超时时间。买家调用 `POST /api/v1/me/showcase/orders/{orderId}/pay` 完成结算并原子执行 `reservedStock -> soldStock`（`digital_good` 自动置为 `delivered`，可立即调用 `POST /api/v1/me/showcase/orders/{orderId}/digital-download` 获取 `Cache-Control: no-store` 的短效下载链接）；逾期未支付订单由 `domains.storefront.worker` 自动置为 `expired` 并返还 `reservedStock`。

## 错误示范与排障

### 限量装扮售罄仍重复下单

- **错误写法**：
  ```http
  POST /api/v1/mall/decorations/limited-frame-001/purchase HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>

  {
    "idempotencyKey": "buy-attempt-after-soldout"
  }
  ```
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "storefront.out_of_stock",
      "message": "The requested item does not have enough available stock."
    }
  }
  ```
- **原因与正确写法**：原子库存条件 `stockSold < stockLimit` 未满足。客户端应刷新 `GET /api/v1/mall/decorations/{skuId}` 检查 `soldOut` 与 `stockRemaining`，停止重试下单。

### 未购买付费课程上报非试看章节进度

- **错误写法**：
  ```http
  PUT /api/v1/me/courses/0194a300-0001-7000-8000-000000000001/progress HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>

  {
    "chapterId": "ch-locked-2",
    "positionSeconds": 120,
    "completed": false
  }
  ```
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "storefront.offering_not_owned",
      "message": "Purchase this offering to access non-trial chapters."
    }
  }
  ```
- **原因与正确写法**：目标章节 `isTrialPreview=false` 且当前账号既非创作者也未购买该课程。引导用户完成 `POST /api/v1/paid-offerings/{offeringId}/purchase` 后再上报进度。

### 实体周边发货未填写物流承运商或单号

- **错误写法**：
  ```http
  PATCH /api/v1/creator/showcase/orders/0194a400-0001-7000-8000-000000000001/fulfillment HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>

  {
    "status": "shipped"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "storefront.invalid_input",
      "message": "One or more request fields are invalid."
    }
  }
  ```
- **原因与正确写法**：流转至 `shipped` 时必须同时提供非空 `trackingCarrier` 与 `trackingNumber`；仅备货请传入 `{"status": "preparing"}`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `storefront.disabled` | `503` | 动态配置 `storefront.enabled=false` | 提示功能维护中并隐藏购买入口 |
| `storefront.service_unavailable` | `503` | 底层存储或依赖端口暂不可用 | 按指数退避重试并提示稍后再试 |
| `storefront.rate_limited` | `429` | 触发 `admission.Guarded` 频控 | 读取 `Retry-After` 倒计时后再提交 |
| `storefront.invalid_input` | `422` | 字段格式、枚举、价格、数量或发货单号不合法 | 高亮表单错误字段并校验约束 |
| `storefront.invalid_pagination` | `422` | `page`、`pageSize` 或排序参数越界 | 重置为合法分页参数 |
| `storefront.invalid_uid` | `422` | 路径或查询参数中的 `uid` 非正整数 | 检查公开数字 UID 参数 |
| `storefront.user_not_found` | `404` | 指定 `uid` 对应创作者账号不存在 | 提示创作者不存在 |
| `storefront.forbidden` | `403` | 操作不属于当前账号的商品、内容或订单 | 校验当前登录身份与归属权限 |
| `storefront.asset_ownership_mismatch` | `403` | 绑定的 `coverKey`/`imageKeys`/`digitalAssetKey` 非当前账号上传 | 重新申请本账号直传授权后提交 |
| `storefront.insufficient_funds` | `409` | 钱包余额不足以支付当前金额 | 引导用户先充值余额再发起支付 |
| `storefront.settlement_failed` | `502` | 结算端口 `commerce.settlement@1` 返回非余额类失败 | 保留原 `idempotencyKey` 稍后重试 |
| `storefront.plan_not_found` | `404` | 指定 `planId` 不存在 | 刷新 `GET /api/v1/vip/plans` |
| `storefront.plan_inactive` | `409` | 所选大会员套餐已停用 | 引导用户选择其他生效套餐 |
| `storefront.subscription_not_found` | `404` | 当前账号无大会员订阅记录却调用取消 | 刷新 `GET /api/v1/me/vip` 状态 |
| `storefront.coupon_not_found` | `404` | 指定 `couponId` 不存在或不属于当前用户 | 刷新 `GET /api/v1/me/coupons` |
| `storefront.coupon_unavailable` | `409` | 优惠券已核销、已过期或币种与订单不匹配 | 取消勾选该券或更换可用优惠券 |
| `storefront.offering_not_found` | `404` | 付费内容不存在或草稿/归档态对非创作者不可见 | 返回列表页并刷新目录 |
| `storefront.offering_not_published` | `409` | 尝试购买未发布的付费内容 | 提示内容暂未开售 |
| `storefront.already_purchased` | `409` | 重复购买已拥有的付费内容 | 直接跳转至学习/阅读页面 |
| `storefront.cannot_buy_own_offering` | `422` | 创作者尝试购买自己发布的付费内容 | 隐藏自有内容的购买按钮 |
| `storefront.chapter_not_found` | `404` | 上报学习进度时 `chapterId` 不在课程章节列表内 | 刷新课程详情同步最新章节列表 |
| `storefront.offering_not_owned` | `403` | 未购买课程却访问或上报非试看章节进度 | 引导用户先购买对应付费内容 |
| `storefront.sku_not_found` | `404` | 装扮商城 SKU 不存在或已下架 | 刷新商城列表 |
| `storefront.sku_inactive` | `409` | 尝试购买已下架的装扮商城 SKU | 提示商品已下架 |
| `storefront.out_of_stock` | `409` | 装扮限量库存或橱窗可用库存不足 | 刷新库存余量并提示已售罄 |
| `storefront.invalid_decoration_items` | `422` | SKU 绑定的底层装扮项不存在或未激活 | 联系管理员校验装扮目录 |
| `storefront.product_not_found` | `404` | 橱窗商品不存在 | 刷新创作者橱窗 |
| `storefront.product_inactive` | `409` | 尝试购买已下架的橱窗商品 | 提示商品已下架 |
| `storefront.product_limit_reached` | `409` | 创作者商品数达到 `maxShowcaseProductsPerCreator` 上限 | 清理旧商品后再新增 |
| `storefront.product_has_active_orders` | `409` | 商品尚有 `reserved` 预占库存订单，禁止删除 | 等待预占超时或支付完成后改用下架 |
| `storefront.cannot_buy_own_product` | `422` | 创作者尝试购买自己橱窗中的商品 | 隐藏自有商品的下单入口 |
| `storefront.order_not_found` | `404` | 指定橱窗订单不存在 | 刷新订单列表 |
| `storefront.order_expired` | `409` | 橱窗订单库存预占已超过 `reservationExpiresAt` | 提示订单已超时并重新下单 |
| `storefront.invalid_order_transition` | `409` | 当前订单状态不支持请求的支付、取消、收货或履约流转 | 刷新订单最新状态后按当前状态渲染操作 |
| `storefront.digital_download_unavailable` | `409` | 订单非数字商品、尚未支付或对象存储不可用 | 确认订单为已支付数字商品后重试 |
| `storefront.invalid_upload_purpose` | `422` | 上传用途不是 `merch-image`、`commerce-asset` 或 `commerce-cover` | 修正请求体中的 `purpose` 字段 |
| `storefront.upload_unavailable` | `503` | 资产直传签名服务暂不可用 | 提示稍后重试上传 |
