# 官方认证标识与审核（`domains.badges`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理创作者黄标、机构蓝标与领域专家三类官方认证标识的自助申请、管理后台审核、管理员直授/撤销及到期失效，并向用户资料卡与内容流输出账号级 L1 缓存批量投影（`badges.summary@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/me/official-verification` | `RequireActiveSession`（非禁言/非封禁；Cookie 写校验同源 `Origin`） | 非幂等（单账号至多 1 条 `pending`）· `admission.Guarded` 限流 | 提交官方认证工单，支持文本说明与最多 `10` 个证明材料资源键 |
| `GET /api/v1/me/official-verification` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 查询当前账号生效中的官方认证标识（未持有或已过期时 `active: null`）与历史申请列表 |
| `GET /api/v1/admin/official-verifications` | `RequirePermission` + `admin.verifications.read` | 只读 · `Cache-Control: no-store` | 按等级（`tier`）、用户 `uid` 与头衔关键字分页检索当前所有生效中的官方认证持有者名单 |
| `GET /api/v1/admin/official-verifications/applications` | `RequirePermission` + `admin.verifications.read` | 只读 · `Cache-Control: no-store` | 按状态（`pending` / `approved` / `rejected`）、等级、UID 与关键字筛选并分页查看审核队列 |
| `POST /api/v1/admin/official-verifications/applications/{applicationId}/approve` | `RequirePermission` + `admin.verifications.write`（Cookie 写校验同源 `Origin`） | 非幂等（仅 `pending` 工单可批）· 写审计 `badges.application.approve` | 在单事务内通过申请并授予/更新目标账号的官方认证标识 |
| `POST /api/v1/admin/official-verifications/applications/{applicationId}/reject` | `RequirePermission` + `admin.verifications.write`（Cookie 写校验同源 `Origin`） | 非幂等（仅 `pending` 工单可驳）· 写审计 `badges.application.reject` | 驳回待审核申请并记录审核备注 |
| `PUT /api/v1/admin/users/{uid}/official-verification` | `RequirePermission` + `admin.verifications.write`（Cookie 写校验同源 `Origin`） | 幂等覆盖 · 写审计 `badges.grant` | 跳过工单流程，按公开正整数 `uid` 直接授予或更新用户的官方认证标识 |
| `DELETE /api/v1/admin/users/{uid}/official-verification` | `RequirePermission` + `admin.verifications.write`（Cookie 写校验同源 `Origin`） | 非幂等（未持有返回 `404`）· 写审计 `badges.revoke` | 撤销目标用户当前持有的官方认证标识 |

## 能力详解与调用示例

### 自助申请、工单审核与直授工作流

- **认证等级与字段长度边界（按 Unicode 字符数统计）**：
  - `tier` 固定取以下三类枚举之一：
    - `creator_yellow`：知名个人创作者认证（黄 V）
    - `organization_blue`：企业、媒体或官方机构认证（蓝 V）
    - `domain_expert`：特定专业领域学者或行业专家认证
  - `title`（对外展示认证头衔）必填，`1–100` 字符；`category`（领域分类）可选，最多 `64` 字符；`evidenceNote`（证明说明）必填，`1–2000` 字符；`evidenceAssetKeys` 最多 `10` 个非空对象键，单键长度上限 `512` 字节；管理员 `reviewNote` 最多 `1000` 字符。
- **单待审工单约束与换绑升级**：
  - 同一账号同一时刻最多只能存在 `1` 条 `status: "pending"` 的认证申请（数据库部分唯一索引与前置校验双重保障）；
  - **已持有有效认证标识的用户仍可提交新申请**（例如更换头衔或从创作者升级为领域专家）；工单审核通过前原认证标识继续生效，管理员调用 `/approve` 时在 MongoDB 事务内原子覆盖该账号的认证记录。
- **有效期多态输入与缓存可见性**：
  - 管理端 `/approve` 与 `PUT /api/v1/admin/users/{uid}/official-verification` 的 `expiresAt` 同时支持 `RFC3339` 字符串（如 `"2027-12-31T23:59:59Z"`）或正整数 Unix 毫秒时间戳；省略、`null`、`""` 或 `0` 均表示**永久有效**；此外 `/approve` 与 `/reject` 允许不传请求体（空 Body 默认永久有效、无备注）；
  - 跨叶批量查询端口 `badges.summary` 持有 `badges-summary` L1 缓存（最大 `8192` 条，默认 TTL `60s`，且自动按最早到期时间截断缓存寿命）；审核通过、直授与撤销操作均立即失效本节点对应账号缓存。

请求示例（用户提交创作者认证申请）：

```http
POST /api/v1/me/official-verification HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "tier": "creator_yellow",
  "title": "独立动画导演、2026 年度百大创作者",
  "category": "动画",
  "evidenceNote": "个人作品集与外部平台同名百万粉账号主页截图见附件。",
  "evidenceAssetKeys": [
    "uploads/evidence/0194a1b0-portfolio-1.png"
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "applicationId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "accountId": "0193f0a1-1122-7000-9000-001122334455",
    "uid": 10086,
    "tier": "creator_yellow",
    "title": "独立动画导演、2026 年度百大创作者",
    "category": "动画",
    "evidenceNote": "个人作品集与外部平台同名百万粉账号主页截图见附件。",
    "evidenceAssetKeys": [
      "uploads/evidence/0194a1b0-portfolio-1.png"
    ],
    "status": "pending",
    "createdAt": "2026-12-07T12:00:00Z"
  }
}
```

请求与响应示例（管理员审批通过并设定一年有效期）：

```http
POST /api/v1/admin/official-verifications/applications/0194a1b0-7c42-7000-8a10-3d2e1f004b12/approve HTTP/1.1
Content-Type: application/json
Authorization: Bearer <admin-session-token>

{
  "reviewNote": "资质核验无误，年度创作者认证有效期一年。",
  "expiresAt": "2027-12-07T12:00:00Z"
}
```

```json
{
  "data": {
    "application": {
      "applicationId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
      "accountId": "0193f0a1-1122-7000-9000-001122334455",
      "uid": 10086,
      "tier": "creator_yellow",
      "title": "独立动画导演、2026 年度百大创作者",
      "category": "动画",
      "evidenceNote": "个人作品集与外部平台同名百万粉账号主页截图见附件。",
      "evidenceAssetKeys": [
        "uploads/evidence/0194a1b0-portfolio-1.png"
      ],
      "status": "approved",
      "reviewNote": "资质核验无误，年度创作者认证有效期一年。",
      "reviewerAccountId": "01930000-aaaa-7000-8000-000000000001",
      "createdAt": "2026-12-07T12:00:00Z",
      "reviewedAt": "2026-12-07T12:30:00Z"
    },
    "verification": {
      "accountId": "0193f0a1-1122-7000-9000-001122334455",
      "uid": 10086,
      "tier": "creator_yellow",
      "title": "独立动画导演、2026 年度百大创作者",
      "category": "动画",
      "grantedBy": "01930000-aaaa-7000-8000-000000000001",
      "grantedAt": "2026-12-07T12:30:00Z",
      "expiresAt": "2027-12-07T12:00:00Z"
    }
  }
}
```

## 错误示范与排障

### 存在待审核申请时重复点击提交或多名管理员并发审批同一工单

- **错误写法**：
  1. 用户已有 `pending` 工单，未等待审核结果再次调用 `POST /api/v1/me/official-verification`；
  2. 两名审核员同时打开同一详情页，先后点击“通过”或“驳回”。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "badges.application_not_pending",
      "message": "Verification application has already been reviewed.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：用户端在 `GET /api/v1/me/official-verification` 发现 `applications` 中存在 `status === "pending"` 条目时应切换为“审核中”只读视图；管理台收到 `409 badges.application_not_pending` 时提示“该申请已被其他管理员处理”并刷新队列。

### `expiresAt` 误传 Unix 秒级时间戳（10 位）导致被判定为过去时间

- **错误写法**：前端使用 `Math.floor(Date.now() / 1000) + 86400` 传入 10 位秒级整数 `1796644800`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "badges.invalid_expires_at",
      "message": "Verification expiry timestamp must be a valid future timestamp.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：数值型 `expiresAt` 按 **Unix 毫秒** 解析，10 位秒级数值会被折算为 1970 年的时间戳，因不大于当前时间被拒绝。推荐统一传递标准 `RFC3339` 字符串（如 `new Date(...).toISOString()`）或 13 位毫秒整数。

### `evidenceAssetKeys` 传入含空字符串的占位数组

- **错误写法**：无附件图片时前端默认提交 `"evidenceAssetKeys": [""]`。
- **错误响应（`422 Unprocessable Entity`）**：返回 `badges.invalid_evidence`。
- **原因与正确写法**：无图片附件时应传空数组 `[]` 或直接省略 `evidenceAssetKeys` 字段，数组内任一元素去空白后均不可为空且不可超过 `512` 字节。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `badges.invalid_tier` | `422` | `tier` 不属于 `creator_yellow`、`organization_blue`、`domain_expert` 之一 | 限制下拉选择器为受支持的三种认证类型 |
| `badges.invalid_title` | `422` | `title` 去空白后为空或超过 `100` 个 Unicode 字符 | 展示认证头衔字数计数器（`1–100`） |
| `badges.invalid_category` | `422` | `category` 超过 `64` 个 Unicode 字符 | 限制分类输入长度不超过 64 字符 |
| `badges.invalid_evidence` | `422` | `evidenceNote` 为空或超过 `2000` 字符，`evidenceAssetKeys` 超过 `10` 项，或某项资源键为空/超过 `512` 字节 | 校验说明必填、附件上限 10 项并剔除空字符串元素 |
| `badges.pending_application_exists` | `409` | 当前账号已存在一条 `pending` 待审申请 | 引导用户查看当前待审工单详情，等待审核完成 |
| `badges.invalid_status` | `422` | 管理端列表 `status` 查询参数不属于 `pending`、`approved`、`rejected` | 仅传递合法状态值或省略该参数以查询全部 |
| `badges.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或分页偏移越界 | 重置为默认分页 `page=1&pageSize=20` |
| `badges.invalid_application_id` | `422` | `{applicationId}` 为空或长度超过 `128` 字符 | 使用列表返回的原始 `applicationId` |
| `badges.invalid_review_note` | `422` | `reviewNote` 超过 `1000` 个 Unicode 字符 | 限制审核意见长度在 1000 字以内 |
| `badges.invalid_expires_at` | `422` | `expiresAt` 非 `0` 但早于或等于服务端当前时间 | 传入未来的 `RFC3339` 时间，永久有效传 `null` 或省略 |
| `badges.application_not_found` | `404` | `{applicationId}` 对应的认证申请不存在 | 刷新审核列表 |
| `badges.application_not_pending` | `409` | 目标申请已处于 `approved` 或 `rejected` 终态 | 提示工单已审核完毕并同步最新状态 |
| `badges.invalid_uid` | `422` | `{uid}` 不是大于 `0` 的 64 位整数 | 传入目标用户正整数公开 `uid` |
| `badges.user_not_found` | `404` | `{uid}` 对应的用户不存在 | 核对目标用户 `uid` |
| `badges.verification_not_found` | `404` | 撤销认证时目标用户当前未持有官方认证标识 | 视为无认证状态并刷新用户详情面板 |
| `badges.rate_limited` | `429` | 提交申请触发账号级 `admission.Guarded` 频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `badges.service_unavailable` | `503` | 数据库、事务或账号目录服务暂时不可用 | 提示稍后重试并保留表单内容 |
