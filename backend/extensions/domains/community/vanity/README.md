# 靓号金库、跳号策略与个性短链（`domains.vanity`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

承载 DokiDoki 靓号金库（`uid` 与 `video_id`）、基于无锁原子快照（`atomic.Pointer`）的 `O(1)` 分配器跳号规则热重载、定向与自选档位靓号兑换券以及个人 `/@handle` 短链解析与申领，向账号自增分配器输出无环跳号策略端口 `vanity.id-policy@1`，并通过 `accounts.vanity-uid@1` 在保持底层 `accountId`（`UUIDv7`）不可变的前提下执行原子公开 `UID` 置换。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/handles/{handle}` | `Optional` | 只读 · `public, max-age=60` · L1 缓存 60 秒 | 将个性 `@handle` 解析为最新公开 `uid`、规范主页路径 `/users/{uid}` 及用户资料卡 |
| `GET /@{handle}` | `Optional` | 只读 · `public, max-age=60` · L1 缓存 60 秒 | 根路径个性短链直达解析端点，返回结构与 `/api/v1/handles/{handle}` 完全一致 |
| `GET /api/v1/me/handle` | `RequireSession` | 只读 | 查询当前登录账号是否已绑定个性 `@handle` 及短链路径 |
| `PUT /api/v1/me/handle` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等（受改名冷却期限制）· `admission.Interaction` 限流 · 写审计 | 申领或更换当前账号的个性 `@handle` 并立即失效新旧短链 L1 缓存 |
| `DELETE /api/v1/me/handle` | `RequireSession`（Cookie 写校验 `Origin`） | 非幂等（未绑定时返回 `404`）· `admission.Interaction` 限流 · 写审计 | 释放当前账号占用的个性 `@handle` |
| `GET /api/v1/me/vanity/vouchers` | `RequireSession` | 只读 | 列出当前账号名下持有或已核销的全部靓号兑换券 |
| `POST /api/v1/me/vanity/vouchers/redeem` | `RequireActiveSession`（Cookie 写校验 `Origin`） | 单次 CAS 核销 · `admission.Interaction` 限流 · 写审计 | 核销靓号兑换券并原子置换当前账号公开 `uid`，同步刷新已绑定的 `@handle` 映射与跳号快照 |
| `GET /api/v1/admin/vanity/vault` | `RequirePermission` + `admin.vanity.manage` | 只读 | 按号码域（`uid`/`video_id`）、状态（`reserved`/`available`/`claimed`）与稀有度档位分页查询靓号金库 |
| `POST /api/v1/admin/vanity/vault` | `RequirePermission` + `admin.vanity.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 将靓号录入或上架至金库，并立即热刷新内存跳号快照以防止自然发号撞号 |
| `DELETE /api/v1/admin/vanity/vault/{entryId}` | `RequirePermission` + `admin.vanity.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 从金库移除尚未被认领的靓号记录并刷新跳号快照 |
| `GET /api/v1/admin/vanity/skip-rules` | `RequirePermission` + `admin.vanity.manage` | 只读 | 查询已配置的 `uid` 或 `video_id` 分配器跳号规则列表 |
| `PUT /api/v1/admin/vanity/skip-rules` | `RequirePermission` + `admin.vanity.manage`（Cookie 写校验 `Origin`） | 幂等全量替换 · 写审计 | 替换指定号码域的跳号规则集，立即编译并原子热切换内存 `NextEligible` 快照 |
| `GET /api/v1/admin/vanity/vouchers` | `RequirePermission` + `admin.vanity.manage` | 只读 | 分页查询全量已签发靓号兑换券台账（支持状态与券码/备注筛选） |
| `POST /api/v1/admin/vanity/vouchers` | `RequirePermission` + `admin.vanity.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 签发绑定特定号码或限定稀有度档位的定向/公开靓号兑换券 |
| `POST /api/v1/admin/vanity/vouchers/{code}/revoke` | `RequirePermission` + `admin.vanity.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 吊销尚未核销的靓号兑换券（支持券码或券 ID） |
| `DELETE /api/v1/admin/vanity/handles/{handle}` | `RequirePermission` + `admin.vanity.manage`（Cookie 写校验 `Origin`） | 非幂等 · 写审计 | 强制释放侵权或违规占用的个人 `@handle` 并立即失效 L1 短链缓存 |

## 能力详解与调用示例

### 个性短链 `/@handle` 申领约束与双入口解析

- **命名字符集与防冒充规则**：
  - 长度默认 `3–24` 个 ASCII 字符（运行配置 `handleMinLength` / `handleMaxLength` 可在 `[2, 64]` 间热调）；
  - 仅允许英文字母 `A–Z`/`a–z`、数字 `0–9`，以及受开关控制的连字符 `-` 和下划线 `_`，且首尾字符不得为 `-` 或 `_`；
  - **禁止纯数字 `@handle`**：防止短链在视觉上伪装成其他用户的数字 `UID`；
  - **系统保留词拦截**：内置核心路由保留词（如 `admin`、`api`、`system`、`support`、`official`、`dokidoki`、`console`、`me`、`settings`、`login` 等）及运行配置 `reservedHandles` 一律拒绝注册；
  - **大小写保留与唯一性**：存储时保留用户输入的原始大小写用于展示（`handle`），按全小写 `normalizedHandle` 判重并施加 `handleChangeCooldownDays` 改名冷却期。
- **双路径统一解析与动态 `UID` 联动**：`GET /@{handle}` 与 `GET /api/v1/handles/{handle}` 共享 `vanity-handles` L1 缓存（容量 4096，TTL 60 秒）；路径参数是否附带前导 `@` 均会自动兼容剥离。回源时通过 `accounts.directory@1` 动态读取该 `accountId` 当前最新的公开 `uid` 并水合 `profiles.cards@1` 资料卡，确保用户后续兑换新靓号后原有 `/@handle` 自动指向新 `uid`。

请求示例（申领个性短链）：

```http
PUT /api/v1/me/handle HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "handle": "Reina_0721"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "hasHandle": true,
    "handle": "Reina_0721",
    "normalizedHandle": "reina_0721",
    "uid": 777777,
    "shortPath": "/@Reina_0721",
    "createdAt": 1765108800000,
    "updatedAt": 1765108800000
  }
}
```

### 分配器无锁跳号策略与靓号金库管理

- **六类确定性跳号模式（`PUT /api/v1/admin/vanity/skip-rules`）**：管理端按 `kind`（`uid` 或 `video_id`）全量提交规则集，编译为不可变跳表并通过 `atomic.Pointer` 零停机热切换，使新注册账号或新投稿视频在发号事务中自动跳过保留号段：
  - `range`：闭区间 `[start, end]` 整段保留；
  - `repeating`：连号/豹子号（如 `6666`、`888888`，通过 `minDigits` 指定最小位数，默认 3）；
  - `sequential`：顺子升降序（如 `12345`、`9876`，默认 `minDigits = 4`）；
  - `palindrome`：回文对称号（如 `12321`，默认 `minDigits = 4`）；
  - `suffix`：固定吉祥或敏感尾号（最长 12 位数字字符串 `suffix`）；
  - `memorial`：离散纪念号码枚举列表 `numbers`。
- **靓号金库三态流转**：金库条目按稀有度分为 `legendary`、`epic`、`rare`、`memorial`、`standard` 五档，状态流转为：
  - `reserved`：运营冻结预留，不可被公开档位券自选兑换，仅限管理员签发指定该 `targetUid` 的定向券核销；
  - `available`：公开上架状态，允许持有对应稀有度 `allowedTiers` 自选券的用户指定兑换；
  - `claimed`：已绑定至具体账号（`assignedAccountId`），禁止通过 `DELETE /api/v1/admin/vanity/vault/{entryId}` 删除。

### 靓号兑换券签发与三阶段补偿式 `SwapUID` 核销

- **定向券与自选档位券**：
  - `POST /api/v1/admin/vanity/vouchers` 可指定 `ownerUid`（或 `ownerAccountId`）签发仅本人可兑的专属券，也可留空签发任意持码人可兑的公开礼品码；
  - 指定 `targetUid` 时为**定号券**；不指定 `targetUid` 而传入 `allowedTiers`（如 `["epic", "rare"]`）时为**档位自选券**，用户在核销时自行在金库 `available` 号码中挑选心仪的 `targetUid`。
- **CAS 预占 → `SwapUID` → 失败补偿闭环（`POST /api/v1/me/vanity/vouchers/redeem`）**：
  1. 校验券码（大小写不敏感，自动转大写）、有效期、归属权与金库档位匹配性，通过 CAS 原子预占兑换券与金库号码；
  2. 调用 `accounts.vanity-uid@1` 的 `SwapUID(accountId, targetUid)` 原子替换账号公开 `UID`（若账号层反馈 `UID` 冲突或异常，自动执行 `RollbackVoucherRedeem` 回滚券与金库状态，杜绝吞券）；
  3. 固化兑换记录（记录 `previousUid` 与 `redeemedUid`），同步更新该账号名下 `@handle` 的 `UID` 并失效短链缓存、刷新内存跳号快照。由于全站关联表统一以不可变 `accountId`（`UUIDv7`）外键关联，置换公开 `UID` 不会导致历史作品、关注关系或资产丢失。

请求示例（使用稀有档位自选券兑换金库靓号 `808080`）：

```http
POST /api/v1/me/vanity/vouchers/redeem HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "voucherCode": "DK-EPIC-2026-ABCD",
  "targetUid": 808080
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "voucher": {
      "voucherId": "0194a240-1200-7000-8a11-abcdef012345",
      "voucherCode": "DK-EPIC-2026-ABCD",
      "allowedTiers": ["epic", "rare"],
      "ownerAccountId": "0194a001-1111-7000-8000-000000010042",
      "status": "redeemed",
      "redeemedUid": 808080,
      "previousUid": 10042,
      "createdAt": 1765000000000,
      "redeemedAt": 1765109000000
    },
    "previousUid": 10042,
    "newUid": 808080
  }
}
```

## 错误示范与排障

### 尝试注册纯数字或系统保留 `@handle`

- **错误写法**：
  ```http
  PUT /api/v1/me/handle HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "handle": "10086"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "vanity.handle_invalid",
      "message": "This @handle does not meet length or character requirements.",
      "requestId": "1a22b3c4d5e64789a012b345c678d901"
    }
  }
  ```
- **原因与正确写法**：纯数字短链被显式拦截以防冒充他人数字 `UID`；若传入 `"admin"`、`"official"` 等保留字则返回 `422 vanity.handle_reserved`。至少包含一个英文字母且避开保留词（如 `"user_10086"`）。

### 核销档位自选券时漏传 `targetUid` 或挑选了 `reserved` 冻结号

- **错误写法**：持有未绑定固定号码的档位自选券，但调用 `POST /api/v1/me/vanity/vouchers/redeem` 时仅传了 `{"voucherCode": "DK-EPIC-2026-ABCD"}`，或传入的目标号码在金库中处于 `reserved`/`claimed` 状态（或稀有度不在该券 `allowedTiers` 内）。
- **错误响应**：漏传自选号码返回 `422 vanity.invalid_input`；目标号码未开放上架或已被占用返回 `409 vanity.vault_unavailable`；档位越权或试图核销他人专属券返回 `403 vanity.forbidden`。
- **正确写法**：对 `targetUid` 为空的档位自选券，前端应先展示该券 `allowedTiers` 范围内状态为 `available` 的金库可选号码供用户点选，提交时一并携带 `voucherCode` 与所选 `targetUid`。

### 删除已被用户认领的金库记录或携带未知 JSON 字段

- **错误写法**：
  1. 对 `status="claimed"` 的金库记录调用 `DELETE /api/v1/admin/vanity/vault/{entryId}`；
  2. 请求体拼写多余未知属性（本叶解码器开启严格 `DisallowUnknownFields()`）。
- **错误响应**：已认领靓号不可删除，返回 `409 vanity.conflict`；请求体为空、语法错误或包含未知字段返回 `400 vanity.invalid_input`。
- **正确写法**：仅对 `reserved` 或 `available` 状态的未认领金库条目开放删除操作，并严格对齐 OpenAPI 请求 Schema 字段名。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `vanity.invalid_input` | `400` / `422` | JSON 请求体缺失/含未知字段（`400`），或枚举过滤值、跳号规则参数、自选券 `targetUid`、有效期范围不合法（`422`） | 校验请求体 JSON 字段拼写与参数取值区间 |
| `vanity.forbidden` | `403` | 试图核销归属其他账号的定向兑换券，或自选号码的稀有度档位不在兑换券 `allowedTiers` 列表内 | 提示无权使用该兑换券或引导重选允许档位内的号码 |
| `vanity.not_found` | `404` | 解析的 `@handle` 未绑定、待释放的个人短链不存在、待删金库 `entryId` 不存在，或签发券指定的 `ownerUid` 不存在 | 展示 404 空状态或核对输入标识 |
| `vanity.voucher_not_found` | `404` | 提交核销的 `voucherCode` 不存在 | 提示券码输入有误，引导核对字符（忽略大小写与首尾空格） |
| `vanity.conflict` | `409` | 金库重复录入相同 `<kind, number>`、券码重名，或尝试删除状态为 `claimed` 的已认领金库号码 | 刷新后台列表，避免重复录入或删除已认领资产 |
| `vanity.handle_taken` | `409` | 目标 `@handle`（忽略大小写后）已被其他账号占用 | 提示该短链已被抢注并建议添加后缀变体 |
| `vanity.voucher_already_redeemed` | `409` | 该靓号兑换券此前已完成核销 | 刷新我的卡券列表查看已兑换的新 `UID` |
| `vanity.voucher_revoked` | `409` | 该靓号兑换券已被作废吊销 | 提示兑换券已失效 |
| `vanity.vault_unavailable` | `409` | 目标靓号未录入金库、处于 `reserved` 冻结态（非定号券）或已被其他用户抢先认领 | 刷新可选靓号池并引导重新挑选其他 `available` 号码 |
| `vanity.uid_already_taken` | `409` | 置换 `UID` 时目标号码在主账号目录中已被其他账号持有（预占状态已自动补偿回滚，兑换券未损失） | 提示该号码已被占用，使用原兑换券重选其他号码即可 |
| `vanity.voucher_expired` | `410` | 兑换时间已超过该券的 `expiresAt` 有效期 | 在卡券列表中标记为“已过期”并禁用核销按钮 |
| `vanity.handle_invalid` | `422` | `@handle` 长度越界、含非法字符、首尾为连字符/下划线，或为纯数字串 | 实时提示命名规则（`3–24` 位字母数字，至少含 1 个字母） |
| `vanity.handle_reserved` | `422` | `@handle` 命中系统核心路由保留词或动态配置保留词清单 | 提示该标识为官方/系统保留字，引导更换其他名称 |
| `vanity.handle_cooldown` | `429` | 距离上次修改 `@handle` 尚未满运行配置设定的冷却天数 | 提示处于短链修改冷静期并展示下次可修改日期 |
| `vanity.rate_limited` | `429` | 短链变更或兑换核销触发 `admission.Interaction` 账号级频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `vanity.uid_swap_unavailable` | `503` | 当前宿主运行选集未装配账号 `UID` 置换端口 | 提示靓号兑换通道维护中，兑换券未被消耗 |
| `vanity.service_unavailable` | `503` | 存储层或依赖服务暂时不可用（若发生在置换阶段，兑换券已自动回滚） | 提示稍后重试 |
